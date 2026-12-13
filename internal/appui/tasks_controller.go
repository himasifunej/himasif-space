package appui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
	"github.com/himasifunej/himasif-space/internal/workspaceui"
)

// TasksAPI persists all task intents. No projection owns a second task copy.
type TasksAPI interface {
	SpaceTasks(context.Context, id.ID, api.TaskFilter) ([]api.Task, error)
	MyTasks(context.Context, id.ID, api.TaskFilter) ([]api.Task, error)
	GetTask(context.Context, id.ID) (api.Task, error)
	CreateTask(context.Context, id.ID, api.TaskWriteRequest) (api.Task, error)
	UpdateTask(context.Context, id.ID, api.TaskWriteRequest) (api.Task, error)
	MoveTask(context.Context, id.ID, api.TaskMoveRequest) (api.Task, error)
	AddTaskComment(context.Context, id.ID, api.TaskCommentRequest) (api.TaskComment, error)
	RequestTaskHelp(context.Context, id.ID, api.TaskHelpCreateRequest) (api.TaskHelpRequest, error)
	DecideTaskHelp(context.Context, id.ID, id.ID, api.TaskHelpDecisionRequest) (api.TaskHelpRequest, error)
	SubmitTaskEvidence(context.Context, id.ID, api.TaskEvidenceRequest) (api.TaskEvidence, error)
	ReviewTaskEvidence(context.Context, id.ID, id.ID, api.TaskEvidenceReviewRequest) (api.TaskEvidence, error)
	TaskHistory(context.Context, id.ID) ([]api.TaskEvent, error)
	Notifications(context.Context) ([]api.Notification, error)
	ReadNotification(context.Context, id.ID) error
}

var _ TasksAPI = (*client.Client)(nil)

type taskDraft struct {
	taskID, owner, assignee                                                                                                    id.ID
	version                                                                                                                    int64
	title, description, output, category, plannedStart, plannedStartTime, deadline, deadlineTime, posting, postingTime, reason string
	shared                                                                                                                     map[id.ID]bool
}
type tasksUIState struct {
	seq                             uint64
	scope                           id.ID
	personal, loaded, loading, busy bool
	// stale: items are the cache's, from the last visit, while the
	// server's are loading (loadCache).
	stale       bool
	items       []api.Task
	err, notice string
	draft       *taskDraft
	// draftStart is the draft as opened, to tell whether closing loses
	// anything.
	draftStart                          taskDraft
	members                             map[id.ID][]api.Member
	membersBusy                         map[id.ID]bool
	memberErrors                        map[id.ID]string
	ownerOpen, assigneeOpen, createOpen bool
	// fieldErr are the task form's errors by field ("title", "output",
	// "assignee", "deadline", "start", "posting"), each under its field
	// (audit F24).
	fieldErr map[string]string
	// noticeDone marks notice as an action's result (a success toast),
	// not guidance (an info toast).
	noticeDone                                               bool
	filter, comment, help, evidenceURL, evidenceNote, reason string
	cancelID                                                 id.ID
	cancelOpen                                               bool
	// cancelIDs, when set, are the tasks "Batalkan (N)" cancels together
	// with one reason, in place of cancelID.
	cancelIDs []id.ID
	// bulkFailed is the last "Batalkan (N)" summary when some failed,
	// shown on the board while those stay picked.
	bulkFailed string
	// rejecting: the detail's "Bukti tidak sesuai" asks for its correction.
	rejecting bool
	// evidenceErr is the last submission's failure, shown in its form;
	// errToast a failed save's, shown once as a red toast.
	evidenceErr, errToast string
	// evidenceFiles are files uploaded for the submission being written.
	evidenceFiles              []api.TaskAttachment
	evidenceMode               int // 0 link, 1 file
	evidenceUploading          bool
	cancelReason, checklistNew string
	// cancelChoice is the reason chip picked in "Batalkan tugas";
	// cancelReason is then the optional note.
	cancelChoice string
	// Board toolbar and the detail modal's popovers and folded parts.
	mineOnly, filterOpen bool
	// lateOnly is the phone board's "Lewat tenggat" chip.
	lateOnly                                bool
	statusOpen, moreOpen, labelOpen, pjOpen bool
	evidenceOpen, helpOpen, reminderOpen    bool
	detailMoreOpen                          bool
	// withdrawOpen asks before "Tarik kembali" (task_withdraw.go).
	withdrawOpen                    bool
	files                           taskFileState
	labelDraft, pjReason, descDraft string
	checklistRef                    ui.Handle
	// evidenceFor opens the evidence form when a drag to Perlu tinjauan
	// opens the task.
	evidenceFor                            id.ID
	inspected, pendingOpen                 id.ID
	weekOffset                             int
	showCancelled                          bool
	inspectorSeq, historySeq               uint64
	history                                []api.TaskEvent
	historyLoaded, historyBusy             bool
	historyErr                             string
	notifications                          []api.Notification
	notificationsLoaded, notificationsBusy bool
	notificationsErr                       string
	// forward is the open "Teruskan ke periode baru" sheet (PER-06).
	forward *taskForwardDraft
}

