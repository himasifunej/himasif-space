-- Refleksi periode and the hari-H list of a division (#114, owner's
-- decisions of 11 Dec 2026).
--
-- Refleksi: twice a period (awal, after the mankep is shared; akhir), a
-- round opened by Kaderisasi or BPH with a deadline and fixed questions.
-- A reflection is not anonymous: Kaderisasi, BPH and the kadiv of the
-- filler's division read it. The filler edits their own while the round is
-- open.
--
-- Hari-H: a checklist of a division for one proker or event, in two parts
-- (persiapan, beres-beres pulang), checked together from phones.
--
-- note_id columns point at the typed note of #113 (kinds "refleksi" and
-- "list_hari_h"); they stay empty until that feature fills them.

-- Which division is Kaderisasi. Empty: the division with slug kader or
-- kaderisasi. Set by the organization admin when the slug differs.
create table reflection_settings (
    id                     boolean primary key default true check (id),
    kaderisasi_division_id uuid references divisions (id),
    -- The questions a new round starts with, per kind: [{"id","text"}].
    questions_awal         jsonb not null default '[]',
    questions_akhir        jsonb not null default '[]',
    updated_by             uuid references users (id),
    updated_at             timestamptz not null default now()
);

create table reflection_rounds (
    id           uuid primary key,
    period_id    uuid not null references periods (id),
    kind         text not null check (kind in ('awal', 'akhir')),
    title        text not null check (length(title) between 1 and 120),
    -- [{"id": "q1", "text": "…"}], 1 to 10 questions.
    questions    jsonb not null check (jsonb_typeof(questions) = 'array' and jsonb_array_length(questions) between 1 and 10),
    opens_at     timestamptz not null,
    closes_at    timestamptz not null,
    time_zone    text not null default 'Asia/Jakarta',
    -- Bumped when the deadline moves, so reminders are planned again.
    version      bigint not null default 1,
    created_by   uuid not null references users (id),
    created_at   timestamptz not null default now(),
    updated_at   timestamptz not null default now(),
    check (closes_at > opens_at)
);
-- One awal and one akhir round per period.
create unique index reflection_rounds_one_kind on reflection_rounds (period_id, kind);

create table reflections (
    id           uuid primary key,
    round_id     uuid not null references reflection_rounds (id),
    period_id    uuid not null references periods (id),
    user_id      uuid not null references users (id),
    -- [{"questionId": "q1", "text": "…"}]
    answers      jsonb not null check (jsonb_typeof(answers) = 'array'),
    note_id      uuid references notes (id),
    -- '' in the app, or the name of the AI that wrote it (ADR 0004).
    via          text not null default '' check (length(via) <= 80),
    submitted_at timestamptz not null,
    updated_at   timestamptz not null,
    version      bigint not null default 1,
    unique (round_id, user_id)
);
create index reflections_round on reflections (round_id, submitted_at);

create table harih_lists (
    id           uuid primary key,
    period_id    uuid not null,
    division_id  uuid not null,
    title        text not null check (length(title) between 1 and 120),
    -- The proker or event label (#113's proker label until it lands).
    proker       text not null default '' check (length(proker) <= 80),
    event_on     date,
    meeting_id   uuid references meetings (id),
    note_id      uuid references notes (id),
    copied_from  uuid references harih_lists (id),
    created_by   uuid not null references users (id),
    created_at   timestamptz not null default now(),
    updated_at   timestamptz not null default now(),
    archived_at  timestamptz,
    foreign key (period_id, division_id) references period_divisions (period_id, division_id)
);
create index harih_lists_division on harih_lists (period_id, division_id, created_at desc);

create table harih_items (
    id          uuid primary key,
    list_id     uuid not null references harih_lists (id) on delete cascade,
    section     text not null check (section in ('persiapan', 'pulang')),
    text        text not null check (length(text) between 1 and 200),
    quantity    integer check (quantity between 1 and 10000),
    -- Whose the thing is ("kabel roll punya Bagas"): a member, or a name.
    owner_id    uuid references users (id),
    owner_name  text not null default '' check (length(owner_name) <= 80),
    -- Who brings it or is in charge (PIC/pembawa).
    pic_id      uuid references users (id),
    pic_name    text not null default '' check (length(pic_name) <= 80),
    position    integer not null,
    checked_at  timestamptz,
    checked_by  uuid references users (id),
    created_by  uuid not null references users (id),
    created_at  timestamptz not null default now(),
    updated_at  timestamptz not null default now(),
    check ((checked_at is null) = (checked_by is null))
);
create index harih_items_list on harih_items (list_id, section, position);

-- Reminders of a reflection round go through the delivery queue.
alter table delivery_events drop constraint delivery_events_source_kind_check;
alter table delivery_events add constraint delivery_events_source_kind_check
    check (source_kind in ('task', 'meeting', 'reminder', 'ping', 'reflection'));

-- Realtime: clients of the period reload (0021).
create trigger reflection_rounds_realtime after insert or update or delete on reflection_rounds for each row execute function space_period_changed();
create trigger reflections_realtime after insert or update or delete on reflections for each row execute function space_period_changed();
create trigger harih_lists_realtime after insert or update or delete on harih_lists for each row execute function space_period_changed();

create function harih_item_changed() returns trigger language plpgsql as $$
declare target uuid; pid uuid;
begin
 if TG_OP='DELETE' then target := old.list_id; else target := new.list_id; end if;
 select period_id into pid from harih_lists where id=target;
 if pid is not null then perform pg_notify('space_changes',pid::text); end if;
 return null;
end;
$$;
create trigger harih_items_realtime after insert or update or delete on harih_items for each row execute function harih_item_changed();
