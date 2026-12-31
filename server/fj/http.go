package fj

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ptrkhh/freejek/server/store"
)

// Event is one API request, as handlers see it.
type Event struct {
	Request  *http.Request
	Response http.ResponseWriter
	Auth     *store.Record // the signed-in person's users row; nil on public routes
	wrote    bool
}

// BindBody reads a JSON body into v; no body leaves v as it is.
func (e *Event) BindBody(v any) error {
	if e.Request.ContentLength == 0 {
		return nil
	}
	if err := json.NewDecoder(e.Request.Body).Decode(v); err != io.EOF {
		return err
	}
	return nil
}

func (e *Event) JSON(status int, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	e.Response.Header().Set("Content-Type", "application/json")
	e.NoContent(status)
	_, err = e.Response.Write(b)
	return err
}

func (e *Event) NoContent(status int) error {
	e.wrote = true
	e.Response.WriteHeader(status)
	return nil
}

func (e *Event) Redirect(status int, url string) error {
	e.wrote = true
	http.Redirect(e.Response, e.Request, url, status)
	return nil
}

type handler func(*Event) error

type rule struct {
	max int
	per time.Duration
}

// limits are per IP address, the most specific label that matches a route ("METHOD /path", or a path prefix
// ending in "/") applying. Sign-in and sign-up are Supabase's, and limited there.
var limits = map[string]rule{
	"/api/":                 {300, 10 * time.Second},
	"/api/fj/places/":       {30, 10 * time.Second},
	"POST /api/fj/quote":    {20, 10 * time.Second},
	"POST /api/fj/trips":    {10, time.Minute},
	"POST /api/fj/bookings": {10, time.Minute},
	"/api/fj/share/":        {20, 10 * time.Second},
	"POST /api/fj/count":    {10, time.Minute},
	"POST /api/fj/error":    {5, time.Minute},
	"POST /api/fj/driver":   {10, time.Minute},
}

// limitFor finds the rule for a route pattern such as "GET /api/fj/places/search".
func limitFor(pattern string) (string, rule) {
	method, path, _ := strings.Cut(pattern, " ")
	best := "/api/"
	for label := range limits {
		m, p, ok := strings.Cut(label, " ")
		if !ok {
			m, p = "", label
		}
		match := path == p || strings.HasSuffix(p, "/") && strings.HasPrefix(path, p)
		if match && (m == "" || m == method) && len(label) > len(best) {
			best = label
		}
	}
	return best, limits[best]
}

// limiter counts requests per label and IP address in fixed windows.
type limiter struct {
	mu    sync.Mutex
	hits  map[string]*window
	swept time.Time
}

type window struct {
	start time.Time
	per   time.Duration
	n     int
}

func (l *limiter) allow(key string, r rule) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.Sub(l.swept) > time.Minute {
		for k, w := range l.hits {
			if now.Sub(w.start) >= w.per {
				delete(l.hits, k)
			}
		}
		l.swept = now
	}
	w := l.hits[key]
	if w == nil || now.Sub(w.start) >= r.per {
		w = &window{start: now, per: r.per}
		l.hits[key] = w
	}
	w.n++
	return w.n <= r.max
}

// clientIP is the visitor's address: Cloudflare's tunnel puts it in a header, else everyone would share one limit.
// shortcut: trusts the header from anyone who can reach the port; the port is only on the tunnel's network.
// One home gets a whole IPv6 /64, so those count as one address.
func clientIP(r *http.Request) string {
	host := r.Header.Get("CF-Connecting-IP")
	if host == "" {
		host, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	if ip, err := netip.ParseAddr(host); err == nil && ip.Is6() && !ip.Is4In6() {
		block, _ := ip.Prefix(64)
		return block.String()
	}
	return host
}

// mayDo limits what one account does per minute, wherever it connects from.
func (f *fj) mayDo(e *Event, what string, max int) bool {
	return f.cfg.NoRateLimits || f.limits.allow(what+" by "+e.Auth.Id, rule{max, time.Minute})
}

// handle adds an API route: the body size it accepts, its rate limit, who may call it, and how its errors are sent.
func (f *fj) handle(mux *http.ServeMux, pattern string, auth bool, maxBody int64, h handler) {
	label, lim := limitFor(pattern)
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		e := &Event{Request: r, Response: w}
		defer func() {
			if p := recover(); p != nil {
				f.app.Logger().Error("panic", "route", pattern, "panic", p)
				if !e.wrote {
					f.send(e, fmt.Errorf("panic: %v", p))
				}
			}
		}()
		if !f.cfg.NoRateLimits && !f.limits.allow(label+" "+clientIP(r), lim) {
			_ = reply(e, fail(http.StatusTooManyRequests, "rate_limited"))
			return
		}
		if r.ContentLength > maxBody {
			_ = reply(e, fail(http.StatusRequestEntityTooLarge, "too_large"))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		var err error
		if auth {
			if e.Auth, err = f.signedIn(r); err == nil && e.Auth == nil {
				err = fail(http.StatusUnauthorized, "unauthorized")
			}
		}
		if err == nil {
			err = h(e)
		}
		if err != nil && !e.wrote {
			f.send(e, err)
		}
	})
}

