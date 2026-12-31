package fj

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

// Staff check new and changed drivers and answer reports in the app, at /tim. The rest of their work (lifting a
// suspension, correcting a name) is in Supabase's dashboard.

// forStaff lets only staff through; to anyone else the route doesn't exist.
func forStaff(h handler) handler {
	return func(e *Event) error {
		if !e.Auth.GetBool("staff") {
			return reply(e, fail(http.StatusNotFound, "not_found"))
		}
		return h(e)
	}
}

const (
	toCheck  = "status = 'pending'"
	toAnswer = "status <> 'closed'"
)

// staffList is what waits for staff, oldest first, and the last day's rides that went wrong without a report. Documents
// come one driver at a time, from driverDocs.
func (f *fj) staffList(e *Event) error {
	person := func(id string) map[string]string {
		if u, err := f.app.FindRecordById("users", id); id != "" && err == nil {
			return map[string]string{"id": id, "name": u.GetString("name"), "phone": u.GetString("phone")}
		}
		return nil // they deleted their account; a report outlives it
	}
	pick := func(r *store.Record, keys ...string) map[string]any {
		out := map[string]any{}
		for _, k := range keys {
			out[k] = r.Get(k)
		}
		return out
	}
	trip := func(id, driver string) map[string]any {
		t, err := f.app.FindRecordById("trips", id)
		if err != nil {
			return nil
		}
		out := pick(t, "id", "status", "updated", "pickup_address", "dropoff_address", "share_token")
		out["rider"], out["driver"] = person(t.GetString("rider")), person(driver)
		if driver == "" {
			driver = t.GetString("driver")
			out["driver"] = person(driver)
		}
		if d, err := f.app.FindFirstRecordByFilter("drivers", "user_id = {:u}", store.Params{"u": driver}); driver != "" && err == nil {
			out["driver_status"] = d.GetString("status")
		}
		return out
	}

	drivers, reports, trips := []any{}, []any{}, []any{}
	ds, err := f.app.FindRecordsByFilter("drivers", toCheck, "updated", 50, 0)
	if err != nil {
		return err
	}
	for _, d := range ds {
		out := pick(d, "id", "vehicle_type", "vehicle_brand", "vehicle_model", "vehicle_color", "plate", "banned_before", "updated")
		out["photo"], out["person"] = f.driverFile(d, "photo"), person(d.GetString("user_id"))
		drivers = append(drivers, out)
	}
	// An SOS comes first, the newest on top: a pile of complaints must not push it off the list.
	sos, err := f.app.FindRecordsByFilter("reports", "kind = 'sos' and "+toAnswer, "-created", 50, 0)
	if err != nil {
		return err
	}
	rs, err := f.app.FindRecordsByFilter("reports", "kind <> 'sos' and "+toAnswer, "created", 50, 0)
	if err != nil {
		return err
	}
	for _, r := range append(sos, rs...) {
		out := pick(r, "id", "kind", "text", "location", "created")
		out["person"] = person(r.GetString("user_id"))
		if id := r.GetString("trip"); id != "" {
			out["trip"] = trip(id, "")
		}
		reports = append(reports, out)
	}
	day := store.Params{"t": store.NowDateTime().Add(-24 * time.Hour)}
	closed, err := f.app.FindRecordsByFilter("trips", "driver is not null and (ended_by = 'system' or cancelled_by = 'system') and updated > {:t}", "-updated", 50, 0, day)
	if err != nil {
		return err
	}
	for _, t := range closed {
		trips = append(trips, map[string]any{"trip": trip(t.Id, "")})
	}
	// A driver who lost or gave up a pickup isn't on the trip any more; the offer they accepted still says so.
	lost, err := f.app.FindRecordsByFilter("offers", "status = 'accepted' and updated > {:t} and not exists (select 1 from trips where trips.id = offers.trip and trips.driver = offers.driver)", "-updated", 50, 0, day)
	if err != nil {
		return err
	}
	for _, o := range lost {
		trips = append(trips, map[string]any{"lost": true, "trip": trip(o.GetString("trip"), o.GetString("driver"))})
	}
	// Where drivers are needed: no names, and no more of the address than the district.
	none, err := f.app.FindRecordsByFilter("trips", "status = 'expired' and created > {:t}", "-created", 50, 0, store.Params{"t": store.NowDateTime().Add(-7 * 24 * time.Hour)})
	if err != nil {
		return err
	}
	unserved := []any{}
	for _, t := range none {
		out := pick(t, "id", "service", "fare", "created")
		out["area"] = area(t.GetString("pickup_address"))
		unserved = append(unserved, out)
	}
	return e.JSON(http.StatusOK, map[string]any{"drivers": drivers, "reports": reports, "trips": trips, "unserved": unserved})
}

