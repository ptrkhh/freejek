// Browser walk-through on the test site, staging.freejek.org: throwaway rider and driver accounts, one ride and a refused booking, with
// screenshots of the driver's screens, the rider's and the public shared-trip page (into $OUT). Checks that no
// button sits under the map's attribution and logs browser errors. Deletes its accounts and trips at the end.
// Run through run.sh. Args: themes to shoot, e.g. "light dark". With SERVICE=car the driver has a car.
import { createRequire } from "node:module";
import { execFileSync } from "node:child_process";
import { randomBytes } from "node:crypto";

const { chromium } = createRequire(import.meta.url)("playwright");
const { createClient } = createRequire(import.meta.url)("@supabase/supabase-js");
const SITE = "https://staging.freejek.org", SCHEMA = "staging", DIR = process.env.OUT + "/";
const SQL = process.env.FJ_SQL; // server/cmd/sql, built by run.sh
const sql = (s) => {
  const out = execFileSync(SQL, [], { input: s, encoding: "utf8" });
  if (out.includes("\nERR ") || out.startsWith("ERR ")) throw new Error(out.slice(0, 300));
  return out.split("\n").filter((l) => l.startsWith("   [")).map((l) => l.trim());
};
const tag = randomBytes(4).toString("hex"), password = randomBytes(12).toString("base64url");
const monas = { lat: -6.1754, lon: 106.8272 };
const people = [], trips = [], errors = [];
let dark = false; // no signal: failed requests are expected
const CAR = process.env.SERVICE === "car", order1 = new RegExp(`^Pesan ${CAR ? "Mobil" : "Motor"}`);

async function account(role, name, phone) {
  const sb = createClient(process.env.SUPABASE_URL, process.env.SUPABASE_PUBLISHABLE_KEY, { db: { schema: SCHEMA }, auth: { persistSession: false } });
  const email = `walk-${tag}-${role}@freejek.org`;
  const { data, error } = await sb.auth.signUp({ email, password, options: { data: { name, phone, share_phone: true, locale: "id", schema: SCHEMA } } });
  if (error) throw new Error(`sign-up ${role}: ${error.code ?? error.message}`);
  const p = { role, sb, email, id: data.user.id, token: data.session.access_token };
  people.push(p);
  return p;
}
async function api(p, path, body, method) {
  const headers = p ? { Authorization: `Bearer ${p.token}` } : {};
  if (body && !(body instanceof FormData)) headers["Content-Type"] = "application/json";
  const r = await fetch(`${SITE}/api/fj/${path}`, { method: method ?? (body ? "POST" : "GET"), headers, body: body instanceof FormData ? body : body && JSON.stringify(body) });
  const text = await r.text();
  if (r.status >= 300) throw new Error(`${path}: ${r.status} ${text.slice(0, 120)}`);
  return text ? JSON.parse(text) : null;
}

// Buttons and links under the map's attribution (the bug of 9f5af39).
async function overlaps(page) {
  return page.evaluate(() => {
    const a = document.querySelector(".maplibregl-ctrl-attrib");
    if (!a) return "no map attribution";
    const r = a.getBoundingClientRect();
    const hit = [...document.querySelectorAll("button, a")]
      .filter((b) => !a.contains(b) && !b.contains(a) && b.checkVisibility?.())
      .filter((b) => { const q = b.getBoundingClientRect(); return q.width && q.left < r.right && q.right > r.left && q.top < r.bottom && q.bottom > r.top; })
      .map((b) => (b.getAttribute("aria-label") || b.textContent.trim()).slice(0, 30));
    return hit.length ? "OVERLAP: " + hit.join(", ") : "attribution clear";
  });
}
async function shot(page, name, { map = true } = {}) {
  await page.waitForTimeout(map ? 2500 : 800); // map tiles and transitions
  if (await page.getByText("Maaf, ada yang error").count()) throw new Error(`the app crashed at ${name}`);
  await page.screenshot({ path: `${DIR}${name}.png` });
  console.log(`shot ${name}.png${map ? " — " + (await overlaps(page)) : ""}`);
}

