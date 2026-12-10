-- Freejek's tables, in Supabase Postgres.
-- The app reads its own rows straight from Supabase (the row-level security policies below) and gets live updates
-- through Supabase Realtime. Every write that has rules goes through the Go server, which connects as postgres and so
-- bypasses those policies. Text columns are never null ('' when empty); missing links, times and points are null.

create function public.touch() returns trigger language plpgsql as $$
begin
  new.updated := now();
  return new;
end $$;

-- A point is {"lon": …, "lat": …}, as the app and the server both write it.
create function public.is_point(p jsonb) returns boolean language sql immutable parallel safe as $$
  select jsonb_typeof(p->'lon') = 'number' and jsonb_typeof(p->'lat') = 'number'
$$;

-- Great-circle distance in km between two points.
create function public.geo_km(a jsonb, b jsonb) returns float8 language sql immutable parallel safe as $$
  select 12742 * asin(sqrt(
    power(sin(radians(((b->>'lat')::float8 - (a->>'lat')::float8) / 2)), 2) +
    cos(radians((a->>'lat')::float8)) * cos(radians((b->>'lat')::float8)) *
    power(sin(radians(((b->>'lon')::float8 - (a->>'lon')::float8) / 2)), 2)))
$$;

-- One row per account: what the app shows and the server needs. Email and password live in Supabase Auth.
create table public.users (
  id uuid primary key references auth.users on delete cascade,
  name text not null default '' check (length(name) <= 100),
  phone text not null default '' check (phone = '' or phone ~ '^\+628[1-9][0-9]{6,11}$'),
  share_phone boolean not null default false,
  emergency_phone text not null default '' check (emergency_phone = '' or emergency_phone ~ '^\+628[1-9][0-9]{6,11}$'),
  locale text not null default '' check (locale in ('', 'id', 'en')),
  rating_up integer not null default 0,
  rating_count integer not null default 0,
  staff boolean not null default false, -- gets a push for new drivers, reports and SOS
  created timestamptz not null default now(),
  updated timestamptz not null default now()
);

-- Sign-up sends name, phone, share_phone and locale as the account's metadata; this files them as the profile.
create function public.new_user() returns trigger language plpgsql security definer set search_path = '' as $$
begin
  insert into public.users (id, name, phone, share_phone, locale) values (
    new.id,
    left(trim(coalesce(new.raw_user_meta_data->>'name', '')), 100),
    case when new.raw_user_meta_data->>'phone' ~ '^\+628[1-9][0-9]{6,11}$' then new.raw_user_meta_data->>'phone' else '' end, -- a bad one mustn't fail the sign-up
    coalesce(new.raw_user_meta_data->>'share_phone', '') = 'true',
    case when new.raw_user_meta_data->>'locale' in ('id', 'en') then new.raw_user_meta_data->>'locale' else '' end);
  return new;
end $$;
revoke execute on function public.new_user() from public;
create trigger new_user after insert on auth.users for each row execute function public.new_user();

create table public.drivers (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null unique references public.users on delete cascade,
  status text not null default 'pending' check (status in ('pending', 'approved', 'rejected', 'suspended')),
  note text not null default '' check (length(note) <= 500),        -- staff's note to the driver
  vouched_by text not null default '' check (length(vouched_by) <= 120),
  vehicle_type text not null check (vehicle_type in ('bike', 'car')),
  vehicle_brand text not null check (vehicle_brand <> '' and length(vehicle_brand) <= 40),
  vehicle_model text not null check (vehicle_model <> '' and length(vehicle_model) <= 40),
  vehicle_color text not null check (vehicle_color <> '' and length(vehicle_color) <= 30),
  plate text not null check (plate ~ '^[A-Z]{1,2} [0-9]{1,4}( [A-Z]{1,3})?$'),
  -- Paths in Supabase Storage: photo and qris in the public "photos" bucket, the rest in the private "docs" one.
  photo text not null default '',
  ktp text not null default '',
  sim text not null default '',
  stnk text not null default '',
  selfie text not null default '',
  qris text not null default '',
  online boolean not null default false,
  location jsonb check (location is null or public.is_point(location)),
  location_at timestamptz,
  rating_up integer not null default 0,
  rating_count integer not null default 0,
  trip_count integer not null default 0,
  wake boolean not null default false, -- may be woken by a push when riders nearby find no driver
  woken_at timestamptz,
  code text not null default '' check (length(code) <= 8), -- their personal link, freejek.org/d/<code>
  created timestamptz not null default now(),
  updated timestamptz not null default now()
);
create unique index on public.drivers (code) where code <> '';
create index on public.drivers (online, status);

