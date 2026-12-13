package appui

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// checklistAPI is optional on TasksAPI so test doubles without checklists
// still satisfy it; the HTTP client implements it.
type checklistAPI interface {
	AddTaskChecklist(context.Context, id.ID, string) (api.TaskChecklistItem, error)
	UpdateTaskChecklist(context.Context, id.ID, id.ID, api.TaskChecklistRequest) error
	DeleteTaskChecklist(context.Context, id.ID, id.ID) error
}

func (a *App) checklistService() (checklistAPI, bool) {
	s, ok := a.taskService()
	if !ok {
		return nil, false
	}
	cl, ok := s.(checklistAPI)
	return cl, ok
}

// detailIcons are the task modal's icons from canvas A (stroke 1.7).
var detailIcons = func() map[string]*ui.SVG {
	paths := map[string]string{
		"submit":    `<circle cx="12" cy="12" r="9"/><path d="m8.5 12 2.5 2.5 4.5-5"/>`,
		"tag":       `<path d="M3 12V4h8l9 9-8 8-9-9Z"/><circle cx="7.5" cy="8.5" r="1.2"/>`,
		"checklist": `<rect x="4" y="4" width="16" height="16" rx="3"/><path d="m8.5 12 2.5 2.5 4.5-5"/>`,
		"userplus":  `<circle cx="9" cy="8" r="3.5"/><path d="M3 20a6 6 0 0 1 12 0M19 8v6M16 11h6"/>`,
		"clip":      `<path d="m21 11-8.5 8.5a5 5 0 0 1-7-7L14 4a3.5 3.5 0 0 1 5 5l-8.5 8.5a2 2 0 0 1-3-3L15 7"/>`,
		"download":  `<path d="M12 4v11M7 10l5 5 5-5M5 20h14"/>`,
		"help":      `<circle cx="12" cy="12" r="9"/><path d="M9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.6.3-1 .8-1 1.5v.7M12 17h.01"/>`,
		"lines":     `<path d="M4 6h16M4 12h16M4 18h10"/>`,
		"comment":   `<path d="M4 5h16v11H9l-5 4Z"/>`,
		"more":      `<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>`,
		"bell":      `<path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10 21h4"/>`,
		"forward":   `<path d="M4 12h15M13 6l6 6-6 6"/>`,
	}
	icons := make(map[string]*ui.SVG, len(paths))
	for name, path := range paths {
		icons[name] = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">` + path + `</svg>`))
	}
	return icons
}()

func detailIcon(name string) *ui.SVG {
	if icon := detailIcons[name]; icon != nil {
		return icon
	}
	return chromeIcon(name)
}

// outlineButton is canvas A's .btn-outline: icon and label in a bordered
// button. primary fills it with the accent, as "Serahkan hasil".
func outlineButton(c *ui.Context, label, icon string, primary bool) ui.Element {
	t := c.Theme()
	b := touchTarget(c, ui.ButtonBase(c).Label(label).Row().AlignItems(ui.Center).Gap(8).Height(34).Padding(0, 12).Radius(8).Border(1, t.Border).TextColor(t.Text).Shrink(0))
	switch {
	case primary:
		b.Background(t.Accent).BorderColor(t.Accent).TextColor(t.AccentText)
		if b.Hovered() {
			b.Background(t.AccentHover)
		}
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.FocusRing(b.FocusVisible()).Children(func() {
		if icon != "" {
			ui.Icon(c, detailIcon(icon)).Size(15, 15).Shrink(0)
		}
		label := ui.Text(c, label).FontSize(13).MaxLines(1)
		if primary {
			label.FontWeight(600)
		}
	})
	return b
}

// labelChip is a colored label as on the cards.
func labelChip(c *ui.Context, key any, name string) ui.Element {
	return ui.Text(c.Key(key), name).FontSize(11).Bold().Padding(4, 9).Radius(6).Background(tagColor(name)).TextColor(ui.Hex("#24221c")).MaxLines(1)
}

// sectionTitle is a heading of the task sheet, with a note such as "2/2".
func sectionTitle(c *ui.Context, title, note string) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(14).Bold()
		if note != "" {
			ui.Text(c, note).Font(FontMono).FontSize(12).TextColor(c.Theme().TextMuted)
		}
	})
}

