package fj

import (
	"strings"
	"testing"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

// at is a booking's wall-clock time that long from now, in Jakarta.
func at(d time.Duration) string { return time.Now().Add(d).In(wib).Format(clockLayout) }

func booking(driver, when string) map[string]any {
	return map[string]any{"pickup": A, "dropoff": B, "pickup_address": "Jl. Mawar 5", "dropoff_address": "Stasiun Gambir",
		"pickup_note": "pagar hijau", "fare": 38000, "driver": driver, "at": when}
}

// regulars adds a rider with a regular driver, who is offline.
func (s *server) regulars() (rider, rt, driver, dt string) {
	r, rt := s.user("Rina Kartika", "+6281234567890")
	d, dt := s.driver("Budi Santoso", nil)
	s.want(s.post("/api/fj/d/"+d.GetString("code"), rt, map[string]any{}), 204, "saving the driver")
	return r.Id, rt, d.GetString("user_id"), dt
}

func (s *server) exec(query string, args ...any) {
	s.t.Helper()
	if _, err := s.app.Exec(query, args...); err != nil {
		s.t.Fatal(err)
	}
}

// told waits until someone has n notices whose title or body holds text.
func (s *server) told(user, text string, n int) {
	s.t.Helper()
	got := 0
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		got, _ = s.app.CountRecords("notices", "user_id = {:u} and position({:t} in title || ' ' || body) > 0", store.Params{"u": user, "t": text})
		if got == n && n > 0 {
			return
		}
	}
	if got != n {
		s.t.Fatalf("%d notices with %q, want %d", got, text, n)
	}
}

// A booking from the rider's question to a normal trip.
func TestBooking(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Minute})
	rider, rt, driver, dt := s.regulars()
	other, _ := s.driver("Agus", nil)
	const url = "/api/fj/bookings"

	s.want(s.post(url, "", booking(driver, at(8*time.Hour))), 401, "booking without an account")
	for what, c := range map[string]struct {
		body map[string]any
		code string
	}{
		"a driver who isn't a regular": {booking(other.GetString("user_id"), at(8*time.Hour)), "not_favorite"},
		"nobody":                       {booking("", at(8*time.Hour)), "not_favorite"},
		"half an hour ahead":           {booking(driver, at(30*time.Minute)), "too_soon"},
		"nine days ahead":              {booking(driver, at(9*24*time.Hour)), "too_far_ahead"},
		"no time":                      {booking(driver, "besok"), "bad_request"},
	} {
		if r := s.post(url, rt, c.body); r.code < 400 || r.body["code"] != c.code {
			t.Errorf("booking %s: %d %v, want %s", what, r.code, r.body["code"], c.code)
		}
	}
	low := booking(driver, at(8*time.Hour))
	low["fare"] = 20000
	if r := s.post(url, rt, low); r.body["code"] != "fare_changed" {
		t.Fatalf("booking below the fare: %v", r.body)
	}

	when := at(8 * time.Hour)
	r := s.post(url, rt, booking(driver, when))
	s.want(r, 200, "booking")
	id := r.body["id"].(string)
	if r.body["fare"] != 38000.0 || r.body["status"] != "asked" || r.body["utc_offset"] != 7.0 || r.body["driver_phone"] != "" {
		t.Fatalf("the booking: %v", r.body)
	}
	if again := s.post(url, rt, booking(driver, when)); again.body["id"] != id {
		t.Fatal("asking twice, e.g. after a lost reply, makes two bookings")
	}
	elsewhere := booking(driver, when)
	elsewhere["dropoff"] = map[string]float64{"lat": -6.25, "lon": 106.82}
	if r := s.post(url, rt, elsewhere); r.code != 409 || r.body["code"] != "already_booked" {
		t.Fatalf("the same driver and time, another destination: %d %v", r.code, r.body)
	}
	s.told(driver, "38.000", 1)

	// Who reads it: its two people, and the driver no longer than an offer.
	const read = "select id from bookings where id = $1"
	stranger, st := s.user("Sinta", "+6281234567899")
	for user, want := range map[string]int64{rider: 1, driver: 1, stranger.Id: 0} {
		if n, err := s.as(user, read, id); n != want || err != nil {
			t.Errorf("%d rows read, want %d (%v)", n, want, err)
		}
	}
	if _, err := s.as(rider, "update bookings set fare = 1 where id = $1", id); err == nil {
		t.Error("a rider can change the booking directly")
	}
	b := s.record("bookings", id)
	if b.GetString("rider_name") != "Rina" || b.GetString("rider_phone") != "" {
		t.Errorf("before the yes the driver sees %q, %q", b.GetString("rider_name"), b.GetString("rider_phone"))
	}

	s.want(s.post(url+"/"+id+"/accept", st, nil), 404, "a stranger accepting")
	s.want(s.post(url+"/"+id+"/accept", rt, nil), 403, "the rider accepting")
	s.want(s.post(url+"/"+id+"/depart", dt, nil), 409, "leaving before saying yes")
	s.want(s.post(url+"/"+id+"/accept", dt, nil), 200, "accepting")
	s.told(rider, "bisa menjemput", 1)
	if b = s.record("bookings", id); b.GetString("rider_phone") != "+6281234567890" {
		t.Error("the driver can't call a rider who shares their number")
	}
	if r := s.post(url+"/"+id+"/depart", dt, nil); r.body["code"] != "not_yet" {
		t.Fatalf("leaving 8 hours early: %d %v", r.code, r.body)
	}

	// An hour before, the driver sets out: from here it is a trip like any other.
	s.exec("update bookings set pickup_at = now() + interval '60 minutes' where id = $1", id)
	if r := s.post(url+"/"+id+"/depart", dt, nil); r.body["code"] != "go_online" {
		t.Fatalf("leaving while offline: %d %v", r.code, r.body)
	}
	s.want(s.post("/api/fj/driver/online", dt, map[string]any{"online": true, "lat": -6.2, "lon": 106.821}), 200, "going online")
	r = s.post(url+"/"+id+"/depart", dt, nil)
	s.want(r, 200, "leaving")
	trip := r.body["id"].(string)
	if r.body["status"] != "accepted" || r.body["driver"] != driver || r.body["fare"] != 38000.0 || r.body["plate"] != "B 1234 XYZ" ||
		r.body["pickup_note"] != "pagar hijau" || r.body["share_token"] == "" || r.body["rider_name"] != "Rina" {
		t.Fatalf("the trip: %v", r.body)
	}
	if b = s.record("bookings", id); b.GetString("status") != "departed" || b.GetString("trip") != trip || b.GetString("rider_phone") != "" {
		t.Fatalf("the booking after leaving: %s, trip %s", b.GetString("status"), b.GetString("trip"))
	}
	s.want(s.post(url+"/"+id+"/depart", dt, nil), 409, "leaving twice")

	// Early at the pickup: the rider isn't late before the time they asked for.
	s.want(s.post("/api/fj/trips/"+trip+"/arrive", dt, nil), 200, "arriving")
	s.exec("update trips set arrived_at = now() - interval '61 minutes' where id = $1", trip)
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", dt, nil), 409, "a no-show before the agreed time")
	s.f.sweep()
	if st := s.record("trips", trip).GetString("status"); st != "arrived" {
		t.Fatalf("closed before the agreed time: %s", st)
	}
	s.exec("update trips set pickup_at = now() - interval '5 minutes' where id = $1", trip)
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", dt, map[string]any{"reason": "x"}), 200, "a no-show after it")
}