func (a *App) tasksContextChanged() {
	if a.tasks.loaded && a.tasks.scope != id.Nil {
		a.cache().tasks[taskCacheKey{a.tasks.scope, a.tasks.personal}] = a.tasks.items
	}
	seq := a.tasks.seq + 1
	a.tasks = tasksUIState{seq: seq}
	a.workspace = workspaceui.New()
}
func (a *App) taskService() (TasksAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(TasksAPI)
	return s, ok
}
func (a *App) ensureTasks(personal bool) {
	scope := a.selectedSpaceID()
	if personal {
		scope = a.periodID
	}
	if a.tasks.scope != scope || a.tasks.personal != personal {
		a.tasksContextChanged()
		a.tasks.scope = scope
		a.tasks.personal = personal
		// What this scope showed last time, refreshed behind it.
		if items, ok := a.cache().tasks[taskCacheKey{scope, personal}]; ok && scope != id.Nil {
			a.tasks.items, a.tasks.loaded, a.tasks.stale = items, true, true
		}
	}
	if scope != id.Nil && (!a.tasks.loaded || a.tasks.stale) && !a.tasks.loading && a.tasks.err == "" {
		a.loadTasks()
	}
}
func (a *App) loadTasks() {
	service, ok := a.taskService()
	if !ok {
		a.tasks.err = "Layanan tugas belum tersedia."
		return
	}
	if a.tasks.scope == id.Nil || a.tasks.loading {
		return
	}
	gen, seq, scope, personal := a.gen, a.tasks.seq, a.tasks.scope, a.tasks.personal
	a.tasks.loading = true
	a.tasks.err = ""
	a.async(func() func() {
		var tasks []api.Task
		var err error
		if personal {
			tasks, err = service.MyTasks(context.Background(), scope, api.TaskFilter{})
		} else {
			tasks, err = service.SpaceTasks(context.Background(), scope, api.TaskFilter{})
		}
		return func() {
			if gen != a.gen || seq != a.tasks.seq || scope != a.tasks.scope {
				return
			}
			a.tasks.loading = false
			if err != nil {
				a.tasks.err = a.taskFailure(err)
				return
			}
			a.conn = connOnline
			a.tasks.items = a.overlaySheetTasks(a.overlayPendingTasks(tasks))
			a.tasks.loaded, a.tasks.stale = true, false
			a.cache().tasks[taskCacheKey{scope, personal}] = a.tasks.items
			a.projectTasks()
			if a.tasks.pendingOpen != id.Nil {
				a.workspace.Open(a.tasks.pendingOpen)
				a.tasks.pendingOpen = id.Nil
			}
		}
	})
}
func (a *App) taskFailure(err error) string {
	var e *client.Error
	if errors.As(err, &e) {
		if e.Status == http.StatusForbidden || e.Status == http.StatusNotFound {
			delete(a.cache().tasks, taskCacheKey{a.tasks.scope, a.tasks.personal})
			a.tasks.items = nil
			a.tasks.loaded, a.tasks.stale = false, false
			a.tasks.draft = nil
			a.tasks.inspected = id.Nil
			a.workspace = workspaceui.New()
			if e.Status == http.StatusForbidden {
				a.loadSpaces()
			}
		}
		if e.Status == http.StatusConflict {
			return "Tugas sudah berubah. Muat ulang data sebelum melanjutkan; isianmu masih ada untuk diperiksa."
		}
	}
	return a.failed(err)
}
func taskLane(t api.Task) workspaceui.Lane {
	switch t.Progress {
	case api.TaskDoing:
		return workspaceui.Doing
	case api.TaskSubmitted:
		return workspaceui.Review
	case api.TaskDone:
		return workspaceui.Done
	case api.TaskCancelled:
		return workspaceui.Cancelled
	}
	return workspaceui.Todo
}
func laneProgress(l workspaceui.Lane) string {
	switch l {
	case workspaceui.Doing:
		return api.TaskDoing
	case workspaceui.Review:
		return api.TaskSubmitted
	case workspaceui.Done:
		return api.TaskDone
	case workspaceui.Cancelled:
		return api.TaskCancelled
	}
	return api.TaskTodo
}
func (a *App) taskByID(tid id.ID) *api.Task {
	for i := range a.tasks.items {
		if a.tasks.items[i].ID == tid {
			return &a.tasks.items[i]
		}
	}
	return nil
}
func taskDate(date *timeutil.Date, at *time.Time, zone string) string {
	if date != nil {
		return fmt.Sprintf("%d %s %d · tanpa jam", date.Day, monthName(date.Month), date.Year)
	}
	if at != nil {
		loc, err := timeutil.LoadZone(zone)
		if err != nil {
			loc = homeLoc()
		}
		return timeutil.Full(*at, loc)
	}
	return "—"
}
func (a *App) taskSpaceNames(t api.Task) string {
	var names []string
	for _, sid := range t.SpaceIDs {
		for _, s := range a.access.spaces {
			if s.ID == sid {
				names = append(names, s.Name)
			}
		}
	}
	return strings.Join(names, " · ")
}
func (a *App) projectTasks() {
	if !a.tasks.loaded {
		a.workspace = workspaceui.New()
		return
	}
	tasks := make([]workspaceui.Task, 0, len(a.tasks.items))
	q := strings.ToLower(strings.TrimSpace(a.tasks.filter))
	now := time.Now()
	for _, t := range a.tasks.items {
		if t.Progress == api.TaskCancelled && !a.tasks.showCancelled {
			continue
		}
		if q != "" && !a.taskMatches(t, q) {
			continue
		}
		if a.tasks.mineOnly && !a.taskIsMine(t) {
			continue
		}
		if a.tasks.lateOnly && !taskLate(t, now) {
			continue
		}
		title := t.Title
		if t.LocalPending {
			title += " · perangkat, belum cloud"
		}
		locked := a.sheetLocked(t.ID)
		if _, ok := a.sheetFromSheet(t.ID); ok {
			title += " · dari sheet"
		}
		lane := taskLane(t)
		card := workspaceui.Task{ID: t.ID, Title: title, Description: t.Description, ExpectedOutput: t.ExpectedOutput, Category: t.Category, Color: a.taskCardColor(t.Category, t.Assignee.DisplayName, lane), Assignee: t.Assignee.DisplayName, Deadline: taskDate(t.DeadlineDate, t.DeadlineAt, t.TimeZone), Posting: taskDate(t.PostingDate, t.PostingAt, t.TimeZone), Space: a.taskSpaceNames(t), Lane: lane, ReadOnly: locked || !t.Permissions.Manage && (!t.Permissions.Progress || t.Progress == api.TaskDone || t.Progress == api.TaskCancelled)}
		for _, l := range taskLabels(t.Category) {
			card.Labels = append(card.Labels, workspaceui.Label{Name: l, Color: tagColor(l)})
		}
		card.Due = taskShortDate(t)
		card.Late = taskLate(t, now)
		card.Ref = a.taskCode(t)
		if t.Assignee.DisplayName != "" {
			card.AssigneeColor = personColor(t.Assignee.DisplayName)
		}
		card.ChecklistTotal = len(t.Checklist)
		for _, item := range t.Checklist {
			if item.Done {
				card.ChecklistDone++
			}
		}
		card.Attachments = len(t.Attachments) + len(t.Evidence)
		if !a.tasks.personal && a.taskRemindable(t) {
			card.Remind = "Ingatkan " + firstName(t.Assignee.DisplayName)
		}
		card.Selectable = taskCancellable(t) && !locked
		tasks = append(tasks, card)
	}
	for i, color := range a.chrome.preferences.LaneColors {
		if color != "" {
			a.workspace.LaneColors[i] = spaceAccent(color)
		} else {
			a.workspace.LaneColors[i] = ui.Color{}
		}
	}
	_ = a.workspace.SetTasks(tasks)
	a.workspace.OnMove = a.moveTask
	a.workspace.OnAction = a.taskAction
	// Cancelling several at once needs the server: offline, select mode
	// closes.
	a.workspace.OnBulkCancel = a.beginBulkCancel
	if a.offlineMode() {
		a.workspace.OnBulkCancel = nil
	}
	a.workspace.Toolbar, a.workspace.Subtitle, a.workspace.OnAdd = nil, "", nil
	if !a.tasks.personal {
		a.workspace.Toolbar = a.boardToolbar
		a.workspace.Subtitle = "Geser kartu antar kolom. Klik kartu untuk detail."
		if len(a.manageableDivisions()) > 0 && !a.offlineMode() {
			a.workspace.OnAdd = func(workspaceui.Lane) { a.beginTask() }
		}
	}
	if a.tasks.busy || a.tasks.loading || (a.conn == connOffline && !a.offlineAvailable()) {
		a.workspace.OnMove = nil
	}
}
func (a *App) taskWriteBlocked() bool {
	return a.tasks.busy || a.tasks.loading || a.conn == connOffline
}
func (a *App) mutateTask(action string, work func(TasksAPI) error, after func()) {
	a.mutateTaskOr(action, work, after, nil)
}

