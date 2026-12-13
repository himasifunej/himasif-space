package appui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/emergency/sheet"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/workspaceui"
)

// Detail tugas, "satu sheet kanan" (canvas 53ef1346e34e, design 2, the
// owner's choice for 1.0.3): one task detail for every way in, the Board
// tugas, Untukku, Jobdesk saya, card links and the bell. Beside the page
// on a desktop or tablet, the page staying in view on the left; the whole
// screen on a phone, its close button leading back. One set of names
// (Hasil yang diminta, Bukti pengerjaan, Checklist, Komentar dan
// aktivitas, PJ, Tenggat, Label) and one status stepper with the four
// statuses for PJ and kadiv alike: after "Serahkan hasil" the PJ reads
// "Menunggu tinjauan kadiv", never "Selesai" (audit F03, F04, F58).

// taskSheetWidth is the sheet's width beside the page.
const taskSheetWidth = 520

// taskSheetSteps are the stepper's statuses, in their order.
var taskSheetSteps = [...]string{"Belum mulai", "Dikerjakan", "Perlu tinjauan", "Selesai"}

// sheetTask is the task whose sheet is open: Untukku's and Jobdesk's
// /untukku/tugas route, or the card picked on a board.
func (a *App) sheetTask() (id.ID, bool) {
	if a.router.Path() == PathUntukTask {
		return a.untuk.task, true
	}
	if a.taskBoardVisible() && a.workspace != nil && a.workspace.SelectedID() != id.Nil {
		return a.workspace.SelectedID(), true
	}
	return id.Nil, false
}

// taskFormsVisible: the task forms (Ubah tugas, Teruskan) may open over
// the page, the board's or the sheet's.
func (a *App) taskFormsVisible() bool {
	return a.taskBoardVisible() || a.router.Path() == PathUntukTask
}

// closeTaskSheet closes the sheet: back to where it was opened from.
func (a *App) closeTaskSheet() {
	a.tasks.moreOpen, a.tasks.labelOpen, a.tasks.pjOpen = false, false, false
	if a.router.Path() == PathUntukTask {
		a.navigate(firstNonEmpty(a.untuk.from, PathUntukku))
		return
	}
	if a.workspace != nil {
		a.workspace.Close()
	}
}

// sheetContext names where the sheet was opened: "Board tugas",
// "Untukku", "Jobdesk saya".
func (a *App) sheetContext() string {
	if a.router.Path() != PathUntukTask {
		return "Board tugas"
	}
	if a.untuk.from == PathJobdesk {
		return "Jobdesk saya"
	}
	return "Untukku"
}

