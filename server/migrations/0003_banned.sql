-- Plates and numbers of suspended drivers, so that one who deletes the account and signs up again is noticed. Kept
-- two years (the server's sweep deletes older ones). No policy: only the server and staff read it.
create table public.banned (
  driver uuid primary key, -- no reference: it outlives the account
  plate text not null,
  phone text not null,
  created timestamptz not null default now()
);
alter table public.banned enable row level security;
revoke all on public.banned from anon, authenticated, service_role;

create function public.keep_banned() returns trigger language plpgsql security definer set search_path = '' as $$
begin
  if new.status = 'suspended' then
    insert into public.banned (driver, plate, phone)
      select new.id, new.plate, u.phone from public.users u where u.id = new.user_id
      on conflict (driver) do update set plate = excluded.plate, phone = excluded.phone, created = now();
  elsif old.status = 'suspended' then -- staff changed their mind
    delete from public.banned where driver = new.id;
  end if;
  return new;
end $$;
revoke execute on function public.keep_banned() from public;
create trigger keep_banned after update of status on public.drivers for each row
  when (new.status <> old.status) execute function public.keep_banned();
insert into public.banned (driver, plate, phone)
  select d.id, d.plate, u.phone from public.drivers d join public.users u on u.id = d.user_id where d.status = 'suspended';

-- For staff, next to the application they are reviewing: its plate or number was suspended before.
alter table public.drivers add column banned_before boolean not null default false;