create table public.trips (
  id uuid primary key default gen_random_uuid(),
  rider uuid references public.users on delete set null,
  driver uuid references public.users on delete set null,
  preferred_driver uuid references public.users on delete set null,
  service text not null check (service in ('bike', 'car')),
  status text not null check (status in ('requested', 'accepted', 'arrived', 'ongoing', 'completed', 'cancelled', 'expired')),
  pickup jsonb not null check (public.is_point(pickup)),
  pickup_address text not null default '',
  pickup_note text not null default '',
  dropoff jsonb not null check (public.is_point(dropoff)),
  dropoff_address text not null default '',
  route text not null default '', -- polyline6
  distance_m integer not null default 0,
  duration_s integer not null default 0,
  fare integer not null,
  surge integer not null default 0,
  zone text not null default '',
  payment text not null check (payment in ('cash', 'qris')),
  pay_with integer not null default 0,
  offered integer not null default 0,
  share_token text not null default '',
  driver_location jsonb,
  driver_location_at timestamptz,
  accepted_at timestamptz,
  arrived_at timestamptz,
  started_at timestamptz,
  completed_at timestamptz,
  cancelled_at timestamptz,
  cancelled_by text not null default '' check (cancelled_by in ('', 'rider', 'driver', 'system')),
  cancel_reason text not null default '',
  ended_by text not null default '' check (ended_by in ('', 'rider', 'system')),
  -- What each side needs to find the other, copied at accept; phones only with consent, and only while live.
  rider_name text not null default '',
  rider_phone text not null default '',
  rider_rating integer not null default 0,
  rider_rating_count integer not null default 0,
  driver_name text not null default '',
  driver_phone text not null default '',
  driver_photo text not null default '',
  driver_rating integer not null default 0,
  driver_rating_count integer not null default 0,
  driver_trips integer not null default 0,
  vehicle text not null default '',
  plate text not null default '',
  driver_qris text not null default '',
  created timestamptz not null default now(),
  updated timestamptz not null default now()
);
create index on public.trips (status);
create index on public.trips (rider, created);
create index on public.trips (driver, created);
create unique index on public.trips (share_token) where share_token <> '';

create table public.offers (
  id uuid primary key default gen_random_uuid(),
  trip uuid not null references public.trips on delete cascade,
  driver uuid not null references public.users on delete cascade,
  status text not null check (status in ('pending', 'accepted', 'declined', 'expired', 'withdrawn')),
  expires_at timestamptz not null,
  pickup_m integer not null default 0,
  favorite boolean not null default false,
  -- A copy of the trip, so the driver decides without reading it.
  service text not null default '',
  pickup jsonb,
  pickup_address text not null default '',
  pickup_note text not null default '',
  dropoff jsonb,
  dropoff_address text not null default '',
  route text not null default '',
  distance_m integer not null default 0,
  fare integer not null default 0,
  surge integer not null default 0,
  payment text not null default '',
  pay_with integer not null default 0,
  rider_rating integer not null default 0,
  rider_rating_count integer not null default 0,
  created timestamptz not null default now(),
  updated timestamptz not null default now()
);
create index on public.offers (driver, status);
create index on public.offers (trip, status);

create table public.ratings (
  id uuid primary key default gen_random_uuid(),
  trip uuid not null references public.trips on delete cascade,
  author uuid references public.users on delete set null,
  subject uuid references public.users on delete set null,
  good boolean not null default false,
  tags jsonb not null default '[]',
  comment text not null default '',
  block boolean not null default false, -- keep these two apart in future dispatch
  created timestamptz not null default now()
);
create unique index on public.ratings (trip, author);
create index on public.ratings (subject);

create table public.favorites (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references public.users on delete cascade,
  driver uuid not null references public.users on delete cascade,
  driver_name text not null default '',
  driver_photo text not null default '',
  vehicle text not null default '',
  plate text not null default '',
  created timestamptz not null default now(),
  updated timestamptz not null default now()
);
create unique index on public.favorites (user_id, driver);

create table public.messages (
  id uuid primary key default gen_random_uuid(),
  trip uuid not null references public.trips on delete cascade,
  sender uuid references public.users on delete set null,
  text text not null check (text <> '' and length(text) <= 500),
  created timestamptz not null default now()
);
create index on public.messages (trip, created);

-- A rider's saved places (home, work, …). The app writes these itself.
create table public.places (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null default auth.uid() references public.users on delete cascade,
  kind text not null default 'other' check (kind in ('home', 'work', 'other')),
  name text not null default '' check (length(name) <= 60),
  address text not null default '' check (length(address) <= 200),
  location jsonb not null check (public.is_point(location)),
  created timestamptz not null default now(),
  updated timestamptz not null default now()
);
create index on public.places (user_id);

create table public.reports (
  id uuid primary key default gen_random_uuid(),
  user_id uuid references public.users on delete set null, -- a report outlives its sender's account
  trip uuid references public.trips on delete set null,
  kind text not null check (kind in ('sos', 'safety', 'lost_item', 'payment', 'driver', 'rider', 'app', 'other')),
  text text not null default '' check (length(text) <= 2000),
  location jsonb,
  status text not null default '' check (status in ('', 'open', 'closed')),
  reply text not null default '' check (length(reply) <= 2000), -- staff's answer, shown in the app
  created timestamptz not null default now(),
  updated timestamptz not null default now()
);
create index on public.reports (user_id);

