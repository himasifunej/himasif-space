package appui

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// sheetFake answers what the task sheet asks: the user's tasks and the
// Space's, checklists, whom to tag, and a submission, which puts the task
// in Perlu tinjauan as the server does.
type sheetFake struct {
	*fakeAPI
	TasksAPI
	app       *App
	submitted []api.TaskEvidenceRequest
	// checklistDeletes are the checklist items deleted on the server.
	checklistDeletes []id.ID
	// withdrawn are the submissions taken back.
	withdrawn []id.ID
}

func (f *sheetFake) MyTasks(context.Context, id.ID, api.TaskFilter) ([]api.Task, error) {
	return slices.Clone(f.app.tasks.items), nil
}
func (f *sheetFake) SpaceTasks(context.Context, id.ID, api.TaskFilter) ([]api.Task, error) {
	return slices.Clone(f.app.tasks.items), nil
}
func (f *sheetFake) MyMeetings(context.Context, id.ID) ([]api.Meeting, error) { return nil, nil }
func (f *sheetFake) AddTaskChecklist(context.Context, id.ID, string) (api.TaskChecklistItem, error) {
	return api.TaskChecklistItem{}, nil
}
func (f *sheetFake) UpdateTaskChecklist(context.Context, id.ID, id.ID, api.TaskChecklistRequest) error {
	return nil
}
func (f *sheetFake) DeleteTaskChecklist(_ context.Context, _, item id.ID) error {
	f.checklistDeletes = append(f.checklistDeletes, item)
	return nil
}
func (f *sheetFake) TaskMentionCandidates(context.Context, id.ID) ([]api.TaskMentionCandidate, error) {
	return nil, nil
}
func (f *sheetFake) SubmitTaskEvidence(_ context.Context, tid id.ID, req api.TaskEvidenceRequest) (api.TaskEvidence, error) {
	f.submitted = append(f.submitted, req)
	e := api.TaskEvidence{ID: id.New(), URL: req.URL, Note: req.Note, MatchStatus: api.MatchPending, SubmittedBy: api.PersonRef{ID: f.app.user.ID, DisplayName: f.app.user.DisplayName}, SubmittedAt: time.Date(2026, 12, 9, 8, 5, 0, 0, time.UTC)}
	for i := range f.app.tasks.items {
		if t := &f.app.tasks.items[i]; t.ID == tid {
			t.Progress, t.MatchStatus, t.Version = api.TaskSubmitted, api.MatchPending, t.Version+1
			t.Evidence = append(t.Evidence, e)
		}
	}
	return e, nil
}

// taskSheetHarness is a member who is PJ of one task due next week, with a
// checklist, in the Space's board and in their own lists.
func taskSheetHarness(t *testing.T, w, h int) (*harness, *sheetFake, api.Task) {
	t.Helper()
	hs := newChromeHarness(t, nil)
	hs.tt.SetSize(w, h)
	sp := testAuthorizedSpace(hs.app, hs.api.divisions[0])
	due := hs.tt.Now().Add(8 * 24 * time.Hour)
	me := api.PersonRef{ID: hs.app.user.ID, DisplayName: hs.app.user.DisplayName}
	task := api.Task{ID: id.New(), Title: "Rekap absensi rapat pleno", Progress: api.TaskDoing, MatchStatus: api.MatchNone, Assignee: me, DeadlineAt: &due, TimeZone: "Asia/Jakarta",
		ExpectedOutput: "Spreadsheet rekap di Drive", SpaceIDs: []id.ID{sp.ID}, OwnerDivisionID: hs.api.divisions[0].ID,
		CreatedBy: api.PersonRef{ID: id.New(), DisplayName: "Kadiv PSDM"}, CreatedAt: time.Date(2026, 12, 9, 8, 3, 0, 0, time.UTC),
		Checklist:   []api.TaskChecklistItem{{ID: id.New(), Body: "Tarik data hadir", Done: true}},
		Permissions: api.TaskPermissions{Progress: true, Comment: true}}
	f := &sheetFake{fakeAPI: hs.api, app: hs.app}
	hs.app.api = f
	return hs, f, task
}

// openOnBoard shows the Space's board with the task and opens its card.
func openOnBoard(h *harness, task api.Task) {
	h.app.chrome.tab = "Board tugas"
	h.app.navigate(PathSpaces)
	h.app.tasks = tasksUIState{scope: h.app.selectedSpaceID(), loaded: true, items: []api.Task{task}}
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.click("Tugas " + task.Title)
	h.tt.Frame()
}