// mutateTaskOr is mutateTask that also tells failed what went wrong, for
// a form to show it beside its fields. Every failure shows as a red toast.
func (a *App) mutateTaskOr(action string, work func(TasksAPI) error, after func(), failed func(string)) {
	service, ok := a.taskService()
	if !ok || a.taskWriteBlocked() {
		return
	}
	gen, seq := a.gen, a.tasks.seq
	inspectorSeq, draft := a.tasks.inspectorSeq, a.tasks.draft
	a.tasks.busy = true
	a.tasks.err = ""
	a.tasks.notice = ""
	a.projectTasks()
	a.async(func() func() {
		err := work(service)
		return func() {
			if gen != a.gen || seq != a.tasks.seq {
				return
			}
			a.tasks.busy = false
			if err != nil {
				a.tasks.err = a.taskFailure(err)
				a.tasks.errToast = action + " gagal: " + a.tasks.err
				if failed != nil {
					failed(a.tasks.err)
				}
				a.projectTasks()
				return
			}
			a.conn = connOnline
			a.tasks.notice, a.tasks.noticeDone = taskDoneText(action), true
			a.tasks.historyLoaded = false
			a.tasks.historySeq++
			a.tasks.historyBusy = false
			a.tasks.historyErr = ""
			if after != nil && inspectorSeq == a.tasks.inspectorSeq && draft == a.tasks.draft {
				after()
			}
			a.tasks.notificationsLoaded = false
			a.loadTasks()
		}
	})
}
func (a *App) moveTask(m workspaceui.MoveRequest) {
	t := a.taskByID(m.TaskID)
	if t == nil || (!t.Permissions.Progress && !t.Permissions.Manage) || (t.Progress == api.TaskDone || t.Progress == api.TaskCancelled) && !t.Permissions.Manage {
		return
	}
	if a.sheetLocked(t.ID) {
		a.sheetLockNotice()
		a.projectTasks()
		return
	}
	if m.Destination == workspaceui.Review && t.Progress != api.TaskSubmitted {
		a.workspace.Open(t.ID)
		a.tasks.evidenceFor = t.ID
		if a.tasks.inspected == t.ID {
			a.tasks.evidenceOpen = true
		}
		a.tasks.notice = "Isi tautan atau catatan hasil pada detail tugas untuk menyerahkannya."
		return
	}
	if m.Destination == workspaceui.Done && t.Progress != api.TaskDone {
		a.workspace.Open(t.ID)
		a.tasks.notice = "Selesaikan melalui pencocokan bukti pada detail tugas."
		return
	}
	reason := strings.TrimSpace(a.tasks.reason)
	if (t.Progress == api.TaskDone && m.Destination != workspaceui.Done || t.Progress == api.TaskCancelled && m.Destination != workspaceui.Cancelled) && reason == "" {
		a.workspace.Open(t.ID)
		a.tasks.notice = "Tulis alasan pada detail tugas sebelum membuka kembali tugas."
		return
	}
	if a.offlineMode() {
		a.queueProgress(*t, laneProgress(m.Destination))
		return
	}
	req := api.TaskMoveRequest{Progress: laneProgress(m.Destination), BeforeID: m.BeforeID, ExpectedVersion: t.Version, Reason: reason}
	tid := t.ID
	a.mutateTask("Perpindahan tugas", func(s TasksAPI) error { _, err := s.MoveTask(context.Background(), tid, req); return err }, nil)
}
func (a *App) manageableDivisions() []api.Division {
	s := a.selectedSpace()
	if s == nil || s.ReadOnly || a.isAdmin() {
		return nil
	}
	var ds []api.Division
	for _, d := range s.Divisions {
		if a.spacePermissionsForDivision(d.ID, api.CapTasksManage) {
			ds = append(ds, d)
		}
	}
	return ds
}
func (a *App) beginTask() {
	a.chrome.datePickers = nil
	ds := a.manageableDivisions()
	if len(ds) == 0 {
		return
	}
	a.tasks.draft = &taskDraft{owner: ds[0].ID, shared: map[id.ID]bool{}}
	a.tasks.fieldErr = nil
	a.tasks.detailMoreOpen = false
	if s := a.selectedSpace(); s != nil && s.Kind == api.SpaceShared {
		a.tasks.draft.shared[s.ID] = true
	}
	a.tasks.err = ""
	a.tasks.notice = ""
	a.workspace.Close()
	a.chrome.tab = "Board tugas"
	a.chrome.appearance = false
	a.loadTaskMembers(ds[0].ID)
	a.taskDraftKeep()
}
func (a *App) editTask(t api.Task) {
	a.chrome.datePickers = nil
	d := &taskDraft{taskID: t.ID, owner: t.OwnerDivisionID, assignee: t.Assignee.ID, version: t.Version, title: t.Title, description: t.Description, output: t.ExpectedOutput, category: t.Category, shared: map[id.ID]bool{}}
	for _, sid := range t.SpaceIDs {
		d.shared[sid] = true
	}
	d.plannedStart, d.plannedStartTime = draftDate(t.PlannedStartDate, t.PlannedStartAt, t.TimeZone)
	d.deadline, d.deadlineTime = draftDate(t.DeadlineDate, t.DeadlineAt, t.TimeZone)
	d.posting, d.postingTime = draftDate(t.PostingDate, t.PostingAt, t.TimeZone)
	a.tasks.draft, a.tasks.fieldErr = d, nil
	a.loadTaskMembers(d.owner)
	a.taskDraftKeep()
}
func draftDate(d *timeutil.Date, at *time.Time, zone string) (string, string) {
	if d != nil {
		return d.String(), ""
	}
	if at != nil {
		loc, _ := timeutil.LoadZone(zone)
		if loc == nil {
			loc = homeLoc()
		}
		return at.In(loc).Format(time.DateOnly), timeutil.Clock(*at, loc)
	}
	return "", ""
}
func parseTaskDate(date, clock, zone string, required bool) (*timeutil.Date, *time.Time, error) {
	date, clock = strings.TrimSpace(date), strings.TrimSpace(clock)
	if date == "" {
		if required || clock != "" {
			return nil, nil, fmt.Errorf("tanggal wajib diisi")
		}
		return nil, nil, nil
	}
	d, err := timeutil.ParseDate(date)
	if err != nil {
		return nil, nil, err
	}
	if clock == "" {
		return &d, nil, nil
	}
	loc, err := timeutil.LoadZone(zone)
	if err != nil {
		return nil, nil, err
	}
	at, err := parseDateClock(date, clock, loc)
	if err != nil {
		return nil, nil, fmt.Errorf("jam harus 24 jam, JJ.MM (contoh 16.30)")
	}
	utc := at.UTC()
	return nil, &utc, nil
}

