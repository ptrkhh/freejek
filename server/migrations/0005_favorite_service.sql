-- What a regular driver drives, so an order for them is for that vehicle: a car driver is never offered a motorbike order.
alter table public.favorites add column service text not null default 'bike' check (service in ('bike', 'car'));
update public.favorites f set service = d.vehicle_type from public.drivers d where d.user_id = f.driver;
