package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// The extra a fare carries while riders nearby outnumber free drivers, kept so the driver's offer can say why.
func init() {
	m.Register(func(app core.App) error {
		for _, name := range []string{"trips", "offers"} {
			col, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			col.Fields.Add(&core.NumberField{Name: "surge", OnlyInt: true, Help: "Part of the fare: the extra while riders nearby outnumbered free drivers. All of it is the driver's."})
			if err := app.Save(col); err != nil {
				return err
			}
		}
		return nil
	}, nil)
}
