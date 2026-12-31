// Package fj is Freejek's ride-hailing API: fares, dispatch, the trip lifecycle, push and the web app. The data
// lives in Supabase: the app reads its own rows and hears of changes there directly, but every trip, offer,
// rating, driver and chat write goes through the routes here, which check it.
package fj

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

type Config struct {
	PublicDir     string        // the built web app; empty = API only
	ValhallaURL   string        // road routing; empty = straight line × 1.5 + 1.5 km
	PhotonURL     string        // place search; empty = search off
	Wave          time.Duration // how long a driver has to answer an offer
	SearchTimeout time.Duration // how long to look for a driver before giving up
	DonationQRIS  string        // image URL of the yayasan's QRIS; both donation fields empty = donations off
	DonationBank  string        // e.g. "BCA 1234567890 a.n. Yayasan …"
	SupportWA     string        // support WhatsApp number, E.164
	SupportHours  string        // e.g. "08.00–20.00 WIB"
	APK           string        // where drivers download the Android app; empty = not offered
	SupabaseURL   string        // the Supabase project: sign-in keys and files
	SecretKey     string        // its secret API key, for files
	DatabaseURL   string        // its Postgres
	Mail          bool          // Supabase can send email, so password resets work
	Schema        string        // the app's tables: "" (public) live, "staging" on the test site, staging.freejek.org
	Closed        string        // what isn't open yet: "" nothing, "car" rides by car, "all" every ride and driver sign-up
	NoRateLimits  bool          // for tests
}

// testSite: this server runs the test site, whose data stays apart from the live site's in a schema of its own.
func (c Config) testSite() bool { return c.Schema != "" && c.Schema != "public" }

// closed reports whether rides with a service (car, else motorbike) aren't open yet, nor its driver sign-up. Any value
// but "car" closes everything, so a typo can't open what must stay closed; the app reads it the same way.
func (c Config) closed(service string) bool {
	return c.Closed == "car" && service == "car" || c.Closed != "" && c.Closed != "car"
}

// host is this server's public address.
func (c Config) host() string {
	if c.testSite() {
		return "staging.freejek.org"
	}
	return "freejek.org"
}

func ConfigFromEnv() Config {
	return Config{
		ValhallaURL:   strings.TrimRight(os.Getenv("FJ_VALHALLA_URL"), "/"),
		PhotonURL:     strings.TrimRight(os.Getenv("FJ_PHOTON_URL"), "/"),
		Wave:          15 * time.Second,
		SearchTimeout: 2 * time.Minute,
		DonationQRIS:  os.Getenv("FJ_DONATION_QRIS"),
		DonationBank:  os.Getenv("FJ_DONATION_BANK"),
		SupportWA:     os.Getenv("FJ_SUPPORT_WHATSAPP"),
		SupportHours:  os.Getenv("FJ_SUPPORT_HOURS"),
		APK:           os.Getenv("FJ_APK"),
		SupabaseURL:   strings.TrimRight(os.Getenv("SUPABASE_URL"), "/"),
		SecretKey:     os.Getenv("SUPABASE_SECRET_KEY"),
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		Mail:          os.Getenv("FJ_MAIL") == "1",
		Schema:        os.Getenv("FJ_SCHEMA"),
		Closed:        os.Getenv("FJ_CLOSED"),
	}
}

type fj struct {
	app    *store.DB
	cfg    Config
	web    *http.Client // maps and push: quick, or not at all
	files  *http.Client // uploads from phones can be slow
	keys   *keySet
	limits *limiter
	vapid  struct{ Public, Private string }
	mu     sync.Mutex
	kicks  map[string]chan struct{} // trip id -> its running search
	missed map[string]bool          // trips nobody took whose rider was told of a driver since, see tellMissed

	sweeping sync.Mutex
	warned   map[string]string // trip id -> what its driver was already warned about
	reminded string            // the day staff were last reminded of what waits

	unserved time.Time // when staff last heard of an order nobody took; under mu

	potongan atomic.Pointer[[]byte] // the page /potongan with the latest totals, see readCuts

	inboxMu sync.Mutex
	inbox   map[string]*inbox // user id -> notices for their Android app's next ping
}

// Start picks up the driver searches that were running, sweeps every minute until ctx ends, and returns the
// handler for the API and (if cfg.PublicDir is set) the web app.
func Start(ctx context.Context, db *store.DB, cfg Config) (http.Handler, error) {
	f, h, err := start(db, cfg)
	if err != nil {
		return nil, err
	}
	f.resume()
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				f.sweep()
			}
		}
	}()
	return h, nil
}