// openFromList shows one of the user's own pages with the task, then
// clicks it there.
func openFromList(h *harness, path, row string, task api.Task) {
	h.app.tasks = tasksUIState{scope: h.app.periodID, personal: true, loaded: true, items: []api.Task{task}}
	h.app.navigate(path)
	h.tt.Advance(400 * time.Millisecond)
	h.settle()
	h.tt.Frame()
	h.click(row)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
}

// sheetHeadings are what every task sheet shows, with the same names.
var sheetHeadings = []string{"Rekap absensi rapat pleno", "Status: Dikerjakan", "PJ", "Tenggat", "Label", "Hasil yang diminta", "Spreadsheet rekap di Drive", "Bukti pengerjaan", "Checklist", "1/1", "Komentar dan aktivitas", "Tutup detail tugas", "Serahkan hasil"}

// Audit F04: one task detail for every way in. The Board tugas, Untukku
// and Jobdesk saya open the same sheet at the right, the page staying in
// view on its left; closing it leads back where it was opened.
func TestTaskSheetSameFromEveryEntry(t *testing.T) {
	h, _, task := taskSheetHarness(t, 1440, 900)
	checkSheet := func(where, behind, shot string) {
		t.Helper()
		for _, s := range sheetHeadings {
			h.want(s)
		}
		for _, old := range []string{"Output yang diharapkan", "Lampiran dan bukti"} {
			h.dontWant(old)
		}
		h.want(where)
		h.want(behind)
		sheet := chromeRect(t, h.tt, "Sheet detail tugas")
		if sheet.W < 360 || sheet.W > taskSheetWidth || sheet.X+sheet.W < 1430 || sheet.X < 700 {
			t.Fatalf("%s: sheet at %+v, want at the right", where, sheet)
		}
		captureNativeUI(t, h, "sheet-"+shot+"-1440")
	}

	openOnBoard(h, task)
	checkSheet("· Board tugas", "Kolom Belum mulai", "board")
	h.click("Tutup detail tugas")
	if h.app.workspace.SelectedID() != id.Nil {
		t.Fatal("board sheet did not close")
	}

	openFromList(h, PathUntukku, task.Title, task)
	if h.app.router.Path() != PathUntukTask || h.app.untuk.task != task.ID {
		t.Fatalf("Untukku row opened %s", h.app.router.Path())
	}
	checkSheet("· Untukku", "Lewat tenggat", "untukku")
	h.click("Tutup detail tugas")
	if h.app.router.Path() != PathUntukku {
		t.Fatalf("close led to %s", h.app.router.Path())
	}

	openFromList(h, PathJobdesk, "Buka "+task.Title, task)
	checkSheet("· Jobdesk saya", "Tugas yang kamu pegang sebagai PJ", "jobdesk")
	h.click("Tutup detail tugas")
	if h.app.router.Path() != PathJobdesk {
		t.Fatalf("close led to %s", h.app.router.Path())
	}
}

// On a phone the same sheet takes the whole screen, over the tab bar,
// from Untukku and from the board.
func TestTaskSheetPhoneFullScreen(t *testing.T) {
	h, _, task := taskSheetHarness(t, 390, 844)
	openFromList(h, PathUntukku, task.Title, task)
	for _, s := range sheetHeadings {
		h.want(s)
	}
	sheet := chromeRect(t, h.tt, "Sheet detail tugas")
	if sheet.X != 0 || sheet.W != 390 || sheet.H < 800 {
		t.Fatalf("phone sheet at %+v, want the whole screen", sheet)
	}
	if close := chromeRect(t, h.tt, "Tutup detail tugas"); close.W < 44 || close.X > 100 {
		t.Fatalf("close at %+v, want a 44 px target at the left", close)
	}
	captureNativeUI(t, h, "sheet-untukku-390")
	h.click("Tutup detail tugas")
	if h.app.router.Path() != PathUntukku {
		t.Fatalf("close led to %s", h.app.router.Path())
	}
	openOnBoard(h, task)
	for _, s := range sheetHeadings {
		h.want(s)
	}
	if sheet := chromeRect(t, h.tt, "Sheet detail tugas"); sheet.X != 0 || sheet.W != 390 {
		t.Fatalf("board sheet on a phone at %+v", sheet)
	}
}

