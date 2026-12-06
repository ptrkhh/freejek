package fj

import (
	"net/http"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

// serverWritten are the driver fields the server keeps up to date; staffOnly adds what only staff may set.
var serverWritten = []string{"online", "location", "location_at", "rating_up", "rating_count", "trip_count"}
var staffOnly = append([]string{"user", "status", "note", "vouched_by"}, serverWritten...)

// verified are what staff checked before approving; changing one sends the driver back for review.
var verified = []string{"vehicle_type", "vehicle_brand", "vehicle_model", "vehicle_color", "plate", "photo", "sim", "stnk"}

// guardDriver runs on every API write to a driver record. Drivers can't approve themselves or edit their
// stats, and a changed vehicle or document is checked again. When staff approve someone, the KTP and selfie
// are deleted: they were only needed to check who the driver is. The write happens in a transaction that
// re-reads the record, so a form loaded earlier can't overwrite a rating or location that changed meanwhile.
func (f *fj) guardDriver(e *core.RecordRequestEvent) error {
	r := e.Record
	return e.App.RunInTransaction(func(tx core.App) error {
		old := r.Original()
		if !r.IsNew() {
			fresh, err := tx.FindRecordById("drivers", r.Id)
			if err != nil {
				return err
			}
			old = fresh
		}
		if e.HasSuperuserAuth() {
			for _, k := range serverWritten {
				r.Set(k, old.Get(k))
			}
			if r.GetString("status") == "approved" && old.GetString("status") != "approved" {
				r.Set("ktp", "")
				r.Set("selfie", "")
			}
		} else {
			if r.IsNew() {
				old.Set("user", e.Auth.Id)
				old.Set("status", "pending")
			}
			changed := false
			for _, k := range verified {
				changed = changed || r.GetString(k) != old.GetString(k) || len(r.GetUnsavedFiles(k)) > 0
			}
			for _, k := range staffOnly {
				r.Set(k, old.Get(k))
			}
			if s := r.GetString("status"); !r.IsNew() && changed && (s == "approved" || s == "rejected") {
				r.Set("status", "pending")
				r.Set("online", false)
			}
		}
		e.App = tx
		return e.Next()
	})
}

// keepRatings does the same for users: their rider rating is only written by the server.
func keepRatings(e *core.RecordRequestEvent) error {
	return e.App.RunInTransaction(func(tx core.App) error {
		fresh, err := tx.FindRecordById("users", e.Record.Id)
		if err != nil {
			return err
		}
		e.Record.Set("rating_up", fresh.Get("rating_up"))
		e.Record.Set("rating_count", fresh.Get("rating_count"))
		e.App = tx
		return e.Next()
	})
}

func (f *fj) driverOnline(e *core.RequestEvent) error {
	var b struct {
		Online bool    `json:"online"`
		Lat    float64 `json:"lat"`
		Lon    float64 `json:"lon"`
	}
	if err := e.BindBody(&b); err != nil {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	p := types.GeoPoint{Lat: b.Lat, Lon: b.Lon}
	if b.Online && !inIndonesia(p) {
		return reply(e, fail(http.StatusBadRequest, "outside_area"))
	}
	var d *core.Record
	err := f.app.RunInTransaction(func(tx core.App) error {
		var err error
		d, err = tx.FindFirstRecordByFilter("drivers", "user = {:u}", dbx.Params{"u": e.Auth.Id})
		if err != nil {
			return fail(http.StatusNotFound, "not_a_driver")
		}
		if b.Online && d.GetString("status") != "approved" {
			return fail(http.StatusForbidden, "not_approved")
		}
		if b.Online {
			d.Set("location", p)
			d.Set("location_at", types.NowDateTime())
		}
		d.Set("online", b.Online)
		return tx.Save(d)
	})
	if err != nil {
		return reply(e, err)
	}
	if !b.Online { // let the search move on instead of waiting out the offer
		offers, _ := f.app.FindRecordsByFilter("offers", "driver = {:u} && status = 'pending'", "", 0, 0, dbx.Params{"u": e.Auth.Id})
		for _, o := range offers {
			f.setOffer(o.Id, "pending", "declined")
			f.kick(o.GetString("trip"))
		}
	}
	return e.JSON(http.StatusOK, d)
}

// driverPing records where a driver is (the app sends it every 10 s while online) and moves their marker on
// the rider's map during a trip.
// shortcut: two writes per ping; keep positions in memory once thousands of drivers are online.
func (f *fj) driverPing(e *core.RequestEvent) error {
	var p types.GeoPoint
	if err := e.BindBody(&p); err != nil || !inIndonesia(p) {
		return reply(e, fail(http.StatusBadRequest, "outside_area"))
	}
	online := false
	err := f.app.RunInTransaction(func(tx core.App) error {
		d, err := tx.FindFirstRecordByFilter("drivers", "user = {:u}", dbx.Params{"u": e.Auth.Id})
		if err != nil {
			return fail(http.StatusNotFound, "not_a_driver")
		}
		now := types.NowDateTime()
		d.Set("location", p)
		d.Set("location_at", now)
		online = d.GetBool("online")
		if err := tx.Save(d); err != nil {
			return err
		}
		t, err := tx.FindFirstRecordByFilter("trips", "driver = {:u} && "+liveStatuses, dbx.Params{"u": e.Auth.Id})
		if err != nil {
			return nil
		}
		t.Set("driver_location", p)
		t.Set("driver_location_at", now)
		return tx.Save(t)
	})
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"online": online})
}

// forgetUser runs before an account is deleted. Not during a trip; and the person's name, phone and photo are
// removed from the trips they shared with others, which PocketBase then unlinks from them.
func (f *fj) forgetUser(e *core.RecordRequestEvent) error {
	id := e.Record.Id
	err := e.App.RunInTransaction(func(tx core.App) error {
		trips, err := tx.FindRecordsByFilter("trips", "rider = {:u} || driver = {:u}", "", 0, 0, dbx.Params{"u": id})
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
			for _, k := range fields {
				t.Set(k, "")
			}
			if err := tx.Save(t); err != nil {
				return err
			}
		}
		e.App = tx
		return e.Next()
	})
	return reply(e.RequestEvent, err)
}
