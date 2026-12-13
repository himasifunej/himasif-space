package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/id"
)

// AIDraft is something an AI prepared for its member that touches other
// people, waiting for the member to confirm it in Space (migration 0049).
// A pending draft past ExpiresAt is expired: it can no longer be
// confirmed, whatever its stored status says.
type AIDraft struct {
	ID           id.ID
	UserID       id.ID
	ConnectionID id.ID
	// ConnectionName is the AI's name ("Muse"), read with the draft.
	ConnectionName string
	Kind           string
	Summary        string
	Payload        json.RawMessage
	Preview        json.RawMessage
	Status         string
	Result         json.RawMessage
	CreatedAt      time.Time
	ExpiresAt      time.Time
	DecidedAt      *time.Time
	// ConfirmedIn is where it was confirmed: "space" or "chat" (#125).
	ConfirmedIn string
}

// Expired reports whether a pending draft can no longer be confirmed.
func (d AIDraft) Expired(now time.Time) bool {
	return d.Status == "pending" && !now.Before(d.ExpiresAt)
}

const aiDraftColumns = `d.id, d.user_id, d.connection_id, c.name, d.kind, d.summary, d.payload, d.preview, d.status, d.result, d.created_at, d.expires_at, d.decided_at, coalesce(d.confirmed_in, '')`

func scanAIDraft(row pgx.Row) (AIDraft, error) {
	var d AIDraft
	var result []byte
	err := row.Scan(&d.ID, &d.UserID, &d.ConnectionID, &d.ConnectionName, &d.Kind, &d.Summary, &d.Payload, &d.Preview, &d.Status, &result, &d.CreatedAt, &d.ExpiresAt, &d.DecidedAt, &d.ConfirmedIn)
	if errors.Is(err, pgx.ErrNoRows) {
		return AIDraft{}, ErrNotFound
	}
	if result != nil {
		d.Result = result
	}
	return d, err
}

