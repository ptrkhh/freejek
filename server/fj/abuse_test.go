package fj

import (
	"testing"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

// north is the point so many meters north of p.
func north(p map[string]float64, meters float64) map[string]float64 {
	return map[string]float64{"lat": p["lat"] + meters/111195, "lon": p["lon"]}
}

// A ride counts towards ratings and the public numbers only if the driver's phone was at the pickup when it started
// and at the destination when it ended. If not, it still completes, and nobody loses the ride, the fare or a favorite.
func TestOnlyRealRidesCount(t *testing.T) {
	s := serve(t, Config{Wave: 5 * time.Second, SearchTimeout: time.Minute})
	d, dt := s.driver("Budi", nil)
	driver := d.GetString("user_id")
	near := north(A, 400) // a destination 400 m from the pickup
	const silent = "update trips set driver_location_at = now() - interval '3 minutes' where id = $1"
	const never = "update trips set driver_location = null, driver_location_at = null where id = $1"
	rides, counted, fares := 0, 0, 0.0
	for i, c := range []struct {
		name       string
		dropoff    map[string]float64
		start, end any // where the driver's phone says it is then, or the SQL for it saying nothing
		took       time.Duration
		counts     bool
	}{
		{"an ordinary ride", B, A, B, 25 * time.Minute, true},
		{"weak GPS, 400 m off at both ends", B, north(A, 400), north(B, 400), 25 * time.Minute, true},
		{"a short ride", near, A, near, 2 * time.Minute, true},
		{"a phone that shares no position", B, never, never, 25 * time.Minute, false},
		{"Google Maps in front until after the end", B, A, silent, 25 * time.Minute, false},
		{"GPS 2 km off at the pickup", B, north(A, 2000), B, 25 * time.Minute, false},
		{"a ride started from home", B, north(A, 5000), north(A, 5000), 25 * time.Minute, false},
		{"a ride that never left the pickup", B, A, A, 25 * time.Minute, false},
		{"two phones on a table between pickup and destination, GPS drifting", near, north(A, 180), north(A, 220), 5 * time.Minute, false},
		{"9 km in a few seconds", B, A, B, 0, false},
	} {
		rider, rt := s.user("Rider "+string(rune('A'+i)), "+62812000000"+string(rune('0'+i)))
		phone := func(id string, says any) {
			t.Helper()
			if q, ok := says.(string); ok {
				if _, err := s.app.Exec(q, id); err != nil {
					t.Fatal(err)
				}
				return
			}
			s.want(s.post("/api/fj/driver/ping", dt, says), 200, c.name+": ping")
		}
		s.want(s.post("/api/fj/driver/online", dt, map[string]any{"online": true, "lat": -6.201, "lon": 106.82}), 200, "going online")
		r := s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": c.dropoff, "fare": 99999})
		s.want(r, 200, c.name+": ordering")
		id, fare := r.body["id"].(string), r.body["fare"].(float64)
		s.want(s.post("/api/fj/offers/"+s.pending(driver, 3*time.Second)+"/accept", dt, nil), 200, c.name+": accepting")
		s.want(s.post("/api/fj/trips/"+id+"/arrive", dt, nil), 200, c.name+": arriving")
		phone(id, c.start)
		s.want(s.post("/api/fj/trips/"+id+"/start", dt, nil), 200, c.name+": starting")
		if _, err := s.app.Exec("update trips set started_at = $2 where id = $1", id, time.Now().Add(-c.took)); err != nil {
			t.Fatal(err)
		}
		phone(id, c.end)
		r = s.post("/api/fj/trips/"+id+"/complete", dt, nil)
		s.want(r, 200, c.name+": completing")
		if r.body["status"] != "completed" || r.body["fare"] != fare {
			t.Fatalf("%s: %v", c.name, r.body)
		}
		s.want(s.post("/api/fj/trips/"+id+"/rate", rt, map[string]any{"good": true, "favorite": true}), 204, c.name+": rider rating")
		s.want(s.post("/api/fj/trips/"+id+"/rate", dt, map[string]any{"good": true}), 204, c.name+": driver rating")

		rides++
		want := 0
		if c.counts {
			want, counted, fares = 1, counted+1, fares+fare
		}
		if u := s.record("users", rider.Id); u.GetInt("rating_count") != want || u.GetInt("rating_up") != want {
			t.Errorf("%s: the rider has %d ratings, want %d", c.name, u.GetInt("rating_count"), want)
		}
		if d := s.record("drivers", d.Id); d.GetInt("rating_count") != counted || d.GetInt("rating_up") != counted || d.GetInt("trip_count") != counted {
			t.Errorf("%s: the driver has %d ratings and %d trips, want %d", c.name, d.GetInt("rating_count"), d.GetInt("trip_count"), counted)
		}
		if st := s.do("GET", "/api/fj/stats", "", nil); st.body["trips"] != float64(counted) || st.body["fares"] != fares {
			t.Errorf("%s: public numbers %v, want %d trips and %v", c.name, st.body, counted, fares)
		}
		// What the driver's earnings page reads, and what the rider keeps.
		if n, err := s.as(driver, "select fare from trips where driver = $1 and status = 'completed'", driver); n != int64(rides) || err != nil {
			t.Errorf("%s: the driver sees earnings from %d rides, want %d (%v)", c.name, n, rides, err)
		}
		if _, err := s.app.FindFirstRecordByFilter("favorites", "user_id = {:u}", store.Params{"u": rider.Id}); err != nil {
			t.Errorf("%s: the favorite wasn't saved", c.name)
		}
	}
}

// Accounts that never took a ride can't raise the fare, however many order.
func TestFakeOrdersDontRaiseFares(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Minute})
	var riders []string
	for i := range 4 {
		u, tok := s.user("Fake "+string(rune('A'+i)), "+62812000000"+string(rune('0'+i)))
		s.want(s.post("/api/fj/trips", tok, map[string]any{"pickup": A, "dropoff": B, "fare": 99999}), 200, "a fake order")
		riders = append(riders, u.Id)
	}
	bike := func() map[string]any {
		t.Helper()
		q := s.post("/api/fj/quote", "", map[string]any{"pickup": A, "dropoff": B})
		s.want(q, 200, "quote")
		return q.body["options"].([]any)[0].(map[string]any)
	}
	if q := bike(); q["surge"] != 0.0 || q["riders_waiting"] != 0.0 {
		t.Fatalf("four accounts without a ride raised the fare: %v", q)
	}
	s.rode(riders[0])
	if _, err := s.app.Exec("update trips set counted = false where status = 'completed'"); err != nil {
		t.Fatal(err)
	}
	if q := bike(); q["surge"] != 0.0 {
		t.Fatalf("a ride that doesn't count made an account raise the fare: %v", q)
	}
	s.rode(riders[1]) // a real rider among them
	if q := bike(); q["surge"] == 0.0 || q["riders_waiting"] != 1.0 {
		t.Fatalf("a real rider waiting with no driver free should raise the fare: %v", q)
	}
}

