package fj

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

// hears waits for a notice to a user whose Android app is collecting, and returns its tag and page.
func (s *server) hears(user string, d time.Duration) string {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if got := s.f.collect(user); len(got) > 0 {
			return got[0].Tag + " " + got[0].URL
		}
	}
	return ""
}

// A driver whose regular orders while they are offline hears of it, wherever they are, and has time to come online.
func TestRegularOrdersWhileOffline(t *testing.T) {
	s := serve(t, Config{Wave: 300 * time.Millisecond, SearchTimeout: time.Second})
	_, rt := s.user("Rina", "+6281234567890")
	d, dt := s.driver("Budi", map[string]any{"location": nil}) // approved, never online
	budi := d.GetString("user_id")
	s.device(budi)
	s.want(s.post("/api/fj/d/"+d.GetString("code"), rt, nil), 204, "saving the driver")
	s.f.collect(budi)
	r := s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": 38000, "driver": budi})
	s.want(r, 200, "ordering")
	if got := s.hears(budi, time.Second); got != "wanted /driver" {
		t.Fatalf("the regular's driver heard %q", got)
	}
	time.Sleep(1200 * time.Millisecond) // past the usual search
	s.want(s.post("/api/fj/driver/online", dt, map[string]any{"online": true, "lat": -6.201, "lon": 106.82}), 200, "coming online")
	if s.pending(budi, time.Second) == "" {
		t.Fatal("no offer for the driver who came online for their regular")
	}
}

// An application sent back comes back to staff whatever the driver changed, without the old note.
func TestSentBackReturns(t *testing.T) {
	s := serve(t, Config{})
	_, tok := s.user("Agus", "+6281234567890")
	r := s.signup(tok, vehicle("B 4321 XYZ"), "photo", "sim", "stnk", "ktp", "selfie")
	s.want(r, 200, "signing up")
	id := r.body["id"].(string)
	if _, err := s.app.Exec("update drivers set status = 'rejected', note = 'KTP buram' where id = $1", id); err != nil {
		t.Fatal(err)
	}
	s.want(s.signup(tok, nil, "ktp"), 200, "a new KTP")
	if d := s.record("drivers", id); d.GetString("status") != "pending" || d.GetString("note") != "" {
		t.Fatalf("after a new KTP: %v", d)
	}
	// Meanwhile the link says to come back later, not that the driver is gone.
	if r := s.do("GET", "/api/fj/d/"+s.record("drivers", id).GetString("code"), "", nil); r.code != 404 || r.body["code"] != "driver_updating" {
		t.Fatalf("the link of a driver being checked: %d %v", r.code, r.body)
	}
}

// Staff can stop a driver at once; whoever reported hears the answer.
func TestStaffSuspendAndAnswer(t *testing.T) {
	s := serve(t, Config{})
	staff, st := s.user("Sari", "")
	if _, err := s.app.Exec("update users set staff = true where id = $1", staff.Id); err != nil {
		t.Fatal(err)
	}
	rider, rt := s.user("Rina", "+6281234567890")
	d, dt := s.driver("Budi", map[string]any{"online": true, "location_at": ago(0)})
	stop := "/api/fj/staff/suspend/" + d.GetString("user_id")
	s.want(s.post(stop, "", map[string]any{"note": "x"}), 401, "suspending signed out")
	s.want(s.post(stop, dt, map[string]any{"note": "x"}), 404, "a driver suspending")
	if r := s.post(stop, st, map[string]any{"note": " "}); r.code != 400 || field(r) != "note" {
		t.Fatalf("suspending without a reason: %d %v", r.code, r.body)
	}
	s.want(s.post(stop, st, map[string]any{"note": "Ngebut"}), 204, "suspending")
	if got := s.record("drivers", d.Id); got.GetString("status") != "suspended" || got.GetBool("online") || got.GetString("note") != "Ngebut" {
		t.Fatalf("suspended: %v", got)
	}
	s.want(s.post(stop, st, map[string]any{"note": "lagi"}), 409, "suspending twice")

	r := s.post("/api/fj/reports", rt, map[string]any{"kind": "lost_item", "text": "helm"})
	s.want(r, 200, "a report")
	s.f.collect(rider.Id)
	s.want(s.post("/api/fj/staff/reports/"+r.body["id"].(string), st, map[string]any{"reply": "Ada di driver."}), 204, "answering")
	if got := s.hears(rider.Id, time.Second); got != "report_reply /bantuan" {
		t.Fatalf("whoever reported heard %q", got)
	}
}

// A driver at the pickup who drives off without starting the ride is reminded, once.
func TestForgotToStart(t *testing.T) {
	s := serve(t, Config{})
	rider, _ := s.user("Rina", "+6281234567890")
	d, _ := s.driver("Budi", map[string]any{"told": "approved"})
	budi := d.GetString("user_id")
	trip := store.NewRecord("trips")
	trip.Load(map[string]any{"rider": rider.Id, "driver": budi, "service": "bike", "status": "arrived", "arrived_at": ago(11 * time.Minute),
		"accepted_at": ago(20 * time.Minute), "driver_location_at": ago(0), "pickup": A, "dropoff": B, "fare": 38000, "payment": "cash"})
	if err := s.app.Save(trip); err != nil {
		t.Fatal(err)
	}
	s.f.collect(budi)
	s.f.sweep()
	if got := s.hears(budi, time.Second); got != "start_ride /driver" {
		t.Fatalf("the driver heard %q", got)
	}
	s.f.sweep()
	if got := s.hears(budi, 300*time.Millisecond); got != "" {
		t.Fatalf("reminded again: %q", got)
	}
}

