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
	headTitle = regexp.MustCompile(`<title>[^<]*</title>`)
	headAbout = regexp.MustCompile(`<meta name="description"[^>]*>`)
	ogTitle   = regexp.MustCompile(`<meta property="og:title"[^>]*>`)
	ogAbout   = regexp.MustCompile(`<meta property="og:description"[^>]*>`)
)

// public are the pages for search engines, with the title and description they show. TestRoutes keeps it and appRoute in
// step with src/routes.
var public = map[string][2]string{
	"":             {"Freejek: ojek dan taksi online tanpa potongan", "Cek ongkos ojek dan taksi online untuk rutemu, tanpa pasang aplikasi dan tanpa akun. Seluruh ongkos yang kamu bayar untuk driver."},
	"driver":       {"Narik tanpa potongan di Freejek", "Seluruh ongkos untuk Anda. Tanpa iuran, tanpa saldo yang ditahan. Daftar jadi driver motor, atau driver mobil di Jabodetabek."},
	"tentang":      {"Tentang Freejek, ojek online nirlaba", "Kenapa Freejek tidak mengambil potongan dari ongkos driver, siapa yang menjalankannya, dan dari mana biayanya."},
	"bantuan":      {"Bantuan & keamanan di Freejek", "Yang perlu dilakukan dalam keadaan darurat, cara melapor, dan jawaban atas pertanyaan penumpang dan driver Freejek."},
	"transparansi": {"Transparansi Freejek: perjalanan, ongkos, dan keuangan", "Jumlah perjalanan, ongkos yang sampai utuh ke driver, dan catatan uang masuk dan keluar Freejek. Terbuka untuk siapa saja."},
	"donasi":       {"Dukung Freejek", "Freejek nirlaba dan tidak memotong ongkos driver. Begini cara membantu supaya tetap jalan."},
	"syarat":       {"Syarat Layanan Freejek", "Aturan memakai Freejek untuk penumpang dan driver, termasuk ongkos, pembatalan, dan keselamatan."},
	"privasi":      {"Kebijakan Privasi Freejek", "Data apa yang disimpan Freejek, untuk apa, berapa lama, dan cara menghapusnya."},
}

// appRoute says whether the app has a page there that isn't public: about one person, one driver or one trip.
var appRoute = regexp.MustCompile(`^(akun|masuk|notifikasi|pesanan|sandi|tim|riwayat(/[^/]+)?|driver/(daftar|pendapatan)|[ds]/[^/]+)$`).MatchString

// preview is index.html as search engines, WhatsApp and others should show a link to a page: they don't run the app, or
// not at once, so they see what the server writes.
func (f *fj) preview(index []byte, page string) []byte {
	title, about := public[page][0], public[page][1]
	closed := f.cfg.closed("bike")
	switch dir, rest, _ := strings.Cut(page, "/"); dir {
	case "d":
		if d, u, err := f.linked(rest); err == nil && !closed {
			name := firstName(u)
			ride := "ojek"
			if d.GetString("vehicle_type") == "car" {
				ride = "taksi"
			}
			title, about = "Pesan "+ride+" ke "+name, "Lewat Freejek, tanpa potongan: seluruh ongkos untuk "+name+"."
		}
	case "s":
		title, about = "Ikuti perjalanan ini di Freejek", "Lihat posisi driver di peta, tanpa perlu akun."
	case "driver":
		if closed {
			title, about = "Narik tanpa potongan di Freejek", "Perjalanan belum dibuka. Nanti seluruh ongkos untuk Anda, tanpa iuran dan tanpa saldo yang ditahan."
		}
	}
	if _, ok := public[page]; closed && (title == "" || ok && page != "driver") {
		title, about = "Freejek: ojek online tanpa potongan", "Perjalanan belum dibuka. Nanti ongkos yang kamu bayar 100% untuk driver."
	}
	if title == "" {
		return index
	}
	title, about = html.EscapeString(title), html.EscapeString(about)
	head := "<title>" + title + "</title>"
	if _, ok := public[page]; ok {
		head += `<link rel="canonical" href="https://freejek.org/` + page + `" />`
	}
	for _, x := range []struct {
		old *regexp.Regexp
		tag string
	}{
		{headTitle, head},
		{headAbout, `<meta name="description" content="` + about + `" />`},
		{ogTitle, `<meta property="og:title" content="` + title + `" />`},
		{ogAbout, `<meta property="og:description" content="` + about + `" />`},
	} {
		index = x.old.ReplaceAllLiteral(index, []byte(x.tag))
	}
	return index
}

// serveWeb serves the built web app. Hashed files are cached for a year; everything else is rechecked on every
// load, so a deploy reaches phones at once; other paths get index.html, since the app routes in the browser, with a 404
// where it has no page.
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
	headers := func(h http.Header) {
		h.Set("Content-Security-Policy", policy)
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "geolocation=(self), camera=(), microphone=(), payment=()")
		if f.cfg.testSite() {
			h.Set("X-Robots-Tag", "noindex") // so nobody finds the test site by search and signs up there
		}
	}
	tarif, err := tarifPage()
	if err != nil {
		return err
	}
	mux.HandleFunc("GET /tarif-ojol", func(w http.ResponseWriter, r *http.Request) {
		headers(w.Header())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(tarif)
	})
	f.readCuts()
	potongan := csp(*f.potongan.Load(), f.cfg.SupabaseURL) // lets its own script run; that never changes, only the totals do
	mux.HandleFunc("GET /potongan", func(w http.ResponseWriter, r *http.Request) {
		headers(w.Header())
		w.Header().Set("Content-Security-Policy", potongan)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(*f.potongan.Load())
	})
	mux.HandleFunc("GET /{path...}", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		headers(h)
		name := strings.TrimPrefix(path.Clean("/"+r.PathValue("path")), "/")
		if st, err := fs.Stat(site, name); err == nil && !st.IsDir() {
			files.ServeHTTP(w, r)
			return
		}
		h.Set("Content-Type", "text/html; charset=utf-8")
		if _, ok := public[name]; !ok {
			h.Set("X-Robots-Tag", "noindex")
			if !appRoute(name) {
				w.WriteHeader(http.StatusNotFound)
			}
		}
		_, _ = w.Write(f.preview(index, name))
	})
	return nil
}
