// Package fj is Freejek's ride-hailing API on PocketBase: fares, dispatch, the trip lifecycle, push and the web app.
// Clients read their own records through PocketBase's collection API and realtime, but every trip, offer and
// rating write goes through the routes registered here.
package fj

import (
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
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
	}
}

type fj struct {
	app   core.App
	cfg   Config
	web   *http.Client
	vapid struct{ Public, Private string }
	mu    sync.Mutex
	kicks map[string]chan struct{} // trip id -> its running search

	sweeping sync.Mutex
	warned   map[string]string // trip id -> the silence its driver was warned about
}

func Register(app core.App, cfg Config) { register(app, cfg) }

func register(app core.App, cfg Config) *fj {
	f := &fj{app: app, cfg: cfg, web: &http.Client{Timeout: 4 * time.Second}, kicks: map[string]chan struct{}{}}
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		if err := f.loadVAPID(); err != nil {
			return err
		}
		f.routes(se.Router)
		if cfg.PublicDir != "" {
			if err := f.serveWeb(se.Router); err != nil {
				return err
			}
		}
		f.resume()
		return se.Next()
	})
	app.OnRecordCreateRequest("drivers").BindFunc(f.guardDriver)
	app.OnRecordUpdateRequest("drivers").BindFunc(f.guardDriver)
	app.OnRecordUpdateRequest("users").BindFunc(keepRatings)
	app.OnRecordDeleteRequest("users").BindFunc(f.forgetUser)
	app.OnRecordAfterCreateSuccess("messages").BindFunc(f.chatPush)
	app.OnRecordAfterCreateSuccess("reports").BindFunc(f.reportPush)
	app.Cron().MustAdd("fj-sweep", "* * * * *", f.sweep)
	return f
}

func (f *fj) routes(r *router.Router[*core.RequestEvent]) {
	// PocketBase's dashboard sits at a fixed /_/; this is the address people remember.
	r.GET("/admin", func(e *core.RequestEvent) error { return e.Redirect(http.StatusFound, "/_/") })
	g := r.Group("/api/fj")
	g.GET("/config", f.config)
	g.GET("/places/search", f.placeSearch)
	g.GET("/places/reverse", f.placeReverse)
	g.POST("/quote", f.quote)
	g.GET("/share/{token}", f.share)
	g.POST("/count", f.count)
	g.POST("/error", f.clientError).Bind(apis.BodyLimit(16 << 10))
	g.GET("/stats", f.stats)
	g.GET("/d/{code}", f.driverLink)

	auth := apis.RequireAuth("users")
	g.POST("/trips", f.createTrip).Bind(auth)
	g.POST("/trips/{id}/{action}", f.tripAction).Bind(auth)
	g.POST("/offers/{id}/{action}", f.offerAction).Bind(auth)
	g.POST("/driver/online", f.driverOnline).Bind(auth)
	g.POST("/driver/ping", f.driverPing).Bind(auth)
	g.POST("/d/{code}", f.favoriteLink).Bind(auth)
	g.POST("/push", f.subscribe).Bind(auth)
	g.DELETE("/push", f.unsubscribe).Bind(auth)
}

func (f *fj) config(e *core.RequestEvent) error {
	out := map[string]any{
		"search":        f.cfg.PhotonURL != "",
		"routing":       f.cfg.ValhallaURL != "",
		"push_key":      f.vapid.Public,
		"offer_seconds": int(f.cfg.Wave.Seconds()),
		"mail":          f.app.Settings().SMTP.Enabled, // password resets need it
		"tariffs":       tariffs,
		"donation":      nil,
		"support":       nil,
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

// reply sends err as JSON if it is a *problem, and hands any other error to PocketBase.
func reply(e *core.RequestEvent, err error) error {
	p, ok := err.(*problem)
	if !ok {
		return err
	}
	return e.JSON(p.status, map[string]any{"status": p.status, "code": p.code, "message": p.code, "data": p.data})
}

func cut(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
