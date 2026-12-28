// Push notifications: new offers for drivers, trip updates for riders. And the page itself for a phone without signal,
// so that a reload during a ride still shows the plate and 112 (src/lib/kept.ts has the trip). Only the page: its scripts
// sit in the HTTP cache for a year. With signal, every load still gets the current version.
const sw = self as unknown as ServiceWorkerGlobalScope;
const SLOW_MS = 8000; // a phone with one bar can wait for minutes

sw.addEventListener("install", (e) => {
  sw.skipWaiting();
  // Never over a saved one: every deploy installs this again, and the open page's scripts are of the version before.
  // Failing is no reason to do without pushes.
  e.waitUntil(caches.open("page").then(async (c) => (await c.match("/")) || c.add("/")).catch(() => {}));
});
sw.addEventListener("activate", (e) => e.waitUntil(sw.clients.claim()));

sw.addEventListener("fetch", (e) => {
  if (e.request.mode === "navigate") e.respondWith(load(e.request));
});

async function load(request: Request): Promise<Response> {
  const cache = await caches.open("page");
  const saved = await cache.match("/");
  const fresh = fetch(request).catch(() => undefined);
  const res = await (saved ? Promise.race([fresh, new Promise<undefined>((r) => setTimeout(r, SLOW_MS))]) : fresh);
  if (saved && (!res || res.status >= 500)) return saved;
  // Not the fare page, which the server writes without the app (server/fj/tarif.go).
  if (res?.ok && (await res.clone().text()).includes("sveltekit")) await cache.put("/", res.clone());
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
        vibrate: data.tag === "offer" ? [300, 150, 300, 150, 300] : [200],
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
