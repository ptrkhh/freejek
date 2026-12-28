import type { Trip } from "./types";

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
