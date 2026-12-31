// Push notifications: new offers for drivers, trip updates for riders. And the app itself for a phone without signal, so
// that a reload during a ride still shows the plate and 112 (src/lib/kept.ts has the trip). With signal, every load still
// gets the current version.
import { version } from "$app/env";
import { immutable } from "$app/manifest";

const sw = self as unknown as ServiceWorkerGlobalScope;
const SLOW_MS = 8000; // a phone with one bar can wait for minutes
const plain = new Set(["/tarif-ojol", "/potongan"]); // the server's own pages: the app has none by these names
const files = new Set(immutable.map((f) => new URL(f.path, sw.location.origin).pathname));

sw.addEventListener("install", (e) => {
  sw.skipWaiting();
  e.waitUntil(save());
});
sw.addEventListener("activate", (e) => e.waitUntil(sw.clients.claim()));

sw.addEventListener("fetch", (e) => {
  if (e.request.mode === "navigate") {
    e.respondWith(load(e.request));
    e.waitUntil(save()); // if the signal went during the install
  } else if (files.has(new URL(e.request.url).pathname)) {
    e.respondWith(caches.match(e.request, { ignoreVary: true }).then((saved) => saved ?? fetch(e.request)));
  }
});

// This version's page with all its scripts. Safari doesn't keep what a first visit loaded, so the browser's own cache isn't
// enough. The page goes last and the version before goes after it: a page is never there without its scripts. One file at
// a time, to leave the signal to the app. Failing is no reason to do without pushes.
async function save() {
  try {
    const cache = await caches.open(version);
    if (await cache.match("/")) return;
    for (const f of files) {
      const saved = await caches.match(f, { ignoreVary: true });
      await (saved ? cache.put(f, saved) : cache.add(f));
    }
    await cache.add("/");
    for (const name of await caches.keys()) if (name !== version) await caches.delete(name);
  } catch {}
}

async function load(request: Request): Promise<Response> {
  const { pathname } = new URL(request.url), own = plain.has(pathname);
  const saved = await caches.match(own ? pathname : "/", { ignoreVary: true });
  const fresh = fetch(request).catch(() => undefined);
  const res = await (saved ? Promise.race([fresh, new Promise<undefined>((r) => setTimeout(r, SLOW_MS))]) : fresh);
  if (saved && (!res || res.status >= 500)) return saved;
  if (own && res?.ok) await caches.open(version).then((c) => c.put(pathname, res.clone())).catch(() => {}); // for a visit without signal
  return res ?? Response.error();
}

sw.addEventListener("push", (e) => {
  const data = (e.data?.json() ?? {}) as { title?: string; body?: string; url?: string; tag?: string };
  e.waitUntil(
    (async () => {
      const windows = await sw.clients.matchAll({ type: "window", includeUncontrolled: true });
      // The page a notice opens already shows the news; any other page doesn't. Staff's list is no live screen.
      if (data.url !== "/tim" && windows.some((w) => w.visibilityState === "visible" && new URL(w.url).pathname === data.url)) return;
      await sw.registration.showNotification(data.title || "Freejek", {
        body: data.body,
        tag: data.tag,
        data: { url: data.url || "/" },
        icon: "/icons/192x192.png",
        renotify: true,
        vibrate: data.tag === "offer" || data.tag === "staff_sos" ? [300, 150, 300, 150, 300] : [200],
      } as NotificationOptions);
    })(),
  );
});

sw.addEventListener("notificationclick", (e) => {
  e.notification.close();
  // An offer lasts seconds: #order lets the page say so when it is gone by now.
  const url = new URL((e.notification.data?.url || "/") + (e.notification.tag === "offer" ? "#order" : ""), sw.location.origin).href;
  e.waitUntil(
    (async () => {
      const windows = await sw.clients.matchAll({ type: "window", includeUncontrolled: true });
      const open = windows.find((w) => new URL(w.url).origin === sw.location.origin);
      // Staff alerts open beside the app, not in place of it: staff may be driving, or riding, themselves.
      if (!open || url.endsWith("/tim")) return void (await sw.clients.openWindow(url));
      await open.focus();
      if (open.url !== url) await open.navigate(url).catch(() => {});
    })(),
  );
});
