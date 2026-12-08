package fj

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/pocketbase/pocketbase/tools/types"

	_ "github.com/ptrkhh/freejek/server/migrations"
)

func TestFareAndZones(t *testing.T) {
	for _, c := range []struct {
		service, zone       string
		meters, want, limit int
	}{
		{"bike", "II", 1000, 10500, 11000}, // minimum charge, rounded up to Rp 500; its ceiling Rp 11,200 rounded down
		{"bike", "II", 11564, 29500, 32000},
		{"bike", "I", 10000, 20000, 25000},
		{"bike", "III", 4000, 9500, 11000},
		{"car", "II", 300, 1500, 1500},     // the ceiling, Rp 6,000/km, rounded down
		{"car", "II", 2100, 12500, 12500},  // still under the 4 km minimum's Rp 14,000
		{"car", "II", 3000, 14000, 18000},  // the minimum
		{"car", "II", 10100, 35500, 60500}, // Rp 3,500/km, rounded up
	} {
		if floor, ceiling := fareFor(c.service, c.zone, c.meters); floor != c.want || ceiling != c.limit {
			t.Errorf("fareFor(%s, %s, %d) = %d, %d, want %d, %d", c.service, c.zone, c.meters, floor, ceiling, c.want, c.limit)
		}
	}
	for _, c := range []struct {
		waiting, free int
		want          float64
	}{{0, 0, 0}, {1, 0, 0.5}, {2, 0, 1}, {9, 0, 1}, {2, 2, 0}, {1, 3, 0}, {3, 1, 2.0 / 3}, {4, 1, 1}, {16, 10, 0.5}} {
		if got := surge(c.waiting, c.free); got != c.want {
			t.Errorf("surge(%d waiting, %d free) = %v, want %v", c.waiting, c.free, got, c.want)
		}
	}
	for _, c := range []struct {
		name     string
		lat, lon float64
		want     string
	}{
		{"Jakarta", -6.2, 106.82, "II"}, {"Bogor", -6.6, 106.8, "II"}, {"Bandung", -6.91, 107.6, "I"},
		{"Semarang", -6.97, 110.42, "I"}, {"Denpasar", -8.65, 115.22, "I"}, {"Mataram", -8.58, 116.1, "III"},
		{"Pontianak", -0.03, 109.33, "III"}, {"Makassar", -5.14, 119.42, "III"}, {"Medan", 3.6, 98.67, "I"},
	} {
		if got := zoneOf(types.GeoPoint{Lat: c.lat, Lon: c.lon}); got != c.want {
			t.Errorf("zoneOf(%s) = %s, want %s", c.name, got, c.want)
		}
	}
	if rupiah(1250000) != "Rp 1.250.000" || rupiah(500) != "Rp 500" || distance(856) != "850 m" || distance(1260) != "1.3 km" {
		t.Error("formatting is off:", rupiah(1250000), rupiah(500), distance(856), distance(1260))
	}
}

type server struct {
	t   *testing.T
	app *tests.TestApp
	h   http.Handler
	f   *fj
}

