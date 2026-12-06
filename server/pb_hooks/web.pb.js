/// <reference path="../pb_data/types.d.ts" />
// Security headers for the web app served from --publicDir. The Tauri app gets its CSP from tauri.conf.json instead.
routerUse((e) => {
  const path = e.request.url.path;
  if (!path.startsWith("/api/") && !path.startsWith("/_/")) {
    e.response.header().set("Content-Security-Policy", [
      "default-src 'self'",
      "connect-src 'self' https://tiles.openfreemap.org",
      "img-src 'self' data: blob: https://tiles.openfreemap.org",
      "style-src 'self' 'unsafe-inline'",
      "worker-src 'self' blob:",
      "child-src 'self' blob:",
      "frame-ancestors 'none'",
    ].join("; "));
    // Without it, browsers guess a cache lifetime from the file's age and keep an old index.html after a deploy; rechecking costs a 304.
    // shortcut: hashed /assets/ files could be cached forever, but a request during a rebuild gets index.html back, which Cloudflare would then keep.
    e.response.header().set("Cache-Control", "no-cache");
  }
  return e.next();
});
