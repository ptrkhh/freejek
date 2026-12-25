package fj

import (
	"fmt"
	"testing"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

// Someone reported can't make themselves impossible to find while staff look into it.
func TestHeldAccounts(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Minute})
	remove := func(tok string) res { return s.do("DELETE", "/api/fj/account", tok, nil) }
	held := func(tok, code, what string) {
		t.Helper()
		if r := remove(tok); r.code != 409 || r.body["code"] != code {
			t.Errorf("%s: %d %v, want 409 %s", what, r.code, r.body["code"], code)
		}
	}
	// ride is a trip that ended ago, between a new rider and a new driver.
	n := 0
	ride := func(ended time.Duration) (id, rider, driver string) {
		t.Helper()
		n++
		r, rider := s.user(fmt.Sprint("Rina ", n), "")
		d, driver := s.driver(fmt.Sprint("Budi ", n), nil)
		trip := store.NewRecord("trips")
		trip.Load(map[string]any{"rider": r.Id, "driver": d.GetString("user_id"), "service": "bike", "status": "completed", "fare": 15000, "payment": "cash",
			"pickup": A, "dropoff": B, "accepted_at": ago(ended + time.Hour), "completed_at": ago(ended), "driver_name": "Budi"})
		if err := s.app.Save(trip); err != nil {
			t.Fatal(err)
		}
		return trip.Id, rider, driver
	}
	report := func(tok, trip, kind string) string {
		t.Helper()
		r := s.post("/api/fj/reports", tok, map[string]any{"kind": kind, "trip": trip})
		s.want(r, 200, "reporting")
		return r.body["id"].(string)
	}
	closed := func(id string) {
		t.Helper()
		if _, err := s.app.Exec("update reports set status = 'closed' where id = $1", id); err != nil {
			t.Fatal(err)
		}
	}
	const day = 24 * time.Hour

	// The rider has a week to report a driver.
	_, _, driver := ride(6 * day)
	r := remove(driver)
	data, _ := r.body["data"].(map[string]any)
	said, _ := data["until"].(string)
	until, _ := store.ParseDateTime(said)
	if left := time.Until(until.Time()); r.code != 409 || r.body["code"] != "recent_trip" || left < 23*time.Hour || left > 25*time.Hour {
		t.Errorf("a driver 6 days after a trip: %d %v", r.code, r.body)
	}
	_, _, driver = ride(8 * day)
	s.want(remove(driver), 204, "a driver 8 days after a trip")

	// A report holds the driver until staff close it, also when the rider who sent it is gone. It doesn't hold that rider.
	trip, rider, driver := ride(30 * day)
	id := report(rider, trip, "driver")
	held(driver, "open_report", "a reported driver")
	if s.record("trips", trip).GetString("driver_name") != "Budi" {
		t.Error("a refused deletion removed the driver's name")
	}
	s.want(remove(rider), 204, "the rider who reported")
	held(driver, "open_report", "a reported driver, the rider gone")
	closed(id)
	s.want(remove(driver), 204, "a driver whose report is closed")

	// The same for a rider the driver reported; one report about each other holds both.
	trip, rider, driver = ride(30 * day)
	id = report(driver, trip, "rider")
	held(rider, "open_report", "a reported rider")
	other := report(rider, trip, "safety")
	held(driver, "open_report", "a driver who reported and was reported")
	closed(id)
	closed(other)
	s.want(remove(rider), 204, "a rider whose report is closed")

	// A driver who came to the pickup and handed the order back is no longer on the trip, but is still held.
	_, rider = s.user("Rina", "+6281234567890")
	d, driver := s.driver("Budi", map[string]any{"online": true, "location_at": ago(0)})
	o := s.post("/api/fj/trips", rider, map[string]any{"pickup": A, "dropoff": B, "fare": 99999})
	s.want(o, 200, "ordering")
	trip = o.body["id"].(string)
	s.want(s.post("/api/fj/offers/"+s.pending(d.GetString("user_id"), 3*time.Second)+"/accept", driver, nil), 200, "accepting")
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", driver, map[string]any{"reason": "x"}), 200, "handing back")
	held(driver, "recent_trip", "a driver who just handed a trip back")
	if _, err := s.app.Exec("alter table offers disable trigger touch"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.app.Exec("update offers set updated = now() - interval '8 days'"); err != nil {
		t.Fatal(err)
	}
	report(rider, trip, "safety")
	held(driver, "open_report", "a reported driver who handed the trip back")
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", rider, map[string]any{"reason": "x"}), 200, "cancelling")
	s.want(remove(rider), 204, "the rider who reported that driver")
	held(driver, "open_report", "a reported driver who handed the trip back, the rider gone")
}
