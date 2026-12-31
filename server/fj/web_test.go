package fj

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"maps"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestWeb(t *testing.T) {
	dir := t.TempDir()
	boot := "\n\t__sveltekit = {};\n"
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><script>"+boot+"</script>"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "_app", "immutable"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "_app", "immutable", "app.abc.js"), []byte("x"), 0o644)
	s := serve(t, Config{PublicDir: dir})

	r := s.do("GET", "/driver/pendapatan", "", nil)
	h := r.raw.Header()
	if r.code != 200 || !strings.Contains(r.raw.Body.String(), "__sveltekit") || h.Get("Cache-Control") != "no-cache" {
		t.Fatalf("app route: %d %v", r.code, h)
	}
	if p := h.Get("Content-Security-Policy"); !strings.Contains(p, "script-src 'self' 'sha256-") || !strings.HasSuffix(p, "frame-ancestors 'none'") ||
		p != csp([]byte("<script>"+boot+"</script>"), s.f.cfg.SupabaseURL) {
		t.Fatalf("csp: %s", p)
	}
	if p := csp(nil, "https://abc.supabase.co", "https://cdn.example.org/qris.png", "/local.png"); !strings.Contains(p,
		"img-src 'self' data: blob: https://tiles.openfreemap.org https://cdn.example.org https://abc.supabase.co;") ||
		!strings.Contains(p, "connect-src 'self' https://tiles.openfreemap.org https://abc.supabase.co wss://abc.supabase.co;") {
		t.Fatalf("csp with Supabase: %s", p)
	}
	if r := s.do("GET", "/_app/immutable/app.abc.js", "", nil); r.code != 200 || r.raw.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("hashed file: %d %v", r.code, r.raw.Header())
	}
	if r := s.do("GET", "/_app/immutable/gone.js", "", nil); r.code != 404 || r.raw.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("missing hashed file: %d %v", r.code, r.raw.Header())
	}
	if r := s.do("GET", "/_app/", "", nil); r.code != 404 || !strings.Contains(r.raw.Body.String(), "__sveltekit") {
		t.Fatalf("a folder: %d %s", r.code, r.raw.Body.String())
	}
	if r := s.do("GET", "/api/health", "", nil); r.code != 204 || r.raw.Header().Get("Content-Security-Policy") != "" {
		t.Fatalf("health: %d, or the API got the web app's headers", r.code)
	}
	if r := s.do("GET", "/api/collections/users/records", "", nil); r.code != 404 || r.body["code"] != "not_found" {
		t.Fatalf("an unknown API path: %d %v", r.code, r.body)
	}
}

// What WhatsApp and search engines see, on the real page, so a reworded app.html can't quietly lose the previews.
func TestPreviews(t *testing.T) {
	index, err := os.ReadFile("../../src/app.html")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "index.html"), index, 0o644)
	s := serve(t, Config{PublicDir: dir})
	d, _ := s.driver(`Budi"><script>x</script> Santoso`, nil)
	for path, want := range map[string]struct {
		title string
		index bool
	}{
		"/":                             {"tanpa potongan", true},
		"/driver":                       {"Narik tanpa potongan", true},
		"/d/" + d.GetString("code"):     {`Pesan ojek ke Budi&#34;&gt;&lt;script&gt;x&lt;/script&gt;"`, false},
		"/d/abcdefgh":                   {"tanpa potongan", false},
		"/s/abcdefghijklmnopqrstuvwxyz": {"Ikuti perjalanan", false},
	} {
		r := s.do("GET", path, "", nil)
		body, robots := r.raw.Body.String(), r.raw.Header().Get("X-Robots-Tag")
		_, title, _ := strings.Cut(body, `property="og:title" content="`)
		title, _, _ = strings.Cut(title, "\n")
		if r.code != 200 || !strings.Contains(title, want.title) || strings.Contains(body, "<script>x") || strings.Contains(body, "Santoso") {
			t.Errorf("%s: %d, title %s", path, r.code, title)
		}
		if (robots == "") != want.index {
			t.Errorf("%s: X-Robots-Tag %q", path, robots)
		}
		if h := r.raw.Header(); h.Get("Cache-Control") != "no-cache" || !strings.HasPrefix(h.Get("Content-Type"), "text/html") {
			t.Errorf("%s: %v", path, h)
		}
	}
}

