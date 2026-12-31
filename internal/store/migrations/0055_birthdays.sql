create table birthday_settings (
 period_id uuid not null, division_id uuid not null, settings jsonb not null,
 last_sync timestamptz, primary key(period_id,division_id),
 foreign key(period_id,division_id) references period_divisions(period_id,division_id)
);
create table birthday_people (
 period_id uuid not null, division_id uuid not null, id uuid not null,
 name text not null, cohort text not null, month_day text not null, phone text not null,
 officer boolean not null, active boolean not null default true,
 primary key(period_id,division_id,id),
 foreign key(period_id,division_id) references birthday_settings(period_id,division_id)
);
create unique index birthday_active_phone on birthday_people(period_id,division_id,phone) where active;
create table birthday_confirmations (
 period_id uuid not null, division_id uuid not null, person_id uuid not null, birthday date not null,
 actor_id uuid not null references users(id), confirmed_at timestamptz not null default now(),
 primary key(period_id,division_id,person_id,birthday),
 foreign key(period_id,division_id,person_id) references birthday_people(period_id,division_id,id)
);
