/// <reference types="vite/client" />
import PocketBase, { type RecordModel, type RecordSubscription } from "pocketbase";
import * as maplibregl from "maplibre-gl";
// MapLibre v6 guesses its worker URL from import.meta.url, which breaks once bundled and under tauri://, so hand it the file.
import mapWorkerUrl from "maplibre-gl/dist/maplibre-gl-worker.mjs?url";
import { openUrl } from "@tauri-apps/plugin-opener";
import "maplibre-gl/dist/maplibre-gl.css";
import "./style.css";

type Pt = { lat: number; lon: number };
type Trip = RecordModel & {
  rider: string; driver: string; status: string; pickup: Pt; dropoff: Pt; distance_km: number; fare: number;
  driver_location: Pt; rider_name: string; rider_phone: string; driver_name: string; driver_phone: string; driver_vehicle: string;
};
type Kid = Node | string | false | null | undefined;

const pb = new PocketBase(import.meta.env.VITE_PB_URL || "http://127.0.0.1:8090");
const ACTIVE = ["requested", "accepted", "arrived", "ongoing"];
const RIDER_TEXT: Record<string, string> = {
  requested: "Mencari driver…", accepted: "Driver menuju titik jemput", arrived: "Driver sudah di titik jemput",
  ongoing: "Dalam perjalanan", completed: "Sampai tujuan", cancelled: "Perjalanan dibatalkan",
};
const DRIVER_TEXT: Record<string, string> = {
  accepted: "Jemput penumpang", arrived: "Tunggu penumpang", ongoing: "Antar ke tujuan",
  completed: "Perjalanan selesai", cancelled: "Dibatalkan penumpang",
};
// The driver's next step for each status: [API action, button label].
const NEXT: Record<string, [string, string]> = {
  accepted: ["arrive", "Sudah di titik jemput"], arrived: ["start", "Mulai perjalanan"], ongoing: ["complete", "Selesai, terima ongkos"],
};

let mode: "ride" | "drive" = "ride";
let online = false;
let pickup: Pt | null = null;
let dropoff: Pt | null = null;
let me: Pt | null = null;
let quote: { distance_km: number; fare: number } | null = null;
let trip: Trip | null = null;
let offers: Trip[] = [];
let error = "";

const $ = (id: string) => document.getElementById(id)!;
const rp = (n: number) => "Rp" + n.toLocaleString("id-ID");
const waLink = (phone: string) => "https://wa.me/" + phone.replace(/\D/g, "").replace(/^0/, "62");
const navLink = (p: Pt) => `https://www.google.com/maps/dir/?api=1&destination=${p.lat},${p.lon}`;
const openExternal = (url: string) => void ("__TAURI_INTERNALS__" in window ? openUrl(url) : window.open(url, "_blank", "noopener"));

// Builds an element. Text goes in via append(), never innerHTML, so names and phones can't inject markup.
function h(tag: string, props: Record<string, unknown> = {}, ...kids: Kid[]) {
  const el = Object.assign(document.createElement(tag), props);
  el.append(...kids.filter((k): k is Node | string => !!k));
  return el;
}

// Great-circle distance in km.
function km(a: Pt, b: Pt) {
  const r = Math.PI / 180;
  const x = Math.sin(((b.lat - a.lat) * r) / 2), y = Math.sin(((b.lon - a.lon) * r) / 2);
  return 12742 * Math.asin(Math.sqrt(x * x + Math.cos(a.lat * r) * Math.cos(b.lat * r) * y * y));
}

function msg(e: unknown): string {
  const r = (e as { response?: { message?: string; data?: Record<string, { message?: string }> } })?.response;
  const [field, err] = (Object.entries(r?.data ?? {})[0] ?? []) as [string?, { message?: string }?];
  return field ? `${field}: ${err?.message}` : r?.message || String(e);
}

