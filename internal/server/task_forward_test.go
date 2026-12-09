package server

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// TestTaskForwardToNewPeriod: unfinished work of the old period goes on
// to the new one only when a manager of the new period forwards it, with
// a new PJ and a link both ways; the old task keeps its PJ and progress,
// stops reminding, and cannot be forwarded twice (PER-06, PER-08, AC-11).
// It works while the new period is in preparation and after the old one
// is closed.
func TestTaskForwardToNewPeriod(t *testing.T) {
	o := newTaskOrg(t) // 2025/2026 active; kadiv + PJ Mediatek, a Humas member
	ctx := context.Background()
	p1 := o.period
	loc, err := timeutil.LoadZone(p1.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	// A deadline tomorrow in the period's zone has its day-of reminder
	// within the scheduler's 48 hours, whatever the hour now.
	tomorrow := timeutil.DateOf(o.srv.now().In(loc)).AddDays(1)
	oldTask := func(title string) api.Task {
		t.Helper()
		req := o.taskRequest()
		req.Title, req.DeadlineDate, req.PostingDate = title, &tomorrow, nil
		var task api.Task
		if c := o.call("POST", "/api/spaces/"+o.spaces["division-mediatek"].String()+"/tasks", o.kadiv, req, &task); c != 201 {
			t.Fatalf("create %q = %d", title, c)
		}
		return task
	}
	open := oldTask("Laporan pertanggungjawaban")
	later := oldTask("Arsip foto kegiatan")
	other := oldTask("Dokumentasi rapat akhir")
	cancelled := oldTask("Poster yang batal")
	o.wantStatus(200, "POST", taskPath(cancelled)+"/move", o.kadiv, api.TaskMoveRequest{Progress: api.TaskCancelled, ExpectedVersion: cancelled.Version, Reason: "Acara batal"})

	// The new period, still in preparation: the PJ who stays becomes its
	// Mediatek kadiv, and a new member joins.
	var p2 api.Period
	if c := o.call("POST", "/api/periods", o.admin, api.CreatePeriodRequest{Label: "2026/2027",
		StartsOn: p1.EndsOn.AddDays(1), EndsOn: p1.EndsOn.AddDays(365)}, &p2); c != http.StatusCreated {
		t.Fatalf("create p2 = %d", c)
	}
	var inv api.Invitation
	if c := o.call("POST", o.scope(p2.ID, "mediatek")+"/invitations", o.admin, api.InviteRequest{Email: "task-member@himasif.test"}, &inv); c != 201 {
		t.Fatalf("invite = %d", c)
	}
	tok := param(t, o.mail.last(t, "task-member@himasif.test").Text, "token")
	if c := o.call("POST", "/api/auth/invitations/accept", o.member, api.InvitationAcceptRequest{Token: tok}, nil); c != 200 {
		t.Fatalf("accept = %d", c)
	}
	o.wantStatus(200, "PUT", o.scope(p2.ID, "mediatek")+"/kadiv", o.admin, api.SetKadivRequest{UserID: o.memberID})
	newKadiv := o.member
	newTok, newMember := o.join(newKadiv, p2.ID, "mediatek", "baru@himasif.test", "Anggota Baru")
	var l api.List[api.Space]
	o.call("GET", "/api/periods/"+p2.ID.String()+"/spaces", o.admin, nil, &l)
	newSpaces := map[string]id.ID{}
	for _, s := range l.Items {
		newSpaces[s.Code] = s.ID
	}

	// Who may forward is shown on the task: a manager of the new period.
	if !o.get(open, newKadiv).Permissions.Forward {
		t.Error("new kadiv is not offered to forward")
	}
	if o.get(open, o.kadiv).Permissions.Forward {
		t.Error("forward offered to someone who manages nothing in a newer period")
	}
	// The organization admin runs the period change and may forward
	// anyone's unfinished task (owner's decision, 8 Dec 2026).
	if !o.get(open, o.admin).Permissions.Forward {
		t.Error("admin is not offered to forward")
	}
	if o.get(cancelled, newKadiv).Permissions.Forward {
		t.Error("forward offered for a cancelled task")
	}

	// Reminders of the old task run before it is forwarded.
	pending := func(tid id.ID) int {
		t.Helper()
		if err := o.srv.schedule(ctx); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := o.st.DB().QueryRow(ctx, `select count(*) from delivery_events where source_kind='task' and source_id=$1 and cancelled_at is null`, tid).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if pending(open.ID) == 0 {
		t.Fatal("no reminder for the old task to begin with")
	}

	path := taskPath(open) + "/forward"
	req := api.TaskForwardRequest{TargetSpaceID: newSpaces["division-mediatek"], AssigneeID: newMember.User.ID, Reason: "Diteruskan saat serah terima"}
	// Refused: the old kadiv manages no tasks there; the new member
	// manages none either and cannot read the old task.
	for name, tok := range map[string]string{"old kadiv": o.kadiv, "new member": newTok} {
		if c, _ := o.errCode("POST", path, tok, req); c != 403 {
			t.Errorf("%s forwards = %d, want 403", name, c)
		}
	}
	// Refused: a Space of the same period, a PJ not in the target
	// division, a cancelled task.
	same := req
	same.TargetSpaceID = o.spaces["division-humas"]
	if c, _ := o.errCode("POST", path, newKadiv, same); c != 400 {
		t.Errorf("same period = %d, want 400", c)
	}
	stranger := req
	stranger.AssigneeID = o.peerID
	if c, _ := o.errCode("POST", path, newKadiv, stranger); c != 400 {
		t.Errorf("PJ outside the target division = %d, want 400", c)
	}
	if c, _ := o.errCode("POST", taskPath(cancelled)+"/forward", newKadiv, req); c != 409 {
		t.Errorf("cancelled task = %d, want 409", c)
	}

	// Forwarded while the old period is active and the new one prepares,
	// with a new Deadline.
	due := timeutil.DateOf(o.srv.now().In(loc)).AddDays(1)
	withDue := req
	withDue.DeadlineDate = &due
	var fwd api.Task
	if c := o.call("POST", path, newKadiv, withDue, &fwd); c != 201 {
		t.Fatalf("forward = %d", c)
	}
	oldNumber := open.Numbers[o.spaces["division-mediatek"].String()]
	if fwd.ID == open.ID || fwd.PeriodID != p2.ID || fwd.Assignee.ID != newMember.User.ID || fwd.Progress != api.TaskTodo ||
		fwd.Title != open.Title || fwd.ExpectedOutput != open.ExpectedOutput || fwd.Description != open.Description ||
		fwd.DeadlineDate == nil || *fwd.DeadlineDate != due || fwd.PostingDate != nil {
		t.Errorf("forwarded task %+v", fwd)
	}
	if n := fwd.Numbers[newSpaces["division-mediatek"].String()]; n != 1 {
		t.Errorf("new number %v, want #1 in the new Space", fwd.Numbers)
	}
	if f := fwd.ForwardedFrom; f == nil || f.TaskID != open.ID || f.PeriodID != p1.ID || f.PeriodLabel != p1.Label || f.Number != oldNumber {
		t.Errorf("forwarded from %+v", fwd.ForwardedFrom)
	}
	// The old task keeps its PJ, progress and version; it shows where it
	// went.
	left := o.get(open, o.kadiv)
	if left.Assignee.ID != o.memberID || left.Progress != api.TaskTodo || left.Version != open.Version {
		t.Errorf("old task changed: %+v", left)
	}
	if f := left.ForwardedTo; f == nil || f.TaskID != fwd.ID || f.PeriodID != p2.ID || f.PeriodLabel != "2026/2027" || f.Number != 1 {
		t.Errorf("forwarded to %+v", left.ForwardedTo)
	}
	if o.get(open, newKadiv).Permissions.Forward {
		t.Error("forward still offered once forwarded")
	}
	// The old task is frozen though its period is still active: no
	// control is offered and every write is refused, to its manager and
	// to its PJ alike (owner's decision, 8 Dec 2026).
	if p := o.get(open, o.kadiv).Permissions; p != (api.TaskPermissions{}) {
		t.Errorf("forwarded task still offers %+v", p)
	}
	edit := o.taskRequest()
	edit.Title, edit.ExpectedVersion = "Ubah judul", open.Version
	for name, w := range map[string]struct {
		method, path, tok string
		body              any
	}{
		"edit":     {"PATCH", taskPath(open), o.kadiv, edit},
		"move":     {"POST", taskPath(open) + "/move", o.member, api.TaskMoveRequest{Progress: api.TaskDoing, ExpectedVersion: open.Version}},
		"cancel":   {"POST", taskPath(open) + "/move", o.kadiv, api.TaskMoveRequest{Progress: api.TaskCancelled, ExpectedVersion: open.Version, Reason: "x"}},
		"comment":  {"POST", taskPath(open) + "/comments", o.kadiv, api.TaskCommentRequest{Body: "Masih jalan?"}},
		"evidence": {"POST", taskPath(open) + "/evidence", o.member, api.TaskEvidenceRequest{URL: "https://example.com/hasil", ExpectedVersion: open.Version}},
	} {
		if c, code := o.errCode(w.method, w.path, w.tok, w.body); c != 409 || code != api.CodeConflict {
			t.Errorf("%s on the forwarded task = %d %s, want 409", name, c, code)
		}
	}
	if left := o.get(open, o.kadiv); left.Version != open.Version || left.Title != open.Title || left.Progress != api.TaskTodo {
		t.Errorf("frozen task changed: %+v", left)
	}
	// Nor does it count as active anywhere in the old period (owner's
	// decision, 9 Dec 2026): !tugas, !rekap, the monitor's figures and
	// the PJ's active tasks show only later and other.
	group := api.WAGroup{SpaceID: o.spaces["division-mediatek"]}
	rq := (&http.Request{}).WithContext(ctx)
	db := o.st.DB()
	for _, cmd := range []string{"tugas"} {
		reply, err := o.srv.runWACommand(rq, db, nil, p1, api.WAConnection{}, group, waInbound{}, cmd, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(reply.Text, open.ID.String()) || !strings.Contains(reply.Text, later.ID.String()) {
			t.Errorf("!%s lists the forwarded task or misses an open one:\n%s", cmd, reply.Text)
		}
	}
	reply, err := o.srv.waReportCommand(rq, db, nil, p1, group, "summary", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply.Text, "Aktif: 2\n") {
		t.Errorf("!rekap counts the forwarded task:\n%s", reply.Text)
	}
	overview, err := o.srv.buildMonitorOverview(ctx, db, p1, func(store.Space) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if overview.Totals.Running != 2 {
		t.Errorf("monitor runs %d tasks, want 2", overview.Totals.Running)
	}
	if mine, err := o.st.MemberActiveTasks(ctx, db, p1.ID, o.div["mediatek"].ID, o.memberID); err != nil || mine.Count != 2 {
		t.Errorf("PJ's active tasks = %d (%v), want 2", mine.Count, err)
	}
	// Twice is refused.
	if c, _ := o.errCode("POST", path, newKadiv, req); c != 409 {
		t.Errorf("second forward = %d, want 409", c)
	}
	// History and audit on both ends.
	history := func(tid id.ID, tok string) []string {
		var h api.List[api.TaskEvent]
		if c := o.call("GET", "/api/tasks/"+tid.String()+"/history", tok, nil, &h); c != 200 {
			t.Fatalf("history = %d", c)
		}
		var out []string
		for _, e := range h.Items {
			out = append(out, e.Action)
		}
		return out
	}
	if h := history(open.ID, o.kadiv); h[len(h)-1] != "task.forward" {
		t.Errorf("old task history %v", h)
	}
	if h := history(fwd.ID, newKadiv); len(h) != 1 || h[0] != "task.forwarded_in" {
		t.Errorf("new task history %v", h)
	}
	if o.audits("task.forward") != 1 || o.audits("task.forwarded_in") != 1 {
		t.Error("forward not audited")
	}
	// Reminders: only the new task's (PER-08).
	if n := pending(open.ID); n != 0 {
		t.Errorf("old task still has %d reminders", n)
	}
	if pending(fwd.ID) == 0 {
		t.Error("forwarded task has no reminder")
	}
	// The new PJ is told.
	var notes api.List[api.Notification]
	o.call("GET", "/api/notifications", newTok, nil, &notes)
	if len(notes.Items) == 0 || notes.Items[0].TaskID != fwd.ID {
		t.Errorf("new PJ notifications %+v", notes.Items)
	}

	// The admin forwards someone else's task; the new task records them as
	// its creator, and the origin freezes as well.
	var byAdmin api.Task
	if c := o.call("POST", taskPath(other)+"/forward", o.admin, api.TaskForwardRequest{TargetSpaceID: newSpaces["division-mediatek"], AssigneeID: newMember.User.ID, Reason: "Serah terima oleh admin"}, &byAdmin); c != 201 {
		t.Fatalf("admin forward = %d", c)
	}
	if byAdmin.PeriodID != p2.ID || byAdmin.Assignee.ID != newMember.User.ID || byAdmin.ForwardedFrom == nil || byAdmin.ForwardedFrom.TaskID != other.ID {
		t.Errorf("admin-forwarded task %+v", byAdmin)
	}
	if left := o.get(other, o.kadiv); left.ForwardedTo == nil || left.Permissions != (api.TaskPermissions{}) {
		t.Errorf("admin-forwarded origin not frozen: %+v", left)
	}
	// Even the admin's PJ must be someone of the target division.
	if c, _ := o.errCode("POST", taskPath(later)+"/forward", o.admin, stranger); c != 400 {
		t.Errorf("admin forward to a PJ outside the division = %d, want 400", c)
	}

	// Back to an older period is refused.
	if c, _ := o.errCode("POST", taskPath(fwd)+"/forward", newKadiv, api.TaskForwardRequest{TargetSpaceID: o.spaces["division-mediatek"], AssigneeID: o.memberID}); c != 400 && c != 403 {
		t.Errorf("forward to the older period = %d", c)
	}

	// The handover lists what is left, forwarded or not.
	var rest api.List[api.Task]
	if c := o.call("GET", "/api/periods/"+p1.ID.String()+"/remaining-tasks", o.admin, nil, &rest); c != 200 {
		t.Fatalf("remaining = %d", c)
	}
	forwarded := map[id.ID]bool{}
	for _, x := range rest.Items {
		forwarded[x.ID] = x.ForwardedTo != nil
	}
	if len(rest.Items) != 3 || !forwarded[open.ID] || forwarded[later.ID] || !forwarded[other.ID] {
		t.Errorf("remaining tasks %v", forwarded)
	}

	// After the close: still forwardable, the closed period otherwise
	// read-only.
	o.wantStatus(200, "POST", "/api/periods/"+p2.ID.String()+"/activate", o.admin, nil)
	o.wantStatus(200, "POST", "/api/periods/"+p1.ID.String()+"/close", o.admin, nil)
	if c, code := o.errCode("POST", taskPath(later)+"/move", newKadiv, api.TaskMoveRequest{Progress: api.TaskDoing, ExpectedVersion: later.Version}); c != 409 || code != api.CodePeriodClosed {
		t.Errorf("write in the closed period = %d %s", c, code)
	}
	var fwd2 api.Task
	if c := o.call("POST", taskPath(later)+"/forward", newKadiv, api.TaskForwardRequest{TargetSpaceID: newSpaces["division-mediatek"], AssigneeID: o.memberID}, &fwd2); c != 201 {
		t.Fatalf("forward after close = %d", c)
	}
	if fwd2.Numbers[newSpaces["division-mediatek"].String()] != 3 || fwd2.DeadlineDate == nil || *fwd2.DeadlineDate != tomorrow {
		t.Errorf("second forwarded task %+v", fwd2)
	}
	if left := o.get(later, o.kadiv); left.Version != later.Version || left.Permissions != (api.TaskPermissions{}) || left.ForwardedTo == nil {
		t.Errorf("closed old task after forward %+v", left)
	}
}
