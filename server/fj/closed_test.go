package fj

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ptrkhh/freejek/server/store"
)

// FJ_CLOSED: what may be ordered, quoted and signed up for with each value.
func TestClosed(t *testing.T) {
	dir := t.TempDir()
	index, err := os.ReadFile("../../src/app.html")
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "index.html"), index, 0o644)
	for _, c := range []struct {
		closed    string
		bike, car bool // open
	}{
		{"", true, true},
		{"car", true, false},
		{"all", false, false},
		{"yes", false, false}, // a typo must not open anything
	} {
		t.Run(c.closed, func(t *testing.T) {
			s := serve(t, Config{Closed: c.closed, PublicDir: dir})
			allowed := func(r res, open bool, what string) {
				t.Helper()
				if open && r.code != 200 || !open && (r.code != 403 || r.body["code"] != "not_open") {
					t.Errorf("%s: %d %v", what, r.code, r.body)
				}
			}
			if r := s.do("GET", "/api/fj/config", "", nil); r.body["closed"] != c.closed || (r.body["tariffs"].(map[string]any)["car"] != nil) != c.car {
				t.Errorf("config: %v", r.body)
			}

			// The motorbike fare always shows, also as a preview.
			q := s.post("/api/fj/quote", "", map[string]any{"pickup": A, "dropoff": B})
			s.want(q, 200, "a quote")
			var services []string
			for _, o := range q.body["options"].([]any) {
				services = append(services, o.(map[string]any)["service"].(string))
			}
			if !slices.Contains(services, "bike") || slices.Contains(services, "car") != c.car {
				t.Errorf("quoted %v", services)
			}

			for service, open := range map[string]bool{"": c.bike, "bike": c.bike, "car": c.car} {
				_, tok := s.user("Rina "+service, "+6281234567890")
				allowed(s.post("/api/fj/trips", tok, map[string]any{"pickup": A, "dropoff": B, "service": service, "fare": 999999}), open, "ordering "+service)
			}
			for service, open := range map[string]bool{"bike": c.bike, "car": c.car} {
				u, tok := s.user("Agus "+service, "+6281234567891")
				form := vehicle("B 4321 XYZ")
				form["vehicle_type"] = service
				files := len(s.files)
				allowed(s.signup(tok, form, "photo", "sim", "stnk", "ktp", "selfie"), open, "signing up with a "+service)
				if n, _ := s.app.CountRecords("drivers", "user_id = {:u}", store.Params{"u": u.Id}); (n == 1) != open || (len(s.files) > files) != open {
					t.Errorf("signing up with a %s left %d drivers and files %v", service, n, s.files)
				}
			}

			for _, page := range []string{"/", "/driver", "/tentang"} {
				if body := s.do("GET", page, "", nil).raw.Body.String(); strings.Contains(body, "belum dibuka") == c.bike {
					t.Errorf("%s: the link preview is wrong about being open", page)
				}
			}
		})
	}
}
