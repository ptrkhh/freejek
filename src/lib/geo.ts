import type { Point } from "./Map.svelte";

export function haversine(a: Point, b: Point): number {
  const r = 6371000, rad = Math.PI / 180;
  const dLat = (b.lat - a.lat) * rad, dLon = (b.lon - a.lon) * rad;
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(a.lat * rad) * Math.cos(b.lat * rad) * Math.sin(dLon / 2) ** 2;
  return 2 * r * Math.asin(Math.sqrt(h));
}

/** A driver position older than this is shown as old: the driver may be far from it by now. */
export const STALE_MS = 120000;

/** Rough minutes for a motorbike in city traffic: 1.3 × the straight line at 20 km/h. */
export const etaMinutes = (a: Point, b: Point) => Math.max(1, Math.round((haversine(a, b) * 1.3) / (20000 / 60)));

/** Decodes a precision-6 polyline (Valhalla's format) into [lon, lat] pairs. */
export function decode(s: string): [number, number][] {
  const out: [number, number][] = [];
  let i = 0, lat = 0, lon = 0;
  const next = () => {
    let shift = 0, result = 0, b: number;
    do {
      b = s.charCodeAt(i++) - 63;
      result |= (b & 0x1f) << shift;
      shift += 5;
    } while (b >= 0x20);
    return result & 1 ? ~(result >> 1) : result >> 1;
  };
  while (i < s.length) {
    lat += next();
    lon += next();
    out.push([lon / 1e6, lat / 1e6]);
  }
  return out;
}

/** Minutes until a ride ends, from a point along it: the share of its route still ahead, of the time the whole takes. */
export function minutesLeft(ride: { route?: string; duration_s?: number; pickup: Point; dropoff: Point }, at: Point): number {
  const line = ride.route ? decode(ride.route) : [[ride.pickup.lon, ride.pickup.lat], [ride.dropoff.lon, ride.dropoff.lat]];
  // On a flat map around them, in degrees: exact enough for a city.
  const flat = line.map(([lon, lat]) => [(lon - at.lon) * Math.cos((at.lat * Math.PI) / 180), lat - at.lat]);
  let total = 0, done = 0, nearest = Infinity;
  for (let i = 1; i < flat.length; i++) {
    const [x, y] = flat[i - 1], dx = flat[i][0] - x, dy = flat[i][1] - y;
    const length = Math.hypot(dx, dy);
    const part = length ? Math.min(1, Math.max(0, -(x * dx + y * dy) / length ** 2)) : 0; // where on this piece they are nearest
    const off = Math.hypot(x + part * dx, y + part * dy);
    if (off < nearest) {
      nearest = off;
      done = total + part * length;
    }
    total += length;
  }
  if (!total || !ride.duration_s) return etaMinutes(at, ride.dropoff);
  return Math.max(1, Math.round(((1 - done / total) * ride.duration_s) / 60));
}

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