// Audit F03: after "Serahkan hasil" the PJ reads Perlu tinjauan and
// "Menunggu tinjauan kadiv", never Selesai, and cannot move the status
// while the kadiv has it.
func TestTaskSheetSubmitWaitsForKadiv(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		h, f, task := taskSheetHarness(t, size[0], size[1])
		openFromList(h, PathUntukku, task.Title, task)
		h.click("Serahkan hasil")
		h.click("Tautan hasil (https://…)")
		h.tt.Type("https://drive.google.com/rekap")
		h.tt.Frame()
		h.want("1 tautan siap diserahkan")
		h.dontWant("Diserahkan: 1 tautan")
		h.click("Serahkan hasil")
		h.settle()
		h.settle()
		h.tt.Frame()
		if len(f.submitted) != 1 || f.submitted[0].URL != "https://drive.google.com/rekap" {
			t.Fatalf("%v: submitted %+v", size, f.submitted)
		}
		for _, s := range []string{"Status: Perlu tinjauan", "Menunggu tinjauan kadiv", "Kamu dapat notifikasi saat diterima atau dikembalikan.", "Bukti perlu tinjauan"} {
			h.want(s)
		}
		for _, s := range []string{"Status: Selesai", "Perlu tinjauanmu", "Bukti sesuai"} {
			h.dontWant(s)
		}
		if _, ok := h.tt.Find("Serahkan hasil"); ok {
			t.Fatalf("%v: Serahkan hasil offered again while waiting", size)
		}
		h.click("Status Dikerjakan")
		if got := h.app.taskByID(task.ID).Progress; got != api.TaskSubmitted {
			t.Fatalf("%v: the PJ moved a task waiting for review to %s", size, got)
		}
		captureNativeUI(t, h, "sheet-waiting-"+map[int]string{1440: "1440", 390: "390"}[size[0]])
	}
}

// The kadiv opens the same sheet on the board and finds the review there.
func TestTaskSheetKadivReviews(t *testing.T) {
	h, _, task := taskSheetHarness(t, 1440, 900)
	pj := api.PersonRef{ID: id.New(), DisplayName: "Anggota A"}
	task.Assignee, task.Progress, task.MatchStatus = pj, api.TaskSubmitted, api.MatchPending
	task.Permissions = api.TaskPermissions{Progress: true, Manage: true, Review: true, Comment: true}
	task.Evidence = []api.TaskEvidence{{ID: id.New(), URL: "https://drive.google.com/rekap", MatchStatus: api.MatchPending, SubmittedBy: pj, SubmittedAt: time.Date(2026, 12, 9, 8, 5, 0, 0, time.UTC)}}
	openOnBoard(h, task)
	for _, s := range []string{"Status: Perlu tinjauan", "Perlu tinjauanmu", "Bukti sesuai", "Bukti tidak sesuai", "Ganti PJ", "Ubah label", "Menu tugas", "Hasil yang diminta", "Bukti pengerjaan", "Komentar dan aktivitas"} {
		h.want(s)
	}
	h.dontWant("Menunggu tinjauan kadiv")
	if _, ok := h.tt.Find("Serahkan hasil"); ok {
		t.Fatal("Serahkan hasil offered while a submission waits")
	}
	captureNativeUI(t, h, "sheet-kadiv-1440")
}

// Audit design 9 in the sheet: a checklist item goes at once with
// "Urungkan"; Urungkan brings it back without a server call, and the
// toast's end deletes it once. Its delete button is a trash icon.
func TestTaskSheetChecklistDeleteUndo(t *testing.T) {
	h, f, task := taskSheetHarness(t, 1440, 900)
	openOnBoard(h, task)
	item := task.Checklist[0]
	h.click("Hapus " + item.Body)
	h.tt.Frame()
	h.want("Butir checklist dihapus")
	h.dontWant("Hapus " + item.Body)
	h.click("Urungkan")
	h.settle()
	h.tt.Advance(undoWindow + time.Second)
	h.tt.Frame()
	h.settle()
	if len(f.checklistDeletes) != 0 {
		t.Fatalf("Urungkan still deleted: %v", f.checklistDeletes)
	}
	h.want("Hapus " + item.Body)
	h.click("Hapus " + item.Body)
	h.tt.Frame()
	h.tt.Advance(undoWindow / 2)
	h.tt.Frame()
	if len(f.checklistDeletes) != 0 {
		t.Fatal("deleted before the toast's time was over")
	}
	h.tt.Advance(undoWindow)
	h.tt.Frame()
	h.settle()
	h.tt.Advance(undoWindow)
	h.tt.Frame()
	h.settle()
	if len(f.checklistDeletes) != 1 || f.checklistDeletes[0] != item.ID {
		t.Fatalf("checklist deletes %v, want [%v]", f.checklistDeletes, item.ID)
	}
}

