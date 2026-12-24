// The Android app on an emulator or a phone with USB debugging, against the test site: a driver goes online, opens
// another app, and must still be followed, hear of an order, and hear when the rider cancels. Needs the debug build
// of the test site (README, "Android app"), installed with `adb install -g`. Deletes its accounts and trips.
// Run through run.sh. Env: ADB (the adb command, e.g. "adb -s emulator-5580").
import { createRequire } from "node:module";
import { execFileSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import { writeFileSync } from "node:fs";

const { chromium } = createRequire(import.meta.url)("playwright");
const { createClient } = createRequire(import.meta.url)("@supabase/supabase-js");
const SITE = "https://staging.freejek.org", SCHEMA = "staging", DIR = process.env.OUT + "/", APP = "org.freejek.app", PORT = 9455;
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
const shot = (name) => writeFileSync(`${DIR}${name}.png`, execFileSync(ADB, [...SERIAL, "exec-out", "screencap", "-p"], { maxBuffer: 1 << 26 }));
const notified = (text) => adb("shell", "dumpsys", "notification", "--noredact").split("NotificationRecord(").some((r) => r.includes(APP) && r.includes(text));
const serving = () => adb("shell", "dumpsys", "activity", "services", APP).includes("isForeground=true");
const elsewhere = () => adb("shell", "am", "start", "-a", "android.settings.SETTINGS");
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
let browser;
try {
  const rider = await account("rider", "Rina Uji", "+6281200000301"), driver = await account("driver", "Dodi Uji", "+6281200000302");
  const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64");
  const form = new FormData();
  for (const [k, v] of Object.entries({ vehicle_type: "bike", vehicle_brand: "Honda", vehicle_model: "Beat", vehicle_color: "Hitam", plate: "B 1234 UJI" })) form.set(k, v);
  for (const k of ["photo", "ktp", "sim", "stnk", "selfie"]) form.set(k, new Blob([png], { type: "image/png" }), `${k}.png`);
  await api(driver, "driver", form);
  sql(`update ${SCHEMA}.drivers set status = 'approved' where user_id = '${driver.id}'`);

  adb("shell", "pm", "clear", APP);
  for (const p of ["ACCESS_FINE_LOCATION", "ACCESS_COARSE_LOCATION", "POST_NOTIFICATIONS"]) adb("shell", "pm", "grant", APP, "android.permission." + p);
  adb("emu", "geo", "fix", String(A.lon), String(A.lat));
  back();
  const pid = await until("the app starts", 120, () => { try { return adb("shell", "pidof", APP).trim(); } catch { return ""; } });
  await until("its page can be driven", 180, async () => {
    try {
      adb("forward", `tcp:${PORT}`, `localabstract:webview_devtools_remote_${pid}`);
      browser = await chromium.connectOverCDP(`http://127.0.0.1:${PORT}`, { timeout: 20000 });
      return browser.contexts()[0]?.pages().length;
    } catch { return false; }
  });
  const page = browser.contexts()[0].pages()[0];
  page.setDefaultTimeout(90000);
  page.on("console", (m) => m.type() === "error" && console.log("  console:", m.text().slice(0, 200)));
  await page.getByRole("button").first().waitFor();
  shot("a1-start");
  console.log("  page:", page.url(), "| bridge:", await page.evaluate(() => typeof window.FreejekAndroid), "|", (await page.evaluate(() => navigator.userAgent)).match(/Chrome\/\d+/)?.[0]);
  await page.goto(`${SITE}/masuk?next=/driver`);
  await page.getByRole("tab", { name: "Masuk" }).click();
  await page.locator("input[type=email]:visible").fill(driver.email);
  await page.locator("input[type=password]:visible").fill(password);
  await page.locator("form:visible button.primary").click();
  await page.getByRole("button", { name: "Mulai menerima order" }).click();
  await page.getByRole("button", { name: "Berhenti menerima order" }).waitFor();
  await until("the service runs", 30, serving);
  shot("a2-online");

  elsewhere();
  await sleep(3000);
  sql(`update ${SCHEMA}.drivers set location_at = now() - interval '1 hour' where user_id = '${driver.id}'`);
  adb("emu", "geo", "fix", String(A.lon + 0.002), String(A.lat));
  await until("behind another app, the server still hears the phone move", 60, () => sql(`select 1 from ${SCHEMA}.drivers where user_id = '${driver.id}' and location_at > now() - interval '20 seconds' and location::text like '%106.829%'`).length);

  const order = () => api(rider, "trips", { pickup: A, dropoff: B, fare: 99999, pickup_address: "Monas", dropoff_address: "Bundaran HI" });
  let trip = await order();
  await until("an order rings over the other app", 14, () => notified("Order baru"));
  shot("a3-offer");
  back();
  await page.getByRole("button", { name: "Terima order" }).click();
  await page.getByRole("button", { name: "Saya sudah sampai" }).waitFor();
  shot("a4-pickup");
  console.log("PASS back in the app, the order can be taken");

  elsewhere();
  await sleep(7000);
  await api(rider, `trips/${trip.id}/message`, { text: "Saya di pintu timur" });
  await until("chat arrives over the other app", 30, () => notified("Saya di pintu timur"));
  await api(rider, `trips/${trip.id}/cancel`, {});
  await until("so does the rider cancelling", 30, () => notified("Penumpang membatalkan"));
  shot("a5-cancelled");

  back();
  await page.getByRole("button", { name: /Cari order lagi|Tutup|Oke|Kembali/ }).first().click();
  await page.getByRole("button", { name: "Berhenti menerima order" }).click();
  await until("the service stops when the driver does", 30, () => !serving());
  console.log("ALL PASSED");
} catch (e) {
  console.log("FAILED:", e.message.split("\n").slice(0, 3).join(" | "));
  try { shot("a-fail"); } catch {}
  process.exitCode = 1;
} finally {
  await browser?.close().catch(() => {});
  const ids = people.map((p) => `'${p.id}'`).join(",") || "null";
  sql(`update ${SCHEMA}.trips set status = 'cancelled' where rider in (${ids}) and status not in ('completed', 'cancelled', 'expired')`);
  for (const p of people) await api(p, "account", undefined, "DELETE").catch((e) => (console.log("delete via app failed:", e.message), sql(`delete from auth.users where id = '${p.id}'`)));
  sql(`delete from ${SCHEMA}.trips where rider in (${ids}) or driver in (${ids})`);
  console.log("left over [accounts trips]:", sql(`select (select count(*) from auth.users where id in (${ids})), (select count(*) from ${SCHEMA}.trips where rider in (${ids}) or driver in (${ids}))`)[0]);
  process.exit();
}
