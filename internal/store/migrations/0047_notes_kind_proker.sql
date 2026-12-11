-- Catatan berjenis dan proker (Space 1.1, #113; keputusan owner 11 Des
-- 2026). No new kind of Space: the existing notes gain a kind, a
-- visibility and an optional proker; a proker is a row per period whose
-- main note is made with it; a meeting may belong to a proker and name its
-- notulen. Additive: older servers ignore the new columns and their
-- inserts take the defaults.

-- A proker (program kerja) of a period, made by the kadiv of its
-- organising division. note_id is its main note, made in the same
-- transaction. chair_id is the ketua proker, if any. Sie are not modelled:
-- they are section headings in the notes.
create table prokers (
    id                uuid primary key,
    period_id         uuid not null references periods (id),
    owner_division_id uuid not null,
    name              text not null check (length(name) between 1 and 120),
    chair_id          uuid references users (id),
    note_id           uuid unique references notes (id),
    created_by        uuid not null references users (id),
    created_at        timestamptz not null,
    updated_at        timestamptz not null,
    foreign key (period_id, owner_division_id) references period_divisions (period_id, division_id)
);
create unique index prokers_period_name on prokers (period_id, lower(name));

-- kind: '' (no kind, every note before 1.1), pribadi, proker, rapat,
-- list_hari_h, refleksi. More kinds may be added by a later migration.
-- visibility: private (only its writer), division (the Space, as before:
-- "Hanya divisi ini") or pengurus (every board member of the period may
-- read it). "Publik lewat tautan" stays a separate link (0031).
alter table notes add column kind text not null default ''
    check (kind in ('', 'pribadi', 'proker', 'rapat', 'list_hari_h', 'refleksi'));
alter table notes add column visibility text not null default 'division'
    check (visibility in ('private', 'division', 'pengurus'));
alter table notes add column proker_id uuid references prokers (id);
-- Who moved a note to the trash (deleted_at, 0006), so it can be restored.
alter table notes add column deleted_by uuid references users (id);
update notes set kind = 'rapat' where template_kind in ('meeting', 'evaluation', 'brief')
    or exists (select 1 from meetings m where m.note_id = notes.id);
create index notes_period_kind on notes (period_id, kind, updated_at desc) where deleted_at is null;
create index notes_proker on notes (proker_id) where proker_id is not null;

-- A meeting (rapat or eval) of a proker, and its notulen: anyone of the
-- period, chosen per meeting. The notulen may write that meeting's note.
alter table meetings add column proker_id uuid references prokers (id);
alter table meetings add column notetaker_id uuid references users (id);
create index meetings_proker on meetings (proker_id) where proker_id is not null;
