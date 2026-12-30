package fj

import (
	"sort"
	"strings"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

// A driver can get offers while approved, online and sending their location (the app pings every 15 s).
const available = "status = 'approved' and online = true and location_at > {:since}"

func fresh() store.DateTime { return store.NowDateTime().Add(-2 * time.Minute) }

// standbyFor is how long a driver who put the app in the background (to take another app's ride, say) still gets
// offers by push, with twice the time to answer, once nobody with the app open is near.
const standbyFor = 15 * time.Minute

const liveStatuses = "(status = 'accepted' or status = 'arrived' or status = 'ongoing')"

// radii are how far each wave looks, in km: nearest drivers first, then further out.
var radii = []float64{1, 2, 3.5, 5, 7, 10}

const perWave = 3

// missedPause is how many waves pass before a driver who didn't answer is asked again for the same trip: a phone lying
// somewhere must not ring all the time.
const missedPause = 2

// hasQRIS narrows a search to drivers a rider without cash can pay.
const hasQRIS = " and qris <> ''"

// wakeFor is how long a driver who went silent without pressing stop, e.g. busy in another ride app, is still woken.
const wakeFor = 4 * time.Hour

// dispatch starts looking for a driver for a requested trip, or nudges the search already running.
func (f *fj) dispatch(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ch, ok := f.kicks[id]; ok {
		nudge(ch)
		return
	}
	ch := make(chan struct{}, 1)
	f.kicks[id] = ch
	go func() {
		for {
			f.search(id, ch)
			f.mu.Lock()
			select {
			case <-ch: // dispatched again while the search was ending, e.g. the driver just cancelled: look again
				f.mu.Unlock()
				continue
			default:
				delete(f.kicks, id)
				f.mu.Unlock()
				return
			}
		}
	}()
}

// kick wakes a running search, e.g. when a driver declines, so it moves on without waiting out the wave.
func (f *fj) kick(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ch, ok := f.kicks[id]; ok {
		nudge(ch)
	}
}

// kickAll wakes every running search, e.g. when a driver comes online, so they get an offer without waiting out a wave.
func (f *fj) kickAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, ch := range f.kicks {
		nudge(ch)
	}
}

