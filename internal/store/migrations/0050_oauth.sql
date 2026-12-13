-- OAuth 2.1 for AI agents (ADR 0004, PR 2): a member connects their AI
-- with one tap on Izinkan instead of pasting a personal token.
--
-- oauth_clients are the AIs that asked: registered with Dynamic Client
-- Registration (kind 'dcr', client_id made by Space) or known by their
-- Client ID Metadata Document (kind 'cimd', client_id is the https URL of
-- the document, fetched and kept here as a cache).
create table oauth_clients (
    client_id     text primary key check (length(client_id) between 1 and 512),
    kind          text not null check (kind in ('dcr', 'cimd')),
    client_name   text not null default '' check (length(client_name) <= 200),
    redirect_uris text[] not null,
    logo_uri      text not null default '' check (length(logo_uri) <= 512),
    client_uri    text not null default '' check (length(client_uri) <= 512),
    metadata      jsonb not null default '{}',
    created_at    timestamptz not null,
    fetched_at    timestamptz not null
);

-- An OAuth connection is an ai_connections row of kind 'oauth' (no token
-- of its own: its tokens are in oauth_tokens), with the client it was
-- given to and the resource (the canonical URI of /mcp) its tokens are for.
alter table ai_connections add column client_id text references oauth_clients (client_id);
alter table ai_connections add column resource text not null default '' check (length(resource) <= 512);
create index ai_connections_client on ai_connections (user_id, client_id) where revoked_at is null;

-- Authorization codes: one use, a few minutes, kept as a hash and bound to
-- the client, the redirect URI, the resource and the PKCE challenge. Once
-- used, connection_id names what it made, so a second use revokes it.
create table oauth_codes (
    code_hash      bytea primary key,
    client_id      text not null references oauth_clients (client_id),
    user_id        uuid not null references users (id),
    scopes         text[] not null,
    redirect_uri   text not null,
    resource       text not null,
    code_challenge text not null,
    created_at     timestamptz not null,
    expires_at     timestamptz not null,
    used_at        timestamptz,
    connection_id  uuid references ai_connections (id)
);
create index oauth_codes_expires on oauth_codes (expires_at);

-- Access tokens (an hour) and refresh tokens (rotated on every use) of an
-- OAuth connection, as hashes. A refresh token used twice ends its
-- connection: someone else holds a copy.
create table oauth_tokens (
    token_hash    bytea primary key,
    connection_id uuid not null references ai_connections (id),
    kind          text not null check (kind in ('access', 'refresh')),
    scopes        text[] not null,
    created_at    timestamptz not null,
    expires_at    timestamptz not null,
    used_at       timestamptz
);
create index oauth_tokens_connection on oauth_tokens (connection_id);
create index oauth_tokens_expires on oauth_tokens (expires_at);