// taskSheetPanel draws the sheet: beside the page, or the whole width
// given on a phone.
func (a *App) taskSheetPanel(c *ui.Context, tid id.ID) {
	th := c.Theme()
	w, _ := viewSize(c)
	phone := isMobile(c)
	panel := ui.Column(c.Key("task-sheet-panel")).Label("Sheet detail tugas").FillHeight().Shrink(0).MinWidth(0).Background(th.Surface)
	if phone {
		panel.Width(w)
	} else {
		panel.Width(max(float32(360), min(float32(taskSheetWidth), w-380))).BorderWidth(0, 0, 0, 1).BorderColor(th.Border).
			Transition(ui.ElementTransition{Duration: 220 * time.Millisecond, Size: true, Position: true, Enter: &ui.Motion{X: 24, Opacity: 0}, Exit: &ui.Motion{X: 24, Opacity: 0}})
	}
	a.chrome.sheetShown = true
	a.ensureSheetTasks()
	t := a.taskByID(tid)
	if t != nil {
		a.inspectTask(*t)
	}
	panel.Children(func() {
		a.taskSheetHead(c, t, phone)
		if t == nil {
			ui.Column(c.Key("sheet-missing")).FillWidth().Padding(24).Gap(8).Children(func() {
				if a.tasks.loading || !a.tasks.loaded {
					muted(c, "Memuat tugas…")
				} else {
					pageNotice(c, "lock", "Tugas tidak tersedia", "Tugas ini tidak lagi ada di daftarmu, atau kamu tidak lagi dapat membukanya.")
				}
			})
			return
		}
		task := *t
		pad := phoneSize(phone, 16, 24)
		ui.Scroll(c.Key("sheet-body-" + tid.String())).Grow(1).MinHeight(0).FillWidth().Label("Isi tugas").Children(func() {
			ui.Column(c).FillWidth().MinWidth(0).Padding(18, pad, 28, pad).Gap(22).Children(func() {
				a.taskSheetBody(c, task)
			})
		})
		if task.Permissions.Comment {
			ui.Column(c.Key("sheet-foot")).FillWidth().MinWidth(0).Padding(12, pad, 14, pad).Gap(6).BorderWidth(1, 0, 0, 0).BorderColor(th.Border).Background(th.Surface).Children(func() {
				// A phone's box is narrow: the short placeholder is not cut.
				placeholder := "Tulis komentar… ketik @ untuk menandai"
				if phone {
					placeholder = "Tulis komentar…"
				}
				a.commentComposer(c, task, placeholder)
			})
		}
	})
	if !a.tasks.labelOpen && !a.tasks.pjOpen && !a.tasks.moreOpen && !a.tasks.cancelOpen && a.tasks.draft == nil && a.tasks.forward == nil && panel.Shortcut(0, ui.KeyEscape) {
		a.closeTaskSheet()
	}
	// The toasts a save leaves, here too where no board shows them.
	if a.tasks.errToast != "" {
		a.toastError(a.tasks.errToast)
		a.tasks.errToast = ""
	}
	if a.router.Path() == PathUntukTask {
		a.cancelTaskDialog(c)
	}
}

// ensureSheetTasks reads the tasks the route's sheet shows: the user's own.
func (a *App) ensureSheetTasks() {
	if a.router.Path() == PathUntukTask {
		a.ensureTasks(true)
	}
}

// taskSheetHead is the sheet's top line: close, number, Space and where
// it was opened, then the task's menu.
func (a *App) taskSheetHead(c *ui.Context, t *api.Task, phone bool) {
	th := c.Theme()
	ui.Row(c.Key("sheet-head")).FillWidth().MinWidth(0).Height(56).Shrink(0).Padding(0, phoneSize(phone, 8, 16), 0, phoneSize(phone, 8, 24)).Gap(10).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(th.Border).Children(func() {
		closeBtn := func() {
			b := spaceIconButton(c.Key("sheet-close"), "Tutup detail tugas", "close")
			if phone {
				b.Size(44, 44)
			}
			if b.Clicked() {
				a.closeTaskSheet()
			}
		}
		if phone {
			closeBtn()
		}
		crumb := a.sheetContext()
		if t != nil {
			if s := a.taskSpaceNames(*t); s != "" {
				crumb = s + " · " + crumb
			}
			ui.Text(c, a.taskCode(*t)).Font(FontMono).FontSize(12).TextColor(th.TextMuted).Shrink(0).Tooltip("Nomor tugas di Space ini")
		}
		ui.Text(c, crumb).FontSize(12).TextColor(th.TextMuted).MaxLines(1).MinWidth(0).Grow(1)
		if t != nil {
			a.taskSheetMenu(c, *t, phone)
		}
		if !phone {
			closeBtn()
		}
	})
}

