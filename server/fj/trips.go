package fj

import (
	"crypto/rand"
	"net/http"
	"strings"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

const activeStatuses = "(status = 'requested' or status = 'accepted' or status = 'arrived' or status = 'ongoing')"

// noShowWait is how long a driver waits at the pickup before cancelling as a no-show. The app asks for 5 minutes;
// the server takes 4, so a phone clock running a little fast doesn't get a correct cancel refused.
const noShowWait = 4 * time.Minute

// An account whose orders were cancelled cancelCap times within cancelWindow after a driver had set out waits before
// it orders again. Five drivers in one evening is more than bad luck, also for a rider whose drivers ask them to
// cancel; six hours keeps one account from costing drivers more than 20 rides to a pickup a day, and is over by morning.
const (
	cancelCap    = 5
	cancelWindow = 6 * time.Hour
)

const (
	// nearM is how far from the pickup or destination a driver's phone may say it is, in meters: pins on a campus or a
	// mall are a few hundred off, and so is a phone's position among tall buildings.
	nearM = 500
	// topSpeed, in m/s (108 km/h) along the straight line between them, is faster than any ride through a city.
	topSpeed = 30
)

func (f *fj) createTrip(e *Event) error {
	var r tripReq
	if err := e.BindBody(&r); err != nil {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	me := e.Auth
	q, err := f.orderable(e, &r)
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
		if err := f.regular(me.Id, r.Driver, r.Payment); err != nil {
			return reply(e, err)
		}
	}
	var trip *store.Record
	err = f.app.RunInTransaction(func(tx *store.DB) error {
		if _, err := tx.FindFirstRecordByFilter("trips", "rider = {:u} and "+activeStatuses, store.Params{"u": me.Id}); err == nil {
			return fail(http.StatusConflict, "active_trip")
		}
		trip = store.NewRecord("trips")
		trip.Load(map[string]any{
			"rider": me.Id, "preferred_driver": r.Driver, "service": q.Service, "status": "requested",
			"pickup": r.Pickup, "pickup_address": cut(r.PickupAddress, 200), "pickup_note": cut(r.PickupNote, 140),
			"dropoff": r.Dropoff, "dropoff_address": cut(r.DropoffAddress, 200),
			"route": q.Shape, "distance_m": q.Meters, "duration_s": q.Seconds, "fare": q.Fare, "surge": q.Surge, "zone": q.Zone,
			"payment": r.Payment, "pay_with": r.PayWith, "share_token": rand.Text(),
		})
		return tx.Save(trip)
	})
	if err != nil {
		return reply(e, err)
	}
	f.dispatch(trip.Id)
	return e.JSON(http.StatusOK, trip)
}

// orderable checks that the signed-in rider may order this ride, for now or for later, and prices it.
func (f *fj) orderable(e *Event, r *tripReq) (*priced, error) {
	if f.cfg.closed(r.Service) {
		return nil, fail(http.StatusForbidden, "not_open")
	}
	if e.Auth.GetString("phone") == "" {
		return nil, fail(http.StatusBadRequest, "phone_required")
	}
	if until, err := f.mayOrderFrom(e.Auth.Id); err != nil {
		return nil, err
	} else if !until.IsZero() {
		p := fail(http.StatusTooManyRequests, "too_many_cancels")
		p.data = map[string]any{"until": until}
		return nil, p
	}
	if r.Payment == "" {
		r.Payment = "cash"
	}
	if r.Payment != "cash" && r.Payment != "qris" {
		return nil, fail(http.StatusBadRequest, "bad_payment")
	}
	return f.price(e.Request.Context(), *r)
}

// regular checks that a rider may ask for this driver by name: one of their favorites, whom they can pay that way.
func (f *fj) regular(rider, driver, payment string) error {
	if _, err := f.app.FindFirstRecordByFilter("favorites", "user_id = {:u} and driver = {:d}", store.Params{"u": rider, "d": driver}); err != nil {
		return fail(http.StatusBadRequest, "not_favorite")
	}
	// They would never hear of it: a QRIS order goes only to drivers who have one.
	if payment == "qris" {
		if n, err := f.app.CountRecords("drivers", "user_id = {:d}"+hasQRIS, store.Params{"d": driver}); err != nil {
			return err
		} else if n == 0 {
			return fail(http.StatusBadRequest, "driver_no_qris")
		}
	}
	return nil
}

// mayOrderFrom is when a rider past cancelCap may order again, or zero if they may now. A no-show counts as a cancel:
// it costs the driver more. An order the driver handed back doesn't, as it has no accepted_at any more.
func (f *fj) mayOrderFrom(rider string) (time.Time, error) {
	trips, err := f.app.FindRecordsByFilter("trips", "rider = {:u} and status = 'cancelled' and accepted_at is not null and "+
		"cancelled_by in ('rider', 'driver') and cancelled_at > {:since}", "-cancelled_at", cancelCap, 0,
		store.Params{"u": rider, "since": store.NowDateTime().Add(-cancelWindow)})
	if err != nil || len(trips) < cancelCap {
		return time.Time{}, err
	}
	// The next whole minute, as the app shows no seconds.
	return trips[cancelCap-1].GetDateTime("cancelled_at").Time().Add(cancelWindow).Truncate(time.Minute).Add(time.Minute), nil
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

func (f *fj) tripAction(e *Event) error {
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
	var trip *store.Record
	var after func()
	err := f.app.RunInTransaction(func(tx *store.DB) error {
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
		now, st := store.NowDateTime(), t.GetString("status")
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
				f.notifyRider(t, "requeued", 10*time.Minute)
			}
		case action == "cancel" && role == "driver" && st == "arrived":
			if now.Time().Sub(waitingSince(t)) < noShowWait {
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
			t.Load(map[string]any{"status": "ongoing", "started_at": now, "counted": near(t, "pickup")})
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
	if me != trip.GetString("rider") && me != trip.GetString("driver") {
		trip.Set("share_token", "") // a driver who handed the trip back: the new link isn't theirs
	}
	return e.JSON(http.StatusOK, trip)
}

// waitingSince is when the driver's wait at the pickup began: not before the time a rider booked, however early they came.
func waitingSince(t *store.Record) time.Time {
	arrived, booked := t.GetDateTime("arrived_at").Time(), t.GetDateTime("pickup_at").Time()
	if booked.After(arrived) {
		return booked
	}
	return arrived
}

// near says whether the driver's phone was at one end of the trip ("pickup" or "dropoff") within the last 2 minutes, by
// its own account. On a trip under 1,250 m it has to be nearer, within 0.4 of the distance: the two ends then stay a
// fifth of it apart (60 m on the shortest trip), so a phone that stays put, give or take its GPS, is never at both.
func near(t *store.Record, end string) bool {
	reach := min(nearM, 0.4*haversine(t.GetGeoPoint("pickup"), t.GetGeoPoint("dropoff")))
	return t.GetDateTime("driver_location_at").Time().After(fresh().Time()) && haversine(t.GetGeoPoint("driver_location"), t.GetGeoPoint(end)) < reach
}

// complete ends a ride; by says who did it for a driver who didn't: the rider, or the system long after. A ride the
// driver's position doesn't bear out completes all the same, but counts towards no rating and no public number.
func complete(tx *store.DB, t *store.Record, by string) error {
	took := time.Since(t.GetDateTime("started_at").Time()).Seconds()
	counted := t.GetBool("counted") && near(t, "dropoff") && haversine(t.GetGeoPoint("pickup"), t.GetGeoPoint("dropoff")) < took*topSpeed
	t.Load(map[string]any{"status": "completed", "completed_at": store.NowDateTime(), "ended_by": by, "counted": counted})
	if !counted {
		return nil
	}
	d, err := tx.FindFirstRecordByFilter("drivers", "user_id = {:u}", store.Params{"u": t.GetString("driver")})
	if err != nil {
		return nil
	}
	d.Set("trip_count", d.GetInt("trip_count")+1)
	return tx.Save(d)
}

// clearDriver undoes an accept: the trip goes back to the search without the driver's or rider's details. The time it was
// booked for stays while it is ahead: the next driver may be there early too, and the rider isn't late before it.
func clearDriver(t *store.Record) {
	if t.GetDateTime("pickup_at").Time().Before(time.Now()) {
		t.Set("pickup_at", nil)
	}
	if t.GetString("preferred_driver") == t.GetString("driver") {
		t.Set("preferred_driver", nil) // they have had it: the rider mustn't read that this driver is asked first
	}
	for _, k := range []string{"driver", "accepted_at", "driver_location", "driver_location_at", "rider_name", "rider_phone",
		"rider_rating", "rider_rating_count", "driver_name", "driver_phone", "driver_photo", "driver_rating",
		"driver_rating_count", "driver_trips", "vehicle", "plate", "driver_qris"} {
		t.Set(k, nil)
	}
	t.Set("share_token", rand.Text()) // the driver who left has seen the old link, and could follow the rider with it
}

// offerAction accepts or declines an offer. Blocking declines it and keeps the rider away from this driver from now on;
// it also works once the offer is gone, for a rider who orders and cancels again and again.
func (f *fj) offerAction(e *Event) error {
	id, action := e.Request.PathValue("id"), e.Request.PathValue("action")
	if action != "accept" && action != "decline" && action != "block" {
		return reply(e, fail(http.StatusNotFound, "unknown_action"))
	}
	me := e.Auth
	var trip *store.Record
	var booked []*store.Record
	var tripID string
	err := f.app.RunInTransaction(func(tx *store.DB) error {
		o, err := tx.FindRecordById("offers", id)
		if err != nil || o.GetString("driver") != me.Id {
			return fail(http.StatusNotFound, "not_found")
		}
		tripID = o.GetString("trip")
		if action == "block" && o.GetString("status") != "accepted" {
			if err := blockRider(tx, tripID, me.Id); err != nil || o.GetString("status") != "pending" {
				return err
			}
			o.Set("status", "declined")
			return tx.Save(o)
		}
		if action == "block" || o.GetString("status") != "pending" || o.GetDateTime("expires_at").Time().Before(time.Now().Add(-3*time.Second)) {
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
		d, err := tx.FindFirstRecordByFilter("drivers", "user_id = {:u}", store.Params{"u": me.Id})
		if err != nil || d.GetString("status") != "approved" {
			return fail(http.StatusForbidden, "not_approved")
		}
		if _, err := tx.FindFirstRecordByFilter("trips", "driver = {:u} and "+liveStatuses, store.Params{"u": me.Id}); err == nil {
			return fail(http.StatusConflict, "busy")
		}
		rider, err := tx.FindRecordById("users", t.GetString("rider"))
		if err != nil {
			return err
		}
		f.snapshot(t, rider, me, d)
		t.Load(map[string]any{"status": "accepted", "driver": me.Id, "accepted_at": store.NowDateTime()})
		if err := tx.Save(t); err != nil {
			return err
		}
		o.Set("status", "accepted")
		if err := tx.Save(o); err != nil {
			return err
		}
		trip = t
		if booked, err = replaced(tx, t); err != nil {
			return err
		}
		return withdrawOffers(tx, tripID)
	})
	if err != nil {
		return reply(e, err)
	}
	f.kick(tripID)
	for _, b := range booked {
		f.notifyBooking(b, "driver", "booking_off_driver", time.Hour)
	}
	if trip == nil {
		return e.JSON(http.StatusOK, map[string]any{"status": "declined"})
	}
	f.notify(trip.GetString("rider"), "accepted", "/", 10*time.Minute, trip.GetString("driver_name"), trip.GetString("vehicle")+" · "+trip.GetString("plate"))
	return e.JSON(http.StatusOK, trip)
}

// blockRider files a driver's block of a trip's rider where unavailable looks for it: as their rating of the trip.
func blockRider(tx *store.DB, trip, driver string) error {
	t, err := tx.FindRecordById("trips", trip)
	if err != nil {
		return fail(http.StatusNotFound, "not_found")
	}
	if t.GetString("rider") == "" {
		return nil // they deleted their account
	}
	if _, err := tx.FindFirstRecordByFilter("ratings", "trip = {:t} and author = {:a}", store.Params{"t": trip, "a": driver}); err == nil {
		return nil // tapped twice
	}
	r := store.NewRecord("ratings")
	r.Load(map[string]any{"trip": trip, "author": driver, "subject": t.GetString("rider"), "tags": []string{}, "block": true})
	return tx.Save(r)
}

// snapshot copies what each side needs to find the other. Phone numbers only with their owner's consent.
func (f *fj) snapshot(t, rider, user, d *store.Record) {
	t.Load(f.card(user, d))
	t.Load(map[string]any{
		"rider_name": firstName(rider), "rider_phone": sharedPhone(rider),
		"rider_rating": percent(rider.GetInt("rating_up"), rider.GetInt("rating_count")), "rider_rating_count": rider.GetInt("rating_count"),
		"driver_phone":  sharedPhone(user),
		"driver_rating": percent(d.GetInt("rating_up"), d.GetInt("rating_count")), "driver_rating_count": d.GetInt("rating_count"),
		"driver_trips": d.GetInt("trip_count"), "driver_qris": f.driverFile(d, "qris"),
		"driver_location":    d.GetGeoPoint("location"),
		"driver_location_at": d.GetDateTime("location_at"),
	})
}

func sharedPhone(user *store.Record) string {
	if user.GetBool("share_phone") {
		return user.GetString("phone")
	}
	return ""
}

// firstName is all a driver sees of a rider's name, as sign-up promises.
func firstName(user *store.Record) string { return firstWord(user.GetString("name")) }

func firstWord(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), " ")
	return s
}

// card is how a rider recognises a driver, on a trip and in their favorites.
func (f *fj) card(user, d *store.Record) map[string]any {
	return map[string]any{"driver_name": user.GetString("name"), "driver_photo": f.driverFile(d, "photo"), "plate": d.GetString("plate"),
		"vehicle": strings.TrimSpace(d.GetString("vehicle_brand") + " " + d.GetString("vehicle_model") + " " + d.GetString("vehicle_color"))}
}

// rate records a thumbs up or down for the other person on a trip, once. Blocking keeps the two apart in
// future dispatch; a rider can also keep the driver as a favorite.
func (f *fj) rate(e *Event, id string) error {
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
	if b.Tags == nil {
		b.Tags = []string{} // a missing list would be written as null, which the column refuses
	}
	if len(b.Tags) > 10 {
		b.Tags = b.Tags[:10]
	}
	for i := range b.Tags {
		b.Tags[i] = cut(b.Tags[i], 40)
	}
	me := e.Auth.Id
	err := f.app.RunInTransaction(func(tx *store.DB) error {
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
		if _, err := tx.FindFirstRecordByFilter("ratings", "trip = {:t} and author = {:a}", store.Params{"t": id, "a": me}); err == nil {
			return fail(http.StatusConflict, "already_rated")
		}
		r := store.NewRecord("ratings")
		r.Load(map[string]any{"trip": id, "author": me, "subject": subject, "good": b.Good, "tags": b.Tags, "comment": cut(b.Comment, 500), "block": b.Block})
		if err := tx.Save(r); err != nil {
			return err
		}
		if st != "completed" {
			return nil // a cancelled trip can be reported or blocked, but does not count towards anyone's rating
		}
		var rated *store.Record
		if me == rider {
			rated, err = tx.FindFirstRecordByFilter("drivers", "user_id = {:u}", store.Params{"u": subject})
		} else {
			rated, err = tx.FindRecordById("users", subject)
		}
		if err == nil && t.GetBool("counted") {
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
			"vehicle": t.GetString("vehicle"), "plate": t.GetString("plate"), "service": t.GetString("service")})
	})
	if err != nil {
		return reply(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

// favor saves a driver as one of the user's favorites, or refreshes how they look there.
func favor(tx *store.DB, user, driver string, card map[string]any) error {
	fav, err := tx.FindFirstRecordByFilter("favorites", "user_id = {:u} and driver = {:d}", store.Params{"u": user, "d": driver})
	if err != nil {
		fav = store.NewRecord("favorites")
		fav.Load(map[string]any{"user_id": user, "driver": driver})
	}
	fav.Load(card)
	return tx.Save(fav)
}

// share shows a trip to whoever has its link (family, friends), only while it is live and for an hour after.
func (f *fj) share(e *Event) error {
	token := e.Request.PathValue("token")
	if len(token) < 20 {
		return reply(e, fail(http.StatusNotFound, "not_found"))
	}
	t, err := f.app.FindFirstRecordByFilter("trips", "share_token = {:t}", store.Params{"t": token})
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
	for _, k := range []string{"service", "pickup", "pickup_address", "dropoff", "dropoff_address", "route", "duration_s", "vehicle", "plate",
		"accepted_at", "arrived_at", "started_at", "completed_at", "cancelled_at", "updated"} {
		out[k] = t.Get(k)
	}
	if ended.IsZero() {
		out["driver_location"], out["driver_location_at"] = t.Get("driver_location"), t.Get("driver_location_at")
	}
	return e.JSON(http.StatusOK, out)
}

// stats is the public tally on the transparency page: the completed trips that count (see complete) and the fares that
// went to drivers in full.
func (f *fj) stats(e *Event) error {
	var out struct {
		Trips   int64 `json:"trips"`
		Fares   int64 `json:"fares"`
		Drivers int64 `json:"drivers"`
	}
	err := f.app.QueryRow("select (select count(*) from trips where status = 'completed' and counted), "+
		"(select coalesce(sum(fare), 0)::bigint from trips where status = 'completed' and counted), "+
		"(select count(*) from drivers where status = 'approved')").Scan(&out.Trips, &out.Fares, &out.Drivers)
	if err != nil {
		return err
	}
	e.Response.Header().Set("Cache-Control", "public, max-age=60")
	return e.JSON(http.StatusOK, out)
}

// How riders respond to the donation ask; then whether people who don't know Freejek get as far as a fare.
var counterNames = map[string]bool{"link_open": true, "quote_open": true, "form_open": true, "tarif_tap": true, "shown": true, "tapped": true, "snoozed": true, "never": true, "done": true}

var wib = time.FixedZone("WIB", 7*3600)

// count adds one to an anonymous daily counter.
func (f *fj) count(e *Event) error {
	var b struct {
		Name string `json:"name"`
	}
	if err := e.BindBody(&b); err != nil || !counterNames[b.Name] && !isCut(b.Name) {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	if isCut(b.Name) && !f.cfg.NoRateLimits && !f.limits.allow("cut "+clientIP(e.Request), cutLimit) {
		return reply(e, fail(http.StatusTooManyRequests, "rate_limited"))
	}
	if err := f.tally(b.Name); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

func (f *fj) tally(name string) error {
	_, err := f.app.Exec("insert into counters (day, name, count) values ($1, $2, 1) on conflict (day, name) do update set count = counters.count + 1",
		time.Now().In(wib).Format("2006-01-02"), name)
	return err
}

// A crash in someone's browser, logged with its stack (docker compose logs app) so it can be found and fixed. A deploy
// clears the log; the daily count stays.
func (f *fj) clientError(e *Event) error {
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
	if err := f.tally("crash"); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}