async function post<T>(path: string, body?: object): Promise<T | undefined> {
  try {
    const res = await pb.send<T>(path, { method: "POST", body });
    error = "";
    return res;
  } catch (e) {
    error = msg(e);
  }
}

maplibregl.setWorkerUrl(mapWorkerUrl);
const map = (() => {
  try {
    return new maplibregl.Map({
      container: "map",
      style: "https://tiles.openfreemap.org/styles/liberty",
      center: [106.8272, -6.1754], // Jakarta
      zoom: 12,
    });
  } catch (e) {
    // MapLibre needs WebGL2 (missing on some old phones and blocklisted GPUs); without this the page stays blank.
    $("panel").hidden = false;
    $("panel").textContent = "Peta tidak bisa tampil di HP atau browser ini. Coba buka di Chrome atau Safari versi terbaru.";
    throw e;
  }
})();
const COLOR = { pickup: "#16a34a", dropoff: "#dc2626", driver: "#2563eb", me: "#111827" };
const markers: Partial<Record<keyof typeof COLOR, maplibregl.Marker>> = {};
function mark(key: keyof typeof COLOR, p: Pt | null | undefined) {
  const m = markers[key];
  if (!p?.lat) {
    m?.remove();
    delete markers[key];
  } else if (m) m.setLngLat([p.lon, p.lat]);
  else markers[key] = new maplibregl.Marker({ color: COLOR[key] }).setLngLat([p.lon, p.lat]).addTo(map);
}

map.on("click", ({ lngLat }) => {
  const p = { lat: lngLat.lat, lon: lngLat.lng };
  if (mode === "drive") {
    me = p; // stands in for GPS on desktops without a location service
    if (online && !trip) void loadOffers();
  } else if (trip) return;
  else if (!pickup || dropoff) {
    pickup = p;
    dropoff = quote = null;
  } else {
    dropoff = p;
    void getQuote();
  }
  render();
});

navigator.geolocation?.watchPosition(
  ({ coords }) => {
    if (!me) map.setCenter([coords.longitude, coords.latitude]);
    me = { lat: coords.latitude, lon: coords.longitude };
    mark("me", me);
  },
  () => {},
  { enableHighAccuracy: true },
);

// Every 10 s: an assigned driver shares their position; an idle online driver refreshes nearby requests.
setInterval(() => {
  if (!pb.authStore.record || mode !== "drive") return;
  if (trip && ACTIVE.includes(trip.status)) {
    if (me) pb.send(`/api/fj/trips/${trip.id}/location`, { method: "POST", body: me }).catch(() => {});
  } else if (online) void loadOffers();
}, 10_000);

async function getQuote() {
  quote = (await post<typeof quote>("/api/fj/quote", { pickup, dropoff })) ?? null;
  if (!quote) dropoff = null;
  render();
}

async function requestRide() {
  trip = (await post<Trip>("/api/fj/trips", { pickup, dropoff })) ?? null;
  render();
}

async function act(id: string, action: string) {
  const t = await post<Trip>(`/api/fj/trips/${id}/${action}`);
  if (t) trip = action === "release" ? null : t;
  if (!trip && online) await loadOffers(); // also drops a request another driver just took
  render();
}

async function loadOffers() {
  if (!me) return;
  try {
    offers = await pb.collection("trips").getFullList<Trip>({
      filter: pb.filter("status = 'requested' && rider != {:uid} && geoDistance(pickup.lon, pickup.lat, {:lon}, {:lat}) < 10", {
        uid: pb.authStore.record!.id, ...me,
      }),
    });
  } catch (e) {
    error = msg(e);
  }
  render();
}

async function loadMine() {
  const uid = pb.authStore.record!.id;
  const res = await pb.collection("trips").getList<Trip>(1, 1, {
    filter: pb.filter("(rider = {:uid} || driver = {:uid}) && status != 'completed' && status != 'cancelled'", { uid }),
  });
  trip = res.items[0] ?? null;
  if (trip) mode = trip.driver === uid ? "drive" : "ride";
}