const browser = await chromium.launch({ args: ["--use-angle=swiftshader", "--enable-unsafe-swiftshader"] });
const themes = process.argv.slice(2).length ? process.argv.slice(2) : ["light"];
async function context(where, who) {
  const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, locale: "id-ID", ...(where ? { geolocation: { latitude: where.lat, longitude: where.lon }, permissions: ["geolocation"] } : {}) });
  // "auto", so each() flipping the phone's setting switches the app live, maps and all (the default is light).
  await ctx.addInitScript(() => localStorage.setItem("theme", "auto"));
  const page = await ctx.newPage();
  page.on("pageerror", (e) => errors.push(`${who} pageerror: ${e.message.slice(0, 200)}`));
  page.on("console", (m) => m.type() === "error" && !dark && errors.push(`${who} console: ${m.text().slice(0, 200)} ${m.location().url.split("?")[0]}`));
  return page;
}
async function signIn(page, p) {
  if (!page.url().includes("/masuk")) await page.goto(`${SITE}/masuk`);
  await page.getByRole("tab", { name: "Masuk" }).click();
  await page.locator("input[type=email]:visible").fill(p.email);
  await page.locator("input[type=password]:visible").fill(password);
  await page.locator("form:visible button.primary").click();
  await page.waitForURL((u) => !u.pathname.startsWith("/masuk"), { timeout: 15000 });
}
const each = async (pages, name, opts) => {
  for (const th of themes) {
    for (const pg of pages) await pg.emulateMedia({ colorScheme: th });
    await shot(pages[0], `${name}-${th}`, opts);
  }
};

