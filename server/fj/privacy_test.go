package fj

import (
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

// Anyone may ask for quotes, so they must not give away where a driver or a waiting rider is.
func TestQuotesHidePositions(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Minute})
	d, _ := s.driver("Budi", map[string]any{"online": true, "location_at": ago(0), "location": store.GeoPoint{Lat: -6.2003, Lon: 106.8204}})
	quote := func(lat, lon float64) map[string]any {
		r := s.post("/api/fj/quote", "", map[string]any{"pickup": map[string]any{"lat": lat, "lon": lon}, "dropoff": B})
		s.want(r, 200, "quote")
		return r.body["options"].([]any)[0].(map[string]any)
	}
	same := func(what string, a, b map[string]any) {
		t.Helper()
		for _, k := range []string{"drivers_nearby", "riders_waiting", "pickup_eta_s"} {
			if a[k] != b[k] {
				t.Errorf("%s changes %s: %v, %v", what, k, a[k], b[k])
			}
		}
	}
	before := quote(-6.2, 106.82)
	if before["drivers_nearby"] != 1.0 {
		t.Fatalf("no driver nearby: %v", before)
	}
	same("asking from 400 m away", before, quote(-6.2035, 106.8235))
	d.Set("location", store.GeoPoint{Lat: -6.2041, Lon: 106.8162})
	if err := s.app.Save(d); err != nil {
		t.Fatal(err)
	}
	same("a driver moving 600 m", before, quote(-6.2, 106.82))

	// 3 km south of a waiting rider, where the count used to flip to the metre.
	rina, tok := s.user("Rina", "+6281234567890")
	s.rode(rina.Id)
	s.want(s.post("/api/fj/trips", tok, map[string]any{"pickup": A, "dropoff": B, "fare": 99999}), 200, "ordering")
	same("crossing the 3 km line", quote(-6.2269, 106.82), quote(-6.2271, 106.82))
}

