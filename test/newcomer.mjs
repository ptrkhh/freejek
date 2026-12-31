// Built-in browsers are told apart, and a changed order isn't sent unseen: node test/newcomer.mjs
import assert from "node:assert/strict";
import { asShown, builtIn } from "../src/lib/newcomer.ts";

const android = "Mozilla/5.0 (Linux; Android 13; SM-A045F Build/TP1A.220624.014", chrome = "AppleWebKit/537.36 (KHTML, like Gecko)";
const iphone = "Mozilla/5.0 (iPhone; CPU iPhone OS 26_5_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko)";
for (const ua of [
  `${android}; wv) ${chrome} Version/4.0 Chrome/143.0.0.0 Mobile Safari/537.36 Instagram 444.0.0.46.85 Android (33/13)`,
  `${android}) ${chrome} Chrome/143.0.0.0 Mobile Safari/537.36 [FB_IAB/FB4A;FBAV/575.1.0.55.73;IABMV/1;]`,
  `${android}; wv) ${chrome} Version/4.0 Chrome/143.0.0.0 Mobile Safari/537.36`,
  `${iphone} Mobile/23F84 Instagram 444.0.0.31.65 (iPhone18,3; iOS 26_5_2) NW/7 Safari/604.1`,
  `${iphone} Mobile/23F84 Barcelona 412.0.0.27.65 (iPhone14,5; iOS 26_5_2)`,
  `${iphone} Mobile/23F84 Safari/604.1 [FBAN/FBIOS;FBAV/575.0.0.30.70;]`,
])
  assert.ok(builtIn(ua), ua);
for (const ua of [`${android}) ${chrome} Chrome/143.0.0.0 Mobile Safari/537.36`, `${android}) ${chrome} SamsungBrowser/29.0 Chrome/136.0.0.0 Mobile Safari/537.36`, `${iphone} Version/26.5 Mobile/15E148 Safari/604.1`])
  assert.ok(!builtIn(ua), ua);

const options = [{ service: "bike", fare: 19000, surge: 0 }, { service: "car", fare: 30000, surge: 2000 }];
const car = { service: "car", driver: "link:abc" };
assert.ok(asShown({ ...car, fare: 30000 }, { ...car, driver: "their-id" }, options), "the same order");
assert.ok(!asShown({ ...car, fare: 29000 }, car, options), "dearer");
assert.ok(asShown({ ...car, at: "2027-01-02T06:00", fare: 28000 }, { ...car, at: "2027-01-02T06:00" }, options), "later: without the surge of now");
assert.ok(!asShown({ ...car, fare: 30000 }, { ...car, driver: "" }, options), "the driver is gone");
assert.ok(!asShown({ ...car, fare: 30000 }, { ...car, service: "bike" }, options), "another vehicle");
assert.ok(!asShown({ ...car, fare: 30000 }, car, options.slice(0, 1)), "no cars here any more");
console.log("ok");
