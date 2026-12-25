import type { Point } from "./Map.svelte";

export function haversine(a: Point, b: Point): number {
  const r = 6371000, rad = Math.PI / 180;
  const dLat = (b.lat - a.lat) * rad, dLon = (b.lon - a.lon) * rad;
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(a.lat * rad) * Math.cos(b.lat * rad) * Math.sin(dLon / 2) ** 2;
  return 2 * r * Math.asin(Math.sqrt(h));
}

/** Rough minutes for a motorbike in city traffic: 1.3 × the straight line at 20 km/h. */
/** A driver position older than this is shown as old: the driver may be far from it by now. */
export const STALE_MS = 120000;

export const etaMinutes = (a: Point, b: Point) => Math.max(1, Math.round((haversine(a, b) * 1.3) / (20000 / 60)));

/** The device's position, at most maximumAge ms old, or null if denied, unavailable or too slow. */
export function position(timeout = 10000, maximumAge = 30000): Promise<Point | null> {
  return new Promise((resolve) => {
    if (!navigator.geolocation) return resolve(null);
    navigator.geolocation.getCurrentPosition(
      (p) => resolve({ lat: p.coords.latitude, lon: p.coords.longitude }),
      () => resolve(null),
      { enableHighAccuracy: true, timeout, maximumAge },
    );
  });
}

/** Google Maps directions in the driver's own app. */
export const navigateUrl = (to: Point) => `https://www.google.com/maps/dir/?api=1&destination=${to.lat},${to.lon}&travelmode=driving`;