// driverDocs gives links to a waiting driver's documents that work for an hour.
func (f *fj) driverDocs(e *Event) error {
	d, err := f.app.FindFirstRecordByFilter("drivers", "id = {:id} and "+toCheck, store.Params{"id": e.Request.PathValue("id")})
	if err != nil {
		return err
	}
	out := map[string]string{}
	for _, k := range []string{"ktp", "selfie", "sim", "stnk"} {
		if path := d.GetString(k); path != "" {
			if out[k], err = f.signedURL("docs", path, time.Hour); err != nil {
				return err
			}
		}
	}
	return e.JSON(http.StatusOK, out)
}

// reviewDriver approves a driver or sends the application back with a note. updated is the version staff looked at:
// what the driver sent since then hasn't been checked. The minute sweep tells the driver and deletes the KTP.
func (f *fj) reviewDriver(e *Event) error {
	var b struct {
		Status  string    `json:"status"`
		Note    string    `json:"note"`
		Updated time.Time `json:"updated"`
	}
	if err := e.BindBody(&b); err != nil || b.Status != "approved" && b.Status != "rejected" {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	b.Note = strings.TrimSpace(b.Note)
	if b.Status == "approved" {
		b.Note = ""
	} else if b.Note == "" {
		return reply(e, invalid("note"))
	}
	id := e.Request.PathValue("id")
	n, err := f.app.Exec("update drivers set status = $1, note = $2 where id = $3 and "+toCheck+" and updated = $4", b.Status, b.Note, id, b.Updated)
	if err != nil {
		return err
	}
	if n == 0 {
		return reply(e, fail(http.StatusConflict, "review_changed"))
	}
	f.app.Logger().Info("driver reviewed", "driver", id, "status", b.Status, "by", e.Auth.Id)
	return e.NoContent(http.StatusNoContent)
}

// suspendDriver takes an approved driver off Freejek at once; the note tells them why. A ride under way goes on.
func (f *fj) suspendDriver(e *Event) error {
	var b struct {
		Note string `json:"note"`
	}
	if err := e.BindBody(&b); err != nil {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	if b.Note = strings.TrimSpace(b.Note); b.Note == "" {
		return reply(e, invalid("note"))
	}
	user := e.Request.PathValue("user")
	n, err := f.app.Exec("update drivers set status = 'suspended', online = false, note = $1 where user_id = $2 and status = 'approved'", b.Note, user)
	if err != nil {
		return err
	}
	if n == 0 {
		return reply(e, fail(http.StatusConflict, "review_changed"))
	}
	f.app.Logger().Warn("driver suspended", "driver", user, "by", e.Auth.Id)
	return e.NoContent(http.StatusNoContent)
}

// answerReport closes a report; the reply shows on its sender's /bantuan, and a push says so.
func (f *fj) answerReport(e *Event) error {
	var b struct {
		Reply string `json:"reply"`
	}
	if err := e.BindBody(&b); err != nil {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	id := e.Request.PathValue("id")
	b.Reply = strings.TrimSpace(b.Reply)
	n, err := f.app.Exec("update reports set status = 'closed', reply = $1 where id = $2 and "+toAnswer, b.Reply, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return reply(e, fail(http.StatusConflict, "review_changed"))
	}
	f.app.Logger().Info("report closed", "report", id, "by", e.Auth.Id)
	if rep, err := f.app.FindRecordById("reports", id); err == nil && b.Reply != "" && rep.GetString("user_id") != "" {
		f.notify(rep.GetString("user_id"), "report_reply", "/bantuan", 24*time.Hour, cut(b.Reply, 100))
	}
	return e.NoContent(http.StatusNoContent)
}

// remindStaff tells staff each morning, from nine, that something still waits: an alert is easily swiped away.
// shortcut: the day is kept in memory, so a restart later that day reminds once more; keep it in kv if that annoys.
func (f *fj) remindStaff(now time.Time) {
	now = now.In(wib)
	day := now.Format(time.DateOnly)
	if now.Hour() < 9 || f.reminded == day {
		return
	}
	drivers, err := f.app.CountRecords("drivers", toCheck)
	reports, err2 := f.app.CountRecords("reports", toAnswer)
	// The backup service (compose.yaml) writes down when it last succeeded: every night, so a day and two hours is late.
	var late int
	err3 := f.app.QueryRow("select count(*) from kv where key = 'backup' and (value #>> '{}')::timestamptz < $1", now.Add(-26*time.Hour)).Scan(&late)
	if err != nil || err2 != nil || err3 != nil {
		return // the next sweep tries again
	}
	f.reminded = day
	if late > 0 {
		f.notifyStaff("staff_backup")
	}
	if drivers+reports > 0 {
		f.notifyStaff("staff_waiting", strconv.Itoa(drivers), strconv.Itoa(reports))
	}
}