// Every page of the app is known to the server, as public or not; anything else is a 404. Public ones have their own title.
func TestRoutes(t *testing.T) {
	index, err := os.ReadFile("../../src/app.html")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "index.html"), index, 0o644)
	s := serve(t, Config{PublicDir: dir})
	routes, titles, listed := "../../src/routes", map[string]string{}, 0
	err = filepath.WalkDir(routes, func(p string, _ os.DirEntry, err error) error {
		if err != nil || filepath.Base(p) != "+page.svelte" {
			return err
		}
		name, _ := filepath.Rel(routes, filepath.Dir(p))
		name = regexp.MustCompile(`\[\w+\]`).ReplaceAllString(strings.TrimPrefix(name, "."), "abc")
		r := s.do("GET", "/"+name, "", nil)
		_, title, _ := strings.Cut(r.raw.Body.String(), "<title>")
		title, _, _ = strings.Cut(title, "</title>")
		canonical := strings.Contains(r.raw.Body.String(), `<link rel="canonical" href="https://freejek.org/`+name+`" />`)
		_, open := public[name]
		if r.code != 200 || canonical != open || (r.raw.Header().Get("X-Robots-Tag") == "") != open {
			t.Errorf("/%s: %d, canonical %v, %v", name, r.code, canonical, r.raw.Header())
		}
		if open {
			listed++
			if titles[title] != "" {
				t.Errorf("/%s has the title of /%s", name, titles[title])
			}
			titles[title] = name + " "
		}
		return nil
	})
	if err != nil || listed != len(public) {
		t.Fatalf("%v; %d of the %d public pages exist", err, listed, len(public))
	}
	if r := s.do("GET", "/nothing-here", "", nil); r.code != 404 || !strings.Contains(r.raw.Body.String(), "sveltekit") {
		t.Fatalf("an unknown page: %d", r.code)
	}
	r := s.do("GET", "/tarif-ojol", "", nil)
	for _, want := range []string{"Rp 12.750", "Rp 14.000", "Rp 25.500", "Rp 28.000", "Rp 6.000"} { // 5 and 10 km in Jabodetabek, a car
		if r.code != 200 || !strings.Contains(strings.ReplaceAll(r.raw.Body.String(), "\u00a0", " "), want) {
			t.Errorf("the fare page: %d, without %s", r.code, want)
		}
	}
	if strings.Contains(r.raw.Body.String(), "<!--") {
		t.Error("the fare page: a note was left in it")
	}
}

// /potongan runs its own script and counts who asks to be counted. The totals show from 100 answers on.
func TestPotongan(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html>"), 0o644)
	s := serve(t, Config{PublicDir: dir})
	page := func() string {
		r := s.do("GET", "/potongan", "", nil)
		if h := r.raw.Header(); r.code != 200 || !strings.HasPrefix(h.Get("Content-Type"), "text/html") || !strings.Contains(h.Get("Content-Security-Policy"), "script-src 'self' 'sha256-") {
			t.Fatalf("the page: %d %v", r.code, h)
		}
		return r.raw.Body.String()
	}
	for name, code := range map[string]int{"cut_bike_25_30": 204, "cut_car_50_100": 204, "cut_bike_25_31": 400, "cut_boat_25_30": 400, "cut_": 400} {
		s.want(s.post("/api/fj/count", "", map[string]string{"name": name}), code, name)
	}
	if _, err := s.app.Exec("insert into counters (day, name, count) values ('2026-12-01', 'cut_bike_25_30', 97), ('2026-12-01', 'shown', 500)"); err != nil {
		t.Fatal(err)
	}
	s.f.sweep()
	if p := page(); strings.Contains(p, "Hasil dari") || !strings.Contains(p, `<link rel="canonical" href="https://freejek.org/potongan" />`) || strings.Contains(p, "<!--") {
		t.Error("the page with 99 answers")
	}
	if _, err := os.Stat("../../static/icons/potongan.png"); err != nil || !strings.Contains(page(), `property="og:image" content="https://freejek.org/icons/potongan.png"`) {
		t.Error("the picture for link previews:", err)
	}
	s.want(s.post("/api/fj/count", "", map[string]string{"name": "cut_bike_25_30"}), 204, "the hundredth")
	s.f.sweep()
	if p := page(); !strings.Contains(p, "Hasil dari 100 jawaban") || !strings.Contains(p, `<th>25–30%</th><td class="n">99</td><td class="n">0</td>`) || strings.Contains(p, "<th>5–10%") {
		t.Error("the page with 100 answers")
	}
	s.f.cfg.NoRateLimits = false
	for i := range cutLimit.max + 1 {
		code := 204
		if i == cutLimit.max {
			code = 429
		}
		s.want(s.post("/api/fj/count", "", map[string]string{"name": "cut_bike_0_5"}), code, "an answer from one address")
	}
	s.want(s.post("/api/fj/count", "", map[string]string{"name": "shown"}), 204, "another counter from there")
}