// A driver who hands a booked trip back: the search goes on for the rider, without them, and still for the agreed time.
func TestBookingHandedBack(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Minute})
	rider, rt, driver, dt := s.regulars()
	id := s.post("/api/fj/bookings", rt, booking(driver, at(2*time.Hour))).body["id"].(string)
	s.want(s.post("/api/fj/bookings/"+id+"/accept", dt, nil), 200, "accepting")
	s.exec("update bookings set pickup_at = now() + interval '50 minutes'")
	s.want(s.post("/api/fj/driver/online", dt, map[string]any{"online": true, "lat": -6.2, "lon": 106.821}), 200, "going online")
	trip := s.post("/api/fj/bookings/"+id+"/depart", dt, nil).body["id"].(string)
	agus, at := s.driver("Agus", map[string]any{"online": true, "location_at": ago(0)})
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", dt, map[string]any{"reason": "x"}), 200, "handing it back")
	s.told(rider, "tetap untuk pukul "+s.record("trips", trip).GetDateTime("pickup_at").Time().In(wib).Format("15.04 MST"), 1)
	offer := s.pending(agus.GetString("user_id"), 3*time.Second)
	if offer == "" {
		t.Fatal("no other driver was asked")
	}
	if s.record("trips", trip).GetString("preferred_driver") != "" {
		t.Fatal("the rider still reads that the driver who gave it back is asked first")
	}
	if n, _ := s.app.CountRecords("offers", "driver = {:d} and status = 'pending'", store.Params{"d": driver}); n != 0 {
		t.Fatal("offered again to the driver who gave it back")
	}
	if s.record("offers", offer).GetDateTime("pickup_at").IsZero() {
		t.Fatal("the next driver doesn't read when the rider asked for them")
	}
	s.want(s.post("/api/fj/offers/"+offer+"/accept", at, nil), 200, "another driver accepting")
	s.want(s.post("/api/fj/trips/"+trip+"/arrive", at, nil), 200, "arriving early")
	s.exec("update trips set arrived_at = now() - interval '5 minutes' where id = $1", trip)
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", at, nil), 409, "a no-show before the agreed time")

	// Once the agreed time is past, a trip handed back is one for now.
	s.exec("update trips set status = 'accepted', pickup_at = now() - interval '1 minute' where id = $1", trip)
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", at, nil), 200, "handing it back late")
	if !s.record("trips", trip).GetDateTime("pickup_at").IsZero() {
		t.Fatal("still for a time that is past")
	}
}

