package fj

import (
	"cmp"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

// Booking ahead: a rider asks one regular driver for a ride at a later time, and the driver says yes or no. When the
// driver sets out, the booking becomes a trip that is already theirs, and everything else is in trips.go.

const (
	bookFrom  = time.Hour // sooner is an order for now
	bookUntil = 7 * 24 * time.Hour
	// Asked, not yet ended, per rider; and asked in a day, however they ended, as each one rings a driver's phone.
	bookOpen, bookDaily = 3, 10
	// departFrom is how long before the pickup a driver may set out: Jakarta can take that long.
	departFrom = 90 * time.Minute
	// missedAfter is how late a driver may still set out.
	missedAfter = 30 * time.Minute
	// bookSlack is what goes wrong on the way: a late rider, a traffic light, a wrong turn.
	bookSlack = 15 * time.Minute
	// keepBookings is how long one that ended stays, so both can look up what became of it.
	keepBookings = "7 days"

	openBooking = "status in ('asked', 'accepted')"
	clockLayout = "2006-01-02T15:04" // what <input type="time"> and a date make
)

var clockNames = map[int]string{7: "WIB", 8: "WITA", 9: "WIT"}

// utcOffset is the clock at a place: a rider who books in Bali from Jakarta means Bali's time.
// shortcut: lines instead of the real borders of the time zones; the app shows the zone's name, so a wrong one is seen.
func utcOffset(p store.GeoPoint) int {
	switch {
	case p.Lon >= 126:
		return 9 // Maluku, Papua
	case p.Lon >= 115.8 || p.Lon >= 114.42 && p.Lat < -2.4: // Sulawesi, Nusa Tenggara, east Kalimantan; Bali and Banjarmasin
		return 8
	}
	return 7
}

func pickupTime(b *store.Record) time.Time {
	offset := cmp.Or(b.GetInt("utc_offset"), utcOffset(b.GetGeoPoint("pickup"))) // a trip has no column for it
	return b.GetDateTime("pickup_at").Time().In(time.FixedZone(clockNames[offset], offset*3600))
}

// crossing is how long the way between two points takes through a city: 1.3 times the straight line, at 20 km/h.
func crossing(a, b store.GeoPoint) time.Duration {
	return time.Duration(haversine(a, b)*1.3/(20/3.6)) * time.Second
}

func (f *fj) createBooking(e *Event) error {
	var r struct {
		tripReq
		At string `json:"at"` // clockLayout, by the clock at the pickup
	}
	if err := e.BindBody(&r); err != nil {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	me := e.Auth
	q, err := f.orderable(e, &r.tripReq)
	if err != nil {
		return reply(e, err)
	}
	fare := q.Fare - q.Surge // that riders outnumber drivers now says nothing about that day
	if r.Fare < fare {
		p := fail(http.StatusConflict, "fare_changed")
		p.data = map[string]any{"fare": fare}
		return reply(e, p)
	}
	offset := utcOffset(r.Pickup)
	at, err := time.ParseInLocation(clockLayout, r.At, time.FixedZone("", offset*3600))
	switch now := time.Now(); {
	case err != nil:
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	case at.Before(now.Add(bookFrom - time.Minute)): // the minute it took to fill in the rest
		return reply(e, fail(http.StatusBadRequest, "too_soon"))
	case at.After(now.Add(bookUntil)):
		return reply(e, fail(http.StatusBadRequest, "too_far_ahead"))
	}
	if err := f.regular(me.Id, r.Driver, r.Payment); err != nil {
		return reply(e, err)
	}
	d, err := f.app.FindFirstRecordByFilter("drivers", "user_id = {:d} and status = 'approved' and vehicle_type = {:s}", store.Params{"d": r.Driver, "s": q.Service})
	if err != nil {
		return reply(e, fail(http.StatusConflict, "driver_unavailable"))
	}
	if no, err := blocked(f.app, r.Driver, me.Id); err != nil {
		return err
	} else if no {
		return reply(e, fail(http.StatusConflict, "driver_unavailable"))
	}
	driver, err := f.app.FindRecordById("users", r.Driver)
	if err != nil {
		return err
	}
	// An hour before, so there is time to find someone else; halfway if they asked late.
	answerBy := at.Add(-bookFrom)
	if half := time.Now().Add(time.Until(at) / 2); half.After(answerBy) {
		answerBy = half
	}
	var b *store.Record
	isNew := false
	err = f.app.RunInTransaction(func(tx *store.DB) error {
		var err error
		// Asked again because the reply got lost.
		if b, err = tx.FindFirstRecordByFilter("bookings", "rider = {:r} and driver = {:d} and pickup_at = {:at} and "+openBooking,
			store.Params{"r": me.Id, "d": r.Driver, "at": at}); err == nil {
			isNew = false
			if haversine(b.GetGeoPoint("pickup"), r.Pickup) > 50 || haversine(b.GetGeoPoint("dropoff"), r.Dropoff) > 50 ||
				b.GetString("payment") != r.Payment || b.GetString("pickup_note") != cut(r.PickupNote, 140) {
				return fail(http.StatusConflict, "already_booked") // not the same one: they would take the old one for the new
			}
			return nil
		}
		open, err := tx.CountRecords("bookings", "rider = {:r} and "+openBooking, store.Params{"r": me.Id})
		if err != nil {
			return err
		}
		daily, err := tx.CountRecords("bookings", "rider = {:r} and created > now() - interval '1 day'", store.Params{"r": me.Id})
		if err != nil {
			return err
		}
		if open >= bookOpen || daily >= bookDaily {
			return fail(http.StatusConflict, "too_many_bookings")
		}
		b = store.NewRecord("bookings")
		b.Load(f.card(driver, d))
		b.Load(map[string]any{
			"rider": me.Id, "driver": r.Driver, "status": "asked", "pickup_at": at, "utc_offset": offset, "answer_by": answerBy,
			"service": q.Service, "pickup": r.Pickup, "pickup_address": cut(r.PickupAddress, 200), "pickup_note": cut(r.PickupNote, 140),
			"dropoff": r.Dropoff, "dropoff_address": cut(r.DropoffAddress, 200),
			"route": q.Shape, "distance_m": q.Meters, "duration_s": q.Seconds, "fare": fare, "zone": q.Zone, "payment": r.Payment,
			"rider_name": firstName(me), "rider_rating": percent(me.GetInt("rating_up"), me.GetInt("rating_count")),
			"rider_rating_count": me.GetInt("rating_count"),
		})
		isNew = true
		return tx.Save(b)
	})
	if err != nil {
		return reply(e, err)
	}
	if isNew {
		f.notifyBooking(b, "driver", "booking_asked", time.Until(answerBy))
	}
	return e.JSON(http.StatusOK, b)
}

// blocked says whether one of these two blocked the other.
func blocked(db *store.DB, driver, rider string) (bool, error) {
	n, err := db.CountRecords("ratings", "block and (author, subject) in (({:d}::uuid, {:r}::uuid), ({:r}::uuid, {:d}::uuid))",
		store.Params{"d": driver, "r": rider})
	return n > 0, err
}

// notifyBooking tells one side of a booking something. The texts can use: {1} when, {2} the other's name, {3} the fare,
// {4} from, {5} to.
func (f *fj) notifyBooking(b *store.Record, to, key string, ttl time.Duration) {
	other, page := b.GetString("rider_name"), "/pesanan"
	if to == "rider" {
		other = firstWord(b.GetString("driver_name"))
	}
	switch key {
	case "booking_left":
		page = "/" // the ride
	case "booking_off_driver":
		page += "?batal=" + b.Id // they can't read it for long, and may want to block a rider who does this over and over
	}
	f.notify(b.GetString(to), key, page, max(ttl, 10*time.Minute), pickupTime(b).Format("2/1, 15.04 MST"), other, rupiah(b.GetInt("fare")),
		cut(b.GetString("pickup_address"), 60), cut(b.GetString("dropoff_address"), 60))
}

// notifyRider tells a rider about the search for a driver: with the time {1}, if they had booked one that is still ahead.
func (f *fj) notifyRider(t *store.Record, key string, ttl time.Duration) {
	if t.GetDateTime("pickup_at").IsZero() {
		f.notify(t.GetString("rider"), key, "/", ttl)
	} else {
		f.notify(t.GetString("rider"), key+"_booked", "/", ttl, pickupTime(t).Format("15.04 MST"))
	}
}

// endBooking closes one without a ride: nobody needs the other's number any more.
func endBooking(b *store.Record, status, by string) {
	b.Load(map[string]any{"status": status, "cancelled_by": by, "rider_phone": "", "driver_phone": ""})
}

var bookingActions = map[string]map[string]bool{
	"accept":  {"driver": true},
	"decline": {"driver": true},
	"block":   {"driver": true}, // decline, now and always; also once it has ended
	"depart":  {"driver": true},
	"cancel":  {"rider": true, "driver": true},
}

func (f *fj) bookingAction(e *Event) error {
	id, action := e.Request.PathValue("id"), e.Request.PathValue("action")
	if bookingActions[action] == nil {
		return reply(e, fail(http.StatusNotFound, "unknown_action"))
	}
	me := e.Auth
	var b, trip *store.Record
	var others []*store.Record // the rider's other bookings for this ride
	var to, key string         // whom to tell what, if anybody
	err := f.app.RunInTransaction(func(tx *store.DB) error {
		trip, others, to, key = nil, nil, "", ""
		var err error
		if b, err = tx.FindRecordById("bookings", id); err != nil {
			return fail(http.StatusNotFound, "not_found")
		}
		role := ""
		switch me.Id {
		case b.GetString("rider"):
			role = "rider"
		case b.GetString("driver"):
			role = "driver"
		default:
			return fail(http.StatusNotFound, "not_found")
		}
		if !bookingActions[action][role] {
			return fail(http.StatusForbidden, "not_allowed")
		}
		no, err := blocked(tx, b.GetString("driver"), b.GetString("rider"))
		if err != nil {
			return err
		}
		switch st := b.GetString("status"); {
		case no && (action == "accept" || action == "depart"):
			return fail(http.StatusConflict, "booking_changed") // the sweep is about to end it
		case action == "accept" && st == "asked":
			to, key = "rider", "booking_yes"
			err = f.acceptBooking(tx, b, me)
		case action == "decline" && st == "asked":
			to, key = "rider", "booking_no"
			endBooking(b, "declined", "")
		case action == "block":
			switch st { // the sweep ends whatever else they have booked together
			case "asked":
				to, key = "rider", "booking_no"
				endBooking(b, "declined", "")
			case "accepted":
				to, key = "rider", "booking_off"
				endBooking(b, "cancelled", "driver")
			}
			if !no {
				r := store.NewRecord("ratings")
				r.Load(map[string]any{"author": me.Id, "subject": b.GetString("rider"), "tags": []string{}, "block": true})
				err = tx.Save(r)
			}
		case action == "cancel" && (st == "asked" || st == "accepted"):
			to, key = "driver", "booking_off_driver"
			if role == "driver" {
				to, key = "rider", "booking_off"
			}
			endBooking(b, "cancelled", role)
		case action == "depart" && st == "accepted":
			to, key = "rider", "booking_left"
			trip, err = f.depart(tx, b, me)
		default:
			return fail(http.StatusConflict, "booking_changed")
		}
		if err != nil {
			return err
		}
		if err = tx.Save(b); err == nil && trip != nil {
			others, err = replaced(tx, trip)
		}
		return err
	})
	if err != nil {
		return reply(e, err)
	}
	if key == "" {
		return e.NoContent(http.StatusNoContent) // blocked after it ended: the driver no longer reads what is in it
	}
	f.notifyBooking(b, to, key, time.Until(b.GetDateTime("pickup_at").Time()))
	for _, o := range others {
		f.notifyBooking(o, "driver", "booking_off_driver", time.Hour)
	}
	if trip != nil {
		f.kick(trip.Id) // ends the search, if it was one
		return e.JSON(http.StatusOK, trip)
	}
	return e.JSON(http.StatusOK, b)
}

func (f *fj) acceptBooking(tx *store.DB, b, me *store.Record) error {
	if f.cfg.closed(b.GetString("service")) {
		return fail(http.StatusForbidden, "not_open")
	}
	d, err := tx.FindFirstRecordByFilter("drivers", "user_id = {:u}", store.Params{"u": me.Id})
	if err != nil || d.GetString("status") != "approved" || d.GetString("vehicle_type") != b.GetString("service") {
		return fail(http.StatusForbidden, "not_approved")
	}
	taken, err := tx.FindRecordsByFilter("bookings", "driver = {:d} and status = 'accepted'", "", 0, 0, store.Params{"d": me.Id})
	if err != nil {
		return err
	}
	for _, t := range taken {
		if !inTime(b, t) && !inTime(t, b) {
			p := fail(http.StatusConflict, "overlap")
			p.data = map[string]any{"until": t.GetDateTime("pickup_at")}
			return p
		}
	}
	rider, err := tx.FindRecordById("users", b.GetString("rider"))
	if err != nil {
		return err
	}
	b.Load(f.card(me, d))
	b.Load(map[string]any{"status": "accepted", "rider_phone": sharedPhone(rider), "driver_phone": sharedPhone(me),
		"reminded": min(reminder(time.Now(), pickupTime(b)), 1)}) // they know about tomorrow: they just said yes
	return nil
}

// inTime says whether a driver who does a first can be at b's pickup in time.
func inTime(a, b *store.Record) bool {
	free := a.GetDateTime("pickup_at").Time().Add(time.Duration(a.GetInt("duration_s")) * time.Second)
	return !free.Add(crossing(a.GetGeoPoint("dropoff"), b.GetGeoPoint("pickup")) + bookSlack).After(b.GetDateTime("pickup_at").Time())
}

// depart turns a booking into a trip on which its driver is on the way.
func (f *fj) depart(tx *store.DB, b, me *store.Record) (*store.Record, error) {
	at := b.GetDateTime("pickup_at").Time()
	if time.Until(at) > departFrom {
		return nil, fail(http.StatusConflict, "not_yet")
	}
	if f.cfg.closed(b.GetString("service")) {
		return nil, fail(http.StatusForbidden, "not_open")
	}
	d, err := tx.FindFirstRecordByFilter("drivers", "user_id = {:u}", store.Params{"u": me.Id})
	if err != nil || d.GetString("status") != "approved" || d.GetString("vehicle_type") != b.GetString("service") {
		return nil, fail(http.StatusForbidden, "not_approved")
	}
	if !d.GetBool("online") || d.GetDateTime("location_at").Time().Before(fresh().Time()) {
		return nil, fail(http.StatusConflict, "go_online") // else the sweep would soon take the trip from them
	}
	if _, err := tx.FindFirstRecordByFilter("trips", "driver = {:u} and "+liveStatuses, store.Params{"u": me.Id}); err == nil {
		return nil, fail(http.StatusConflict, "busy")
	}
	// A rider who feared this driver wasn't coming may be looking for another: that search ends here.
	t, err := tx.FindFirstRecordByFilter("trips", "rider = {:u} and "+activeStatuses, store.Params{"u": b.GetString("rider")})
	if errors.Is(err, sql.ErrNoRows) {
		t = store.NewRecord("trips")
		t.Load(map[string]any{"preferred_driver": me.Id, "offered": 1, "share_token": rand.Text()})
	} else if err != nil {
		return nil, err
	} else if t.GetString("status") != "requested" || !sameRide(t, b) {
		return nil, fail(http.StatusConflict, "rider_busy")
	} else if err := withdrawOffers(tx, t.Id); err != nil {
		return nil, err
	}
	rider, err := tx.FindRecordById("users", b.GetString("rider"))
	if err != nil {
		return nil, err
	}
	for _, k := range []string{"rider", "driver", "service", "pickup", "pickup_address", "pickup_note", "dropoff", "dropoff_address",
		"route", "distance_m", "duration_s", "fare", "zone", "payment", "pickup_at"} {
		t.Set(k, b.Get(k))
	}
	f.snapshot(t, rider, me, d)
	t.Load(map[string]any{"status": "accepted", "accepted_at": store.NowDateTime(), "surge": 0, "pay_with": 0})
	if err := tx.Save(t); err != nil {
		return nil, err
	}
	// As after any order they took: if they hand it back, the search doesn't ask them again (see unavailable and held).
	o := store.NewRecord("offers")
	o.Load(map[string]any{"trip": t.Id, "driver": me.Id, "status": "accepted", "expires_at": store.NowDateTime(), "favorite": true})
	if err := tx.Save(o); err != nil {
		return nil, err
	}
	endBooking(b, "departed", "")
	b.Set("trip", t.Id)
	return t, nil
}

// sameRide says whether an order for now is for the ride that was booked: the same way, when that one is about due.
func sameRide(t, b *store.Record) bool {
	near := func(end string) bool { return haversine(t.GetGeoPoint(end), b.GetGeoPoint(end)) < 500 }
	return time.Until(b.GetDateTime("pickup_at").Time()) < departFrom && near("pickup") && near("dropoff")
}

// replaced ends the bookings for a ride that another driver has just accepted, and returns them. Not sooner: until then
// the booked driver may be the only one who comes.
func replaced(tx *store.DB, t *store.Record) (ended []*store.Record, err error) {
	open, err := tx.FindRecordsByFilter("bookings", "rider = {:r} and "+openBooking, "", 0, 0, store.Params{"r": t.GetString("rider")})
	if err != nil {
		return nil, err
	}
	for _, b := range open {
		if !sameRide(t, b) {
			continue
		}
		endBooking(b, "cancelled", "rider")
		if err := tx.Save(b); err != nil {
			return nil, err
		}
		if b.GetString("driver") != t.GetString("driver") {
			ended = append(ended, b)
		}
	}
	return ended, nil
}

// reminder says how far the reminders of a booking are at some time: 1 from seven the evening before (set an alarm), 2
// from an hour before (time to leave), 3 from half an hour before (the rider hears that the driver hasn't left).
func reminder(now, at time.Time) int {
	switch y, m, d := at.Date(); {
	case !now.Before(at.Add(-30 * time.Minute)):
		return 3
	case !now.Before(at.Add(-time.Hour)):
		return 2
	case !now.Before(time.Date(y, m, d-1, 19, 0, 0, 0, at.Location())):
		return 1
	}
	return 0
}

// askAgain is when a request without an answer rings the driver once more, and the rider hears that it isn't certain: at
// seven the evening before, or halfway to the deadline if it was made later than that.
func askAgain(asked, answerBy, at time.Time) time.Time {
	y, m, d := at.Date()
	if evening := time.Date(y, m, d-1, 19, 0, 0, 0, at.Location()); evening.Sub(asked) > time.Hour {
		return evening
	}
	wait := answerBy.Sub(asked) / 2
	if asked.In(at.Location()).Day() != d {
		wait = min(wait, time.Hour) // asked in the evening for the next day: halfway is in the middle of the night
	}
	return asked.Add(wait)
}

// sweepBookings reminds, ends what can't happen any more, and keeps fares legal.
func (f *fj) sweepBookings() {
	open, err := f.app.FindRecordsByFilter("bookings", openBooking, "", 0, 0)
	if err != nil {
		f.app.Logger().Error("sweep: reading bookings", "error", err)
	}
	for _, b := range open {
		if err := f.tend(b.Id); err != nil {
			f.app.Logger().Error("sweep: a booking", "booking", b.Id, "error", err)
		}
	}
	if _, err := f.app.Exec("delete from bookings where not " + openBooking + " and pickup_at < now() - interval '" + keepBookings + "'"); err != nil {
		f.app.Logger().Error("sweep: old bookings", "error", err)
	}
}

func (f *fj) tend(id string) error {
	type news struct{ to, key string }
	var tell []news
	var b *store.Record
	missed := false
	err := f.app.RunInTransaction(func(tx *store.DB) error {
		tell, missed = nil, false
		var err error
		if b, err = tx.FindRecordById("bookings", id); err != nil {
			return err
		}
		st, at, now := b.GetString("status"), pickupTime(b), time.Now()
		if st != "asked" && st != "accepted" {
			return nil // answered or cancelled meanwhile
		}
		d, err := tx.FindFirstRecordByFilter("drivers", "user_id = {:u}", store.Params{"u": b.GetString("driver")})
		if err != nil {
			return err
		}
		no, err := blocked(tx, b.GetString("driver"), b.GetString("rider"))
		if err != nil {
			return err
		}
		service, driving := b.GetString("service"), d.GetString("status")
		switch {
		// A driver whose new documents are being checked may be back in time, so that one has until the last hour.
		case no, f.cfg.closed(service), d.GetString("vehicle_type") != service, driving == "suspended", driving != "approved" && at.Sub(now) < bookFrom:
			endBooking(b, "cancelled", "system")
			tell = []news{{"rider", "booking_off"}, {"driver", "booking_off_system"}}
		case st == "asked" && now.After(b.GetDateTime("answer_by").Time()):
			endBooking(b, "unanswered", "")
			tell = []news{{"rider", "booking_unanswered"}}
		case st == "accepted" && now.After(at.Add(missedAfter)):
			// The driver couldn't leave for a rider who was on another ride at that time: see rider_busy.
			away, err := tx.CountRecords("trips", "rider = {:r} and accepted_at < {:at} and ("+liveStatuses+" or status = 'completed' and completed_at > {:at})",
				store.Params{"r": b.GetString("rider"), "at": at})
			if err != nil {
				return err
			}
			if away > 0 {
				endBooking(b, "cancelled", "rider")
				tell = []news{{"driver", "booking_off_driver"}}
				break
			}
			endBooking(b, "missed", "")
			missed = true
			tell = []news{{"rider", "booking_missed"}, {"driver", "booking_missed_driver"}}
		default:
			// The zones may change with the fares. One without a tariff leaves the booking as it is, not at Rp 0.
			zone := zoneOf(b.GetGeoPoint("pickup"))
			if floor, ceiling := fareFor(service, zone, b.GetInt("distance_m")); ceiling > 0 {
				if zone != b.GetString("zone") {
					b.Set("zone", zone)
				}
				if fare := min(max(b.GetInt("fare"), floor), ceiling); fare != b.GetInt("fare") {
					b.Set("fare", fare)
					tell = []news{{"rider", "booking_fare"}, {"driver", "booking_fare"}}
				}
			}
			// Days may pass until the ride: a number that changed, or isn't shared any more, or another vehicle.
			if st == "accepted" {
				for _, who := range []string{"rider", "driver"} {
					u, err := tx.FindRecordById("users", b.GetString(who))
					if err != nil {
						return err
					}
					if p := sharedPhone(u); p != b.GetString(who+"_phone") {
						b.Set(who+"_phone", p)
					}
					if who == "driver" && driving == "approved" { // until staff have checked the new one, it doesn't count
						for k, v := range f.card(u, d) {
							if b.GetString(k) != v {
								b.Set(k, v)
							}
						}
					}
				}
			}
			if st == "asked" && b.GetInt("reminded") == 0 && !now.Before(askAgain(b.GetDateTime("created").Time(), b.GetDateTime("answer_by").Time(), at)) {
				b.Set("reminded", 1) // a yes sets it anew, for the reminders below
				tell = append(tell, news{"driver", "booking_again"}, news{"rider", "booking_silent"})
			}
			if n := reminder(now, at); st == "accepted" && n > b.GetInt("reminded") {
				b.Set("reminded", n)
				switch n {
				case 1:
					tell = append(tell, news{"rider", "booking_tomorrow"}, news{"driver", "booking_tomorrow"})
				case 2:
					tell = append(tell, news{"driver", "booking_soon"})
				case 3:
					tell = append(tell, news{"driver", "booking_soon"}, news{"rider", "booking_late"})
				}
			}
		}
		return tx.Save(b)
	})
	if err != nil {
		return err
	}
	ttl := time.Until(b.GetDateTime("pickup_at").Time())
	if missed {
		ttl = time.Hour
	} else if b.GetString("status") == "asked" {
		ttl = time.Until(b.GetDateTime("answer_by").Time())
	}
	for _, n := range tell {
		f.notifyBooking(b, n.to, n.key, ttl)
	}
	if missed {
		f.app.Logger().Warn("a booked driver never left", "booking", id, "driver", b.GetString("driver"))
		f.notifyStaff("staff_missed", b.GetString("driver_name"), b.GetString("plate"), pickupTime(b).Format("2/1, 15.04 MST"))
	}
	return nil
}
