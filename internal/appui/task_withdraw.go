package appui

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
)

// "Tarik kembali" (1.0.5): while a submission waits for the kadiv, the one
// who handed it in (or the task's PJ) may take it back, and the task is
// Dikerjakan again. The server decides and checks again; it is reversible
// by handing in again, so one plain question is enough.

// taskWithdrawAPI is optional on TasksAPI so test doubles without it still
// satisfy it; the HTTP client implements it.
type taskWithdrawAPI interface {
	WithdrawTaskEvidence(context.Context, id.ID, id.ID, api.TaskEvidenceWithdrawRequest) (api.Task, error)
}

var _ taskWithdrawAPI = (*client.Client)(nil)

// pendingSubmission is the task's latest submission when it still waits
// for review.
func pendingSubmission(t api.Task) (api.TaskEvidence, bool) {
	n := len(t.Evidence)
	if n == 0 || t.Evidence[n-1].MatchStatus != api.MatchPending || t.Progress == api.TaskCancelled {
		return api.TaskEvidence{}, false
	}
	return t.Evidence[n-1], true
}

// canWithdrawSubmission mirrors the server: the submitter, or the PJ,
// while they may still move the task.
func (a *App) canWithdrawSubmission(t api.Task) bool {
	e, ok := pendingSubmission(t)
	if !ok || !t.Permissions.Progress || a.user.ID == id.Nil {
		return false
	}
	return e.SubmittedBy.ID == a.user.ID || t.Assignee.ID == a.user.ID
}

// taskWithdrawView is the "Tarik kembali" button and its question.
func (a *App) taskWithdrawView(c *ui.Context, t api.Task) {
	if !a.canWithdrawSubmission(t) {
		return
	}
	blocked := a.taskWriteBlocked() || a.offlineMode() || a.tasks.busy
	ui.Row(c.Key("withdraw-row")).Children(func() {
		b := outlineButton(c.Key("act-withdraw"), "Tarik kembali", "undo", false).Label("Tarik kembali hasil yang diserahkan").Disabled(blocked)
		if a.offlineMode() {
			b.Tooltip("Sambungkan ke internet untuk menarik hasil kembali")
		} else {
			b.Tooltip("Ambil lagi hasilmu sebelum kadiv meninjaunya")
		}
		if b.Clicked() && !blocked {
			a.tasks.withdrawOpen = true
		}
	})
	if !a.tasks.withdrawOpen {
		return
	}
	if confirmDialogView(c, &a.tasks.withdrawOpen, confirmDialog{key: "task-withdraw", title: "Tarik kembali hasil ini?",
		body:   "Kadiv belum meninjaunya. Tugas kembali ke Dikerjakan; kamu bisa memperbaiki lalu menyerahkan hasil lagi.",
		action: "Ya, tarik kembali", icon: "undo", busy: a.tasks.busy}) {
		a.withdrawSubmission(t)
	}
}

// withdrawSubmission sends "Tarik kembali" for the latest submission.
func (a *App) withdrawSubmission(t api.Task) {
	e, ok := pendingSubmission(t)
	if !ok {
		return
	}
	tid, version := t.ID, t.Version
	var saved api.Task
	a.mutateTaskOr("Tarik kembali", func(s TasksAPI) error {
		w, ok := s.(taskWithdrawAPI)
		if !ok {
			return fmt.Errorf("layanan tarik kembali belum tersedia")
		}
		var err error
		saved, err = w.WithdrawTaskEvidence(context.Background(), tid, e.ID, api.TaskEvidenceWithdrawRequest{ExpectedVersion: version})
		return err
	}, func() {
		a.tasks.withdrawOpen = false
		if cur := a.taskByID(tid); cur != nil && saved.ID == tid {
			*cur = saved
		}
		a.tasks.notice = "Hasil ditarik kembali. Tugas kembali ke Dikerjakan."
		a.toast("Hasil ditarik kembali", nil)
	}, func(string) {
		a.tasks.withdrawOpen = false
	})
}