// taskZone is the zone the task form's dates are in.
func (a *App) taskZone() string {
	if p := a.period(); p != nil && p.TimeZone != "" {
		return p.TimeZone
	}
	return timeutil.DefaultZoneName
}

// taskDraftErrors checks every field of the task form at once, by the
// field's own name (audit F24: not one at a time, not "Tenggat" for a
// field labelled Jadwal).
func taskDraftErrors(d *taskDraft, zone string) map[string]string {
	errs := map[string]string{}
	if strings.TrimSpace(d.title) == "" {
		errs["title"] = "Isi judul tugas."
	}
	if strings.TrimSpace(d.output) == "" {
		errs["output"] = "Isi hasil yang diharapkan."
	}
	if d.assignee == id.Nil {
		errs["assignee"] = "Pilih PJ utama."
	}
	if _, _, err := parseTaskDate(d.deadline, d.deadlineTime, zone, true); err != nil {
		errs["deadline"] = "Tenggat di Jadwal: " + err.Error() + "."
	}
	if _, _, err := parseTaskDate(d.plannedStart, d.plannedStartTime, zone, false); err != nil {
		errs["start"] = "Mulai di Jadwal: " + err.Error() + "."
	}
	if _, _, err := parseTaskDate(d.posting, d.postingTime, zone, false); err != nil {
		errs["posting"] = "Jadwal posting: " + err.Error() + "."
	}
	return errs
}

