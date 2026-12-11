-- Pengetahuan HIMASIF and what AIs could not do (#112).
--
-- knowledge_versions is the organization's one knowledge page, as text
-- (Markdown), every saved version kept: the newest is the page. BPH and
-- kadiv save versions in Space; an AI never writes it, it proposes
-- (knowledge_proposals), and a BPH member or a kadiv accepts or rejects.
-- created_by is null for the starting text Space writes itself.
create table knowledge_versions (
    version    integer primary key check (version >= 1),
    body       text not null check (length(body) <= 60000),
    summary    text not null default '' check (length(summary) <= 200),
    source     text not null check (source in ('seed', 'app', 'proposal')),
    created_by uuid references users (id),
    created_at timestamptz not null,
    check ((source = 'seed') = (created_by is null))
);

-- An AI's proposal for one section of the page: a heading (an existing
-- "## " section to replace, or a new one to add) and its text, with why.
-- It is applied to the page as it is when accepted, not as it was.
create table knowledge_proposals (
    id            uuid primary key,
    section       text not null check (length(section) between 1 and 120),
    body          text not null check (length(body) between 1 and 8000),
    reason        text not null default '' check (length(reason) <= 1000),
    status        text not null default 'pending' check (status in ('pending', 'accepted', 'rejected')),
    base_version  integer not null,
    proposed_by   uuid not null references users (id),
    connection_id uuid references ai_connections (id),
    via           text not null default '',
    created_at    timestamptz not null,
    decided_by    uuid references users (id),
    decided_at    timestamptz,
    decision_note text not null default '' check (length(decision_note) <= 1000),
    version       integer references knowledge_versions (version),
    check ((status = 'pending') = (decided_at is null))
);
create index knowledge_proposals_pending on knowledge_proposals (created_at) where status = 'pending';

-- What members asked their AI that Space cannot do yet: a short summary
-- the AI wrote with the member's agreement (kind 'request'), never the
-- chat; and, logged by Space, tools an AI called that do not exist
-- ('unknown_tool') or that failed ('tool_failed'). pattern groups alike
-- needs in the weekly digest for the owner and admin.
create table ai_needs (
    id            uuid primary key,
    kind          text not null check (kind in ('request', 'unknown_tool', 'tool_failed')),
    pattern       text not null check (length(pattern) between 1 and 80),
    summary       text not null check (length(summary) between 1 and 500),
    tool          text not null default '' check (length(tool) <= 80),
    user_id       uuid not null references users (id),
    connection_id uuid references ai_connections (id),
    via           text not null default '',
    created_at    timestamptz not null
);
create index ai_needs_created on ai_needs (created_at);

-- One row per week the needs digest went out, so it is sent once.
create table ai_need_digest_runs (
    week_start    date not null,
    user_id       uuid not null references users (id),
    created_at    timestamptz not null,
    email_sent_at timestamptz,
    email_error   text not null default '',
    primary key (week_start, user_id)
);