// Cloudflare's tunnel says in X-Forwarded-Proto how a visitor came. KTP photos must not travel over plain http.
func TestHTTPS(t *testing.T) {
	s := serve(t, Config{})
	for _, c := range []struct {
		method, url, proto string
		code               int
		location           string
	}{
		{"GET", "http://freejek.org/driver?a=1&b=%2F", "http", 301, "https://freejek.org/driver?a=1&b=%2F"},
		{"HEAD", "http://freejek.org/", "http", 301, "https://freejek.org/"},
		{"GET", "http://FREEJEK.org:8080/d/a%2Fb", "http", 301, "https://freejek.org/d/a%2Fb"}, // another port Cloudflare answers on
		{"GET", "http://freejek.org//evil.example/x", "http", 301, "https://freejek.org//evil.example/x"},
		{"POST", "http://freejek.org/api/fj/driver", "http", 308, "https://freejek.org/api/fj/driver"},
		{"GET", "http://evil.example/api/health", "http", 204, ""},
		{"GET", "http://staging.freejek.org/api/health", "http", 204, ""}, // not this server's address
		{"GET", "http://freejek.org/api/health", "https", 204, ""},
		{"GET", "http://freejek.org/api/health", "", 204, ""},
		{"GET", "http://localhost:8090/api/health", "", 204, ""},
	} {
		req := httptest.NewRequest(c.method, c.url, nil)
		if c.proto != "" {
			req.Header.Set("X-Forwarded-Proto", c.proto)
		}
		r := s.send(req, "")
		h := r.raw.Header()
		if r.code != c.code || h.Get("Location") != c.location {
			t.Errorf("%s %s over %q: %d to %q, want %d to %q", c.method, c.url, c.proto, r.code, h.Get("Location"), c.code, c.location)
		}
		want := ""
		if c.proto == "https" {
			want = "max-age=31536000"
		}
		if got := h.Get("Strict-Transport-Security"); got != want {
			t.Errorf("%s %s over %q: Strict-Transport-Security %q, want %q", c.method, c.url, c.proto, got, want)
		}
	}
	s.f.cfg.Schema = "staging"
	req := httptest.NewRequest("GET", "http://staging.freejek.org/driver", nil)
	req.Header.Set("X-Forwarded-Proto", "http")
	if r := s.send(req, ""); r.code != 301 || r.raw.Header().Get("Location") != "https://staging.freejek.org/driver" {
		t.Errorf("the test site: %d %v", r.code, r.raw.Header())
	}
}

