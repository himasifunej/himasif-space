package store

import (
	"context"
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
)

// EvidenceFromWhatsApp reports whether a submission was recorded from a
// WhatsApp message: its source rows keep pointing at it, so it cannot be
// taken back from the app.
func (s *Store) EvidenceFromWhatsApp(ctx context.Context, q Querier, eid id.ID) (bool, error) {
	var found bool
	err := q.QueryRow(ctx, `select exists(select 1 from wa_content_items where evidence_id=$1)
 or exists(select 1 from wa_drive_receipts where evidence_id=$1)`, eid).Scan(&found)
	return found, err
}

// WithdrawTaskEvidence removes a submission that was never reviewed
// ("Tarik kembali", 1.0.5). Its files stay on the task, free to be handed
// in again; the task's history keeps what was withdrawn. It returns
// ErrNotFound when the submission is not pending any more.
func (s *Store) WithdrawTaskEvidence(ctx context.Context, q Querier, tid, eid id.ID) error {
	if _, err := q.Exec(ctx, `update task_attachments set evidence_id=null where task_id=$1 and evidence_id=$2`, tid, eid); err != nil {
		return err
	}
	tag, err := q.Exec(ctx, `delete from task_evidence where id=$1 and task_id=$2 and match_status='pending'`, eid, tid)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

// RemoveUnreadTaskNotifications deletes the task's unread notifications
// titled title created since since: a "perlu tinjauan" that no longer
// asks anything. Read ones stay, as the reader saw them.
func (s *Store) RemoveUnreadTaskNotifications(ctx context.Context, q Querier, tid id.ID, title string, since time.Time) (int64, error) {
	tag, err := q.Exec(ctx, `delete from task_notifications where task_id=$1 and title=$2 and read_at is null and created_at>=$3`, tid, title, since)
	return tag.RowsAffected(), err
}
