// End-to-end check of the test site, staging.freejek.org: a rider and a driver through three rides, on the test site's
// own tables (the "staging" schema of the live Supabase project). Never point it at the live site: the live server's
// sweeps would meet test rows, and real riders could get test offers. Prints PASS/FAIL lines only (no emails, keys
// or tokens). Run through run.sh.
import { createRequire } from "node:module";
import { execFileSync } from "node:child_process";
import { randomBytes } from "node:crypto";

const require = createRequire(import.meta.url);
const { createClient } = require("@supabase/supabase-js");

const SB = process.env.SUPABASE_URL;
const KEY = process.env.SUPABASE_PUBLISHABLE_KEY;
const API = "https://staging.freejek.org";
const SCHEMA = "staging";
const SERVICE = process.argv[2] ?? "bike"; // or "car"
const SQL = process.env.FJ_SQL; // server/cmd/sql, built by run.sh
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

let failed = 0;
function ok(name, cond, extra = "") {
  console.log(`${cond ? "PASS" : "FAIL"} ${name}${extra ? ` (${extra})` : ""}`);
  if (!cond) failed++;
  return cond;
}
// It prints rows as "   [a b]", then "ok  <sql> (TAG n)" or "ERR <sql>: <error>", and exits 0 either way.
function sql(s) {
  const out = execFileSync(SQL, [], { input: s, encoding: "utf8" });
  const err = out.split("\n").find((l) => l.startsWith("ERR "));
  if (err) throw new Error(err.slice(0, 300));
  return { rows: out.split("\n").filter((l) => l.startsWith("   [")).map((l) => l.trim()), tag: out.match(/\(([A-Z]+ \d+)\)\s*$/)?.[1] };
}

async function call(sb, path, body, method) {
  const headers = {};
  const token = sb && (await sb.auth.getSession()).data.session?.access_token;
  if (token) headers.Authorization = `Bearer ${token}`;
  let payload;
  if (body instanceof FormData) payload = body;
  else if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    payload = JSON.stringify(body);
  }
  const res = await fetch(`${API}/api/fj/${path}`, { method: method ?? (body === undefined ? "GET" : "POST"), headers, body: payload });
  const text = await res.text();
  let json = null;
  try {
    json = text ? JSON.parse(text) : null;
  } catch {}
  return { status: res.status, json };
}
const brief = (r) => `${r.status}${r.json?.code ? " " + r.json.code : ""}`;

// The app's watch(): inserts and updates on one table with one filter; next() waits for a matching row.
function watch(sb, table, filter) {
  const seen = [];
  let waiters = [];
  const push = (row, ev) => {
    seen.push({ row, ev });
    waiters = waiters.filter((w) => !w(row, ev));
  };
  const ch = sb
    .channel(`${table}:${filter}:${Math.random()}`, { config: { postgres_changes_options: { wait: true } } })
    .on("postgres_changes", { event: "INSERT", schema: SCHEMA, table, filter }, (p) => push(p.new, "INSERT"))
    .on("postgres_changes", { event: "UPDATE", schema: SCHEMA, table, filter }, (p) => push(p.new, "UPDATE"));
  const t0 = Date.now();
  let subscribedAt = 0;
  // Realtime confirms the join at once, and the change feed for postgres_changes later, with this system message.
  ch.on("system", {}, (p) => console.log(`DIAG ${table}: subscribed +${subscribedAt - t0}ms, then system ${JSON.stringify(p)} +${Date.now() - t0}ms`));
  const ready = new Promise((res, rej) =>
    ch.subscribe((s, err) =>
      s === "SUBSCRIBED" ? ((subscribedAt = Date.now()), res()) : (s === "CHANNEL_ERROR" || s === "TIMED_OUT") && rej(new Error(`${table}: ${s} ${err?.message ?? ""}`)),
    ),
  );
  const next = (pred, ms = 20000) =>
    new Promise((res) => {
      const hit = seen.find((e) => pred(e.row, e.ev));
      if (hit) return res(hit.row);
      const t = setTimeout(() => res(null), ms);
      waiters.push((row, ev) => (pred(row, ev) ? (clearTimeout(t), res(row), true) : false));
    });
  return { ready, next, stop: () => sb.removeChannel(ch) };
}

