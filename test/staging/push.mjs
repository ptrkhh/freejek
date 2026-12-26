// Which notices show while Freejek is open: all but the ones for the page on screen, which shows the news itself.
// Hands them straight to the service worker, so no push service and no account are needed.
import { createRequire } from "node:module";
const { chromium } = createRequire(import.meta.url)("playwright");
const SITE = process.env.SITE ?? "https://staging.freejek.org";

const browser = await chromium.launch({ channel: "chromium" }); // the small headless build has no notifications
let failed = 0;
try {
  const ctx = await browser.newContext();
  await ctx.grantPermissions(["notifications"], { origin: SITE });
  const page = await ctx.newPage();
  const cdp = await ctx.newCDPSession(page);
  let worker;
  cdp.on("ServiceWorker.workerRegistrationUpdated", (e) => (worker = e.registrations.find((r) => r.scopeURL === SITE + "/")?.registrationId ?? worker));
  await cdp.send("ServiceWorker.enable");
  for (const [at, url, tag, want] of [
    ["/bantuan", "/tim", "staff_sos", 1],
    ["/tim", "/tim", "staff_sos", 1],
    ["/bantuan", "/driver", "offer", 1],
    ["/driver", "/driver", "cancelled", 0],
    ["/driver", "/", "arrived", 1],
    ["/", "/", "accepted", 0],
  ]) {
    await page.goto(SITE + at);
    await page.evaluate(() => navigator.serviceWorker.ready.then(() => 0));
    await cdp.send("ServiceWorker.deliverPushMessage", { origin: SITE, registrationId: worker, data: JSON.stringify({ title: tag, body: "x", url, tag }) });
    await page.waitForTimeout(1500);
    const got = await page.evaluate(async (tag) => (await (await navigator.serviceWorker.ready).getNotifications({ tag })).length, tag);
    if (got !== want) failed++;
    console.log(got === want ? "ok  " : "FAIL", `${tag} (opens ${url}) with ${new URL(page.url()).pathname} on screen: ${got ? "shown" : "not shown"}`);
  }
} finally {
  await browser.close();
}
console.log(failed ? `${failed} FAILED` : "ALL PASSED");
process.exit(failed ? 1 : 0);
