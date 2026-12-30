package fj

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

func field(r res) any {
	data, _ := r.body["data"].(map[string]any)
	return data["field"]
}

func TestDriverSignup(t *testing.T) {
	s := serve(t, Config{})
	u, tok := s.user("Agus", "+6281234567890")
	s.want(s.signup("", vehicle("B 4321 XYZ"), "photo"), 401, "signing up signed out")
	if r := s.signup(tok, vehicle("B 4321 XYZ"), "photo", "sim", "stnk", "ktp"); r.code != 400 || field(r) != "selfie" {
		t.Fatalf("a new driver without a selfie: %d %v", r.code, r.body)
	}
	if r := s.signup(tok, vehicle("B4321"), "photo", "sim", "stnk", "ktp", "selfie"); r.code != 400 || field(r) != "plate" {
		t.Fatalf("a bad plate: %d %v", r.code, r.body)
	}
	if len(s.files) != 0 {
		t.Fatalf("a refused form left files behind: %v", s.files)
	}

	form := vehicle("B 4321 XYZ")
	form["status"], form["code"] = "approved", "aaaaaaaa" // not theirs to set
	r := s.signup(tok, form, "photo", "sim", "stnk", "ktp", "selfie")
	s.want(r, 200, "signing up")
	d := s.record("drivers", r.body["id"].(string))
	if d.GetString("user_id") != u.Id || d.GetString("status") != "pending" || len(d.GetString("code")) != 8 || d.GetString("code") == "aaaaaaaa" ||
		!s.stored("photos", d.GetString("photo")) || !s.stored("docs", d.GetString("ktp")) || s.files["docs/"+d.GetString("sim")] != "image/png" {
		t.Fatalf("new driver: %v, files %v", r.body, s.files)
	}
	s.want(s.signup(tok, vehicle("B 4321 XYZ"), "photo"), 200, "sending the form again") // one driver per person
	if n, _ := s.app.CountRecords("drivers", "user_id = {:u}", store.Params{"u": u.Id}); n != 1 {
		t.Fatalf("%d drivers for one person", n)
	}

	// Once staff approve, the sweep deletes the KTP and selfie.
	s.approve(d.Id)
	ktp := s.record("drivers", d.Id).GetString("ktp")
	s.f.dropDocs()
	if d := s.record("drivers", d.Id); d.GetString("ktp") != "" || d.GetString("selfie") != "" || s.stored("docs", ktp) || !s.stored("docs", d.GetString("sim")) {
		t.Fatalf("after approval: ktp %q, files %v", d.GetString("ktp"), s.files)
	}

	// A new plate or photo is checked again: the driver goes offline until it is; the old photo is deleted.
	if _, err := s.app.Exec("update drivers set online = true where id = $1", d.Id); err != nil {
		t.Fatal(err)
	}
	old := s.record("drivers", d.Id).GetString("photo")
	s.want(s.signup(tok, map[string]string{"plate": "B 999 ZZZ"}, "photo"), 200, "a new plate and photo")
	d = s.record("drivers", d.Id)
	if d.GetString("status") != "pending" || d.GetBool("online") || d.GetString("plate") != "B 999 ZZZ" || d.GetString("vehicle_brand") != "Honda" ||
		s.stored("photos", old) || !s.stored("photos", d.GetString("photo")) {
		t.Fatalf("after a change: %v %v", d.GetString("status"), s.files)
	}
}

