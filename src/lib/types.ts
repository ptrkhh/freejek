import type { RecordModel } from "pocketbase";
import type { Point } from "./Map.svelte";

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
  options: QuoteOption[];
  pickup_point: { name: string; note: string } | null;
};

export type TripStatus = "requested" | "accepted" | "arrived" | "ongoing" | "completed" | "cancelled" | "expired";

export interface Trip extends RecordModel {
  rider: string;
  driver: string;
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
  driver_location: Point;
  driver_location_at: string;
  zone: string;
  accepted_at: string;
  arrived_at: string;
  started_at: string;
  completed_at: string;
  cancelled_at: string;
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

export interface Offer extends RecordModel {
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
}

export const live = (s: TripStatus) => s === "accepted" || s === "arrived" || s === "ongoing";
export const active = (s: TripStatus) => s === "requested" || live(s);
export const activeFilter = "(status = 'requested' || status = 'accepted' || status = 'arrived' || status = 'ongoing')";

/** A GeoPoint field that was never set comes back as 0,0. */
export const located = (p: Point | null | undefined): Point | null => (p && (p.lat || p.lon) ? p : null);
