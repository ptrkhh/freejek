/// <reference path="../pb_data/types.d.ts" />
// Trip API. Every trip write happens here inside a transaction, so clients can't set the fare or skip a status.

routerAdd("POST", "/api/fj/quote", (e) => {
  const fj = require(`${__hooks}/fj.js`);
  const b = e.requestInfo().body;
  return e.json(200, fj.quote(fj.point(b.pickup), fj.point(b.dropoff)));
}, $apis.requireAuth("users"));

routerAdd("POST", "/api/fj/trips", (e) => {
  const fj = require(`${__hooks}/fj.js`);
  const b = e.requestInfo().body;
  const pickup = fj.point(b.pickup), dropoff = fj.point(b.dropoff), q = fj.quote(pickup, dropoff);
  const trip = new Record(e.app.findCollectionByNameOrId("trips"), {
    rider: e.auth.id, status: "requested", pickup, dropoff, distance_km: q.distance_km, fare: q.fare,
  });
  e.app.runInTransaction((tx) => {
    fj.assertIdle(tx, e.auth.id);
    tx.save(trip);
  });
  return e.json(200, trip);
}, $apis.requireAuth("users"));

routerAdd("POST", "/api/fj/trips/{id}/{action}", (e) => {
  const fj = require(`${__hooks}/fj.js`);
  const action = e.request.pathValue("action"), me = e.auth, rule = fj.ACTIONS[action];
  if (!rule) throw new NotFoundError("Aksi tidak dikenal.");
  let trip;
  e.app.runInTransaction((tx) => {
    try {
      trip = tx.findRecordById("trips", e.request.pathValue("id"));
    } catch (_) {
      throw new NotFoundError("Perjalanan tidak ditemukan.");
    }
    const isRider = trip.getString("rider") === me.id, isDriver = trip.getString("driver") === me.id;
    if (action === "accept") {
      if (!me.getBool("driver")) throw new ForbiddenError("Akun ini belum diverifikasi sebagai driver.");
      if (isRider) throw new ForbiddenError("Tidak bisa mengambil pesanan sendiri.");
    } else if (!(rule.by === "rider" ? isRider : isDriver)) {
      throw new ForbiddenError("Ini bukan perjalananmu.");
    }
    if (!rule.from.includes(trip.getString("status"))) throw new BadRequestError("Status perjalanan sudah berubah, muat ulang.");

    if (action === "accept") {
      fj.assertIdle(tx, me.id);
      const rider = tx.findRecordById("users", trip.getString("rider"));
      trip.load({
        driver: me.id, driver_name: me.getString("name"), driver_phone: me.getString("phone"), driver_vehicle: me.getString("vehicle"),
        rider_name: rider.getString("name"), rider_phone: rider.getString("phone"),
      });
    } else if (action === "release") {
      trip.load({ driver: "", driver_name: "", driver_phone: "", driver_vehicle: "", driver_location: null, rider_name: "", rider_phone: "" });
    } else if (action === "location") {
      trip.set("driver_location", fj.point(e.requestInfo().body));
    }
    if (rule.to) trip.set("status", rule.to);
    tx.save(trip);
  });
  return e.json(200, trip);
}, $apis.requireAuth("users"));
