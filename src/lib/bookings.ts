import { q, sb, watch } from "./api";
import { firstName, when } from "./fmt";
import { t } from "./i18n.svelte";
import { keepBookings } from "./kept";
import { session } from "./session.svelte";
import { open, type Booking } from "./types";

export const DEPART_MS = 90 * 60000; // departFrom in server/fj/bookings.go
export const LATE_MS = 30 * 60000;

/** Time to do something about it: the driver may set out, or the rider sees that they haven't. */
export const due = (b: Booking, as: "rider" | "driver") =>
  b.status === "accepted" && when(b.pickup_at).getTime() - Date.now() <= (as === "driver" ? DEPART_MS : LATE_MS);

/** How a booking without a ride ended, to the person reading it. */
export function outcome(b: Booking, as: "rider" | "driver"): string {
  const rider = as === "rider";
  const other = rider ? firstName(b.driver_name) : b.rider_name || t("Penumpang");
  if (b.status === "declined") return rider ? t("{1} tidak bisa menjemputmu.", other) : t("Anda menjawab tidak bisa.");
  if (b.status === "unanswered") return rider ? t("{1} tidak menjawab, jadi pesanan ini berakhir.", other) : t("Anda tidak menjawab, jadi pesanan ini berakhir.");
  if (b.status === "missed") return rider ? t("{1} tidak berangkat, jadi pesanan ini berakhir.", other) : t("Anda tidak berangkat, jadi pesanan ini berakhir.");
  if (b.cancelled_by === as) return rider ? t("Kamu membatalkan pesanan ini. Tidak ada biaya apa pun.") : t("Anda membatalkan pesanan ini.");
  return rider ? t("{1} tidak jadi menjemputmu.", other) : t("Anda tidak perlu menjemput {1}.", other);
}

// The home screen keeps a booking that fell through until the rider has seen it at /pesanan: they were counting on it.
const SEEN = "seen-bookings";
export const markSeen = () => localStorage.setItem(SEEN, String(Date.now()));
export const fellThrough = (b: Booking) =>
  !open(b) &&
  b.status !== "departed" &&
  b.cancelled_by !== "rider" &&
  when(b.updated).getTime() > Number(localStorage.getItem(SEEN)) &&
  when(b.pickup_at).getTime() > Date.now() - 24 * 3600e3;

/** The signed-in person's bookings on these sides, soonest first, now and after every change: live, and every 30 s, as the
 * live connection can go quiet. null when they can't be read. Returns the stop. */
export function followBookings(sides: ("rider" | "driver")[], on: (list: Booking[] | null) => void): () => void {
  const id = session.user!.id;
  let stopped = false;
  const load = async () => {
    // Both sides, whoever asks: the copy on this phone is of all of them.
    const all = await q<Booking[]>(sb.from("bookings").select().or(`rider.eq.${id},driver.eq.${id}`).order("pickup_at")).catch(() => null);
    if (stopped) return;
    if (all) keepBookings(all);
    on(all && all.filter((b) => sides.some((s) => b[s] === id)));
  };
  const visible = () => document.visibilityState === "visible" && load();
  document.addEventListener("visibilitychange", visible);
  const poll = setInterval(visible, 30000);
  const stops = sides.map((s) => watch<Booking>("bookings", `${s}=eq.${id}`, load, load));
  load();
  return () => {
    stopped = true;
    document.removeEventListener("visibilitychange", visible);
    clearInterval(poll);
    stops.forEach((stop) => stop());
  };
}
