package fj

import (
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