// taskSheetMenu is ⋯: what is done less often, as the canvas's menu.
func (a *App) taskSheetMenu(c *ui.Context, t api.Task, phone bool) {
	th := c.Theme()
	onBoard := a.router.Path() != PathUntukTask
	_, hasReminders := a.reminderService()
	remindMe := hasReminders && !a.isAdmin() && (t.DeadlineAt != nil || t.DeadlineDate != nil) && !taskLate(t, c.Now()) && t.Progress != api.TaskDone && t.Progress != api.TaskCancelled
	forward := t.Permissions.Forward && !a.offlineMode()
	if !t.Permissions.Manage && !remindMe && !forward && onBoard {
		return
	}
	more := spaceIconButton(c.Key("detail-more"), "Menu tugas", "more")
	if phone {
		more.Size(44, 44)
	}
	if more.Clicked() {
		a.tasks.moreOpen = !a.tasks.moreOpen
	}
	popover(c, more, &a.tasks.moreOpen, 250, func() {
		item := func(key, label, icon string) ui.Element {
			return spaceButton(c.Key(key), label, icon, false).FillWidth()
		}
		if t.Permissions.Manage {
			if item("m-edit", "Ubah tugas / delegasi", "edit").Disabled(a.taskWriteBlocked()).Clicked() {
				a.tasks.moreOpen = false
				a.editTask(t)
			}
			if onBoard && item("m-dup", "Duplikat", "plus").Disabled(a.taskWriteBlocked()).Clicked() {
				a.tasks.moreOpen = false
				a.taskAction(t.ID, "duplicate")
			}
		}
		if forward && item("m-forward", "Teruskan ke periode baru", "arrow").Tooltip("Buat tugas lanjutan dengan PJ baru di periode berikutnya").Clicked() {
			a.tasks.moreOpen = false
			a.beginForward(t)
		}
		if remindMe && item("m-remind-me", "Ingatkan aku sebelum tenggat", "bell").Disabled(a.reminderCreateBlocked()).Clicked() {
			a.tasks.moreOpen = false
			a.remindBeforeDeadline(t)
		}
		if !onBoard && item("m-board", "Buka di Board tugas", "grid").Clicked() {
			a.tasks.moreOpen = false
			a.OpenNotification(api.Delivery{SourceKind: "task", SourceID: t.ID})
		}
		if t.Permissions.Manage && t.Progress != api.TaskCancelled && item("m-cancel", "Batalkan tugas", "archive").TextColor(th.Danger).Disabled(a.taskWriteBlocked()).Clicked() {
			a.tasks.moreOpen = false
			a.taskAction(t.ID, "cancel")
		}
	})
}

// taskSheetBody is the task, top to bottom.
func (a *App) taskSheetBody(c *ui.Context, t api.Task) {
	ui.Column(c.Key("sheet-title")).FillWidth().Gap(14).Children(func() {
		ui.Text(c, t.Title).FontSize(22).Bold()
		a.taskStepper(c, t)
	})
	if t.LocalPending {
		muted(c, "Tersimpan di perangkat — belum tersinkron. Isi resmi server belum berubah.").FontSize(12)
	}
	if a.sheetLocked(t.ID) {
		line := "Mode darurat: progres tugas ini diatur dari sheet darurat. Ubah di sheet."
		if r, ok := a.sheetFromSheet(t.ID); ok {
			line = "Mode darurat: progres " + strings.ToLower(progressLabel(r.Progress)) + " dari sheet (" + sheet.Lag(a.sheet.sess.Follow.Clock, time.Now()) + "). Ubah di sheet; server berubah setelah rekonsiliasi."
		}
		muted(c, line).FontSize(12)
	}
	a.taskStateBox(c, t)
	a.taskForwardLinks(c, t)
	a.taskSheetActions(c, t)
	a.taskSheetFields(c, t)
	a.taskSheetText(c, t)
	a.taskProofView(c, t)
	a.taskChecklistView(c, t)
	a.taskFilesView(c, t)
	a.taskHelpView(c, t)
	if t.Permissions.Manage && a.notificationClient() != nil {
		ui.Column(c.Key("reminder")).FillWidth().Gap(8).Padding(10, 12).Radius(8).Border(1, c.Theme().Border).Children(func() {
			ui.Collapsible(c, "Pengaturan pengingat tugas ini", &a.tasks.reminderOpen, func() {
				ui.Column(c).FillWidth().Gap(8).Padding(8, 0, 0, 0).Children(func() { a.taskNotificationControls(c, t) })
			})
		})
	}
	a.taskActivityView(c, t)
}

// taskStep is the stepper's place of a task: 0 Belum mulai … 3 Selesai.
func taskStep(t api.Task) int {
	switch {
	case t.Progress == api.TaskDone:
		return 3
	case t.Progress == api.TaskSubmitted:
		return 2
	case t.Progress == api.TaskDoing:
		return 1
	}
	return 0
}

