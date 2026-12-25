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
