package fj

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

// verified are what staff checked before approving; changing one sends the driver back for review.
var verified = []string{"vehicle_type", "vehicle_brand", "vehicle_model", "vehicle_color", "plate", "photo", "sim", "stnk"}

// driverFiles are the files a driver sends and the bucket each goes to (see storage.go), with the most each holds.
var driverFiles = map[string]string{"photo": "photos", "qris": "photos", "ktp": "docs", "sim": "docs", "stnk": "docs", "selfie": "docs"}
var bucketLimit = map[string]int{"photos": 5 << 20, "docs": 10 << 20}

// fileTypes are what phones send: photos, and for documents PDF and HEIC too, which many riders' phones can't show. Go
// can't recognise HEIC, so that one is taken as the phone declares it.
var fileTypes = map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp", "image/heic": "heic", "application/pdf": "pdf"}

const codeAlphabet = "abcdefghijkmnpqrstuvwxyz23456789" // no l, o, 0 or 1 to misread

// randomString draws n characters from alphabet (at most 256 of them), unpredictably.
func randomString(n int, alphabet string) string {
	out, b := make([]byte, 0, n), make([]byte, 1)
	for len(out) < n {
		_, _ = rand.Read(b)
		if int(b[0]) < 256-256%len(alphabet) { // no character more likely than another
			out = append(out, alphabet[int(b[0])%len(alphabet)])
		}
	}
	return string(out)
}

func invalid(field string) *problem {
	return &problem{status: http.StatusBadRequest, code: "invalid", data: map[string]any{"field": field}}
}

type stored struct{ bucket, path string }

func (f *fj) remove(files []stored) {
	byBucket := map[string][]string{}
	for _, s := range files {
		byBucket[s.bucket] = append(byBucket[s.bucket], s.path)
	}
	for bucket, paths := range byBucket {
		if err := f.removeFiles(bucket, paths...); err != nil {
			f.app.Logger().Error("removing files", "bucket", bucket, "error", err)
		}
	}
}

// putFile checks a file a driver sent and stores it under their id; it returns where.
func (f *fj) putFile(user, field string, fh *multipart.FileHeader) (stored, error) {
	s := stored{bucket: driverFiles[field]}
	file, err := fh.Open()
	if err != nil {
		return s, err
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, int64(bucketLimit[s.bucket])+1))
	if err != nil {
		return s, err
	}
	typ := http.DetectContentType(body)
	if typ == "application/octet-stream" && fh.Header.Get("Content-Type") == "image/heic" {
		typ = "image/heic"
	}
	ext, ok := fileTypes[typ]
	if !ok || len(body) > bucketLimit[s.bucket] || s.bucket != "docs" && (ext == "pdf" || ext == "heic") {
		return s, invalid(field)
	}
	s.path = user + "/" + field + "-" + randomString(12, codeAlphabet) + "." + ext
	if f.cfg.testSite() {
		s.path = f.cfg.Schema + "/" + s.path // the live site's buckets, in a folder of the test site's own
	}
	return s, f.upload(s.bucket, s.path, typ, bytes.NewReader(body))
}