func TestSignIn(t *testing.T) {
	s := serve(t, Config{})
	u, tok := s.user("Rina", "")
	claims := jwt.MapClaims{"sub": u.Id, "aud": "authenticated", "role": "authenticated",
		"iss": s.f.cfg.SupabaseURL + "/auth/v1", "exp": time.Now().Add(time.Hour).Unix()}
	with := func(k string, v any) jwt.MapClaims {
		c := maps.Clone(claims)
		if c[k] = v; v == nil {
			delete(c, k)
		}
		return c
	}
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	sign := func(c jwt.MapClaims, kid string, key *ecdsa.PrivateKey) string {
		t := jwt.NewWithClaims(jwt.SigningMethodES256, c)
		t.Header["kid"] = kid
		str, _ := t.SignedString(key)
		return str
	}
	pub, _ := signer.PublicKey.Bytes()
	hs, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(pub) // the public key as an HMAC secret: the classic algorithm swap
	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	report := map[string]any{"kind": "nonsense"} // refused once signed in, so nothing is kept
	if r := s.post("/api/fj/reports", sign(claims, "test", signer), report); r.code != 400 {
		t.Fatalf("a good token: %d %v", r.code, r.body)
	}
	for what, tok := range map[string]string{
		"no token":           "",
		"junk":               "junk",
		"expired":            sign(with("exp", time.Now().Add(-time.Minute).Unix()), "test", signer),
		"no expiry":          sign(with("exp", nil), "test", signer),
		"another project":    sign(with("iss", "https://other.supabase.co/auth/v1"), "test", signer),
		"not signed in":      sign(with("role", "anon"), "test", signer),
		"another audience":   sign(with("aud", "other"), "test", signer),
		"someone else's key": sign(claims, "test", other),
		"an unknown key":     sign(claims, "next", other),
		"HMAC":               hs,
		"unsigned":           none,
		"nobody":             sign(with("sub", "00000000-0000-4000-8000-000000000000"), "test", signer),
		"not an id":          sign(with("sub", "1 or 1=1"), "test", signer),
	} {
		s.want(s.post("/api/fj/reports", tok, report), 401, what)
	}
	// A bad token on a public route is a guest, not an error.
	s.want(s.do("GET", "/api/fj/config", "junk", nil), 200, "config with a bad token")
	s.want(s.post("/api/fj/reports", tok, report), 400, "the harness's token")
}

func TestCORSAndLimits(t *testing.T) {
	s := serve(t, Config{})
	req := httptest.NewRequest("OPTIONS", "/api/fj/quote", nil)
	req.Header.Set("Origin", "tauri://localhost")
	r := s.send(req, "")
	if h := r.raw.Header(); r.code != 204 || h.Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(h.Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Fatalf("preflight: %d %v", r.code, h)
	}
	if r := s.do("GET", "/api/fj/config", "", nil); r.raw.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("no CORS header on the API")
	}

	for pattern, want := range map[string]string{
		"POST /api/fj/trips":              "POST /api/fj/trips",
		"POST /api/fj/trips/{id}/message": "/api/",
		"GET /api/fj/places/search":       "/api/fj/places/",
		"GET /api/fj/share/{token}":       "/api/fj/share/",
		"GET /api/fj/quote":               "/api/",
		"GET /api/fj/stats":               "/api/",
	} {
		if got, _ := limitFor(pattern); got != want {
			t.Errorf("limitFor(%q) = %q, want %q", pattern, got, want)
		}
	}
	s.f.cfg.NoRateLimits = false
	for i := range 5 {
		s.want(s.post("/api/fj/error", "", map[string]string{"message": "boom"}), 204, "error report "+string(rune('1'+i)))
	}
	s.want(s.post("/api/fj/error", "", map[string]string{"message": "boom"}), 429, "a sixth error report in a minute")
	req = httptest.NewRequest("POST", "/api/fj/error", strings.NewReader(`{"message":"boom"}`))
	req.Header.Set("CF-Connecting-IP", "203.0.113.9")
	s.want(s.send(req, ""), 204, "another visitor")
	l := &limiter{hits: map[string]*window{}}
	if !l.allow("k", rule{1, time.Millisecond}) || l.allow("k", rule{1, time.Millisecond}) {
		t.Fatal("a window of one")
	}
	time.Sleep(2 * time.Millisecond)
	if !l.allow("k", rule{1, time.Millisecond}) {
		t.Fatal("a new window")
	}
}