// boardToolbar is the space board's toolbar on canvas A: card colors, a
// filter popover (text, cancelled tasks, reload) and "Saya saja".
func (a *App) boardToolbar(c *ui.Context) {
	t := c.Theme()
	phone := isMobile(c)
	if phone {
		a.boardChips(c)
		return
	}
	ui.Row(c.Key("board-toolbar")).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		if !phone {
			a.cardColorChoices(c)
		}
		filtered := strings.TrimSpace(a.tasks.filter) != "" || a.tasks.showCancelled
		label := "Filter"
		if filtered {
			label = "Filter aktif"
		}
		f := outlineButton(c.Key("board-filter"), label, "filter", false)
		if filtered {
			f.Background(t.SurfaceHover)
		}
		if f.Clicked() {
			a.tasks.filterOpen = !a.tasks.filterOpen
		}
		popover(c, f, &a.tasks.filterOpen, 280, func() {
			ui.Text(c, "Filter board").Bold()
			in := ui.TextInput(c.Key("task-filter"), &a.tasks.filter).Label("Filter tugas").Placeholder("Judul, label, atau PJ…").FillWidth()
			if in.Changed() {
				a.projectTasks()
			}
			if spaceButton(c.Key("show-cancelled"), "Tampilkan yang dibatalkan", "archive", a.tasks.showCancelled).FillWidth().Clicked() {
				a.tasks.showCancelled = !a.tasks.showCancelled
				a.projectTasks()
			}
			if filtered && spaceButton(c.Key("filter-reset"), "Hapus filter", "close", false).FillWidth().Clicked() {
				a.tasks.filter, a.tasks.showCancelled = "", false
				a.projectTasks()
			}
			if spaceButton(c.Key("filter-reload"), "Muat ulang tugas", "refresh", false).FillWidth().Disabled(a.tasks.loading || a.tasks.busy).Clicked() {
				a.loadTasks()
			}
		})
		mine := outlineButton(c.Key("board-mine"), "Saya saja", "", false)
		if a.tasks.mineOnly {
			mine.Background(t.SurfaceHover).BorderColor(t.Accent)
		}
		if mine.Clicked() {
			a.tasks.mineOnly = !a.tasks.mineOnly
			a.projectTasks()
		}
	})
}

func (a *App) taskChecklistView(c *ui.Context, t api.Task) {
	th := c.Theme()
	cl, ok := a.checklistService()
	if !ok {
		return
	}
	edit := (t.Permissions.Manage || t.Permissions.Progress) && t.Progress != api.TaskCancelled
	// An item deleted a moment ago stays hidden while it can be undone.
	checklist := slices.DeleteFunc(slices.Clone(t.Checklist), func(x api.TaskChecklistItem) bool { return a.deletePending(taskChecklistKey(x.ID)) })
	if len(checklist) == 0 && !edit {
		return
	}
	done := 0
	for _, item := range checklist {
		if item.Done {
			done++
		}
	}
	ui.Column(c.Key("checklist")).FillWidth().Gap(8).Children(func() {
		note := ""
		if len(checklist) > 0 {
			note = fmt.Sprintf("%d/%d", done, len(checklist))
		}
		sectionTitle(c, "Checklist", note)
		if len(checklist) > 0 {
			track := ui.Row(c).FillWidth().Height(6).Radius(3).Background(th.SurfaceHover)
			width := track.Bounds().W
			if width == 0 {
				c.After(0)
			}
			track.Children(func() {
				if width > 0 && done > 0 {
					ui.Box(c).Width(width * float32(done) / float32(len(checklist))).FillHeight().Radius(3).Background(th.Success)
				}
			})
		}
		for _, item := range checklist {
			item := item
			ui.Row(c.Key(item.ID)).FillWidth().Gap(10).AlignItems(ui.Center).MinHeight(34).Children(func() {
				box := ui.ButtonBase(c.Key("tick")).Label("Centang "+item.Body).Size(20, 20).Radius(5).Border(1, th.Border).Center().Disabled(!edit || a.taskWriteBlocked())
				if item.Done {
					box.Background(th.Accent).BorderColor(th.Accent)
				}
				box.FocusRing(box.FocusVisible()).Children(func() {
					if item.Done {
						ui.Icon(c, spaceIcon("check")).Size(14, 14).TextColor(th.AccentText)
					}
				})
				if box.Clicked() {
					next := !item.Done
					a.mutateTask("Checklist", func(TasksAPI) error {
						return cl.UpdateTaskChecklist(context.Background(), t.ID, item.ID, api.TaskChecklistRequest{Done: &next})
					}, nil)
				}
				label := ui.Text(c, item.Body).FontSize(13).Grow(1).MinWidth(0)
				if item.Done {
					label.TextColor(th.TextMuted).Strikethrough()
				}
				if edit && touchTarget(c, trashIconButton(c, "Hapus "+item.Body).Disabled(a.taskWriteBlocked())).Clicked() {
					a.deleteTaskChecklistWithUndo(cl, t, item)
				}
			})
		}
		if edit {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				in := ui.TextInput(c.Key("checklist-new"), &a.tasks.checklistNew).Label("Item checklist baru").Placeholder("Tambah item lalu Enter").Grow(1).MinWidth(0).Bind(&a.tasks.checklistRef)
				add := spaceButton(c, "Tambah", "plus", false).Disabled(a.taskWriteBlocked() || strings.TrimSpace(a.tasks.checklistNew) == "")
				if (in.Submitted() || add.Clicked()) && strings.TrimSpace(a.tasks.checklistNew) != "" {
					body := strings.TrimSpace(a.tasks.checklistNew)
					a.mutateTask("Checklist", func(TasksAPI) error {
						_, err := cl.AddTaskChecklist(context.Background(), t.ID, body)
						return err
					}, func() { a.tasks.checklistNew = "" })
				}
			})
		}
	})
}

