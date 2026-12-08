package fj

import (
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

const (
	// A driver on the way to a pickup who stops sending their location (app closed, phone dead) is warned, then
	// loses the trip to another driver, so the rider isn't left waiting for nobody.
	silentWarn  = 5 * time.Minute
	silentLimit = 10 * time.Minute
	// riderMayEnd is how long a driver must be silent during a ride before the rider may end it themselves.
	riderMayEnd = 2 * time.Minute
	// stuckAtPickup is how long a trip may wait at the pickup with nobody pressing start or no-show.
	stuckAtPickup = time.Hour
)

// heard is when the trip's driver last had the app open: their last position, or their last step on the trip.
func heard(t *core.Record) time.Time {
	last := t.GetDateTime("driver_location_at").Time()
	for _, k := range []string{"accepted_at", "arrived_at", "started_at"} {
		if at := t.GetDateTime(k).Time(); at.After(last) {
			last = at
		}
	}
	return last
}

// sweep runs every minute and unsticks trips a driver walked away from, which would otherwise keep the rider
// (and the driver) from ordering or driving again.
func (f *fj) sweep() {
	if !f.sweeping.TryLock() {
		return
	}
	defer f.sweeping.Unlock()
	ago := func(d time.Duration) string { return types.NowDateTime().Add(-d).String() }

	accepted, _ := f.app.FindRecordsByFilter("trips", "status = 'accepted' && driver_location_at < {:t}", "", 0, 0, dbx.Params{"t": ago(silentWarn)})
	warned := map[string]string{}
	for _, t := range accepted {
		switch silent := time.Since(heard(t)); {
		case silent >= silentLimit:
			f.handBack(t.Id)
		case silent >= silentWarn:
			// Once per silence: a driver who comes back and goes quiet again is warned again.
			warned[t.Id] = t.GetString("driver") + t.GetString("driver_location_at")
			if f.warned[t.Id] != warned[t.Id] {
				f.notify(t.GetString("driver"), "silent", "/driver", silentLimit-silent)
			}
		}
	}
	f.warned = warned

	// A ride long past its time: the driver forgot to finish it, or something went wrong. Close it and tell staff.
	ongoing, _ := f.app.FindRecordsByFilter("trips", "status = 'ongoing' && started_at < {:t}", "", 0, 0, dbx.Params{"t": ago(30 * time.Minute)})
	for _, t := range ongoing {
		if time.Since(t.GetDateTime("started_at").Time()) > 2*time.Duration(t.GetInt("duration_s"))*time.Second+30*time.Minute {
			f.closeStuck(t.Id, "ongoing")
		}
	}
	arrived, _ := f.app.FindRecordsByFilter("trips", "status = 'arrived' && arrived_at < {:t}", "", 0, 0, dbx.Params{"t": ago(stuckAtPickup)})
	for _, t := range arrived {
		f.closeStuck(t.Id, "arrived")
	}
}

// handBack gives an accepted trip whose driver went silent to the search again, and takes the driver offline.
func (f *fj) handBack(id string) {
	var rider, driver, name, plate string
	err := f.app.RunInTransaction(func(tx core.App) error {
		t, err := tx.FindRecordById("trips", id)
		if err != nil || t.GetString("status") != "accepted" || time.Since(heard(t)) < silentLimit {
			return err
		}
		rider, driver, name, plate = t.GetString("rider"), t.GetString("driver"), t.GetString("driver_name"), t.GetString("plate")
		clearDriver(t)
		t.Set("status", "requested")
		if err := tx.Save(t); err != nil {
			return err
		}
		d, err := tx.FindFirstRecordByFilter("drivers", "user = {:u}", dbx.Params{"u": driver})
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
	err := f.app.RunInTransaction(func(tx core.App) error {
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
			t.Load(map[string]any{"status": "cancelled", "cancelled_at": types.NowDateTime(), "cancelled_by": "system",
				"cancel_reason": "Nobody started the ride or cancelled it within an hour of the driver arriving."})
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
