package fj

import (
	"testing"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

// searching says how many searches are running.
func (s *server) searching() int {
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	return len(s.f.kicks)
}

// until waits up to 5 s for something to happen.
func (s *server) until(what string, ok func() bool) {
	s.t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			s.t.Fatal(what)
		}
	}
}

// The database is away for a moment, which ends the search: the next sweep starts it again.
func TestSearchSurvivesOutage(t *testing.T) {
	s := serve(t, Config{Wave: 300 * time.Millisecond, SearchTimeout: time.Minute})
	_, rider := s.user("Rina", "+6281234567890")
	first, _ := s.driver("Budi", map[string]any{"online": true, "location_at": ago(0)})
	r := s.post("/api/fj/trips", rider, map[string]any{"pickup": A, "dropoff": B, "fare": 99999})
	s.want(r, 200, "ordering")
	trip := r.body["id"].(string)
	offer := s.pending(first.GetString("user_id"), 3*time.Second)
	run := func(sql string) {
		t.Helper()
		if _, err := s.app.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	run("alter table trips rename to away; alter table offers rename to away2")
	s.until("the search went on without a database", func() bool { return s.searching() == 0 })
	run("alter table away rename to trips; alter table away2 rename to offers")
	if s.record("trips", trip).GetString("status") != "requested" || s.record("offers", offer).GetString("status") != "pending" {
		t.Fatal("the outage left nothing behind: this test tests nothing")
	}

	second, _ := s.driver("Dodi", map[string]any{"online": true, "location_at": ago(0)})
	s.f.sweep()
	if s.pending(second.GetString("user_id"), 3*time.Second) == "" {
		t.Error("the trip is still stranded after a sweep")
	}
	// An offer left open would keep its driver from every other order.
	run("update offers set expires_at = now() - interval '11 seconds' where id = '" + offer + "'")
	s.f.sweep()
	if st := s.record("offers", offer).GetString("status"); st != "expired" {
		t.Errorf("the offer the outage left open is %s, want expired", st)
	}
	if s.searching() != 1 {
		t.Errorf("%d searches for one trip", s.searching())
	}
}

// With nobody new left, whoever missed the offer is asked again after a pause; whoever said no is not.
func TestMissedOfferComesBack(t *testing.T) {
	const wave, limit = 200 * time.Millisecond, 4 * time.Second
	s := serve(t, Config{Wave: wave, SearchTimeout: limit})
	_, rider := s.user("Rina", "+6281234567890")
	order := func() string {
		t.Helper()
		r := s.post("/api/fj/trips", rider, map[string]any{"pickup": A, "dropoff": B, "fare": 99999})
		s.want(r, 200, "ordering")
		return r.body["id"].(string)
	}
	driver := func(name string) (id, tok string) {
		d, tok := s.driver(name, map[string]any{"online": true, "location_at": ago(0)})
		return d.GetString("user_id"), tok
	}
	asked := func(trip, driver string) []*store.Record {
		os, err := s.app.FindRecordsByFilter("offers", "trip = {:t} and driver = {:d}", "created", 0, 0, store.Params{"t": trip, "d": driver})
		if err != nil {
			t.Fatal(err)
		}
		return os
	}

	// The only driver misses it, and is asked again while the search lasts, no longer than it would have.
	budi, bt := driver("Budi")
	start := time.Now()
	trip := order()
	s.until("nobody was asked again", func() bool { return len(asked(trip, budi)) == 2 })
	os := asked(trip, budi)
	if gap := os[1].GetDateTime("created").Time().Sub(os[0].GetDateTime("updated").Time()); os[0].GetString("status") != "expired" || gap < missedPause*wave {
		t.Errorf("asked again %s after an offer now %s", gap, os[0].GetString("status"))
	}
	if n := s.record("trips", trip).GetInt("offered"); n != 1 {
		t.Errorf("the rider reads that %d drivers were asked, want 1", n)
	}
	s.want(s.post("/api/fj/offers/"+os[1].Id+"/decline", bt, nil), 200, "declining")
	s.until("the search didn't end", func() bool { return s.record("trips", trip).GetString("status") == "expired" })
	if took := time.Since(start); took > limit+3*wave {
		t.Errorf("the search took %s, want %s", took, limit)
	}
	if n := len(asked(trip, budi)); n != 2 {
		t.Errorf("a driver who said no was asked again: %d offers", n)
	}

	// Someone new goes before someone who missed it.
	trip = order()
	s.until("the first offer didn't end", func() bool { os := asked(trip, budi); return len(os) == 1 && os[0].GetString("status") == "expired" })
	dodi, _ := driver("Dodi")
	s.until("the new driver wasn't asked", func() bool { return len(asked(trip, dodi)) == 1 })
	if len(asked(trip, budi)) != 1 {
		t.Error("the driver who missed it went before a new one")
	}
	s.until("the first driver wasn't asked again", func() bool { return len(asked(trip, budi)) == 2 })
	s.want(s.post("/api/fj/offers/"+s.pending(budi, time.Second)+"/accept", bt, nil), 200, "accepting the second time")

	// Whoever took it and handed it back isn't asked again either, now that the pause is over.
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", bt, map[string]any{"reason": "x"}), 200, "handing back")
	s.until("the other driver wasn't asked again", func() bool { return len(asked(trip, dodi)) == 2 })
	time.Sleep(4 * missedPause * wave)
	if n := len(asked(trip, budi)); n != 2 {
		t.Errorf("a driver who handed it back was asked again: %d offers", n)
	}
}

// The live connection can miss a change, so every ping's reply says which trip the driver is on, if any.
func TestPingBringsTrip(t *testing.T) {
	s := serve(t, Config{Wave: 2 * time.Second, SearchTimeout: time.Minute})
	_, rider := s.user("Rina", "+6281234567890")
	d, driver := s.driver("Budi", map[string]any{"online": true, "location_at": ago(0)})
	ping := func(tok string) map[string]any {
		t.Helper()
		r := s.post("/api/fj/driver/ping", tok, A)
		s.want(r, 200, "ping")
		return r.body
	}
	none := func(when string) {
		t.Helper()
		if trip, ok := ping(driver)["trip"]; !ok || trip != nil {
			t.Errorf("%s: trip %v (said: %v), want null", when, trip, ok)
		}
	}
	none("before any trip")
	r := s.post("/api/fj/trips", rider, map[string]any{"pickup": A, "dropoff": B, "fare": 99999})
	s.want(r, 200, "ordering")
	id := r.body["id"].(string)
	s.want(s.post("/api/fj/offers/"+s.pending(d.GetString("user_id"), 3*time.Second)+"/accept", driver, nil), 200, "accepting")
	if trip, _ := ping(driver)["trip"].(map[string]any); trip["id"] != id || trip["status"] != "accepted" || trip["rider_name"] != "Rina" {
		t.Errorf("on a trip: %v", trip)
	}
	key := s.post("/api/fj/driver/key", driver, nil).body["key"].(string)
	if _, ok := ping(key)["trip"]; ok {
		t.Error("the Android service, which only needs notices, got the trip")
	}
	s.want(s.post("/api/fj/trips/"+id+"/cancel", rider, map[string]any{"reason": "x"}), 200, "cancelling")
	none("after the rider cancelled")
}

// A transaction that loses a race runs again, and what its first try did must not count: pushes about offers that don't
// exist, or a rider told that nobody came when a driver has just taken the trip.
func TestLostRacesLeaveNothing(t *testing.T) {
	s := serve(t, Config{Wave: time.Minute, SearchTimeout: time.Minute})
	rider, _ := s.user("Rina", "")
	var drivers []string
	for _, name := range []string{"Agus", "Budi", "Dodi"} {
		d, _ := s.driver(name, map[string]any{"online": true, "location_at": ago(0)})
		drivers = append(drivers, d.GetString("user_id"))
	}
	order := func(fields map[string]any) *store.Record {
		r := store.NewRecord("trips")
		r.Load(map[string]any{"rider": rider.Id, "service": "bike", "status": "requested", "pickup": A, "dropoff": B, "fare": 8000, "payment": "cash"})
		r.Load(fields)
		if err := s.app.Save(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	// meanwhile runs act while someone else's change to the trip is under way, which then goes through first.
	meanwhile := func(trip *store.Record, change string, act func()) {
		t.Helper()
		done := make(chan struct{})
		err := s.app.RunInTransaction(func(tx *store.DB) error {
			if _, err := tx.Exec("update trips set "+change+" where id = $1", trip.Id); err != nil {
				return err
			}
			go func() { defer close(done); act() }()
			s.until("nobody waits for the change", func() bool {
				var n int
				_ = s.app.QueryRow("select count(*) from pg_locks where not granted").Scan(&n)
				return n > 0
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		<-done
	}

	trip := order(nil)
	var ids []string
	meanwhile(trip, "pickup_note = 'depan gerbang'", func() { ids = s.f.offer(trip, 10, "", false, false) })
	if n, _ := s.app.CountRecords("offers", "status = 'pending'"); len(ids) != 3 || n != 3 {
		t.Errorf("%d offers were announced, %d made; want 3", len(ids), n)
	}

	expiring := order(nil)
	meanwhile(expiring, "status = 'accepted', driver = '"+drivers[0]+"'", func() { s.f.expire(expiring.Id) })
	silent := order(map[string]any{"status": "accepted", "driver": drivers[1], "accepted_at": ago(3 * time.Hour)})
	meanwhile(silent, "status = 'arrived', arrived_at = now()", func() { s.f.handBack(silent.Id) })
	stuck := order(map[string]any{"status": "arrived", "driver": drivers[2], "driver_name": "Dodi", "arrived_at": ago(2 * time.Hour)})
	meanwhile(stuck, "status = 'ongoing', started_at = now()", func() { s.f.closeStuck(stuck.Id, "arrived") })
	time.Sleep(200 * time.Millisecond) // notices are written in the background
	told, err := s.app.FindRecordsByFilter("notices", "", "", 0, 0)
	if err != nil || len(told) > 0 {
		t.Error("told of what didn't happen:", told, err)
	}
	if n := s.searching(); n > 0 {
		t.Error("looking for a driver for a trip that has one")
	}
}

// While the database is away nobody is told that they are signed out: the Android app's service would stop pinging for
// good, and its driver get no more orders. What needs no database goes on.
func TestOutageSignsNobodyOut(t *testing.T) {
	s := serve(t, Config{})
	d, tok := s.driver("Budi", map[string]any{"online": true})
	key := s.f.pingKey(d.GetString("user_id"), time.Now().Add(time.Hour))
	if _, err := s.app.Exec("alter table users rename to away; alter table drivers rename to away2"); err != nil {
		t.Fatal(err)
	}
	s.want(s.post("/api/fj/driver/ping", key, A), 500, "the service's ping")
	s.want(s.post("/api/fj/driver/ping", tok, A), 500, "the app's ping")
	s.want(s.post("/api/fj/driver/online", tok, nil), 500, "going online")
	s.want(s.do("GET", "/api/fj/config", tok, nil), 200, "the config")
}