// waitsForReview: the latest submission waits for a review the viewer
// cannot give (the PJ, or a reviewer who handed it in themselves).
func (a *App) waitsForReview(t api.Task) bool {
	if t.Progress != api.TaskSubmitted && t.MatchStatus != api.MatchPending {
		return false
	}
	return !a.canReviewNow(t)
}

// canReviewNow: the viewer may review the latest, pending submission.
func (a *App) canReviewNow(t api.Task) bool {
	if !t.Permissions.Review || len(t.Evidence) == 0 || t.Progress == api.TaskCancelled {
		return false
	}
	e := t.Evidence[len(t.Evidence)-1]
	return e.MatchStatus == api.MatchPending && !a.selfReviewBlocked(t, e)
}

// taskStepper is the four statuses with their bars. The PJ moves the
// first two; "Perlu tinjauan" opens "Serahkan hasil"; "Selesai" comes from
// the review. While a submission waits, its PJ only reads it.
func (a *App) taskStepper(c *ui.Context, t api.Task) {
	th := c.Theme()
	if t.Progress == api.TaskCancelled {
		return
	}
	at := taskStep(t)
	can := (t.Permissions.Progress || t.Permissions.Manage) && t.Progress != api.TaskDone && !a.waitsForReview(t) && !a.taskWriteBlocked() && !a.sheetLocked(t.ID) && !a.tasks.busy
	ui.Row(c.Key("stepper")).FillWidth().Gap(6).Label("Status: " + taskSheetSteps[at]).Children(func() {
		for i, name := range taskSheetSteps {
			b := ui.ButtonBase(c.Key(i)).Label("Status "+name).Column().Grow(1).Basis(0).MinWidth(0).Gap(8).Padding(0, 0, 4, 0).Radius(4).Disabled(!can || i == at || i == 3)
			bar := th.Border
			switch {
			case i < at:
				bar = spaceMix(th.Success, th.Surface, .35)
			case i == at && i == 3:
				bar = th.Success
			case i == at:
				bar = th.Warning
				if i < 2 {
					bar = th.Accent
				}
			}
			if b.Hovered() && can && i != at {
				b.Background(th.SurfaceHover)
			}
			b.FocusRing(b.FocusVisible()).Children(func() {
				ui.Box(c).FillWidth().Height(4).Radius(2).Background(bar)
				ui.Row(c).Gap(4).AlignItems(ui.Start).MinWidth(0).Children(func() {
					if i < at || i == at && i == 3 {
						ui.Icon(c, spaceIcon("check")).Size(13, 13).TextColor(th.TextMuted).Shrink(0)
					}
					label := ui.Text(c, name).FontSize(12).MinWidth(0)
					switch {
					case i == at:
						label.FontWeight(600)
					case i > at:
						label.TextColor(faint(th))
					default:
						label.TextColor(th.TextMuted)
					}
				})
			})
			if b.Clicked() {
				a.stepTask(t, i)
			}
		}
	})
}

// stepTask moves a task by the stepper.
func (a *App) stepTask(t api.Task, step int) {
	switch step {
	case 0, 1:
		lane := []workspaceui.Lane{workspaceui.Todo, workspaceui.Doing}[step]
		old, tid := taskLane(t), t.ID
		a.moveTask(workspaceui.MoveRequest{TaskID: tid, Destination: lane})
		a.toast("Status: "+taskSheetSteps[step], func() {
			a.moveTask(workspaceui.MoveRequest{TaskID: tid, Destination: old})
		})
	case 2:
		a.tasks.evidenceOpen = true
		a.toast("Serahkan hasil di Bukti pengerjaan; kadiv lalu meninjaunya", nil)
	}
}

