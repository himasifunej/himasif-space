-- AI agents working for a member (ADR 0004): a member's own AI (Muse on
-- WhatsApp, ChatGPT, Claude) may read and write that member's personal
-- reminders, and read the tasks they hold, once the member allows it.
--
-- ai_connections is one allowance: today a personal token the member made
-- in Pengaturan → Integrasi (kind 'token'); OAuth connections follow in the
-- same table. Only the SHA-256 of a token is kept, as for sessions. Scopes
-- narrow what the AI may do; the member's own rights narrow it further.
create table ai_connections (
    id             uuid primary key,
    user_id        uuid not null references users (id),
    kind           text not null default 'token' check (kind in ('token', 'oauth')),
    name           text not null check (length(name) between 1 and 60),
    scopes         text[] not null,
    token_hash     bytea unique,
    -- The last four characters of the token, to tell tokens apart.
    token_hint     text not null default '' check (length(token_hint) <= 8),
    created_at     timestamptz not null,
    last_used_at   timestamptz,
    expires_at     timestamptz,
    revoked_at     timestamptz,
    revoked_reason text not null default '',
    check (kind <> 'token' or token_hash is not null)
);
create index ai_connections_user on ai_connections (user_id, created_at desc);

-- Answers kept by an AI's idempotency key, so a request sent again (an
-- agent retrying) does not make a second reminder. Kept for a week.
create table ai_requests (
    connection_id uuid not null references ai_connections (id),
    key           text not null check (length(key) between 1 and 200),
    request_hash  text not null,
    response      jsonb not null,
    created_at    timestamptz not null,
    primary key (connection_id, key)
);
create index ai_requests_created on ai_requests (created_at);

-- A reminder may sit in a list the member names ("Tugas besar"), as in
-- Google Tasks, and may have no time at all ("edit video wisuda"): due_kind
-- 'none' keeps neither due_on nor due_at, and nothing is scheduled for it.
alter table reminders add column list text not null default '' check (length(list) <= 40);
alter table reminders drop constraint reminders_due_kind_check;
alter table reminders add constraint reminders_due_kind_check check (due_kind in ('date', 'instant', 'none'));
create index reminders_owner_list on reminders (owner_id, list) where list <> '';

-- Changes an AI made are audited as such: source 'ai', the connection in
-- request_id and the AI's name in after.via.
alter table audit_events drop constraint audit_events_source_check;
alter table audit_events add constraint audit_events_source_check check (source in ('api', 'wa', 'import', 'sync', 'system', 'cli', 'ai'));
