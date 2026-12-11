package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/id"
)

// OAuthClient is an AI that asked to connect with OAuth (ADR 0004): one
// registered with DCR, or one known by its Client ID Metadata Document.
type OAuthClient struct {
	ClientID     string
	Kind         string // "dcr" or "cimd"
	Name         string
	RedirectURIs []string
	LogoURI      string
	ClientURI    string
	Metadata     json.RawMessage
	CreatedAt    time.Time
	FetchedAt    time.Time
}

// OAuthClient returns a client by its ID.
func (s *Store) OAuthClient(ctx context.Context, clientID string) (OAuthClient, error) {
	var c OAuthClient
	err := s.pool.QueryRow(ctx, `select client_id, kind, client_name, redirect_uris, logo_uri, client_uri, metadata, created_at, fetched_at
		from oauth_clients where client_id = $1`, clientID).Scan(&c.ClientID, &c.Kind, &c.Name, &c.RedirectURIs, &c.LogoURI, &c.ClientURI, &c.Metadata, &c.CreatedAt, &c.FetchedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return OAuthClient{}, ErrNotFound
	}
	return c, err
}

// SaveOAuthClient records a client, or refreshes a metadata document
// fetched again.
func (s *Store) SaveOAuthClient(ctx context.Context, c OAuthClient) error {
	if c.Metadata == nil {
		c.Metadata = json.RawMessage("{}")
	}
	_, err := s.pool.Exec(ctx, `insert into oauth_clients (client_id, kind, client_name, redirect_uris, logo_uri, client_uri, metadata, created_at, fetched_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		on conflict (client_id) do update set client_name = excluded.client_name, redirect_uris = excluded.redirect_uris,
		logo_uri = excluded.logo_uri, client_uri = excluded.client_uri, metadata = excluded.metadata, fetched_at = excluded.fetched_at`,
		c.ClientID, c.Kind, c.Name, c.RedirectURIs, c.LogoURI, c.ClientURI, c.Metadata, c.CreatedAt, c.FetchedAt)
	return err
}

// OAuthCode is an authorization code a member gave a client by tapping
// Izinkan.
type OAuthCode struct {
	ClientID      string
	UserID        id.ID
	Scopes        []string
	RedirectURI   string
	Resource      string
	CodeChallenge string
	CreatedAt     time.Time
	ExpiresAt     time.Time
	UsedAt        *time.Time
	ConnectionID  *id.ID
}