func serve(t *testing.T, cfg Config) *server {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	app.Settings().RateLimits.Enabled = false
	f := register(app, cfg)
	// Before the app closes (cleanups run last-in first-out), end the searches still running, so none touches it after.
	t.Cleanup(func() {
		trips, _ := app.FindRecordsByFilter("trips", "status = 'requested'", "", 0, 0)
		for _, tr := range trips {
			tr.Set("status", "cancelled")
			_ = app.Save(tr)
		}
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			f.kickAll()
			f.mu.Lock()
			n := len(f.kicks)
			f.mu.Unlock()
			if n == 0 {
				return
			}
		}
		t.Error("a search outlived its test")
	})
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	s := &server{t: t, app: app, f: f}
	err = app.OnServe().Trigger(&core.ServeEvent{App: app, Router: r}, func(e *core.ServeEvent) error {
		mux, err := e.Router.BuildMux()
		s.h = mux
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type res struct {
	code int
	body map[string]any
	raw  *httptest.ResponseRecorder
}

func (s *server) do(method, path, token string, body any) res {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return res{rec.Code, out, rec}
}

func (s *server) post(path, token string, body any) res {
	return s.do(http.MethodPost, path, token, body)
}

func (s *server) user(name, phone string) (*core.Record, string) {
	col, _ := s.app.FindCollectionByNameOrId("users")
	u := core.NewRecord(col)
	u.SetEmail(strings.ReplaceAll(strings.ToLower(name), " ", ".") + "@test.local")
	u.SetPassword("password-123")
	u.Set("name", name)
	u.Set("phone", phone)
	u.Set("share_phone", true)
	if err := s.app.Save(u); err != nil {
		s.t.Fatal(err)
	}
	token, _ := u.NewAuthToken()
	return u, token
}

func (s *server) staff() string {
	col, _ := s.app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	su := core.NewRecord(col)
	su.SetEmail("staff@test.local")
	su.SetPassword("password-123")
	if err := s.app.Save(su); err != nil {
		s.t.Fatal(err)
	}
	token, _ := su.NewAuthToken()
	return token
}

func (s *server) record(col, id string) *core.Record {
	r, err := s.app.FindRecordById(col, id)
	if err != nil {
		s.t.Fatal(err)
	}
	return r
}

// pending waits until the driver has a pending offer and returns its id, or "" if none came within d.
func (s *server) pending(driver string, d time.Duration) string {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if o, err := s.app.FindFirstRecordByFilter("offers", "driver = {:d} && status = 'pending'", dbx.Params{"d": driver}); err == nil {
			return o.Id
		}
	}
	return ""
}

func (s *server) want(r res, code int, what string) {
	s.t.Helper()
	if r.code != code {
		s.t.Fatalf("%s: got %d %v, want %d", what, r.code, r.body, code)
	}
}

var (
	A = map[string]float64{"lat": -6.2, "lon": 106.82}  // Jakarta
	B = map[string]float64{"lat": -6.28, "lon": 106.82} // 8.9 km south: 14.8 km by the estimate, Rp 38.000
)

func TestRide(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: 4 * time.Second})
	staff := s.staff()
	rider, rt := s.user("Rina", "+6281234567890")
	_, nophone := s.user("Nophone", "")

	// Drivers sign up; whatever they claim about themselves, they start pending with no stats.
	drivers := map[string]string{} // user id -> token
	var ids []string
	for i, name := range []string{"Budi Santoso", "Agus"} {
		u, tok := s.user(name, "+628111111111"+string(rune('0'+i)))
		r := s.post("/api/collections/drivers/records", tok, map[string]any{
			"user": u.Id, "status": "approved", "rating_up": 99, "rating_count": 99, "online": true,
			"vehicle_type": "bike", "vehicle_brand": "Honda", "vehicle_model": "Beat", "vehicle_color": "Hitam", "plate": "B 123" + string(rune('0'+i)) + " XYZ",
		})
		s.want(r, 200, "driver signup")
		if r.body["status"] != "pending" || r.body["rating_up"] != 0.0 || r.body["online"] != false {
			t.Fatalf("driver set their own status or stats: %v", r.body)
		}
		s.want(s.post("/api/fj/driver/online", tok, map[string]any{"online": true, "lat": -6.201, "lon": 106.82}), 403, "unapproved driver going online")
		s.want(s.do("PATCH", "/api/collections/drivers/records/"+r.body["id"].(string), staff, map[string]any{"status": "approved"}), 200, "staff approval")
		drivers[u.Id] = tok
		ids = append(ids, u.Id)
	}
	// A changed plate goes back to staff.
	d0, _ := s.app.FindFirstRecordByFilter("drivers", "user = {:u}", dbx.Params{"u": ids[0]})
	s.want(s.do("PATCH", "/api/collections/drivers/records/"+d0.Id, drivers[ids[0]], map[string]any{"plate": "B 999 ZZZ"}), 200, "plate change")
	if st := s.record("drivers", d0.Id).GetString("status"); st != "pending" {
		t.Fatalf("plate change kept status %q", st)
	}
	s.want(s.do("PATCH", "/api/collections/drivers/records/"+d0.Id, staff, map[string]any{"status": "approved"}), 200, "re-approval")
	// Riders can't award themselves ratings.
	if r := s.do("PATCH", "/api/collections/users/records/"+rider.Id, rt, map[string]any{"rating_up": 5, "rating_count": 5}); r.code == 200 {
		t.Fatal("rider set their own rating")
	}

	for i, id := range ids {
		s.want(s.post("/api/fj/driver/online", drivers[id], map[string]any{"online": true, "lat": -6.201 - 0.002*float64(i), "lon": 106.82}), 200, "going online")
	}

	q := s.post("/api/fj/quote", "", map[string]any{"pickup": A, "dropoff": B})
	s.want(q, 200, "public quote")
	if opts, _ := q.body["options"].([]any); len(opts) != 2 || q.body["zone"] != "II" {
		t.Fatalf("quote: %v", q.body)
	} else if bike, car := opts[0].(map[string]any), opts[1].(map[string]any); bike["service"] != "bike" || bike["fare"] != 38000.0 ||
		bike["drivers_nearby"] != 2.0 || bike["estimated"] != true || car["service"] != "car" || car["drivers_nearby"] != 0.0 ||
		car["fare"] != floorOf("car", car["distance_m"]) || bike["surge"] != 0.0 || bike["riders_waiting"] != 0.0 {
		t.Fatalf("quote options: %v", opts)
	}
	s.want(s.post("/api/fj/quote", "", map[string]any{"pickup": A, "dropoff": map[string]float64{"lat": -6.201, "lon": 106.82}}), 400, "too close")
	s.want(s.post("/api/fj/quote", "", map[string]any{"pickup": A, "dropoff": map[string]float64{"lat": -33.87, "lon": 151.21}}), 400, "Sydney")
	s.want(s.post("/api/fj/trips", "", map[string]any{"pickup": A, "dropoff": B}), 401, "ordering signed out")
	s.want(s.post("/api/fj/trips", nophone, map[string]any{"pickup": A, "dropoff": B}), 400, "ordering without a phone")
	s.want(s.post("/api/collections/trips/records", rt, map[string]any{"rider": rider.Id, "status": "requested", "pickup": A, "dropoff": B, "fare": 1, "service": "bike", "payment": "cash"}), 403, "direct trip insert")

	s.want(s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": 1}), 409, "ordering at a fare never quoted")
	// Trip 1: both drivers are offered it; exactly one of two racing accepts wins.
	r := s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": 38000, "status": "completed", "pickup_address": "Jl. Sudirman", "pay_with": 50000})
	s.want(r, 200, "ordering")
	trip := r.body["id"].(string)
	if r.body["fare"] != 38000.0 || r.body["status"] != "requested" || r.body["driver"] != "" {
		t.Fatalf("client-sent fare or status was used: %v", r.body)
	}
	s.want(s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B}), 409, "second active trip")
	offers := map[string]string{}
	for _, id := range ids {
		if offers[id] = s.pending(id, 3*time.Second); offers[id] == "" {
			t.Fatal("no offer for a nearby driver")
		}
	}
	if o := s.record("offers", offers[ids[0]]); o.GetInt("fare") != 38000 || o.GetInt("pay_with") != 50000 || o.GetInt("pickup_m") == 0 {
		t.Fatalf("offer is missing what the driver needs: %v", o)
	}
	s.want(s.post("/api/fj/offers/"+offers[ids[0]]+"/accept", rt, nil), 404, "rider accepting a driver's offer")
	var wg sync.WaitGroup
	codes := map[string]int{}
	var mu sync.Mutex
	for _, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := s.post("/api/fj/offers/"+offers[id]+"/accept", drivers[id], nil).code
			mu.Lock()
			codes[id] = c
			mu.Unlock()
		}()
	}
	wg.Wait()
	winner, loser := ids[0], ids[1]
	if codes[winner] != 200 {
		winner, loser = loser, winner
	}
	if codes[winner] != 200 || codes[loser] != 409 {
		t.Fatalf("racing accepts: %v", codes)
	}
	tr := s.record("trips", trip)
	if tr.GetString("driver") != winner || tr.GetString("status") != "accepted" || tr.GetString("rider_phone") != "+6281234567890" || tr.GetString("plate") == "" {
		t.Fatalf("accepted trip: %v", tr)
	}
	s.want(s.do("GET", "/api/collections/trips/records/"+trip, drivers[loser], nil), 404, "the other driver reading the trip")
	s.want(s.post("/api/fj/trips/"+trip+"/complete", drivers[winner], nil), 409, "completing before the ride")
	s.want(s.post("/api/fj/trips/"+trip+"/arrive", rt, nil), 403, "rider marking arrival")
	s.want(s.post("/api/fj/trips/"+trip+"/fly", drivers[winner], nil), 404, "unknown action")

	// The winner cancels before arrival: the trip goes back to the search, and the loser, whose offer was only
	// withdrawn, is asked again.
	r = s.post("/api/fj/trips/"+trip+"/cancel", drivers[winner], nil)
	s.want(r, 200, "driver cancel")
	if r.body["status"] != "requested" || r.body["driver"] != "" || r.body["rider_phone"] != "" {
		t.Fatalf("requeued trip kept the driver: %v", r.body)
	}
	again := s.pending(loser, 3*time.Second)
	if again == "" {
		t.Fatal("the withdrawn driver was not asked again")
	}
	if o := s.pending(winner, 300*time.Millisecond); o != "" {
		t.Fatal("the driver who cancelled was asked again")
	}
	s.want(s.post("/api/fj/offers/"+again+"/accept", drivers[loser], nil), 200, "second accept")

	s.want(s.post("/api/fj/driver/ping", drivers[loser], map[string]float64{"lat": -6.21, "lon": 106.83}), 200, "ping")
	if p := s.record("trips", trip).GetGeoPoint("driver_location"); p.Lat != -6.21 {
		t.Fatalf("ping didn't move the driver on the trip: %v", p)
	}
	for _, a := range []string{"arrive", "start"} {
		s.want(s.post("/api/fj/trips/"+trip+"/"+a, drivers[loser], nil), 200, a)
	}
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", rt, nil), 409, "rider cancelling mid-ride")
	r = s.post("/api/fj/trips/"+trip+"/complete", drivers[loser], nil)
	s.want(r, 200, "complete")
	if r.body["status"] != "completed" || r.body["rider_phone"] != "" || r.body["driver_phone"] != "" {
		t.Fatalf("completed trip kept phone numbers: %v", r.body)
	}

	// Anyone with the link can follow the trip for an hour after it ends; they see the driver's first name only.
	sh := s.do("GET", "/api/fj/share/"+tr.GetString("share_token"), "", nil)
	s.want(sh, 200, "share link")
	if sh.body["status"] != "completed" || sh.body["rider_phone"] != nil || (sh.body["driver_name"] != "Budi" && sh.body["driver_name"] != "Agus") {
		t.Fatalf("share page: %v", sh.body)
	}
	s.want(s.do("GET", "/api/fj/share/not-a-real-token-at-all", "", nil), 404, "unknown share link")

	// The transparency page counts it, with the whole fare going to the driver.
	if st := s.do("GET", "/api/fj/stats", "", nil); st.code != 200 || st.body["trips"] != 1.0 || st.body["fares"] != r.body["fare"] || st.body["drivers"] == 0.0 {
		t.Fatalf("stats: %v (fare %v)", st.body, r.body["fare"])
	}

	// Ratings: once each, counted for completed trips; the rider keeps the driver as a favorite.
	s.want(s.post("/api/fj/trips/"+trip+"/rate", rt, map[string]any{"good": true, "favorite": true, "tags": []string{"ramah"}}), 204, "rider rating")
	s.want(s.post("/api/fj/trips/"+trip+"/rate", rt, map[string]any{"good": false}), 409, "rating twice")
	s.want(s.post("/api/fj/trips/"+trip+"/rate", drivers[loser], map[string]any{"good": true}), 204, "driver rating")
	s.want(s.post("/api/fj/trips/"+trip+"/rate", drivers[winner], map[string]any{"good": false}), 404, "ex-driver rating")
	d, _ := s.app.FindFirstRecordByFilter("drivers", "user = {:u}", dbx.Params{"u": loser})
	if d.GetInt("rating_up") != 1 || d.GetInt("rating_count") != 1 || d.GetInt("trip_count") != 1 {
		t.Fatalf("driver stats: %v", d)
	}
	if u := s.record("users", rider.Id); u.GetInt("rating_up") != 1 || u.GetInt("rating_count") != 1 {
		t.Fatalf("rider stats: %v", u)
	}
	if _, err := s.app.FindFirstRecordByFilter("favorites", "user = {:u} && driver = {:d}", dbx.Params{"u": rider.Id, "d": loser}); err != nil {
		t.Fatal("favorite not saved")
	}

	// Trip 2 asks the favorite first and alone; when they decline, the others are asked.
	r = s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "driver": loser})
	s.want(r, 200, "ordering a favorite")
	trip2 := r.body["id"].(string)
	fav := s.pending(loser, 3*time.Second)
	if fav == "" || !s.record("offers", fav).GetBool("favorite") {
		t.Fatal("the favorite was not asked first")
	}
	if s.pending(winner, 300*time.Millisecond) != "" {
		t.Fatal("another driver was asked alongside the favorite")
	}
	s.want(s.post("/api/fj/offers/"+fav+"/decline", drivers[loser], nil), 200, "decline")
	next := s.pending(winner, 3*time.Second)
	if next == "" {
		t.Fatal("declining didn't move the search on")
	}
	s.want(s.post("/api/fj/offers/"+next+"/accept", drivers[winner], nil), 200, "accept trip 2")
	s.want(s.post("/api/fj/trips/"+trip2+"/arrive", drivers[winner], nil), 200, "arrive trip 2")
	s.want(s.post("/api/fj/trips/"+trip2+"/cancel", drivers[winner], map[string]any{"reason": "penumpang tidak datang"}), 409, "no-show before the wait")
	waited := s.record("trips", trip2)
	waited.Set("arrived_at", types.NowDateTime().Add(-5*time.Minute))
	if err := s.app.Save(waited); err != nil {
		t.Fatal(err)
	}
	r = s.post("/api/fj/trips/"+trip2+"/cancel", drivers[winner], map[string]any{"reason": "penumpang tidak datang"})
	if r.code != 200 || r.body["status"] != "cancelled" || r.body["cancelled_by"] != "driver" {
		t.Fatalf("no-show: %d %v", r.code, r.body)
	}
	s.want(s.post("/api/fj/trips/"+trip2+"/rate", drivers[winner], map[string]any{"good": false, "block": true}), 204, "block")
	if u := s.record("users", rider.Id); u.GetInt("rating_count") != 1 {
		t.Fatal("a cancelled trip counted towards the rating")
	}

	// Trip 3: the driver who blocked the rider is never asked.
	r = s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B})
	s.want(r, 200, "trip 3")
	trip3 := r.body["id"].(string)
	if s.pending(loser, 3*time.Second) == "" {
		t.Fatal("trip 3 not offered")
	}
	if s.pending(winner, 200*time.Millisecond) != "" {
		t.Fatal("a blocked pair was matched")
	}
	s.want(s.do("DELETE", "/api/collections/users/records/"+rider.Id, rt, nil), 409, "deleting an account mid-trip")
	s.want(s.post("/api/fj/trips/"+trip3+"/cancel", rt, nil), 200, "rider cancel")
	if s.pending(loser, 100*time.Millisecond) != "" {
		t.Fatal("offers outlived the cancelled trip")
	}

	// Deleting the account keeps the drivers' history and the rider's reports, without the rider's name.
	r = s.post("/api/collections/reports/records", rt, map[string]any{"user": rider.Id, "trip": trip, "kind": "driver", "text": "Minta tambahan"})
	s.want(r, 200, "report")
	report := r.body["id"].(string)
	s.want(s.do("DELETE", "/api/collections/users/records/"+rider.Id, rt, nil), 204, "account deletion")
	if t1 := s.record("trips", trip); t1.GetString("rider") != "" || t1.GetString("rider_name") != "" || t1.GetString("driver") != loser {
		t.Fatalf("history after deletion: %v", t1)
	}
	if rep := s.record("reports", report); rep.GetString("user") != "" || rep.GetString("text") != "Minta tambahan" {
		t.Fatalf("report after deletion: %v", rep)
	}
}

