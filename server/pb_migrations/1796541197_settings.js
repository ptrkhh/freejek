/// <reference path="../pb_data/types.d.ts" />
// Server settings for the public pilot (compose.yaml: PocketBase behind a Cloudflare Tunnel).

migrate((app) => {
  const s = app.settings();
  s.meta.appName = "Freejek";
  // Only cloudflared can reach PocketBase, and Cloudflare overwrites this header, so it is the rider's real IP.
  // Without it every visitor shares cloudflared's IP and one rate limit. Drop it if PocketBase is ever exposed directly.
  s.trustedProxy.headers = ["CF-Connecting-IP"];
  // PocketBase's default per-IP limits: logins 2 per 3 s, creates 20 per 5 s, all API calls 300 per 10 s.
  // shortcut: limits are per IP and mobile carriers put many phones behind one IP; raise them if real users hit 429s.
  s.rateLimits.enabled = true;
  // Daily at 02:00 WIB, the last 7 kept in pb_data/backups.
  // shortcut: backups sit on the same disk as the data; add off-site S3/R2 storage before real users rely on it.
  s.backups.cron = "0 19 * * *";
  s.backups.cronMaxKeep = 7;
  app.save(s);
});