// Nobody takes over a booked trip: the rider reads that it is off, for which time, and that they can search again.
func TestBookingNobodyElse(t *testing.T) {
	s := serve(t, Config{Wave: 100 * time.Millisecond, SearchTimeout: 300 * time.Millisecond})
	rider, rt, driver, dt := s.regulars()
	id := s.post("/api/fj/bookings", rt, booking(driver, at(2*time.Hour))).body["id"].(string)
	s.want(s.post("/api/fj/bookings/"+id+"/accept", dt, nil), 200, "accepting")
	s.exec("update bookings set pickup_at = now() + interval '80 minutes'")
	s.want(s.post("/api/fj/driver/online", dt, map[string]any{"online": true, "lat": -6.2, "lon": 106.821}), 200, "going online")
	trip := s.post("/api/fj/bookings/"+id+"/depart", dt, nil).body["id"].(string)
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", dt, nil), 200, "handing it back")
	s.told(rider, "Belum ada driver untuk pukul "+s.record("trips", trip).GetDateTime("pickup_at").Time().In(wib).Format("15.04 MST"), 1)
}

// What the minute sweep does with open bookings.
func TestBookingSweep(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Minute})
	rider, rt, driver, dt := s.regulars()
	staff, _ := s.user("Sari", "")
	s.exec("update users set staff = true where id = $1", staff.Id)
	s.device(staff.Id)
	book := func(yes bool) string {
		t.Helper()
		s.exec("delete from bookings")
		s.exec("delete from notices")
		r := s.post("/api/fj/bookings", rt, booking(driver, at(30*time.Hour)))
		s.want(r, 200, "booking")
		id := r.body["id"].(string)
		if yes {
			s.want(s.post("/api/fj/bookings/"+id+"/accept", dt, nil), 200, "accepting")
			s.told(rider, "bisa menjemput", 1)
		}
		return id
	}
	status := func(id string) string { t.Helper(); return s.record("bookings", id).GetString("status") }

	// No answer in time.
	id := book(false)
	s.f.sweep()
	if status(id) != "asked" {
		t.Fatal("ended before the driver had their time to answer")
	}
	s.exec("update bookings set answer_by = now() - interval '1 second'")
	s.f.sweep()
	if status(id) != "unanswered" {
		t.Fatalf("no answer: %s", status(id))
	}
	s.told(rider, "belum dijawab", 1)

	// Reminders, each once: an hour before, then half an hour before to the rider as well.
	id = book(true)
	s.exec("update bookings set reminded = 1, pickup_at = now() + interval '59 minutes'")
	s.f.sweep()
	s.f.sweep()
	s.told(driver, "ketuk Berangkat", 1)
	s.told(rider, "belum berangkat", 0)
	s.exec("update bookings set pickup_at = now() + interval '29 minutes'")
	s.f.sweep()
	s.f.sweep()
	s.told(driver, "ketuk Berangkat", 2)
	s.told(rider, "belum berangkat", 1)
	s.exec("update bookings set pickup_at = now() - interval '31 minutes'")
	s.f.sweep()
	if status(id) != "missed" {
		t.Fatalf("nobody came: %s", status(id))
	}
	s.told(rider, "Driver tidak berangkat", 1)
	s.told(driver, "tidak menekan Berangkat", 1)
	s.want(s.post("/api/fj/bookings/"+id+"/depart", dt, nil), 409, "leaving after it was given up")

	// The same, but the driver couldn't leave: the rider was on another ride.
	id = book(true)
	other := store.NewRecord("trips")
	other.Load(map[string]any{"rider": rider, "service": "bike", "status": "completed", "pickup": A, "dropoff": B, "fare": 8000, "payment": "cash",
		"accepted_at": ago(time.Hour), "completed_at": ago(5 * time.Minute)})
	if err := s.app.Save(other); err != nil {
		t.Fatal(err)
	}
	s.exec("update bookings set pickup_at = now() - interval '31 minutes'")
	s.f.sweep()
	if b := s.record("bookings", id); b.GetString("status") != "cancelled" || b.GetString("cancelled_by") != "rider" {
		t.Fatalf("the driver is blamed for a rider who was away: %s by %q", b.GetString("status"), b.GetString("cancelled_by"))
	}
	s.told(driver, "Penumpang membatalkannya", 1)
	s.told(rider, "Driver tidak berangkat", 0)

	// The official fare rises before the day; a fare inside the new band stays.
	id = book(true)
	s.f.sweep()
	if f := s.record("bookings", id).GetInt("fare"); f != 38000 {
		t.Fatalf("the fare moved by itself: %d", f)
	}
	old := tariffs["bike"]["II"]
	tariffs["bike"]["II"] = tariff{Min: 12000, MinKm: 4, PerKm: 3000, MaxMin: 14000, MaxPerKm: 3300}
	s.f.sweep()
	tariffs["bike"]["II"] = old
	if f := s.record("bookings", id).GetInt("fare"); f != 45000 {
		t.Fatalf("after the tariff changed: %d", f)
	}
	s.told(rider, "45.000", 1)
	s.told(driver, "45.000", 1)

	// A driver who may not drive any more. Being checked again costs nothing until the last hour.
	s.exec("update drivers set status = 'pending' where user_id = $1", driver)
	s.f.sweep()
	if status(id) != "accepted" {
		t.Fatal("cancelled while there was still time to be checked")
	}
	s.exec("update drivers set status = 'suspended' where user_id = $1", driver)
	s.f.sweep()
	if status(id) != "cancelled" {
		t.Fatalf("with a suspended driver: %s", status(id))
	}
	s.told(rider, "tidak jadi", 1)
	s.exec("update drivers set status = 'approved' where user_id = $1", driver)

	// Gone a week after the pickup, open ones never.
	s.exec("update bookings set pickup_at = now() - interval '8 days'")
	s.f.sweep()
	if n, _ := s.app.CountRecords("bookings", ""); n != 0 {
		t.Fatal("an old booking is kept, with where the rider lives")
	}
}