-- Places with pickup rules, edited by staff in the Supabase dashboard; center is {"lon": …, "lat": …}.
create table public.zones (
  id uuid primary key default gen_random_uuid(),
  kind text not null check (kind in ('no_pickup', 'pickup_point')),
  name text not null check (name <> '' and length(name) <= 100),
  note text not null default '' check (length(note) <= 300),
  center jsonb not null check (public.is_point(center)),
  radius_m integer not null check (radius_m between 10 and 5000),
  active boolean not null default false,
  created timestamptz not null default now(),
  updated timestamptz not null default now()
);

-- Browsers that take push notifications. Server only.
create table public.devices (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references public.users on delete cascade,
  endpoint text not null unique,
  p256dh text not null,
  auth text not null,
  created timestamptz not null default now()
);
create index on public.devices (user_id);

-- Anonymous daily tallies (how riders answer the donation ask). Server only.
create table public.counters (
  day text not null,
  name text not null,
  count integer not null default 0,
  primary key (day, name)
);

-- The server's own settings, such as its push (VAPID) keys. Server only.
create table public.kv (
  key text primary key,
  value jsonb not null
);

create trigger touch before update on public.users for each row execute function public.touch();
create trigger touch before update on public.drivers for each row execute function public.touch();
create trigger touch before update on public.trips for each row execute function public.touch();
create trigger touch before update on public.offers for each row execute function public.touch();
create trigger touch before update on public.favorites for each row execute function public.touch();
create trigger touch before update on public.places for each row execute function public.touch();
create trigger touch before update on public.reports for each row execute function public.touch();
create trigger touch before update on public.zones for each row execute function public.touch();

-- Who reads and writes what from the app. Tables without a policy (devices, counters, kv) are the server's alone.
alter table public.users enable row level security;
alter table public.drivers enable row level security;
alter table public.trips enable row level security;
alter table public.offers enable row level security;
alter table public.ratings enable row level security;
alter table public.favorites enable row level security;
alter table public.messages enable row level security;
alter table public.places enable row level security;
alter table public.reports enable row level security;
alter table public.zones enable row level security;
alter table public.devices enable row level security;
alter table public.counters enable row level security;
alter table public.kv enable row level security;

-- Supabase gives new tables' truncate and trigger rights to the API roles; they get exactly what is granted below.
revoke all on all tables in schema public from anon, authenticated, service_role;
alter default privileges in schema public revoke all on tables from anon, authenticated, service_role;
grant usage on schema public to anon, authenticated;

create policy own on public.users for select to authenticated using (id = (select auth.uid()));
create policy edit_own on public.users for update to authenticated using (id = (select auth.uid())) with check (id = (select auth.uid()));
grant select on public.users to authenticated;
grant update (name, phone, share_phone, emergency_phone, locale) on public.users to authenticated; -- not ratings or staff

create policy own on public.drivers for select to authenticated using (user_id = (select auth.uid()));
create policy edit_own on public.drivers for update to authenticated using (user_id = (select auth.uid())) with check (user_id = (select auth.uid()));
grant select on public.drivers to authenticated;
grant update (wake) on public.drivers to authenticated; -- the rest goes through the server, which checks it

create policy member on public.trips for select to authenticated using ((select auth.uid()) in (rider, driver));
grant select on public.trips to authenticated;

create policy own on public.offers for select to authenticated using (driver = (select auth.uid()));
grant select on public.offers to authenticated;

create policy own on public.ratings for select to authenticated using (author = (select auth.uid()));
grant select on public.ratings to authenticated;

create policy own on public.favorites for select to authenticated using (user_id = (select auth.uid()));
create policy remove_own on public.favorites for delete to authenticated using (user_id = (select auth.uid()));
grant select, delete on public.favorites to authenticated;

create policy member on public.messages for select to authenticated using (
  exists (select 1 from public.trips t where t.id = trip and (select auth.uid()) in (t.rider, t.driver)));
grant select on public.messages to authenticated;

create policy own on public.places for all to authenticated using (user_id = (select auth.uid())) with check (user_id = (select auth.uid()));
grant select, delete on public.places to authenticated;
grant insert (kind, name, address, location), update (kind, name, address, location) on public.places to authenticated;

create policy own on public.reports for select to authenticated using (user_id = (select auth.uid()));
grant select on public.reports to authenticated;

create policy active on public.zones for select to anon, authenticated using (active);
grant select on public.zones to anon, authenticated;

-- Live updates in the app.
alter publication supabase_realtime add table public.trips, public.offers, public.messages;

-- Uploaded files: driver photos and QRIS codes are public (unguessable paths); documents are private to staff.
-- No storage policies: only the server, with the secret key, uploads or deletes.
insert into storage.buckets (id, name, public, file_size_limit, allowed_mime_types) values
  ('photos', 'photos', true, 5242880, array['image/jpeg', 'image/png', 'image/webp', 'image/heic']),
  ('docs', 'docs', false, 10485760, array['image/jpeg', 'image/png', 'image/webp', 'image/heic', 'application/pdf'])
on conflict (id) do nothing;
