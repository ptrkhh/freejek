-- What each person was notified of, so a notification swiped away can still be read in the app, at /notifikasi. The
-- server writes it (see keep in push.go) and deletes it after 30 days.
create table public.notices (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references public.users on delete cascade,
  title text not null,
  body text not null,
  url text not null,
  read boolean not null default false,
  created timestamptz not null default now()
);
create index on public.notices (user_id, created desc);
create index on public.notices (created);
alter table public.notices enable row level security;
create policy own on public.notices for select to authenticated using (user_id = (select auth.uid()));
create policy edit_own on public.notices for update to authenticated using (user_id = (select auth.uid())) with check (user_id = (select auth.uid()));
grant select on public.notices to authenticated;
grant update (read) on public.notices to authenticated;
