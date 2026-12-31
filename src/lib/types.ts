import type { Point } from "./Map.svelte";

/** A row as Supabase returns it. Times are ISO strings; a time or id never set is null, text never set is "". */
export type Row = { id: string; created: string; updated: string; [field: string]: any };

export type Place = { name: string; address: string; lat: number; lon: number };

export type Service = "bike" | "car";

/** One way to make the ride: the route and fare differ by vehicle (cars avoid toll roads, motorbikes may not use them). */
export type QuoteOption = {
  service: Service;
  distance_m: number;
  duration_s: number;
  route: string;
  estimated: boolean;
  /** What the rider pays: the legal floor, plus surge. */
  fare: number;
  /** The extra while riders nearby outnumber free drivers; all of it goes to the driver. */
  surge: number;
  /** The legal maximum for this trip. */
  ceiling: number;
  drivers_nearby: number;
  /** Other riders within 3 km still waiting for a driver of this service. */
  riders_waiting: number;
  pickup_eta_s: number;
};

export type Quote = {
  zone: string;
  /** The clock at the pickup, in hours from UTC: 7 is WIB, 8 WITA, 9 WIT. */
  utc_offset: number;
  options: QuoteOption[];
  pickup_point: { name: string; note: string } | null;
};

export type TripStatus = "requested" | "accepted" | "arrived" | "ongoing" | "completed" | "cancelled" | "expired";

export interface Trip extends Row {
  rider: string;
  driver: string | null;
  /** The regular driver the rider asked for. */
  preferred_driver: string | null;
  service: Service;
  status: TripStatus;
  pickup: Point;
  pickup_address: string;
  pickup_note: string;
  dropoff: Point;
  dropoff_address: string;
  route: string;
  distance_m: number;
  duration_s: number;
  fare: number;
  /** The part of fare that came from surge. */
  surge: number;
  payment: "cash" | "qris";
  pay_with: number;
  offered: number;
  share_token: string;
  driver_location: Point | null;
  driver_location_at: string | null;
  zone: string;
  /** When the rider wanted to be picked up, if they booked ahead. The driver's wait counts from here. */
  pickup_at: string | null;
  accepted_at: string | null;
  arrived_at: string | null;
  started_at: string | null;
  completed_at: string | null;
  cancelled_at: string | null;
  cancelled_by: "" | "rider" | "driver" | "system";
  cancel_reason: string;
  /** Set when the driver never finished the ride: the rider ended it, or the server did, long past its time. */
  ended_by: "" | "rider" | "system";
  rider_name: string;
  rider_phone: string;
  rider_rating: number;
  rider_rating_count: number;
  driver_name: string;
  driver_phone: string;
  driver_photo: string;
  driver_rating: number;
  driver_rating_count: number;
  driver_trips: number;
  vehicle: string;
  plate: string;
  driver_qris: string;
}

export interface Offer extends Row {
  trip: string;
  status: "pending" | "accepted" | "declined" | "expired" | "withdrawn";
  expires_at: string;
  pickup_m: number;
  favorite: boolean;
  pickup: Point;
  pickup_address: string;
  pickup_note: string;
  dropoff: Point;
  dropoff_address: string;
  route: string;
  distance_m: number;
  fare: number;
  /** The part of fare that came from surge. */
  surge: number;
  payment: "cash" | "qris";
  pay_with: number;
  rider_rating: number;
  rider_rating_count: number;
  /** When the rider asked to be picked up, on a ride booked ahead that its driver handed back. */
  pickup_at: string | null;
}

/** A ride asked of one driver for a later time (server/fj/bookings.go). */
export interface Booking extends Row {
  rider: string;
  driver: string;
  status: "asked" | "accepted" | "declined" | "unanswered" | "cancelled" | "missed" | "departed";
  cancelled_by: "" | "rider" | "driver" | "system";
  pickup_at: string;
  utc_offset: number;
  answer_by: string;
  service: Service;
  pickup: Point;
  pickup_address: string;
  pickup_note: string;
  dropoff: Point;
  dropoff_address: string;
  distance_m: number;
  duration_s: number;
  fare: number;
  payment: "cash" | "qris";
  rider_name: string;
  rider_phone: string;
  rider_rating: number;
  rider_rating_count: number;
  driver_name: string;
  driver_phone: string;
  driver_photo: string;
  vehicle: string;
  plate: string;
}
export const open = (b: Booking) => b.status === "asked" || b.status === "accepted";

/** "Name, address" as stored on a trip, back into a Place. */
export function toPlace(label: string, at: Point): Place {
  const [name, ...rest] = label.split(", ");
  return { name, address: rest.join(", "), lat: at.lat, lon: at.lon };
}

export const live = (s: TripStatus) => s === "accepted" || s === "arrived" || s === "ongoing";
export const active = (s: TripStatus) => s === "requested" || live(s);
export const activeStatuses: TripStatus[] = ["requested", "accepted", "arrived", "ongoing"];

/** A point that was never set: null, or 0,0 from older code. */
export const located = (p: Point | null | undefined): Point | null => (p && (p.lat || p.lon) ? p : null);