// taskStateBox says where the task stands and what comes next: waiting
// for the kadiv, the kadiv's review, a correction asked, done, cancelled.
func (a *App) taskStateBox(c *ui.Context, t api.Task) {
	th := c.Theme()
	box := func(key, icon, title string, tone ui.Color, body func()) {
		ui.Row(c.Key(key)).FillWidth().MinWidth(0).Gap(12).Padding(14, 16).Radius(10).Background(spaceMix(th.Surface, tone, .06)).Border(1, spaceMix(tone, th.Border, .55)).AlignItems(ui.Start).Children(func() {
			ui.Icon(c, spaceIcon(icon)).Size(18, 18).TextColor(tone).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, title).FontSize(14).Bold()
				body()
			})
		})
	}
	var latest *api.TaskEvidence
	if n := len(t.Evidence); n > 0 {
		latest = &t.Evidence[n-1]
	}
	switch {
	case t.Progress == api.TaskCancelled:
		box("state-cancelled", "archive", "Tugas ini dibatalkan", th.TextMuted, func() {
			a.taskReopenView(c, t)
		})
	case t.Progress == api.TaskDone:
		box("state-done", "check", "Selesai", th.Success, func() {
			if latest != nil && latest.ReviewedBy != nil && latest.ReviewedAt != nil {
				muted(c, "Diterima "+latest.ReviewedBy.DisplayName+" · "+taskTimestamp(*latest.ReviewedAt, t.TimeZone)).FontSize(12)
			}
			a.taskReopenView(c, t)
		})
	case a.canReviewNow(t):
		box("state-review", "clock", "Perlu tinjauanmu", th.Warning, func() {
			muted(c, "Diserahkan "+latest.SubmittedBy.DisplayName+" · "+taskTimestamp(latest.SubmittedAt, t.TimeZone)+". Cocokkan bukti dengan Hasil yang diminta.").FontSize(12)
			if t.Permissions.ReviewSide != "" {
				muted(c, "ACC bersama Medhum: kamu meninjau sebagai "+medhumSide(t.Permissions.ReviewSide)+". Satu ACC cukup; PJ desain tidak meng-ACC karyanya sendiri.").FontSize(11)
			}
			a.taskEvidenceReview(c, t, *latest)
		})
	case a.waitsForReview(t):
		box("state-wait", "clock", "Menunggu tinjauan kadiv", th.Warning, func() {
			line := "Hasil sudah diserahkan."
			if latest != nil {
				line = "Diserahkan " + taskTimestamp(latest.SubmittedAt, t.TimeZone) + "."
			}
			if t.Assignee.ID == a.user.ID || latest != nil && latest.SubmittedBy.ID == a.user.ID {
				line += " Kamu dapat notifikasi saat diterima atau dikembalikan."
			}
			muted(c, line).FontSize(12)
			if latest != nil && t.Permissions.Review && a.selfReviewBlocked(t, *latest) {
				muted(c, a.reviewWaitText(t)).FontSize(12)
			}
			a.taskWithdrawView(c, t)
		})
	case latest != nil && latest.MatchStatus == api.MatchRejected:
		box("state-fix", "refresh", "Perlu perbaikan", th.Danger, func() {
			who := "Kadiv"
			if latest.ReviewedBy != nil {
				who = latest.ReviewedBy.DisplayName
			}
			muted(c, who+" mengembalikan hasil: "+firstNonEmpty(latest.ReviewReason, "bukti belum cocok")+". Perbaiki, lalu serahkan hasil lagi.").FontSize(12)
		})
	}
}

// taskCanSubmit: the viewer may hand in a result now.
func (a *App) taskCanSubmit(t api.Task) bool {
	return (t.Permissions.Progress || t.Permissions.Manage) && t.Progress != api.TaskCancelled && t.Progress != api.TaskDone && t.MatchStatus != api.MatchPending && !a.offlineMode()
}

