// The Android app's own part on an emulator with root (an AOSP image), against the test site: the service that keeps a
// driver online, started with a real driver's key while the page's process is killed, as Android does when memory is
// short. The server must still hear the phone move, and orders, chat and cancellations must ring. The page itself isn't
// driven: Android's web view crashes on an emulator without hardware acceleration. Install a debug build with
// `adb install -g` first (README, "Android app"). Deletes its accounts and trips.
// Run through run.sh. Env: ADB (the adb command, e.g. "adb -s emulator-5580").
import { createRequire } from "node:module";
import { execFileSync } from "node:child_process";
import { randomBytes } from "node:crypto";

const { createClient } = createRequire(import.meta.url)("@supabase/supabase-js");
const SITE = "https://staging.freejek.org", SCHEMA = "staging", APP = "org.freejek.app";
const [ADB, ...SERIAL] = (process.env.ADB ?? "adb").split(" ");
const adb = (...a) => execFileSync(ADB, [...SERIAL, ...a], { encoding: "utf8", maxBuffer: 1 << 26, timeout: 120000 });
const sql = (s) => {
  const out = execFileSync(process.env.FJ_SQL, [], { input: s, encoding: "utf8" });
  if (out.includes("\nERR ") || out.startsWith("ERR ")) throw new Error(out.slice(0, 300));
  return out.split("\n").filter((l) => l.startsWith("   [")).map((l) => l.trim());
};
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
async function until(what, s, ok) {
  const t0 = Date.now();
  for (;;) {
    const v = await ok();
    if (v) return console.log(`PASS ${what} (${Math.round((Date.now() - t0) / 1000)} s)`), v;
    if (Date.now() - t0 > s * 1000) throw new Error(`${what}: not within ${s} s`);
    await sleep(1000);
  }
}
const notified = (text) => adb("shell", "dumpsys", "notification", "--noredact").split("NotificationRecord(").some((r) => r.includes(APP) && r.includes(text));
const serving = () => adb("shell", "dumpsys", "activity", "services", APP).includes("isForeground=true");
const running = () => { try { return adb("shell", "pidof", APP).trim(); } catch { return ""; } };
const elsewhere = () => adb("shell", "input", "keyevent", "HOME");
const back = () => adb("shell", "am", "start", "-n", `${APP}/.MainActivity`);

const tag = randomBytes(4).toString("hex"), password = randomBytes(12).toString("base64url"), people = [];
async function account(role, name, phone) {
  const sb = createClient(process.env.SUPABASE_URL, process.env.SUPABASE_PUBLISHABLE_KEY, { db: { schema: SCHEMA }, auth: { persistSession: false } });
  const email = `android-${tag}-${role}@freejek.org`;
  const { data, error } = await sb.auth.signUp({ email, password, options: { data: { name, phone, share_phone: true, locale: "id", schema: SCHEMA } } });
  if (error) throw new Error(`sign-up ${role}: ${error.code ?? error.message}`);
  const p = { email, id: data.user.id, token: data.session.access_token };
  people.push(p);
  return p;
}
async function api(p, path, body, method) {
  const form = body instanceof FormData;
  const r = await fetch(`${SITE}/api/fj/${path}`, { method: method ?? (body ? "POST" : "GET"), headers: { Authorization: `Bearer ${p.token}`, ...(body && !form ? { "Content-Type": "application/json" } : {}) }, body: form ? body : body && JSON.stringify(body) });
  const text = await r.text();
  if (r.status >= 300) throw new Error(`${path}: ${r.status} ${text.slice(0, 120)}`);
  return text ? JSON.parse(text) : null;
}

