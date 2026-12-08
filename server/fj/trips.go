package fj

import (
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/security"
	"github.com/pocketbase/pocketbase/tools/types"
)

const activeStatuses = "(status = 'requested' || status = 'accepted' || status = 'arrived' || status = 'ongoing')"

// noShowWait is how long a driver waits at the pickup before cancelling as a no-show. The app asks for 5 minutes;
// the server takes 4, so a phone clock running a little fast doesn't get a correct cancel refused.
const noShowWait = 4 * time.Minute

func (f *fj) createTrip(e *core.RequestEvent) error {
	var r tripReq
	if err := e.BindBody(&r); err != nil {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	me := e.Auth
	if me.GetString("phone") == "" {
		return reply(e, fail(http.StatusBadRequest, "phone_required"))
	}
	if r.Payment == "" {
		r.Payment = "cash"
	}
	if r.Payment != "cash" && r.Payment != "qris" {
		return reply(e, fail(http.StatusBadRequest, "bad_payment"))
	}
	q, err := f.price(e.Request.Context(), r)
	if err != nil {
		return reply(e, err)
	}
	// Never more than the rider was shown (older apps send nothing and show the floor): if the area got busier or the
	// route changed since the quote, the app shows the new fare before anyone pays it. Once ordered, the fare stays.
	shown := r.Fare
	if shown == 0 {
		shown = q.Fare - q.Surge
	}
	if q.Fare > shown {
		p := fail(http.StatusConflict, "fare_changed")
		p.data = map[string]any{"fare": q.Fare}
		return reply(e, p)
	}
	if r.PayWith != 0 && (r.Payment != "cash" || r.PayWith < q.Fare || r.PayWith > 1000000) {
		return reply(e, fail(http.StatusBadRequest, "bad_pay_with"))
	}
	if r.Driver != "" {
		if _, err := f.app.FindFirstRecordByFilter("favorites", "user = {:u} && driver = {:d}", dbx.Params{"u": me.Id, "d": r.Driver}); err != nil {
			return reply(e, fail(http.StatusBadRequest, "not_favorite"))
		}
	}
	var trip *core.Record
	err = f.app.RunInTransaction(func(tx core.App) error {
		if _, err := tx.FindFirstRecordByFilter("trips", "rider = {:u} && "+activeStatuses, dbx.Params{"u": me.Id}); err == nil {
			return fail(http.StatusConflict, "active_trip")
		}
		col, err := tx.FindCachedCollectionByNameOrId("trips")
		if err != nil {
			return err
		}
		trip = core.NewRecord(col)
		trip.Load(map[string]any{
			"rider": me.Id, "preferred_driver": r.Driver, "service": q.Service, "status": "requested",
			"pickup": r.Pickup, "pickup_address": cut(r.PickupAddress, 200), "pickup_note": cut(r.PickupNote, 140),
			"dropoff": r.Dropoff, "dropoff_address": cut(r.DropoffAddress, 200),
			"route": q.Shape, "distance_m": q.Meters, "duration_s": q.Seconds, "fare": q.Fare, "surge": q.Surge, "zone": q.Zone,
			"payment": r.Payment, "pay_with": r.PayWith, "share_token": security.RandomString(24),
		})
		return tx.Save(trip)
	})
	if err != nil {
		return reply(e, err)
	}
	f.dispatch(trip.Id)
	return e.JSON(http.StatusOK, trip)
}

// Who may move a trip on, and from which status. A driver cancelling before arrival hands the trip back to
// the search; after arrival it means the rider did not show up.
var actions = map[string]map[string]bool{
	"cancel":   {"rider": true, "driver": true},
	"arrive":   {"driver": true},
	"start":    {"driver": true},
	"complete": {"driver": true},
	"end":      {"rider": true}, // for a ride whose driver's app has gone quiet
}

func (f *fj) tripAction(e *core.RequestEvent) error {
	id, action := e.Request.PathValue("id"), e.Request.PathValue("action")
	if action == "rate" {
		return f.rate(e, id)
	}
	if actions[action] == nil {
		return reply(e, fail(http.StatusNotFound, "unknown_action"))
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = e.BindBody(&body)
	me := e.Auth.Id
	var trip *core.Record
	var after func()
	err := f.app.RunInTransaction(func(tx core.App) error {
		t, err := tx.FindRecordById("trips", id)
		if err != nil {
			return fail(http.StatusNotFound, "not_found")
		}
		role := ""
		switch me {
		case t.GetString("rider"):
			role = "rider"
		case t.GetString("driver"):
			role = "driver"
		default:
			return fail(http.StatusNotFound, "not_found")
		}
		if !actions[action][role] {
			return fail(http.StatusForbidden, "not_allowed")
		}
		now, st := types.NowDateTime(), t.GetString("status")
		rider, driver, fare := t.GetString("rider"), t.GetString("driver"), t.GetInt("fare")
		switch {
		case action == "cancel" && role == "rider" && (st == "requested" || st == "accepted" || st == "arrived"):
			t.Load(map[string]any{"status": "cancelled", "cancelled_at": now, "cancelled_by": "rider", "cancel_reason": cut(body.Reason, 200)})
			if err := withdrawOffers(tx, id); err != nil {
				return err
			}
			after = func() {
				f.kick(id)
				if driver != "" {
					f.notify(driver, "cancelled", "/driver", time.Hour)
				}
			}
		case action == "cancel" && role == "driver" && st == "accepted":
			clearDriver(t)
			t.Set("status", "requested")
			reason := cut(body.Reason, 200) // the trip lives on, so the driver's reason goes to the staff log instead
			after = func() {
				f.app.Logger().Info("driver handed a trip back", "trip", id, "driver", driver, "reason", reason)
				f.dispatch(id)
				f.notify(rider, "requeued", "/", 10*time.Minute)
			}
		case action == "cancel" && role == "driver" && st == "arrived":
			if now.Time().Sub(t.GetDateTime("arrived_at").Time()) < noShowWait {
				return fail(http.StatusConflict, "too_early")
			}
			t.Load(map[string]any{"status": "cancelled", "cancelled_at": now, "cancelled_by": "driver", "cancel_reason": cut(body.Reason, 200)})
			after = func() { f.notify(rider, "no_show", "/", time.Hour) }
		case action == "arrive" && st == "accepted":
			t.Load(map[string]any{"status": "arrived", "arrived_at": now})
			after = func() {
				f.notify(rider, "arrived", "/", 10*time.Minute, t.GetString("driver_name"), t.GetString("plate"))
			}
		case action == "start" && st == "arrived":
			t.Load(map[string]any{"status": "ongoing", "started_at": now})
		case action == "complete" && st == "ongoing":
			if err := complete(tx, t, ""); err != nil {
				return err
			}
			after = func() { f.notify(rider, "completed", "/", time.Hour, rupiah(fare)) }
		case action == "end" && st == "ongoing":
			if now.Time().Sub(heard(t)) < riderMayEnd {
				return fail(http.StatusConflict, "driver_active")
			}
			if err := complete(tx, t, "rider"); err != nil {
				return err
			}
			after = func() { f.notify(driver, "ended", "/driver", time.Hour) }
		default:
			return fail(http.StatusConflict, "bad_state")
		}
		if s := t.GetString("status"); s == "completed" || s == "cancelled" {
			t.Set("rider_phone", "") // contact details only live as long as the trip
			t.Set("driver_phone", "")
		}
		trip = t
		return tx.Save(t)
	})
	if err != nil {
		return reply(e, err)
	}
	if after != nil {
		after()
	}
	return e.JSON(http.StatusOK, trip)
}

// complete ends a ride; by says who did it for a driver who didn't: the rider, or the system long after.
func complete(tx core.App, t *core.Record, by string) error {
	t.Load(map[string]any{"status": "completed", "completed_at": types.NowDateTime(), "ended_by": by})
	d, err := tx.FindFirstRecordByFilter("drivers", "user = {:u}", dbx.Params{"u": t.GetString("driver")})
	if err != nil {
		return nil
	}
	d.Set("trip_count", d.GetInt("trip_count")+1)
	return tx.Save(d)
}

// clearDriver undoes an accept: the trip goes back to the search without the driver's or rider's details.
func clearDriver(t *core.Record) {
	for _, k := range []string{"driver", "accepted_at", "driver_location", "driver_location_at", "rider_name", "rider_phone",
		"rider_rating", "rider_rating_count", "driver_name", "driver_phone", "driver_photo", "driver_rating",
		"driver_rating_count", "driver_trips", "vehicle", "plate", "driver_qris"} {
		t.Set(k, nil)
	}
}

func (f *fj) offerAction(e *core.RequestEvent) error {
	id, action := e.Request.PathValue("id"), e.Request.PathValue("action")
	if action != "accept" && action != "decline" {
		return reply(e, fail(http.StatusNotFound, "unknown_action"))
	}
	me := e.Auth
	var trip *core.Record
	var tripID string
	err := f.app.RunInTransaction(func(tx core.App) error {
		o, err := tx.FindRecordById("offers", id)
		if err != nil || o.GetString("driver") != me.Id {
			return fail(http.StatusNotFound, "not_found")
		}
		tripID = o.GetString("trip")
		if o.GetString("status") != "pending" || o.GetDateTime("expires_at").Time().Before(time.Now().Add(-3*time.Second)) {
			return fail(http.StatusConflict, "offer_gone")
		}
		if action == "decline" {
			o.Set("status", "declined")
			return tx.Save(o)
		}
		t, err := tx.FindRecordById("trips", tripID)
		if err != nil || t.GetString("status") != "requested" {
			return fail(http.StatusConflict, "offer_gone")
		}
		d, err := tx.FindFirstRecordByFilter("drivers", "user = {:u}", dbx.Params{"u": me.Id})
		if err != nil || d.GetString("status") != "approved" {
			return fail(http.StatusForbidden, "not_approved")
		}
		if _, err := tx.FindFirstRecordByFilter("trips", "driver = {:u} && "+liveStatuses, dbx.Params{"u": me.Id}); err == nil {
			return fail(http.StatusConflict, "busy")
		}
		rider, err := tx.FindRecordById("users", t.GetString("rider"))
		if err != nil {
			return err
		}
		snapshot(t, rider, me, d)
		t.Load(map[string]any{"status": "accepted", "driver": me.Id, "accepted_at": types.NowDateTime()})
		if err := tx.Save(t); err != nil {
			return err
		}
		o.Set("status", "accepted")
		if err := tx.Save(o); err != nil {
			return err
		}
		trip = t
		return withdrawOffers(tx, tripID)
	})
	if err != nil {
		return reply(e, err)
	}
	f.kick(tripID)
	if trip == nil {
		return e.JSON(http.StatusOK, map[string]any{"status": "declined"})
	}
	f.notify(trip.GetString("rider"), "accepted", "/", 10*time.Minute, trip.GetString("driver_name"), trip.GetString("vehicle")+" · "+trip.GetString("plate"))
	return e.JSON(http.StatusOK, trip)
}

// snapshot copies what each side needs to find the other. Phone numbers only with their owner's consent.
func snapshot(t, rider, user, d *core.Record) {
	phone := func(u *core.Record) string {
		if u.GetBool("share_phone") {
			return u.GetString("phone")
		}
		return ""
	}
	t.Load(card(user, d))
	t.Load(map[string]any{
		"rider_name": rider.GetString("name"), "rider_phone": phone(rider),
		"rider_rating": percent(rider.GetInt("rating_up"), rider.GetInt("rating_count")), "rider_rating_count": rider.GetInt("rating_count"),
		"driver_phone":  phone(user),
		"driver_rating": percent(d.GetInt("rating_up"), d.GetInt("rating_count")), "driver_rating_count": d.GetInt("rating_count"),
		"driver_trips": d.GetInt("trip_count"), "driver_qris": driverFile(d, "qris"),
		"driver_location":    d.GetGeoPoint("location"),
		"driver_location_at": d.GetDateTime("location_at"),
	})
}

// card is how a rider recognises a driver, on a trip and in their favorites.
func card(user, d *core.Record) map[string]any {
	return map[string]any{"driver_name": user.GetString("name"), "driver_photo": driverFile(d, "photo"), "plate": d.GetString("plate"),
		"vehicle": strings.TrimSpace(d.GetString("vehicle_brand") + " " + d.GetString("vehicle_model") + " " + d.GetString("vehicle_color"))}
}

func driverFile(d *core.Record, field string) string {
	if name := d.GetString(field); name != "" {
		return "/api/files/drivers/" + d.Id + "/" + name
	}
	return ""
}

// rate records a thumbs up or down for the other person on a trip, once. Blocking keeps the two apart in
// future dispatch; a rider can also keep the driver as a favorite.
func (f *fj) rate(e *core.RequestEvent, id string) error {
	var b struct {
		Good     bool     `json:"good"`
		Tags     []string `json:"tags"`
		Comment  string   `json:"comment"`
		Block    bool     `json:"block"`
		Favorite bool     `json:"favorite"`
	}
	if err := e.BindBody(&b); err != nil {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	if len(b.Tags) > 10 {
		b.Tags = b.Tags[:10]
	}
	for i := range b.Tags {
		b.Tags[i] = cut(b.Tags[i], 40)
	}
	me := e.Auth.Id
	err := f.app.RunInTransaction(func(tx core.App) error {
		t, err := tx.FindRecordById("trips", id)
		if err != nil {
			return fail(http.StatusNotFound, "not_found")
		}
		rider, driver, st := t.GetString("rider"), t.GetString("driver"), t.GetString("status")
		if me != rider && me != driver {
			return fail(http.StatusNotFound, "not_found")
		}
		subject := rider
		if me == rider {
			subject = driver
		}
		if subject == "" || (st != "completed" && st != "cancelled") {
			return fail(http.StatusConflict, "bad_state")
		}
		if _, err := tx.FindFirstRecordByFilter("ratings", "trip = {:t} && author = {:a}", dbx.Params{"t": id, "a": me}); err == nil {
			return fail(http.StatusConflict, "already_rated")
		}
		col, err := tx.FindCachedCollectionByNameOrId("ratings")
		if err != nil {
			return err
		}
		r := core.NewRecord(col)
		r.Load(map[string]any{"trip": id, "author": me, "subject": subject, "good": b.Good, "tags": b.Tags, "comment": cut(b.Comment, 500), "block": b.Block})
		if err := tx.Save(r); err != nil {
			return err
		}
		if st != "completed" {
			return nil // a cancelled trip can be reported or blocked, but does not count towards anyone's rating
		}
		var rated *core.Record
		if me == rider {
			rated, err = tx.FindFirstRecordByFilter("drivers", "user = {:u}", dbx.Params{"u": subject})
		} else {
			rated, err = tx.FindRecordById("users", subject)
		}
		if err == nil {
			rated.Set("rating_count", rated.GetInt("rating_count")+1)
			if b.Good {
				rated.Set("rating_up", rated.GetInt("rating_up")+1)
			}
			if err := tx.Save(rated); err != nil {
				return err
			}
		}
		if me != rider || !b.Favorite || b.Block {
			return nil
		}
		return favor(tx, me, subject, map[string]any{"driver_name": t.GetString("driver_name"), "driver_photo": t.GetString("driver_photo"),
			"vehicle": t.GetString("vehicle"), "plate": t.GetString("plate")})
	})
	if err != nil {
		return reply(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

// favor saves a driver as one of the user's favorites, or refreshes how they look there.
func favor(tx core.App, user, driver string, card map[string]any) error {
	fav, err := tx.FindFirstRecordByFilter("favorites", "user = {:u} && driver = {:d}", dbx.Params{"u": user, "d": driver})
	if err != nil {
		col, err := tx.FindCachedCollectionByNameOrId("favorites")
		if err != nil {
			return err
		}
		fav = core.NewRecord(col)
		fav.Load(map[string]any{"user": user, "driver": driver})
	}
	fav.Load(card)
	return tx.Save(fav)
}

// share shows a trip to whoever has its link (family, friends), only while it is live and for an hour after.
func (f *fj) share(e *core.RequestEvent) error {
	token := e.Request.PathValue("token")
	if len(token) < 20 {
		return reply(e, fail(http.StatusNotFound, "not_found"))
	}
	t, err := f.app.FindFirstRecordByFilter("trips", "share_token = {:t}", dbx.Params{"t": token})
	if err != nil {
		return reply(e, fail(http.StatusNotFound, "not_found"))
	}
	st := t.GetString("status")
	out := map[string]any{"status": st}
	ended := t.GetDateTime("completed_at")
	if ended.IsZero() {
		ended = t.GetDateTime("cancelled_at")
	}
	if !ended.IsZero() && time.Since(ended.Time()) > time.Hour {
		return e.JSON(http.StatusOK, out)
	}
	name := strings.Fields(t.GetString("driver_name"))
	if len(name) > 0 {
		out["driver_name"] = name[0]
	}
	for _, k := range []string{"service", "pickup", "pickup_address", "dropoff", "dropoff_address", "route", "vehicle", "plate",
		"accepted_at", "arrived_at", "started_at", "completed_at", "cancelled_at", "updated"} {
		out[k] = t.Get(k)
	}
	if ended.IsZero() {
		out["driver_location"], out["driver_location_at"] = t.Get("driver_location"), t.Get("driver_location_at")
	}
	return e.JSON(http.StatusOK, out)
}

// stats is the public tally on the transparency page: completed trips and the fares that went to drivers in full.
func (f *fj) stats(e *core.RequestEvent) error {
	var out struct {
		Trips   int64 `db:"trips" json:"trips"`
		Fares   int64 `db:"fares" json:"fares"`
		Drivers int64 `db:"drivers" json:"drivers"`
	}
	err := f.app.DB().NewQuery("SELECT (SELECT COUNT(*) FROM trips WHERE status = 'completed') AS trips, " +
		"(SELECT CAST(COALESCE(SUM(fare), 0) AS INTEGER) FROM trips WHERE status = 'completed') AS fares, " +
		"(SELECT COUNT(*) FROM drivers WHERE status = 'approved') AS drivers").One(&out)
	if err != nil {
		return err
	}
	e.Response.Header().Set("Cache-Control", "public, max-age=60")
	return e.JSON(http.StatusOK, out)
}

var counterNames = map[string]bool{"shown": true, "tapped": true, "snoozed": true, "never": true, "done": true}

var wib = time.FixedZone("WIB", 7*3600)

// count adds one to an anonymous daily counter of how riders respond to the donation ask.
func (f *fj) count(e *core.RequestEvent) error {
	var b struct {
		Name string `json:"name"`
	}
	if err := e.BindBody(&b); err != nil || !counterNames[b.Name] {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	_, err := f.app.DB().NewQuery("INSERT INTO counters (id, day, name, count) VALUES ({:id}, {:day}, {:name}, 1) " +
		"ON CONFLICT(day, name) DO UPDATE SET count = count + 1").
		Bind(dbx.Params{"id": security.RandomStringWithAlphabet(15, "abcdefghijklmnopqrstuvwxyz0123456789"),
			"day": time.Now().In(wib).Format("2006-01-02"), "name": b.Name}).Execute()
	if err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

// A crash in someone's browser, logged with its stack (admin UI → Logs) so it can be found and fixed.
func (f *fj) clientError(e *core.RequestEvent) error {
	var b struct {
		Message string `json:"message"`
		Stack   string `json:"stack"`
		Path    string `json:"path"`
		Version string `json:"version"`
	}
	if err := e.BindBody(&b); err != nil || b.Message == "" {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	f.app.Logger().Warn("client error", "message", cut(b.Message, 500), "stack", cut(b.Stack, 4000),
		"path", cut(b.Path, 200), "version", cut(b.Version, 40), "userAgent", cut(e.Request.UserAgent(), 300))
	return e.NoContent(http.StatusNoContent)
}