// Car and motorbike drivers each get only their own kind of order.
func TestCar(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: 3 * time.Second})
	staff := s.staff()
	_, rt := s.user("Rina", "+6281234567890")
	ids := map[string]string{} // vehicle type -> driver's user id
	for i, v := range []string{"bike", "car"} {
		u, tok := s.user("Driver "+v, "+628111111111"+string(rune('0'+i)))
		r := s.post("/api/collections/drivers/records", tok, map[string]any{
			"user": u.Id, "vehicle_type": v, "vehicle_brand": "Toyota", "vehicle_model": "Avanza", "vehicle_color": "Putih", "plate": "B 1" + string(rune('0'+i)) + "0 CAR",
		})
		s.want(r, 200, "driver signup")
		s.want(s.do("PATCH", "/api/collections/drivers/records/"+r.body["id"].(string), staff, map[string]any{"status": "approved"}), 200, "approval")
		s.want(s.post("/api/fj/driver/online", tok, map[string]any{"online": true, "lat": -6.201, "lon": 106.82}), 200, "going online")
		ids[v] = u.Id
	}
	q := s.post("/api/fj/quote", "", map[string]any{"pickup": A, "dropoff": B})
	s.want(q, 200, "quote")
	for _, o := range q.body["options"].([]any) {
		if o.(map[string]any)["drivers_nearby"] != 1.0 {
			t.Fatalf("each service should count only its own driver: %v", q.body)
		}
	}
	s.want(s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "service": "truck"}), 400, "unknown service")
	bandung, bandung2 := map[string]float64{"lat": -6.91, "lon": 107.6}, map[string]float64{"lat": -6.95, "lon": 107.6}
	if q := s.post("/api/fj/quote", "", map[string]any{"pickup": bandung, "dropoff": bandung2}); len(q.body["options"].([]any)) != 1 {
		t.Fatalf("cars are offered only in Jabodetabek: %v", q.body)
	}
	s.want(s.post("/api/fj/trips", rt, map[string]any{"pickup": bandung, "dropoff": bandung2, "service": "car"}), 400, "a car outside Jabodetabek")
	r := s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "service": "car"})
	s.want(r, 200, "ordering a car")
	if r.body["service"] != "car" || r.body["fare"] != floorOf("car", r.body["distance_m"]) {
		t.Fatalf("car trip: %v", r.body)
	}
	if s.pending(ids["car"], 3*time.Second) == "" {
		t.Fatal("the car driver got no offer")
	}
	if s.pending(ids["bike"], 300*time.Millisecond) != "" {
		t.Fatal("a motorbike driver was offered a car trip")
	}
	s.want(s.post("/api/fj/trips/"+r.body["id"].(string)+"/cancel", rt, nil), 200, "rider cancel") // ends the search before the app closes
	if s.pending(ids["car"], 100*time.Millisecond) != "" {
		t.Fatal("offers outlived the cancelled trip")
	}
}