// taskWriteFrom is the task's current metadata as a write request, so one
// field can change without the full editor.
func taskWriteFrom(t api.Task) api.TaskWriteRequest {
	return api.TaskWriteRequest{OwnerDivisionID: t.OwnerDivisionID, SpaceIDs: slices.Clone(t.SpaceIDs), Title: t.Title, Description: t.Description, ExpectedOutput: t.ExpectedOutput, Category: t.Category, AssigneeID: t.Assignee.ID, PlannedStartDate: t.PlannedStartDate, PlannedStartAt: t.PlannedStartAt, DeadlineDate: t.DeadlineDate, DeadlineAt: t.DeadlineAt, PostingDate: t.PostingDate, PostingAt: t.PostingAt, ExpectedVersion: t.Version}
}

// quickUpdateTask saves one change to a task's metadata (label, PJ,
// description) through the same update the editor uses.
func (a *App) quickUpdateTask(t api.Task, action string, change func(*api.TaskWriteRequest), after func()) {
	req := taskWriteFrom(t)
	change(&req)
	tid := t.ID
	a.mutateTask(action, func(s TasksAPI) error { _, err := s.UpdateTask(context.Background(), tid, req); return err }, after)
}

func (a *App) taskLabelPopover(c *ui.Context, anchor ui.Element, t api.Task) {
	ui.PopoverBase(c, anchor, &a.tasks.labelOpen, func(panel ui.Element) {
		popPanel(panel, 0)
		th := c.Theme()
		panel.Margin(6, 0, 0, 0).Width(280).Padding(12).Gap(8).Radius(12).Background(th.Surface).Border(1, th.Border).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .25))
		ui.Text(c, "Label").Bold()
		in := ui.TextInput(c.Key("label-input"), &a.tasks.labelDraft).Label("Label tugas").Placeholder("Desain, Urgent").FillWidth().AutoFocus()
		muted(c, "Pisahkan beberapa label dengan koma.").FontSize(11)
		ui.Row(c).Wrap().Gap(4).Children(func() {
			for i, l := range taskLabels(a.tasks.labelDraft) {
				labelChip(c, i, l)
			}
		})
		if (in.Submitted() || primarySpaceButton(c, "Simpan label", "check").FillWidth().Disabled(a.taskWriteBlocked() || a.tasks.labelDraft == t.Category).Clicked()) && a.tasks.labelDraft != t.Category {
			category := strings.Join(taskLabels(a.tasks.labelDraft), ", ")
			a.tasks.labelOpen = false
			a.quickUpdateTask(t, "Label", func(r *api.TaskWriteRequest) { r.Category = category }, nil)
		}
	}).AttachTo(anchor, ui.AnchorBottomLeft, ui.AnchorTopLeft)
}

