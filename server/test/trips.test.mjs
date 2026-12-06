// End-to-end checks of the trip API against a throwaway PocketBase.
// Run with `npm test`; needs server/pocketbase (see server/get-pocketbase.sh) or PB_BIN.
import { test, before, after } from "node:test";
import assert from "node:assert/strict";
import { spawn, execFileSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const root = join(import.meta.dirname, "..");
const bin = process.env.PB_BIN || join(root, "pocketbase");
const dir = mkdtempSync(join(tmpdir(), "freejek-pb-"));
const base = "http://127.0.0.1:8097";
const flags = ["--dir", dir, "--migrationsDir", join(root, "pb_migrations"), "--hooksDir", join(root, "pb_hooks")];
let server;

// Each request comes from its own client IP (as Cloudflare reports it), so rate limits only bite where a test wants them.
let lastIp = 0;
const nextIp = () => `10.0.${Math.floor(++lastIp / 256)}.${lastIp % 256}`;

async function api(path, { as, method = "GET", body, ip = nextIp() } = {}) {
  const res = await fetch(base + path, {
    method,
    headers: { "content-type": "application/json", "cf-connecting-ip": ip, ...(as && { authorization: as.token }) },
    body: body && JSON.stringify(body),
  });
  return { status: res.status, body: await res.json().catch(() => null) };
}
const post = (path, as, body) => api(path, { as, method: "POST", body });
const user = (body) => post("/api/collections/users/records", null, { password: "password-123", passwordConfirm: "password-123", ...body });

async function signup(name) {
  const r = await user({ email: `${name}@test.local`, name, phone: "081234567890" });
  assert.equal(r.status, 200, JSON.stringify(r.body));
  const a = await post("/api/collections/users/auth-with-password", null, { identity: `${name}@test.local`, password: "password-123" });
  return { id: r.body.id, token: a.body.token };
}

// A, and B 0.08° due south of it: 8.9 km in a straight line.
const A = { lat: -6.2, lon: 106.82 }, B = { lat: -6.28, lon: 106.82 };
let rider, rider2, d1, d2, winner, loser, tripId;

before(async () => {
  execFileSync(bin, ["superuser", "upsert", "admin@test.local", "admin-pass-123", ...flags]);
  server = spawn(bin, ["serve", "--http", "127.0.0.1:8097", ...flags], { stdio: ["ignore", "ignore", "inherit"] });
  for (let i = 0; i < 100 && !(await fetch(base + "/api/health").then((r) => r.ok, () => false)); i++) await new Promise((r) => setTimeout(r, 100));
  const admin = { token: (await post("/api/collections/_superusers/auth-with-password", null, { identity: "admin@test.local", password: "admin-pass-123" })).body.token };
  [rider, rider2, d1, d2] = await Promise.all(["rider", "rider2", "d1", "d2"].map(signup));
  for (const d of [d1, d2]) {
    const r = await api(`/api/collections/users/records/${d.id}`, { as: admin, method: "PATCH", body: { driver: true, vehicle: "Honda Beat B 1234 XYZ" } });
    assert.equal(r.status, 200);
  }
});
after(() => {
  server?.kill();
  rmSync(dir, { recursive: true, force: true });
});

test("users cannot make themselves drivers; phone is validated", async () => {
  assert.equal((await user({ email: "x@test.local", phone: "081234567890", driver: true })).status, 400);
  assert.equal((await user({ email: "y@test.local", phone: "12345" })).status, 400);
  assert.notEqual((await api(`/api/collections/users/records/${rider.id}`, { as: rider, method: "PATCH", body: { driver: true } })).status, 200);
  assert.equal((await api(`/api/collections/users/records/${rider.id}`, { as: rider, method: "PATCH", body: { name: "Rina" } })).status, 200);
});

test("quote follows the tariff and rejects bad input", async () => {
  assert.deepEqual((await post("/api/fj/quote", rider, { pickup: A, dropoff: B })).body, { distance_km: 11.6, fare: 33000 });
  assert.deepEqual((await post("/api/fj/quote", rider, { pickup: A, dropoff: { lat: -6.21, lon: 106.82 } })).body, { distance_km: 1.4, fare: 13000 });
  assert.equal((await post("/api/fj/quote", rider, { pickup: A, dropoff: { lat: -6.201, lon: 106.82 } })).status, 400); // too close
  assert.equal((await post("/api/fj/quote", rider, { pickup: A, dropoff: { lat: -33.87, lon: 151.21 } })).status, 400); // Sydney
  assert.equal((await post("/api/fj/quote", rider, { pickup: A })).status, 400);
  assert.equal((await post("/api/fj/quote", null, { pickup: A, dropoff: B })).status, 401);
});

test("rider requests a ride; client-sent fare, status and driver are ignored", async () => {
  const r = await post("/api/fj/trips", rider, { pickup: A, dropoff: B, fare: 1, status: "completed", driver: d1.id });
  assert.equal(r.status, 200, JSON.stringify(r.body));
  assert.equal(r.body.fare, 33000);
  assert.equal(r.body.status, "requested");
  assert.equal(r.body.driver, "");
  tripId = r.body.id;
  assert.equal((await post("/api/fj/trips", rider, { pickup: A, dropoff: B })).status, 400); // one active trip
  const direct = await post("/api/collections/trips/records", rider, { rider: rider.id, status: "requested", pickup: A, dropoff: B, distance_km: 1, fare: 1 });
  assert.equal(direct.status, 403);
});

test("only verified drivers nearby see open requests, without rider contact", async () => {
  assert.equal((await api("/api/collections/trips/records", { as: rider2 })).body.totalItems, 0);
  const near = (lon, lat) => encodeURIComponent(`status = 'requested' && geoDistance(pickup.lon, pickup.lat, ${lon}, ${lat}) < 10`);
  const list = (await api(`/api/collections/trips/records?filter=${near(106.83, -6.21)}`, { as: d1 })).body;
  assert.equal(list.totalItems, 1);
  assert.equal(list.items[0].rider_phone, "");
  assert.equal((await api(`/api/collections/trips/records?filter=${near(112.75, -7.25)}`, { as: d1 })).body.totalItems, 0); // Surabaya
});

test("non-drivers cannot accept; exactly one of two racing drivers wins", async () => {
  assert.equal((await post(`/api/fj/trips/${tripId}/accept`, rider2)).status, 403);
  assert.equal((await post(`/api/fj/trips/${tripId}/accept`, rider)).status, 403);
  const [r1, r2] = await Promise.all([post(`/api/fj/trips/${tripId}/accept`, d1), post(`/api/fj/trips/${tripId}/accept`, d2)]);
  assert.deepEqual([r1.status, r2.status].sort(), [200, 400]);
  [winner, loser] = r1.status === 200 ? [d1, d2] : [d2, d1];
  const t = (r1.status === 200 ? r1 : r2).body;
  assert.equal(t.driver, winner.id);
  assert.equal(t.status, "accepted");
  assert.equal(t.rider_phone, "081234567890");
});

test("a matched trip is private to its rider and driver", async () => {
  assert.equal((await api(`/api/collections/trips/records/${tripId}`, { as: loser })).status, 404);
  const seen = (await api(`/api/collections/trips/records/${tripId}`, { as: rider })).body;
  assert.equal(seen.driver_vehicle, "Honda Beat B 1234 XYZ");
  assert.equal(seen.driver_phone, "081234567890");
});

test("the state machine is enforced", async () => {
  assert.equal((await post(`/api/fj/trips/${tripId}/complete`, winner)).status, 400); // must arrive and start first
  assert.equal((await post(`/api/fj/trips/${tripId}/arrive`, rider)).status, 403);
  assert.equal((await post(`/api/fj/trips/${tripId}/cancel`, loser)).status, 403);
  assert.equal((await post(`/api/fj/trips/${tripId}/fly`, winner)).status, 404);
  const other = await post("/api/fj/trips", rider2, { pickup: A, dropoff: B });
  assert.equal((await post(`/api/fj/trips/${other.body.id}/accept`, winner)).status, 400); // busy driver
  assert.equal((await post(`/api/fj/trips/${other.body.id}/cancel`, rider2)).body.status, "cancelled");
});

test("release puts the request back in the pool and wipes contact details", async () => {
  const r = await post(`/api/fj/trips/${tripId}/release`, winner);
  assert.equal(r.body.status, "requested");
  assert.equal(r.body.driver, "");
  assert.equal(r.body.rider_phone, "");
  assert.equal((await post(`/api/fj/trips/${tripId}/accept`, winner)).status, 200);
});

test("driver shares location, then completes the trip", async () => {
  assert.equal((await post(`/api/fj/trips/${tripId}/location`, winner, { lat: -6.21, lon: 106.83 })).status, 200);
  assert.equal((await post(`/api/fj/trips/${tripId}/location`, rider, { lat: -6.21, lon: 106.83 })).status, 403);
  assert.deepEqual((await api(`/api/collections/trips/records/${tripId}`, { as: rider })).body.driver_location, { lat: -6.21, lon: 106.83 });
  for (const a of ["arrive", "start"]) assert.equal((await post(`/api/fj/trips/${tripId}/${a}`, winner)).status, 200);
  assert.equal((await post(`/api/fj/trips/${tripId}/cancel`, rider)).status, 400); // too late to cancel
  assert.equal((await post(`/api/fj/trips/${tripId}/complete`, winner)).body.status, "completed");
  assert.equal((await post("/api/fj/trips", rider, { pickup: A, dropoff: B })).status, 200); // free to ride again
});

test("logins are rate limited per client IP, taken from Cloudflare's header", async () => {
  const login = (ip) => api("/api/collections/users/auth-with-password", {
    method: "POST", ip, body: { identity: "rider@test.local", password: "password-123" },
  }).then((r) => r.status);
  const same = [];
  for (let i = 0; i < 3; i++) same.push(await login("10.9.9.9"));
  assert.deepEqual(same, [200, 200, 429]);
  assert.equal(await login("10.9.9.8"), 200);
});

test("the web app gets a CSP and is rechecked on every load; the API doesn't get the CSP", async () => {
  const web = (await fetch(base + "/")).headers;
  assert.match(web.get("content-security-policy") ?? "", /^default-src 'self';.*frame-ancestors 'none'$/);
  assert.equal(web.get("cache-control"), "no-cache");
  assert.equal((await fetch(base + "/api/health")).headers.get("content-security-policy"), null);
});