// floorOf is the Jabodetabek floor fare for a distance from a JSON reply.
func floorOf(service string, meters any) float64 {
	floor, _ := fareFor(service, "II", int(meters.(float64)))
	return float64(floor)
}

// Riders waiting with no driver free raise the next fare toward the legal ceiling, for that vehicle only, and
// ordering never charges more than the rider was shown.
func TestSurge(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: 30 * time.Second})
	trips := map[string]string{} // trip id -> its rider's token
	for i := range 2 {
		_, tok := s.user("Waiting "+string(rune('A'+i)), "+62812000000"+string(rune('0'+i)))
		// A fare above any quote: the rider accepts whatever it is now, and the server charges its own.
		r := s.post("/api/fj/trips", tok, map[string]any{"pickup": A, "dropoff": B, "fare": 99999})
		s.want(r, 200, "a rider waiting")
		if i == 0 && r.body["fare"] != floorOf("bike", r.body["distance_m"]) {
			t.Fatalf("the first rider, with nobody else waiting, should pay the floor: %v", r.body["fare"])
		}
		trips[r.body["id"].(string)] = tok
	}
	q := s.post("/api/fj/quote", "", map[string]any{"pickup": A, "dropoff": B})
	s.want(q, 200, "quote")
	bike, car := q.body["options"].([]any)[0].(map[string]any), q.body["options"].([]any)[1].(map[string]any)
	floor, ceiling := fareFor("bike", "II", int(bike["distance_m"].(float64)))
	if bike["riders_waiting"] != 2.0 || bike["fare"] != float64(ceiling) || bike["surge"] != float64(ceiling-floor) ||
		bike["ceiling"] != float64(ceiling) || car["surge"] != 0.0 || car["riders_waiting"] != 0.0 {
		t.Fatalf("two riders waiting and no driver free should take motorbikes, not cars, to the ceiling: %v", q.body["options"])
	}
	_, rt := s.user("Rina", "+6281234567890")
	r := s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": floor})
	s.want(r, 409, "ordering after the fare rose")
	if r.body["code"] != "fare_changed" || r.body["data"].(map[string]any)["fare"] != float64(ceiling) {
		t.Fatalf("fare change: %v", r.body)
	}
	s.want(s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B}), 409, "an app that showed the floor")
	r = s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": ceiling})
	s.want(r, 200, "ordering at the fare shown")
	if r.body["fare"] != float64(ceiling) || r.body["surge"] != float64(ceiling-floor) {
		t.Fatalf("surged trip: %v", r.body)
	}
	trips[r.body["id"].(string)] = rt
	for id, tok := range trips { // ends the searches before the app closes
		s.want(s.post("/api/fj/trips/"+id+"/cancel", tok, nil), 200, "rider cancel")
	}
}