func TestDriverLinkAndStaff(t *testing.T) {
	s := serve(t, Config{})
	rider, rt := s.user("Rina", "+6281234567890")
	d, dt := s.driver("Budi", map[string]any{"photo": d0photo})
	code := d.GetString("code")
	r := s.do("GET", "/api/fj/d/"+code, "", nil)
	s.want(r, 200, "opening a driver link")
	if r.body["driver_name"] != "Budi" || r.body["plate"] != "B 1234 XYZ" || r.body["vehicle"] != "Honda Beat Hitam" || r.body["favorite"] != false ||
		r.body["driver_phone"] != nil || r.body["driver_photo"] != s.f.cfg.SupabaseURL+"/storage/v1/object/public/photos/"+d0photo {
		t.Fatalf("driver link: %v", r.body)
	}
	s.want(s.do("GET", "/api/fj/d/abcdefgh", "", nil), 404, "a wrong code")
	s.want(s.post("/api/fj/d/"+code, "", nil), 401, "favoriting signed out")
	s.want(s.post("/api/fj/d/"+code, dt, nil), 400, "favoriting yourself")
	s.want(s.post("/api/fj/d/"+code, rt, nil), 204, "favoriting")
	s.want(s.post("/api/fj/d/"+code, rt, nil), 204, "favoriting twice")
	if n, _ := s.app.CountRecords("favorites", "user_id = {:u} and driver = {:d}", store.Params{"u": rider.Id, "d": d.GetString("user_id")}); n != 1 {
		t.Fatalf("%d favorites, want 1", n)
	}
	// What a regular drives goes with them: an order for a car driver must be for a car.
	if _, err := s.app.Exec("update drivers set vehicle_type = 'car' where id = $1", d.Id); err != nil {
		t.Fatal(err)
	}
	s.want(s.post("/api/fj/d/"+code, rt, nil), 204, "favoriting a car driver")
	if fav, err := s.app.FindFirstRecordByFilter("favorites", "user_id = {:u}", store.Params{"u": rider.Id}); err != nil || fav.GetString("service") != "car" {
		t.Fatalf("a car driver's favorite: %v %v", fav, err)
	}
	if r := s.do("GET", "/api/fj/d/"+code, rt, nil); r.body["favorite"] != true || r.body["driver"] != d.GetString("user_id") {
		t.Fatalf("driver link once a favorite: %v", r.body)
	}
	// Drivers can't pick their code, only whether to be woken; a suspended driver's link stops working.
	if _, err := s.as(d.GetString("user_id"), "update drivers set code = 'aaaaaaaa'"); err == nil {
		t.Fatal("a driver picked their code")
	}
	if n, err := s.as(d.GetString("user_id"), "update drivers set wake = true"); n != 1 || err != nil {
		t.Fatalf("asking to be woken: %d %v", n, err)
	}
	if _, err := s.app.Exec("update drivers set status = 'suspended' where id = $1", d.Id); err != nil {
		t.Fatal(err)
	}
	s.want(s.do("GET", "/api/fj/d/"+code, "", nil), 404, "a suspended driver's link")

	if _, err := s.as(rider.Id, "update users set staff = true where id = $1", rider.Id); err == nil {
		t.Fatal("a user made themselves staff")
	}
	if _, err := s.app.Exec("update users set staff = true where id = $1", rider.Id); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer fake.Close()
	key, _ := ecdh.P256().GenerateKey(rand.Reader)
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	dev := store.NewRecord("devices")
	b64 := base64.RawURLEncoding.EncodeToString
	dev.Load(map[string]any{"user_id": rider.Id, "endpoint": fake.URL + "/staff", "p256dh": b64(key.PublicKey().Bytes()), "auth": b64(secret)})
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
	_, tok := s.user("Agus", "")
	s.want(s.signup(tok, vehicle("B 4321 XYZ"), "photo", "sim", "stnk", "ktp", "selfie"), 200, "driver signup")
	heard(1, "a new driver")
	s.want(s.post("/api/fj/reports", tok, map[string]any{"kind": "sos"}), 200, "SOS")
	heard(2, "an SOS")
}

const d0photo = "00000000-0000-4000-8000-000000000000/photo-x.jpg"

