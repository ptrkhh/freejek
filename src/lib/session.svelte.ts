import type { User } from "@supabase/supabase-js";
import { android } from "./android";
import { fj, q, sb } from "./api";
import { setLocale } from "./i18n.svelte";
import { keep, keepBookings, kept, keptBookings } from "./kept";
import type { Row } from "./types";

export type Config = {
  search: boolean;
  routing: boolean;
  push_key: string;
  offer_seconds: number;
  /** Per service, per tariff zone, the legal bounds: a minimum fare covering the first min_km km, then a price per km.
   * min and per_km are the floor Freejek charges; max_min and max_per_km the ceiling (cars have no max_min). */
  tariffs: Record<string, Record<string, { min: number; min_km: number; per_km: number; max_min?: number; max_per_km: number }>>;
  donation: { qris: string; bank: string } | null;
  support: { whatsapp: string; hours: string } | null;
  /** The server can send email, so password resets work. */
  mail: boolean;
  /** Where drivers download the Android app, once there is one to offer. */
  apk: string;
  /** What isn't open yet (FJ_CLOSED): "" nothing, "car" rides by car, anything else every ride and driver sign-up. */
  closed: string;
};

// The profile as last seen, so the app opens signed in even offline.
const cached = () => JSON.parse(localStorage.getItem("fj.user") ?? "null") as Row | null;

/** user: the signed-in person's users row, plus their email. */
export const session = $state({ user: cached(), config: null as Config | null });

/** No rides and no driver sign-up yet: the site is a preview. */
export const closed = () => !!session.config?.closed && session.config.closed !== "car";

function show(user: Row | null, to?: string): Promise<never> | void {
  const last = session.user;
  const arrived = user && user.id !== last?.id;
  session.user = user;
  if (user) localStorage.setItem("fj.user", JSON.stringify(user));
  else {
    localStorage.removeItem("fj.user");
    sessionStorage.removeItem("fj.driver-draft"); // a half-filled driver form
    keep("rider", null);
    keep("driver", null);
    keepBookings([]);
    android?.offline(); // or its service goes on sending where this phone is
    if (last) {
      // What is on the screen was theirs too: load the page anew, and let nothing that waits for this go on meanwhile.
      // Only when somebody was signed in: an order begun signed out stays, and the new page finds nobody and rests.
      document.body.hidden = true; // the new page can take seconds
      if (to) location.replace(to);
      else location.reload();
      return new Promise(() => {});
    }
  }
  if (arrived) renewPush();
}

// Signing out drops this browser's push registration, and browsers drop them too. The permission stays, so nothing
// would ask again and pushes would stop unnoticed.
let leaving = false;
let renewing: Promise<unknown> | undefined;
function renewPush() {
  if (!leaving && session.user && pushState() === "granted") renewing = enablePush().catch(() => {});
}

/** Reads the person's profile again, e.g. after signing in. Keeps what it had when offline. */
export async function loadProfile(user?: User | null) {
  if (user === undefined) {
    const { data, error } = await sb.auth.getSession();
    if (error) return; // offline with an expired token; a revoked one signs out through onAuthStateChange
    user = data.session?.user ?? null;
  }
  if (!user) return show(null);
  const row = await q(sb.from("users").select().eq("id", user.id).maybeSingle()).catch(() => undefined);
  if (row !== undefined) return show(row && { ...row, email: user.email ?? "" });
}

// Sign-ins, sign-outs and token refreshes, also from other tabs. Deferred: supabase-js holds a lock while this runs,
// and a query from inside it would wait on that lock.
sb.auth.onAuthStateChange((event, s) => {
  if (event !== "INITIAL_SESSION") setTimeout(() => (s ? loadProfile(s.user) : leaving || show(null)));
});

let booted: Promise<void> | undefined;
/** Loads the sign-in and the server config once per app start. */
export function boot() {
  booted ??= (async () => {
    await loadProfile();
    // A sign-in that ended by itself, or a sign-out that was cut off, left this phone registered for that person's pushes.
    if (!session.user) unsubscribePush().catch(() => {});
    const l = session.user?.locale;
    if (l === "id" || l === "en") setLocale(l);
    session.config = await fj<Config>("config").catch(() => null);
    if (!session.config) booted = undefined; // the next screen asks again: without it, closed() can't know
    renewPush();
  })();
  return booted;
}

/** Saves fields of the person's own profile, which row security and column rights limit to name, phones and locale. */
export async function saveProfile(fields: Record<string, unknown>) {
  await q(sb.from("users").update(fields).eq("id", session.user!.id));
  show({ ...session.user!, ...fields });
}

export const leave = $state({ asking: false }); // the question is in src/routes/+layout.svelte

/** "Keluar": asks first during a ride or before a booked one, as the other person goes on waiting. */
export function askSignOut() {
  const id = session.user?.id;
  if (kept("rider", id) || kept("driver", id) || keptBookings(id).length) leave.asking = true;
  else signOut();
}

/** Signs out on this device and opens a page anew. Never returns: that page takes over. */
export async function signOut(to = "/") {
  leaving = true;
  const soon = (p?: Promise<unknown>) => Promise.race([p, new Promise((r) => setTimeout(r, 3000))]); // without signal it may never finish
  await soon(renewing); // a registration still on its way would arrive after the removal and outlive it
  await soon(unsubscribePush().catch(() => {}));
  await soon(sb.auth.signOut({ scope: "local" })); // this device only; it forgets the sign-in before it tells the server
  await show(null, to);
}

async function unsubscribePush() {
  const sub = await (await navigator.serviceWorker?.getRegistration())?.pushManager.getSubscription();
  // Either is enough, so neither waits for the other: the server drops the row of a browser that no longer takes pushes.
  if (sub) await Promise.allSettled([sub.unsubscribe(), session.user && fj("push", { endpoint: sub.endpoint }, "DELETE")]);
}

/** Asks for notification permission and registers this browser for pushes. False when not possible here. */
export async function enablePush(): Promise<boolean> {
  const key = session.config?.push_key;
  if (!key || !("serviceWorker" in navigator) || !("PushManager" in window) || !("Notification" in window)) return false;
  if ((await Notification.requestPermission()) !== "granted") return false;
  const reg = await navigator.serviceWorker.ready;
  const raw = atob(key.replace(/-/g, "+").replace(/_/g, "/"));
  const sub =
    (await reg.pushManager.getSubscription()) ??
    (await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: Uint8Array.from(raw, (c) => c.charCodeAt(0)) }));
  const json = sub.toJSON();
  await fj("push", { endpoint: json.endpoint, keys: json.keys });
  return true;
}

export const pushState = () => ("Notification" in window ? Notification.permission : "unsupported");
