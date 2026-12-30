package fj

import (
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

const (
	// A driver on the way to a pickup who stops sending their location (app closed, phone dead) is warned, then
	// loses the trip to another driver, so the rider isn't left waiting for nobody. See patience.
	silentWarn  = 5 * time.Minute
	silentLimit = 10 * time.Minute
	// riderMayEnd is how long a driver must be silent during a ride before the rider may end it themselves.
	riderMayEnd = 2 * time.Minute
	// stuckAtPickup is how long a trip may wait at the pickup with nobody pressing start or no-show.
	stuckAtPickup = time.Hour
	// A driver this long at the pickup is asked whether the rider got in.
	startWithin = 10 * time.Minute
)

// heard is when the trip's driver last had the app open: their last position, or their last step on the trip.
func heard(t *store.Record) time.Time {
	last := t.GetDateTime("driver_location_at").Time()
	for _, k := range []string{"accepted_at", "arrived_at", "started_at"} {
		if at := t.GetDateTime(k).Time(); at.After(last) {
			last = at
		}
	}
	return last
}

// patience is how long this trip's driver may be silent: silentLimit plus the ride to the pickup from where they were
// last, at 20 km/h. The web app sends no position while they follow Google Maps, which is no reason to lose the order.
func patience(t *store.Record) time.Duration {
	ride := haversine(t.GetGeoPoint("driver_location"), t.GetGeoPoint("pickup")) * 1.3 / (20 / 3.6)
	return silentLimit + min(time.Duration(ride)*time.Second, time.Hour)
}

// sweep runs every minute and unsticks trips a driver walked away from or whose search ended early, which would
// otherwise keep the rider (and the driver) from ordering or driving again.
func (f *fj) sweep() {
	if !f.sweeping.TryLock() {
		return
	}
	defer f.sweeping.Unlock()
	ago := func(d time.Duration) store.DateTime { return store.NowDateTime().Add(-d) }

	if _, err := f.app.Exec("delete from banned where created < now() - interval '2 years'"); err != nil {
		f.app.Logger().Error("forgetting old suspensions", "error", err)
	}

	accepted, _ := f.app.FindRecordsByFilter("trips", "status = 'accepted' and (driver_location_at is null or driver_location_at < {:t})", "", 0, 0, store.Params{"t": ago(silentWarn)})
	warned := map[string]string{}
	for _, t := range accepted {
		switch silent, limit := time.Since(heard(t)), patience(t); {
		case silent >= limit:
			f.handBack(t.Id)
		case silent >= limit-silentWarn:
			// Once per silence: a driver who comes back and goes quiet again is warned again.
			warned[t.Id] = t.GetString("driver") + t.GetString("driver_location_at")
			if f.warned[t.Id] != warned[t.Id] {
				f.notify(t.GetString("driver"), "silent", "/driver", limit-silent)
			}
		}
	}
	// At the pickup for long: either the rider hasn't come, or the driver drove off without starting the ride.
	arrived, _ := f.app.FindRecordsByFilter("trips", "status = 'arrived' and arrived_at < {:t}", "", 0, 0, store.Params{"t": ago(startWithin)})
	for _, t := range arrived {
		warned[t.Id] = "arrived"
		if f.warned[t.Id] != "arrived" {
			f.notify(t.GetString("driver"), "start_ride", "/driver", time.Hour)
		}
	}
	f.warned = warned

	// A ride long past its time: the driver forgot to finish it, or something went wrong. Close it and tell staff.
	ongoing, _ := f.app.FindRecordsByFilter("trips", "status = 'ongoing' and started_at < {:t}", "", 0, 0, store.Params{"t": ago(30 * time.Minute)})
	for _, t := range ongoing {
		if time.Since(t.GetDateTime("started_at").Time()) > 2*time.Duration(t.GetInt("duration_s"))*time.Second+30*time.Minute {
			f.closeStuck(t.Id, "ongoing")
		}
	}
	for _, t := range arrived {
		if time.Since(t.GetDateTime("arrived_at").Time()) > stuckAtPickup {
			f.closeStuck(t.Id, "arrived")
		}
	}
	f.resume()
	f.dropDocs()
	f.tellDrivers()
	f.remindStaff(time.Now())
	if _, err := f.app.Exec("delete from notices where created < now() - interval '" + keepNotices + "'"); err != nil {
		f.app.Logger().Error("sweep: old notices", "error", err)
	}
}

// handBack gives an accepted trip whose driver went silent to the search again, and takes the driver offline.
func (f *fj) handBack(id string) {
	var rider, driver, name, plate string
	err := f.app.RunInTransaction(func(tx *store.DB) error {
		driver = ""
		t, err := tx.FindRecordById("trips", id)
		if err != nil || t.GetString("status") != "accepted" || time.Since(heard(t)) < patience(t) {
			return err
		}
		rider, driver, name, plate = t.GetString("rider"), t.GetString("driver"), t.GetString("driver_name"), t.GetString("plate")
		clearDriver(t)
		t.Set("status", "requested")
		if err := tx.Save(t); err != nil {
			return err
		}
		d, err := tx.FindFirstRecordByFilter("drivers", "user_id = {:u}", store.Params{"u": driver})
		if err != nil {
			return nil
		}
		d.Set("online", false)
		return tx.Save(d)
	})
	if err != nil {
		f.app.Logger().Error("sweep: handing a trip back failed", "trip", id, "error", err)
		return
	}
	if driver == "" {
		return
	}
	f.app.Logger().Warn("a silent driver lost their trip", "trip", id, "driver", driver)
	f.dispatch(id)
	f.notify(rider, "driver_lost", "/", 10*time.Minute)
	f.notify(driver, "handed_over", "/driver", time.Hour)
	f.notifyStaff("staff_handed", name, plate)
}

// closeStuck ends a trip stuck in a status: a ride is completed (it most likely happened), a pickup cancelled.
func (f *fj) closeStuck(id, status string) {
	var name, plate string
	err := f.app.RunInTransaction(func(tx *store.DB) error {
		name, plate = "", ""
		t, err := tx.FindRecordById("trips", id)
		if err != nil || t.GetString("status") != status {
			return err
		}
		name, plate = t.GetString("driver_name"), t.GetString("plate")
		if status == "ongoing" {
			if err := complete(tx, t, "system"); err != nil {
				return err
			}
		} else {
			t.Load(map[string]any{"status": "cancelled", "cancelled_at": store.NowDateTime(), "cancelled_by": "system",
				"cancel_reason": "Perjalanan tidak dimulai dalam satu jam setelah driver sampai."})
		}
		t.Set("rider_phone", "")
		t.Set("driver_phone", "")
		return tx.Save(t)
	})
	if err != nil {
		f.app.Logger().Error("sweep: closing a stuck trip failed", "trip", id, "error", err)
		return
	}
	if name != "" || plate != "" {
		f.app.Logger().Warn("closed a stuck trip", "trip", id, "was", status)
		f.notifyStaff("staff_closed", name, plate)
	}
}