// CreateOAuthCode keeps a code by its hash.
func (s *Store) CreateOAuthCode(ctx context.Context, codeHash []byte, c OAuthCode) error {
	_, err := s.pool.Exec(ctx, `insert into oauth_codes (code_hash, client_id, user_id, scopes, redirect_uri, resource, code_challenge, created_at, expires_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		codeHash, c.ClientID, c.UserID, c.Scopes, c.RedirectURI, c.Resource, c.CodeChallenge, c.CreatedAt, c.ExpiresAt)
	return err
}

// OAuthCodeForUpdate locks a code by its hash within q.
func (s *Store) OAuthCodeForUpdate(ctx context.Context, q Querier, codeHash []byte) (OAuthCode, error) {
	var c OAuthCode
	err := q.QueryRow(ctx, `select client_id, user_id, scopes, redirect_uri, resource, code_challenge, created_at, expires_at, used_at, connection_id
		from oauth_codes where code_hash = $1 for update`, codeHash).Scan(&c.ClientID, &c.UserID, &c.Scopes, &c.RedirectURI, &c.Resource,
		&c.CodeChallenge, &c.CreatedAt, &c.ExpiresAt, &c.UsedAt, &c.ConnectionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return OAuthCode{}, ErrNotFound
	}
	return c, err
}

// UseOAuthCode marks a code used, naming the connection it made (nil when
// it was refused).
func (s *Store) UseOAuthCode(ctx context.Context, q Querier, codeHash []byte, connection *id.ID, now time.Time) error {
	_, err := q.Exec(ctx, `update oauth_codes set used_at = $2, connection_id = $3 where code_hash = $1`, codeHash, now, connection)
	return err
}

// OAuthToken is an access or refresh token of an OAuth connection.
type OAuthToken struct {
	ConnectionID id.ID
	Kind         string
	Scopes       []string
	CreatedAt    time.Time
	ExpiresAt    time.Time
	UsedAt       *time.Time
}

// CreateOAuthToken keeps a token by its hash.
func (s *Store) CreateOAuthToken(ctx context.Context, q Querier, tokenHash []byte, t OAuthToken) error {
	_, err := q.Exec(ctx, `insert into oauth_tokens (token_hash, connection_id, kind, scopes, created_at, expires_at)
		values ($1, $2, $3, $4, $5, $6)`, tokenHash, t.ConnectionID, t.Kind, t.Scopes, t.CreatedAt, t.ExpiresAt)
	return err
}

// OAuthTokenForUpdate locks a token by its hash within q, with its
// connection.
func (s *Store) OAuthTokenForUpdate(ctx context.Context, q Querier, tokenHash []byte) (OAuthToken, AIConnection, error) {
	var t OAuthToken
	c, err := scanAIConnection(q.QueryRow(ctx, `select `+aiConnectionColumns+`, t.connection_id, t.kind, t.scopes, t.created_at, t.expires_at, t.used_at
		from oauth_tokens t join ai_connections c on c.id = t.connection_id where t.token_hash = $1 for update of t`, tokenHash),
		&t.ConnectionID, &t.Kind, &t.Scopes, &t.CreatedAt, &t.ExpiresAt, &t.UsedAt)
	return t, c, err
}

// UseOAuthToken marks a refresh token used: it was rotated.
func (s *Store) UseOAuthToken(ctx context.Context, q Querier, tokenHash []byte, now time.Time) error {
	_, err := q.Exec(ctx, `update oauth_tokens set used_at = $2 where token_hash = $1`, tokenHash, now)
	return err
}

// AIConnectionByAccessToken returns the connection of an OAuth access
// token, its scopes and its account, with the errors of
// AIConnectionByToken; an access token past its hour is ErrAIExpired.
func (s *Store) AIConnectionByAccessToken(ctx context.Context, tokenHash []byte, now time.Time) (AIConnection, []string, User, error) {
	var u User
	var scopes []string
	var expires time.Time
	c, err := scanAIConnection(s.pool.QueryRow(ctx, `select `+aiConnectionColumns+`, t.scopes, t.expires_at, `+userColumnsU+`
		from oauth_tokens t join ai_connections c on c.id = t.connection_id join users u on u.id = c.user_id
		where t.token_hash = $1 and t.kind = 'access'`, tokenHash),
		&scopes, &expires, &u.ID, &u.Kind, &u.Email, &u.DisplayName, &u.PasswordHash, &u.EmailVerifiedAt, &u.DisabledAt, &u.CreatedAt, &u.UpdatedAt, &u.NIM)
	if err != nil {
		return AIConnection{}, nil, User{}, err
	}
	switch {
	case c.RevokedAt != nil:
		return c, scopes, u, ErrAIRevoked
	case !expires.After(now):
		return c, scopes, u, ErrAIExpired
	case u.DisabledAt != nil:
		return c, scopes, u, ErrAIAccountDisabled
	}
	_, err = s.pool.Exec(ctx, `update ai_connections set last_used_at = $2 where id = $1
		and (last_used_at is null or last_used_at < $2::timestamptz - interval '1 minute')`, c.ID, now)
	return c, scopes, u, err
}

// RevokeAIConnectionByID ends a connection whoever owns it (a refresh
// token used twice, a code used twice, a revocation request of its
// client), reporting whether it was in force.
func (s *Store) RevokeAIConnectionByID(ctx context.Context, q Querier, cid id.ID, reason string, now time.Time) (bool, error) {
	tag, err := q.Exec(ctx, `update ai_connections set revoked_at = $2, revoked_reason = $3 where id = $1 and revoked_at is null`, cid, now, reason)
	return tag.RowsAffected() > 0, err
}

// ActiveOAuthConnections returns the connections in force of a member with
// one client: connecting the same AI again replaces them.
func (s *Store) ActiveOAuthConnections(ctx context.Context, q Querier, uid id.ID, clientID string, now time.Time) ([]AIConnection, error) {
	rows, err := q.Query(ctx, `select `+aiConnectionColumns+` from ai_connections c
		where c.user_id = $1 and c.client_id = $2 and c.revoked_at is null and (c.expires_at is null or c.expires_at > $3)`, uid, clientID, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AIConnection, error) { return scanAIConnection(r) })
}

// SweepOAuth forgets codes and tokens that can no longer be used: codes
// expired a day ago, tokens expired, and rotated refresh tokens older
// than their lifetime (kept that long to catch a reuse).
func (s *Store) SweepOAuth(ctx context.Context, q Querier, now time.Time) error {
	if _, err := q.Exec(ctx, `delete from oauth_codes where expires_at < $1`, now.Add(-24*time.Hour)); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `delete from oauth_tokens where expires_at < $1`, now)
	return err
}
