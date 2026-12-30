-- Booking ahead: a rider asks one regular driver for a ride at a later time (see bookings.go). When the driver sets out,
-- it becomes a trip, and the booking only says which.
create table public.bookings (
  id uuid primary key default gen_random_uuid(),
  rider uuid not null references public.users on delete cascade,
  driver uuid not null references public.users on delete cascade,
  status text not null default 'asked' check (status in ('asked', 'accepted', 'declined', 'unanswered', 'cancelled', 'missed', 'departed')),
  cancelled_by text not null default '' check (cancelled_by in ('', 'rider', 'driver', 'system')),
  pickup_at timestamptz not null,
  utc_offset smallint not null check (utc_offset in (7, 8, 9)), -- the clock at the pickup: WIB, WITA or WIT
  answer_by timestamptz not null,
  reminded smallint not null default 0, -- how far the reminders are, see reminder in bookings.go
  service text not null check (service in ('bike', 'car')),
  pickup jsonb not null check (public.is_point(pickup)),
  pickup_address text not null default '',
  pickup_note text not null default '',
  dropoff jsonb not null check (public.is_point(dropoff)),
  dropoff_address text not null default '',
  route text not null default '',
  distance_m integer not null default 0,
  duration_s integer not null default 0,
  fare integer not null,
  zone text not null default '',
  payment text not null check (payment in ('cash', 'qris')),
  trip uuid references public.trips on delete set null,
  -- What each side needs to know the other by; phones only with consent, from the driver's yes until it ends.
  rider_name text not null default '',
  rider_phone text not null default '',
  rider_rating integer not null default 0,
  rider_rating_count integer not null default 0,
  driver_name text not null default '',
  driver_phone text not null default '',
  driver_photo text not null default '',
  vehicle text not null default '',
  plate text not null default '',
  created timestamptz not null default now(),
  updated timestamptz not null default now()
);
create index on public.bookings (rider, created);
create index on public.bookings (driver);
create index on public.bookings (status);
create trigger touch before update on public.bookings for each row execute function public.touch();
alter table public.bookings enable row level security;
-- Like an offer: the driver reads it while it is open and for a minute after, not the rider's address for good.
create policy member on public.bookings for select to authenticated using (
  rider = (select auth.uid()) or driver = (select auth.uid()) and (status in ('asked', 'accepted') or updated > now() - interval '1 minute'));
grant select on public.bookings to authenticated;
alter publication supabase_realtime add table public.bookings;

-- When the rider asked to be picked up, on a trip that was booked ahead. The driver may come early; the wait counts from here.
alter table public.trips add column pickup_at timestamptz;

-- A driver may also block a rider from a booking, where there is no trip.
alter table public.ratings alter column trip drop not null;