// taskSheetActions is the one row of actions for the viewer's role: the
// PJ hands in, the kadiv reminds; the rest is in ⋯.
func (a *App) taskSheetActions(c *ui.Context, t api.Task) {
	submit := a.taskCanSubmit(t) && !a.tasks.evidenceOpen
	remind := a.taskRemindable(t)
	help := t.Permissions.Help && t.Progress != api.TaskCancelled && t.Progress != api.TaskDone
	if !submit && !remind && !help {
		return
	}
	ui.Row(c.Key("actions")).FillWidth().Wrap().Gap(8).Disabled(a.taskWriteBlocked()).Children(func() {
		if submit {
			label := "Serahkan hasil"
			if n := len(t.Evidence); n > 0 && t.Evidence[n-1].MatchStatus == api.MatchRejected {
				label = "Serahkan hasil lagi"
			}
			if outlineButton(c.Key("act-submit"), label, "submit", true).Clicked() {
				a.tasks.evidenceOpen = true
			}
		}
		if remind {
			label, ready := a.pingRemindLabel(t.ID, firstName(t.Assignee.DisplayName), c.Now())
			b := outlineButton(c.Key("act-ping"), label, "ping", false).Tooltip("Kirim ping tentang tugas ini ke " + t.Assignee.DisplayName).Disabled(!ready || a.conn != connOnline)
			if !ready {
				c.After(pingRemindGap)
			}
			if b.Clicked() {
				a.remindTask(t)
			}
		}
		if help && outlineButton(c.Key("act-help"), "Ajukan bantuan", "help", false).Clicked() {
			a.tasks.helpOpen = !a.tasks.helpOpen
		}
	})
}

// taskSheetFields is PJ · Tenggat · Label; a kadiv changes PJ and Label
// where they stand. Under them, who gave it, who else is on it, and when.
func (a *App) taskSheetFields(c *ui.Context, t api.Task) {
	th := c.Theme()
	cell := func(key, label string, body func()) {
		ui.Column(c.Key(key)).Grow(1).Basis(0).MinWidth(130).Gap(6).Children(func() {
			ui.Text(c, label).FontSize(12).TextColor(th.TextMuted)
			body()
		})
	}
	editable := t.Permissions.Manage && !a.offlineMode()
	ui.Column(c.Key("fields")).FillWidth().Gap(10).Children(func() {
		ui.Row(c).FillWidth().Wrap().Gap(18).Children(func() {
			cell("pj", "PJ", func() {
				person := func() {
					if t.Assignee.DisplayName == "" {
						muted(c, "Belum ada PJ").FontSize(13)
						return
					}
					avatar(c, t.Assignee.DisplayName, 24)
					ui.Text(c, t.Assignee.DisplayName).FontSize(13).MaxLines(1).MinWidth(0)
				}
				if !editable {
					ui.Row(c).Gap(8).AlignItems(ui.Center).MinWidth(0).Children(person)
					return
				}
				b := ui.ButtonBase(c.Key("act-pj")).Label("Ganti PJ").Tooltip("Ganti PJ utama").Row().Gap(8).AlignItems(ui.Center).MinHeight(32).Padding(2, 0).Radius(7).MinWidth(0)
				if b.Hovered() {
					b.Background(th.SurfaceHover)
				}
				b.FocusRing(b.FocusVisible()).Children(person)
				if b.Clicked() {
					a.tasks.pjReason = ""
					a.tasks.pjOpen = !a.tasks.pjOpen
					a.loadTaskMembers(t.OwnerDivisionID)
				}
				a.taskPJPopover(c, b, t)
			})
			cell("due", "Tenggat", func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, jobdeskDueOr(t)).Font(FontMono).FontSize(13)
					if taskLate(t, c.Now()) {
						ui.Text(c, "Lewat").FontSize(11).Bold().Padding(2, 8).Radius(5).Background(th.Danger).TextColor(ui.Hex("#ffffff"))
					}
				})
			})
			cell("label", "Label", func() {
				chips := func() {
					labels := taskLabels(t.Category)
					if len(labels) == 0 {
						muted(c, "Belum ada").FontSize(13)
					}
					for i, l := range labels {
						labelChip(c, i, l)
					}
				}
				if !editable {
					ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(chips)
					return
				}
				b := ui.ButtonBase(c.Key("act-label")).Label("Ubah label").Row().Gap(6).Wrap().AlignItems(ui.Center).MinHeight(32).Padding(2, 0).Radius(7).MinWidth(0)
				if b.Hovered() {
					b.Background(th.SurfaceHover)
				}
				b.FocusRing(b.FocusVisible()).Children(chips)
				if b.Clicked() {
					a.tasks.labelDraft = t.Category
					a.tasks.labelOpen = !a.tasks.labelOpen
				}
				a.taskLabelPopover(c, b, t)
			})
		})
		var facts []string
		if t.CreatedBy.DisplayName != "" {
			facts = append(facts, "Dari "+t.CreatedBy.DisplayName)
		}
		if len(t.Participants) > 0 {
			names := make([]string, 0, len(t.Participants))
			for _, p := range t.Participants {
				names = append(names, p.DisplayName)
			}
			facts = append(facts, "Delegasi tambahan: "+strings.Join(names, ", "))
		}
		if t.PlannedStartDate != nil || t.PlannedStartAt != nil {
			facts = append(facts, "Mulai "+taskDate(t.PlannedStartDate, t.PlannedStartAt, t.TimeZone))
		}
		if t.PostingDate != nil || t.PostingAt != nil {
			facts = append(facts, "Posting "+taskDate(t.PostingDate, t.PostingAt, t.TimeZone))
		}
		if len(facts) > 0 {
			muted(c, strings.Join(facts, " · ")).FontSize(12)
		}
	})
}

