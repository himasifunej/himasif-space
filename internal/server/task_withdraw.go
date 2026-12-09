package server

import (
	"errors"
	"net/http"
	"slices"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// evidenceSubmittedTitle is the notification a submission sends its
// reviewers; withdrawing it takes back the unread ones.
const evidenceSubmittedTitle = "Hasil dikirim — perlu tinjauan"

// withdrawTaskEvidence is "Tarik kembali" (1.0.5): the one who handed in a
// result, or the task's PJ, takes it back before anyone reviewed it. The
// task returns to Dikerjakan (or to its earlier verdict), the history keeps
// what was withdrawn, and reviewers' unread "perlu tinjauan" goes away.
// Nobody is notified: nothing waits for them any more.
func (s *Server) withdrawTaskEvidence(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.TaskEvidenceWithdrawRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	eid, err := pathID(r, "evidenceId")
	if err != nil {
		return err
	}
	var out api.Task
	err = s.withTask(r, p, true, func(q store.Querier, _ api.Period, t *store.TaskRow) error {
		// A stale request is a conflict first: the submission it saw may
		// be gone already (taken back twice, or reviewed meanwhile).
		if err := taskVersion(t, req.ExpectedVersion); err != nil {
			return err
		}
		i := slices.IndexFunc(t.Evidence, func(x api.TaskEvidence) bool { return x.ID == eid })
		if i < 0 {
			return errNotFound
		}
		e := t.Evidence[i]
		if !canWithdrawEvidence(t, e, p.User.ID) {
			return fail(http.StatusForbidden, api.CodeForbidden, "Hanya yang menyerahkan hasil ini atau PJ tugasnya yang bisa menariknya kembali.")
		}
		if e.MatchStatus != api.MatchPending || i != len(t.Evidence)-1 {
			return conflict("Hasil ini sudah ditinjau, jadi tidak bisa ditarik kembali. Serahkan hasil baru bila perlu perbaikan.")
		}
		if t.Progress == api.TaskCancelled {
			return conflict("Tugas ini dibatalkan.")
		}
		if wa, err := s.store.EvidenceFromWhatsApp(r.Context(), q, eid); err != nil {
			return err
		} else if wa {
			return conflict("Hasil ini tercatat dari pesan WhatsApp dan tidak bisa ditarik dari aplikasi. Minta kadiv meninjaunya.")
		}
		before := t.Task
		if err := s.store.WithdrawTaskEvidence(r.Context(), q, t.ID, eid); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return conflict("Hasil ini sudah ditinjau, jadi tidak bisa ditarik kembali.")
			}
			return err
		}
		t.Evidence = slices.Delete(slices.Clone(t.Evidence), i, i+1)
		// Back to where the task stood before this submission: the
		// previous verdict, if any, and otherwise "Dikerjakan".
		t.Progress, t.MatchStatus = api.TaskDoing, api.MatchNone
		if n := len(t.Evidence); n > 0 {
			t.MatchStatus = t.Evidence[n-1].MatchStatus
			if t.MatchStatus == api.MatchVerified {
				t.Progress = api.TaskDone
			}
		}
		rank, err := s.store.TaskRank(r.Context(), q, t.PeriodID, t.ID, id.Nil, t.Progress)
		if err != nil {
			return err
		}
		t.Rank = rank
		if _, err := s.store.RemoveUnreadTaskNotifications(r.Context(), q, t.ID, evidenceSubmittedTitle, e.RecordedAt); err != nil {
			return err
		}
		if err := s.saveTaskMutation(r, q, p, t, "task.evidence.withdraw", "", before); err != nil {
			return err
		}
		out = t.Task
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, 200, out)
	return nil
}

// canWithdrawEvidence: the submitter, or the task's PJ for a submission
// by someone working on the task, while they may still move the task.
func canWithdrawEvidence(t *store.TaskRow, e api.TaskEvidence, user id.ID) bool {
	if !t.Permissions.Progress {
		return false
	}
	if e.SubmittedBy.ID == user {
		return true
	}
	return t.Assignee.ID == user && slices.Contains(taskPeople(t), e.SubmittedBy.ID)
}
