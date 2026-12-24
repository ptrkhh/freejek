-- What a driver and a rider learn about each other ends with the offer or the trip, staff's check of a driver holds,
-- and an account can't fill the database.

-- A driver reads an offer while it is open and for a minute after, so the app sees how it ended; not the rider's
-- address in it for good.
drop policy own on public.offers;
create policy own on public.offers for select to authenticated using (
  driver = (select auth.uid()) and (status = 'pending' or updated > now() - interval '1 minute'));

-- When a trip goes to another driver, the new one doesn't read what the rider wrote to the last.
drop policy member on public.messages;
create policy member on public.messages for select to authenticated using (
  exists (select 1 from public.trips t where t.id = messages.trip and ((select auth.uid()) = t.rider
    or (select auth.uid()) = t.driver and messages.created >= t.accepted_at)));

-- Staff compared a driver's name with their KTP, so from then on only staff can change it.
create function public.keep_driver_name() returns trigger language plpgsql set search_path = '' as $$
begin
  if new.name <> old.name and current_user = 'authenticated' and exists (
    select 1 from public.drivers d where d.user_id = new.id and d.status in ('approved', 'suspended')) then
    raise exception 'staff checked this name' using errcode = '42501';
  end if;
  return new;
end $$;
create trigger keep_driver_name before update of name on public.users for each row execute function public.keep_driver_name();

-- The app writes saved places itself.
alter table public.places add constraint places_location_size_check check (length(location::text) <= 200);
create function public.cap_places() returns trigger language plpgsql set search_path = '' as $$
begin
  if (select count(*) from public.places p where p.user_id = new.user_id) >= 50 then
    raise exception 'too many places' using errcode = '23514';
  end if;
  return new;
end $$;
create trigger cap_places before insert on public.places for each row execute function public.cap_places();

-- The last status a driver was told about, so the sweep can push the result of staff's review.
alter table public.drivers add column told text not null default '';
update public.drivers set told = status;