// jobdeskDueOr is the deadline as the lists write it, or "Tanpa tenggat".
func jobdeskDueOr(t api.Task) string {
	if t.DeadlineAt == nil && t.DeadlineDate == nil {
		return "Tanpa tenggat"
	}
	return jobdeskDue(t)
}

// sheetHeading is a section's heading with its count: "Bukti pengerjaan 2".
func sheetHeading(c *ui.Context, title string, count int) {
	th := c.Theme()
	ui.Row(c.Key("h-" + title)).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(14).Bold()
		if count > 0 {
			ui.Text(c, fmt.Sprint(count)).Font(FontMono).FontSize(12).TextColor(th.TextMuted)
		}
	})
}

// taskSheetText is Hasil yang diminta and the description; a kadiv edits
// the description here.
func (a *App) taskSheetText(c *ui.Context, t api.Task) {
	ui.Column(c.Key("output")).FillWidth().Gap(8).Children(func() {
		sheetHeading(c, "Hasil yang diminta", 0)
		if out := strings.TrimSpace(t.ExpectedOutput); out != "" {
			ui.Text(c, out).FontSize(13)
		} else {
			muted(c, "Belum diisi.").FontSize(13)
		}
	})
	edit := t.Permissions.Manage && !a.offlineMode()
	if strings.TrimSpace(t.Description) == "" && !edit {
		return
	}
	ui.Column(c.Key("description")).FillWidth().Gap(8).Children(func() {
		sheetHeading(c, "Deskripsi", 0)
		if !edit {
			ui.Text(c, t.Description).FontSize(13)
			return
		}
		ui.TextArea(c.Key("task-desc"), &a.tasks.descDraft).Label("Deskripsi tugas").Placeholder("Tambahkan deskripsi…").FillWidth().Height(90)
		if a.tasks.descDraft != t.Description {
			ui.Row(c).Gap(8).Children(func() {
				if primarySpaceButton(c, "Simpan deskripsi", "check").Disabled(a.taskWriteBlocked()).Clicked() {
					desc := a.tasks.descDraft
					a.quickUpdateTask(t, "Deskripsi", func(r *api.TaskWriteRequest) { r.Description = desc }, nil)
				}
				if spaceButton(c, "Batal", "", false).Clicked() {
					a.tasks.descDraft = t.Description
				}
			})
		}
	})
}