// send turns an error a handler returned into a reply: its own problem, a missing row, a value the database
// refused, or (anything else) a logged server error.
func (f *fj) send(e *Event, err error) {
	var p *problem
	var pg *pgconn.PgError
	switch {
	case errors.As(err, &p):
	case errors.Is(err, sql.ErrNoRows):
		p = fail(http.StatusNotFound, "not_found")
	case errors.As(err, &pg) && pg.Code == "23514": // a check: Postgres names a column's "<table>_<column>_check"
		p = fail(http.StatusBadRequest, "invalid")
		p.data = map[string]any{"field": strings.TrimSuffix(strings.TrimPrefix(pg.ConstraintName, pg.TableName+"_"), "_check")}
	case errors.As(err, &pg) && pg.Code == "22P02": // malformed input, e.g. an id that isn't one
		p = fail(http.StatusBadRequest, "bad_request")
	default:
		f.app.Logger().Error("request failed", "method", e.Request.Method, "path", e.Request.URL.Path, "error", err)
		p = fail(http.StatusInternalServerError, "server")
	}
	_ = reply(e, p)
}

// cors lets the installed app, which runs at its own origin, call the API. Tokens go in a header, not cookies.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", "*")
			if r.Method == http.MethodOptions {
				h.Set("Access-Control-Allow-Methods", "GET, POST, DELETE")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				h.Set("Access-Control-Max-Age", "86400")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// https sends visitors who came over plain http to the same page over https, and has browsers use only https for a
// year. Cloudflare's tunnel says how they came in X-Forwarded-Proto; health checks and local runs have no such header.
// Only for our own address: the Host header is the visitor's to choose.
func (f *fj) https(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := strings.Cut(r.Host, ":")
		switch proto := r.Header.Get("X-Forwarded-Proto"); {
		case proto == "http" && strings.EqualFold(host, f.cfg.host()):
			to := url.URL{Scheme: "https", Host: f.cfg.host(), Path: r.URL.Path, RawPath: r.URL.RawPath, RawQuery: r.URL.RawQuery}
			code := http.StatusPermanentRedirect // keeps the method and body
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				code = http.StatusMovedPermanently
			}
			w.Header().Set("Cache-Control", "no-cache") // so Cloudflare never keeps it for the https address too
			http.Redirect(w, r, to.String(), code)
			return
		case proto == "https":
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// signedIn checks the request's Supabase access token and returns the person's users row, or nil for a guest or a token
// that is no good. An error says nothing about the person: the database didn't answer.
func (f *fj) signedIn(r *http.Request) (*store.Record, error) {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	var c struct {
		jwt.RegisteredClaims
		Role string `json:"role"`
	}
	_, err := jwt.ParseWithClaims(token, &c, f.keys.key, jwt.WithValidMethods([]string{"ES256"}),
		jwt.WithAudience("authenticated"), jwt.WithIssuer(f.cfg.SupabaseURL+"/auth/v1"), jwt.WithExpirationRequired())
	if err != nil || c.Role != "authenticated" {
		return nil, nil
	}
	u, err := f.app.FindRecordById("users", c.Subject)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return u, err
}

// keySet holds the project's public signing keys, fetched again when a token names one it doesn't know.
type keySet struct {
	url     string
	client  *http.Client
	mu      sync.Mutex
	keys    map[string]*ecdsa.PublicKey
	fetched time.Time
}

func (k *keySet) key(t *jwt.Token) (any, error) {
	kid, _ := t.Header["kid"].(string)
	k.mu.Lock()
	defer k.mu.Unlock()
	if key, ok := k.keys[kid]; ok {
		return key, nil
	}
	if time.Since(k.fetched) > time.Minute { // at most once a minute, whatever tokens arrive
		k.fetched = time.Now()
		if keys, err := fetchKeys(k.client, k.url); err == nil {
			k.keys = keys
		} else {
			k.fetched = k.fetched.Add(-55 * time.Second) // a failed fetch is tried again in 5 s, not a minute of failed sign-ins
		}
	}
	if key, ok := k.keys[kid]; ok {
		return key, nil
	}
	return nil, errors.New("unknown signing key")
}

func fetchKeys(client *http.Client, url string) (map[string]*ecdsa.PublicKey, error) {
	res, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("signing keys: %s", res.Status)
	}
	var set struct {
		Keys []struct{ Kid, Kty, Crv, X, Y string }
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&set); err != nil {
		return nil, err
	}
	keys := map[string]*ecdsa.PublicKey{}
	for _, j := range set.Keys {
		x, errX := base64.RawURLEncoding.DecodeString(j.X)
		y, errY := base64.RawURLEncoding.DecodeString(j.Y)
		if j.Kty != "EC" || j.Crv != "P-256" || errX != nil || errY != nil || len(x) != 32 || len(y) != 32 {
			continue
		}
		if key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...)); err == nil {
			keys[j.Kid] = key
		}
	}
	return keys, nil
}
