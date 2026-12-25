package fj

import (
	"crypto/sha256"
	"encoding/base64"
	"html"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
)

var inlineScript = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

// csp allows the app's own files, the map tiles, the inline boot script SvelteKit writes into index.html,
// Supabase (sign-in, data, live updates and drivers' photos), and images from the hosts given (the donation
// QRIS may live elsewhere).
func csp(index []byte, supabase string, images ...string) string {
	connect := "'self' https://tiles.openfreemap.org"
	if p, err := url.Parse(supabase); err == nil && p.Scheme == "https" && p.Host != "" {
		connect += " https://" + p.Host + " wss://" + p.Host
		images = append(images, supabase)
	}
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
		"connect-src " + connect,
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

var (
	ogTitle = regexp.MustCompile(`<meta property="og:title"[^>]*>`)
	ogAbout = regexp.MustCompile(`<meta property="og:description"[^>]*>`)
)

// preview is index.html as WhatsApp and others should show a link to a page: they don't run the app, so they only see
// what the server writes. Private pages, about one driver or one trip, stay out of search engines.
func (f *fj) preview(index []byte, page string) (body []byte, private bool) {
	var title, about string
	closed := f.cfg.closed("bike")
	switch dir, rest, _ := strings.Cut(page, "/"); dir {
	case "d":
		private = true
		if d, u, err := f.linked(rest); err == nil && !closed {
			name := firstName(u)
			ride := "ojek"
			if d.GetString("vehicle_type") == "car" {
				ride = "taksi"
			}
			title, about = "Pesan "+ride+" ke "+name, "Lewat Freejek, tanpa potongan: seluruh ongkos untuk "+name+"."
		}
	case "s":
		private = true
		title, about = "Ikuti perjalanan ini di Freejek", "Lihat posisi driver di peta, tanpa perlu akun."
	case "driver":
		title, about = "Narik tanpa potongan di Freejek", "Seluruh ongkos untuk Anda. Tanpa iuran, tanpa saldo yang ditahan."
		if closed {
			about = "Perjalanan belum dibuka. Nanti seluruh ongkos untuk Anda, tanpa iuran dan tanpa saldo yang ditahan."
		}
	}
	if title == "" && closed {
		title, about = "Freejek: ojek online tanpa potongan", "Perjalanan belum dibuka. Nanti ongkos yang kamu bayar 100% untuk driver."
	}
	if title == "" {
		return index, private
	}
	tag := func(name, text string) []byte {
		return []byte(`<meta property="og:` + name + `" content="` + html.EscapeString(text) + `" />`)
	}
	return ogAbout.ReplaceAllLiteral(ogTitle.ReplaceAllLiteral(index, tag("title", title)), tag("description", about)), private
}

// serveWeb serves the built web app. Hashed files are cached for a year; everything else is rechecked on every
// load, so a deploy reaches phones at once; unknown paths get index.html, since the app routes in the browser.
func (f *fj) serveWeb(mux *http.ServeMux) error {
	site := os.DirFS(f.cfg.PublicDir)
	index, err := fs.ReadFile(site, "index.html")
	if err != nil {
		return err
	}
	policy := csp(index, f.cfg.SupabaseURL, f.cfg.DonationQRIS)
	immutable, err := fs.Sub(site, "_app/immutable")
	if err != nil {
		return err
	}
	hashed := http.StripPrefix("/_app/immutable/", http.FileServerFS(immutable))
	mux.HandleFunc("GET /_app/immutable/{path...}", func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(immutable, r.PathValue("path")); err != nil {
			// A file this build lacks, e.g. asked for by a newer index.html mid-deploy: don't let Cloudflare keep the 404.
			// Not through the file server, whose errors drop Cache-Control (Go 1.23+).
			w.Header().Set("Cache-Control", "no-cache")
			http.Error(w, "404 page not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		hashed.ServeHTTP(w, r)
	})
	files := http.FileServerFS(site)
	mux.HandleFunc("GET /{path...}", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "geolocation=(self), camera=(), microphone=(), payment=()")
		if f.cfg.testSite() {
			h.Set("X-Robots-Tag", "noindex") // so nobody finds the test site by search and signs up there
		}
		if name := strings.TrimPrefix(path.Clean("/"+r.PathValue("path")), "/"); name != "" || f.cfg.closed("bike") { // closed: the home page's preview says so too
			if st, err := fs.Stat(site, name); err != nil || st.IsDir() { // no folder listings
				if _, err := fs.Stat(site, path.Join(name, "index.html")); err != nil || name == "" {
					body, private := f.preview(index, name)
					if private {
						h.Set("X-Robots-Tag", "noindex")
					}
					h.Set("Content-Type", "text/html; charset=utf-8")
					_, _ = w.Write(body)
					return
				}
			}
		}
		files.ServeHTTP(w, r)
	})
	return nil
}
