import { fj } from "./api";

// The donation ask, Wikipedia-style but gentler: riders only, never a pop-up, never while ordering or riding.
// T1: a monthly recap on a receipt. T2: the menu item. T3: once in January. Everything is remembered on this phone only.
const KEY = "donate";
type State = { never?: boolean; snoozedUntil?: number; t1?: string; t3?: number };
const read = (): State => JSON.parse(localStorage.getItem(KEY) || "{}");
const write = (s: State) => localStorage.setItem(KEY, JSON.stringify(s));

/** Anonymous daily counts (no account, no trip): whether asking annoys people, and whether newcomers get to a fare. */
export const count = (name: "shown" | "tapped" | "snoozed" | "never" | "done" | "link_open" | "quote_open" | "form_open" | "tarif_tap") => fj("count", { name }).catch(() => {});

/** Whether a receipt may show the ask now: at most once a month (and once more in January), from the 3rd trip of the month. */
export function mayAsk(tripsThisMonth: number, now = new Date()): boolean {
  const s = read();
  if (s.never || (s.snoozedUntil ?? 0) > now.getTime() || tripsThisMonth < 3) return false;
  const month = now.toISOString().slice(0, 7);
  if (s.t1 !== month) return true;
  return now.getMonth() === 0 && s.t3 !== now.getFullYear();
}

export function asked(now = new Date()) {
  const s = read();
  if (s.t1 === now.toISOString().slice(0, 7) && now.getMonth() === 0) s.t3 = now.getFullYear();
  s.t1 = now.toISOString().slice(0, 7);
  write(s);
  count("shown");
}
export function snooze() {
  write({ ...read(), snoozedUntil: Date.now() + 30 * 864e5 });
  count("snoozed");
}
export function never() {
  write({ ...read(), never: true });
  count("never");
}
/** After someone donates, the receipt stops asking for a year, the January ask included. */
export function donated() {
  write({ ...read(), snoozedUntil: Date.now() + 365 * 864e5 });
  count("done");
}