// taskProofView is Bukti pengerjaan: each submission with its review,
// then the form while "Serahkan hasil" is open.
func (a *App) taskProofView(c *ui.Context, t api.Task) {
	th := c.Theme()
	ui.Column(c.Key("evidence")).FillWidth().Gap(10).Children(func() {
		sheetHeading(c, "Bukti pengerjaan", len(t.Evidence))
		if len(t.Evidence) == 0 && !a.tasks.evidenceOpen {
			line := "Belum ada bukti."
			if a.taskCanSubmit(t) {
				line = "Belum ada bukti. Kirim tautan atau berkas lewat “Serahkan hasil”."
			}
			muted(c, line).FontSize(13)
		}
		for _, e := range t.Evidence {
			ui.Row(c.Key(e.ID)).FillWidth().MinWidth(0).Gap(12).Padding(12, 14).Radius(10).Border(1, th.Border).AlignItems(ui.Start).Children(func() {
				icon := "chat"
				switch {
				case e.URL != "":
					icon = "link"
				case len(e.Files) > 0:
					icon = "note"
				}
				ui.Icon(c, spaceIcon(icon)).Size(18, 18).TextColor(th.TextMuted).Shrink(0)
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					if e.URL != "" {
						ui.Link(c, e.URL, e.URL).Font(FontMono).FontSize(13).TextColor(th.Text).MaxLines(1)
					}
					if e.Note != "" {
						ui.Text(c, e.Note).FontSize(13)
					}
					for _, f := range e.Files {
						a.evidenceFileRow(c, t, f, nil)
					}
					status := ui.Text(c, matchLabel(e.MatchStatus)+" · "+e.SubmittedBy.DisplayName+" · "+taskTimestamp(e.SubmittedAt, t.TimeZone)).FontSize(12).TextColor(th.TextMuted)
					switch e.MatchStatus {
					case api.MatchVerified:
						status.TextColor(th.Success)
					case api.MatchRejected:
						status.TextColor(th.Danger)
					}
					if e.ReviewSide != "" && e.ReviewedBy != nil && e.ReviewedAt != nil {
						verb := "ACC oleh "
						if e.MatchStatus == api.MatchRejected {
							verb = "Perbaikan diminta "
						}
						muted(c, verb+e.ReviewedBy.DisplayName+" · "+medhumSide(e.ReviewSide)+" · "+taskTimestamp(*e.ReviewedAt, t.TimeZone)).FontSize(11)
					}
					if e.ReviewReason != "" {
						muted(c, "Alasan: "+e.ReviewReason).FontSize(11)
					}
				})
			})
		}
		if a.taskCanSubmit(t) && a.tasks.evidenceOpen {
			a.taskEvidenceForm(c, t)
		}
	})
}

// taskActivityView is "Komentar dan aktivitas", newest first; the box to
// write one stays at the sheet's foot.
func (a *App) taskActivityView(c *ui.Context, t api.Task) {
	th := c.Theme()
	items := a.taskActivity(t)
	ui.Column(c.Key("activity")).FillWidth().Gap(12).Children(func() {
		sheetHeading(c, "Komentar dan aktivitas", len(items))
		if len(items) == 0 {
			muted(c, "Belum ada komentar.").FontSize(13)
		}
		for _, item := range items {
			ui.Row(c.Key(item.key)).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
				avatar(c, item.who, 24)
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Row(c).Gap(6).Wrap().AlignItems(ui.End).Children(func() {
						ui.Text(c, item.who).FontSize(13).Bold()
						if !item.comment {
							ui.Text(c, item.text).FontSize(13).TextColor(th.TextMuted)
						}
					})
					if item.comment {
						ui.Column(c).FillWidth().Padding(8, 10).Radius(8).Background(th.Background).Border(1, th.Border).Children(func() { commentBody(c, item.cm) })
						if len(item.cm.Mentions) > 0 {
							names := make([]string, len(item.cm.Mentions))
							for i, m := range item.cm.Mentions {
								names[i] = m.DisplayName
							}
							ui.Text(c, "Ace memberi tahu "+strings.Join(names, ", ")).FontSize(11).TextColor(faint(th))
						}
					}
					if item.note != "" {
						muted(c, item.note).FontSize(12)
					}
					ui.Text(c, taskTimestamp(item.at, t.TimeZone)).Font(FontMono).FontSize(11).TextColor(faint(th))
				})
			})
		}
		if !a.tasks.historyLoaded {
			if spaceButton(c.Key("history"), "Muat riwayat lengkap", "refresh", false).Disabled(a.tasks.historyBusy).Clicked() {
				a.loadTaskHistory(t.ID)
			}
		}
		if a.tasks.historyErr != "" {
			ui.Text(c, a.tasks.historyErr).FontSize(12).TextColor(th.Danger)
		}
	})
}
