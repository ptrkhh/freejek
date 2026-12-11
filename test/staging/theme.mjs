// Theme switch on the test site, signed out: light by default even on a dark phone, the menu's three-way control,
// the saved choice applied by app.html's early script (checked with the app's own code blocked, which also proves the
// CSP lets it run), "auto" following the phone live, the base map swapping with it, and the menu at narrow widths.
import { createRequire } from "node:module";
const { chromium } = createRequire(import.meta.url)("playwright");
const SITE = process.env.SITE ?? "https://staging.freejek.org", DIR = process.env.OUT + "/";
const browser = await chromium.launch({ args: ["--use-angle=swiftshader", "--enable-unsafe-swiftshader"] });
const errors = [], fails = [];
const check = (ok, what) => { console.log(`${ok ? "ok  " : "FAIL"} ${what}`); if (!ok) fails.push(what); };

async function open(width) {
  const ctx = await browser.newContext({ viewport: { width, height: 800 }, locale: "id-ID", geolocation: { latitude: -6.1754, longitude: 106.8272 }, permissions: ["geolocation"] });
  const p = await ctx.newPage();
  p.on("pageerror", (e) => errors.push(`pageerror: ${e.message.slice(0, 200)}`));
  p.on("console", (m) => m.type() === "error" && errors.push(`console: ${m.text().slice(0, 200)}`));
  p.styles = []; // the base maps the page asked for, in order
  p.on("request", (r) => { const m = r.url().match(/tiles\.openfreemap\.org\/styles\/(\w+)/); if (m) p.styles.push(m[1]); });
  return p;
}
const state = (p) => p.evaluate(() => ({ theme: document.documentElement.dataset.theme, meta: document.querySelector('meta[name="theme-color"]').content, bg: getComputedStyle(document.body).backgroundColor, saved: localStorage.getItem("theme") }));
const menu = async (p) => { await p.getByRole("button", { name: "Menu" }).click(); await p.waitForTimeout(400); };

try {
  const p = await open(390);
  await p.emulateMedia({ colorScheme: "dark" });
  await p.goto(SITE + "/");
  await p.waitForTimeout(3500);
  let s = await state(p);
  check(s.theme === "light" && s.meta === "#ffffff" && s.saved === null, `light by default on a dark phone: ${JSON.stringify(s)}`);
  check(p.styles.join() === "liberty", `light base map: ${p.styles}`);

  await menu(p);
  await p.getByRole("button", { name: "Gelap" }).click();
  await p.waitForTimeout(400);
  s = await state(p);
  check(s.theme === "dark" && s.meta === "#0f1115" && s.saved === "dark", `Gelap: ${JSON.stringify(s)}`);
  check((await p.getByRole("button", { name: "Gelap" }).getAttribute("aria-pressed")) === "true", "Gelap shows as chosen");
  await p.screenshot({ path: `${DIR}t-menu-dark-390.png` });
  await p.keyboard.press("Escape");
  await p.waitForTimeout(3000);
  check(p.styles.join() === "liberty,dark", `base map swapped live: ${p.styles}`);
  await p.screenshot({ path: `${DIR}t-home-dark.png` });

  // The early script on its own: with the app's code blocked, a reload must still come up dark.
  const n = errors.length;
  await p.route("**/_app/**", (r) => r.abort());
  await p.reload();
  await p.waitForTimeout(800);
  s = await state(p);
  check(s.theme === "dark" && s.meta === "#0f1115", `saved choice applied before the app loads: ${JSON.stringify(s)}`);
  errors.splice(n); // the blocked files' load errors
  await p.unroute("**/_app/**");

  p.styles.length = 0;
  await p.reload();
  await p.waitForTimeout(3500);
  await menu(p);
  await p.getByRole("button", { name: "Otomatis" }).click();
  await p.emulateMedia({ colorScheme: "light" });
  await p.waitForTimeout(2500);
  s = await state(p);
  check(s.theme === "light" && s.saved === "auto", `auto on a light phone: ${JSON.stringify(s)}`);
  await p.emulateMedia({ colorScheme: "dark" });
  await p.waitForTimeout(2500);
  s = await state(p);
  check(s.theme === "dark", `auto, the phone turns dark: ${JSON.stringify(s)}`);
  await p.getByRole("button", { name: "Terang" }).click();
  await p.waitForTimeout(2500);
  s = await state(p);
  check(s.theme === "light" && s.saved === "light" && s.bg === "rgb(255, 255, 255)", `Terang on a dark phone: ${JSON.stringify(s)}`);
  check(p.styles.join() === "dark,liberty,dark,liberty", `base map followed each change: ${p.styles}`);

  for (const w of [320, 360]) {
    const q = await open(w);
    await q.goto(SITE + "/");
    await q.waitForTimeout(2500);
    await menu(q);
    const fit = await q.evaluate(() => {
      const r = document.querySelector("dialog").getBoundingClientRect();
      return [...document.querySelectorAll("dialog .theme .chip")].map((c) => { const b = c.getBoundingClientRect(); return b.left >= r.left && b.right <= r.right && c.scrollWidth <= c.clientWidth; });
    });
    check(fit.length === 3 && fit.every(Boolean), `the three choices fit at ${w}px: ${fit}`);
    await q.screenshot({ path: `${DIR}t-menu-${w}.png` });
  }
} catch (e) {
  fails.push(e.message.split("\n")[0]);
  console.log("ERROR", e.message.split("\n")[0]);
} finally {
  await browser.close();
}
console.log(errors.length ? "browser errors:\n" + [...new Set(errors)].join("\n") : "no browser errors");
console.log(fails.length ? `${fails.length} FAILED` : "ALL PASSED");
