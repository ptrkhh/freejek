import PocketBase, { ClientResponseError } from "pocketbase";

// The Tauri app runs from tauri://localhost, so it talks to the public server; the web app to its own origin.
export const inTauri = "__TAURI_INTERNALS__" in window;
export const origin = inTauri ? "https://freejek.org" : location.origin;
export const pb = new PocketBase(origin);
pb.autoCancellation(false); // screens load several things at once on purpose

/** Calls one of Freejek's own routes (server/fj). Errors come back as ClientResponseError; see errorCode. */
export const fj = <T = any>(path: string, body?: unknown, method = body === undefined ? "GET" : "POST"): Promise<T> =>
  pb.send<T>("/api/fj/" + path, { method, body: body === undefined ? undefined : JSON.stringify(body), headers: { "Content-Type": "application/json" } });

/** The server's error code ("bad_state", "outside_area", …), or "offline", "rate_limited" or "server". */
export function errorCode(e: unknown): string {
  if (e instanceof ClientResponseError) {
    if (e.status === 0) return "offline";
    if (e.status === 429) return "rate_limited";
    return (e.response?.code as string) || (e.status === 401 ? "signed_out" : e.status === 400 ? "invalid" : "server");
  }
  return "server";
}

export const fileUrl = (path: string) => (path ? origin + path : "");

/** Opens a link outside the app: tel:, WhatsApp, maps. Tauri's webview would otherwise navigate away. */
export async function openExternal(url: string) {
  if (inTauri) {
    const { openUrl } = await import("@tauri-apps/plugin-opener");
    return openUrl(url);
  }
  if (/^(tel|sms|mailto):/.test(url)) location.href = url;
  else window.open(url, "_blank", "noopener");
}