// CreateAIDraft records a pending draft reached by the link whose token
// hashes to linkHash.
func (s *Store) CreateAIDraft(ctx context.Context, q Querier, d AIDraft, linkHash []byte) error {
	_, err := q.Exec(ctx, `insert into ai_drafts (id, user_id, connection_id, kind, summary, payload, preview, link_hash, created_at, expires_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		d.ID, d.UserID, d.ConnectionID, d.Kind, d.Summary, d.Payload, d.Preview, linkHash, d.CreatedAt, d.ExpiresAt)
	return err
}

// AIDraftByLink returns the draft of a confirmation link.
func (s *Store) AIDraftByLink(ctx context.Context, q Querier, linkHash []byte) (AIDraft, error) {
	return scanAIDraft(q.QueryRow(ctx, `select `+aiDraftColumns+` from ai_drafts d join ai_connections c on c.id = d.connection_id where d.link_hash = $1`, linkHash))
}

// AIDraft returns a draft; with lock it is locked for update.
func (s *Store) AIDraft(ctx context.Context, q Querier, did id.ID, lock bool) (AIDraft, error) {
	sql := `select ` + aiDraftColumns + ` from ai_drafts d join ai_connections c on c.id = d.connection_id where d.id = $1`
	if lock {
		sql += ` for update of d`
	}
	return scanAIDraft(q.QueryRow(ctx, sql, did))
}

// PendingAIDrafts returns a member's drafts that can still be confirmed,
// the oldest first (Untukku's "Menunggu konfirmasimu").
func (s *Store) PendingAIDrafts(ctx context.Context, q Querier, uid id.ID, now time.Time) ([]AIDraft, error) {
	rows, err := q.Query(ctx, `select `+aiDraftColumns+` from ai_drafts d join ai_connections c on c.id = d.connection_id
		where d.user_id = $1 and d.status = 'pending' and d.expires_at > $2 order by d.created_at limit 50`, uid, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AIDraft{}
	for rows.Next() {
		d, err := scanAIDraft(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// CountPendingAIDrafts counts the drafts one connection has waiting, which
// bounds how many an AI may pile up.
func (s *Store) CountPendingAIDrafts(ctx context.Context, q Querier, connectionID id.ID, now time.Time) (int, error) {
	var n int
	err := q.QueryRow(ctx, `select count(*) from ai_drafts where connection_id = $1 and status = 'pending' and expires_at > $2`, connectionID, now).Scan(&n)
	return n, err
}

// DecideAIDraft settles a pending draft as confirmed or rejected, with
// what came of it; in is where: "space" (the /k/ page or Untukku) or
// "chat" (jalankan_draf, #125).
func (s *Store) DecideAIDraft(ctx context.Context, q Querier, did id.ID, status, in string, result any, now time.Time) error {
	b, err := json.Marshal(result)
	if err != nil {
		return err
	}
	tag, err := q.Exec(ctx, `update ai_drafts set status = $2, result = $3, decided_at = $4, confirmed_in = $5 where id = $1 and status = 'pending'`, did, status, b, now, in)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

// SetAIDraftLink gives a pending draft a new confirmation link, whose
// token hashes to linkHash: the old link stops working.
func (s *Store) SetAIDraftLink(ctx context.Context, q Querier, did id.ID, linkHash []byte) error {
	_, err := q.Exec(ctx, `update ai_drafts set link_hash = $2 where id = $1 and status = 'pending'`, did, linkHash)
	return err
}

// SetAIDraftPayload replaces a pending draft's payload and preview, as when
// a photo arrives at its upload link.
func (s *Store) SetAIDraftPayload(ctx context.Context, q Querier, did id.ID, payload, preview json.RawMessage) error {
	_, err := q.Exec(ctx, `update ai_drafts set payload = $2, preview = $3 where id = $1 and status = 'pending'`, did, payload, preview)
	return err
}

// AIUploadLink is a one-time link to upload a photo of evidence.
type AIUploadLink struct {
	DraftID      id.ID
	UserID       id.ID
	TaskID       id.ID
	CreatedAt    time.Time
	ExpiresAt    time.Time
	UsedAt       *time.Time
	AttachmentID *id.ID
}

// CreateAIUploadLink records an upload link whose token hashes to hash.
func (s *Store) CreateAIUploadLink(ctx context.Context, q Querier, l AIUploadLink, hash []byte) error {
	_, err := q.Exec(ctx, `insert into ai_upload_links (token_hash, draft_id, user_id, task_id, created_at, expires_at) values ($1, $2, $3, $4, $5, $6)`,
		hash, l.DraftID, l.UserID, l.TaskID, l.CreatedAt, l.ExpiresAt)
	return err
}

// AIUploadLinkByToken returns an upload link, locked when lock is set.
func (s *Store) AIUploadLinkByToken(ctx context.Context, q Querier, hash []byte, lock bool) (AIUploadLink, error) {
	sql := `select draft_id, user_id, task_id, created_at, expires_at, used_at, attachment_id from ai_upload_links where token_hash = $1`
	if lock {
		sql += ` for update`
	}
	var l AIUploadLink
	err := q.QueryRow(ctx, sql, hash).Scan(&l.DraftID, &l.UserID, &l.TaskID, &l.CreatedAt, &l.ExpiresAt, &l.UsedAt, &l.AttachmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return AIUploadLink{}, ErrNotFound
	}
	return l, err
}

// UseAIUploadLink marks an upload link used for an attachment.
func (s *Store) UseAIUploadLink(ctx context.Context, q Querier, hash []byte, attachmentID id.ID, now time.Time) error {
	tag, err := q.Exec(ctx, `update ai_upload_links set used_at = $2, attachment_id = $3 where token_hash = $1 and used_at is null`, hash, now, attachmentID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

// SetAIDraftResult records what came of a confirmed draft.
func (s *Store) SetAIDraftResult(ctx context.Context, q Querier, did id.ID, result any) error {
	b, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `update ai_drafts set result = $2 where id = $1`, did, b)
	return err
}