function onTrip({ record }: RecordSubscription<Trip>) {
  const uid = pb.authStore.record?.id;
  if (trip?.id === record.id) trip = record.rider === uid || record.driver === uid ? record : null;
  if (mode === "drive" && online && !trip) void loadOffers();
  else render();
}

// The SDK reconnects by itself after a drop (phone asleep, network change, proxy timeout), but events sent meanwhile are lost.
async function resync() {
  const record = trip && (await pb.collection("trips").getOne<Trip>(trip.id).catch(() => null));
  if (record) onTrip({ action: "update", record });
}

async function start() {
  if (pb.authStore.isValid) {
    try {
      await pb.collection("users").authRefresh();
      await loadMine();
      await pb.collection("trips").subscribe<Trip>("*", onTrip);
      await pb.realtime.subscribe("PB_CONNECT", () => void resync()); // registered after connecting, so it fires on reconnects only
    } catch (e) {
      if ([401, 403, 404].includes((e as { status?: number }).status ?? 0)) pb.authStore.clear();
      error = msg(e);
    }
  }
  render();
}

function logout() {
  void pb.realtime.unsubscribe();
  pb.authStore.clear();
  trip = pickup = dropoff = quote = null;
  online = false;
  mode = "ride";
  error = "";
  render();
}

function ridePanel(): Kid[] {
  if (trip) return tripView(trip, false);
  if (!pickup) return [
    h("p", {}, "Ketuk peta untuk titik jemput."),
    me && h("button", { onclick: () => ((pickup = me), render()) }, "Jemput di lokasi saya"),
  ];
  if (!dropoff) return [h("p", {}, "Ketuk peta untuk tujuan.")];
  if (!quote) return [h("p", {}, "Menghitung ongkos…")];
  return [
    h("p", { className: "big" }, rp(quote.fare)),
    h("p", {}, `${quote.distance_km} km · bayar langsung ke driver (tunai/QRIS), 100% untuk driver`),
    h("button", { className: "primary", onclick: requestRide }, "Pesan ojek"),
    h("button", { onclick: () => ((pickup = dropoff = quote = null), render()) }, "Ulangi"),
  ];
}

function drivePanel(): Kid[] {
  if (trip) return tripView(trip, true);
  const noGps = !me && h("p", { className: "hint" }, "Menunggu lokasi… (tanpa GPS: ketuk peta untuk posisimu)");
  if (!online) return [
    h("p", {}, "Ambil pesanan di sekitarmu. Ongkos 100% milikmu, tanpa potongan."),
    h("button", { className: "primary", onclick: () => ((online = true), loadOffers(), render()) }, "Mulai narik"),
    noGps,
  ];
  const list = offers.map((t) => ({ t, d: me ? km(me, t.pickup) : 0 })).sort((a, b) => a.d - b.d);
  return [
    noGps || h("p", {}, list.length ? "Pesanan dalam 10 km:" : "Belum ada pesanan. Tetap standby…"),
    ...list.map(({ t, d }) => h("div", { className: "offer" },
      h("span", {}, `Jemput ${d.toFixed(1)} km · antar ${t.distance_km} km · ${rp(t.fare)}`),
      h("button", { className: "primary", onclick: () => act(t.id, "accept") }, "Ambil"),
    )),
    h("button", { onclick: () => ((online = false), render()) }, "Berhenti narik"),
  ];
}