// refreshTaskFieldErrors drops the errors of fields fixed since the last
// save, without showing new ones before the next.
func (a *App) refreshTaskFieldErrors() {
	if len(a.tasks.fieldErr) == 0 || a.tasks.draft == nil {
		return
	}
	now := taskDraftErrors(a.tasks.draft, a.taskZone())
	for k := range a.tasks.fieldErr {
		if msg, ok := now[k]; ok {
			a.tasks.fieldErr[k] = msg
		} else {
			delete(a.tasks.fieldErr, k)
		}
	}
}

func (a *App) saveTask() {
	d := a.tasks.draft
	if d == nil {
		return
	}
	zone := a.taskZone()
	if errs := taskDraftErrors(d, zone); len(errs) > 0 {
		a.tasks.fieldErr = errs
		a.tasks.err = ""
		return
	}
	a.tasks.fieldErr = nil
	dd, dt, _ := parseTaskDate(d.deadline, d.deadlineTime, zone, true)
	sd, st, _ := parseTaskDate(d.plannedStart, d.plannedStartTime, zone, false)
	pd, pt, _ := parseTaskDate(d.posting, d.postingTime, zone, false)
	req := api.TaskWriteRequest{OwnerDivisionID: d.owner, Title: d.title, Description: d.description, ExpectedOutput: d.output, Category: d.category, AssigneeID: d.assignee, PlannedStartDate: sd, PlannedStartAt: st, DeadlineDate: dd, DeadlineAt: dt, PostingDate: pd, PostingAt: pt, Reason: d.reason, ExpectedVersion: d.version}
	for sid, on := range d.shared {
		if on {
			req.SpaceIDs = append(req.SpaceIDs, sid)
		}
	}
	tid, scope := d.taskID, a.selectedSpaceID()
	var saved api.Task
	a.mutateTask("Tugas", func(s TasksAPI) error {
		var e error
		if tid == id.Nil {
			saved, e = s.CreateTask(context.Background(), scope, req)
		} else {
			saved, e = s.UpdateTask(context.Background(), tid, req)
		}
		return e
	}, func() {
		a.tasks.draft = nil
		a.tasks.inspected = id.Nil
		a.tasks.notice, a.tasks.noticeDone = "Tugas diperbarui: “"+saved.Title+"”", true
		if tid == id.Nil {
			a.tasks.notice = "Tugas dibuat: “" + saved.Title + "”"
		}
	})
}

