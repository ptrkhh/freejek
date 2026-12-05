// Shared trip rules. PocketBase runs each handler in its own VM, so handlers load this with require().

// Kepmenhub KP 667/2022 ojol tariff, zone II (Jabodetabek), lower bound: Rp13,000 covers the first 4 km, then Rp2,600/km.
// Zone I is 9,250 + 1,850/km and zone III 10,500 + 2,100/km. Re-check against the current Kepmenhub before launch.
const MIN_FARE = 13000, MIN_KM = 4, PER_KM = 2600;
// shortcut: straight-line distance × 1.3 instead of real road routing; switch to self-hosted OSRM/Valhalla before launch.
const ROAD_FACTOR = 1.3;

// What each action may do: statuses it starts from, the status it sets, and who may call it.
// "driver" means the assigned driver, except for accept, which any verified driver may call.
const ACTIONS = {
  accept: { from: ["requested"], to: "accepted", by: "driver" },
  arrive: { from: ["accepted"], to: "arrived", by: "driver" },
  start: { from: ["arrived"], to: "ongoing", by: "driver" },
  complete: { from: ["ongoing"], to: "completed", by: "driver" },
  release: { from: ["accepted", "arrived"], to: "requested", by: "driver" }, // driver backs out; the request goes back to the pool
  cancel: { from: ["requested", "accepted", "arrived"], to: "cancelled", by: "rider" },
  location: { from: ["accepted", "arrived", "ongoing"], by: "driver" },
};

function point(v) {
  const lat = Number(v && v.lat), lon = Number(v && v.lon);
  // Rough bounding box around Indonesia; NaN fails it too.
  if (!(lat >= -11.5 && lat <= 6.5 && lon >= 94.5 && lon <= 141.5)) throw new BadRequestError("Lokasi tidak valid atau di luar Indonesia.");
  return { lat, lon };
}

function km(a, b) {
  const r = Math.PI / 180;
  const x = Math.sin(((b.lat - a.lat) * r) / 2), y = Math.sin(((b.lon - a.lon) * r) / 2);
  return 12742 * Math.asin(Math.sqrt(x * x + Math.cos(a.lat * r) * Math.cos(b.lat * r) * y * y));
}

function quote(pickup, dropoff) {
  const straight = km(pickup, dropoff);
  if (straight < 0.3) throw new BadRequestError("Titik jemput dan tujuan terlalu dekat.");
  if (straight > 50) throw new BadRequestError("Jarak maksimal 50 km.");
  const distance_km = Math.round(straight * ROAD_FACTOR * 10) / 10;
  // Rounded up to Rp500 for cash; still inside the legal band, whose width is at least Rp500.
  const fare = Math.ceil((MIN_FARE + Math.max(0, distance_km - MIN_KM) * PER_KM) / 500) * 500;
  return { distance_km, fare };
}

// One active trip per person, as rider or driver. Call inside the write transaction.
function assertIdle(app, userId) {
  const busy = app.findRecordsByFilter(
    "trips", "(rider = {:u} || driver = {:u}) && status != 'completed' && status != 'cancelled'", "", 1, 0, { u: userId });
  if (busy.length) throw new BadRequestError("Masih ada perjalanan yang aktif.");
}

module.exports = { ACTIONS, point, quote, assertIdle };
