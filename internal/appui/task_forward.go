package appui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// "Teruskan ke periode baru" (PRD PER-06): a manager of a newer period
// forwards an unfinished task of an older one to a Space they manage
// there, with a new PJ and, if wanted, a new Deadline. The server decides
// who may (TaskPermissions.Forward) and checks everything again; the old
// task keeps its PJ and shows where it went.

// taskForwardAPI is optional on TasksAPI so test doubles without it still
// satisfy it; the HTTP client implements it.
type taskForwardAPI interface {
	ForwardTask(context.Context, id.ID, api.TaskForwardRequest) (api.Task, error)
}

// taskForwardDraft is the forward sheet's state.
type taskForwardDraft struct {
	taskID                         id.ID
	title, code                    string
	owner                          id.ID // the task's division, preferred as target
	periodID, spaceID, assignee    id.ID
	deadline, deadlineTime, reason string
	// start is the draft as opened, to tell whether closing loses anything.
	start [3]string
	// spaces are the target period's division Spaces the caller manages
	// tasks in; members their divisions' members, by division.
	spaces       []api.Space
	spacesLoaded bool
	members      map[id.ID][]api.Member
	err          string
}

// forwardTargets are the periods newer than the task's that are not
// closed and the caller belongs to, oldest first.
func (a *App) forwardTargets(t api.Task) []api.Period {
	var from *api.Period
	for i := range a.periods {
		if a.periods[i].ID == t.PeriodID {
			from = &a.periods[i]
		}
	}
	var out []api.Period
	for _, p := range a.periods {
		if p.ID == t.PeriodID || p.Status == api.PeriodClosed || from != nil && !from.StartsOn.Before(p.StartsOn) {
			continue
		}
		out = append(out, p)
	}
	slices.SortFunc(out, func(x, y api.Period) int { return x.StartsOn.Compare(y.StartsOn) })
	// Prefer the periods the caller belongs to: the server lists Member.
	var mine []api.Period
	for _, p := range out {
		if p.Member {
			mine = append(mine, p)
		}
	}
	if len(mine) > 0 {
		return mine
	}
	return out
}

func (a *App) forwardPeriod(pid id.ID) *api.Period {
	for i := range a.periods {
		if a.periods[i].ID == pid {
			return &a.periods[i]
		}
	}
	return nil
}

// forwardRef is "#T4 (periode 2026/2027)".
func forwardRef(l *api.TaskForwardLink) string {
	if l.Number > 0 {
		return fmt.Sprintf("#T%d (periode %s)", l.Number, l.PeriodLabel)
	}
	return "periode " + l.PeriodLabel
}

// taskForwardLinks shows where a forwarded task went or came from.
func (a *App) taskForwardLinks(c *ui.Context, t api.Task) {
	if t.ForwardedTo == nil && t.ForwardedFrom == nil {
		return
	}
	ui.Column(c.Key("forward-links")).FillWidth().Gap(4).Children(func() {
		if f := t.ForwardedTo; f != nil {
			muted(c, "Diteruskan ke "+forwardRef(f)+". Tugas ini dibekukan, hanya baca: PJ dan progres di sini tetap seperti semula; lanjutkan, dan Reminder berjalan, di tugas lanjutannya.").FontSize(12)
		}
		if f := t.ForwardedFrom; f != nil {
			muted(c, "Diteruskan dari "+forwardRef(f)+".").FontSize(12)
		}
	})
}

// beginForward opens the forward sheet for t.
func (a *App) beginForward(t api.Task) {
	targets := a.forwardTargets(t)
	if len(targets) == 0 {
		a.tasks.errToast = "Belum ada periode baru yang bisa menerima tugas ini."
		return
	}
	a.chrome.datePickers = nil
	d := &taskForwardDraft{taskID: t.ID, title: t.Title, code: a.taskCode(t), owner: t.OwnerDivisionID, members: map[id.ID][]api.Member{}}
	d.deadline, d.deadlineTime = draftDate(t.DeadlineDate, t.DeadlineAt, t.TimeZone)
	d.start = [3]string{d.deadline, d.deadlineTime, ""}
	a.tasks.forward = d
	a.tasks.moreOpen = false
	a.forwardPickPeriod(targets[0].ID)
}