// taskDoneText is the toast after a task change: what happened, without
// "tersimpan di server" (audit F36).
func taskDoneText(action string) string {
	switch action {
	case "Checklist":
		return "Checklist diperbarui"
	case "Komentar":
		return "Komentar terkirim"
	case "Lampiran":
		return "Lampiran disimpan"
	case "Pembukaan tugas":
		return "Tugas dibuka kembali"
	case "Pencocokan bukti":
		return "Tinjauan bukti disimpan"
	case "Perpindahan tugas":
		return "Status tugas diperbarui"
	case "Pengajuan bantuan":
		return "Permintaan bantuan terkirim"
	case "Keputusan bantuan":
		return "Keputusan bantuan disimpan"
	case "Tugas":
		return "Tugas diperbarui"
	}
	return action + " disimpan"
}

func (a *App) loadTaskMembers(did id.ID) {
	if a.tasks.members == nil {
		a.tasks.members = map[id.ID][]api.Member{}
		a.tasks.membersBusy = map[id.ID]bool{}
		a.tasks.memberErrors = map[id.ID]string{}
	}
	if _, ok := a.tasks.members[did]; ok || a.tasks.membersBusy[did] {
		return
	}
	service, ok := a.workspaceService()
	if !ok {
		return
	}
	gen, seq, p := a.gen, a.tasks.seq, a.periodID
	a.tasks.membersBusy[did] = true
	a.async(func() func() {
		members, err := service.Members(context.Background(), p, did)
		return func() {
			if gen != a.gen || seq != a.tasks.seq {
				return
			}
			a.tasks.membersBusy[did] = false
			if err != nil {
				a.tasks.memberErrors[did] = a.taskFailure(err)
				return
			}
			a.tasks.members[did] = members
		}
	})
}
func (a *App) loadTaskHistory(tid id.ID) {
	s, ok := a.taskService()
	if !ok || a.tasks.historyBusy || a.tasks.historyLoaded {
		return
	}
	gen, seq := a.gen, a.tasks.seq
	a.tasks.historySeq++
	hseq := a.tasks.historySeq
	a.tasks.historyBusy = true
	a.async(func() func() {
		events, err := s.TaskHistory(context.Background(), tid)
		return func() {
			if gen != a.gen || seq != a.tasks.seq || tid != a.tasks.inspected || hseq != a.tasks.historySeq {
				return
			}
			a.tasks.historyBusy = false
			if err != nil {
				a.tasks.historyErr = a.taskFailure(err)
				return
			}
			a.tasks.history = events
			a.tasks.historyLoaded = true
		}
	})
}
func (a *App) loadTaskNotifications() {
	s, ok := a.taskService()
	if !ok {
		a.tasks.notificationsErr = "Layanan notifikasi belum tersedia."
		return
	}
	if a.tasks.notificationsBusy {
		return
	}
	gen, seq := a.gen, a.tasks.seq
	a.tasks.notificationsBusy = true
	a.tasks.notificationsErr = ""
	a.async(func() func() {
		items, err := s.Notifications(context.Background())
		return func() {
			if gen != a.gen || seq != a.tasks.seq {
				return
			}
			a.tasks.notificationsBusy = false
			if err != nil {
				a.tasks.notifications = nil
				a.tasks.notificationsErr = a.failed(err)
				return
			}
			a.tasks.notifications = items
			a.tasks.notificationsLoaded = true
		}
	})
}

// taskAction runs a card menu action. Duplicating opens a prefilled form to
// review before saving; cancelling asks for a reason because history and
// evidence stay (PRD TSK-05). There is no silent deletion.
func (a *App) taskAction(tid id.ID, action string) {
	t := a.taskByID(tid)
	if t == nil || !t.Permissions.Manage {
		return
	}
	switch action {
	case "edit":
		a.workspace.Open(tid)
		a.editTask(*t)
	case "duplicate":
		a.editTask(*t)
		a.tasks.draft.taskID, a.tasks.draft.version = id.Nil, 0
		a.tasks.draft.title = t.Title + " (salinan)"
		a.workspace.Close()
		a.tasks.notice = "Periksa salinan, lalu simpan untuk membuat tugas baru."
	case "remind":
		a.remindTask(*t)
	case "cancel":
		a.tasks.cancelID, a.tasks.cancelIDs, a.tasks.cancelOpen, a.tasks.cancelReason = tid, nil, true, ""
		a.tasks.cancelChoice = a.lastCancelReason
	}
}

// taskCancellable reports a task the user may cancel, as the server
// decides it: progress and manage rights, not cancelled yet, and on the
// server already. Only these can be picked for "Batalkan (N)".
func taskCancellable(t api.Task) bool {
	return t.Permissions.Manage && t.Permissions.Progress && t.Progress != api.TaskCancelled && !t.LocalPending
}