// kept waits for a person's list to have n notices and returns them, newest first, as "title|body|read".
func (s *server) kept(user string, n int) []string {
	s.t.Helper()
	var out []string
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		rows, err := s.app.FindRecordsByFilter("notices", "user_id = {:u}", "-created", 0, 0, store.Params{"u": user})
		if err != nil {
			s.t.Fatal(err)
		}
		if out = nil; len(rows) >= n {
			for _, r := range rows {
				out = append(out, r.GetString("title")+"|"+r.GetString("body")+"|"+strconv.FormatBool(r.GetBool("read")))
			}
			break
		}
	}
	if len(out) != n {
		s.t.Fatalf("%d notices, want %d: %q", len(out), n, out)
	}
	return out
}

// Whoever swiped a notification away finds it in the app, without the other person's name or address, for a month.
func TestNoticesAreKept(t *testing.T) {
	s := serve(t, Config{})
	rider, _ := s.user("Rina", "+6281234567890")
	d, _ := s.driver("Budi", nil)
	budi := d.GetString("user_id")
	s.f.notify(budi, "wanted", "/driver", time.Minute, "Rp 38.000", "Jalan Rahasia 7")
	if got := s.kept(budi, 1)[0]; !strings.HasPrefix(got, "Langganan Anda memesan · Rp 38.000|") || strings.Contains(got, "Rahasia") || !strings.HasSuffix(got, "|false") {
		t.Fatalf("a regular's order: %q", got)
	}
	s.f.notify(rider.Id, "accepted", "/", time.Minute, "Budi", "Honda Beat · B 1234 XYZ")
	if got := s.kept(rider.Id, 1)[0]; strings.Contains(got, "Budi") || strings.Contains(got, "1234") || !strings.HasSuffix(got, "|true") {
		t.Fatalf("a step of a ride: %q", got)
	}
	s.f.notify(rider.Id, "message", "/", time.Minute, "Budi", "Saya di depan")
	s.f.notify(rider.Id, "staff_sos", "/tim", time.Minute, "Budi")
	s.f.notify(rider.Id, "report_reply", "/bantuan", time.Minute, "Helmnya ketemu.")
	if got := s.kept(rider.Id, 2)[0]; got != "Laporanmu dijawab|Helmnya ketemu.|false" {
		t.Fatalf("an answer: %q", got)
	}
	time.Sleep(200 * time.Millisecond)
	s.kept(rider.Id, 2) // neither chat nor what is for staff
	if _, err := s.app.Exec("update notices set created = now() - interval '31 days' where user_id = $1 and url = '/'", rider.Id); err != nil {
		t.Fatal(err)
	}
	s.f.sweep()
	s.kept(rider.Id, 1)
}

// Staff open an application, the sweep runs, and their answer still counts.
func TestSweepLeavesApplicationsAlone(t *testing.T) {
	s := serve(t, Config{})
	_, tok := s.user("Agus", "+6281234567890")
	r := s.signup(tok, vehicle("B 4321 XYZ"), "photo", "sim", "stnk", "ktp", "selfie")
	s.want(r, 200, "signing up")
	id := r.body["id"].(string)
	check := func(when string) {
		t.Helper()
		before := s.record("drivers", id).GetDateTime("updated").Time()
		s.f.sweep()
		if after := s.record("drivers", id).GetDateTime("updated").Time(); !after.Equal(before) {
			t.Fatalf("the sweep changed %s", when)
		}
	}
	check("a new application")
	if _, err := s.app.Exec("update drivers set status = 'rejected', note = 'KTP buram' where id = $1", id); err != nil {
		t.Fatal(err)
	}
	s.f.sweep()
	s.want(s.signup(tok, nil, "ktp"), 200, "a new KTP")
	check("an application sent again")
}

// An order to pay by QRIS can't go to a regular driver who has none; the rider hears that at once.
func TestRegularWithoutQRIS(t *testing.T) {
	s := serve(t, Config{Wave: 200 * time.Millisecond, SearchTimeout: 300 * time.Millisecond})
	_, rt := s.user("Rina", "+6281234567890")
	d, _ := s.driver("Budi", nil)
	s.want(s.post("/api/fj/d/"+d.GetString("code"), rt, nil), 204, "saving the driver")
	order := map[string]any{"pickup": A, "dropoff": B, "fare": 38000, "payment": "qris", "driver": d.GetString("user_id")}
	if r := s.post("/api/fj/trips", rt, order); r.code != 400 || r.body["code"] != "driver_no_qris" {
		t.Fatalf("a QRIS order for a driver without: %d %v", r.code, r.body)
	}
	if _, err := s.app.Exec("update drivers set qris = 'x/qris.png' where id = $1", d.Id); err != nil {
		t.Fatal(err)
	}
	s.want(s.post("/api/fj/trips", rt, order), 200, "a QRIS order for a driver with one")
	// Offline and without push notifications, the driver at least finds it in the app.
	if got := s.kept(d.GetString("user_id"), 1)[0]; !strings.HasPrefix(got, "Langganan Anda memesan") {
		t.Fatalf("the regular's driver finds %q", got)
	}
}