// Two bookings a driver can't both do, and orders that would make them late for one.
func TestBookingsThatClash(t *testing.T) {
	s := serve(t, Config{Wave: 300 * time.Millisecond, SearchTimeout: time.Minute})
	_, rt, driver, dt := s.regulars()
	book := func(d time.Duration) string {
		t.Helper()
		r := s.post("/api/fj/bookings", rt, booking(driver, at(d)))
		s.want(r, 200, "booking")
		return r.body["id"].(string)
	}
	first, close, later := book(5*time.Hour), book(5*time.Hour+30*time.Minute), book(8*time.Hour)
	s.want(s.post("/api/fj/bookings/"+first+"/accept", dt, nil), 200, "the first")
	if r := s.post("/api/fj/bookings/"+close+"/accept", dt, nil); r.body["code"] != "overlap" {
		t.Fatalf("half an hour later, 15 km away: %d %v", r.code, r.body)
	}
	s.want(s.post("/api/fj/bookings/"+later+"/accept", dt, nil), 200, "three hours later")
	if r := s.post("/api/fj/bookings", rt, booking(driver, at(20*time.Hour))); r.body["code"] != "too_many_bookings" {
		t.Fatalf("a fourth open booking: %d %v", r.code, r.body)
	}

	s.want(s.post("/api/fj/driver/online", dt, map[string]any{"online": true, "lat": -6.2, "lon": 106.821}), 200, "going online")
	_, ot := s.user("Sinta", "+6281234567899")
	order := func() string {
		t.Helper()
		r := s.post("/api/fj/trips", ot, map[string]any{"pickup": A, "dropoff": B, "fare": 99999})
		s.want(r, 200, "ordering")
		return r.body["id"].(string)
	}
	trip := order()
	if s.pending(driver, 2*time.Second) == "" {
		t.Fatal("no order although the booking is hours away")
	}
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", ot, nil), 200, "cancelling")
	s.exec("update bookings set pickup_at = now() + interval '70 minutes' where id = $1", first)
	order()
	if s.pending(driver, time.Second) != "" {
		t.Fatal("offered a ride that makes them late for their regular")
	}
}

