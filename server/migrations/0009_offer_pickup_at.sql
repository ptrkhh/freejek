-- When the rider asked to be picked up, on a ride booked ahead whose driver handed it back: the next one must know before accepting.
alter table public.offers add column pickup_at timestamptz;