// forwardPickPeriod makes pid the target period and loads its Spaces.
func (a *App) forwardPickPeriod(pid id.ID) {
	d := a.tasks.forward
	if d == nil {
		return
	}
	d.periodID, d.spaceID, d.assignee = pid, id.Nil, id.Nil
	d.spaces, d.spacesLoaded, d.err = nil, false, ""
	service, ok := a.workspaceService()
	if !ok {
		d.err = "Layanan Space belum tersedia."
		return
	}
	gen := a.gen
	a.async(func() func() {
		spaces, err := service.Spaces(context.Background(), pid)
		return func() {
			if gen != a.gen || a.tasks.forward != d || d.periodID != pid {
				return
			}
			d.spacesLoaded = true
			if err != nil {
				d.err = a.failed(err)
				return
			}
			for _, s := range spaces {
				if s.Kind == api.SpaceDivision && !s.ReadOnly && len(s.Divisions) == 1 && slices.Contains(s.Capabilities, api.CapTasksManage) {
					d.spaces = append(d.spaces, s)
				}
			}
			if len(d.spaces) == 0 {
				d.err = "Kamu belum mengelola tugas di Space mana pun pada periode ini."
				return
			}
			pick := d.spaces[0]
			for _, s := range d.spaces {
				if s.Divisions[0].ID == d.owner {
					pick = s
				}
			}
			a.forwardPickSpace(pick)
		}
	})
}

// forwardPickSpace makes s the target Space and loads its members.
func (a *App) forwardPickSpace(s api.Space) {
	d := a.tasks.forward
	if d == nil || len(s.Divisions) == 0 {
		return
	}
	d.spaceID, d.assignee = s.ID, id.Nil
	did, pid := s.Divisions[0].ID, d.periodID
	if _, ok := d.members[did]; ok {
		return
	}
	service, ok := a.workspaceService()
	if !ok {
		return
	}
	gen := a.gen
	a.async(func() func() {
		members, err := service.Members(context.Background(), pid, did)
		return func() {
			if gen != a.gen || a.tasks.forward != d {
				return
			}
			if err != nil {
				d.err = a.failed(err)
				return
			}
			d.members[did] = members
		}
	})
}

func (d *taskForwardDraft) space() *api.Space {
	for i := range d.spaces {
		if d.spaces[i].ID == d.spaceID {
			return &d.spaces[i]
		}
	}
	return nil
}

func (d *taskForwardDraft) dirty() bool {
	return d.assignee != id.Nil || [3]string{d.deadline, d.deadlineTime, d.reason} != d.start
}

// saveForward sends the forward and closes the sheet once the server
// has it.
func (a *App) saveForward() {
	d := a.tasks.forward
	if d == nil || a.taskWriteBlocked() {
		return
	}
	if d.spaceID == id.Nil || d.assignee == id.Nil {
		d.err = "Pilih Space tujuan dan PJ baru."
		return
	}
	zone := timeutil.DefaultZoneName
	if p := a.forwardPeriod(d.periodID); p != nil && p.TimeZone != "" {
		zone = p.TimeZone
	}
	dd, dt, err := parseTaskDate(d.deadline, d.deadlineTime, zone, true)
	if err != nil {
		d.err = "Deadline: " + err.Error()
		return
	}
	req := api.TaskForwardRequest{TargetSpaceID: d.spaceID, AssigneeID: d.assignee, DeadlineDate: dd, DeadlineAt: dt, Reason: strings.TrimSpace(d.reason)}
	tid := d.taskID
	label := ""
	if p := a.forwardPeriod(d.periodID); p != nil {
		label = p.Label
	}
	var saved api.Task
	d.err = ""
	a.mutateTaskOr("Penerusan tugas", func(s TasksAPI) error {
		f, ok := s.(taskForwardAPI)
		if !ok {
			return fmt.Errorf("layanan penerusan tugas belum tersedia")
		}
		var e error
		saved, e = f.ForwardTask(context.Background(), tid, req)
		return e
	}, func() {
		if a.tasks.forward == d {
			a.tasks.forward = nil
		}
		ref := "periode " + label
		if n := saved.Numbers[req.TargetSpaceID.String()]; n > 0 {
			ref = fmt.Sprintf("#T%d (periode %s)", n, label)
		}
		a.tasks.notice, a.tasks.noticeDone = "Tugas “"+saved.Title+"” diteruskan ke "+ref+".", true
	}, func(msg string) {
		d.err = msg
	})
}

