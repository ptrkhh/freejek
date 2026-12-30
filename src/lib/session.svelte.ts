import type { User } from "@supabase/supabase-js";
import { android } from "./android";
import { fj, q, sb } from "./api";
import { setLocale } from "./i18n.svelte";
import { keep, keepBookings } from "./kept";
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

function show(user: Row | null) {
  const arrived = user && user.id !== session.user?.id;
  session.user = user;
  if (user) localStorage.setItem("fj.user", JSON.stringify(user));
  else {
    localStorage.removeItem("fj.user");
    sessionStorage.removeItem("fj.driver-draft"); // a half-filled driver form
    keep("rider", null);
    keep("driver", null);
    keepBookings([]);
    android?.offline(); // or its service goes on sending where this phone is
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
  if (row !== undefined) show(row && { ...row, email: user.email ?? "" });
}

// Sign-ins, sign-outs and token refreshes, also from other tabs. Deferred: supabase-js holds a lock while this runs,
// and a query from inside it would wait on that lock.
sb.auth.onAuthStateChange((event, s) => {
  if (event !== "INITIAL_SESSION") setTimeout(() => (s ? loadProfile(s.user) : show(null)));
});

let booted: Promise<void> | undefined;
/** Loads the sign-in and the server config once per app start. */
export function boot() {
  booted ??= (async () => {
    await loadProfile();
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

export async function signOut() {
  leaving = true;
  // A registration still on its way would arrive after the removal and outlive it. Not for long: it may never finish.
  await Promise.race([renewing, new Promise((r) => setTimeout(r, 3000))]);
  await unsubscribePush().catch(() => {});
  await sb.auth.signOut({ scope: "local" }); // this device only, as before
  show(null);
  leaving = false;
}

async function unsubscribePush() {
  const sub = await (await navigator.serviceWorker?.getRegistration())?.pushManager.getSubscription();
  if (sub) {
    await fj("push", { endpoint: sub.endpoint }, "DELETE");
    await sub.unsubscribe();
  }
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