func (a *App) taskPJPopover(c *ui.Context, anchor ui.Element, t api.Task) {
	ui.PopoverBase(c, anchor, &a.tasks.pjOpen, func(panel ui.Element) {
		popPanel(panel, 0)
		th := c.Theme()
		panel.Margin(6, 0, 0, 0).Width(290).MaxHeight(420).Padding(12).Gap(8).Radius(12).Background(th.Surface).Border(1, th.Border).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .25))
		ui.Text(c, "Ganti PJ utama").Bold()
		ui.TextInput(c.Key("pj-reason"), &a.tasks.pjReason).Label("Alasan perubahan PJ").Placeholder("Alasan perubahan PJ *").FillWidth()
		did := t.OwnerDivisionID
		if a.tasks.membersBusy[did] {
			muted(c, "Memuat anggota…")
		}
		if e := a.tasks.memberErrors[did]; e != "" {
			ui.Text(c, e).FontSize(12).TextColor(th.Danger)
		}
		ui.Scroll(c).MaxHeight(240).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				for _, m := range a.tasks.members[did] {
					m := m
					b := spaceButton(c.Key(m.UserID), m.DisplayName, "user", m.UserID == t.Assignee.ID).FillWidth().Disabled(a.taskWriteBlocked() || strings.TrimSpace(a.tasks.pjReason) == "" || m.UserID == t.Assignee.ID)
					if b.Clicked() {
						reason := strings.TrimSpace(a.tasks.pjReason)
						a.tasks.pjOpen = false
						a.quickUpdateTask(t, "PJ", func(r *api.TaskWriteRequest) { r.AssigneeID, r.Reason = m.UserID, reason }, nil)
					}
				}
			})
		})
	}).AttachTo(anchor, ui.AnchorBottomLeft, ui.AnchorTopLeft)
}

// taskReopenView reopens a finished or cancelled task with a reason.
func (a *App) taskReopenView(c *ui.Context, t api.Task) {
	if !t.Permissions.Manage || (t.Progress != api.TaskDone && t.Progress != api.TaskCancelled) || a.offlineMode() || a.sheetLocked(t.ID) {
		return
	}
	ui.Column(c.Key("reopen")).FillWidth().Gap(8).Disabled(a.taskWriteBlocked()).Children(func() {
		taskInput(c, "task-reason", "Alasan membuka kembali *", &a.tasks.reason)
		if spaceButton(c, "Buka kembali tugas", "refresh", false).Disabled(strings.TrimSpace(a.tasks.reason) == "").Clicked() {
			reason := a.tasks.reason
			a.mutateTask("Pembukaan tugas", func(s TasksAPI) error {
				_, e := s.MoveTask(context.Background(), t.ID, api.TaskMoveRequest{Progress: api.TaskTodo, ExpectedVersion: t.Version, Reason: reason})
				return e
			}, nil)
		}
	})
}

// selfReviewBlocked: the latest submission is the viewer's own, and only a
// kadiv or an admin may approve their own (TaskPermissions.SelfReview).
func (a *App) selfReviewBlocked(t api.Task, e api.TaskEvidence) bool {
	return e.SubmittedBy.ID == a.user.ID && !t.Permissions.SelfReview
}

// reviewWaitText says who reviews a submission its submitter may not.
func (a *App) reviewWaitText(t api.Task) string {
	who := "kadiv atau peninjau lain di divisi ini"
	if sp := a.selectedSpace(); sp != nil {
		for _, d := range sp.Divisions {
			if d.ID == t.OwnerDivisionID {
				who = "kadiv " + d.Name + " atau peninjau lain"
			}
		}
	}
	return "Menunggu ditinjau oleh " + who + ". Hasil yang kamu serahkan sendiri tidak bisa kamu cocokkan."
}

// approveReason is what an approval says when the reviewer writes
// nothing: servers before 0.4.5 ask for a reason even then.
func (a *App) approveReason(e api.TaskEvidence) string {
	if e.SubmittedBy.ID == a.user.ID {
		return api.SelfApprovedReason
	}
	return "Bukti sesuai"
}