func TestExpireAndZones(t *testing.T) {
	s := serve(t, Config{Wave: 200 * time.Millisecond, SearchTimeout: 600 * time.Millisecond})
	_, rt := s.user("Rina", "+6281234567890")
	r := s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B})
	s.want(r, 200, "ordering")
	id := r.body["id"].(string)
	for end := time.Now().Add(3 * time.Second); s.record("trips", id).GetString("status") != "expired"; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("a trip nobody took never expired")
		}
	}

	col, _ := s.app.FindCollectionByNameOrId("zones")
	for _, z := range []map[string]any{
		{"kind": "no_pickup", "name": "Stasiun", "center": A, "radius_m": 200, "active": true},
		{"kind": "pickup_point", "name": "Gerbang Timur", "center": map[string]float64{"lat": -6.203, "lon": 106.82}, "radius_m": 50, "active": true},
	} {
		rec := core.NewRecord(col)
		rec.Load(z)
		if err := s.app.Save(rec); err != nil {
			t.Fatal(err)
		}
	}
	q := s.post("/api/fj/quote", "", map[string]any{"pickup": A, "dropoff": B})
	s.want(q, 400, "pickup in a no-pickup zone")
	if sug, _ := q.body["data"].(map[string]any)["suggestion"].(map[string]any); q.body["code"] != "no_pickup_zone" || sug["name"] != "Gerbang Timur" {
		t.Fatalf("no-pickup answer: %v", q.body)
	}
	s.want(s.do("GET", "/api/fj/places/search?q=monas", "", nil), 503, "search without Photon")
}

func TestCountsAndConfig(t *testing.T) {
	s := serve(t, Config{})
	for range 2 {
		s.want(s.post("/api/fj/count", "", map[string]string{"name": "shown"}), 204, "count")
	}
	s.want(s.post("/api/fj/count", "", map[string]string{"name": "../etc"}), 400, "unknown counter")
	s.want(s.post("/api/fj/error", "", map[string]string{"message": "x is undefined", "stack": "at y", "path": "/"}), 204, "client error")
	s.want(s.post("/api/fj/error", "", map[string]string{"message": strings.Repeat("x", 20<<10)}), 413, "oversized client error")
	c, err := s.app.FindFirstRecordByFilter("counters", "name = 'shown'")
	if err != nil || c.GetInt("count") != 2 {
		t.Fatalf("counter: %v %v", c, err)
	}
	r := s.do("GET", "/api/fj/config", "", nil)
	if r.code != 200 || r.body["push_key"] == "" || r.body["donation"] != nil {
		t.Fatalf("config: %v", r.body)
	}
}

