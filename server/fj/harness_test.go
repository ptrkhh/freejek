package fj

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/ptrkhh/freejek/server/store"
	"github.com/ptrkhh/freejek/server/store/storetest"
)

func TestMain(m *testing.M) { os.Exit(storetest.Main(m)) }

// signer signs test tokens, as Supabase Auth would.
var signer, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

type server struct {
	t   *testing.T
	app *store.DB
	h   http.Handler
	f   *fj

	mu    sync.Mutex
	files map[string]string // "bucket/path" -> content type, in the stand-in for Supabase Storage
}

// serve starts the API on a database of its own, with a stand-in for Supabase's signing keys and Storage.
func serve(t *testing.T, cfg Config) *server { return serveOn(t, storetest.DB(t), cfg) }

func serveOn(t *testing.T, db *store.DB, cfg Config) *server {
	s := &server{t: t, app: db, files: map[string]string{}}
	supa := httptest.NewServer(http.HandlerFunc(s.supabase))
	t.Cleanup(supa.Close)
	cfg.SupabaseURL, cfg.SecretKey, cfg.NoRateLimits = supa.URL, "secret", true
	f, h, err := start(s.app, cfg)
	if err != nil {
		t.Fatal(err)
	}
	s.f, s.h = f, h
	// Before the database closes (cleanups run last-in first-out), end the searches still running, so none touches it after.
	t.Cleanup(func() {
		_, _ = s.app.Exec("update trips set status = 'cancelled' where status = 'requested'")
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			f.kickAll()
			f.mu.Lock()
			n := len(f.kicks)
			f.mu.Unlock()
			if n == 0 {
				return
			}
		}
		t.Error("a search outlived its test")
	})
	return s
}

func (s *server) supabase(w http.ResponseWriter, r *http.Request) {
	object, isObject := strings.CutPrefix(r.URL.Path, "/storage/v1/object/")
	switch {
	case r.URL.Path == "/auth/v1/.well-known/jwks.json":
		b, _ := signer.PublicKey.Bytes() // 4, x, y
		b64 := base64.RawURLEncoding.EncodeToString
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{
			{"kid": "test", "kty": "EC", "crv": "P-256", "alg": "ES256", "x": b64(b[1:33]), "y": b64(b[33:])}}})
	case r.Header.Get("apikey") != "secret":
		w.WriteHeader(http.StatusUnauthorized)
	case strings.HasPrefix(object, "sign/") && r.Method == http.MethodPost:
		_ = json.NewEncoder(w).Encode(map[string]string{"signedURL": "/object/" + object + "?token=t"})
	case isObject && r.Method == http.MethodPost:
		s.mu.Lock()
		s.files[object] = r.Header.Get("Content-Type")
		s.mu.Unlock()
		_, _ = w.Write([]byte("{}"))
	case isObject && r.Method == http.MethodDelete:
		var b struct{ Prefixes []string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		s.mu.Lock()
		for _, p := range b.Prefixes {
			delete(s.files, object+"/"+p)
		}
		s.mu.Unlock()
		_, _ = w.Write([]byte("[]"))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// stored reports whether the stand-in Storage holds bucket/path.
func (s *server) stored(bucket, path string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.files[bucket+"/"+path]
	return ok && path != ""
}

// token signs an access token for a user, as Supabase Auth does on sign-in.
func (s *server) token(id string) string {
	t := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{"sub": id, "aud": "authenticated", "role": "authenticated",
		"iss": s.f.cfg.SupabaseURL + "/auth/v1", "exp": time.Now().Add(time.Hour).Unix()})
	t.Header["kid"] = "test"
	str, err := t.SignedString(signer)
	if err != nil {
		s.t.Fatal(err)
	}
	return str
}

type res struct {
	code int
	body map[string]any
	raw  *httptest.ResponseRecorder
}

func (s *server) send(req *http.Request, token string) res {
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return res{rec.Code, out, rec}
}

func (s *server) do(method, path, token string, body any) res {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	req.Header.Set("Content-Type", "application/json")
	return s.send(req, token)
}

func (s *server) post(path, token string, body any) res {
	return s.do(http.MethodPost, path, token, body)
}

