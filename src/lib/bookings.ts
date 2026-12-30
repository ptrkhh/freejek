import { q, sb, watch } from "./api";
import { session } from "./session.svelte";
import type { Booking } from "./types";

/** The signed-in person's bookings on these sides, soonest first, now and after every change: live, and every 30 s, as the
 * live connection can go quiet. null when they can't be read. Returns the stop. */
export function followBookings(sides: ("rider" | "driver")[], on: (list: Booking[] | null) => void): () => void {
  const id = session.user!.id;
  let stopped = false;
  const load = async () => {
    const list = await q<Booking[]>(sb.from("bookings").select().or(sides.map((s) => `${s}.eq.${id}`).join(",")).order("pickup_at")).catch(() => null);
    if (!stopped) on(list);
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
