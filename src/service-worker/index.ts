// No offline cache on purpose: every load gets the current version, and hashed assets sit in the HTTP cache anyway.
// The worker exists for push notifications: new offers for drivers, trip updates for riders.
const sw = self as unknown as ServiceWorkerGlobalScope;

sw.addEventListener("install", () => sw.skipWaiting());
sw.addEventListener("activate", (e) => e.waitUntil(sw.clients.claim()));

sw.addEventListener("push", (e) => {
  const data = (e.data?.json() ?? {}) as { title?: string; body?: string; url?: string; tag?: string };
  e.waitUntil(
    (async () => {
      const windows = await sw.clients.matchAll({ type: "window", includeUncontrolled: true });
      // The page a notice opens already shows the news; any other page, the staff's dashboard included, doesn't.
      if (windows.some((w) => w.visibilityState === "visible" && new URL(w.url).pathname === data.url)) return;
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
  const url = new URL(e.notification.data?.url || "/", sw.location.origin).href;
  e.waitUntil(
    (async () => {
      const windows = await sw.clients.matchAll({ type: "window", includeUncontrolled: true });
      const open = windows.find((w) => new URL(w.url).origin === sw.location.origin);
      // Staff alerts open the dashboard beside the app, not in place of it.
      if (!open || url.includes("/admin")) return void (await sw.clients.openWindow(url));
      await open.focus();
      if (open.url !== url) await open.navigate(url).catch(() => {});
    })(),
  );
});
