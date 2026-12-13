package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/id"
)

// AIAction is one effect of an AI draft that was carried out (migration
// 0051): a task made, a ping sent, a review, evidence. It is the member's
// history of what their AI did, and what Batalkan undoes.
type AIAction struct {
	ID           id.ID
	UserID       id.ID
	ConnectionID id.ID
	// ConnectionName is the AI's name ("Muse"), read with the action.
	ConnectionName string
	DraftID        id.ID
	Kind           string
	Summary        string
	People         string
	TaskID         *id.ID
	RefID          *id.ID
	TaskVersion    *int64
	Undo           json.RawMessage
	CreatedAt      time.Time
	UndoneAt       *time.Time
	UndoNote       string
}

const aiActionColumns = `a.id, a.user_id, a.connection_id, c.name, a.draft_id, a.kind, a.summary, a.people, a.task_id, a.ref_id, a.task_version, a.undo, a.created_at, a.undone_at, a.undo_note`

func scanAIAction(row pgx.Row) (AIAction, error) {
	var a AIAction
	err := row.Scan(&a.ID, &a.UserID, &a.ConnectionID, &a.ConnectionName, &a.DraftID, &a.Kind, &a.Summary, &a.People, &a.TaskID, &a.RefID, &a.TaskVersion, &a.Undo, &a.CreatedAt, &a.UndoneAt, &a.UndoNote)
	if errors.Is(err, pgx.ErrNoRows) {
		return AIAction{}, ErrNotFound
	}
	return a, err
}

// CreateAIAction records an effect of a carried-out draft.
func (s *Store) CreateAIAction(ctx context.Context, q Querier, a AIAction) error {
	undo := a.Undo
	if len(undo) == 0 {
		undo = json.RawMessage(`{}`)
	}
	_, err := q.Exec(ctx, `insert into ai_actions (id, user_id, connection_id, draft_id, kind, summary, people, task_id, ref_id, task_version, undo, created_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		a.ID, a.UserID, a.ConnectionID, a.DraftID, a.Kind, a.Summary, a.People, a.TaskID, a.RefID, a.TaskVersion, undo, a.CreatedAt)
	return err
}

// AIAction returns an action; with lock it is locked for update.
func (s *Store) AIAction(ctx context.Context, q Querier, aid id.ID, lock bool) (AIAction, error) {
	sql := `select ` + aiActionColumns + ` from ai_actions a join ai_connections c on c.id = a.connection_id where a.id = $1`
	if lock {
		sql += ` for update of a`
	}
	return scanAIAction(q.QueryRow(ctx, sql, aid))
}

// AIActionFilter narrows a member's history: one connection, only the
// actions made since Since and not undone (Untukku's active list).
type AIActionFilter struct {
	ConnectionID *id.ID
	ActiveSince  *time.Time
	Limit        int
}

// AIActions returns a member's actions, the newest first.
func (s *Store) AIActions(ctx context.Context, q Querier, uid id.ID, f AIActionFilter) ([]AIAction, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 100
	}
	rows, err := q.Query(ctx, `select `+aiActionColumns+` from ai_actions a join ai_connections c on c.id = a.connection_id
		where a.user_id = $1 and ($2::uuid is null or a.connection_id = $2)
		and ($3::timestamptz is null or (a.created_at > $3 and a.undone_at is null))
		order by a.created_at desc, a.id desc limit $4`, uid, f.ConnectionID, f.ActiveSince, f.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AIAction, error) { return scanAIAction(r) })
}

// MarkAIActionUndone records that an action was undone, with what came of
// it. It is ErrConflict when it already was.
func (s *Store) MarkAIActionUndone(ctx context.Context, q Querier, aid id.ID, note string, now time.Time) error {
	tag, err := q.Exec(ctx, `update ai_actions set undone_at = $2, undo_note = $3 where id = $1 and undone_at is null`, aid, now, note)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

// UnreviewTaskEvidence puts a reviewed submission back to waiting for
// review, as it was before the review an AI carried out (#125). status is
// the verdict the review gave; it is ErrNotFound when the submission no
// longer has it.
func (s *Store) UnreviewTaskEvidence(ctx context.Context, q Querier, tid, eid id.ID, status string) error {
	tag, err := q.Exec(ctx, `update task_evidence set match_status = 'pending', reviewed_at = null, reviewed_by = null, review_reason = '', review_side = ''
		where id = $1 and task_id = $2 and match_status = $3`, eid, tid, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

// PingFollowUps counts the deliveries of a ping still waiting for a later
// time (quiet hours, a snooze): what has not reached anyone yet.
func (s *Store) PingFollowUps(ctx context.Context, q Querier, pingID id.ID, now time.Time) (int, error) {
	var n int
	err := q.QueryRow(ctx, `select count(*) from delivery_recipients r join delivery_events e on e.id = r.event_id
		where e.event_key = $1 and r.status = 'queued' and r.available_at > $2`, "ping:"+pingID.String(), now).Scan(&n)
	return n, err
}

// CancelPingFollowUps cancels those deliveries; what was delivered stays.
func (s *Store) CancelPingFollowUps(ctx context.Context, q Querier, pingID id.ID, now time.Time) (int64, error) {
	tag, err := q.Exec(ctx, `update delivery_recipients r set status = 'cancelled' from delivery_events e
		where e.id = r.event_id and e.event_key = $1 and r.status = 'queued' and r.available_at > $2`, "ping:"+pingID.String(), now)
	return tag.RowsAffected(), err
}
