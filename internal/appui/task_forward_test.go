package appui

import (
	"context"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// forwardFake is the board's API with a newer period to forward to: its
// Spaces, their members, and the forwards sent.
type forwardFake struct {
	*taskTestAPI
	spaces  []api.Space
	members []api.Member
	sent    []api.TaskForwardRequest
	err     error
}

func (f *forwardFake) Spaces(context.Context, id.ID) ([]api.Space, error) { return f.spaces, nil }
func (f *forwardFake) Members(context.Context, id.ID, id.ID) ([]api.Member, error) {
	return f.members, nil
}
func (f *forwardFake) ForwardTask(_ context.Context, tid id.ID, req api.TaskForwardRequest) (api.Task, error) {
	f.sent = append(f.sent, req)
	if f.err != nil {
		return api.Task{}, f.err
	}
	return api.Task{ID: id.New(), Title: "Poster Dies Natalis", Numbers: map[string]int64{req.TargetSpaceID.String(): 1},
		ForwardedFrom: &api.TaskForwardLink{TaskID: tid, PeriodLabel: "2025/2026", Number: 7}}, nil
}

// forwardHarness is the board of the 2025/2026 Space with one task its
// viewer may forward to 2026/2027, where they manage Mediatek.
func forwardHarness(t *testing.T) (*harness, *forwardFake, api.Task) {
	t.Helper()
	h, _ := drawerHarness(t, nil)
	h.app.tasks.draft = nil
	next := h.api.periods[2] // 2026/2027, in preparation
	h.app.periods[2].Member = true
	d := h.api.divisions[0]
	due := timeutil.Date{Year: 2026, Month: 12, Day: 20}
	sp := h.app.selectedSpace()
	task := api.Task{ID: id.New(), Title: "Poster Dies Natalis", PeriodID: h.app.periodID, OwnerDivisionID: d.ID, SpaceIDs: []id.ID{sp.ID}, Numbers: map[string]int64{sp.ID.String(): 7},
		Version: 3, Progress: api.TaskDoing, MatchStatus: api.MatchNone, ExpectedOutput: "Poster di Drive", DeadlineDate: &due,
		Assignee: api.PersonRef{ID: id.New(), DisplayName: "PJ Lama"}, Permissions: api.TaskPermissions{Forward: true}}
	f := &forwardFake{taskTestAPI: &taskTestAPI{fakeAPI: h.api, moves: make(chan api.TaskMoveRequest, 4), items: []api.Task{task}},
		spaces: []api.Space{
			{ID: id.New(), PeriodID: next.ID, Name: "Mediatek 26/27", Kind: api.SpaceDivision, Divisions: []api.Division{d}, Capabilities: []string{api.CapSpaceRead, api.CapTasksManage}},
			{ID: id.New(), PeriodID: next.ID, Name: "Humas 26/27", Kind: api.SpaceDivision, Divisions: []api.Division{h.api.divisions[1]}, Capabilities: []string{api.CapSpaceRead}},
		},
		members: []api.Member{{UserID: id.New(), DisplayName: "Anggota Baru"}}}
	h.app.api = f
	h.app.tasks.items = []api.Task{task}
	h.app.projectTasks()
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	return h, f, task
}

// A manager of the new period forwards an old task from its detail: the
// side sheet offers only the Spaces they manage there, asks for a new PJ,
// keeps the old Deadline, and closes once the server has the new task.
func TestTaskForwardSheet(t *testing.T) {
	h, f, task := forwardHarness(t)
	h.click("Tugas " + task.Title)
	h.click("Menu tugas")
	h.click("Teruskan ke periode baru")
	h.settle()
	h.want("Mediatek 26/27")
	h.dontWant("Humas 26/27")
	h.want("Anggota Baru")
	h.want("Periode tujuan: 2026/2027")
	// No PJ yet: nothing is sent.
	h.click("Teruskan tugas")
	h.settle()
	if len(f.sent) != 0 {
		t.Fatalf("sent without a PJ: %+v", f.sent)
	}
	h.click("Anggota Baru")
	h.click("Teruskan tugas")
	h.settle()
	if len(f.sent) != 1 {
		t.Fatalf("forwards sent %d", len(f.sent))
	}
	r := f.sent[0]
	if r.TargetSpaceID != f.spaces[0].ID || r.AssigneeID != f.members[0].UserID || r.DeadlineDate == nil || *r.DeadlineDate != *task.DeadlineDate || r.DeadlineAt != nil {
		t.Errorf("forward request %+v", r)
	}
	if h.app.tasks.forward != nil {
		t.Error("sheet still open after the server saved")
	}
	h.want("Tugas “Poster Dies Natalis” diteruskan ke #T1 (periode 2026/2027).")
}

// A refusal (forwarded meanwhile) stays in the sheet with what was picked.
func TestTaskForwardSheetKeepsRefusal(t *testing.T) {
	h, f, task := forwardHarness(t)
	f.err = &client.Error{Status: 409, Code: api.CodeConflict, Message: "Tugas ini sudah diteruskan ke periode 2026/2027."}
	h.app.workspace.Open(task.ID)
	h.app.beginForward(task)
	h.settle()
	h.app.tasks.forward.assignee = f.members[0].UserID
	h.app.saveForward()
	h.settle()
	if h.app.tasks.forward == nil || h.app.tasks.forward.err == "" || h.app.tasks.forward.assignee != f.members[0].UserID {
		t.Fatalf("refusal lost the sheet: %+v", h.app.tasks.forward)
	}
}

// Both ends say where the work went or came from; the action is offered
// only when the server allows it.
func TestTaskForwardLinksShown(t *testing.T) {
	h, _, task := forwardHarness(t)
	task.Permissions = api.TaskPermissions{}
	task.ForwardedTo = &api.TaskForwardLink{TaskID: id.New(), PeriodLabel: "2026/2027", Number: 1}
	h.app.tasks.items = []api.Task{task}
	h.app.projectTasks()
	h.click("Tugas " + task.Title)
	h.want("Diteruskan ke #T1 (periode 2026/2027). Tugas ini dibekukan, hanya baca: PJ dan progres di sini tetap seperti semula; lanjutkan, dan Pengingat berjalan, di tugas lanjutannya.")
	h.dontWant("Teruskan ke periode baru")

	task.ForwardedTo = nil
	task.ForwardedFrom = &api.TaskForwardLink{TaskID: id.New(), PeriodLabel: "2025/2026", Number: 7}
	h.app.tasks.items = []api.Task{task}
	h.app.projectTasks()
	h.tt.Frame()
	h.want("Diteruskan dari #T7 (periode 2025/2026).")
}

// A forwarded task is not counted as active work in the old period: not
// in a member's load, not in the Space's count (owner's decision, 9 Dec
// 2026).
func TestTaskForwardedNotCountedActive(t *testing.T) {
	h, _, task := forwardHarness(t)
	uid := task.Assignee.ID
	if n, ok := h.app.memberLoad(uid); !ok || n != 1 {
		t.Fatalf("load before forwarding = %d %v, want 1", n, ok)
	}
	task.ForwardedTo = &api.TaskForwardLink{TaskID: id.New(), PeriodLabel: "2026/2027", Number: 1}
	task.Permissions = api.TaskPermissions{}
	h.app.tasks.items = []api.Task{task}
	h.app.projectTasks()
	if n, _ := h.app.memberLoad(uid); n != 0 {
		t.Errorf("load counts a forwarded task: %d", n)
	}
	if taskCountsActive(task) {
		t.Error("forwarded task counts as active")
	}
}