func TestBookingBlockAndLimits(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Minute})
	rider, rt, driver, dt := s.regulars()
	const url = "/api/fj/bookings"
	id := s.post(url, rt, booking(driver, at(5*time.Hour))).body["id"].(string)
	if r := s.do("DELETE", "/api/fj/account", dt, nil); r.body["code"] != "open_booking" {
		t.Fatalf("a driver leaving with a booking open: %d %v", r.code, r.body)
	}
	s.want(s.post(url+"/"+id+"/block", rt, nil), 403, "the rider blocking")
	s.want(s.post(url+"/"+id+"/block", dt, nil), 200, "blocking")
	s.told(rider, "tidak bisa", 1)
	if r := s.post(url, rt, booking(driver, at(6*time.Hour))); r.body["code"] != "driver_unavailable" {
		t.Fatalf("asking a driver who blocked them: %d %v", r.code, r.body)
	}
	trip := store.NewRecord("trips")
	trip.Load(map[string]any{"rider": rider})
	if !s.f.unavailable(trip)[driver] {
		t.Fatal("the block doesn't hold for orders")
	}

	// Asking and cancelling without end.
	s.exec("delete from ratings")
	s.exec("delete from bookings")
	for i := range 10 {
		r := s.post(url, rt, booking(driver, at(time.Duration(i+3)*time.Hour)))
		s.want(r, 200, "booking")
		s.want(s.post(url+"/"+r.body["id"].(string)+"/cancel", rt, nil), 200, "cancelling")
	}
	if r := s.post(url, rt, booking(driver, at(20*time.Hour))); r.body["code"] != "too_many_bookings" {
		t.Fatalf("the eleventh in a day: %d %v", r.code, r.body)
	}
	s.want(s.do("DELETE", "/api/fj/account", rt, nil), 204, "leaving with none open")

	s.f.cfg.Closed = "all"
	if r := s.post(url, dt, booking(driver, at(5*time.Hour))); r.body["code"] != "not_open" {
		t.Fatalf("booking while closed: %v", r.body)
	}
}

func TestPickupClock(t *testing.T) {
	for name, c := range map[string]struct {
		lat, lon float64
		want     int
	}{"Jakarta": {-6.2, 106.8, 7}, "Banyuwangi": {-8.21, 114.37, 7}, "Palangkaraya": {-2.21, 113.92, 7}, "Denpasar": {-8.65, 115.22, 8},
		"Banjarmasin": {-3.32, 114.59, 8}, "Makassar": {-5.15, 119.43, 8}, "Kupang": {-10.17, 123.6, 8}, "Manado": {1.49, 124.84, 8}, "Ambon": {-3.7, 128.18, 9}} {
		if got := utcOffset(store.GeoPoint{Lat: c.lat, Lon: c.lon}); got != c.want {
			t.Errorf("%s: UTC+%d, want +%d", name, got, c.want)
		}
	}
	six := time.Date(2026, 12, 31, 6, 0, 0, 0, wib)
	for now, want := range map[time.Time]int{
		time.Date(2026, 12, 30, 18, 59, 0, 0, wib): 0,
		time.Date(2026, 12, 30, 19, 0, 0, 0, wib):  1,
		time.Date(2026, 12, 31, 4, 59, 0, 0, wib):  1,
		time.Date(2026, 12, 31, 5, 0, 0, 0, wib):   2,
		time.Date(2026, 12, 31, 5, 30, 0, 0, wib):  3,
	} {
		if got := reminder(now, six); got != want {
			t.Errorf("at %s: reminder %d, want %d", now.Format("2 Jan 15:04"), got, want)
		}
	}
}