// taskEvidenceReview is the latest submission's review: "Bukti sesuai" in
// one click, "Bukti tidak sesuai" with the correction it asks for, or, for
// a submission its submitter may not review, who it waits for.
func (a *App) taskEvidenceReview(c *ui.Context, t api.Task, e api.TaskEvidence) {
	th := c.Theme()
	if a.selfReviewBlocked(t, e) {
		if e.MatchStatus == api.MatchPending {
			ui.Text(c, a.reviewWaitText(t)).FontSize(12).TextColor(th.Warning)
		}
		return
	}
	ui.Row(c).Gap(6).Wrap().Children(func() {
		label := "Bukti sesuai"
		if e.SubmittedBy.ID == a.user.ID {
			label = "Setujui sendiri"
		}
		if primarySpaceButton(c, label, "check").Disabled(a.taskWriteBlocked() || e.MatchStatus == api.MatchVerified).Clicked() {
			reason := a.approveReason(e)
			a.tasks.rejecting = false
			a.mutateTask("Pencocokan bukti", func(s TasksAPI) error {
				_, err := s.ReviewTaskEvidence(context.Background(), t.ID, e.ID, api.TaskEvidenceReviewRequest{Matched: true, Reason: reason, ExpectedVersion: t.Version})
				return err
			}, nil)
		}
		if spaceButton(c, "Bukti tidak sesuai", "close", a.tasks.rejecting).Border(1, th.Border).Disabled(a.taskWriteBlocked() || e.MatchStatus == api.MatchRejected).Clicked() {
			a.tasks.rejecting, a.tasks.reason = !a.tasks.rejecting, ""
		}
	})
	if !a.tasks.rejecting || e.MatchStatus == api.MatchRejected {
		return
	}
	ui.Column(c.Key("reject-form")).FillWidth().Gap(8).Children(func() {
		taskInput(c, "review-reason", "Apa yang perlu dikoreksi? *", &a.tasks.reason)
		ui.Row(c).Gap(8).Children(func() {
			if spaceButton(c, "Tandai tidak sesuai", "close", true).Disabled(a.taskWriteBlocked() || strings.TrimSpace(a.tasks.reason) == "").Clicked() {
				reason := strings.TrimSpace(a.tasks.reason)
				a.mutateTask("Pencocokan bukti", func(s TasksAPI) error {
					_, err := s.ReviewTaskEvidence(context.Background(), t.ID, e.ID, api.TaskEvidenceReviewRequest{Matched: false, Reason: reason, ExpectedVersion: t.Version})
					return err
				}, func() { a.tasks.rejecting, a.tasks.reason = false, "" })
			}
			if spaceButton(c, "Batal", "", false).Clicked() {
				a.tasks.rejecting, a.tasks.reason = false, ""
			}
		})
	})
}

func (a *App) taskHelpView(c *ui.Context, t api.Task) {
	if len(t.HelpRequests) == 0 && !(t.Permissions.Help && a.tasks.helpOpen) {
		return
	}
	ui.Column(c.Key("help")).FillWidth().Gap(8).Children(func() {
		sectionTitle(c, "Bantuan", "")
		for _, h := range t.HelpRequests {
			ui.Column(c.Key(h.ID)).FillWidth().Gap(5).Children(func() {
				ui.Text(c, h.User.DisplayName+" · "+taskHelpLabel(h.Status)).FontSize(12)
				if h.Message != "" {
					muted(c, h.Message)
				}
				if t.Permissions.Manage && h.Status == "pending" {
					ui.Row(c).Gap(6).Children(func() {
						for _, decision := range []struct {
							label    string
							approved bool
						}{{"Terima bantuan", true}, {"Tolak bantuan", false}} {
							if spaceButton(c, decision.label, "users", false).Disabled(a.taskWriteBlocked()).Clicked() {
								req := api.TaskHelpDecisionRequest{Approved: decision.approved, ExpectedVersion: t.Version}
								a.mutateTask("Keputusan bantuan", func(s TasksAPI) error { _, err := s.DecideTaskHelp(context.Background(), t.ID, h.ID, req); return err }, nil)
							}
						}
					})
				}
			})
		}
		if t.Permissions.Help && a.tasks.helpOpen {
			taskInput(c, "task-help", "Pesan pengajuan bantuan", &a.tasks.help)
			if primarySpaceButton(c, "Kirim pengajuan", "users").Disabled(a.taskWriteBlocked()).Clicked() {
				message := a.tasks.help
				a.mutateTask("Pengajuan bantuan", func(s TasksAPI) error {
					_, err := s.RequestTaskHelp(context.Background(), t.ID, api.TaskHelpCreateRequest{Message: message})
					return err
				}, func() { a.tasks.help, a.tasks.helpOpen = "", false })
			}
		}
	})
}