// saveDriver signs someone up as a driver, or changes their vehicle or documents: a multipart form with the
// vehicle's fields and any of the files. A changed vehicle or document is checked again, and staff hear of
// every new driver and every change to check.
func (f *fj) saveDriver(e *Event) error {
	if f.cfg.closed("bike") { // before anything is read: no documents while closed
		return reply(e, fail(http.StatusForbidden, "not_open"))
	}
	if err := e.Request.ParseMultipartForm(8 << 20); err != nil {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	form := e.Request.MultipartForm
	defer form.RemoveAll()
	if f.cfg.closed(strings.TrimSpace(e.Request.PostFormValue("vehicle_type"))) {
		return reply(e, fail(http.StatusForbidden, "not_open"))
	}
	var uploaded []stored
	paths := map[string]string{}
	for field := range driverFiles {
		if fhs := form.File[field]; len(fhs) > 0 {
			s, err := f.putFile(e.Auth.Id, field, fhs[0])
			if err != nil {
				f.remove(uploaded)
				return reply(e, err)
			}
			uploaded = append(uploaded, s)
			paths[field] = s.path
		}
	}
	var d *store.Record
	var replaced []stored
	review := false
	err := f.app.RunInTransaction(func(tx *store.DB) error {
		replaced = nil
		var err error
		d, err = tx.FindFirstRecordByFilter("drivers", "user_id = {:u}", store.Params{"u": e.Auth.Id})
		isNew := errors.Is(err, sql.ErrNoRows)
		if isNew {
			d = store.NewRecord("drivers")
			d.Load(map[string]any{"user_id": e.Auth.Id, "status": "pending", "code": randomString(8, codeAlphabet)})
		} else if err != nil {
			return err
		}
		before, status := map[string]string{}, d.GetString("status")
		for _, k := range verified {
			before[k] = d.GetString(k)
		}
		for _, k := range []string{"vehicle_type", "vehicle_brand", "vehicle_model", "vehicle_color", "plate"} {
			if v, ok := form.Value[k]; ok && len(v) > 0 {
				d.Set(k, strings.TrimSpace(v[0]))
			}
		}
		for field, path := range paths {
			if old := d.GetString(field); old != "" {
				replaced = append(replaced, stored{driverFiles[field], old})
			}
			d.Set(field, path)
		}
		required := []string{"photo", "sim", "stnk"}
		if isNew || status == "rejected" {
			required = append(required, "ktp", "selfie") // deleted once staff approve, or a month after they don't
		}
		for _, k := range required {
			if d.GetString(k) == "" {
				return invalid(k)
			}
		}
		changed := false
		for _, k := range verified {
			changed = changed || d.GetString(k) != before[k]
		}
		if status == "rejected" || !isNew && changed && status == "approved" {
			d.Load(map[string]any{"status": "pending", "online": false, "note": ""})
		}
		review = isNew || status == "rejected" || changed && status != "pending"
		// A suspended driver back with a new account. Staff decide: a motorbike can be sold, and a number reused.
		banned := false
		if err := tx.QueryRow("select exists (select 1 from banned where driver::text <> $1 and (plate = $2 or phone <> '' and phone = $3))",
			d.Id, d.GetString("plate"), e.Auth.GetString("phone")).Scan(&banned); err != nil {
			return err
		}
		d.Set("banned_before", banned)
		if d.GetString("status") == "pending" {
			// They know. Left to the sweep, it would change the row under staff who have it open (see reviewDriver).
			d.Set("told", "pending")
		}
		return tx.Save(d)
	})
	if err != nil {
		f.remove(uploaded)
		return reply(e, err)
	}
	f.remove(replaced)
	if review {
		key := "staff_driver"
		if d.GetBool("banned_before") {
			key = "staff_banned"
		}
		f.notifyStaff(key, e.Auth.GetString("name"), d.GetString("plate"))
	}
	return e.JSON(http.StatusOK, d)
}

// keepDocs is how long the KTP and selfie of someone who wasn't approved stay, for them to fix the application.
const keepDocs = 30 * 24 * time.Hour

// dropDocs deletes approved drivers' KTP and selfie, which were only needed to check who the driver is, and everyone
// else's after keepDocs. Staff approve in Supabase's dashboard, so the minute sweep does this.
func (f *fj) dropDocs() {
	ds, err := f.app.FindRecordsByFilter("drivers", "(status = 'approved' or updated < {:old}) and (ktp <> '' or selfie <> '')", "", 50, 0,
		store.Params{"old": store.NowDateTime().Add(-keepDocs)})
	if err != nil {
		f.app.Logger().Error("dropping documents", "error", err)
		return
	}
	for _, d := range ds {
		var files []string
		for _, k := range []string{"ktp", "selfie"} {
			if p := d.GetString(k); p != "" {
				files = append(files, p)
			}
		}
		if err := f.removeFiles("docs", files...); err != nil {
			f.app.Logger().Error("dropping documents", "error", err)
			return
		}
		// Only if they weren't sent again meanwhile; the next sweep takes those.
		if _, err := f.app.Exec("update drivers set ktp = '', selfie = '' where id = $1 and ktp = $2 and selfie = $3",
			d.Id, d.GetString("ktp"), d.GetString("selfie")); err != nil {
			f.app.Logger().Error("dropping documents", "error", err)
		}
	}
}

// tellDrivers pushes the result of a review, which staff enter in Supabase's dashboard, to drivers not told yet.
func (f *fj) tellDrivers() {
	ds, err := f.app.FindRecordsByFilter("drivers", "status <> told", "", 50, 0)
	if err != nil {
		f.app.Logger().Error("telling drivers", "error", err)
		return
	}
	for _, d := range ds {
		status := d.GetString("status")
		if _, err := f.app.Exec("update drivers set told = $2 where id = $1", d.Id, status); err != nil {
			f.app.Logger().Error("telling drivers", "error", err)
		} else if status != "pending" {
			f.notify(d.GetString("user_id"), status, "/driver", 24*time.Hour)
		}
	}
}

func (f *fj) driverOnline(e *Event) error {
	var b struct {
		Online bool    `json:"online"`
		Lat    float64 `json:"lat"`
		Lon    float64 `json:"lon"`
	}
	if err := e.BindBody(&b); err != nil {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	p := store.GeoPoint{Lat: b.Lat, Lon: b.Lon}
	if b.Online && !inIndonesia(p) {
		return reply(e, fail(http.StatusBadRequest, "outside_area"))
	}
	var d *store.Record
	was := false
	err := f.app.RunInTransaction(func(tx *store.DB) error {
		var err error
		d, err = tx.FindFirstRecordByFilter("drivers", "user_id = {:u}", store.Params{"u": e.Auth.Id})
		if err != nil {
			return fail(http.StatusNotFound, "not_a_driver")
		}
		was = d.GetBool("online")
		if b.Online && d.GetString("status") != "approved" {
			return fail(http.StatusForbidden, "not_approved")
		}
		if b.Online {
			d.Set("location", p)
			d.Set("location_at", store.NowDateTime())
		}
		d.Set("online", b.Online)
		return tx.Save(d)
	})
	if err != nil {
		return reply(e, err)
	}
	if b.Online {
		f.kickAll() // e.g. woken for a rider nearby: the offer comes now, not after the wave
		if !was {
			f.tellMissed(d)
		}
	} else { // let the search move on instead of waiting out the offer
		offers, _ := f.app.FindRecordsByFilter("offers", "driver = {:u} and status = 'pending'", "", 0, 0, store.Params{"u": e.Auth.Id})
		for _, o := range offers {
			f.setOffer(o.Id, "pending", "declined")
			f.kick(o.GetString("trip"))
		}
	}
	return e.JSON(http.StatusOK, d)
}

// driverPing records where a driver is (the app sends it every 15 s while online, the Android app's service every 5) and
// moves their marker on the rider's map during a trip. Not in a transaction: the pings of 50 drivers were enough to make
// those of others, such as accepting an order, lose their races time after time.
// shortcut: two writes per ping; keep positions in memory once thousands of drivers are online.
func (f *fj) driverPing(e *Event) error {
	tok, _ := strings.CutPrefix(e.Request.Header.Get("Authorization"), "Bearer ")
	user := f.pinger(tok)
	background := user != "" // the Android app's service, not the app itself
	if !background {
		// 401 makes that service stop for good, so never because the database is away.
		if u, err := f.signedIn(e.Request); err != nil {
			return err
		} else if u == nil {
			return reply(e, fail(http.StatusUnauthorized, "unauthorized"))
		} else {
			user = u.Id
		}
	}
	var p store.GeoPoint
	if err := e.BindBody(&p); err != nil || !inIndonesia(p) {
		return reply(e, fail(http.StatusBadRequest, "outside_area"))
	}
	online := false
	err := f.app.QueryRow("update drivers set location = $2, location_at = now() where user_id = $1 returning online", user, p).Scan(&online)
	if errors.Is(err, sql.ErrNoRows) {
		return reply(e, fail(http.StatusNotFound, "not_a_driver"))
	} else if err != nil {
		return err
	}
	riding, err := f.app.Exec("update trips set driver_location = $2, driver_location_at = now() where driver = $1 and "+liveStatuses, user, p)
	if err != nil {
		return err // not "no trip": the app would believe it
	}
	out := map[string]any{"online": online}
	if background {
		out["notices"] = f.collect(user)
		return e.JSON(http.StatusOK, out)
	}
	// Supabase Realtime can miss a change, and a phone the reply to its own: the app shows the trip and the offer it has.
	var trip *store.Record
	if riding > 0 {
		trip, err = f.app.FindFirstRecordByFilter("trips", "driver = {:u} and "+liveStatuses, store.Params{"u": user})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	out["trip"] = trip
	if o, err := f.app.FindFirstRecordByFilter("offers", "driver = {:u} and status = 'pending'", store.Params{"u": user}); err == nil {
		out["offer"] = o
	}
	return e.JSON(http.StatusOK, out)
}

// driverKey gives the Android app a key for its background service, which outlives the hour a sign-in token lasts.
func (f *fj) driverKey(e *Event) error {
	if _, err := f.app.FindFirstRecordByFilter("drivers", "user_id = {:u}", store.Params{"u": e.Auth.Id}); err != nil {
		return reply(e, fail(http.StatusNotFound, "not_a_driver"))
	}
	return e.JSON(http.StatusOK, map[string]string{"key": f.pingKey(e.Auth.Id, time.Now().Add(24*time.Hour))})
}

// pingKey is "<user>.<expiry>.<signature>". It is good for driver/ping only: to say where the driver is and collect
// their notices.
func (f *fj) pingKey(user string, until time.Time) string {
	s := user + "." + strconv.FormatInt(until.Unix(), 10)
	mac := hmac.New(sha256.New, []byte("ping "+f.vapid.Private))
	mac.Write([]byte(s))
	return s + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// pinger is the user a ping key was made for, or "" if it is forged or expired.
func (f *fj) pinger(key string) string {
	user, rest, _ := strings.Cut(key, ".")
	expiry, _, _ := strings.Cut(rest, ".")
	at, err := strconv.ParseInt(expiry, 10, 64)
	if err != nil || time.Now().Unix() > at || !hmac.Equal([]byte(key), []byte(f.pingKey(user, time.Unix(at, 0)))) {
		return ""
	}
	return user
}

// driverLink shows who is behind a driver's personal link (freejek.org/d/<code>), which riders open to make
// them a favorite: what a rider sees on a trip, and nothing to contact them by.
func (f *fj) driverLink(e *Event) error {
	d, u, err := f.linked(e.Request.PathValue("code"))
	if err != nil {
		return reply(e, err)
	}
	if e.Auth, err = f.signedIn(e.Request); err != nil {
		return err
	}
	out := f.card(u, d)
	out["service"], out["trips"] = d.GetString("vehicle_type"), d.GetInt("trip_count")
	out["rating"], out["rating_count"] = percent(d.GetInt("rating_up"), d.GetInt("rating_count")), d.GetInt("rating_count")
	out["favorite"], out["mine"] = false, e.Auth != nil && e.Auth.Id == u.Id
	if e.Auth != nil {
		_, err := f.app.FindFirstRecordByFilter("favorites", "user_id = {:u} and driver = {:d}", store.Params{"u": e.Auth.Id, "d": u.Id})
		if err == nil {
			out["favorite"], out["driver"] = true, u.Id // to order from them
		}
	}
	return e.JSON(http.StatusOK, out)
}

func (f *fj) favoriteLink(e *Event) error {
	d, u, err := f.linked(e.Request.PathValue("code"))
	if err != nil {
		return reply(e, err)
	}
	if u.Id == e.Auth.Id {
		return reply(e, fail(http.StatusBadRequest, "own_link"))
	}
	card := f.card(u, d)
	card["service"] = d.GetString("vehicle_type")
	if err := f.app.RunInTransaction(func(tx *store.DB) error { return favor(tx, e.Auth.Id, u.Id, card) }); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

func (f *fj) linked(code string) (d, u *store.Record, err error) {
	d, err = f.app.FindFirstRecordByFilter("drivers", "code = {:c} and status in ('approved', 'pending')", store.Params{"c": code})
	if err == nil && code != "" && d.GetString("status") == "pending" {
		return nil, nil, fail(http.StatusNotFound, "driver_updating") // e.g. a new car being checked
	}
	if err == nil {
		u, err = f.app.FindRecordById("users", d.GetString("user_id"))
	}
	if err != nil || code == "" {
		return nil, nil, fail(http.StatusNotFound, "not_found")
	}
	return d, u, nil
}

// sendMessage adds a chat message to a trip, while the rider and driver are on it.
func (f *fj) sendMessage(e *Event) error {
	var b struct {
		Text string `json:"text"`
	}
	if err := e.BindBody(&b); err != nil || cut(b.Text, 500) == "" {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	if !f.mayDo(e, "message", 30) {
		return reply(e, fail(http.StatusTooManyRequests, "rate_limited"))
	}
	t, err := f.app.FindRecordById("trips", e.Request.PathValue("id"))
	if err != nil || e.Auth.Id != t.GetString("rider") && e.Auth.Id != t.GetString("driver") {
		return reply(e, fail(http.StatusNotFound, "not_found"))
	}
	switch t.GetString("status") {
	case "accepted", "arrived", "ongoing":
	default:
		return reply(e, fail(http.StatusConflict, "bad_state"))
	}
	m := store.NewRecord("messages")
	m.Load(map[string]any{"trip": t.Id, "sender": e.Auth.Id, "text": cut(b.Text, 500)})
	if err := f.app.Save(m); err != nil {
		return err
	}
	f.chatPush(m)
	return e.JSON(http.StatusOK, m)
}

// createReport files an SOS, a complaint or a lost item for staff, about one of the person's own trips or none.
func (f *fj) createReport(e *Event) error {
	var b struct {
		Kind     string          `json:"kind"`
		Text     string          `json:"text"`
		Trip     string          `json:"trip"`
		Location *store.GeoPoint `json:"location"`
	}
	if err := e.BindBody(&b); err != nil {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	if !f.mayDo(e, "report", 5) { // each one alerts staff: a flood of them would bury a real SOS
		return reply(e, fail(http.StatusTooManyRequests, "rate_limited"))
	}
	if b.Trip != "" {
		t, err := f.app.FindRecordById("trips", b.Trip)
		if err != nil || e.Auth.Id != t.GetString("rider") && e.Auth.Id != t.GetString("driver") {
			return reply(e, fail(http.StatusNotFound, "not_found"))
		}
	}
	r := store.NewRecord("reports")
	r.Load(map[string]any{"user_id": e.Auth.Id, "kind": b.Kind, "text": strings.TrimSpace(b.Text), "trip": b.Trip})
	if b.Location != nil {
		r.Set("location", *b.Location)
	}
	if err := f.app.Save(r); err != nil { // a kind it doesn't know or a text too long: 400 invalid
		return err
	}
	f.reportPush(r)
	return e.JSON(http.StatusOK, r)
}

// reportWithin is how long after a driver's last trip their account must stay, so the rider can still report them.
const reportWithin = 7 * 24 * time.Hour

// held says why an account can't be deleted yet: a driver's last trip was within reportWithin, or someone else's report
// on one of the person's trips is open. One's own report holds nobody: whoever reports may leave, and the trip keeps
// its details for staff. A driver who handed a trip back isn't on it any more; the offer they accepted still says so.
func held(tx *store.DB, id string) error {
	var last *time.Time
	var reported bool
	err := tx.QueryRow(`select greatest(
			(select max(greatest(completed_at, cancelled_at)) from trips where driver = $1),
			(select max(updated) from offers where driver = $1 and status = 'accepted')),
		exists (select 1 from reports where status <> 'closed' and user_id is distinct from $1 and trip in (
			select id from trips where rider = $1 or driver = $1
			union select trip from offers where driver = $1 and status = 'accepted'))`, id).Scan(&last, &reported)
	if err != nil {
		return err
	}
	// First, so a report made right after the trip isn't given away while driver and rider remember each other.
	if last != nil && time.Since(*last) < reportWithin {
		p := fail(http.StatusConflict, "recent_trip")
		p.data = map[string]any{"until": last.Add(reportWithin).Truncate(time.Minute).Add(time.Minute)} // the app shows no seconds
		return p
	}
	if reported {
		return fail(http.StatusConflict, "open_report")
	}
	return nil
}

// deleteAccount deletes the person's account and everything that is only theirs, but not during a trip or while it is
// held. Their name, phone and photo are removed from the trips they shared with others, which then keep no link to them.
// A rider's trips also lose the chat and where exactly they went, unless someone reported the trip: staff may still need
// that.
func (f *fj) deleteAccount(e *Event) error {
	id := e.Auth.Id
	err := f.app.RunInTransaction(func(tx *store.DB) error {
		trips, err := tx.FindRecordsByFilter("trips", "rider = {:u} or driver = {:u}", "", 0, 0, store.Params{"u": id})
		if err != nil {
			return err
		}
		for _, t := range trips {
			switch t.GetString("status") {
			case "requested", "accepted", "arrived", "ongoing":
				return fail(http.StatusConflict, "active_trip")
			}
			fields := []string{"rider_name", "rider_phone"}
			if t.GetString("driver") == id {
				fields = []string{"driver_name", "driver_phone", "driver_photo", "driver_qris"}
			}
			if t.GetString("rider") == id {
				if n, err := tx.CountRecords("reports", "trip = {:t}", store.Params{"t": t.Id}); err != nil {
					return err
				} else if n == 0 {
					fields = append(fields, "pickup_address", "pickup_note", "dropoff_address", "route")
					t.Set("pickup", coarse(t.GetGeoPoint("pickup")))
					t.Set("dropoff", coarse(t.GetGeoPoint("dropoff")))
					t.Set("driver_location", nil) // where the driver finished: the exact destination
					if _, err := tx.Exec("delete from messages where trip = $1", t.Id); err != nil {
						return err
					}
					if _, err := tx.Exec("delete from offers where trip = $1", t.Id); err != nil {
						return err
					}
				}
			}
			for _, k := range fields {
				t.Set(k, "")
			}
			if err := tx.Save(t); err != nil {
				return err
			}
		}
		// The other one counts on the ride; ending it first tells them.
		if n, err := tx.CountRecords("bookings", "(rider = {:u} or driver = {:u}) and "+openBooking, store.Params{"u": id}); err != nil {
			return err
		} else if n > 0 {
			return fail(http.StatusConflict, "open_booking")
		}
		if err := held(tx, id); err != nil {
			return err
		}
		if d, err := tx.FindFirstRecordByFilter("drivers", "user_id = {:u}", store.Params{"u": id}); err == nil {
			// Before the rows that say where they are: if this fails, so does the deletion, and the person can try again.
			files := map[string][]string{}
			for field, bucket := range driverFiles {
				if p := d.GetString(field); p != "" {
					files[bucket] = append(files[bucket], p)
				}
			}
			for bucket, paths := range files {
				if err := f.removeFiles(bucket, paths...); err != nil {
					return err
				}
			}
		}
		_, err = tx.Exec("delete from auth.users where id = $1", id) // and, through the tables' links, their rows
		return err
	})
	if err != nil {
		return reply(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}