func nudge(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// resume picks up what no search looks after any more: after a restart, or a short outage of the database, since a
// search ends when it can't read its trip. It runs at the start and in every sweep; dispatch only nudges running searches.
func (f *fj) resume() {
	// Past the seconds a late answer still counts. An offer left open would keep its driver from every other order.
	if _, err := f.app.Exec("update offers set status = 'expired' where status = 'pending' and expires_at < now() - interval '10 seconds'"); err != nil {
		f.app.Logger().Error("ending old offers", "error", err)
	}
	trips, err := f.app.FindRecordsByFilter("trips", "status = 'requested'", "", 0, 0)
	if err != nil {
		f.app.Logger().Error("resuming searches", "error", err)
	}
	for _, t := range trips {
		f.dispatch(t.Id)
	}
}

// search offers the trip in waves: the rider's favorite driver alone first if they asked for one, then up to
// three of the nearest free drivers per wave, each wave looking further out, until someone accepts or time runs out.
// When nobody near has the app open, drivers on standby get offers by push and drivers further out of reach get a
// nudge (see wake), and the search runs longer to give them time to come. Once nobody new is left, it asks those who
// didn't answer again, after a pause.
func (f *fj) search(id string, kick <-chan struct{}) {
	start := time.Now()
	deadline, woken := start.Add(f.cfg.SearchTimeout), false
	for wave := -1; ; wave++ {
		trip, err := f.app.FindRecordById("trips", id)
		if err != nil || trip.GetString("status") != "requested" {
			return
		}
		if time.Now().After(deadline) {
			f.expire(id)
			return
		}
		var offers []string
		standby := false
		if wave < 0 {
			if pd := trip.GetString("preferred_driver"); pd != "" {
				if offers = f.offer(trip, radii[len(radii)-1], pd, false, false); len(offers) == 0 {
					offers, standby = f.offer(trip, radii[len(radii)-1], pd, true, false), true
				}
			}
			if len(offers) == 0 {
				if f.call(trip) {
					deadline = start.Add(f.cfg.SearchTimeout * 5 / 2)
				}
				continue
			}
		} else {
			offers = f.offer(trip, radii[min(wave, len(radii)-1)], "", false, false)
			if len(offers) == 0 && wave < len(radii)-1 {
				continue // nobody this close: look further at once
			}
			if len(offers) == 0 {
				woke := 0
				if !woken {
					woke, woken = f.wake(trip), true
				}
				offers, standby = f.offer(trip, radii[len(radii)-1], "", true, false), true
				if woke+len(offers) > 0 {
					deadline = start.Add(f.cfg.SearchTimeout * 5 / 2)
				}
			}
			if len(offers) == 0 { // nobody new: those who missed it, first with the app open, then on standby
				if offers, standby = f.offer(trip, radii[len(radii)-1], "", false, true), false; len(offers) == 0 {
					offers, standby = f.offer(trip, radii[len(radii)-1], "", true, true), true
				}
			}
		}
		span := f.cfg.Wave
		if standby && len(offers) > 0 {
			span *= 2
		}
		f.wait(id, offers, kick, min(span, time.Until(deadline)))
		for _, o := range offers {
			f.miss(o)
		}
	}
}

// miss ends an offer nobody answered. The driver finds it in their list, once per trip.
func (f *fj) miss(id string) {
	n, err := f.app.Exec("update offers set status = 'expired' where id = $1 and status = 'pending'", id)
	if err != nil || n == 0 {
		return
	}
	o, err := f.app.FindRecordById("offers", id)
	if err != nil {
		return
	}
	user := o.GetString("driver")
	if n, _ := f.app.CountRecords("offers", "trip = {:t} and driver = {:d}", store.Params{"t": o.GetString("trip"), "d": user}); n > 1 {
		return
	}
	if u, err := f.app.FindRecordById("users", user); err == nil {
		f.keep(user, u.GetString("locale"), "offer", "/driver", rupiah(o.GetInt("fare")), distance(o.GetInt("pickup_m")))
	}
}

// wait returns when the wave is over: its time is up, the trip was taken or cancelled, or every driver answered.
func (f *fj) wait(id string, offers []string, kick <-chan struct{}, span time.Duration) {
	timer := time.NewTimer(span)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			return
		case <-kick:
			if !f.waiting(id, offers) {
				return
			}
		}
	}
}

func (f *fj) waiting(id string, offers []string) bool {
	if t, err := f.app.FindRecordById("trips", id); err != nil || t.GetString("status") != "requested" {
		return false
	}
	for _, o := range offers {
		if r, err := f.app.FindRecordById("offers", o); err == nil && r.GetString("status") == "pending" {
			return true
		}
	}
	return false
}