// user signs someone up (Supabase's sign-up trigger makes their users row) and returns it with a token.
func (s *server) user(name, phone string) (*store.Record, string) {
	meta, _ := json.Marshal(map[string]any{"name": name})
	var id string
	email := strings.ReplaceAll(strings.ToLower(name), " ", ".") + "@test.local"
	if err := s.app.QueryRow("insert into auth.users (email, raw_user_meta_data) values ($1, $2) returning id::text", email, meta).Scan(&id); err != nil {
		s.t.Fatal(err)
	}
	u := s.record("users", id)
	u.Set("phone", phone)
	u.Set("share_phone", true)
	if err := s.app.Save(u); err != nil {
		s.t.Fatal(err)
	}
	return u, s.token(id)
}

func (s *server) record(table, id string) *store.Record {
	r, err := s.app.FindRecordById(table, id)
	if err != nil {
		s.t.Fatal(err)
	}
	return r
}

// pending waits until the driver has a pending offer and returns its id, or "" if none came within d.
func (s *server) pending(driver string, d time.Duration) string {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if o, err := s.app.FindFirstRecordByFilter("offers", "driver = {:d} and status = 'pending'", store.Params{"d": driver}); err == nil {
			return o.Id
		}
	}
	return ""
}

func (s *server) want(r res, code int, what string) {
	s.t.Helper()
	if r.code != code {
		s.t.Fatalf("%s: got %d %v, want %d", what, r.code, r.body, code)
	}
}

var (
	A = map[string]float64{"lat": -6.2, "lon": 106.82}  // Jakarta
	B = map[string]float64{"lat": -6.28, "lon": 106.82} // 8.9 km south: 14.8 km by the estimate, Rp 38.000
)

// driver adds an approved bike driver near A, with fields on top.
func (s *server) driver(name string, fields map[string]any) (*store.Record, string) {
	u, tok := s.user(name, "")
	d := store.NewRecord("drivers")
	d.Load(map[string]any{"user_id": u.Id, "status": "approved", "code": randomString(8, codeAlphabet), "vehicle_type": "bike",
		"vehicle_brand": "Honda", "vehicle_model": "Beat", "vehicle_color": "Hitam", "plate": "B 1234 XYZ",
		"location": store.GeoPoint{Lat: -6.201, Lon: 106.82}})
	d.Load(fields)
	if err := s.app.Save(d); err != nil {
		s.t.Fatal(err)
	}
	return d, tok
}

// rode gives a rider a ride that counts, so that their orders count as demand.
func (s *server) rode(rider string) {
	t := store.NewRecord("trips")
	t.Load(map[string]any{"rider": rider, "service": "bike", "status": "completed", "pickup": A, "dropoff": B, "fare": 8000, "payment": "cash"})
	if err := s.app.Save(t); err != nil {
		s.t.Fatal(err)
	}
}

// device subscribes a user to push with junk keys, so nothing is ever sent.
func (s *server) device(user string) {
	d := store.NewRecord("devices")
	d.Load(map[string]any{"user_id": user, "endpoint": "https://push.invalid/" + user, "p256dh": "x", "auth": "y"})
	if err := s.app.Save(d); err != nil {
		s.t.Fatal(err)
	}
}

func ago(d time.Duration) store.DateTime { return store.NowDateTime().Add(-d) }

// png is enough of one for the server to take it as a photo.
const png = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"

// signup sends the driver form: the fields given, and a photo for each file field named.
func (s *server) signup(token string, fields map[string]string, files ...string) res {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	for _, name := range files {
		part, _ := w.CreateFormFile(name, name+".png")
		_, _ = part.Write([]byte(png))
	}
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/fj/driver", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return s.send(req, token)
}

// vehicle is a complete driver form's fields.
func vehicle(plate string) map[string]string {
	return map[string]string{"vehicle_type": "bike", "vehicle_brand": "Honda", "vehicle_model": "Vario", "vehicle_color": "Putih", "plate": plate}
}

// approve is what staff do at /tim, without looking.
func (s *server) approve(driver string) {
	if _, err := s.app.Exec("update drivers set status = 'approved' where id = $1", driver); err != nil {
		s.t.Fatal(err)
	}
}

var errRollback = errors.New("rollback")

// as runs a statement as Supabase's API runs it for a signed-in user (row security and column rights apply),
// then rolls it back; it returns how many rows it changed or saw.
func (s *server) as(user, query string, args ...any) (int64, error) {
	var n int64
	err := s.app.RunInTransaction(func(tx *store.DB) error {
		if _, err := tx.Exec("select set_config('role', 'authenticated', true), set_config('request.jwt.claim.sub', $1, true)", user); err != nil {
			return err
		}
		var err error
		if n, err = tx.Exec(query, args...); err != nil {
			return err
		}
		return errRollback
	})
	if errors.Is(err, errRollback) {
		err = nil
	}
	return n, err
}