func TestPush(t *testing.T) {
	s := serve(t, Config{})
	u, tok := s.user("Rina", "+6281234567890")
	s.want(s.post("/api/fj/push", tok, map[string]any{"endpoint": "https://169.254.169.254/latest", "keys": map[string]string{"p256dh": "x", "auth": "y"}}), 400, "push to a non-push host")
	s.want(s.post("/api/fj/push", tok, map[string]any{"endpoint": "http://fcm.googleapis.com/fcm/send/a", "keys": map[string]string{"p256dh": "x", "auth": "y"}}), 400, "push over http")

	// A fake push service; it says "gone" once told to.
	var hits atomic.Int32
	var gone atomic.Bool
	var got http.Header
	var mu sync.Mutex
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = r.Header.Clone()
		mu.Unlock()
		hits.Add(1)
		if gone.Load() {
			w.WriteHeader(http.StatusGone)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer fake.Close()
	// A browser's subscription keys: a P-256 public key and a 16-byte secret.
	key, _ := ecdh.P256().GenerateKey(rand.Reader)
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	b64 := base64.RawURLEncoding.EncodeToString
	keys := map[string]string{"p256dh": b64(key.PublicKey().Bytes()), "auth": b64(secret)}

	// Subscribing keeps each user's newest 5 browsers. (Another user, so nothing is sent to Google below.)
	_, other := s.user("Other", "")
	for i := range 7 {
		s.want(s.post("/api/fj/push", other, map[string]any{"endpoint": "https://fcm.googleapis.com/fcm/send/" + string(rune('a'+i)), "keys": keys}), 204, "subscribe")
	}
	if n, _ := s.app.CountRecords("devices"); n != 5 {
		t.Fatalf("%d subscriptions kept, want 5", n)
	}

	col, _ := s.app.FindCollectionByNameOrId("devices")
	dev := core.NewRecord(col)
	dev.Load(map[string]any{"user": u.Id, "endpoint": fake.URL + "/push/1", "p256dh": keys["p256dh"], "auth": keys["auth"]})
	if err := s.app.Save(dev); err != nil {
		t.Fatal(err)
	}
	f := &fj{app: s.app, web: http.DefaultClient}
	if err := f.loadVAPID(); err != nil {
		t.Fatal(err)
	}
	f.notify(u.Id, "arrived", "/", time.Minute, "Budi", "B 1234 XYZ")
	for end := time.Now().Add(3 * time.Second); hits.Load() == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no push sent")
		}
	}
	mu.Lock()
	if got.Get("TTL") != "60" || got.Get("Urgency") != "high" || !strings.HasPrefix(got.Get("Authorization"), "vapid t=") || got.Get("Content-Encoding") != "aes128gcm" {
		t.Fatalf("push headers: %v", got)
	}
	mu.Unlock()
	gone.Store(true)
	f.notify(u.Id, "arrived", "/", time.Minute, "Budi", "B 1234 XYZ")
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := s.app.FindRecordById("devices", dev.Id); err != nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("a gone subscription was kept")
		}
	}
	if fill(notices["offer"]["id"].body, []string{"Rp 9.500", "300 m", "Jl. Sudirman"}) != "Jemput 300 m dari Anda · Jl. Sudirman" {
		t.Fatal("notice placeholders")
	}
}

func TestWeb(t *testing.T) {
	dir := t.TempDir()
	boot := "\n\t__sveltekit = {};\n"
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><script>"+boot+"</script>"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "_app", "immutable"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "_app", "immutable", "app.abc.js"), []byte("x"), 0o644)
	s := serve(t, Config{PublicDir: dir})

	r := s.do("GET", "/driver/history", "", nil)
	h := r.raw.Header()
	if r.code != 200 || !strings.Contains(r.raw.Body.String(), "__sveltekit") || h.Get("Cache-Control") != "no-cache" {
		t.Fatalf("app route: %d %v", r.code, h)
	}
	if p := h.Get("Content-Security-Policy"); !strings.Contains(p, "script-src 'self' 'sha256-") || !strings.HasSuffix(p, "frame-ancestors 'none'") || p != csp([]byte("<script>"+boot+"</script>")) || !strings.Contains(csp(nil, "https://cdn.example.org/qris.png", "/local.png"), "img-src 'self' data: blob: https://tiles.openfreemap.org https://cdn.example.org;") {
		t.Fatalf("csp: %s", p)
	}
	if r := s.do("GET", "/_app/immutable/app.abc.js", "", nil); r.code != 200 || r.raw.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("hashed file: %d %v", r.code, r.raw.Header())
	}
	if r := s.do("GET", "/_app/immutable/gone.js", "", nil); r.code != 404 || r.raw.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("missing hashed file: %d %v", r.code, r.raw.Header())
	}
	if r := s.do("GET", "/api/health", "", nil); r.raw.Header().Get("Content-Security-Policy") != "" {
		t.Fatal("the API got the web app's headers")
	}
}

// driver adds an approved bike driver near A, with fields on top.
func (s *server) driver(name string, fields map[string]any) (*core.Record, string) {
	u, tok := s.user(name, "")
	col, _ := s.app.FindCollectionByNameOrId("drivers")
	d := core.NewRecord(col)
	d.Load(map[string]any{"user": u.Id, "status": "approved", "vehicle_type": "bike", "vehicle_brand": "Honda", "vehicle_model": "Beat",
		"vehicle_color": "Hitam", "plate": "B 1234 XYZ", "location": types.GeoPoint{Lat: -6.201, Lon: 106.82}})
	d.Load(fields)
	if err := s.app.Save(d); err != nil {
		s.t.Fatal(err)
	}
	return d, tok
}

