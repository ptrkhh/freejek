package fj

import (
	"strings"
	"testing"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

// Staff check new drivers and answer reports in the app, so a missed alert loses nobody.
func TestStaffReview(t *testing.T) {
	s := serve(t, Config{})
	staff, st := s.user("Sari", "")
	if _, err := s.app.Exec("update users set staff = true where id = $1", staff.Id); err != nil {
		t.Fatal(err)
	}
	agus, at := s.user("Agus", "+6281234567890")
	s.want(s.signup(at, vehicle("B 4321 XYZ"), "photo", "sim", "stnk", "ktp", "selfie"), 200, "signing up")
	s.want(s.post("/api/fj/reports", at, map[string]any{"kind": "sos", "text": "tolong", "location": A}), 200, "an SOS")
	s.driver("Budi", nil) // approved: not waiting

	list := func() (drivers, reports []any) {
		t.Helper()
		r := s.do("GET", "/api/fj/staff", st, nil)
		s.want(r, 200, "the staff list")
		return r.body["drivers"].([]any), r.body["reports"].([]any)
	}
	ds, rs := list()
	if len(ds) != 1 || len(rs) != 1 {
		t.Fatalf("waiting: %v, reports: %v", ds, rs)
	}
	d, rep := ds[0].(map[string]any), rs[0].(map[string]any)
	person := func(m map[string]any) map[string]any { p, _ := m["person"].(map[string]any); return p }
	if person(d)["name"] != "Agus" || person(d)["phone"] != "+6281234567890" || d["plate"] != "B 4321 XYZ" || d["ktp"] != nil {
		t.Fatalf("waiting driver: %v", d)
	}
	if person(rep)["name"] != "Agus" || rep["kind"] != "sos" || rep["location"] == nil {
		t.Fatalf("report: %v", rep)
	}

	one, report := "/api/fj/staff/drivers/"+d["id"].(string), "/api/fj/staff/reports/"+rep["id"].(string)
	yes := map[string]any{"status": "approved", "updated": d["updated"]}
	for _, call := range [][2]string{{"GET", "/api/fj/staff"}, {"GET", one}, {"POST", one}, {"POST", report}} {
		s.want(s.do(call[0], call[1], "", yes), 401, "signed out: "+call[1])
		s.want(s.do(call[0], call[1], at, yes), 404, "a driver approving themselves: "+call[1])
	}

	r := s.do("GET", one, st, nil)
	s.want(r, 200, "the documents")
	for _, k := range []string{"ktp", "sim", "stnk", "selfie"} {
		if u, _ := r.body[k].(string); !strings.HasPrefix(u, s.f.cfg.SupabaseURL+"/storage/v1/object/sign/docs/"+agus.Id+"/"+k+"-") {
			t.Fatalf("%s: %v", k, r.body)
		}
	}

	if r := s.post(one, st, map[string]any{"status": "rejected", "note": " ", "updated": d["updated"]}); r.code != 400 || field(r) != "note" {
		t.Fatalf("sending back without saying why: %d %v", r.code, r.body)
	}
	s.want(s.post(one, st, map[string]any{"status": "suspended", "note": "x", "updated": d["updated"]}), 400, "another status")
	s.want(s.post(one, st, map[string]any{"status": "rejected", "note": "SIM buram", "updated": d["updated"]}), 204, "sending back")
	if got := s.record("drivers", d["id"].(string)); got.GetString("status") != "rejected" || got.GetString("note") != "SIM buram" {
		t.Fatalf("sent back: %v", got)
	}
	s.want(s.signup(at, nil, "sim"), 200, "a new SIM")
	s.want(s.post(one, st, yes), 409, "approving what was sent before")
	ds, _ = list()
	yes["updated"] = ds[0].(map[string]any)["updated"]
	s.want(s.post(one, st, yes), 204, "approving")
	if got := s.record("drivers", d["id"].(string)); got.GetString("status") != "approved" || got.GetString("note") != "" {
		t.Fatalf("approved: %v", got)
	}
	s.want(s.post(one, st, yes), 409, "approving twice")

	s.want(s.post(report, st, map[string]any{"reply": "Kami telepon."}), 204, "answering a report")
	if got := s.record("reports", rep["id"].(string)); got.GetString("status") != "closed" || got.GetString("reply") != "Kami telepon." {
		t.Fatalf("answered: %v", got)
	}
	if ds, rs = list(); len(ds)+len(rs) != 0 {
		t.Fatalf("still waiting: %v %v", ds, rs)
	}
}

// Every morning while something waits, staff hear of it again.
// Fifty complaints older than an SOS neither push it off the list nor stand above it.
func TestStaffSOSFirst(t *testing.T) {
	s := serve(t, Config{})
	staff, st := s.user("Sari", "")
	if _, err := s.app.Exec("update users set staff = true where id = $1", staff.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.app.Exec("insert into reports (user_id, kind, text) select $1, 'other', 'x' from generate_series(1, 50)", staff.Id); err != nil {
		t.Fatal(err)
	}
	_, at := s.user("Agus", "")
	s.want(s.post("/api/fj/reports", at, map[string]any{"kind": "sos", "text": "tolong", "location": A}), 200, "an SOS")
	r := s.do("GET", "/api/fj/staff", st, nil)
	s.want(r, 200, "the staff list")
	if rs := r.body["reports"].([]any); rs[0].(map[string]any)["kind"] != "sos" || len(rs) != 51 {
		t.Fatalf("%d reports, first: %v", len(rs), rs[0])
	}
}

func TestStaffReminder(t *testing.T) {
	s := serve(t, Config{})
	staff, _ := s.user("Sari", "")
	if _, err := s.app.Exec("update users set staff = true where id = $1", staff.Id); err != nil {
		t.Fatal(err)
	}
	told := func(at time.Time, want int, what string) {
		t.Helper()
		s.f.collect(staff.Id)
		s.f.remindStaff(at)
		var got []note
		for end := time.Now().Add(time.Second); len(got) < max(want, 1) && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			got = append(got, s.f.collect(staff.Id)...)
		}
		if len(got) != want || want > 0 && got[0].URL != "/tim" {
			t.Fatalf("%s: %v", what, got)
		}
	}
	nine := time.Date(2026, 12, 27, 9, 0, 0, 0, wib)
	backup := func(at time.Time) {
		t.Helper()
		if _, err := s.app.Exec("insert into kv (key, value) values ('backup', to_jsonb($1::timestamptz)) on conflict (key) do update set value = excluded.value", at); err != nil {
			t.Fatal(err)
		}
	}
	backup(nine.Add(-54 * time.Hour))
	told(nine.Add(-24*time.Hour), 1, "a backup that failed last night")
	backup(nine.Add(100 * time.Hour))
	told(nine, 0, "nobody waiting")
	d, _ := s.driver("Agus", map[string]any{"status": "pending"})
	told(nine.Add(24*time.Hour-time.Minute), 0, "before nine")
	told(nine.Add(24*time.Hour), 1, "a driver waiting")
	told(nine.Add(25*time.Hour), 0, "again the same day")
	if _, err := s.app.Exec("update drivers set status = 'approved' where id = $1", d.Id); err != nil {
		t.Fatal(err)
	}
	r := store.NewRecord("reports")
	r.Load(map[string]any{"kind": "app", "text": "macet"})
	if err := s.app.Save(r); err != nil {
		t.Fatal(err)
	}
	told(nine.Add(48*time.Hour), 1, "a report waiting")
}

// Alerts about a ride that went wrong lead to who to call, for a day.
func TestStaffTrips(t *testing.T) {
	s := serve(t, Config{})
	staff, st := s.user("Sari", "")
	if _, err := s.app.Exec("update users set staff = true where id = $1", staff.Id); err != nil {
		t.Fatal(err)
	}
	rider, _ := s.user("Rina", "+6281234567890")
	d, _ := s.driver("Budi", nil)
	add := func(fields map[string]any) *store.Record {
		trip := store.NewRecord("trips")
		trip.Load(map[string]any{"rider": rider.Id, "service": "bike", "pickup": A, "dropoff": B, "fare": 38000, "payment": "cash"})
		trip.Load(fields)
		if err := s.app.Save(trip); err != nil {
			t.Fatal(err)
		}
		return trip
	}
	budi := d.GetString("user_id")
	add(map[string]any{"driver": budi, "status": "completed"}) // finished as it should
	stuck := add(map[string]any{"driver": budi, "status": "completed", "ended_by": "system"})
	handed := add(map[string]any{"status": "expired"})
	o := store.NewRecord("offers")
	o.Load(map[string]any{"trip": handed.Id, "driver": budi, "status": "accepted", "expires_at": ago(time.Hour)})
	if err := s.app.Save(o); err != nil {
		t.Fatal(err)
	}
	r := s.do("GET", "/api/fj/staff", st, nil)
	s.want(r, 200, "the staff list")
	ts := r.body["trips"].([]any)
	if len(ts) != 2 {
		t.Fatalf("rides to check: %v", ts)
	}
	for i, want := range []string{stuck.Id, handed.Id} {
		x := ts[i].(map[string]any)
		trip := x["trip"].(map[string]any)
		if trip["id"] != want || (x["lost"] == true) != (i == 1) || trip["driver"].(map[string]any)["name"] != "Budi" || trip["rider"].(map[string]any)["phone"] != "+6281234567890" {
			t.Errorf("ride %d: %v", i, x)
		}
	}
}