const A = { lat: -6.1754, lon: 106.8272 }, B = { lat: -6.1951, lon: 106.8209 };
try {
  const rider = await account("rider", "Rina Uji", "+6281200000301"), driver = await account("driver", "Dodi Uji", "+6281200000302");
  const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64");
  const form = new FormData();
  for (const [k, v] of Object.entries({ vehicle_type: "bike", vehicle_brand: "Honda", vehicle_model: "Beat", vehicle_color: "Hitam", plate: "B 1234 UJI" })) form.set(k, v);
  for (const k of ["photo", "ktp", "sim", "stnk", "selfie"]) form.set(k, new Blob([png], { type: "image/png" }), `${k}.png`);
  await api(driver, "driver", form);
  sql(`update ${SCHEMA}.drivers set status = 'approved' where user_id = '${driver.id}'`);

  adb("root"); await sleep(3000); adb("wait-for-device");
  adb("shell", "pm", "clear", APP);
  for (const p of ["ACCESS_FINE_LOCATION", "ACCESS_COARSE_LOCATION", "POST_NOTIFICATIONS"]) adb("shell", "pm", "grant", APP, "android.permission." + p);
  adb("emu", "geo", "fix", String(A.lon), String(A.lat));
  await api(driver, "driver/online", { online: true, ...A });
  const { key } = await api(driver, "driver/key", {});
  const serve = (k) => adb("shell", "am", "start-foreground-service", "-n", `${APP}/.DriverService`, "--es", "origin", SITE, "--es", "key", k, "--ez", "watching", "true");
  back(); await sleep(3000); serve(key);
  await until("the service runs in its own process", 30, () => serving() && adb("shell", "ps", "-A").includes(APP + ":driver"));
  elsewhere(); try { adb("shell", "kill", "-9", running()); } catch {}
  await until("the page's process is gone", 20, () => !running());
  await sleep(3000);
  sql(`update ${SCHEMA}.drivers set location_at = now() - interval '1 hour' where user_id = '${driver.id}'`);
  adb("emu", "geo", "fix", String(A.lon + 0.002), String(A.lat));
  await until("without it, the server still hears the phone move", 60, () => sql(`select 1 from ${SCHEMA}.drivers where user_id = '${driver.id}' and location_at > now() - interval '20 seconds' and location::text like '%106.829%'`).length);
  const trip = await api(rider, "trips", { pickup: A, dropoff: B, fare: 99999, pickup_address: "Monas", dropoff_address: "Bundaran HI" });
  await until("an order rings", 14, () => notified("Order baru"));
  const offer = sql(`select id::text from ${SCHEMA}.offers where trip = '${trip.id}' and status = 'pending'`)[0]?.replace(/[^0-9a-f-]/g, "");
  await api(driver, `offers/${offer}/accept`, {});
  await api(rider, `trips/${trip.id}/message`, { text: "Saya di pintu timur" });
  await until("chat arrives", 30, () => notified("Saya di pintu timur"));
  await api(rider, `trips/${trip.id}/cancel`, {});
  await until("so does the rider cancelling", 30, () => notified("Penumpang membatalkan"));
  await until("the order's own notification has ended", 30, () => !notified("Order baru"));
  const service = adb("shell", "pidof", APP + ":driver").trim();
  adb("shell", "kill", "-9", service);
  await until("killed too, the service comes back by itself", 60, () => serving() && !adb("shell", "ps", "-A").includes(` ${service} `));
  adb("emu", "geo", "fix", String(A.lon + 0.004), String(A.lat));
  await until("and the server hears the phone move again", 60, () => sql(`select 1 from ${SCHEMA}.drivers where user_id = '${driver.id}' and location_at > now() - interval '20 seconds' and location::text like '%106.831%'`).length);
  await api(driver, "driver/online", { online: false, ...A });
  await until("the service stops when the driver goes offline elsewhere", 30, () => !serving());
  back(); await sleep(2500); serve("not.a.key"); elsewhere();
  await until("a key that no longer works says so and stops", 40, () => notified("tag=stopped") && !serving());
  console.log("ALL PASSED");
} catch (e) {
  console.log("FAILED:", e.message.split("\n").slice(0, 3).join(" | "));
  process.exitCode = 1;
} finally {
  const ids = people.map((p) => `'${p.id}'`).join(",") || "null";
  sql(`update ${SCHEMA}.trips set status = 'cancelled' where rider in (${ids}) and status not in ('completed', 'cancelled', 'expired')`);
  // Trips first: a driver's account is held for a week after one.
  sql(`delete from ${SCHEMA}.trips where rider in (${ids}) or driver in (${ids})`);
  for (const p of people) await api(p, "account", undefined, "DELETE").catch((e) => (console.log("delete via app failed:", e.message), sql(`delete from auth.users where id = '${p.id}'`)));
  console.log("left over [accounts trips]:", sql(`select (select count(*) from auth.users where id in (${ids})), (select count(*) from ${SCHEMA}.trips where rider in (${ids}) or driver in (${ids}))`)[0]);
  process.exit();
}