func TestChatReportsAndAccount(t *testing.T) {
	s := serve(t, Config{})
	rider, rt := s.user("Rina", "+6281234567890")
	d, dt := s.driver("Budi", map[string]any{"photo": d0photo, "ktp": "k.jpg"})
	_, ot := s.user("Oki", "")
	trip := store.NewRecord("trips")
	trip.Load(map[string]any{"rider": rider.Id, "driver": d.GetString("user_id"), "service": "bike", "status": "accepted", "accepted_at": ago(time.Minute), "fare": 15000,
		"payment": "cash", "pickup": store.GeoPoint{Lon: 106.82, Lat: -6.2}, "dropoff": store.GeoPoint{Lon: 106.82, Lat: -6.28},
		"rider_name": "Rina", "driver_name": "Budi"})
	if err := s.app.Save(trip); err != nil {
		t.Fatal(err)
	}
	chat := "/api/fj/trips/" + trip.Id + "/message"
	s.want(s.post(chat, ot, map[string]any{"text": "hai"}), 404, "a stranger chatting")
	s.want(s.post(chat, rt, map[string]any{"text": "  "}), 400, "an empty message")
	r := s.post(chat, rt, map[string]any{"text": " Saya di depan " + strings.Repeat("x", 600)})
	s.want(r, 200, "chatting")
	if text, _ := r.body["text"].(string); r.body["sender"] != rider.Id || len([]rune(text)) != 500 || !strings.HasPrefix(text, "Saya") {
		t.Fatalf("message: %v", r.body)
	}
	if n, _ := s.as(d.GetString("user_id"), "select 1 from messages where trip = $1", trip.Id); n != 1 {
		t.Fatal("the driver can't read the chat")
	}
	if n, _ := s.as(rider.Id, "insert into messages (trip, sender, text) values ($1, $2, 'x')", trip.Id, rider.Id); n != 0 {
		t.Fatal("a message went around the server")
	}

	s.want(s.post("/api/fj/reports", ot, map[string]any{"kind": "driver", "trip": trip.Id}), 404, "a report on someone else's trip")
	if r := s.post("/api/fj/reports", rt, map[string]any{"kind": "nonsense"}); r.code != 400 || field(r) != "kind" {
		t.Fatalf("a report of an unknown kind: %d %v", r.code, r.body)
	}
	r = s.post("/api/fj/reports", rt, map[string]any{"kind": "lost_item", "trip": trip.Id, "text": "Helm", "status": "closed", "reply": "x", "location": A})
	s.want(r, 200, "a lost item")
	if r.body["status"] == "closed" || r.body["reply"] != "" || r.body["user_id"] != rider.Id || r.body["location"] == nil {
		t.Fatalf("report: %v", r.body)
	}

	s.want(s.do("DELETE", "/api/fj/account", rt, nil), 409, "deleting an account mid-trip")
	if _, err := s.app.Exec("update trips set status = 'completed' where id = $1", trip.Id); err != nil {
		t.Fatal(err)
	}
	s.want(s.post(chat, rt, map[string]any{"text": "hai"}), 409, "chatting after the trip")
	if _, err := s.app.Exec("update reports set status = 'closed'"); err != nil { // staff are done with it: see TestHeldAccounts
		t.Fatal(err)
	}
	s.want(s.do("DELETE", "/api/fj/account", dt, nil), 204, "deleting the driver's account")
	if tr := s.record("trips", trip.Id); tr.GetString("driver") != "" || tr.GetString("driver_name") != "" || tr.GetString("rider_name") != "Rina" {
		t.Fatalf("trip after the driver left: %v %q", tr.GetString("driver"), tr.GetString("driver_name"))
	}
	if n, _ := s.app.CountRecords("drivers", "id = {:id}", store.Params{"id": d.Id}); n != 0 {
		t.Fatal("the driver's row outlived the account")
	}
	s.want(s.do("DELETE", "/api/fj/account", dt, nil), 401, "a deleted account's token")
}