// What a driver learns about a rider ends with the offer or the trip.
func TestDriversForgetRiders(t *testing.T) {
	s := serve(t, Config{Wave: 2 * time.Second, SearchTimeout: time.Minute})
	rider, rt := s.user("Rina Kartika Sari", "+6281234567890")
	d1, t1 := s.driver("Budi", map[string]any{"online": true, "location_at": ago(0)})
	u1 := d1.GetString("user_id")
	r := s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": 99999, "pickup_address": "Jl. Mawar 5", "dropoff_address": "Kantor", "pickup_note": "pagar hijau"})
	s.want(r, 200, "ordering")
	id, token := r.body["id"].(string), r.body["share_token"]
	r = s.post("/api/fj/offers/"+s.pending(u1, 2*time.Second)+"/accept", t1, nil)
	s.want(r, 200, "accepting")
	if r.body["rider_name"] != "Rina" {
		t.Fatalf("the driver sees %q, not just a first name", r.body["rider_name"])
	}
	chat := "/api/fj/trips/" + id + "/message"
	s.want(s.post(chat, rt, map[string]any{"text": "Saya sendirian di rumah"}), 200, "chatting with the first driver")

	// The driver hands the trip back: the link they saw stops working, and the next driver can't read their chat.
	r = s.post("/api/fj/trips/"+id+"/cancel", t1, map[string]any{"reason": "x"})
	s.want(r, 200, "handing the trip back")
	if r.body["share_token"] != "" {
		t.Fatal("the reply hands the new link to the driver who left")
	}
	if tr := s.record("trips", id); tr.GetString("share_token") == "" || tr.GetString("share_token") == token {
		t.Fatal("a driver who left can still follow the trip")
	}
	d2, t2 := s.driver("Dodi", map[string]any{"online": true, "location_at": ago(0)})
	u2 := d2.GetString("user_id")
	s.want(s.post("/api/fj/offers/"+s.pending(u2, 5*time.Second)+"/accept", t2, nil), 200, "the next driver accepting")
	s.want(s.post(chat, rt, map[string]any{"text": "Saya di depan"}), 200, "chatting with the next driver")
	const read = "select text from messages where trip = $1"
	if n, err := s.as(u2, read, id); n != 1 || err != nil {
		t.Fatalf("the next driver reads %d messages, want only the one sent to them (%v)", n, err)
	}
	if n, _ := s.as(rider.Id, read, id); n != 2 {
		t.Fatalf("the rider reads %d messages, want both", n)
	}

	// An offer can be read for a minute after it ends, so the app sees how, and then no more.
	const offers = "select id from offers where trip = $1"
	if n, _ := s.as(u1, offers, id); n != 1 {
		t.Fatal("an offer that just ended is gone at once")
	}
	if _, err := s.app.Exec("alter table offers disable trigger touch"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.app.Exec("update offers set updated = now() - interval '2 minutes'"); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.as(u1, offers, id); n != 0 {
		t.Fatal("a driver can still read an old offer, and the rider's address in it")
	}

	// The rider deletes their account: nothing on the trip says where they live.
	s.want(s.post("/api/fj/trips/"+id+"/cancel", rt, map[string]any{"reason": "x"}), 200, "cancelling")
	s.want(s.do("DELETE", "/api/fj/account", rt, nil), 204, "deleting the account")
	tr := s.record("trips", id)
	for _, k := range []string{"rider", "rider_name", "pickup_address", "dropoff_address", "pickup_note", "route"} {
		if tr.GetString(k) != "" {
			t.Errorf("%s outlived the account: %q", k, tr.GetString(k))
		}
	}
	if p := tr.GetGeoPoint("dropoff"); p != coarse(p) {
		t.Errorf("the exact dropoff outlived the account: %v", p)
	}
	for _, table := range []string{"messages", "offers"} {
		if n, _ := s.app.CountRecords(table, "trip = {:t}", store.Params{"t": id}); n != 0 {
			t.Errorf("%d %s outlived the account", n, table)
		}
	}
}

// Once a rider deletes their account, no table says exactly where they were, went or live.
func TestNoExactPointOutlivesRider(t *testing.T) {
	s := serve(t, Config{Wave: 2 * time.Second, SearchTimeout: time.Minute})
	home, work := map[string]any{"lat": -6.201234, "lon": 106.821234}, map[string]any{"lat": -6.281234, "lon": 106.831234}
	rider, rt := s.user("Rina", "+6281234567890")
	d, dt := s.driver("Budi", map[string]any{"online": true, "location_at": ago(0)})
	if _, err := s.app.Exec("insert into places (user_id, kind, address, location) values ($1, 'home', 'Jl. Mawar 5', $2)", rider.Id, home); err != nil {
		t.Fatal(err)
	}
	r := s.post("/api/fj/trips", rt, map[string]any{"pickup": home, "dropoff": work, "fare": 99999, "pickup_address": "Jl. Mawar 5"})
	s.want(r, 200, "ordering")
	id := r.body["id"].(string)
	s.want(s.post("/api/fj/offers/"+s.pending(d.GetString("user_id"), 2*time.Second)+"/accept", dt, nil), 200, "accepting")
	s.want(s.post("/api/fj/trips/"+id+"/message", rt, map[string]any{"text": "Jl. Mawar 5, pagar hijau"}), 200, "chatting")
	for _, step := range []struct {
		at     map[string]any
		action string
	}{{home, "arrive"}, {home, "start"}, {work, "complete"}} {
		s.want(s.post("/api/fj/driver/ping", dt, step.at), 200, "ping")
		s.want(s.post("/api/fj/trips/"+id+"/"+step.action, dt, nil), 200, step.action)
	}
	s.want(s.post("/api/fj/trips/"+id+"/rate", rt, map[string]any{"good": true, "favorite": true}), 204, "rating")

	// exact lists the tables with a row that has one of those points or the address. drivers has the driver's own last
	// position, until their next one.
	exact := func() (found []string) {
		t.Helper()
		var tables []string
		if err := s.app.QueryRow("select array_agg(table_name::text order by table_name) from information_schema.tables where table_schema = 'public' and table_type = 'BASE TABLE' and table_name <> 'drivers'").Scan(&tables); err != nil {
			t.Fatal(err)
		}
		for _, table := range tables {
			if n, err := s.app.CountRecords(table, "to_jsonb("+table+")::text ~ '\\.[0-9]{2}1234[^0-9]|Mawar'"); err != nil {
				t.Fatal(err)
			} else if n > 0 {
				found = append(found, table)
			}
		}
		return
	}
	if got := exact(); !slices.Equal(got, []string{"messages", "offers", "places", "trips"}) {
		t.Fatalf("before: %v", got)
	}
	s.want(s.do("DELETE", "/api/fj/account", rt, nil), 204, "deleting the account")
	if got := exact(); got != nil {
		t.Errorf("exact points or the address are still in %v: %v", got, s.record("trips", id))
	}
}

// A trip someone reported keeps its details, so staff can still act on it.
func TestReportedTripKeepsDetails(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Minute})
	_, rt := s.user("Rina", "+6281234567890")
	r := s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": 99999, "pickup_address": "Jl. Mawar 5"})
	s.want(r, 200, "ordering")
	id := r.body["id"].(string)
	s.want(s.post("/api/fj/reports", rt, map[string]any{"kind": "safety", "trip": id, "text": "x"}), 200, "reporting")
	s.want(s.post("/api/fj/trips/"+id+"/cancel", rt, map[string]any{"reason": "x"}), 200, "cancelling")
	s.want(s.do("DELETE", "/api/fj/account", rt, nil), 204, "deleting the account")
	if tr := s.record("trips", id); tr.GetString("pickup_address") != "Jl. Mawar 5" || tr.GetString("rider") != "" {
		t.Fatalf("a reported trip: %q, rider %q", tr.GetString("pickup_address"), tr.GetString("rider"))
	}
}

