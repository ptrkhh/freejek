import { lang } from "./i18n.svelte";

/** Exact Rupiah, as on a receipt: "Rp 29.500", with a no-break space so "Rp" never wraps away from its amount. */
export const rupiah = (n: number) => "Rp\u00a0" + Math.round(n).toLocaleString("id-ID");

export const km = (m: number) => (m < 1000 ? `${Math.round(m / 10) * 10} m` : `${(m / 1000).toLocaleString(lang.locale === "id" ? "id-ID" : "en-US", { maximumFractionDigits: 1 })} km`);

export const minutes = (s: number) => `${Math.max(1, Math.round(s / 60))} ${lang.locale === "id" ? "mnt" : "min"}`;

const loc = () => (lang.locale === "id" ? "id-ID" : "en-GB");
/** Dates in text form ("2026-12-06 13:18:00.000Z", the server's store.DateTime) have a space, which older Safari can't parse. */
export const when = (d: string | Date) => (typeof d === "string" ? new Date(d.replace(" ", "T")) : d);
export const time = (d: string | Date) => when(d).toLocaleTimeString(loc(), { hour: "2-digit", minute: "2-digit" });
export const date = (d: string | Date) => when(d).toLocaleDateString(loc(), { day: "numeric", month: "short", year: "numeric" });
export const dateTime = (d: string | Date) => `${date(d)}, ${time(d)}`;

const zones: Record<number, string> = { 7: "WIB", 8: "WITA", 9: "WIT" };
/** "Kam, 31 Des, 06.00 WIB": a booking's time by the clock at the pickup, wherever this phone is. */
export function pickupTime(b: { pickup_at: string; utc_offset: number }): string {
  const d = new Date(when(b.pickup_at).getTime() + b.utc_offset * 3600e3);
  const day = d.toLocaleDateString(loc(), { weekday: "short", day: "numeric", month: "short", timeZone: "UTC" });
  return `${day}, ${d.toLocaleTimeString(loc(), { hour: "2-digit", minute: "2-digit", timeZone: "UTC" })} ${zones[b.utc_offset]}`;
}

/** "+6281234567890" from "0812-3456-7890", "62812…" or "+62 812…"; "" when it isn't an Indonesian mobile number. */
export function phone(input: string): string {
  const d = input.replace(/[^\d+]/g, "").replace(/^\+?62/, "0");
  return /^08[1-9]\d{6,11}$/.test(d) ? "+62" + d.slice(1) : "";
}
/** "0812-3456-7890" for display. */
export const showPhone = (e164: string) => (e164 ? ("0" + e164.slice(3)).replace(/^(\d{4})(\d{4})(\d+)$/, "$1-$2-$3") : "");

/** wa.me link with a prefilled message. */
export const whatsapp = (e164: string, text = "") => `https://wa.me/${e164.replace("+", "")}${text ? "?text=" + encodeURIComponent(text) : ""}`;

export const firstName = (name: string) => name.trim().split(/\s+/)[0] ?? "";
export const initials = (name: string) =>
  name.trim().split(/\s+/).slice(0, 2).map((w) => w[0]?.toUpperCase() ?? "").join("") || "?";
