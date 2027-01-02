create table if not exists birthday_link_opens (
 period_id uuid not null,
 division_id uuid not null,
 person_id uuid not null,
 birthday date not null,
 opened_at timestamptz not null default now(),
 primary key(period_id, division_id, person_id, birthday),
 foreign key(period_id, division_id, person_id) references birthday_people(period_id, division_id, id)
);

-- Confirmations submitted via the private WA link have no Space user actor_id.
alter table birthday_confirmations
 alter column actor_id drop not null;

-- Realtime invalidation so Space UI updates when WA link events arrive (0021).
drop trigger if exists birthday_link_opens_realtime on birthday_link_opens;
create trigger birthday_link_opens_realtime
 after insert or update or delete on birthday_link_opens
 for each row execute function space_period_changed();

drop trigger if exists birthday_confirmations_realtime on birthday_confirmations;
create trigger birthday_confirmations_realtime
 after insert or update or delete on birthday_confirmations
 for each row execute function space_period_changed();
