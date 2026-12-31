import { android } from "./android";
import { builtIn } from "./newcomer";
import { createClient, isAuthError, type PostgrestSingleResponse } from "@supabase/supabase-js";

// The desktop app runs from tauri://localhost, so it talks to the public server. The Android app opens the site itself,
// so a fix reaches every phone without an update.
export const ios = /iPhone|iPad|iPod/.test(navigator.userAgent);
export const inTauri = !!android || "__TAURI_INTERNALS__" in window;
export const inApp = !inTauri && builtIn(navigator.userAgent);
export const origin = inTauri && !android ? "https://freejek.org" : location.origin;

/** Where this site's tables are: the test site, staging.freejek.org, keeps its own beside the live ones in the same
 * Supabase project, so its accounts and trips never mix with real ones. Sign-up says it too, for the database. */
export const schema = new URL(origin).hostname.startsWith("staging.") ? "staging" : "public";

/** Supabase: sign-in, reading one's own rows (row security decides which) and live updates. The key is public by design. */
export const sb = createClient("https://esnqhohwnphcyibqwotr.supabase.co", "sb_publishable_SXgghV-on8VPsC80gspQ8w_pyfnKFri", { db: { schema } });

/** A failed call: the server's code ("bad_state", "outside_area", …) or "offline", "rate_limited", "server", …; see errors.ts. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly data: Record<string, any> = {},
  ) {
    super(code);
  }
}

/** Calls one of Freejek's own routes (server/fj), signed in if the person is. Errors come back as ApiError. */
export async function fj<T = any>(path: string, body?: unknown, method = body === undefined ? "GET" : "POST"): Promise<T> {
  const token = (await sb.auth.getSession()).data.session?.access_token;
  const headers: Record<string, string> = token ? { Authorization: "Bearer " + token } : {};
  const form = body instanceof FormData;
  if (body !== undefined && !form) headers["Content-Type"] = "application/json";
  let res: Response;
  try {
    res = await fetch(origin + "/api/fj/" + path, { method, headers, body: form ? body : body === undefined ? undefined : JSON.stringify(body) });
  } catch {
    throw new ApiError(0, "offline");
  }
  const json = res.status === 204 ? null : await res.json().catch(() => null);
  if (!res.ok) throw new ApiError(res.status, json?.code || (res.status === 429 ? "rate_limited" : "server"), json?.data);
  return json as T;
}

/** The data of a Supabase query, or an ApiError like fj's: "offline", "invalid" (with data.field), "not_allowed", … */
export async function q<T>(query: PromiseLike<PostgrestSingleResponse<T>>): Promise<T> {
  const { data, error, status } = await query;
  if (!error) return data;
  if (status === 0) throw new ApiError(0, "offline");
  if (status === 429) throw new ApiError(429, "rate_limited");
  const field = /constraint "[a-z]+_([a-z_]+?)_check"|column "([a-z_]+)"/.exec(error.message ?? "");
  const code: Record<string, string> = { "23514": "invalid", "23502": "invalid", "22001": "invalid", "22P02": "bad_request", "42501": "not_allowed", PGRST116: "not_found" };
  throw new ApiError(status, code[error.code] ?? "server", field ? { field: field[1] ?? field[2] } : {});
}

/** Calls on with each row of table matching filter (PostgREST style: "id=eq.…") that is added or changed, as far as row
 * security lets this person see it, and ready whenever the live connection (re)starts, so a screen can reload what it
 * missed meanwhile. Returns the stop. */
export function watch<T>(table: string, filter: string, on: (row: T, event: "INSERT" | "UPDATE") => void, ready?: () => void) {
  // Not DELETE: Supabase can't filter those, so they'd arrive for any row; and nothing deletes a row a screen shows.
  const ch = sb
    // wait: SUBSCRIBED, and so the reload, only once the change feed runs. Without it Realtime confirms first, and
    // after idling drops the changes of the next seconds.
    .channel(`${table}:${filter}:${crypto.randomUUID()}`, { config: { postgres_changes_options: { wait: true } } })
    .on("postgres_changes", { event: "INSERT", schema, table, filter }, (p) => on(p.new as T, "INSERT"))
    .on("postgres_changes", { event: "UPDATE", schema, table, filter }, (p) => on(p.new as T, "UPDATE"))
    .subscribe((status) => status === "SUBSCRIBED" && ready?.());
  return () => void sb.removeChannel(ch);
}

/** The error's code, for errors.ts. */
export function errorCode(e: unknown): string {
  if (e instanceof ApiError) return e.code;
  if (isAuthError(e)) {
    if (e.status === 429 || e.code === "over_request_rate_limit") return "rate_limited";
    return e.status ? (e.code ?? "server") : "offline"; // no status: the request never got an answer
  }
  return "server";
}

/** Opens a link outside the app: tel:, WhatsApp, maps. Tauri's webview would otherwise navigate away. */
export async function openExternal(url: string) {
  if (android) return android.open(url);
  if (inTauri) {
    const { openUrl } = await import("@tauri-apps/plugin-opener");
    return openUrl(url);
  }
  if (/^(tel|sms|mailto):/.test(url)) location.href = url;
  else window.open(url, "_blank", "noopener");
}
