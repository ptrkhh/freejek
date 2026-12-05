/// <reference path="../pb_data/types.d.ts" />
// Freejek schema. Riders and drivers are both `users`; every write to `trips` goes through pb_hooks/trips.pb.js.

const NO_SELF_PROMOTION = "@request.body.driver:isset = false && @request.body.vehicle:isset = false";
const TRIP_READ =
  "@request.auth.id != '' && (rider = @request.auth.id || driver = @request.auth.id || (status = 'requested' && @request.auth.driver = true))";

migrate((app) => {
  const users = app.findCollectionByNameOrId("users");
  users.fields.add(new TextField({ name: "phone", required: true, pattern: "^(\\+62|62|0)8[1-9][0-9]{6,11}$" }));
  // Set by an admin after checking the driver's KTP, SIM C and STNK; users can never set these themselves.
  users.fields.add(new BoolField({ name: "driver" }));
  users.fields.add(new TextField({ name: "vehicle", max: 100 }));
  users.createRule = NO_SELF_PROMOTION;
  users.updateRule = "id = @request.auth.id && " + NO_SELF_PROMOTION;
  app.save(users);

  app.save(new Collection({
    type: "base",
    name: "trips",
    listRule: TRIP_READ,
    viewRule: TRIP_READ,
    // createRule/updateRule/deleteRule stay null (superusers only): clients write through the hook routes.
    fields: [
      { name: "rider", type: "relation", required: true, maxSelect: 1, collectionId: users.id },
      { name: "driver", type: "relation", maxSelect: 1, collectionId: users.id },
      { name: "status", type: "select", required: true, maxSelect: 1, values: ["requested", "accepted", "arrived", "ongoing", "completed", "cancelled"] },
      { name: "pickup", type: "geoPoint", required: true },
      { name: "dropoff", type: "geoPoint", required: true },
      { name: "distance_km", type: "number", required: true },
      { name: "fare", type: "number", required: true, onlyInt: true },
      { name: "driver_location", type: "geoPoint" },
      // Contact snapshot: filled on accept and wiped on release, so drivers browsing open requests never see it.
      { name: "rider_name", type: "text" },
      { name: "rider_phone", type: "text" },
      { name: "driver_name", type: "text" },
      { name: "driver_phone", type: "text" },
      { name: "driver_vehicle", type: "text" },
      { name: "created", type: "autodate", onCreate: true },
      { name: "updated", type: "autodate", onCreate: true, onUpdate: true },
    ],
    indexes: [
      "CREATE INDEX idx_trips_status ON trips (status)",
      "CREATE INDEX idx_trips_rider ON trips (rider)",
      "CREATE INDEX idx_trips_driver ON trips (driver)",
    ],
  }));
}, (app) => {
  app.delete(app.findCollectionByNameOrId("trips"));
  const users = app.findCollectionByNameOrId("users");
  for (const name of ["phone", "driver", "vehicle"]) users.fields.removeByName(name);
  users.createRule = "";
  users.updateRule = "id = @request.auth.id";
  app.save(users);
});
