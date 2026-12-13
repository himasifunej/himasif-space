package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/id"
)

// AIConnection is one allowance a member gave an AI to work for them
// (ADR 0004): today a personal token, later an OAuth connection.
type AIConnection struct {
	ID         id.ID
	UserID     id.ID
	Kind       string
	Name       string
	Scopes     []string
	TokenHint  string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	ExpiresAt  *time.Time
	RevokedAt  *time.Time
	// RevokedReason says who ended it: "member", "credentials" (a new
	// password, a recovery or a disabled account) or "maintainer".
	RevokedReason string
	// Agent is the AI it is for ("muse", "claude", "chatgpt", "gemini",
	// "other"), or "" for one made before 1.1.0.
	Agent string
	// The last refusal of a request that carried this token (a missing
	// scope, the rate limit): when, its reason code, and a detail such as
	// the scope that was needed.
	LastRefusedAt     *time.Time
	LastRefusedReason string
	LastRefusedDetail string
	// ClientID is the OAuth client of an OAuth connection, and Resource
	// the URI its tokens are for (the canonical URI of /mcp).
	ClientID *string
	Resource string
	// ConfirmInSpace is "Selalu minta persetujuanku di Space" (#125): the
	// AI may not run a draft from the chat, only send its /k/ link.
	ConfirmInSpace bool
}

const aiConnectionColumns = `c.id, c.user_id, c.kind, c.name, c.scopes, c.token_hint, c.created_at, c.last_used_at, c.expires_at, c.revoked_at, c.revoked_reason, c.agent, c.last_refused_at, c.last_refused_reason, c.last_refused_detail, c.client_id, c.resource, c.confirm_in_space`