// offer sends the trip to up to perWave of the nearest free drivers within km (or only to `only`) and returns the
// offer ids. With standby, it goes to drivers whose app is in the background instead, if they can get a push. With
// again, drivers who missed it before count too.
func (f *fj) offer(trip *store.Record, km float64, only string, standby, again bool) []string {
	pickup := trip.GetGeoPoint("pickup")
	filter := available + " and vehicle_type = {:service} and user_id != {:rider} and geo_km(location, {:p}) <= {:km}"
	params := store.Params{"since": fresh(), "service": trip.GetString("service"), "rider": trip.GetString("rider"),
		"p": pickup, "km": km, "only": only}
	if only != "" {
		filter += " and user_id = {:only}"
	}
	if trip.GetString("payment") == "qris" {
		filter += hasQRIS
	}
	span := f.cfg.Wave
	if standby {
		filter += " and location_at <= {:fresh}"
		params["since"], params["fresh"] = store.NowDateTime().Add(-standbyFor), fresh()
		span *= 2
	}
	drivers, err := f.app.FindRecordsByFilter("drivers", filter, "", 500, 0, params)
	if err != nil {
		f.app.Logger().Error("dispatch: finding drivers failed", "trip", trip.Id, "error", err)
	}
	if err != nil || len(drivers) == 0 {
		return nil
	}
	skip := f.unavailable(trip, again)
	sort.Slice(drivers, func(i, j int) bool {
		return haversine(drivers[i].GetGeoPoint("location"), pickup) < haversine(drivers[j].GetGeoPoint("location"), pickup)
	})
	rider, _ := f.app.FindRecordById("users", trip.GetString("rider"))
	var ids, notify []string
	var pickups []int
	err = f.app.RunInTransaction(func(tx *store.DB) error {
		t, err := tx.FindRecordById("trips", trip.Id)
		if err != nil || t.GetString("status") != "requested" {
			return err
		}
		for _, d := range drivers {
			if len(ids) == perWave {
				break
			}
			user := d.GetString("user_id")
			if skip[user] || standby && !reachable(tx, user) {
				continue
			}
			o := store.NewRecord("offers")
			o.Set("trip", t.Id)
			o.Set("driver", user)
			o.Set("status", "pending")
			o.Set("expires_at", store.NowDateTime().Add(span))
			o.Set("pickup_m", int(haversine(d.GetGeoPoint("location"), pickup)))
			o.Set("favorite", only != "")
			for _, k := range []string{"service", "pickup", "pickup_address", "pickup_note", "dropoff", "dropoff_address", "route", "distance_m", "fare", "surge", "payment", "pay_with"} {
				o.Set(k, t.Get(k))
			}
			if rider != nil {
				o.Set("rider_rating", percent(rider.GetInt("rating_up"), rider.GetInt("rating_count")))
				o.Set("rider_rating_count", rider.GetInt("rating_count"))
			}
			if err := tx.Save(o); err != nil {
				return err
			}
			ids = append(ids, o.Id)
			notify = append(notify, user)
			pickups = append(pickups, o.GetInt("pickup_m"))
		}
		if len(ids) == 0 {
			return nil
		}
		if again {
			return nil
		}
		t.Set("offered", t.GetInt("offered")+len(ids)) // how many drivers, as the rider reads it
		return tx.Save(t)
	})
	if err != nil {
		f.app.Logger().Error("dispatch: offering failed", "trip", trip.Id, "error", err)
		return nil
	}
	for i, user := range notify {
		f.notify(user, "offer", "/driver", span, rupiah(trip.GetInt("fare")), distance(pickups[i]), cut(trip.GetString("pickup_address"), 60))
	}
	return ids
}

// reachable says whether a user can get a push: a background app hears of nothing else.
func reachable(app *store.DB, user string) bool {
	n, _ := app.CountRecords("devices", "user_id = {:u}", store.Params{"u": user})
	return n > 0
}

// call tells the driver a rider asked for by name that their regular is ordering, when they couldn't be offered the trip:
// offline, or not heard from for long. Unlike wake it doesn't need their consent or whereabouts: they shared their
// link to be asked. It reports whether they can hear it.
func (f *fj) call(trip *store.Record) bool {
	driver := trip.GetString("preferred_driver")
	filter := "user_id = {:u} and status = 'approved' and vehicle_type = {:service}"
	if trip.GetString("payment") == "qris" {
		filter += hasQRIS
	}
	d, err := f.app.FindFirstRecordByFilter("drivers", filter, store.Params{"u": driver, "service": trip.GetString("service")})
	if driver == "" || err != nil || f.unavailable(trip, false)[driver] {
		return false
	}
	_, _ = f.app.Exec("update drivers set woken_at = now() where id = $1", d.Id) // so that wake doesn't push them as well
	f.notify(driver, "wanted", "/driver", f.cfg.SearchTimeout*5/2, rupiah(trip.GetInt("fare")), cut(trip.GetString("pickup_address"), 60))
	return reachable(f.app, driver) // if not, they still find it in the app later
}

