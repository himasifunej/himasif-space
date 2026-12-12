-- Confirmation in the chat (#125, owner's decision of 12 December 2026,
-- replacing the mandatory confirmation in Space of 0049): an AI shows its
-- member what a siapkan_* draft will do, asks "lanjut?" in the
-- conversation, and on "ya" runs it with jalankan_draf. Space keeps the
-- history of what was done, by which AI, when and for whom, and each
-- action can be undone from Space.
--
-- confirm_in_space is the member's switch per connection, "Selalu minta
-- persetujuanku di Space": with it, jalankan_draf refuses and answers a
-- /k/ link as before. confirmed_in says where a draft was confirmed.
alter table ai_connections add column confirm_in_space boolean not null default false;
alter table ai_drafts add column confirmed_in text check (confirmed_in in ('space', 'chat'));

-- One row per effect of a confirmed draft: each task made, the ping, the
-- review, the evidence. task_version is the task's version right after the
-- AI's action: Batalkan is refused once a person changed the task since.
-- ref_id is the ping or the evidence. undo keeps what undoing needs (the
-- review's verdict). A row is active in Untukku for 6 hours; it stays in
-- the connection's Riwayat and the audit log.
create table ai_actions (
    id            uuid primary key,
    user_id       uuid not null references users (id),
    connection_id uuid not null references ai_connections (id),
    draft_id      uuid not null references ai_drafts (id),
    kind          text not null check (kind in ('task', 'ping', 'review', 'evidence')),
    summary       text not null check (length(summary) between 1 and 300),
    people        text not null default '',
    task_id       uuid references tasks (id),
    ref_id        uuid,
    task_version  bigint,
    undo          jsonb not null default '{}',
    created_at    timestamptz not null,
    undone_at     timestamptz,
    undo_note     text not null default ''
);
create index ai_actions_user on ai_actions (user_id, created_at desc);
create index ai_actions_connection on ai_actions (connection_id, created_at desc);