// activity is one line of the "Komentar dan aktivitas" timeline.
type activity struct {
	key       string
	at        time.Time
	who, text string
	note      string
	comment   bool
	cm        api.TaskComment
}

// taskActivity merges comments with what happened to the task, newest
// first. Before the full history is loaded it is built from data already in
// the task (creation, evidence, reviews, help); afterwards from history.
func (a *App) taskActivity(t api.Task) []activity {
	var out []activity
	for _, cm := range t.Comments {
		out = append(out, activity{key: "c" + cm.ID.String(), at: cm.CreatedAt, who: cm.Author.DisplayName, text: cm.Body, comment: true, cm: cm})
	}
	if a.tasks.historyLoaded && a.tasks.inspected == t.ID {
		for _, e := range a.tasks.history {
			if e.Action == "task.comment" {
				continue
			}
			out = append(out, activity{key: "h" + e.ID.String(), at: e.CreatedAt, who: e.Actor.DisplayName, text: strings.ToLower(taskEventLabel(e.Action)[:1]) + taskEventLabel(e.Action)[1:], note: e.Reason})
		}
	} else {
		if t.CreatedBy.DisplayName != "" {
			text := "membuat tugas"
			if t.Assignee.DisplayName != "" {
				text += " dan menetapkan " + t.Assignee.DisplayName + " sebagai PJ"
			}
			out = append(out, activity{key: "created", at: t.CreatedAt, who: t.CreatedBy.DisplayName, text: text})
		}
		for _, e := range t.Evidence {
			out = append(out, activity{key: "e" + e.ID.String(), at: e.SubmittedAt, who: e.SubmittedBy.DisplayName, text: "menyerahkan hasil"})
			if e.ReviewedAt != nil && e.ReviewedBy != nil {
				text := "mencocokkan bukti: " + strings.ToLower(matchLabel(e.MatchStatus))
				if e.ReviewedBy.ID == e.SubmittedBy.ID && e.MatchStatus == api.MatchVerified {
					text = "menyetujui hasilnya sendiri (disetujui sendiri)"
				}
				out = append(out, activity{key: "r" + e.ID.String(), at: *e.ReviewedAt, who: e.ReviewedBy.DisplayName, text: text, note: e.ReviewReason})
			}
		}
		for _, h := range t.HelpRequests {
			out = append(out, activity{key: "b" + h.ID.String(), at: h.CreatedAt, who: h.User.DisplayName, text: "mengajukan bantuan · " + strings.ToLower(taskHelpLabel(h.Status)), note: h.Message})
		}
	}
	slices.SortStableFunc(out, func(x, y activity) int { return y.at.Compare(x.at) })
	return out
}

// evidenceURLProblem is what is wrong with a result link as typed, or ""
// when it is empty or a usable https:// link.
func evidenceURLProblem(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return ""
	}
	if strings.ContainsAny(v, " \t\r\n") {
		return "Tautan tidak boleh berisi spasi."
	}
	if !strings.HasPrefix(strings.ToLower(v), "https://") {
		return "Tautan harus diawali https://"
	}
	u, err := url.Parse(v)
	if err != nil || u.Hostname() == "" || !strings.Contains(u.Hostname(), ".") || u.User != nil {
		return "Tautan belum lengkap, misalnya https://drive.google.com/…"
	}
	return ""
}

