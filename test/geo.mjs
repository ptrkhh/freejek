// The arrival time follows the road, not the straight line: node test/geo.mjs
import assert from "node:assert/strict";
import { minutesLeft } from "../src/lib/geo.ts";

// The inverse of decode in geo.ts.
function encode(points) {
  let out = "", last = [0, 0];
  for (const p of points) {
    p.map((v, k) => Math.round(v * 1e6) - Math.round(last[k] * 1e6)).forEach((d) => {
      let v = d < 0 ? ~(d << 1) : d << 1;
      for (; v >= 0x20; v >>= 5) out += String.fromCharCode((0x20 | (v & 0x1f)) + 63);
      out += String.fromCharCode(v + 63);
    });
    last = p;
  }
  return out;
}

// Around three sides of a square: three times as far as straight, 60 minutes.
const pickup = { lat: -6.2, lon: 106.8 }, dropoff = { lat: -6.2, lon: 106.9 };
const ride = { pickup, dropoff, duration_s: 3600, route: encode([[-6.2, 106.8], [-6.2994, 106.8], [-6.2994, 106.9], [-6.2, 106.9]]) };
const near = (got, want, what) => assert.ok(Math.abs(got - want) <= 1, `${what}: ${got} min, want ${want}`);
near(minutesLeft(ride, pickup), 60, "at the start");
near(minutesLeft(ride, { lat: -6.2497, lon: 106.8003 }), 50, "halfway down the first side, a little beside the road");
near(minutesLeft(ride, { lat: -6.2994, lon: 106.85 }), 30, "in the middle");
near(minutesLeft(ride, dropoff), 1, "at the end");
near(minutesLeft({ ...ride, route: "" }, { lat: -6.2, lon: 106.875 }), 15, "without a route, along the straight line");
near(minutesLeft({ ...ride, duration_s: 0 }, { lat: -6.2, lon: 106.85 }), 22, "without its length in time, a rough guess");
console.log("ok");