// beginBulkCancel opens "Batalkan tugas" for the tasks picked on the
// board, with the same reason chips; one reason goes to all.
func (a *App) beginBulkCancel(ids []id.ID) {
	ids = a.cancellableTasks(ids)
	if len(ids) == 0 || a.taskWriteBlocked() {
		return
	}
	a.tasks.cancelID, a.tasks.cancelIDs, a.tasks.cancelOpen, a.tasks.cancelReason = id.Nil, ids, true, ""
	a.tasks.bulkFailed = ""
	a.tasks.cancelChoice = a.lastCancelReason
}

// cancellableTasks is ids without those the user can no longer cancel.
func (a *App) cancellableTasks(ids []id.ID) []id.ID {
	var out []id.ID
	for _, tid := range ids {
		if t := a.taskByID(tid); t != nil && taskCancellable(*t) && !a.sheetLocked(tid) {
			out = append(out, tid)
		}
	}
	return out
}

// cancelFailure is one task "Batalkan (N)" could not cancel, and why.
type cancelFailure struct {
	id           id.ID
	title, cause string
}

// cancelTasks cancels each task with the same reason, one request after
// another, as cancelling one does. Those that fail stay picked on the board
// and the summary says why ("8 dibatalkan, 1 gagal: …"); when all succeed
// select mode closes.
func (a *App) cancelTasks(ids []id.ID, reason string) {
	service, ok := a.taskService()
	if !ok || a.taskWriteBlocked() {
		return
	}
	type job struct {
		id      id.ID
		title   string
		version int64
	}
	var jobs []job
	for _, tid := range ids {
		if t := a.taskByID(tid); t != nil && taskCancellable(*t) && !a.sheetLocked(tid) {
			jobs = append(jobs, job{t.ID, t.Title, t.Version})
		}
	}
	if len(jobs) == 0 {
		return
	}
	gen, seq := a.gen, a.tasks.seq
	a.tasks.busy = true
	a.tasks.err, a.tasks.notice = "", ""
	a.projectTasks()
	a.async(func() func() {
		var failed []cancelFailure
		var errs []error
		for _, j := range jobs {
			req := api.TaskMoveRequest{Progress: api.TaskCancelled, ExpectedVersion: j.version, Reason: reason}
			if _, err := service.MoveTask(context.Background(), j.id, req); err != nil {
				failed = append(failed, cancelFailure{id: j.id, title: j.title, cause: bulkCancelCause(err)})
				errs = append(errs, err)
			}
		}
		return func() {
			if gen != a.gen || seq != a.tasks.seq {
				return
			}
			a.tasks.busy = false
			done := len(jobs) - len(failed)
			if done > 0 {
				a.conn = connOnline
			}
			for _, err := range errs {
				// A lost session or connection is the app's to handle.
				if client.IsUnauthenticated(err) || client.IsUnreachable(err) {
					a.failed(err)
					break
				}
			}
			summary := bulkCancelSummary(done, failed)
			var keep []id.ID
			for _, f := range failed {
				keep = append(keep, f.id)
			}
			if len(failed) == 0 {
				a.workspace.SetSelecting(false)
				a.tasks.notice = summary
			} else {
				a.workspace.Select(keep)
				a.tasks.bulkFailed = summary
			}
			a.tasks.historyLoaded = false
			a.tasks.historySeq++
			a.tasks.notificationsLoaded = false
			a.loadTasks()
		}
	})
}

// bulkCancelCause is why one task of "Batalkan (N)" was not cancelled.
func bulkCancelCause(err error) string {
	var e *client.Error
	if errors.As(err, &e) {
		switch e.Status {
		case http.StatusConflict:
			return "sudah diubah orang lain, muat ulang lalu coba lagi"
		case http.StatusForbidden:
			return "kamu tidak berhak membatalkannya"
		case http.StatusNotFound:
			return "tugas tidak ditemukan"
		}
	}
	return strings.TrimSuffix(errorText(err), ".")
}

// bulkCancelSummary is the outcome of "Batalkan (N)": "3 tugas
// dibatalkan." when all succeed, else "8 dibatalkan, 1 gagal: “Poster”
// (sudah diubah …)", naming each failure.
func bulkCancelSummary(done int, failed []cancelFailure) string {
	if len(failed) == 0 {
		return fmt.Sprintf("%d tugas dibatalkan.", done)
	}
	parts := make([]string, len(failed))
	for i, f := range failed {
		parts[i] = "“" + f.title + "” (" + f.cause + ")"
	}
	return fmt.Sprintf("%d dibatalkan, %d gagal: %s", done, len(failed), strings.Join(parts, "; "))
}

// cancelReasons are the one-tap reasons of "Batalkan tugas"; with
// cancelOther the note is the reason and is required.
var cancelReasons = []string{"Salah input / duplikat", "Tidak jadi dikerjakan", "Digabung ke tugas lain", "Diganti rencana", cancelOther}