// device subscribes a user to push with junk keys, so nothing is ever sent.
func (s *server) device(user string) {
	col, _ := s.app.FindCollectionByNameOrId("devices")
	d := core.NewRecord(col)
	d.Load(map[string]any{"user": user, "endpoint": "https://push.invalid/" + user, "p256dh": "x", "auth": "y"})
	if err := s.app.Save(d); err != nil {
		s.t.Fatal(err)
	}
}

func ago(d time.Duration) types.DateTime { return types.NowDateTime().Add(-d) }

// With nobody near who has the app open, a driver with the app in the background gets the offer by push, an offline
// driver who asked for it is woken, and the search waits longer for them.
func TestStandbyAndWake(t *testing.T) {
	s := serve(t, Config{Wave: 2 * time.Second, SearchTimeout: 2 * time.Second})
	_, rt := s.user("Rina", "+6281234567890")
	standby, st := s.driver("Standby", map[string]any{"online": true, "location_at": ago(5 * time.Minute)})
	deaf, _ := s.driver("Deaf", map[string]any{"online": true, "location_at": ago(5 * time.Minute)}) // no push: can't hear it
	gone, _ := s.driver("Gone", map[string]any{"online": true, "location_at": ago(20 * time.Minute)})
	sleeper, sleeperTok := s.driver("Sleeper", map[string]any{"wake": true})
	asleep, _ := s.driver("Asleep", nil)
	for _, d := range []*core.Record{standby, gone, sleeper, asleep} {
		s.device(d.GetString("user"))
	}

	start := time.Now()
	r := s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": 38000})
	s.want(r, 200, "ordering")
	id := r.body["id"].(string)
	o := s.pending(standby.GetString("user"), time.Second)
	if o == "" {
		t.Fatal("no offer for the driver on standby")
	}
	if s.record("offers", o).GetDateTime("expires_at").Time().Before(start.Add(3 * time.Second)) {
		t.Fatal("a standby offer has no extra time to answer")
	}
	for _, d := range []*core.Record{deaf, gone, sleeper, asleep} {
		if _, err := s.app.FindFirstRecordByFilter("offers", "driver = {:d}", dbx.Params{"d": d.GetString("user")}); err == nil {
			t.Fatalf("%s got an offer", d.GetString("plate"))
		}
	}
	if s.record("drivers", sleeper.Id).GetDateTime("woken_at").IsZero() || !s.record("drivers", asleep.Id).GetDateTime("woken_at").IsZero() {
		t.Fatal("woke the wrong drivers")
	}
	s.want(s.post("/api/fj/offers/"+o+"/decline", st, nil), 200, "declining")

	// Past the usual search time, the search still waits for the driver it woke; their going online brings the offer at once.
	time.Sleep(time.Until(start.Add(2300 * time.Millisecond)))
	if st := s.record("trips", id).GetString("status"); st != "requested" {
		t.Fatalf("trip %s before the longer search ran out", st)
	}
	s.want(s.post("/api/fj/driver/online", sleeperTok, map[string]any{"online": true, "lat": -6.201, "lon": 106.82}), 200, "woken driver going online")
	if o = s.pending(sleeper.GetString("user"), 500*time.Millisecond); o == "" {
		t.Fatal("the driver who woke waited for the next wave")
	}
	s.want(s.post("/api/fj/offers/"+o+"/accept", sleeperTok, nil), 200, "accepting")
}

// Trips a driver walked away from don't stay stuck: the rider can end the ride, and the sweep hands back or closes the rest.
func TestSweepAndEnd(t *testing.T) {
	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Second})
	f := s.f
	_, rt := s.user("Rina", "+6281234567890")
	d, dt := s.driver("Budi", nil)
	driver := d.GetString("user")
	ride := func(steps ...string) string {
		s.want(s.post("/api/fj/driver/online", dt, map[string]any{"online": true, "lat": -6.201, "lon": 106.82}), 200, "going online")
		r := s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": 38000})
		s.want(r, 200, "ordering")
		id := r.body["id"].(string)
		s.want(s.post("/api/fj/offers/"+s.pending(driver, 2*time.Second)+"/accept", dt, nil), 200, "accepting")
		for _, step := range steps {
			s.want(s.post("/api/fj/trips/"+id+"/"+step, dt, nil), 200, step)
		}
		return id
	}
	age := func(id string, d time.Duration) { // as if everything on the trip happened d ago
		tr := s.record("trips", id)
		for _, k := range []string{"driver_location_at", "accepted_at", "arrived_at", "started_at"} {
			if !tr.GetDateTime(k).IsZero() {
				tr.Set(k, ago(d))
			}
		}
		if err := s.app.Save(tr); err != nil {
			t.Fatal(err)
		}
	}

	// The rider can end a ride only once the driver's app has gone quiet.
	id := ride("arrive", "start")
	s.want(s.post("/api/fj/trips/"+id+"/end", dt, nil), 403, "the driver ending as the rider")
	s.want(s.post("/api/fj/trips/"+id+"/end", rt, nil), 409, "ending while the driver is active")
	age(id, 3*time.Minute)
	s.want(s.post("/api/fj/trips/"+id+"/end", rt, nil), 200, "ending for a silent driver")
	if tr := s.record("trips", id); tr.GetString("status") != "completed" || tr.GetString("ended_by") != "rider" || tr.GetString("rider_phone") != "" {
		t.Fatalf("ended trip: %v", tr)
	}

	// Silent on the way to the pickup: warned at 5 minutes; at 10 the trip goes back to the search and the driver offline.
	id = ride()
	age(id, 6*time.Minute)
	f.sweep()
	if f.warned[id] == "" || s.record("trips", id).GetString("status") != "accepted" {
		t.Fatal("a driver silent for 6 minutes wasn't warned, or already lost the trip")
	}
	age(id, 11*time.Minute)
	f.sweep()
	if tr := s.record("trips", id); tr.GetString("status") != "requested" || tr.GetString("driver") != "" || tr.GetString("driver_phone") != "" {
		t.Fatalf("a silent driver kept the trip: %v", tr)
	}
	if s.record("drivers", d.Id).GetBool("online") {
		t.Fatal("the silent driver is still online")
	}
	s.want(s.post("/api/fj/trips/"+id+"/cancel", rt, nil), 200, "cancelling the handed-back trip")

	// A ride long past its time is completed; a pickup nobody moved on from in an hour is cancelled.
	id = ride("arrive", "start")
	age(id, 3*time.Hour)
	f.sweep()
	if tr := s.record("trips", id); tr.GetString("status") != "completed" || tr.GetString("ended_by") != "system" {
		t.Fatalf("overdue ride: %v", tr)
	}
	id = ride("arrive")
	age(id, 61*time.Minute)
	f.sweep()
	if tr := s.record("trips", id); tr.GetString("status") != "cancelled" || tr.GetString("cancelled_by") != "system" || tr.GetString("rider_phone") != "" {
		t.Fatalf("stuck pickup: %v", tr)
	}
	if n := s.record("drivers", d.Id).GetInt("trip_count"); n != 2 {
		t.Fatalf("trip_count %d, want 2", n)
	}
}