func start(db *store.DB, cfg Config) (*fj, http.Handler, error) {
	f := &fj{app: db, cfg: cfg, web: &http.Client{Timeout: 4 * time.Second}, files: &http.Client{Timeout: time.Minute},
		limits: &limiter{hits: map[string]*window{}}, kicks: map[string]chan struct{}{}, missed: map[string]bool{}}
	f.keys = &keySet{url: cfg.SupabaseURL + "/auth/v1/.well-known/jwks.json", client: f.web}
	if err := f.loadVAPID(); err != nil {
		return nil, nil, err
	}
	mux := http.NewServeMux()
	f.routes(mux)
	if cfg.PublicDir != "" {
		if err := f.serveWeb(mux); err != nil {
			return nil, nil, err
		}
	}
	return f, f.https(cors(mux)), nil
}

func (f *fj) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) { // not the web app's page
		_ = reply(&Event{Request: r, Response: w}, fail(http.StatusNotFound, "not_found"))
	})
	// Where staff do what /tim doesn't offer; this is the address people remember.
	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://supabase.com/dashboard/project/esnqhohwnphcyibqwotr", http.StatusFound)
	})
	const kb = 1 << 10
	public := func(pattern string, h handler) { f.handle(mux, pattern, false, 64*kb, h) }
	auth := func(pattern string, h handler) { f.handle(mux, pattern, true, 64*kb, h) }
	public("GET /api/fj/config", f.config)
	public("GET /api/fj/places/search", f.placeSearch)
	public("GET /api/fj/places/reverse", f.placeReverse)
	public("POST /api/fj/quote", f.quote)
	public("GET /api/fj/share/{token}", f.share)
	public("POST /api/fj/count", f.count)
	f.handle(mux, "POST /api/fj/error", false, 16*kb, f.clientError)
	public("GET /api/fj/stats", f.stats)
	public("GET /api/fj/d/{code}", f.driverLink)

	auth("POST /api/fj/trips", f.createTrip)
	auth("POST /api/fj/trips/{id}/message", f.sendMessage)
	auth("POST /api/fj/trips/{id}/{action}", f.tripAction)
	auth("POST /api/fj/offers/{id}/{action}", f.offerAction)
	auth("POST /api/fj/bookings", f.createBooking)
	auth("POST /api/fj/bookings/{id}/{action}", f.bookingAction)
	f.handle(mux, "POST /api/fj/driver", true, 40<<20, f.saveDriver) // six photos or scans
	auth("POST /api/fj/driver/online", f.driverOnline)
	public("POST /api/fj/driver/ping", f.driverPing) // signed in, or with a ping key
	auth("POST /api/fj/driver/key", f.driverKey)
	auth("POST /api/fj/d/{code}", f.favoriteLink)
	auth("POST /api/fj/reports", f.createReport)
	auth("POST /api/fj/push", f.subscribe)
	auth("DELETE /api/fj/push", f.unsubscribe)
	auth("DELETE /api/fj/account", f.deleteAccount)

	auth("GET /api/fj/staff", forStaff(f.staffList))
	auth("GET /api/fj/staff/drivers/{id}", forStaff(f.driverDocs))
	auth("POST /api/fj/staff/drivers/{id}", forStaff(f.reviewDriver))
	auth("POST /api/fj/staff/reports/{id}", forStaff(f.answerReport))
	auth("POST /api/fj/staff/suspend/{user}", forStaff(f.suspendDriver))
}

func (f *fj) config(e *Event) error {
	out := map[string]any{
		"search":        f.cfg.PhotonURL != "",
		"routing":       f.cfg.ValhallaURL != "",
		"push_key":      f.vapid.Public,
		"offer_seconds": int(f.cfg.Wave.Seconds()),
		"mail":          f.cfg.Mail, // password resets need it
		"tariffs":       tariffs,
		"closed":        f.cfg.Closed,
		"donation":      nil,
		"support":       nil,
		"apk":           f.cfg.APK,
	}
	if f.cfg.closed("car") {
		out["tariffs"] = map[string]any{"bike": tariffs["bike"]}
	}
	if f.cfg.DonationQRIS != "" || f.cfg.DonationBank != "" {
		out["donation"] = map[string]string{"qris": f.cfg.DonationQRIS, "bank": f.cfg.DonationBank}
	}
	if f.cfg.SupportWA != "" {
		out["support"] = map[string]string{"whatsapp": f.cfg.SupportWA, "hours": f.cfg.SupportHours}
	}
	return e.JSON(http.StatusOK, out)
}

// problem is an API error with a stable code the app translates; data adds details such as a suggested pickup.
type problem struct {
	status int
	code   string
	data   map[string]any
}

func (p *problem) Error() string { return p.code }

func fail(status int, code string) *problem { return &problem{status: status, code: code} }

// reply sends err as JSON if it is a *problem, and returns any other error for the route to send.
func reply(e *Event, err error) error {
	p, ok := err.(*problem)
	if !ok {
		return err
	}
	data := p.data
	if data == nil {
		data = map[string]any{}
	}
	return e.JSON(p.status, map[string]any{"status": p.status, "code": p.code, "message": p.code, "data": data})
}

func cut(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
