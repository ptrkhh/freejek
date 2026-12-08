// Package migrations holds Freejek's database schema. PocketBase applies pending migrations on every start.
package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// Who may read what. Trips, offers, ratings, favorites and devices are written only by the /api/fj routes (server/fj),
// so they have no client create/update/delete rules at all (nil = superusers only).
const (
	ownUser     = "user = @request.auth.id"
	tripMember  = "@request.auth.id != '' && (rider = @request.auth.id || driver = @request.auth.id)"
	chatMember  = "@request.auth.id != '' && (trip.rider = @request.auth.id || trip.driver = @request.auth.id)"
	liveTrip    = "(trip.status = 'accepted' || trip.status = 'arrived' || trip.status = 'ongoing')"
	serverStats = "@request.body.rating_up:isset = false && @request.body.rating_count:isset = false"
	phoneRe     = `^\+628[1-9][0-9]{6,11}$` // E.164; the app turns 0812… into +62812… before sending
)

var images = []string{"image/jpeg", "image/png", "image/webp", "image/heic"}

func init() {
	m.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		users.Fields.Add(
			&core.TextField{Name: "phone", Pattern: phoneRe},
			&core.BoolField{Name: "share_phone", Help: "Show my number to the other person during a trip, for calls and WhatsApp."},
			&core.TextField{Name: "emergency_phone", Pattern: phoneRe, Help: "Who the SOS button sends the live trip link to."},
			&core.SelectField{Name: "locale", Values: []string{"id", "en"}, MaxSelect: 1},
			// Thumbs up and total ratings this person got as a rider; written by the server only.
			&core.NumberField{Name: "rating_up", OnlyInt: true},
			&core.NumberField{Name: "rating_count", OnlyInt: true},
		)
		users.CreateRule = types.Pointer(serverStats)
		users.UpdateRule = types.Pointer("id = @request.auth.id && " + serverStats)
		users.AuthToken.Duration = 30 * 24 * 3600 // the app refreshes it on every open, so active users stay signed in
		if err := app.Save(users); err != nil {
			return err
		}

		drivers := core.NewBaseCollection("drivers")
		drivers.ListRule = types.Pointer(ownUser)
		drivers.ViewRule = types.Pointer(ownUser)
		drivers.CreateRule = types.Pointer("@request.auth.id != '' && " + ownUser)
		drivers.UpdateRule = types.Pointer(ownUser)
		// Drivers edit their vehicle and documents; fj.guardDriver resets everything else on client writes.
		docs := append(append([]string{}, images...), "application/pdf")
		drivers.Fields.Add(
			&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.SelectField{Name: "status", Values: []string{"pending", "approved", "rejected", "suspended"}, MaxSelect: 1},
			&core.TextField{Name: "note", Max: 500, Help: "Shown to the driver, e.g. which document to send again."},
			&core.TextField{Name: "vouched_by", Max: 120, Help: "Staff only: the korlap or community that vouched for this driver."},
			&core.SelectField{Name: "vehicle_type", Values: []string{"bike", "car"}, MaxSelect: 1, Required: true},
			&core.TextField{Name: "vehicle_brand", Max: 40, Required: true},
			&core.TextField{Name: "vehicle_model", Max: 40, Required: true},
			&core.TextField{Name: "vehicle_color", Max: 30, Required: true},
			&core.TextField{Name: "plate", Max: 12, Required: true, Pattern: `^[A-Z]{1,2} [0-9]{1,4}( [A-Z]{1,3})?$`},
			// Face photo riders see. Not protected: its unguessable URL is only handed to matched riders and, through the
			// driver's personal link, to whoever the driver gives that link.
			&core.FileField{Name: "photo", MaxSelect: 1, MaxSize: 5 << 20, MimeTypes: images, Thumbs: []string{"160x160"}},
			// Verification documents, readable by the driver and staff only. KTP and selfie are deleted on approval.
			&core.FileField{Name: "ktp", MaxSelect: 1, MaxSize: 10 << 20, MimeTypes: docs, Protected: true},
			&core.FileField{Name: "sim", MaxSelect: 1, MaxSize: 10 << 20, MimeTypes: docs, Protected: true},
			&core.FileField{Name: "stnk", MaxSelect: 1, MaxSize: 10 << 20, MimeTypes: docs, Protected: true},
			&core.FileField{Name: "selfie", MaxSelect: 1, MaxSize: 10 << 20, MimeTypes: images, Protected: true, Help: "Selfie holding the KTP."},
			// The driver's own QRIS, so riders pay them directly.
			&core.FileField{Name: "qris", MaxSelect: 1, MaxSize: 5 << 20, MimeTypes: images},
			&core.BoolField{Name: "online"},
			&core.GeoPointField{Name: "location"},
			&core.DateField{Name: "location_at"},
			&core.NumberField{Name: "rating_up", OnlyInt: true},
			&core.NumberField{Name: "rating_count", OnlyInt: true},
			&core.NumberField{Name: "trip_count", OnlyInt: true},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		drivers.AddIndex("idx_drivers_user", true, "user", "")
		drivers.AddIndex("idx_drivers_online", false, "online, status", "")
		if err := app.Save(drivers); err != nil {
			return err
		}

		trips := core.NewBaseCollection("trips")
		trips.ListRule = types.Pointer(tripMember)
		trips.ViewRule = types.Pointer(tripMember)
		trips.Fields.Add(
			// Not required, so deleting an account keeps the other person's trip history (see fj.forgetUser).
			&core.RelationField{Name: "rider", CollectionId: users.Id, MaxSelect: 1},
			&core.RelationField{Name: "driver", CollectionId: users.Id, MaxSelect: 1},
			&core.RelationField{Name: "preferred_driver", CollectionId: users.Id, MaxSelect: 1, Help: "A favorite driver who gets the first offer."},
			&core.SelectField{Name: "service", Values: []string{"bike", "car"}, MaxSelect: 1, Required: true},
			&core.SelectField{Name: "status", MaxSelect: 1, Required: true,
				Values: []string{"requested", "accepted", "arrived", "ongoing", "completed", "cancelled", "expired"}},
			&core.GeoPointField{Name: "pickup", Required: true},
			&core.TextField{Name: "pickup_address", Max: 200},
			&core.TextField{Name: "pickup_note", Max: 140, Help: "Patokan, e.g. 'depan Indomaret, pagar hijau'."},
			&core.GeoPointField{Name: "dropoff", Required: true},
			&core.TextField{Name: "dropoff_address", Max: 200},
			&core.TextField{Name: "route", Max: 200000, Help: "Encoded polyline (precision 6); empty when the distance is estimated."},
			&core.NumberField{Name: "distance_m", OnlyInt: true},
			&core.NumberField{Name: "duration_s", OnlyInt: true},
			&core.NumberField{Name: "fare", OnlyInt: true, Required: true},
			&core.TextField{Name: "zone", Max: 8, Help: "Kepmenhub tariff zone the fare came from."},
			&core.SelectField{Name: "payment", Values: []string{"cash", "qris"}, MaxSelect: 1, Required: true},
			&core.NumberField{Name: "pay_with", OnlyInt: true, Help: "The cash note the rider will hand over, so the driver brings change."},
			&core.NumberField{Name: "offered", OnlyInt: true, Help: "How many drivers were offered this trip, shown to the rider."},
			// Anyone with the token can follow the trip at /s/{token}.
			&core.TextField{Name: "share_token", Max: 40},
			&core.GeoPointField{Name: "driver_location"},
			&core.DateField{Name: "driver_location_at"},
			&core.DateField{Name: "accepted_at"},
			&core.DateField{Name: "arrived_at"},
			&core.DateField{Name: "started_at"},
			&core.DateField{Name: "completed_at"},
			&core.DateField{Name: "cancelled_at"},
			&core.SelectField{Name: "cancelled_by", Values: []string{"rider", "driver", "system"}, MaxSelect: 1},
			&core.TextField{Name: "cancel_reason", Max: 200},
			// Snapshots taken when a driver accepts. Phones are only copied with consent and are wiped when the trip ends.
			&core.TextField{Name: "rider_name", Max: 100},
			&core.TextField{Name: "rider_phone", Max: 20},
			&core.NumberField{Name: "rider_rating", OnlyInt: true, Help: "Percent thumbs up."},
			&core.NumberField{Name: "rider_rating_count", OnlyInt: true},
			&core.TextField{Name: "driver_name", Max: 100},
			&core.TextField{Name: "driver_phone", Max: 20},
			&core.TextField{Name: "driver_photo", Max: 300},
			&core.NumberField{Name: "driver_rating", OnlyInt: true, Help: "Percent thumbs up."},
			&core.NumberField{Name: "driver_rating_count", OnlyInt: true},
			&core.NumberField{Name: "driver_trips", OnlyInt: true},
			&core.TextField{Name: "vehicle", Max: 120},
			&core.TextField{Name: "plate", Max: 12},
			&core.TextField{Name: "driver_qris", Max: 300},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		trips.AddIndex("idx_trips_status", false, "status", "")
		trips.AddIndex("idx_trips_rider", false, "rider, created", "")
		trips.AddIndex("idx_trips_driver", false, "driver, created", "")
		trips.AddIndex("idx_trips_share", true, "share_token", "share_token != ''")
		if err := app.Save(trips); err != nil {
			return err
		}

		// A trip offered to one driver during dispatch: what the driver needs to decide, and no rider contact.
		offers := core.NewBaseCollection("offers")
		offers.ListRule = types.Pointer("driver = @request.auth.id")
		offers.ViewRule = types.Pointer("driver = @request.auth.id")
		offers.Fields.Add(
			&core.RelationField{Name: "trip", CollectionId: trips.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.RelationField{Name: "driver", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.SelectField{Name: "status", Values: []string{"pending", "accepted", "declined", "expired", "withdrawn"}, MaxSelect: 1, Required: true},
			&core.DateField{Name: "expires_at", Required: true},
			&core.NumberField{Name: "pickup_m", OnlyInt: true, Help: "Straight-line distance from the driver to the pickup."},
			&core.BoolField{Name: "favorite", Help: "The rider asked for this driver."},
			&core.SelectField{Name: "service", Values: []string{"bike", "car"}, MaxSelect: 1},
			&core.GeoPointField{Name: "pickup"},
			&core.TextField{Name: "pickup_address", Max: 200},
			&core.TextField{Name: "pickup_note", Max: 140},
			&core.GeoPointField{Name: "dropoff"},
			&core.TextField{Name: "dropoff_address", Max: 200},
			&core.TextField{Name: "route", Max: 200000},
			&core.NumberField{Name: "distance_m", OnlyInt: true},
			&core.NumberField{Name: "fare", OnlyInt: true},
			&core.SelectField{Name: "payment", Values: []string{"cash", "qris"}, MaxSelect: 1},
			&core.NumberField{Name: "pay_with", OnlyInt: true},
			&core.NumberField{Name: "rider_rating", OnlyInt: true},
			&core.NumberField{Name: "rider_rating_count", OnlyInt: true},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		offers.AddIndex("idx_offers_driver", false, "driver, status", "")
		offers.AddIndex("idx_offers_trip", false, "trip, status", "")
		if err := app.Save(offers); err != nil {
			return err
		}

		// Thumbs up or down after a trip. Only the author can see a rating, so nobody learns who rated them down
		// or asked never to be matched with them again (block).
		ratings := core.NewBaseCollection("ratings")
		ratings.ListRule = types.Pointer("author = @request.auth.id")
		ratings.ViewRule = types.Pointer("author = @request.auth.id")
		ratings.Fields.Add(
			&core.RelationField{Name: "trip", CollectionId: trips.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.RelationField{Name: "author", CollectionId: users.Id, MaxSelect: 1},
			&core.RelationField{Name: "subject", CollectionId: users.Id, MaxSelect: 1},
			&core.BoolField{Name: "good"},
			&core.JSONField{Name: "tags", MaxSize: 2000},
			&core.TextField{Name: "comment", Max: 500},
			&core.BoolField{Name: "block"},
			&core.AutodateField{Name: "created", OnCreate: true},
		)
		ratings.AddIndex("idx_ratings_trip_author", true, "trip, author", "")
		ratings.AddIndex("idx_ratings_subject", false, "subject", "")
		if err := app.Save(ratings); err != nil {
			return err
		}

		// Ojek langganan: drivers a rider can book again. Added from the rating screen; the rider can remove them.
		favorites := core.NewBaseCollection("favorites")
		favorites.ListRule = types.Pointer(ownUser)
		favorites.ViewRule = types.Pointer(ownUser)
		favorites.DeleteRule = types.Pointer(ownUser)
		favorites.Fields.Add(
			&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.RelationField{Name: "driver", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.TextField{Name: "driver_name", Max: 100},
			&core.TextField{Name: "driver_photo", Max: 300},
			&core.TextField{Name: "vehicle", Max: 120},
			&core.TextField{Name: "plate", Max: 12},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		favorites.AddIndex("idx_favorites_user_driver", true, "user, driver", "")
		if err := app.Save(favorites); err != nil {
			return err
		}

		// In-app chat between a rider and their driver while the trip is live, so neither has to share a number.
		messages := core.NewBaseCollection("messages")
		messages.ListRule = types.Pointer(chatMember)
		messages.ViewRule = types.Pointer(chatMember)
		messages.CreateRule = types.Pointer(chatMember + " && sender = @request.auth.id && " + liveTrip)
		messages.Fields.Add(
			&core.RelationField{Name: "trip", CollectionId: trips.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.RelationField{Name: "sender", CollectionId: users.Id, MaxSelect: 1},
			&core.TextField{Name: "text", Max: 500, Required: true},
			&core.AutodateField{Name: "created", OnCreate: true},
		)
		messages.AddIndex("idx_messages_trip", false, "trip, created", "")
		if err := app.Save(messages); err != nil {
			return err
		}

		places := core.NewBaseCollection("places")
		places.ListRule = types.Pointer(ownUser)
		places.ViewRule = types.Pointer(ownUser)
		places.CreateRule = types.Pointer("@request.auth.id != '' && " + ownUser)
		places.UpdateRule = types.Pointer(ownUser + " && (@request.body.user:isset = false || @request.body.user = @request.auth.id)")
		places.DeleteRule = types.Pointer(ownUser)
		places.Fields.Add(
			&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.SelectField{Name: "kind", Values: []string{"home", "work", "other"}, MaxSelect: 1, Required: true},
			&core.TextField{Name: "name", Max: 60},
			&core.TextField{Name: "address", Max: 200},
			&core.GeoPointField{Name: "location", Required: true},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		places.AddIndex("idx_places_user", false, "user", "")
		if err := app.Save(places); err != nil {
			return err
		}

		// SOS, safety reports and help requests. Staff work them in the admin UI and answer in `reply`.
		reports := core.NewBaseCollection("reports")
		reports.ListRule = types.Pointer(ownUser)
		reports.ViewRule = types.Pointer(ownUser)
		reports.CreateRule = types.Pointer("@request.auth.id != '' && " + ownUser +
			" && @request.body.status:isset = false && @request.body.reply:isset = false" +
			" && (trip = '' || trip.rider = @request.auth.id || trip.driver = @request.auth.id)")
		reports.Fields.Add(
			// Not required: a safety report outlives the reporter's account, unlinked (the create rule still demands it).
			&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1},
			&core.RelationField{Name: "trip", CollectionId: trips.Id, MaxSelect: 1},
			&core.SelectField{Name: "kind", MaxSelect: 1, Required: true,
				Values: []string{"sos", "safety", "lost_item", "payment", "driver", "rider", "app", "other"}},
			&core.TextField{Name: "text", Max: 2000},
			&core.GeoPointField{Name: "location"},
			&core.SelectField{Name: "status", Values: []string{"open", "closed"}, MaxSelect: 1},
			&core.TextField{Name: "reply", Max: 2000, Help: "Staff answer, shown to the reporter."},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		if err := app.Save(reports); err != nil {
			return err
		}

		// Areas staff draw for pickups: zona merah (no pickups, e.g. at a station with an ojek pangkalan)
		// and agreed pickup points riders are steered to. Public, so the app can show them.
		zones := core.NewBaseCollection("zones")
		zones.ListRule = types.Pointer("active = true")
		zones.ViewRule = types.Pointer("active = true")
		zones.Fields.Add(
			&core.SelectField{Name: "kind", Values: []string{"no_pickup", "pickup_point"}, MaxSelect: 1, Required: true},
			&core.TextField{Name: "name", Max: 100, Required: true},
			&core.TextField{Name: "note", Max: 300, Help: "Why, or where exactly to wait."},
			// shortcut: circles only; add a polygon field when a zone can't be drawn as one.
			&core.GeoPointField{Name: "center", Required: true},
			&core.NumberField{Name: "radius_m", OnlyInt: true, Min: types.Pointer(10.0), Max: types.Pointer(5000.0), Required: true},
			&core.BoolField{Name: "active"},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		if err := app.Save(zones); err != nil {
			return err
		}

		// Web Push subscriptions, one per browser; managed through /api/fj/push.
		devices := core.NewBaseCollection("devices")
		devices.Fields.Add(
			&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.TextField{Name: "endpoint", Max: 1000, Required: true},
			&core.TextField{Name: "p256dh", Max: 200, Required: true},
			&core.TextField{Name: "auth", Max: 100, Required: true},
			&core.AutodateField{Name: "created", OnCreate: true},
		)
		devices.AddIndex("idx_devices_endpoint", true, "endpoint", "")
		devices.AddIndex("idx_devices_user", false, "user", "")
		if err := app.Save(devices); err != nil {
			return err
		}

		// Anonymous daily counts of how riders respond to the donation ask. No user or trip is recorded.
		counters := core.NewBaseCollection("counters")
		counters.Fields.Add(
			&core.TextField{Name: "day", Max: 10, Required: true},
			&core.TextField{Name: "name", Max: 30, Required: true},
			&core.NumberField{Name: "count", OnlyInt: true},
		)
		counters.AddIndex("idx_counters_day_name", true, "day, name", "")
		return app.Save(counters)
	}, func(app core.App) error {
		for _, name := range []string{"counters", "devices", "zones", "reports", "places", "messages", "favorites", "ratings", "offers", "trips", "drivers"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			if err := app.Delete(c); err != nil {
				return err
			}
		}
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		for _, f := range []string{"phone", "share_phone", "emergency_phone", "locale", "rating_up", "rating_count"} {
			users.Fields.RemoveByName(f)
		}
		users.CreateRule = types.Pointer("")
		users.UpdateRule = types.Pointer("id = @request.auth.id")
		return app.Save(users)
	})
}