// Drivers hear about their application, and documents of people who weren't approved don't stay either.
func TestReviewAndDocuments(t *testing.T) {
	s := serve(t, Config{})
	d, _ := s.driver("Budi", map[string]any{"status": "pending", "ktp": "a/k.jpg", "selfie": "a/s.jpg"})
	told := func() string { return s.record("drivers", d.Id).GetString("told") }
	s.f.sweep()
	if told() != "pending" || s.record("drivers", d.Id).GetString("ktp") == "" {
		t.Fatal("a fresh application lost its KTP, or its status wasn't noted")
	}
	if _, err := s.app.Exec("update drivers set status = 'rejected' where id = $1", d.Id); err != nil {
		t.Fatal(err)
	}
	s.f.sweep()
	if told() != "rejected" || s.record("drivers", d.Id).GetString("ktp") == "" {
		t.Fatal("a rejected driver wasn't told, or can't fix the application without sending the KTP again")
	}
	if _, err := s.app.Exec("alter table drivers disable trigger touch"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.app.Exec("update drivers set updated = now() - interval '31 days'"); err != nil {
		t.Fatal(err)
	}
	s.f.sweep()
	if r := s.record("drivers", d.Id); r.GetString("ktp") != "" || r.GetString("selfie") != "" {
		t.Fatal("a rejected driver's KTP is kept for good")
	}
}

// Staff checked an approved driver's name against their KTP, so the driver can't change it afterwards.
func TestDriverNameAndPlaces(t *testing.T) {
	s := serve(t, Config{})
	d, _ := s.driver("Budi", nil)
	u := d.GetString("user_id")
	if _, err := s.as(u, "update users set name = 'Siti' where id = $1", u); err == nil {
		t.Fatal("an approved driver renamed themselves")
	}
	if n, err := s.as(u, "update users set name = 'Budi', locale = 'en' where id = $1", u); n != 1 || err != nil {
		t.Fatalf("a driver can't change their other settings: %v", err)
	}
	if _, err := s.app.Exec("update users set name = 'Budi S' where id = $1", u); err != nil {
		t.Fatalf("staff can't correct a name: %v", err)
	}
	rider, _ := s.user("Rina", "")
	if n, err := s.as(rider.Id, "update users set name = 'Rani' where id = $1", rider.Id); n != 1 || err != nil {
		t.Fatalf("a rider can't change their name: %v", err)
	}

	// The app writes places itself, so the table guards its size.
	if _, err := s.as(rider.Id, `insert into places (address, location) select 'x', '{"lat": -6, "lon": 106}' from generate_series(1, 50)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.as(rider.Id, `insert into places (address, location) select 'x', '{"lat": -6, "lon": 106}' from generate_series(1, 51)`); err == nil {
		t.Fatal("51 places")
	}
	if _, err := s.as(rider.Id, `insert into places (address, location) values ('x', jsonb_build_object('lat', -6, 'lon', 106, 'x', repeat('x', 1000)))`); err == nil {
		t.Fatal("an oversized location")
	}
}

// A rider paying by QRIS is only matched with drivers who have one.
func TestQRISOnlyWithQRIS(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: 10 * time.Second})
	_, rt := s.user("Rina", "+6281234567890")
	cash, _ := s.driver("Budi", map[string]any{"online": true, "location_at": ago(0)})
	qris, _ := s.driver("Dodi", map[string]any{"online": true, "location_at": ago(0), "qris": "d/q.png", "location": store.GeoPoint{Lat: -6.22, Lon: 106.82}})
	s.want(s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": 99999, "payment": "qris"}), 200, "ordering")
	if s.pending(qris.GetString("user_id"), 3*time.Second) == "" {
		t.Fatal("no offer for the driver with a QRIS")
	}
	if s.pending(cash.GetString("user_id"), 100*time.Millisecond) != "" {
		t.Fatal("a QRIS order went to a driver without one")
	}
}

func TestAccountLimits(t *testing.T) {
	s := serve(t, Config{})
	s.f.cfg.NoRateLimits = false
	_, tok := s.user("Rina", "")
	codes := map[int]int{}
	for range 8 {
		codes[s.post("/api/fj/reports", tok, map[string]any{"kind": "sos"}).code]++
	}
	if codes[200] != 5 || codes[429] != 3 {
		t.Fatalf("8 SOS at once: %v", codes)
	}
	ip := func(a string) string {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("CF-Connecting-IP", a)
		return clientIP(r)
	}
	if ip("2001:db8:1:2:3::4") != ip("2001:db8:1:2:ffff::1") || ip("2001:db8:1:2::1") == ip("2001:db8:1:3::1") || ip("203.0.113.9") != "203.0.113.9" {
		t.Fatal("IPv6 addresses should count per /64")
	}
}
