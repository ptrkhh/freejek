package fj

import (
	"testing"
	"time"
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
