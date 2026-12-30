import { when } from "./fmt";
import type { Booking, Trip } from "./types";

// The running trip as last seen: a page that reloads without signal still shows the plate, the address and 112.
type Side = "rider" | "driver";
const key = (as: Side) => "fj.trip-" + as;

export function keep(as: Side, trip: Trip | null) {
  if (trip) localStorage.setItem(key(as), JSON.stringify(trip));
  else localStorage.removeItem(key(as));
}

/** This person's own, not that of whoever used the phone before them. */
export function kept(as: Side, user: string | undefined): Trip | null {
  const trip = JSON.parse(localStorage.getItem(key(as)) ?? "null") as Trip | null;
  return trip && trip[as] === user ? trip : null;
}

// The rides booked for later that are certain, too: a driver on the way without signal must find the address, and be able
// to call. So the other's phone number is in it, if they share it.
const BOOKINGS = "fj.bookings";

export function keepBookings(list: Booking[]) {
  const sure = list.filter((b) => b.status === "accepted");
  if (sure.length) localStorage.setItem(BOOKINGS, JSON.stringify(sure));
  else localStorage.removeItem(BOOKINGS);
}

/** This person's own. Not one that was due an hour ago: the server ends them after half an hour, and the rest is for a phone
 * with a wrong clock. */
export function keptBookings(user: string | undefined): Booking[] {
  const all = JSON.parse(localStorage.getItem(BOOKINGS) ?? "[]") as Booking[];
  const sure = all.filter((b) => (b.rider === user || b.driver === user) && when(b.pickup_at).getTime() > Date.now() - 3600e3);
  if (sure.length < all.length) keepBookings(sure);
  return sure;
}
