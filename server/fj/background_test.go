package fj

import (
	"strings"
	"testing"
	"time"
)

// The Android app's background service pings with its own key, which opens nothing else, and brings back the
// driver's notices, once each.
func TestBackgroundPing(t *testing.T) {
	s := serve(t, Config{Wave: 5 * time.Second, SearchTimeout: time.Minute})
	_, rt := s.user("Rina", "+6281234567890")
	s.want(s.post("/api/fj/driver/key", rt, nil), 404, "a rider asking for a key")
	d, dt := s.driver("Budi", map[string]any{"online": true, "location_at": ago(0)})
	r := s.post("/api/fj/driver/key", dt, nil)
	s.want(r, 200, "a driver asking for a key")
	key := r.body["key"].(string)

	const ping = "/api/fj/driver/ping"
	uid := d.GetString("user_id")
	_, sig, _ := strings.Cut(key[len(uid)+1:], ".")
	other, _ := s.driver("Agus", nil)
	for what, bad := range map[string]string{
		"no key":             "",
		"an expired key":     s.f.pingKey(uid, time.Now().Add(-time.Second)),
		"a stretched key":    uid + ".99999999999." + sig,
		"another's name":     other.GetString("user_id") + key[len(uid):],
		"a cut-off key":      key[:len(key)-1],
		"nothing but points": "..",
	} {
		s.want(s.post(ping, bad, A), 401, what)
	}
	s.want(s.post("/api/fj/driver/online", key, map[string]any{"online": false}), 401, "using the key elsewhere")

	notices := func() []any {
		t.Helper()
		r := s.post(ping, key, A)
		s.want(r, 200, "ping")
		if r.body["online"] != true || r.body["offer"] != nil {
			t.Fatalf("ping reply: %v", r.body)
		}
		return r.body["notices"].([]any)
	}
	if n := notices(); len(n) != 0 {
		t.Fatalf("notices before any order: %v", n)
	}
	s.want(s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": 99999, "pickup_address": "Jl. Mawar 5"}), 200, "ordering")
	var got []any
	for end := time.Now().Add(3 * time.Second); len(got) == 0 && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		got = notices()
	}
	if len(got) != 1 || got[0].(map[string]any)["tag"] != "offer" || !strings.Contains(got[0].(map[string]any)["body"].(string), "Jl. Mawar 5") {
		t.Fatalf("the offer didn't come with the ping: %v", got)
	}
	if n := notices(); len(n) != 0 {
		t.Fatalf("a notice came twice: %v", n)
	}
	s.f.post(uid, note{Tag: "late", Until: time.Now().Add(-time.Second)})
	if n := notices(); len(n) != 0 {
		t.Fatalf("a notice came after its time: %v", n)
	}
}