// The booked driver hasn't left, so the rider looks for another: the booking holds until one accepts, and whoever comes
// first has the ride.
func TestBookingReplaced(t *testing.T) {
	s := serve(t, Config{Wave: 300 * time.Millisecond, SearchTimeout: time.Minute})
	_, rt, driver, dt := s.regulars()
	book := func() string {
		t.Helper()
		id := s.post("/api/fj/bookings", rt, booking(driver, at(2*time.Hour))).body["id"].(string)
		s.want(s.post("/api/fj/bookings/"+id+"/accept", dt, nil), 200, "accepting")
		s.exec("update bookings set pickup_at = now() + interval '25 minutes' where id = $1", id)
		return id
	}
	order := func(from, to map[string]float64) string {
		t.Helper()
		r := s.post("/api/fj/trips", rt, map[string]any{"pickup": from, "dropoff": to, "fare": 99999, "pay_with": 100000})
		s.want(r, 200, "ordering")
		return r.body["id"].(string)
	}
	online := func(tok string) {
		t.Helper()
		s.want(s.post("/api/fj/driver/online", tok, map[string]any{"online": true, "lat": -6.2, "lon": 106.821}), 200, "going online")
	}

	// The booked driver leaves after all, while the rider is still searching.
	id := book()
	online(dt)
	for _, way := range [][2]map[string]float64{{A, {"lat": -6.25, "lon": 106.8}}, {{"lat": -6.23, "lon": 106.82}, B}} {
		elsewhere := order(way[0], way[1])
		if r := s.post("/api/fj/bookings/"+id+"/depart", dt, nil); r.body["code"] != "rider_busy" {
			t.Fatalf("leaving for a rider who is going another way, %v: %d %v", way, r.code, r.body)
		}
		s.want(s.post("/api/fj/trips/"+elsewhere+"/cancel", rt, nil), 200, "cancelling")
	}
	trip := order(A, B)
	r := s.post("/api/fj/bookings/"+id+"/depart", dt, nil)
	s.want(r, 200, "leaving")
	if r.body["id"] != trip || r.body["driver"] != driver || r.body["fare"] != 38000.0 || r.body["pay_with"] != 0.0 {
		t.Fatalf("the search didn't become the booked ride: %v", r.body)
	}
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", rt, nil), 200, "cancelling")

	// Another driver takes it first.
	id = book()
	agus, at := s.driver("Agus", map[string]any{"online": true, "location_at": ago(0)})
	order(A, B)
	if st := s.record("bookings", id).GetString("status"); st != "accepted" {
		t.Fatalf("the booking ended before anyone else said yes: %s", st)
	}
	offer := s.pending(agus.GetString("user_id"), 3*time.Second)
	s.want(s.post("/api/fj/offers/"+offer+"/accept", at, nil), 200, "Agus accepting")
	if b := s.record("bookings", id); b.GetString("status") != "cancelled" || b.GetString("cancelled_by") != "rider" {
		t.Fatalf("two drivers on their way to one rider: %s", b.GetString("status"))
	}
	s.told(driver, "Penumpang membatalkannya", 1)
}

func (s *server) goOnline(tok string) {
	s.t.Helper()
	s.want(s.post("/api/fj/driver/online", tok, map[string]any{"online": true, "lat": -6.2, "lon": 106.821}), 200, "going online")
}

// Two regulars asked for the same ride, to be safe, and both said yes: once one is on the way, the other is told.
func TestBookingTwoDrivers(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Minute})
	_, rt, budi, bt := s.regulars()
	agus, at2 := s.driver("Agus", nil)
	s.want(s.post("/api/fj/d/"+agus.GetString("code"), rt, map[string]any{}), 204, "saving Agus")
	yes := func(driver, tok string, d time.Duration) string {
		t.Helper()
		id := s.post("/api/fj/bookings", rt, booking(driver, at(d))).body["id"].(string)
		s.want(s.post("/api/fj/bookings/"+id+"/accept", tok, nil), 200, "accepting")
		return id
	}
	first, second, tomorrow := yes(budi, bt, 2*time.Hour), yes(agus.GetString("user_id"), at2, 2*time.Hour), yes(agus.GetString("user_id"), at2, 26*time.Hour)
	s.exec("update bookings set pickup_at = now() + interval '40 minutes' where id <> $1", tomorrow)
	s.goOnline(bt)
	s.want(s.post("/api/fj/bookings/"+first+"/depart", bt, nil), 200, "Budi leaving")
	for id, want := range map[string]string{first: "departed", second: "cancelled", tomorrow: "accepted"} {
		if b := s.record("bookings", id); b.GetString("status") != want || want == "departed" && b.GetString("cancelled_by") != "" {
			t.Errorf("a booking is %s by %q, want %s", b.GetString("status"), b.GetString("cancelled_by"), want)
		}
	}
	s.told(agus.GetString("user_id"), "Penumpang membatalkannya", 1)
	s.told(budi, "Penumpang membatalkannya", 0)
}