// taskForwardSheet is "Teruskan ke periode baru" in the side sheet.
func (a *App) taskForwardSheet(c *ui.Context) {
	d := a.tasks.forward
	if d == nil {
		return
	}
	a.sideSheet(c, formSheet{
		key: "forward-sheet", title: "Teruskan ke periode baru", closeLabel: "Tutup teruskan tugas",
		context: d.code + " · " + d.title,
		dirty:   d.dirty(), discard: "Batalkan penerusan tugas ini?",
		busy: a.tasks.busy, err: d.err,
		submit: "Teruskan tugas", icon: "check", blocked: a.taskWriteBlocked() || d.spaceID == id.Nil || d.assignee == id.Nil,
		onSubmit: a.saveForward,
		onClose:  func() { a.tasks.forward = nil },
	}, func() { a.taskForwardForm(c, d) })
}

func (a *App) taskForwardForm(c *ui.Context, d *taskForwardDraft) {
	th := c.Theme()
	zone := timeutil.DefaultZoneName
	if p := a.forwardPeriod(d.periodID); p != nil && p.TimeZone != "" {
		zone = p.TimeZone
	}
	ui.Column(c).FillWidth().Disabled(a.tasks.busy).Children(func() {
		formSection(c, "Tujuan", "Tugas lanjutan dibuat di Space periode baru dengan nomor baru. Judul, hasil yang diharapkan, deskripsi dan label disalin; tugas ini tetap di periodenya dengan PJ yang sama.", func() {
			var t api.Task
			if x := a.taskByID(d.taskID); x != nil {
				t = *x
			} else {
				t.ID = d.taskID
			}
			if targets := a.forwardTargets(t); len(targets) > 1 {
				ui.Field(c, "Periode", func() {
					ui.Row(c.Key("fw-periods")).FillWidth().Wrap().Gap(8).Children(func() {
						for _, p := range targets {
							if spaceButton(c.Key(p.ID), p.Label, "calendar", p.ID == d.periodID).Clicked() && p.ID != d.periodID {
								a.forwardPickPeriod(p.ID)
							}
						}
					})
				})
			} else if p := a.forwardPeriod(d.periodID); p != nil {
				formHint(c, "Periode tujuan: "+p.Label)
			}
			ui.Field(c, "Space tujuan", func() {
				if !d.spacesLoaded {
					muted(c, "Memuat Space…")
					return
				}
				ui.Row(c.Key("fw-spaces")).FillWidth().Wrap().Gap(8).Children(func() {
					for _, s := range d.spaces {
						if spaceButton(c.Key(s.ID), s.Name, "grid", s.ID == d.spaceID).Clicked() && s.ID != d.spaceID {
							a.forwardPickSpace(s)
						}
					}
				})
			})
		})
		formSection(c, "PJ baru", "PJ lama tidak diganti diam-diam: tugas lanjutan punya PJ sendiri dari anggota Space tujuan.", func() {
			s := d.space()
			if s == nil {
				muted(c, "Pilih Space tujuan dulu.")
				return
			}
			members, ok := d.members[s.Divisions[0].ID]
			if !ok {
				muted(c, "Memuat anggota…")
				return
			}
			if len(members) == 0 {
				ui.Text(c, "Space ini belum punya anggota. Undang anggota dulu.").FontSize(12).TextColor(th.Danger)
				return
			}
			ui.Row(c.Key("fw-pj")).FillWidth().Wrap().Gap(8).Children(func() {
				for _, m := range members {
					if spaceButton(c.Key(m.UserID), m.DisplayName, "user", m.UserID == d.assignee).Tooltip("PJ: " + m.DisplayName).Clicked() {
						d.assignee = m.UserID
					}
				}
			})
		})
		formSection(c, "Deadline", "Deadline tugas lama disalin; ubah bila perlu. Zona "+zone+".", func() {
			a.whenField(c, "fw-deadline", "Deadline *", &d.deadline, &d.deadlineTime, true)
			taskInputHint(c, "fw-reason", "Catatan penerusan", "Dicatat di riwayat kedua tugas", &d.reason)
		})
	})
}

// taskCountsActive reports whether t is still work here: not done, not
// cancelled, and not forwarded to a newer period, where its work goes on
// (PER-06; owner's decision, 9 Dec 2026). The server counts the same way.
func taskCountsActive(t api.Task) bool {
	return t.Progress != api.TaskDone && t.Progress != api.TaskCancelled && t.ForwardedTo == nil
}
