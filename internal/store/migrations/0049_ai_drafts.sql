-- AI drafts (Space 1.1, note §12.1): what an AI prepares that touches other
-- people (tasks for others, a ping, an ACC or a revision request, evidence
-- that tells the reviewers) is not done at once. It is kept here as a
-- draft, with a preview, until its owner opens the confirmation link in
-- their own Space session and presses Setuju or Tolak. Confirmation never
-- happens in a chat: a forwarded message could carry a forged order.
--
-- link_hash is the SHA-256 of the random token of /k/<token>; the token
-- itself is only in the answer to the AI. A draft lasts 24 hours. On
-- Setuju the server runs Space's own handlers as the owner, so rights,
-- the Medhum ACC rule and closed periods are checked again then.
create table ai_drafts (
    id            uuid primary key,
    user_id       uuid not null references users (id),
    connection_id uuid not null references ai_connections (id),
    kind          text not null check (kind in ('tasks', 'ping', 'review', 'evidence')),
    summary       text not null check (length(summary) between 1 and 300),
    payload       jsonb not null,
    preview       jsonb not null,
    link_hash     bytea not null unique,
    status        text not null default 'pending' check (status in ('pending', 'confirmed', 'rejected')),
    result        jsonb,
    created_at    timestamptz not null,
    expires_at    timestamptz not null,
    decided_at    timestamptz,
    check ((status = 'pending') = (decided_at is null))
);
create index ai_drafts_pending on ai_drafts (user_id, expires_at) where status = 'pending';

-- One-time upload links for a photo of evidence an AI sets up for its
-- member: the bytes go to /unggah/<token> (the AI's own PUT, or the
-- member's browser), become an attachment of the task, and are named in
-- the evidence draft. Thirty minutes, one file.
create table ai_upload_links (
    token_hash    bytea primary key,
    draft_id      uuid not null references ai_drafts (id),
    user_id       uuid not null references users (id),
    task_id       uuid not null references tasks (id),
    created_at    timestamptz not null,
    expires_at    timestamptz not null,
    used_at       timestamptz,
    attachment_id uuid
);
create index ai_upload_links_draft on ai_upload_links (draft_id);