// An account that keeps costing drivers the ride to the pickup waits before it orders again.
func TestCancelCap(t *testing.T) {
	s := serve(t, Config{Wave: 5 * time.Second, SearchTimeout: time.Minute})
	rider, rt := s.user("Rina", "+6281234567890")
	d, dt := s.driver("Budi", map[string]any{"online": true, "location_at": ago(0)})
	order := func(what string) string {
		t.Helper()
		r := s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": 99999})
		s.want(r, 200, what)
		return r.body["id"].(string)
	}
	act := func(tok, trip, action string) {
		t.Helper()
		s.want(s.post("/api/fj/trips/"+trip+"/"+action, tok, map[string]any{"reason": "x"}), 200, action)
	}
	accept := func() {
		t.Helper()
		s.want(s.post("/api/fj/offers/"+s.pending(d.GetString("user_id"), 3*time.Second)+"/accept", dt, nil), 200, "accepting")
	}

	// Free, however often: before a driver accepts, and once a driver has handed the order back.
	for range cancelCap + 1 {
		act(rt, order("ordering after cancelling a search"), "cancel")
	}
	for range cancelCap + 1 {
		id := order("ordering after a driver handed the order back")
		accept()
		act(dt, id, "cancel")
		act(rt, id, "cancel")
	}

	// A driver is on the way: the rider can always cancel, and orders again, up to the cap. Not showing up counts too.
	for i := range cancelCap {
		id := order("ordering below the cap")
		accept()
		if i > 0 {
			act(rt, id, "cancel")
			continue
		}
		act(dt, id, "arrive")
		if _, err := s.app.Exec("update trips set arrived_at = now() - interval '5 minutes' where id = $1", id); err != nil {
			t.Fatal(err)
		}
		act(dt, id, "cancel")
	}
	r := s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": 99999})
	s.want(r, 429, "ordering past the cap")
	data, _ := r.body["data"].(map[string]any)
	str, _ := data["until"].(string)
	until, err := time.Parse(time.RFC3339, str)
	if wait := time.Until(until); r.body["code"] != "too_many_cancels" || err != nil || wait > cancelWindow+time.Minute || wait < cancelWindow-time.Minute || until.Second() != 0 {
		t.Fatalf("the rider isn't told when they can order again: %v", r.body)
	}
	_, other := s.user("Sari", "+6281234567891")
	r = s.post("/api/fj/trips", other, map[string]any{"pickup": A, "dropoff": B, "fare": 99999})
	s.want(r, 200, "someone else ordering")
	act(other, r.body["id"].(string), "cancel")

	// Once the oldest of them is out of the window, the rider orders again.
	if _, err := s.app.Exec("update trips set cancelled_at = cancelled_at - $2::interval where rider = $1 and cancelled_by = 'driver'", rider.Id, cancelWindow); err != nil {
		t.Fatal(err)
	}
	order("ordering after the wait")
}