// A suspended driver who deletes the account and signs up again is let through to staff, marked.
func TestSuspendedDriverComesBack(t *testing.T) {
	s := serve(t, Config{})
	files := []string{"photo", "ktp", "sim", "stnk", "selfie"}
	apply := func(name, phone, plate string) (map[string]any, string) {
		t.Helper()
		_, tok := s.user(name, phone)
		r := s.signup(tok, vehicle(plate), files...)
		s.want(r, 200, name+" applying")
		return r.body, tok
	}
	first, tok := apply("Budi", "+6281234567890", "B 1111 AAA")
	set := func(status string) {
		t.Helper()
		if _, err := s.app.Exec("update drivers set status = $2 where id = $1", first["id"], status); err != nil {
			t.Fatal(err)
		}
	}
	if first["banned_before"] != false {
		t.Fatal("a first application is marked")
	}
	set("suspended")
	if d, _ := apply("Agus", "+6281234567891", "B 2222 BBB"); d["banned_before"] != false {
		t.Fatal("somebody else is marked")
	}
	s.want(s.do("DELETE", "/api/fj/account", tok, nil), 204, "deleting the account")
	if d, _ := apply("Budi Baru", "+6281234567892", "B 1111 AAA"); d["banned_before"] != true || d["status"] != "pending" {
		t.Fatalf("back with the same plate: %v %v", d["banned_before"], d["status"])
	}
	if d, _ := apply("Budi Lagi", "+6281234567890", "B 3333 CCC"); d["banned_before"] != true {
		t.Fatal("back with the same number: not marked")
	}

	// Lifting a suspension clears it.
	first, _ = apply("Citra", "+6281234567893", "B 4444 DDD")
	set("suspended")
	set("approved")
	if d, _ := apply("Dewi", "+6281234567894", "B 4444 DDD"); d["banned_before"] != false {
		t.Fatal("marked for a suspension that was lifted")
	}
	if n, err := s.as(first["user_id"].(string), "select * from banned"); err == nil && n > 0 {
		t.Fatal("drivers can read the suspended list")
	}
}

// Riders see the photo and the QRIS, and many phones can't show HEIC; a document may be one.
func TestHEIC(t *testing.T) {
	s := serve(t, Config{})
	u, _ := s.user("Budi", "")
	send := func(field string) error {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, _ := w.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="` + field + `"; filename="a.heic"`}, "Content-Type": {"image/heic"}})
		_, _ = part.Write([]byte("\x00\x00\x00\x24ftypheic\x00\x00\x00\x00"))
		_ = w.Close()
		form, err := multipart.NewReader(&body, w.Boundary()).ReadForm(1 << 20)
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.f.putFile(u.Id, field, form.File[field][0])
		return err
	}
	for field, ok := range map[string]bool{"photo": false, "qris": false, "sim": true, "selfie": true} {
		if err := send(field); (err == nil) != ok {
			t.Errorf("a HEIC as %s: %v", field, err)
		}
	}
}

// Pings come all the time, from everyone. One that arrives while a driver takes an order must not make them lose their
// turn: with 50 drivers online, one tap in eight on "accept" used to end in an error.
func TestPingsDisturbNobody(t *testing.T) {
	s := serve(t, Config{Wave: time.Minute, SearchTimeout: time.Minute})
	rider, _ := s.user("Rina", "")
	riding, tok := s.driver("Agus", nil)
	free, _ := s.driver("Budi", nil)
	trip := func(driver, status string) *store.Record {
		r := store.NewRecord("trips")
		r.Load(map[string]any{"rider": rider.Id, "driver": driver, "service": "bike", "status": status, "pickup": A, "dropoff": B, "fare": 8000, "payment": "cash"})
		if err := s.app.Save(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	ride, order := trip(riding.GetString("user_id"), "ongoing"), trip("", "expired")
	// Now Postgres knows how small the tables are and reads them whole, and then any write to them counts as a conflict.
	if _, err := s.app.Exec("analyze"); err != nil {
		t.Fatal(err)
	}
	tries := 0
	err := s.app.RunInTransaction(func(tx *store.DB) error { // as offerAction does
		tries++
		if _, err := tx.FindFirstRecordByFilter("trips", "driver = {:u} and "+liveStatuses, store.Params{"u": free.GetString("user_id")}); err == nil {
			t.Error("the free driver has a trip")
		}
		if tries == 1 {
			s.want(s.post("/api/fj/driver/ping", tok, A), 200, "ping")
		}
		o, err := tx.FindRecordById("trips", order.Id)
		if err != nil {
			return err
		}
		o.Set("driver", free.GetString("user_id"))
		return tx.Save(o)
	})
	if err != nil || tries != 1 {
		t.Errorf("it took %d tries: %v", tries, err)
	}
	if at := s.record("trips", ride.Id).GetGeoPoint("driver_location"); at.Lat != A["lat"] {
		t.Error("the ping didn't move the driver on the rider's map:", at)
	}
}
