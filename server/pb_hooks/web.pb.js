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
  }
  return e.next();
});