const tag = randomBytes(4).toString("hex");
const password = randomBytes(12).toString("base64url");
const client = () => createClient(SB, KEY, { db: { schema: SCHEMA }, auth: { persistSession: false, autoRefreshToken: false } });
async function signUp(name, phone) {
  const sb = client();
  const { data, error } = await sb.auth.signUp({
    email: `smoke-${tag}-${name.toLowerCase()}@freejek.org`,
    password,
    options: { data: { name, phone, share_phone: true, locale: "id", schema: SCHEMA } },
  });
  if (error) throw new Error(`sign-up ${name}: ${error.code ?? error.message}`);
  if (!uuid.test(data.user?.id ?? "")) throw new Error(`sign-up ${name}: no user id`);
  const p = { name, sb, id: data.user.id, session: data.session, email: `smoke-${tag}-${name.toLowerCase()}@freejek.org` };
  people.push(p);
  return p;
}

const pickup = { lat: -6.1754, lon: 106.8272 }; // Monas
const dropoff = { lat: -6.1951, lon: 106.8217 }; // Grand Indonesia
const trips = [];
const reports = []; // reports outlive their sender's account, so the cleanup deletes them by id
let A, B;
const channels = [];
const people = []; // every test account, deleted at the end however the run went

try {
  // Public routes
  ok("health is 204", (await fetch(`${API}/api/health`)).status === 204);
  const cfg = await call(null, "config");
  ok("config", cfg.status === 200 && "offer_seconds" in (cfg.json ?? {}), brief(cfg));
  const stats0 = await call(null, "stats");
  ok("stats", stats0.status === 200, JSON.stringify(stats0.json));
  const quote = await call(null, "quote", { pickup, dropoff });
  const ride = quote.json?.options?.find((o) => o.service === SERVICE);
  ok("quote", quote.status === 200 && ride?.fare > 0, `${brief(quote)} ${SERVICE} ${ride?.fare}`);
  ok("old PocketBase API is gone", (await fetch(`${API}/api/collections/users/records`)).status === 404);

  // Accounts
  A = await signUp("Rider", "+6281200000101");
  B = await signUp("Driver", "+6281200000102");
  ok("sign-up signs in at once", !!A.session && !!B.session);
  ok("live profile made too, as for every account (shared auth.users)", sql(`select 1 from public.users where id = '${A.id}'`).rows.length === 1);
  const ua = await A.sb.from("users").select("id,name,phone,share_phone,locale,staff").single();
  ok("users row filled from sign-up data", ua.data?.name === "Rider" && ua.data?.phone === "+6281200000101" && ua.data?.locale === "id" && ua.data?.staff === false, ua.error?.message);
  ok("B can't read A's users row", ((await B.sb.from("users").select("id").eq("id", A.id)).data ?? []).length === 0);
  let u = await A.sb.from("users").update({ name: "Rider Dua", emergency_phone: "+6281200000109" }).eq("id", A.id).select("name").single();
  ok("own profile update", u.data?.name === "Rider Dua", u.error?.message);
  u = await A.sb.from("users").update({ staff: true }).eq("id", A.id);
  ok("staff flag not writable", !!u.error, u.error?.code);
  const bad = await A.sb.from("users").update({ phone: "12345" }).eq("id", A.id);
  ok("bad phone refused", !!bad.error, bad.error?.code);
  const wrong = await client().auth.signInWithPassword({ email: A.email, password: password + "x" });
  ok("wrong password gives invalid_credentials", wrong.error?.code === "invalid_credentials", wrong.error?.code);

  // Saved places
  const pl = await A.sb.from("places").insert({ kind: "home", name: "", address: "Monas", location: pickup }).select().single();
  ok("place insert fills user_id", pl.data?.user_id === A.id, pl.error?.message);
  ok("B can't see A's place", ((await B.sb.from("places").select("id").eq("id", pl.data?.id)).data ?? []).length === 0);
  const pd = await A.sb.from("places").delete().eq("id", pl.data?.id).select("id");
  ok("place delete", pd.data?.length === 1, pd.error?.message);
  const ti = await A.sb.from("trips").insert({ rider: A.id, status: "completed", fare: 1 });
  ok("trips not writable from the app", !!ti.error, ti.error?.code);

  // Driver sign-up with files
  const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64");
  const form = new FormData();
  for (const [k, v] of Object.entries({ vehicle_type: SERVICE, vehicle_brand: "Honda", vehicle_model: "Beat", vehicle_color: "Hitam", plate: "B 1234 XYZ" })) form.set(k, v);
  for (const k of ["photo", "qris", "ktp", "sim", "stnk", "selfie"]) form.set(k, new Blob([png], { type: "image/png" }), `${k}.png`);
  const dr = await call(B.sb, "driver", form);
  ok("driver sign-up with six files", dr.status === 200 && dr.json?.status === "pending", brief(dr));
  const d1 = await B.sb.from("drivers").select().single();
  ok("driver row readable by its owner", d1.data?.user_id === B.id, d1.error?.message);
  ok("A sees no drivers rows", ((await A.sb.from("drivers").select("id")).data ?? []).length === 0);
  let w = await B.sb.from("drivers").update({ wake: true }).eq("id", d1.data?.id).select("wake").single();
  ok("wake writable", w.data?.wake === true, w.error?.message);
  w = await B.sb.from("drivers").update({ status: "approved" }).eq("id", d1.data?.id);
  ok("status not writable", !!w.error, w.error?.code);
  const photoUrl = d1.data?.photo ? B.sb.storage.from("photos").getPublicUrl(d1.data.photo).data.publicUrl : "";
  ok("public photo served", !!photoUrl && (await fetch(photoUrl)).status === 200);
  const ktpUrl = `${SB}/storage/v1/object/public/docs/${d1.data?.ktp}`;
  ok("KTP not public", !!d1.data?.ktp && (await fetch(ktpUrl)).status >= 400);
  const offline = await call(B.sb, "driver/online", { online: true, lat: pickup.lat, lon: pickup.lon });
  ok("a pending driver can't go online", offline.status === 403, brief(offline));

  // Staff approval, done in SQL here
  ok("files in the test site's folder", d1.data?.photo?.startsWith(`${SCHEMA}/${B.id}/`) && d1.data?.ktp?.startsWith(`${SCHEMA}/${B.id}/`), d1.data?.photo?.split("/")[0]);
  ok("approved in SQL", sql(`update ${SCHEMA}.drivers set status = 'approved' where user_id = '${B.id}'`).tag === "UPDATE 1");
  const on = await call(B.sb, "driver/online", { online: true, lat: pickup.lat + 0.001, lon: pickup.lon });
  ok("approved driver goes online", on.status === 200, brief(on));

  // Ride 1: offer, accept, chat, arrive, start, complete, rate
  const offersB = watch(B.sb, "offers", `driver=eq.${B.id}`);
  channels.push(offersB);
  await offersB.ready;
  const t1 = await call(A.sb, "trips", { pickup, dropoff, pickup_address: "Monas", dropoff_address: "Grand Indonesia", payment: "cash", service: SERVICE, fare: ride?.fare });
  if (uuid.test(t1.json?.id ?? "")) trips.push(t1.json.id);
  ok("trip created", t1.status === 200 && t1.json?.status === "requested", brief(t1));
  const tripA = watch(A.sb, "trips", `id=eq.${t1.json?.id}`);
  channels.push(tripA);
  await tripA.ready;
  const offer = await offersB.next((o, ev) => ev === "INSERT" && o.trip === t1.json?.id && o.status === "pending");
  ok("offer reaches the driver live", !!offer);
  if (!offer)
    for (const s of [
      `select status, created::text, expires_at::text, clock_timestamp()::text from ${SCHEMA}.offers where trip = '${t1.json?.id}'`,
      `select status, created::text from ${SCHEMA}.trips where id = '${t1.json?.id}'`,
      `select status, online, location_at::text from ${SCHEMA}.drivers where user_id = '${B.id}'`,
    ])
      console.log("DIAG", s.slice(0, 30), JSON.stringify(sql(s).rows));
  ok("driver reads the pending offer", ((await B.sb.from("offers").select("id").eq("status", "pending").eq("driver", B.id)).data ?? []).length === 1);
  ok("rider can't read offers", ((await A.sb.from("offers").select("id")).data ?? []).length === 0);
  const acc = await call(B.sb, `offers/${offer?.id}/accept`, {});
  ok("offer accepted", acc.status === 200, brief(acc));
  const accepted = await tripA.next((t) => t.status === "accepted");
  ok("rider sees the acceptance live", accepted?.driver === B.id, accepted?.status);
  ok("trip's driver photo is a served URL", !!accepted?.driver_photo && (await fetch(accepted.driver_photo)).status === 200);
  ok("trip's QRIS is a served URL", !!accepted?.driver_qris && (await fetch(accepted.driver_qris)).status === 200);
  if (accepted?.share_token) ok("share link", (await call(null, `share/${accepted.share_token}`)).status === 200);
  else ok("share token set", false);

  const msgsB = watch(B.sb, "messages", `trip=eq.${t1.json?.id}`);
  channels.push(msgsB);
  await msgsB.ready;
  const m = await call(A.sb, `trips/${t1.json?.id}/message`, { text: "Halo, saya di gerbang." });
  ok("message sent", m.status === 200 && m.json?.sender === A.id, brief(m));
  ok("driver gets the message live", !!(await msgsB.next((x, ev) => ev === "INSERT" && x.text === "Halo, saya di gerbang.")));
  const list = await B.sb.from("messages").select().eq("trip", t1.json?.id).order("created");
  ok("driver reads the chat", list.data?.length === 1, list.error?.message);
  const stranger = await signUp("Stranger", "+6281200000103");
  ok("a stranger can't read the trip", ((await stranger.sb.from("trips").select("id").eq("id", t1.json?.id)).data ?? []).length === 0);
  ok("a stranger can't read the chat", ((await stranger.sb.from("messages").select("id").eq("trip", t1.json?.id)).data ?? []).length === 0);
  const sm = await call(stranger.sb, `trips/${t1.json?.id}/message`, { text: "hi" });
  ok("a stranger can't send to the chat", sm.status >= 400, brief(sm));
  stranger.deleted = (await call(stranger.sb, "account", undefined, "DELETE")).status === 204;
  ok("stranger account deleted", stranger.deleted);

  for (const a of ["arrive", "start", "complete"]) {
    const x = await call(B.sb, `trips/${t1.json?.id}/${a}`, {});
    ok(`driver: ${a}`, x.status === 200, brief(x));
  }
  const done = await tripA.next((t) => t.status === "completed");
  ok("rider sees completion live", !!done?.completed_at, done?.status);
  const rt = await call(A.sb, `trips/${t1.json?.id}/rate`, { good: true, tags: [], comment: "Mantap", favorite: true });
  ok("rating saved", rt.status < 300, brief(rt));
  ok("own rating readable", !!(await A.sb.from("ratings").select("id").eq("trip", t1.json?.id).limit(1).maybeSingle()).data);
  const fav = await A.sb.from("favorites").select().eq("user_id", A.id);
  ok("favorite saved with a photo URL", fav.data?.length === 1 && fav.data[0].driver_photo.startsWith("http"), fav.error?.message);
  const hist = await A.sb
    .from("trips")
    .select("id,status")
    .or(`rider.eq.${A.id},driver.eq.${A.id}`)
    .in("status", ["completed", "cancelled", "expired"])
    .order("created", { ascending: false })
    .range(0, 19);
  ok("rider history", hist.data?.length === 1, hist.error?.message);
  const day = new Date();
  day.setHours(0, 0, 0, 0);
  const earned = await B.sb.from("trips").select("fare").eq("driver", B.id).eq("status", "completed").gte("completed_at", day.toISOString());
  ok("driver's earnings today", earned.data?.length === 1 && earned.data[0].fare === t1.json?.fare, earned.error?.message);
  const rep = await call(A.sb, "reports", { kind: "lost_item", text: "Helm tertinggal (smoke test)", trip: t1.json?.id });
  if (uuid.test(rep.json?.id ?? "")) reports.push(rep.json.id);
  ok("report sent", rep.status === 200 && rep.json?.user_id === A.id, brief(rep));
  ok("own report readable", ((await A.sb.from("reports").select("id").eq("user_id", A.id)).data ?? []).length === 1);
  ok("driver can't read the rider's report", ((await B.sb.from("reports").select("id")).data ?? []).length === 0);

  // Ride 2: the driver declines, the rider cancels
  const t2 = await call(A.sb, "trips", { pickup, dropoff, payment: "cash", service: SERVICE, fare: ride?.fare });
  if (uuid.test(t2.json?.id ?? "")) trips.push(t2.json.id);
  ok("second trip created", t2.status === 200, brief(t2));
  const t2w = watch(A.sb, "trips", `id=eq.${t2.json?.id}`);
  channels.push(t2w);
  await t2w.ready;
  const o2 = await offersB.next((o) => o.trip === t2.json?.id && o.status === "pending");
  ok("second offer arrives", !!o2);
  const dec = await call(B.sb, `offers/${o2?.id}/decline`, {});
  ok("offer declined", dec.status < 300, brief(dec));
  ok("decline arrives live", !!(await offersB.next((o, ev) => ev === "UPDATE" && o.id === o2?.id && o.status !== "pending")));
  const cancel = await call(A.sb, `trips/${t2.json?.id}/cancel`, { reason: "smoke test" });
  ok("rider cancels", cancel.status === 200, brief(cancel));
  ok("cancel arrives live", !!(await t2w.next((t) => t.status === "cancelled")));

  // Ride 3: booked ahead with the driver who is now a favorite; it becomes a trip when they set out
  const at = new Date(Date.now() + (7 * 60 + 80) * 60000).toISOString().slice(0, 16); // in 80 minutes, by Jakarta's clock
  const bookedA = watch(A.sb, "bookings", `rider=eq.${A.id}`);
  const bookedB = watch(B.sb, "bookings", `driver=eq.${B.id}`);
  channels.push(bookedA, bookedB);
  await Promise.all([bookedA.ready, bookedB.ready]);
  const bk = await call(A.sb, "bookings", { pickup, dropoff, pickup_address: "Monas", dropoff_address: "Grand Indonesia", payment: "cash", service: SERVICE, fare: ride?.fare, driver: B.id, at });
  ok("booking asked", bk.status === 200 && bk.json?.status === "asked" && bk.json?.utc_offset === 7, brief(bk));
  ok("booking reaches the driver live", !!(await bookedB.next((b, ev) => ev === "INSERT" && b.id === bk.json?.id)));
  ok("bookings not writable from the app", !!(await A.sb.from("bookings").update({ fare: 1 }).eq("id", bk.json?.id)).error);
  ok("an account with an open booking stays", (await call(A.sb, "account", undefined, "DELETE")).json?.code === "open_booking");
  const yes = await call(B.sb, `bookings/${bk.json?.id}/accept`, {});
  ok("driver says yes", yes.status === 200 && yes.json?.status === "accepted", brief(yes));
  ok("rider sees the yes live, with the driver's number", (await bookedA.next((b) => b.status === "accepted"))?.driver_phone === "+6281200000102");
  const left = await call(B.sb, `bookings/${bk.json?.id}/depart`, {});
  if (uuid.test(left.json?.id ?? "")) trips.push(left.json.id);
  ok("driver sets out: a trip that is theirs", left.status === 200 && left.json?.status === "accepted" && left.json?.driver === B.id && !!left.json?.pickup_at, brief(left));
  ok("rider reads that trip", ((await A.sb.from("trips").select("id").eq("id", left.json?.id)).data ?? []).length === 1);
  ok("the numbers are gone from the booking", (await bookedA.next((b) => b.status === "departed"))?.driver_phone === "");
  const arrived = await call(B.sb, `trips/${left.json?.id}/arrive`, {});
  ok("driver arrives early", arrived.status === 200, brief(arrived));
  const noShow = await call(B.sb, `trips/${left.json?.id}/cancel`, { reason: "smoke test" });
  ok("no no-show before the agreed time", noShow.status === 409, brief(noShow));
  const off = await call(A.sb, `trips/${left.json?.id}/cancel`, { reason: "smoke test" });
  ok("rider cancels the booked ride", off.status === 200, brief(off));

  const stats1 = await call(null, "stats");
  // The driver never left the pickup, so the ride above completed but doesn't count.
  ok("a ride that never moved isn't counted", sql(`select 1 from ${SCHEMA}.trips where id = '${t1.json?.id}' and not counted`).rows.length === 1);
  ok("nor in the stats", stats1.status === 200 && stats1.json?.trips === stats0.json?.trips, JSON.stringify(stats1.json));
  ok("a driver who just drove can't delete the account yet", (await call(B.sb, "account", undefined, "DELETE")).json?.code === "recent_trip");
  ok("driver goes offline", (await call(B.sb, "driver/online", { online: false, lat: pickup.lat, lon: pickup.lon })).status === 200);
  ok("no live driver or trip rows for test accounts", sql(`select (select count(*) from public.drivers where user_id in ('${A.id}','${B.id}')) + (select count(*) from public.trips where rider in ('${A.id}','${B.id}'))`).rows[0] === "[0]");
} catch (e) {
  ok("no exception", false, e.message);
} finally {
  const step = async (name, fn) => {
    try {
      await fn();
    } catch (e) {
      ok(name, false, e.message);
    }
  };
  for (const c of channels) await step("stop live updates", () => c.stop());
  // First, as a driver's account is held for a week after a trip.
  if (trips.length) await step("delete trips", () => console.log("cleanup:", sql(`delete from ${SCHEMA}.trips where id in (${trips.map((t) => `'${t}'`).join(",")})`).tag));
  // An open booking holds an account too.
  if (people.length) await step("delete bookings", () => sql(`delete from ${SCHEMA}.bookings where rider in (${people.map((p) => `'${p.id}'`).join(",")})`));
  // Accounts go through the app's own route, which also removes a driver's files; SQL is the fallback.
  for (const p of people.filter((p) => !p.deleted))
    await step(`delete account ${p.name}`, async () => {
      const r = await call(p.sb, "account", undefined, "DELETE");
      if (!ok(`delete account ${p.name}`, r.status === 204, brief(r))) sql(`delete from auth.users where id = '${p.id}'`);
    });
  if (A) await step("deleted account", async () => ok("deleted account can't sign in", !!(await client().auth.signInWithPassword({ email: A.email, password })).error));
  if (reports.length) await step("delete reports", () => sql(`delete from ${SCHEMA}.reports where id in (${reports.map((r) => `'${r}'`).join(",")})`));
  // Only this run's rows: the test site keeps others' (testers' accounts, the walk-through's).
  const list = (xs) => xs.map((x) => `'${x}'`).join(",") || "null";
  const ids = list(people.map((p) => p.id));
  await step("left over", () => {
    const left = sql(`select (select count(*) from auth.users where email like 'smoke-${tag}-%') users, (select count(*) from ${SCHEMA}.users where id in (${ids})) profiles, (select count(*) from public.users where id in (${ids})) live_profiles, (select count(*) from ${SCHEMA}.trips where id in (${list(trips)})) trips, (select count(*) from ${SCHEMA}.reports where id in (${list(reports)})) reports, (select count(*) from storage.objects where (storage.foldername(name))[2] in (${ids})) files`).rows[0];
    ok("nothing left over [users profiles live_profiles trips reports files]", left === "[0 0 0 0 0 0]", left);
  });
  console.log(failed ? `${failed} FAILED` : "ALL PASSED");
  process.exit(failed ? 1 : 0);
}