// taskEvidenceForm is "Serahkan hasil": a link, files, or both, and a
// note. It is sent only when the link, if any, is a usable https:// one.
func (a *App) taskEvidenceForm(c *ui.Context, t api.Task) {
	th := c.Theme()
	ui.Column(c.Key("evidence-form")).FillWidth().Gap(10).Padding(12).Radius(8).Border(1, th.Accent).Children(func() {
		muted(c, "Waktu penyerahan asli tetap tersimpan. Tinjauan mencocokkan hasil dengan tugas.").FontSize(12)
		_, canFiles := a.taskFilesService()
		canFiles = canFiles && a.PickFile != nil
		if canFiles {
			if i := Segmented(c, "Bentuk hasil", []string{"Tautan", "Unggah berkas"}, a.tasks.evidenceMode); i >= 0 {
				a.tasks.evidenceMode = i
			}
		} else {
			a.tasks.evidenceMode = 0
		}
		problem := evidenceURLProblem(a.tasks.evidenceURL)
		if a.tasks.evidenceMode == 0 {
			taskInputHint(c, "evidence-url", "Tautan hasil (https://…)", "https://drive.google.com/…", &a.tasks.evidenceURL)
			if problem != "" {
				ui.Text(c, problem).FontSize(12).TextColor(th.Danger)
			}
		} else {
			ui.Column(c.Key("evidence-files")).FillWidth().Gap(6).Children(func() {
				for _, f := range a.tasks.evidenceFiles {
					f := f
					a.evidenceFileRow(c, t, f, func() { a.dropEvidenceFile(t, f) })
				}
				label := "Pilih berkas"
				if len(a.tasks.evidenceFiles) > 0 {
					label = "Tambah berkas"
				}
				if a.tasks.evidenceUploading {
					label = "Mengunggah…"
				}
				if spaceButton(c.Key("evidence-pick"), label, "plus", false).Border(1, th.Border).Disabled(a.taskWriteBlocked() || a.tasks.evidenceUploading).Clicked() {
					a.pickEvidenceFile(t)
				}
				muted(c, "Gambar, PDF, teks, dokumen Office atau zip · maks. 20 MB per berkas.").FontSize(11)
			})
		}
		// What the other tab holds goes too: either, or both.
		var parts []string
		if strings.TrimSpace(a.tasks.evidenceURL) != "" && problem == "" {
			parts = append(parts, "1 tautan")
		}
		if n := len(a.tasks.evidenceFiles); n > 0 {
			parts = append(parts, fmt.Sprintf("%d berkas", n))
		}
		if len(parts) > 0 {
			// Not "Diserahkan" before it is (audit F57).
			muted(c, strings.Join(parts, " · ")+" siap diserahkan").FontSize(12)
		}
		taskLongInput(c, "evidence-note", "Catatan hasil", &a.tasks.evidenceNote)
		if a.tasks.evidenceErr != "" {
			ui.Text(c, a.tasks.evidenceErr).FontSize(12).TextColor(th.Danger)
		}
		empty := strings.TrimSpace(a.tasks.evidenceURL) == "" && strings.TrimSpace(a.tasks.evidenceNote) == "" && len(a.tasks.evidenceFiles) == 0
		ui.Row(c).Gap(8).Children(func() {
			if primarySpaceButton(c, "Serahkan hasil", "send").Disabled(a.taskWriteBlocked() || a.tasks.evidenceUploading || problem != "" || empty).Clicked() {
				req := api.TaskEvidenceRequest{URL: strings.TrimSpace(a.tasks.evidenceURL), Note: a.tasks.evidenceNote, ExpectedVersion: t.Version}
				for _, f := range a.tasks.evidenceFiles {
					req.AttachmentIDs = append(req.AttachmentIDs, f.ID)
				}
				a.tasks.evidenceErr = ""
				a.mutateTaskOr("Penyerahan hasil", func(s TasksAPI) error { _, err := s.SubmitTaskEvidence(context.Background(), t.ID, req); return err }, func() {
					a.tasks.evidenceURL, a.tasks.evidenceNote, a.tasks.evidenceOpen = "", "", false
					a.tasks.evidenceFiles, a.tasks.evidenceMode = nil, 0
				}, func(msg string) { a.tasks.evidenceErr = msg })
			}
			if spaceButton(c, "Batal", "", false).Clicked() {
				for _, f := range slices.Clone(a.tasks.evidenceFiles) {
					a.dropEvidenceFile(t, f)
				}
				a.tasks.evidenceOpen, a.tasks.evidenceErr, a.tasks.evidenceMode = false, "", 0
			}
		})
	})
}