// wake pushes up to five drivers within 3 km of the pickup (as of when we last heard from them) that riders there find
// nobody: offline ones who asked for it, and online ones past standby, who never said they stopped. Each at most once
// in 10 minutes. It returns how many it reached.
func (f *fj) wake(trip *store.Record) int {
	pickup := trip.GetGeoPoint("pickup")
	filter := "status = 'approved' and (online = false and wake = true or online = true and location_at <= {:standby} and location_at > {:gone}) and " +
		"vehicle_type = {:service} and user_id != {:rider} and (woken_at is null or woken_at < {:again}) and geo_km(location, {:p}) <= 3"
	if trip.GetString("payment") == "qris" {
		filter += hasQRIS
	}
	drivers, err := f.app.FindRecordsByFilter("drivers", filter, "", 500, 0,
		store.Params{"service": trip.GetString("service"), "rider": trip.GetString("rider"), "p": pickup,
			"standby": store.NowDateTime().Add(-standbyFor), "gone": store.NowDateTime().Add(-wakeFor),
			"again": store.NowDateTime().Add(-10 * time.Minute)})
	if err != nil {
		return 0
	}
	skip := f.unavailable(trip, false)
	sort.Slice(drivers, func(i, j int) bool {
		return haversine(drivers[i].GetGeoPoint("location"), pickup) < haversine(drivers[j].GetGeoPoint("location"), pickup)
	})
	woke := 0
	for _, d := range drivers {
		if woke == 5 {
			break
		}
		user := d.GetString("user_id")
		if skip[user] || !reachable(f.app, user) {
			continue
		}
		err := f.app.RunInTransaction(func(tx *store.DB) error {
			d, err := tx.FindRecordById("drivers", d.Id) // re-read, so a ping meanwhile isn't overwritten
			if err != nil {
				return err
			}
			d.Set("woken_at", store.NowDateTime())
			return tx.Save(d)
		})
		if err != nil {
			continue
		}
		woke++
		f.notify(user, "wake", "/driver", f.cfg.SearchTimeout*5/2, rupiah(trip.GetInt("fare")), distance(int(haversine(d.GetGeoPoint("location"), pickup))))
	}
	return woke
}

// unavailable lists drivers who must not get this trip: asked already (unless their offer was withdrawn, or, with again,
// ran out missedPause waves ago), answering another offer, on a trip, booked for soon, or blocked by or blocking the rider.
// shortcut: loads every pending offer and live trip; index or cache them once there are thousands of drivers.
func (f *fj) unavailable(trip *store.Record, again bool) map[string]bool {
	skip := f.busyDrivers()
	offers, _ := f.app.FindRecordsByFilter("offers", "(trip = {:t} and status != 'withdrawn') or status = 'pending'", "", 0, 0, store.Params{"t": trip.Id})
	for _, o := range offers {
		if again && o.GetString("status") == "expired" && time.Since(o.GetDateTime("updated").Time()) >= missedPause*f.cfg.Wave {
			continue
		}
		skip[o.GetString("driver")] = true
	}
	// Or who would come too late to a regular who booked them.
	booked, _ := f.app.FindRecordsByFilter("bookings", "status = 'accepted' and pickup_at < {:t}", "", 0, 0, store.Params{"t": store.NowDateTime().Add(6 * time.Hour)})
	now := store.NowDateTime()
	for _, b := range booked {
		if b.GetString("rider") == trip.GetString("rider") {
			continue // the same regular, who wants to leave sooner
		}
		ride := time.Duration(trip.GetInt("duration_s"))*time.Second + crossing(trip.GetGeoPoint("dropoff"), b.GetGeoPoint("pickup"))
		if now.Time().Add(ride + 2*bookSlack).After(b.GetDateTime("pickup_at").Time()) { // the second one for the way to this pickup
			skip[b.GetString("driver")] = true
		}
	}
	blocks, _ := f.app.FindRecordsByFilter("ratings", "block = true and (author = {:r} or subject = {:r})", "", 0, 0, store.Params{"r": trip.GetString("rider")})
	for _, b := range blocks {
		skip[b.GetString("author")], skip[b.GetString("subject")] = true, true
	}
	return skip
}