function tripView(t: Trip, asDriver: boolean): Kid[] {
  const done = !ACTIVE.includes(t.status);
  const phone = asDriver ? t.rider_phone : t.driver_phone;
  const next = asDriver && NEXT[t.status];
  return [
    h("p", { className: "big" }, (asDriver ? DRIVER_TEXT : RIDER_TEXT)[t.status]),
    h("p", {}, `${rp(t.fare)} · ${t.distance_km} km`),
    asDriver ? t.rider_name && h("p", {}, `Penumpang: ${t.rider_name}`) : t.driver_name && h("p", {}, `Driver: ${t.driver_name} · ${t.driver_vehicle}`),
    !done && phone && h("button", { onclick: () => openExternal(waLink(phone)) }, "Chat WhatsApp"),
    !done && asDriver && h("button", { onclick: () => openExternal(navLink(t.status === "ongoing" ? t.dropoff : t.pickup)) }, "Navigasi"),
    next && h("button", { className: "primary", onclick: () => act(t.id, next[0]) }, next[1]),
    ["requested", "accepted", "arrived"].includes(t.status) &&
      h("button", { onclick: () => act(t.id, asDriver ? "release" : "cancel") }, asDriver ? "Lepas pesanan" : "Batalkan"),
    t.status === "completed" && h("p", {}, asDriver
      ? `Terima ${rp(t.fare)} dari penumpang. 100% milikmu.`
      : `Bayar ${rp(t.fare)} langsung ke driver. Freejek tidak memotong sepeser pun.`),
    done && h("button", { className: "primary", onclick: () => ((trip = pickup = dropoff = quote = null), render()) }, "OK"),
  ];
}

// A working driver's screen stays on: once a phone sleeps, a web app's GPS and timers stop and riders lose the driver.
let wake: WakeLockSentinel | null = null;
let waking = false;
function keepAwake(on: boolean) {
  if (!on) return void (wake?.release(), (wake = null));
  if (waking || (wake && !wake.released) || !navigator.wakeLock) return;
  waking = true;
  navigator.wakeLock.request("screen").then((w) => (wake = w), () => {}).finally(() => (waking = false));
}
document.addEventListener("visibilitychange", () => render()); // the browser drops the wake lock whenever the app is hidden

function render() {
  const user = pb.authStore.record;
  const locked = !!trip && ACTIVE.includes(trip.status);
  keepAwake(!!user && mode === "drive" && (online || locked));
  $("auth").hidden = !!user;
  $("panel").hidden = !user;
  mark("pickup", trip?.pickup ?? (mode === "ride" ? pickup : null));
  mark("dropoff", trip?.dropoff ?? (mode === "ride" ? dropoff : null));
  mark("driver", trip?.driver_location);
  mark("me", me);
  if (!user) return;
  const tab = (m: typeof mode, label: string) => h("button", {
    className: mode === m ? "tab on" : "tab",
    disabled: locked && mode !== m,
    onclick: () => ((mode = m), (error = ""), render()),
  }, label);
  $("panel").replaceChildren(
    h("nav", { className: "tabs" }, tab("ride", "Naik"), user.driver && tab("drive", "Narik"), h("button", { className: "link", onclick: logout }, "Keluar")),
    h("div", { className: "body" }, ...(mode === "drive" ? drivePanel() : ridePanel())),
    h("p", { className: "error", role: "alert" }, error),
  );
}

let signup = false;
const form = $("auth-form") as HTMLFormElement;
$("auth-toggle").onclick = () => {
  signup = !signup;
  $("signup-fields").hidden = !signup;
  for (const name of ["name", "phone"]) (form.elements.namedItem(name) as HTMLInputElement).required = signup;
  $("auth-submit").textContent = signup ? "Daftar" : "Masuk";
  $("auth-toggle").textContent = signup ? "Sudah punya akun? Masuk" : "Belum punya akun? Daftar";
};
form.onsubmit = async (ev) => {
  ev.preventDefault();
  const d = Object.fromEntries(new FormData(form)) as Record<string, string>;
  try {
    if (signup) await pb.collection("users").create({ email: d.email, password: d.password, passwordConfirm: d.password, name: d.name, phone: d.phone });
    await pb.collection("users").authWithPassword(d.email, d.password);
    $("auth-error").textContent = "";
    await start();
  } catch (e) {
    $("auth-error").textContent = msg(e);
  }
};

void start();