// A driver's personal link makes them a rider's favorite. Only staff make staff, and staff hear of new drivers and SOS.
func TestDriverLinkAndStaff(t *testing.T) {
	s := serve(t, Config{})
	staff := s.staff()
	rider, rt := s.user("Rina", "+6281234567890")
	d, dt := s.driver("Budi", nil)
	code := d.GetString("code")
	if len(code) != 8 {
		t.Fatalf("driver code %q", code)
	}
	r := s.do("GET", "/api/fj/d/"+code, "", nil)
	s.want(r, 200, "opening a driver link")
	if r.body["driver_name"] != "Budi" || r.body["plate"] != "B 1234 XYZ" || r.body["vehicle"] != "Honda Beat Hitam" || r.body["favorite"] != false || r.body["driver_phone"] != nil {
		t.Fatalf("driver link: %v", r.body)
	}
	s.want(s.do("GET", "/api/fj/d/abcdefgh", "", nil), 404, "a wrong code")
	s.want(s.post("/api/fj/d/"+code, "", nil), 401, "favoriting signed out")
	s.want(s.post("/api/fj/d/"+code, dt, nil), 400, "favoriting yourself")
	s.want(s.post("/api/fj/d/"+code, rt, nil), 204, "favoriting")
	s.want(s.post("/api/fj/d/"+code, rt, nil), 204, "favoriting twice")
	if n, _ := s.app.CountRecords("favorites", dbx.HashExp{"user": rider.Id, "driver": d.GetString("user")}); n != 1 {
		t.Fatalf("%d favorites, want 1", n)
	}
	if r := s.do("GET", "/api/fj/d/"+code, rt, nil); r.body["favorite"] != true {
		t.Fatalf("driver link once a favorite: %v", r.body)
	}
	// Drivers can't pick their code; a suspended driver's link stops working.
	s.want(s.do("PATCH", "/api/collections/drivers/records/"+d.Id, dt, map[string]any{"code": "aaaaaaaa", "wake": true}), 200, "driver edit")
	if r := s.record("drivers", d.Id); r.GetString("code") != code || !r.GetBool("wake") {
		t.Fatalf("driver edit: code %q, wake %v", r.GetString("code"), r.GetBool("wake"))
	}
	s.want(s.do("PATCH", "/api/collections/drivers/records/"+d.Id, staff, map[string]any{"status": "suspended"}), 200, "suspending")
	s.want(s.do("GET", "/api/fj/d/"+code, "", nil), 404, "a suspended driver's link")

	if r := s.do("PATCH", "/api/collections/users/records/"+rider.Id, rt, map[string]any{"staff": true}); r.code == 200 {
		t.Fatal("a user made themselves staff")
	}
	s.want(s.do("PATCH", "/api/collections/users/records/"+rider.Id, staff, map[string]any{"staff": true}), 200, "staff making staff")
	var hits atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer fake.Close()
	key, _ := ecdh.P256().GenerateKey(rand.Reader)
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	col, _ := s.app.FindCollectionByNameOrId("devices")
	dev := core.NewRecord(col)
	b64 := base64.RawURLEncoding.EncodeToString
	dev.Load(map[string]any{"user": rider.Id, "endpoint": fake.URL + "/staff", "p256dh": b64(key.PublicKey().Bytes()), "auth": b64(secret)})
	if err := s.app.Save(dev); err != nil {
		t.Fatal(err)
	}
	heard := func(want int32, what string) {
		for end := time.Now().Add(3 * time.Second); hits.Load() < want; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("staff weren't told of %s", what)
			}
		}
	}
	u, tok := s.user("Agus", "")
	s.want(s.post("/api/collections/drivers/records", tok, map[string]any{"user": u.Id, "vehicle_type": "bike", "vehicle_brand": "Honda",
		"vehicle_model": "Vario", "vehicle_color": "Putih", "plate": "B 4321 XYZ"}), 200, "driver signup")
	heard(1, "a new driver")
	s.want(s.post("/api/collections/reports/records", tok, map[string]any{"user": u.Id, "kind": "sos"}), 200, "SOS")
	heard(2, "an SOS")
}
