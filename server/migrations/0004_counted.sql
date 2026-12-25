-- Whether a completed ride counts towards ratings and the public numbers: the driver's phone was near the pickup when it
-- started and near the destination when it ended (see near in trips.go). Rides from before this check stay counted.
alter table public.trips add column counted boolean not null default true;