// WithdrawTaskEvidence takes back the pending submission, as the server
// does: Dikerjakan again, the submission gone.
func (f *sheetFake) WithdrawTaskEvidence(_ context.Context, tid, eid id.ID, req api.TaskEvidenceWithdrawRequest) (api.Task, error) {
	f.withdrawn = append(f.withdrawn, eid)
	for i := range f.app.tasks.items {
		if t := &f.app.tasks.items[i]; t.ID == tid {
			t.Progress, t.MatchStatus, t.Version = api.TaskDoing, api.MatchNone, t.Version+1
			t.Evidence = t.Evidence[:len(t.Evidence)-1]
			return *t, nil
		}
	}
	return api.Task{}, nil
}

// "Tarik kembali" (1.0.5): while the kadiv has not reviewed it, the PJ
// takes the submission back after one question, and may hand in again.
func TestTaskSheetWithdrawSubmission(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		h, f, task := taskSheetHarness(t, size[0], size[1])
		openFromList(h, PathUntukku, task.Title, task)
		h.click("Serahkan hasil")
		h.click("Tautan hasil (https://…)")
		h.tt.Type("https://drive.google.com/rekap")
		h.tt.Frame()
		h.click("Serahkan hasil")
		h.settle()
		h.settle()
		h.tt.Frame()
		h.want("Menunggu tinjauan kadiv")
		h.click("Tarik kembali hasil yang diserahkan")
		h.tt.Frame()
		h.want("Tarik kembali hasil ini?")
		name := map[int]string{1440: "1440", 390: "390"}[size[0]]
		captureNativeUI(t, h, "sheet-withdraw-confirm-"+name)
		// Batal does nothing.
		h.click("Batal")
		h.tt.Frame()
		if len(f.withdrawn) != 0 {
			t.Fatalf("%v: Batal withdrew %v", size, f.withdrawn)
		}
		h.click("Tarik kembali hasil yang diserahkan")
		h.tt.Frame()
		h.click("Ya, tarik kembali")
		h.settle()
		h.settle()
		h.tt.Frame()
		if len(f.withdrawn) != 1 {
			t.Fatalf("%v: withdrawn %v", size, f.withdrawn)
		}
		if got := h.app.taskByID(task.ID); got == nil || got.Progress != api.TaskDoing || len(got.Evidence) != 0 {
			t.Fatalf("%v: after withdraw %+v", size, got)
		}
		h.want("Status: Dikerjakan")
		h.dontWant("Menunggu tinjauan kadiv")
		h.dontWant("Tarik kembali hasil ini?")
		if _, ok := h.tt.Find("Serahkan hasil"); !ok {
			t.Fatalf("%v: Serahkan hasil not offered after withdrawing", size)
		}
		captureNativeUI(t, h, "sheet-withdrawn-"+name)
	}
}

// The kadiv reviewing another's submission has nothing to take back.
func TestTaskSheetWithdrawOnlyForSubmitter(t *testing.T) {
	h, _, task := taskSheetHarness(t, 1440, 900)
	pj := api.PersonRef{ID: id.New(), DisplayName: "Anggota A"}
	task.Assignee, task.Progress, task.MatchStatus = pj, api.TaskSubmitted, api.MatchPending
	task.Permissions = api.TaskPermissions{Progress: true, Manage: true, Review: true, Comment: true}
	task.Evidence = []api.TaskEvidence{{ID: id.New(), URL: "https://drive.google.com/rekap", MatchStatus: api.MatchPending, SubmittedBy: pj, SubmittedAt: time.Date(2026, 12, 9, 8, 5, 0, 0, time.UTC)}}
	openOnBoard(h, task)
	if _, ok := h.tt.Find("Tarik kembali hasil yang diserahkan"); ok {
		t.Fatal("the kadiv may withdraw another's submission")
	}
}