// An order a driver let pass is in their list once, however often it came round; one they answered isn't.
func TestMissedOrderIsKept(t *testing.T) {
	s := serve(t, Config{Wave: 100 * time.Millisecond, SearchTimeout: 900 * time.Millisecond})
	_, rt := s.user("Rina", "+6281234567890")
	d, tok := s.driver("Budi", map[string]any{"online": true, "location_at": ago(0)})
	budi := d.GetString("user_id")
	order := map[string]any{"pickup": A, "dropoff": B, "fare": 38000, "pickup_address": "Jalan Rahasia 7"}
	s.want(s.post("/api/fj/trips", rt, order), 200, "ordering")
	time.Sleep(1200 * time.Millisecond)
	if n, _ := s.app.CountRecords("offers", "driver = {:d}", store.Params{"d": budi}); n < 2 {
		t.Fatalf("offered %d times: nothing to test", n)
	}
	if got := s.kept(budi, 1)[0]; !strings.HasPrefix(got, "Order terlewat · Rp") || strings.Contains(got, "Rahasia") {
		t.Fatalf("the driver finds %q", got)
	}
	s.want(s.post("/api/fj/trips", rt, order), 200, "ordering again")
	s.want(s.post("/api/fj/offers/"+s.pending(budi, time.Second)+"/decline", tok, nil), 200, "declining")
	time.Sleep(300 * time.Millisecond)
	s.kept(budi, 1)
}

// An order nobody took: staff learn where, without the street, and the rider hears once when a driver comes online near.
func TestNobodyTookIt(t *testing.T) {
	s := serve(t, Config{Wave: 50 * time.Millisecond, SearchTimeout: 200 * time.Millisecond})
	staff, st := s.user("Sari", "")
	if _, err := s.app.Exec("update users set staff = true where id = $1", staff.Id); err != nil {
		t.Fatal(err)
	}
	rider, rt := s.user("Rina", "+6281234567890")
	s.f.collect(staff.Id)
	s.f.collect(rider.Id)
	order := map[string]any{"pickup": A, "dropoff": B, "fare": 38000, "pickup_address": "Kos Rahasia, Jalan Rahasia 7, Menteng, Jakarta Pusat"}
	s.want(s.post("/api/fj/trips", rt, order), 200, "ordering")
	if got := s.hears(staff.Id, 2*time.Second); got != "staff_unserved /tim" {
		t.Fatalf("staff heard %q", got)
	}
	if got := s.hears(rider.Id, time.Second); got != "expired /" {
		t.Fatalf("the rider heard %q", got)
	}
	// On a busy day one alert per order would bury an SOS.
	other, ot := s.user("Rudi", "+6281234567891")
	s.f.collect(other.Id)
	s.want(s.post("/api/fj/trips", ot, order), 200, "a second order")
	if got := s.hears(other.Id, 2*time.Second); got != "expired /" {
		t.Fatalf("the second rider heard %q", got)
	}
	if got := s.hears(staff.Id, 300*time.Millisecond); got != "" {
		t.Fatalf("staff heard %q again at once", got)
	}
	r := s.do("GET", "/api/fj/staff", st, nil)
	if list := r.raw.Body.String(); !strings.Contains(list, `"area":"Menteng, Jakarta Pusat"`) || strings.Contains(list, "Rahasia") {
		t.Fatalf("staff read %s", list)
	}
	online := func(name string, lat float64) {
		t.Helper()
		_, tok := s.driver(name, map[string]any{"online": false})
		s.want(s.post("/api/fj/driver/online", tok, map[string]any{"online": true, "lat": lat, "lon": A["lon"]}), 200, "coming online")
	}
	online("Jauh", -6.5)
	if got := s.hears(rider.Id, 300*time.Millisecond); got != "" {
		t.Fatalf("a driver far away: the rider heard %q", got)
	}
	online("Budi", -6.201)
	if got := s.hears(rider.Id, time.Second); got != "driver_near /?lagi" {
		t.Fatalf("a driver near: the rider heard %q", got)
	}
	online("Agus", -6.202)
	if got := s.hears(rider.Id, 300*time.Millisecond); got != "" {
		t.Fatalf("a second driver: the rider heard %q again", got)
	}
}

func TestArea(t *testing.T) {
	for in, want := range map[string]string{"Monas, Jalan Silang, Gambir, Jakarta Pusat": "Gambir, Jakarta Pusat", "Monas, Jakarta": "Jakarta", "Jalan Rahasia 7": "?", "": "?"} {
		if got := area(in); got != want {
			t.Errorf("area(%q) = %q, want %q", in, got, want)
		}
	}
}
