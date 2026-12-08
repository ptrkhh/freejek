package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/security"
	"github.com/pocketbase/pocketbase/tools/types"
)

// driverCode is the alphabet of the code in a driver's personal link: no 0/o or 1/l, so it survives being read aloud.
const driverCode = "[a-km-np-z2-9]{8}"

// Staff alerts, wake-up pushes for offline drivers, personal driver links, and who ended a trip the driver didn't.
func init() {
	m.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		users.Fields.Add(&core.BoolField{Name: "staff", Help: "Gets push alerts about new drivers, reports and SOS, and stuck trips. Only superusers can set it."})
		users.CreateRule = types.Pointer(*users.CreateRule + " && @request.body.staff:isset = false")
		users.UpdateRule = types.Pointer(*users.UpdateRule + " && @request.body.staff:isset = false")
		if err := app.Save(users); err != nil {
			return err
		}

		drivers, err := app.FindCollectionByNameOrId("drivers")
		if err != nil {
			return err
		}
		drivers.Fields.Add(
			&core.BoolField{Name: "wake", Help: "While offline, push me when a rider nearby can't find a driver."},
			&core.DateField{Name: "woken_at"},
			&core.TextField{Name: "code", Max: 8, AutogeneratePattern: driverCode, Help: "In the driver's personal link, freejek.org/d/<code>, which riders open to make them a favorite."},
		)
		drivers.AddIndex("idx_drivers_code", true, "code", "code != ''")
		if err := app.Save(drivers); err != nil {
			return err
		}
		existing, err := app.FindAllRecords("drivers")
		if err != nil {
			return err
		}
		for _, d := range existing {
			code, err := security.RandomStringByRegex(driverCode)
			if err != nil {
				return err
			}
			d.Set("code", code)
			if err := app.SaveNoValidate(d); err != nil {
				return err
			}
		}

		trips, err := app.FindCollectionByNameOrId("trips")
		if err != nil {
			return err
		}
		trips.Fields.Add(&core.SelectField{Name: "ended_by", Values: []string{"rider", "system"}, MaxSelect: 1,
			Help: "Set when the trip was marked completed for a driver who had gone silent: by the rider, or after far too long."})
		return app.Save(trips)
	}, nil)
}