try {
  const rider = await account("rider", "Rina Uji", "+6281200000201");
  const driver = await account("driver", "Dodi Uji", "+6281200000202");
  const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64");
  const form = new FormData();
  for (const [k, v] of Object.entries({ vehicle_type: CAR ? "car" : "bike", vehicle_brand: "Honda", vehicle_model: "Beat", vehicle_color: "Hitam", plate: "B 1234 UJI" })) form.set(k, v);
  for (const k of ["photo", "qris", "ktp", "sim", "stnk", "selfie"]) form.set(k, new Blob([png], { type: "image/png" }), `${k}.png`);
  await api(driver, "driver", form);
  // Staff find the application in the menu, without the alert, and approve it there.
  const boss = await account("staff", "Sari Tim", "+6281200000203");
  sql(`update ${SCHEMA}.users set staff = true where id = '${boss.id}'`);
  const b = await context(null, "staff");
  await signIn(b, boss);
  await b.goto(SITE);
  await b.getByRole("button", { name: "Menu" }).click();
  await b.getByRole("link", { name: /Tim Freejek/ }).click();
  const application = b.locator("details", { hasText: "Dodi Uji" }).first();
  await application.locator("summary").click();
  await application.locator("img").nth(2).waitFor({ timeout: 15000 });
  if (await application.locator(".docs button").count() !== 5) throw new Error("staff don't see all five documents");
  if (!(await fetch(await application.locator(".docs img").nth(1).getAttribute("src"))).ok) throw new Error("a document's link doesn't open");
  await each([b], "0-staff-review", { map: false });
  await application.getByRole("button", { name: "Setujui" }).click();
  await b.getByText("Disetujui.").waitFor({ timeout: 10000 });
  if (!sql(`select 1 from ${SCHEMA}.drivers where user_id = '${driver.id}' and status = 'approved'`).length) throw new Error("approving at /tim didn't approve");
  await b.context().close();
  console.log("accounts ready, driver approved at /tim");

  const d = await context({ lat: monas.lat + 0.001, lon: monas.lon }, "driver");
  await signIn(d, driver);
  await d.goto(`${SITE}/driver`);
  await d.getByText("Anda sedang offline").waitFor({ timeout: 15000 });
  await each([d], "1-driver-offline");
  await d.getByRole("button", { name: "Mulai menerima order" }).click();
  await d.getByRole("button", { name: "Berhenti menerima order" }).waitFor({ timeout: 15000 });
  await each([d], "2-driver-online");

  // The rider orders the way a driver's regulars do: from the link the driver sent them.
  const [link] = sql(`select code from ${SCHEMA}.drivers where user_id = '${driver.id}'`).map((l) => SITE + "/d/" + l.replace(/[^a-z0-9]/gi, ""));
  const preview = await (await fetch(link)).text();
  if (!preview.includes(`content="Pesan ${CAR ? "taksi" : "ojek"} ke Dodi"`)) throw new Error("the driver's link has no preview");
  const r = await context(monas, "rider");
  await r.goto(link); // signed out: an account is asked for with the order, not before the fare
  await r.getByRole("link", { name: "Pesan ke Dodi" }).click();
  const search = async (page = r) => {
    await page.locator("input:focus").fill("Grand Indonesia");
    await page.getByRole("button", { name: /Grand Indonesia/ }).first().click();
    await page.getByRole("button", { name: order1 }).waitFor({ timeout: 15000 });
  };
  const fromHome = async () => {
    await r.getByRole("button", { name: "Mau ke mana?" }).click();
    await search();
  };
  await search(); // the link goes straight to "where to"
  // Back undoes one step at a time and never leaves Freejek with the order.
  await r.goBack();
  await r.getByRole("textbox", { name: "Tujuan" }).waitFor({ timeout: 5000 });
  await r.goBack();
  await r.getByText("Ditawarkan dulu ke Dodi").waitFor({ timeout: 15000 });
  await each([r], "3a-rider-home");
  await fromHome();
  console.log("Back undoes one step");
  await r.getByRole("button", { name: order1 }).click();
  await r.waitForURL(/\/masuk\?daftar/, { timeout: 10000 });
  await signIn(r, rider);
  await r.getByRole("button", { name: order1 }).waitFor({ timeout: 15000 });
  if (!(await r.getByLabel("Driver langganan").locator("option:checked").innerText()).includes("Dodi")) throw new Error("signing up lost the driver whose link it was");
  console.log("from the driver's link to an order, with the account last");
  if (CAR) {
    await api(rider, "d/" + link.split("/d/")[1], {});
    // Without the link: the app starts on what the driver nearby drives, and picking your regular picks their vehicle.
    // Not at the same address, where the order just begun comes back.
    await r.goto(SITE + "/?rider=1");
    await fromHome();
    const regular = r.getByLabel("Driver langganan");
    await regular.selectOption(driver.id);
    await r.getByRole("button", { name: /^Motor/ }).click();
    await r.getByRole("button", { name: /^Pesan Motor/ }).waitFor({ timeout: 5000 });
    if (await regular.inputValue()) throw new Error("a motorbike order still names the car driver");
    await regular.selectOption(driver.id);
    await r.getByRole("button", { name: order1 }).waitFor({ timeout: 5000 });
    console.log("the car driver's regular gets a car");
  }
  await each([r], "3b-rider-quote");
  await r.getByRole("button", { name: "QRIS driver" }).click(); // cash is e2e.mjs's
  await r.getByRole("button", { name: order1 }).click();
  await d.getByText("Penumpang langganan Anda").waitFor({ timeout: 30000 });
  const { data: trip } = await rider.sb.from("trips").select("id").eq("rider", rider.id).single();
  trips.push(trip.id);
  await d.getByRole("button", { name: "Terima order" }).waitFor({ timeout: 30000 });
  await shot(d, "3-driver-offer-light"); // the offer lasts 15 s: one shot, then accept
  await d.getByRole("button", { name: "Jangan tawarkan penumpang ini lagi" }).click(); // the first tap only asks
  await d.getByRole("button", { name: "Yakin? Ketuk sekali lagi" }).waitFor({ timeout: 3000 });
  await d.getByRole("button", { name: "Terima order" }).click();
  await d.getByRole("button", { name: "Saya sudah sampai" }).waitFor({ timeout: 15000 });
  await each([d], "4-driver-pickup");

  await each([r], "5-rider-accepted");

  const { data: t } = await rider.sb.from("trips").select("share_token").eq("id", trip.id).single();
  const s = await context(null, "share");
  await s.goto(`${SITE}/s/${t.share_token}`);
  await each([s], "6-share-accepted");

  await d.getByRole("button", { name: "Saya sudah sampai" }).click();
  await d.getByRole("button", { name: "Penumpang sudah naik, mulai" }).waitFor({ timeout: 15000 });
  await each([d], "7-driver-arrived");
  await d.getByRole("button", { name: "Penumpang sudah naik, mulai" }).click();
  await d.getByRole("button", { name: "Sampai, selesaikan" }).waitFor({ timeout: 15000 });
  await each([d], "8-driver-ongoing");
  // Both phones lose signal and reload, as when the phone drops a background page: the ride and 112 are still there.
  dark = true;
  for (const [pg, text, who] of [[r, "B 1234 UJI", "rider"], [d, "Sampai, selesaikan", "driver"]]) {
    await (await pg.context().newCDPSession(pg)).send("Network.clearBrowserCache"); // as Safari does after a first visit
    await pg.context().setOffline(true);
    await pg.goto(SITE);
    await pg.getByText(text).first().waitFor({ timeout: 15000 });
    await pg.getByRole("button", { name: "Darurat" }).click();
    await pg.getByRole("button", { name: "Telepon 112" }).waitFor({ timeout: 5000 });
    await pg.getByRole("button", { name: "Tutup" }).click();
    await each([pg], `8b-${who}-no-signal`, { map: false });
  }
  await d.context().setOffline(false);
  await s.reload();
  await each([s], "9-share-ongoing");
  await d.getByRole("button", { name: "Sampai, selesaikan" }).click();
  await shot(d, "10-driver-paid-light", { map: false });
  await d.getByRole("button", { name: "Ya, sudah dibayar" }).click();
  await d.getByRole("button", { name: "Cari order lagi" }).first().waitFor({ timeout: 15000 });
  await each([d], "11-driver-done", { map: false });
  // The rider's phone gets its signal back after the ride has ended.
  await r.context().setOffline(false);
  await r.getByText("Sampai di tujuan").waitFor({ timeout: 30000 });
  dark = false;
  if (await r.evaluate(() => localStorage.getItem("fj.trip-rider"))) throw new Error("the ended trip is still kept on the rider's phone");
  console.log("a reload without signal keeps the ride");
  await each([r], "12-rider-done", { map: false });
  await s.reload();
  await each([s], "13-share-done", { map: false });
  // The same trip as if nobody had taken it: what a rider sees when there are no drivers.
  sql(`update ${SCHEMA}.trips set status = 'expired', driver = null, updated = now() where id = '${trip.id}'`);
  await r.reload();
  await r.getByRole("button", { name: "Tanya Dodi" }).waitFor({ timeout: 15000 });
  await each([r], "14-rider-nobody", { map: false });
  // The alert that a driver is near now brings the same order back; staff see where one was missing.
  await r.goto(SITE + "/?lagi");
  await r.getByRole("button", { name: order1 }).waitFor({ timeout: 15000 });
  // The same regular asked for tomorrow says no: the rider's home screen says so until they have read it.
  await r.getByRole("button", { name: "Nanti", exact: true }).click();
  await r.locator("input[type=time]").fill("06:00");
  await r.getByRole("button", { name: /^Minta dijemput/ }).click();
  await r.getByText("sudah kami kirim").waitFor({ timeout: 15000 });
  await each([r], "14a-rider-asked", { map: false });
  await r.goto(SITE);
  const { data: booking } = await rider.sb.from("bookings").select("id").eq("rider", rider.id).single();
  await api(driver, `bookings/${booking.id}/decline`, {});
  await r.getByText("tidak bisa menjemputmu").click({ timeout: 40000 });
  await r.getByRole("button", { name: "Pilih waktu atau driver lain" }).waitFor({ timeout: 10000 });
  await r.goto(SITE);
  await r.getByText("Mau ke mana?").waitFor({ timeout: 15000 });
  await r.waitForTimeout(3000);
  if (await r.getByText("tidak bisa menjemputmu").count()) throw new Error("a refused booking stays on the home screen after it was read");
  console.log("a refused booking is news on the home screen, once");
  const b2 = await context(null, "staff");
  await signIn(b2, boss);
  await b2.goto(SITE + "/tim");
  await b2.getByText("Penumpang yang tidak dapat driver").waitFor({ timeout: 15000 });
  await each([b2], "14b-staff-unserved", { map: false });
  await b2.context().close();
  // The driver skips the next order, and blocks the rider from the one after.
  await d.getByRole("button", { name: "Cari order lagi" }).first().click();
  const order = async () => {
    const o = await api(rider, "trips", { pickup: monas, dropoff: { lat: monas.lat - 0.02, lon: monas.lon }, fare: 99999, service: CAR ? "car" : "bike" });
    trips.push(o.id);
    return o;
  };
  const skipped = await order();
  await d.getByRole("button", { name: "Lewati" }).click({ timeout: 30000 });
  await d.waitForTimeout(2000);
  if (!sql(`select 1 from ${SCHEMA}.offers where trip = '${skipped.id}' and driver = '${driver.id}' and status = 'declined'`).length) throw new Error("the server didn't hear of the skipped order");
  await api(rider, `trips/${skipped.id}/cancel`, {});
  const again = await order();
  await d.getByRole("button", { name: "Jangan tawarkan penumpang ini lagi" }).click({ timeout: 30000 });
  await d.getByRole("button", { name: "Yakin? Ketuk sekali lagi" }).click();
  await d.getByText("Penumpang ini tidak akan ditawarkan lagi").waitFor({ timeout: 10000 });
  if (!sql(`select 1 from ${SCHEMA}.ratings where trip = '${again.id}' and author = '${driver.id}' and block`).length) throw new Error("the block wasn't saved");
  console.log("blocked from the order");
  // An order alert tapped too late.
  await d.goto(SITE + "/driver#order");
  await d.getByText("Order itu sudah lewat").waitFor({ timeout: 15000 });
  // What came as a push can be read later; the dot is gone once it was.
  await d.goto(SITE + "/driver");
  await d.getByRole("link", { name: "Notifikasi, ada yang baru" }).click({ timeout: 20000 });
  await d.getByText("Anda sudah bisa narik").waitFor({ timeout: 10000 });
  await each([d], "15-driver-notices", { map: false });
  await d.goto(SITE + "/driver");
  await d.getByRole("link", { name: "Notifikasi", exact: true }).waitFor({ timeout: 20000 });
  await r.goto(SITE + "/notifikasi");
  await r.getByText("Sampai tujuan").waitFor({ timeout: 10000 });
  console.log("notifications kept and read");
  await api(rider, `trips/${again.id}/cancel`, {});
  // Someone new signs up with the button that also sends the order, and their driver is the one asked.
  const f = await context(monas, "friend"), friend = createClient(process.env.SUPABASE_URL, process.env.SUPABASE_PUBLISHABLE_KEY, { db: { schema: SCHEMA }, auth: { persistSession: false } });
  await f.goto(link);
  await f.getByRole("link", { name: "Pesan ke Dodi" }).click();
  await search(f);
  await f.getByRole("button", { name: order1 }).waitFor({ timeout: 15000 });
  await f.reload(); // as a phone does that dropped the page while they were in WhatsApp
  await f.getByRole("button", { name: order1 }).click({ timeout: 15000 });
  await f.waitForURL(/\/masuk\?daftar/, { timeout: 10000 });
  const email = `walk-${tag}-friend@freejek.org`;
  for (const [field, value] of [["[autocomplete=name]", "Tomi Uji"], ["[type=email]", email], ["[type=tel]", "081200000204"], ["[type=password]", password]]) await f.locator(`input${field}:visible`).fill(value);
  await each([f], "16-friend-sign-up", { map: false });
  await f.getByRole("button", { name: "Buat akun dan pesan" }).click();
  await f.waitForURL((u) => !u.pathname.startsWith("/masuk"), { timeout: 15000 });
  const { data: its } = await friend.auth.signInWithPassword({ email, password });
  people.push({ role: "friend", sb: friend, email, id: its.user.id, token: its.session.access_token });
  await f.getByText("Mencari driver terdekat").waitFor({ timeout: 30000 });
  await each([f], "17-friend-searching");
  const leave = async () => {
    await f.getByRole("button", { name: "Menu" }).click();
    await f.getByRole("button", { name: "Keluar" }).click();
  };
  await leave();
  await f.getByText("Masih ada pesanan").waitFor({ timeout: 5000 });
  await each([f], "17b-friend-leaving");
  await f.getByRole("button", { name: "Kembali" }).click();
  const { data: sent } = await friend.from("trips").select("id,preferred_driver").eq("rider", its.user.id).single();
  trips.push(sent.id);
  if (sent.preferred_driver !== driver.id) throw new Error("the order sent by the sign-up button doesn't ask the driver whose link it was");
  await api(people.at(-1), `trips/${sent.id}/cancel`, {});
  console.log("signing up sends the order");
  // Signing out from the fare, without a question now, leaves the next person no order that somebody began.
  await f.getByRole("button", { name: "Tutup" }).click({ timeout: 30000 });
  await f.getByRole("button", { name: "Mau ke mana?" }).click();
  await search(f);
  await leave();
  await f.getByText("Mau ke mana hari ini?").waitFor({ timeout: 15000 });
  if (await f.evaluate(() => sessionStorage.getItem("draft"))) throw new Error("signing out left the order somebody began");
  console.log("asked before signing out during a ride; nothing left of an order begun");
  // With notifications already allowed, signing in registers the browser for pushes, also after signing out.
  const n = await context(null, "notified");
  await n.addInitScript((endpoint) => {
    const sub = { endpoint, toJSON: () => ({ endpoint, keys: { p256dh: "x", auth: "y" } }), unsubscribe: async () => true };
    Object.defineProperty(Notification, "permission", { get: () => "granted" });
    Notification.requestPermission = async () => "granted";
    PushManager.prototype.getSubscription = PushManager.prototype.subscribe = async () => sub;
  }, `https://fcm.googleapis.com/fcm/send/walk-${tag}`);
  // A slow registration, so that a quick sign-out overtakes it unless the app waits for it.
  await n.route("**/api/fj/push", async (r) => (r.request().method() === "POST" && (await new Promise((f) => setTimeout(f, 700))), r.continue()));
  const registered = () => sql(`select 1 from ${SCHEMA}.devices where user_id = '${rider.id}'`).length;
  await rider.sb.from("places").insert({ kind: "home", name: "", address: "Jalan Uji 7", location: { lat: monas.lat, lon: monas.lon } }).throwOnError();
  for (const time of ["first", "second"]) {
    await signIn(n, rider);
    await n.waitForTimeout(2000);
    if (!registered()) throw new Error(`no push registration after the ${time} sign-in`);
    await n.goto(time === "first" ? `${SITE}/akun` : SITE);
    if (time === "second") { // from the menu, with their home address on the screen
      await n.getByRole("button", { name: "Tutup" }).click({ timeout: 15000 }); // the order they cancelled last
      await n.getByText("Jalan Uji 7").waitFor({ timeout: 15000 });
      await n.getByRole("button", { name: "Menu" }).click();
    }
    await n.getByRole("button", { name: "Keluar" }).click();
    await n.waitForTimeout(3000);
    if (await n.getByText("Jalan Uji 7").count()) throw new Error("signing out left the last person's data on the screen");
    if (registered()) throw new Error("signing out left the push registration");
  }
  console.log("pushes registered at each sign-in");
} catch (e) {
  process.exitCode = 1;
  console.log("FAILED:", e.message.split("\n")[0]);
  for (const pg of browser.contexts().flatMap((c) => c.pages())) await pg.screenshot({ path: `${DIR}fail-${pg.url().split("/")[3] || "home"}.png` }).catch(() => {});
} finally {
  // Trips first: a driver's account is held for a week after one.
  if (trips.length) sql(`delete from ${SCHEMA}.trips where id in (${trips.map((x) => `'${x}'`).join(",")})`);
  for (const p of people) await api(p, "account", undefined, "DELETE").catch((e) => (console.log("delete via app failed:", e.message), sql(`delete from auth.users where id = '${p.id}'`)));
  const ids = people.map((p) => `'${p.id}'`).join(",") || "null";
  console.log("left over [accounts trips files]:", sql(`select (select count(*) from auth.users where id in (${ids})), (select count(*) from ${SCHEMA}.trips where rider in (${ids}) or driver in (${ids})), (select count(*) from storage.objects where (storage.foldername(name))[2] in (${ids}))`)[0]);
  console.log(errors.length ? "browser errors:\n  " + [...new Set(errors)].join("\n  ") : "no browser errors");
  await browser.close();
}