const cancelOther = "Lainnya"

// cancelReasonText is the reason as saved in the task's history: the chip,
// then the note when there is one ("Digabung ke tugas lain: ke #T12").
// "" when it is not complete yet.
func cancelReasonText(choice, note string) string {
	note = strings.TrimSpace(note)
	switch {
	case choice == "":
		return ""
	case choice == cancelOther && note == "":
		return ""
	case note == "":
		return choice
	}
	return choice + ": " + note
}

func (a *App) confirmCancelTask() {
	reason := cancelReasonText(a.tasks.cancelChoice, a.tasks.cancelReason)
	if reason == "" {
		a.tasks.err = "Pilih alasan pembatalan."
		if a.tasks.cancelChoice == cancelOther {
			a.tasks.err = "Tulis alasan pembatalan."
		}
		return
	}
	// The same reason is picked first next time, for this session.
	a.lastCancelReason = a.tasks.cancelChoice
	a.tasks.cancelOpen = false
	if ids := a.tasks.cancelIDs; len(ids) > 0 {
		a.tasks.cancelIDs = nil
		a.cancelTasks(ids, reason)
		return
	}
	a.tasks.reason = reason
	a.moveTask(workspaceui.MoveRequest{TaskID: a.tasks.cancelID, Destination: workspaceui.Cancelled})
	a.tasks.reason = ""
}

// taskIsMine reports a task the signed-in user leads or helps on, for the
// board's "Saya saja" filter.
func (a *App) taskIsMine(t api.Task) bool {
	if a.user.ID == id.Nil {
		return false
	}
	if t.Assignee.ID == a.user.ID {
		return true
	}
	for _, p := range t.Participants {
		if p.ID == a.user.ID {
			return true
		}
	}
	return false
}

// taskLabels splits a task's category into its labels. The API keeps one
// category text, so several labels are written "Desain, Urgent".
func taskLabels(category string) []string {
	var out []string
	for _, part := range strings.Split(category, ",") {
		part = strings.TrimSpace(part)
		if part == "" || slices.Contains(out, part) {
			continue
		}
		out = append(out, part)
	}
	return out
}

// taskNumber is t's number (#T12) shown here: its number in the open Space,
// else in its division Space, else any; 0 from a server before Tahap 6a.
func (a *App) taskNumber(t api.Task) int64 {
	if len(t.Numbers) == 0 {
		return 0
	}
	if n := t.Numbers[a.selectedSpaceID().String()]; n > 0 {
		return n
	}
	var any int64
	for _, sid := range t.SpaceIDs {
		n := t.Numbers[sid.String()]
		if n == 0 {
			continue
		}
		for _, s := range a.access.spaces {
			if s.ID == sid && s.Kind == api.SpaceDivision {
				return n
			}
		}
		if any == 0 {
			any = n
		}
	}
	return any
}

// taskCode is the canvas' "#T12"; before Tahap 6a, the short ID code.
func (a *App) taskCode(t api.Task) string {
	if n := a.taskNumber(t); n > 0 {
		return fmt.Sprintf("#T%d", n)
	}
	return taskRef(t.ID)
}

// taskMatches tells whether a search matches t: its title, label or PJ,
// or its number written as "#T12", "T12" or "12".
func (a *App) taskMatches(t api.Task, q string) bool {
	if strings.Contains(strings.ToLower(t.Title+" "+t.Category+" "+t.Assignee.DisplayName), q) {
		return true
	}
	num := strings.TrimPrefix(strings.TrimPrefix(q, "#"), "t")
	if num == "" || strings.Trim(num, "0123456789") != "" {
		return false
	}
	n := a.taskNumber(t)
	return n > 0 && fmt.Sprint(n) == strings.TrimLeft(num, "0")
}

// taskRef is a short code for a task: the last four characters of its ID,
// shown where a server has no task numbers yet.
func taskRef(tid id.ID) string {
	s := strings.ReplaceAll(tid.String(), "-", "")
	if len(s) < 4 {
		return ""
	}
	return "#" + strings.ToUpper(s[len(s)-4:])
}

// taskShortDate is the card's deadline: "5 Nov", with the clock when set.
func taskShortDate(t api.Task) string {
	if t.DeadlineDate != nil {
		return fmt.Sprintf("%d %s", t.DeadlineDate.Day, shortMonth(int(t.DeadlineDate.Month)))
	}
	if t.DeadlineAt != nil {
		loc, _ := timeutil.LoadZone(t.TimeZone)
		if loc == nil {
			loc = homeLoc()
		}
		at := t.DeadlineAt.In(loc)
		return fmt.Sprintf("%d %s", at.Day(), shortMonth(int(at.Month())))
	}
	return ""
}

func shortMonth(m int) string {
	names := []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	if m < 1 || m > 12 {
		return ""
	}
	return names[m-1]
}