func taskChecklistKey(item id.ID) string { return "task-checklist:" + item.String() }

// deleteTaskChecklistWithUndo hides a checklist item at once and deletes it
// when its "Urungkan" toast is over (design 9 of the audit's canvas).
func (a *App) deleteTaskChecklistWithUndo(cl checklistAPI, t api.Task, item api.TaskChecklistItem) {
	tid, iid := t.ID, item.ID
	a.deleteWithUndo(taskChecklistKey(iid), "Butir checklist dihapus", item.Body, pendingDelete{
		what:   "Butir checklist",
		commit: func(ctx context.Context) error { return cl.DeleteTaskChecklist(ctx, tid, iid) },
		done: func() {
			a.tasks.notificationsLoaded = false
			a.loadTasks()
		},
	})
}

// boardChips is the board's toolbar on a phone: filters as chips in a row
// that scrolls sideways (canvas 32706e367026, B with A's chips).
func (a *App) boardChips(c *ui.Context) {
	t := c.Theme()
	late := 0
	now := time.Now()
	for _, task := range a.tasks.items {
		if task.Progress != api.TaskCancelled && taskLate(task, now) {
			late++
		}
	}
	text := strings.TrimSpace(a.tasks.filter) != "" || a.tasks.showCancelled
	ui.ScrollHorizontal(c.Key("board-chips")).FillWidth().Label("Filter board").ScrollbarInsets(0, 0, -(t.ScrollbarWidth + 8), 0).Children(func() {
		ui.Row(c).Gap(6).Padding(0, 0, 2, 0).Children(func() {
			if filterChip(c, "Semua", "", !a.tasks.mineOnly && !a.tasks.lateOnly && !text).Clicked() {
				a.tasks.mineOnly, a.tasks.lateOnly, a.tasks.filter, a.tasks.showCancelled = false, false, "", false
				a.projectTasks()
			}
			if filterChip(c, "Punyaku", "", a.tasks.mineOnly).Clicked() {
				a.tasks.mineOnly = !a.tasks.mineOnly
				a.projectTasks()
			}
			label := "Lewat tenggat"
			if late > 0 {
				label = fmt.Sprintf("Lewat tenggat · %d", late)
			}
			if filterChip(c, label, "", a.tasks.lateOnly).Clicked() {
				a.tasks.lateOnly = !a.tasks.lateOnly
				a.projectTasks()
			}
			f := filterChip(c, "Filter", "filter", text)
			if f.Clicked() {
				a.tasks.filterOpen = !a.tasks.filterOpen
			}
			popover(c, f, &a.tasks.filterOpen, 280, func() {
				ui.Text(c, "Filter board").Bold()
				in := ui.TextInput(c.Key("task-filter"), &a.tasks.filter).Label("Filter tugas").Placeholder("Judul, label, atau PJ…").FillWidth()
				if in.Changed() {
					a.projectTasks()
				}
				if spaceButton(c.Key("show-cancelled"), "Tampilkan yang dibatalkan", "archive", a.tasks.showCancelled).FillWidth().Clicked() {
					a.tasks.showCancelled = !a.tasks.showCancelled
					a.projectTasks()
				}
				if spaceButton(c.Key("filter-reload"), "Muat ulang tugas", "refresh", false).FillWidth().Disabled(a.tasks.loading || a.tasks.busy).Clicked() {
					a.loadTasks()
				}
			})
		})
	})
}

// filterChip is a pill that filters a list, lit while on: 36 DIPs, a
// finger's height with the row's padding.
func filterChip(c *ui.Context, label, icon string, on bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("chip-"+label)).Label(label).Row().Gap(6).AlignItems(ui.Center).Height(36).Padding(0, 14).Radius(18).Shrink(0).Border(1, t.Border).TextColor(t.TextMuted).Transition(motionState)
	switch {
	case on:
		b.Background(accentSoft(t)).BorderColor(t.Accent).TextColor(t.Text)
	case b.Pressed():
		b.Background(t.SurfacePressed)
	}
	b.FocusRing(b.FocusVisible()).Children(func() {
		if icon != "" {
			ui.Icon(c, spaceIcon(icon)).Size(14, 14)
		}
		ui.Text(c, label).FontSize(13).MaxLines(1)
	})
	return b
}