// A block ends what was booked, whichever side it comes from, and holds at once.
func TestBookingAfterBlock(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Minute})
	rider, rt, driver, dt := s.regulars()
	const url = "/api/fj/bookings"
	book := func(d time.Duration) string {
		t.Helper()
		r := s.post(url, rt, booking(driver, at(d)))
		s.want(r, 200, "booking")
		return r.body["id"].(string)
	}
	id := book(3 * time.Hour)
	s.want(s.post(url+"/"+id+"/accept", dt, nil), 200, "accepting")
	trip := store.NewRecord("trips")
	trip.Load(map[string]any{"rider": rider, "driver": driver, "service": "bike", "status": "completed", "pickup": A, "dropoff": B, "fare": 8000, "payment": "cash"})
	if err := s.app.Save(trip); err != nil {
		t.Fatal(err)
	}
	s.want(s.post("/api/fj/trips/"+trip.Id+"/rate", rt, map[string]any{"good": false, "block": true}), 204, "the rider blocking the driver")
	s.exec("update bookings set pickup_at = now() + interval '40 minutes'")
	s.goOnline(dt)
	s.want(s.post(url+"/"+id+"/depart", dt, nil), 409, "a blocked driver leaving")
	s.f.sweep()
	if st := s.record("bookings", id).GetString("status"); st != "cancelled" {
		t.Fatalf("booked with a driver the rider blocked: %s", st)
	}
	s.told(rider, "tidak jadi", 1)
	s.told(driver, "tidak perlu menjemput", 1)

	// The driver's block ends the one it is on at once.
	s.exec("delete from ratings")
	id = book(4 * time.Hour)
	s.want(s.post(url+"/"+id+"/accept", dt, nil), 200, "accepting")
	s.want(s.post(url+"/"+id+"/block", dt, nil), 200, "blocking after a yes")
	if b := s.record("bookings", id); b.GetString("status") != "cancelled" || b.GetString("rider_phone")+b.GetString("driver_phone") != "" {
		t.Fatalf("after the block they can still call each other: %s", b.GetString("status"))
	}
	s.told(rider, "tidak jadi", 2)

	// Also of a rider who asks and cancels, over and over.
	s.exec("delete from ratings")
	cancelled, other := book(5*time.Hour), book(9*time.Hour)
	s.want(s.post(url+"/"+cancelled+"/cancel", rt, nil), 200, "cancelling")
	s.want(s.post(url+"/"+cancelled+"/block", rt, nil), 403, "the rider blocking there")
	for range 2 {
		if r := s.post(url+"/"+cancelled+"/block", dt, nil); r.code != 204 || r.raw.Body.Len() > 0 {
			t.Fatalf("blocking after they cancelled: %d %v (it must not bring back the address)", r.code, r.body)
		}
	}
	if n, _ := s.app.CountRecords("ratings", "block and author = {:d} and subject = {:r}", store.Params{"d": driver, "r": rider}); n != 1 {
		t.Fatalf("%d blocks filed, want 1", n)
	}
	s.want(s.post(url+"/"+other+"/accept", dt, nil), 409, "accepting someone just blocked")
	s.f.sweep()
	if st := s.record("bookings", other).GetString("status"); st != "cancelled" {
		t.Fatalf("the blocked rider's other request: %s", st)
	}
}

// A rider who wants to leave sooner orders the driver they booked, who is online next door.
func TestBookingSooner(t *testing.T) {
	s := serve(t, Config{Wave: 300 * time.Millisecond, SearchTimeout: time.Minute})
	_, rt, driver, dt := s.regulars()
	id := s.post("/api/fj/bookings", rt, booking(driver, at(2*time.Hour))).body["id"].(string)
	s.want(s.post("/api/fj/bookings/"+id+"/accept", dt, nil), 200, "accepting")
	s.exec("update bookings set pickup_at = now() + interval '70 minutes'")
	s.goOnline(dt)
	s.want(s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": 99999, "driver": driver}), 200, "ordering for now")
	offer := s.pending(driver, 4*time.Second)
	if offer == "" {
		t.Fatal("not offered to the driver, because of this rider's own booking")
	}
	s.want(s.post("/api/fj/offers/"+offer+"/accept", dt, nil), 200, "accepting the order")
	if st := s.record("bookings", id).GetString("status"); st != "cancelled" {
		t.Fatalf("the booking for the same ride: %s", st)
	}
	s.told(driver, "Penumpang membatalkannya", 0) // they are on their way to them
}

// What changes after the yes: the numbers people share, the tariff zones, whether we are open.
func TestBookingKeptCurrent(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Minute})
	rider, rt, driver, dt := s.regulars()
	yes := func(d time.Duration) string {
		t.Helper()
		id := s.post("/api/fj/bookings", rt, booking(driver, at(d))).body["id"].(string)
		s.want(s.post("/api/fj/bookings/"+id+"/accept", dt, nil), 200, "accepting")
		return id
	}
	id := yes(72 * time.Hour)
	before := s.record("bookings", id).GetDateTime("updated")
	s.f.sweep()
	if after := s.record("bookings", id).GetDateTime("updated"); after != before {
		t.Error("written every minute, though nothing changed")
	}
	s.exec("update users set phone = '+6281299990000' where id = $1", rider)
	s.f.sweep()
	if p := s.record("bookings", id).GetString("rider_phone"); p != "+6281299990000" {
		t.Errorf("the driver would call an old number: %q", p)
	}
	s.exec("update users set share_phone = false where id = $1", rider)
	s.f.sweep()
	if p := s.record("bookings", id).GetString("rider_phone"); p != "" {
		t.Errorf("the driver still reads %q, which the rider no longer shares", p)
	}
	s.exec("update drivers set plate = 'B 1234 UJI' where user_id = $1", driver) // another motorbike, which staff approved
	s.f.sweep()
	if p := s.record("bookings", id).GetString("plate"); p != "B 1234 UJI" {
		t.Errorf("the rider would look for the old plate: %s", p)
	}

	old := tariffs["bike"]["II"]
	delete(tariffs["bike"], "II")
	s.f.sweep()
	tariffs["bike"]["II"] = old
	if f := s.record("bookings", id).GetInt("fare"); f != 38000 {
		t.Errorf("without a tariff for the zone, the fare became %d", f)
	}
	s.exec("update bookings set zone = 'gone', fare = 1000 where id = $1", id) // as if a decree had redrawn the zones
	s.f.sweep()
	if b := s.record("bookings", id); b.GetInt("fare") != 38000 || b.GetString("zone") != "II" {
		t.Errorf("after the zones changed: %d in zone %s", b.GetInt("fare"), b.GetString("zone"))
	}

	// Two on the same day: the reminder of the second must not replace the first on the phone.
	second := yes(76 * time.Hour)
	s.exec("update bookings set pickup_at = case when id = $1 then now() + interval '58 minutes' else now() + interval '59 minutes' end", second)
	s.f.collect(driver) // as the Android app does: what follows is kept for it
	s.f.sweep()
	tags := map[string]bool{}
	s.until("two reminders", func() bool {
		for _, n := range s.f.collect(driver) {
			if strings.HasPrefix(n.Tag, "booking_soon") {
				tags[n.Tag] = true
			}
		}
		return len(tags) == 2
	})

	s.f.cfg.Closed = "all"
	s.f.sweep()
	if st := s.record("bookings", id).GetString("status"); st != "cancelled" {
		t.Fatalf("while closed: %s", st)
	}
	s.told(rider, "tidak jadi", 2)
	s.told(driver, "tidak perlu menjemput", 2)
}

