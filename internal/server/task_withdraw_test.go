package server

import (
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// "Tarik kembali" (1.0.5): the PJ takes back a submission before the kadiv
// reviews it; the task is Dikerjakan again, the file can be handed in
// again, and the kadiv's unread "perlu tinjauan" is gone. After a review
// there is nothing to take back.
func TestTaskEvidenceWithdraw(t *testing.T) {
	o := newTaskOrg(t)
	withAttachmentDir(t, o)
	task := o.create(false)
	path := taskPath(task)
	proof := id.New()
	if c := o.call("PUT", taskAttachmentURL(task, proof, "bukti.txt"), o.member, "hasil", nil); c != 201 {
		t.Fatalf("upload = %d", c)
	}
	task = o.get(task, o.member)
	var e api.TaskEvidence
	if c := o.call("POST", path+"/evidence", o.member, api.TaskEvidenceRequest{AttachmentIDs: []id.ID{proof}, ExpectedVersion: task.Version}, &e); c != 201 {
		t.Fatalf("submit = %d", c)
	}
	unread := func() int {
		t.Helper()
		var n int
		if err := o.st.DB().QueryRow(t.Context(), `select count(*) from task_notifications where task_id=$1 and title=$2 and read_at is null`, task.ID, evidenceSubmittedTitle).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if unread() == 0 {
		t.Fatal("submission notified nobody")
	}
	task = o.get(task, o.member)
	withdraw := path + "/evidence/" + e.ID.String() + "/withdraw"
	// Only the one who handed it in (or the PJ) may take it back.
	o.wantStatus(403, "POST", withdraw, o.kadiv, api.TaskEvidenceWithdrawRequest{ExpectedVersion: task.Version})
	o.wantStatus(404, "POST", path+"/evidence/"+id.New().String()+"/withdraw", o.member, api.TaskEvidenceWithdrawRequest{ExpectedVersion: task.Version})
	o.wantStatus(409, "POST", withdraw, o.member, api.TaskEvidenceWithdrawRequest{ExpectedVersion: task.Version - 1})
	o.wantStatus(400, "POST", withdraw, o.member, api.TaskEvidenceWithdrawRequest{})

	var back api.Task
	if c := o.call("POST", withdraw, o.member, api.TaskEvidenceWithdrawRequest{ExpectedVersion: task.Version}, &back); c != 200 {
		t.Fatalf("withdraw = %d", c)
	}
	if back.Progress != api.TaskDoing || back.MatchStatus != api.MatchNone || len(back.Evidence) != 0 || back.Version != task.Version+1 {
		t.Fatalf("after withdraw %+v", back)
	}
	if n := unread(); n != 0 {
		t.Fatalf("unread perlu tinjauan = %d", n)
	}
	// The same request again is stale.
	o.wantStatus(409, "POST", withdraw, o.member, api.TaskEvidenceWithdrawRequest{ExpectedVersion: task.Version})
	var history api.List[api.TaskEvent]
	o.call("GET", path+"/history", o.kadiv, nil, &history)
	found := false
	for _, h := range history.Items {
		found = found || h.Action == "task.evidence.withdraw"
	}
	if !found {
		t.Fatalf("history %+v", history.Items)
	}

	// The file is free again; a rejected verdict comes back after a
	// withdrawn resubmission.
	task = o.get(task, o.member)
	if c := o.call("POST", path+"/evidence", o.member, api.TaskEvidenceRequest{AttachmentIDs: []id.ID{proof}, ExpectedVersion: task.Version}, &e); c != 201 {
		t.Fatalf("resubmit same file = %d", c)
	}
	task = o.get(task, o.kadiv)
	if c := o.call("POST", path+"/evidence/"+e.ID.String()+"/review", o.kadiv, api.TaskEvidenceReviewRequest{Matched: false, Reason: "Salah berkas", ExpectedVersion: task.Version}, nil); c != 200 {
		t.Fatalf("reject = %d", c)
	}
	task = o.get(task, o.member)
	// Reviewed: nothing to take back.
	o.wantStatus(409, "POST", path+"/evidence/"+e.ID.String()+"/withdraw", o.member, api.TaskEvidenceWithdrawRequest{ExpectedVersion: task.Version})
	if c := o.call("POST", path+"/evidence", o.member, api.TaskEvidenceRequest{URL: "https://drive.google.com/file/d/c", ExpectedVersion: task.Version}, &e); c != 201 {
		t.Fatalf("submit again = %d", c)
	}
	task = o.get(task, o.member)
	if c := o.call("POST", path+"/evidence/"+e.ID.String()+"/withdraw", o.member, api.TaskEvidenceWithdrawRequest{ExpectedVersion: task.Version}, &back); c != 200 {
		t.Fatalf("withdraw again = %d", c)
	}
	if back.Progress != api.TaskDoing || back.MatchStatus != api.MatchRejected || len(back.Evidence) != 1 {
		t.Fatalf("after second withdraw %+v", back)
	}

	// Accepted: 409 as well.
	if c := o.call("POST", path+"/evidence", o.member, api.TaskEvidenceRequest{URL: "https://drive.google.com/file/d/d", ExpectedVersion: back.Version}, &e); c != 201 {
		t.Fatalf("submit final = %d", c)
	}
	task = o.get(task, o.kadiv)
	if c := o.call("POST", path+"/evidence/"+e.ID.String()+"/review", o.kadiv, api.TaskEvidenceReviewRequest{Matched: true, ExpectedVersion: task.Version}, nil); c != 200 {
		t.Fatalf("accept = %d", c)
	}
	task = o.get(task, o.member)
	o.wantStatus(409, "POST", path+"/evidence/"+e.ID.String()+"/withdraw", o.member, api.TaskEvidenceWithdrawRequest{ExpectedVersion: task.Version})
	if task.Progress != api.TaskDone {
		t.Fatalf("accepted task %+v", task.Progress)
	}
}
