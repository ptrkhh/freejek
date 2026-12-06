package fj

import (
	"crypto/sha256"
	"encoding/base64"
	"io/fs"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
)

var inlineScript = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

// csp allows the app's own files, the map tiles, the inline boot script SvelteKit writes into index.html,
// and images from the hosts given (the donation QRIS may live elsewhere).
func csp(index []byte, images ...string) string {
	img := "'self' data: blob: https://tiles.openfreemap.org"
	for _, u := range images {
		if p, err := url.Parse(u); err == nil && p.Scheme == "https" && p.Host != "" {
			img += " https://" + p.Host
		}
	}
	scripts := "'self'"
	for _, m := range inlineScript.FindAllSubmatch(index, -1) {
		sum := sha256.Sum256(m[1])
		scripts += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	return strings.Join([]string{
		"default-src 'self'",
		"script-src " + scripts,
		"connect-src 'self' https://tiles.openfreemap.org",
		"img-src " + img,
		"style-src 'self' 'unsafe-inline'",
		"worker-src 'self' blob:",
		"child-src 'self' blob:",
		"font-src 'self'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}

// serveWeb serves the built web app. Hashed files are cached for a year; everything else is rechecked on every
// load, so a deploy reaches phones at once; unknown paths get index.html, since the app routes in the browser.
func (f *fj) serveWeb(r *router.Router[*core.RequestEvent]) error {
	site := os.DirFS(f.cfg.PublicDir)
	index, err := fs.ReadFile(site, "index.html")
	if err != nil {
		return err
	}
	policy := csp(index, f.cfg.DonationQRIS)
	immutable, err := fs.Sub(site, "_app/immutable")
	if err != nil {
		return err
	}
	hashed := apis.Static(immutable, false)
	r.GET("/_app/immutable/{path...}", func(e *core.RequestEvent) error {
		cache := "no-cache" // a file this build lacks, e.g. asked for by a newer index.html mid-deploy: don't let Cloudflare keep the 404
		if _, err := fs.Stat(immutable, e.Request.PathValue("path")); err == nil {
			cache = "public, max-age=31536000, immutable"
		}
		e.Response.Header().Set("Cache-Control", cache)
		return hashed(e)
	})
	page := apis.Static(site, true)
	r.GET("/{path...}", func(e *core.RequestEvent) error {
		h := e.Response.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "geolocation=(self), camera=(), microphone=(), payment=()")
		return page(e)
	})
	return nil
}