// A driver who doesn't answer is asked once more, and the rider told, while there is time to find another way.
func TestBookingAskedAgain(t *testing.T) {
	day := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, wib) }
	for name, c := range map[string]struct{ asked, pickup, want time.Time }{
		"days before":         {day(28, 9, 0), day(31, 6, 0), day(30, 19, 0)},
		"that morning":        {day(30, 9, 0), day(31, 6, 0), day(30, 19, 0)},
		"just before seven":   {day(30, 18, 50), day(31, 6, 0), day(30, 19, 50)},
		"in the evening":      {day(30, 20, 0), day(31, 6, 0), day(30, 21, 0)}, // halfway is past midnight
		"for the same day":    {day(31, 9, 0), day(31, 18, 0), day(31, 13, 0)},
		"an hour and a half":  {day(31, 9, 0), day(31, 10, 30), day(31, 9, 22)},
		"across midnight":     {day(30, 23, 30), day(31, 1, 30), day(31, 0, 0)},
		"in Makassar, by its": {day(30, 10, 0), time.Date(2026, 12, 31, 6, 0, 0, 0, time.FixedZone("WITA", 8*3600)), day(30, 18, 0)},
	} {
		answerBy := c.pickup.Add(-bookFrom)
		if half := c.asked.Add(c.pickup.Sub(c.asked) / 2); half.After(answerBy) {
			answerBy = half // as createBooking
		}
		if got := askAgain(c.asked, answerBy, c.pickup).Truncate(time.Minute); !got.Equal(c.want) {
			t.Errorf("%s: %s, want %s", name, got.In(wib).Format("2 Jan 15:04"), c.want.Format("2 Jan 15:04"))
		}
	}

	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Minute})
	rider, rt, driver, dt := s.regulars()
	id := s.post("/api/fj/bookings", rt, booking(driver, at(30*time.Hour))).body["id"].(string)
	s.f.sweep()
	if n := s.record("bookings", id).GetInt("reminded"); n != 0 {
		t.Fatal("rung again right after asking")
	}
	s.exec("update bookings set created = now() - interval '4 days', pickup_at = now() + interval '3 hours', answer_by = now() + interval '2 hours'")
	s.f.sweep()
	s.f.sweep()
	s.told(driver, "belum dijawab", 1)
	s.told(rider, "Siapkan juga cara lain", 1)

	// The yes comes after all: its own reminders follow.
	s.want(s.post("/api/fj/bookings/"+id+"/accept", dt, nil), 200, "accepting")
	s.exec("update bookings set pickup_at = now() + interval '59 minutes'")
	s.f.sweep()
	s.told(driver, "ketuk Berangkat", 1)
	s.told(driver, "belum dijawab", 1)
}