func scanAIConnection(row pgx.Row, extra ...any) (AIConnection, error) {
	var c AIConnection
	err := row.Scan(append([]any{&c.ID, &c.UserID, &c.Kind, &c.Name, &c.Scopes, &c.TokenHint, &c.CreatedAt, &c.LastUsedAt, &c.ExpiresAt, &c.RevokedAt, &c.RevokedReason, &c.Agent, &c.LastRefusedAt, &c.LastRefusedReason, &c.LastRefusedDetail, &c.ClientID, &c.Resource, &c.ConfirmInSpace}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return AIConnection{}, ErrNotFound
	}
	return c, err
}

// CreateAIConnection records a connection whose token hashes to tokenHash.
func (s *Store) CreateAIConnection(ctx context.Context, q Querier, c AIConnection, tokenHash []byte) error {
	_, err := q.Exec(ctx, `insert into ai_connections (id, user_id, kind, name, scopes, token_hash, token_hint, created_at, expires_at, agent, client_id, resource, confirm_in_space)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		c.ID, c.UserID, c.Kind, c.Name, c.Scopes, tokenHash, c.TokenHint, c.CreatedAt, c.ExpiresAt, c.Agent, c.ClientID, c.Resource, c.ConfirmInSpace)
	return err
}

// AIConfirmInSpaceFor reports whether a member has "Selalu minta
// persetujuanku di Space" on for an AI they have connected: an active
// connection of the same OAuth client, or of the same known AI (agent
// other than "" and "other"), since an AI that registers anew each time
// (Gemini, by Dynamic Client Registration) comes with a new client.
func (s *Store) AIConfirmInSpaceFor(ctx context.Context, q Querier, uid id.ID, clientID, agent string, now time.Time) (bool, error) {
	var on bool
	err := q.QueryRow(ctx, `select exists (select 1 from ai_connections c
		where c.user_id = $1 and c.confirm_in_space and c.revoked_at is null and (c.expires_at is null or c.expires_at > $4)
		  and (c.client_id = $2 or ($3 not in ('', 'other') and c.agent = $3)))`, uid, clientID, agent, now).Scan(&on)
	return on, err
}

// NoteAIRefusal records that a request of a connection was refused, for
// its member's list, at most once a minute for the same reason (an AI
// hammering the rate limit does not write each time). Reason and detail
// are cut to their columns.
func (s *Store) NoteAIRefusal(ctx context.Context, cid id.ID, reason, detail string, now time.Time) error {
	if len(reason) > 40 {
		reason = reason[:40]
	}
	if len(detail) > 80 {
		detail = detail[:80]
	}
	_, err := s.pool.Exec(ctx, `update ai_connections set last_refused_at = $2, last_refused_reason = $3, last_refused_detail = $4
		where id = $1 and revoked_at is null and (last_refused_at is null or last_refused_reason <> $3
			or last_refused_detail <> $4 or last_refused_at < $2::timestamptz - interval '1 minute')`, cid, now, reason, detail)
	return err
}

// Why a known token is refused, so an AI can tell its member what to do.
var (
	ErrAIRevoked         = errors.New("ai connection revoked")
	ErrAIExpired         = errors.New("ai connection expired")
	ErrAIAccountDisabled = errors.New("ai connection's account disabled")
)

// AIConnectionByToken returns the connection of a token hash and its
// account. A connection revoked or expired, or of a disabled account, is
// returned with ErrAIRevoked, ErrAIExpired or ErrAIAccountDisabled; an
// unknown hash is ErrNotFound. It notes a connection in force as used, at
// most once a minute.
func (s *Store) AIConnectionByToken(ctx context.Context, tokenHash []byte, now time.Time) (AIConnection, User, error) {
	var u User
	c, err := scanAIConnection(s.pool.QueryRow(ctx, `select `+aiConnectionColumns+`, `+userColumnsU+`
		from ai_connections c join users u on u.id = c.user_id where c.token_hash = $1`, tokenHash),
		&u.ID, &u.Kind, &u.Email, &u.DisplayName, &u.PasswordHash, &u.EmailVerifiedAt, &u.DisabledAt, &u.CreatedAt, &u.UpdatedAt, &u.NIM)
	if err != nil {
		return AIConnection{}, User{}, err
	}
	switch {
	case c.RevokedAt != nil:
		return c, u, ErrAIRevoked
	case c.ExpiresAt != nil && !c.ExpiresAt.After(now):
		return c, u, ErrAIExpired
	case u.DisabledAt != nil:
		return c, u, ErrAIAccountDisabled
	}
	_, err = s.pool.Exec(ctx, `update ai_connections set last_used_at = $2 where id = $1
		and (last_used_at is null or last_used_at < $2::timestamptz - interval '1 minute')`, c.ID, now)
	return c, u, err
}

// AIConnectionActive revalidates a connection within an account
// transaction, as SessionActive does a session.
func (s *Store) AIConnectionActive(ctx context.Context, q Querier, cid, uid id.ID, now time.Time) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `select exists (select 1 from ai_connections where id = $1 and user_id = $2
		and revoked_at is null and (expires_at is null or expires_at > $3))`, cid, uid, now).Scan(&ok)
	return ok, err
}

// AIConnections lists a member's connections that are still in force, the
// newest first.
func (s *Store) AIConnections(ctx context.Context, q Querier, uid id.ID, now time.Time) ([]AIConnection, error) {
	rows, err := q.Query(ctx, `select `+aiConnectionColumns+` from ai_connections c
		where c.user_id = $1 and c.revoked_at is null and (c.expires_at is null or c.expires_at > $2)
		order by c.created_at desc, c.id`, uid, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AIConnection, error) { return scanAIConnection(r) })
}

// CountAIConnections counts a member's connections in force.
func (s *Store) CountAIConnections(ctx context.Context, q Querier, uid id.ID, now time.Time) (int, error) {
	var n int
	err := q.QueryRow(ctx, `select count(*) from ai_connections where user_id = $1 and revoked_at is null
		and (expires_at is null or expires_at > $2)`, uid, now).Scan(&n)
	return n, err
}

// RevokeAIConnection ends one of a member's connections, reporting whether
// one was in force.
func (s *Store) RevokeAIConnection(ctx context.Context, q Querier, cid, uid id.ID, reason string, now time.Time) (AIConnection, error) {
	return scanAIConnection(q.QueryRow(ctx, `update ai_connections c set revoked_at = $3, revoked_reason = $4
		where c.id = $1 and c.user_id = $2 and c.revoked_at is null returning `+aiConnectionColumns, cid, uid, now, reason))
}

// SetAIConfirmInSpace sets a member's connection's "Selalu minta
// persetujuanku di Space" and returns the connection.
func (s *Store) SetAIConfirmInSpace(ctx context.Context, q Querier, cid, uid id.ID, on bool) (AIConnection, error) {
	return scanAIConnection(q.QueryRow(ctx, `update ai_connections c set confirm_in_space = $3
		where c.id = $1 and c.user_id = $2 and c.revoked_at is null returning `+aiConnectionColumns, cid, uid, on))
}

// RevokeUserAIConnections ends every connection of an account.
func (s *Store) RevokeUserAIConnections(ctx context.Context, q Querier, uid id.ID, reason string, now time.Time) (int64, error) {
	tag, err := q.Exec(ctx, `update ai_connections set revoked_at = $2, revoked_reason = $3
		where user_id = $1 and revoked_at is null`, uid, now, reason)
	return tag.RowsAffected(), err
}

// AIRequest returns the answer kept for an idempotency key of a connection.
func (s *Store) AIRequest(ctx context.Context, q Querier, cid id.ID, key string) (hash string, response json.RawMessage, err error) {
	err = q.QueryRow(ctx, `select request_hash, response from ai_requests where connection_id = $1 and key = $2`, cid, key).Scan(&hash, &response)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	return hash, response, err
}

// SaveAIRequest keeps the answer to an idempotency key for a week, and
// forgets the answers older than that.
func (s *Store) SaveAIRequest(ctx context.Context, q Querier, cid id.ID, key, hash string, response any, now time.Time) error {
	b, err := json.Marshal(response)
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `delete from ai_requests where created_at < $1`, now.Add(-7*24*time.Hour)); err != nil {
		return err
	}
	_, err = q.Exec(ctx, `insert into ai_requests (connection_id, key, request_hash, response, created_at) values ($1, $2, $3, $4, $5)
		on conflict (connection_id, key) do nothing`, cid, key, hash, b, now)
	return err
}

// RecentTwinReminder returns an open reminder of owner made since since
// with the same title (ignoring case and outer spaces), time and list: what
// an AI that sends the same request again would make twice.
func (s *Store) RecentTwinReminder(ctx context.Context, q Querier, owner id.ID, r Reminder, since time.Time) (Reminder, error) {
	return scanReminder(q.QueryRow(ctx, `select `+columnsPrefixed("r")+` from reminders r
		where r.owner_id = $1 and r.completed_at is null and r.created_at >= $2
		and lower(btrim(r.title)) = lower(btrim($3)) and r.due_kind = $4
		and r.due_on is not distinct from $5 and r.due_at is not distinct from $6 and r.list = $7
		order by r.created_at desc limit 1`, owner, since, r.Title, r.DueKind, r.DueOn, r.DueAt, r.List))
}
