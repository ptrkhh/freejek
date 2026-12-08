import type { RecordModel } from "pocketbase";
import { fj, pb } from "./pb";
import { setLocale } from "./i18n.svelte";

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
};

export const session = $state({ user: pb.authStore.record as RecordModel | null, config: null as Config | null });
pb.authStore.onChange((_token, record) => (session.user = record));

let booted: Promise<void> | undefined;
/** Loads the server config and refreshes the sign-in once per app start, so active people stay signed in. */
export function boot() {
  booted ??= (async () => {
    if (pb.authStore.isValid) {
      await pb.collection("users").authRefresh().catch((e) => e?.status === 401 && pb.authStore.clear());
      const l = session.user?.locale;
      if (l === "id" || l === "en") setLocale(l);
    }
    session.config = await fj<Config>("config").catch(() => null);
  })();
  return booted;
}

export async function signOut() {
  await unsubscribePush().catch(() => {});
  pb.authStore.clear();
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