func (f *fj) busyDrivers() map[string]bool {
	busy := map[string]bool{}
	trips, _ := f.app.FindRecordsByFilter("trips", liveStatuses, "", 0, 0)
	for _, t := range trips {
		busy[t.GetString("driver")] = true
	}
	return busy
}

// expire gives up on a trip nobody accepted in time.
func (f *fj) expire(id string) {
	var rider string
	var t *store.Record
	err := f.app.RunInTransaction(func(tx *store.DB) error {
		var err error
		t, err = tx.FindRecordById("trips", id)
		if err != nil || t.GetString("status") != "requested" {
			return err
		}
		t.Set("status", "expired")
		t.Set("cancelled_at", store.NowDateTime())
		t.Set("cancelled_by", "system")
		rider = t.GetString("rider")
		if err := withdrawOffers(tx, id); err != nil {
			return err
		}
		return tx.Save(t)
	})
	if err != nil {
		f.app.Logger().Error("dispatch: expiring failed", "trip", id, "error", err)
	} else if rider != "" {
		f.notify(rider, "expired", "/", time.Hour)
		// shortcut: an alert per order nobody took; make it one a day once that is common.
		f.notifyStaff("staff_unserved", rupiah(t.GetInt("fare")), area(t.GetString("pickup_address")))
	}
}

// area is the district and city of an address ("Name, street, district, city"): where riders wait, not who.
func area(address string) string {
	parts := strings.Split(address, ", ")[1:]
	if len(parts) == 0 {
		return "?"
	}
	return strings.Join(parts[max(0, len(parts)-2):], ", ")
}

// missedFor is how long a rider who found nobody is still told that a driver came online near them.
const missedFor = 3 * time.Hour

// tellMissed tells riders who lately found no driver that one has come online within reach. Once per order.
func (f *fj) tellMissed(d *store.Record) {
	trips, err := f.app.FindRecordsByFilter("trips", "status = 'expired' and cancelled_at > {:t} and service = {:service} and rider != {:driver} and "+
		"geo_km(pickup, {:p}) <= {:km} and not exists (select 1 from trips later where later.rider = trips.rider and later.created > trips.created)",
		"", 100, 0, store.Params{"t": store.NowDateTime().Add(-missedFor), "service": d.GetString("vehicle_type"),
			"driver": d.GetString("user_id"), "p": d.GetGeoPoint("location"), "km": radii[len(radii)-1]})
	if err != nil {
		f.app.Logger().Error("telling riders of a driver", "error", err)
	}
	for _, t := range trips {
		if f.unavailable(t, true)[d.GetString("user_id")] {
			continue
		}
		f.mu.Lock()
		told := f.missed[t.Id] // shortcut: in memory, so after a restart a rider may hear it twice
		f.missed[t.Id] = true
		f.mu.Unlock()
		if !told {
			f.notify(t.GetString("rider"), "driver_near", "/?lagi", 30*time.Minute)
		}
	}
}

// setOffer moves an offer from one status to another, if nobody changed it meanwhile.
func (f *fj) setOffer(id, from, to string) {
	_ = f.app.RunInTransaction(func(tx *store.DB) error {
		o, err := tx.FindRecordById("offers", id)
		if err != nil || o.GetString("status") != from {
			return err
		}
		o.Set("status", to)
		return tx.Save(o)
	})
}

func withdrawOffers(tx *store.DB, trip string) error {
	offers, err := tx.FindRecordsByFilter("offers", "trip = {:t} and status = 'pending'", "", 0, 0, store.Params{"t": trip})
	if err != nil {
		return err
	}
	for _, o := range offers {
		o.Set("status", "withdrawn")
		if err := tx.Save(o); err != nil {
			return err
		}
	}
	return nil
}
