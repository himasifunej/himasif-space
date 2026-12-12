package appui

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Untukku (canvas 26495b2dee24, option 1A with C's "Berikutnya"; grouped
// as canvas 53ef1346e34e design 5, "kelompok cakrawala", for 1.0.3): the
// open tasks the user is PJ of, the meetings they attend and their
// reminders, from every Space, in three groups: Lewat tenggat, Minggu ini
// and Nanti. Every open task is counted, whenever it is due, so a task due
// next week is not missed (audit F02). Each row carries its Space and
// status. It is the first page, and the one item of Pribadi; Jobdesk saya
// and Reminder pribadi stay as pages behind it.

// PathUntukku is the personal page.
const PathUntukku = "/untukku"

// untukGroupRows is how many rows a group shows before "+N lainnya".
const untukGroupRows = 6

// untukMeetingsEvery is how often the meetings are read again.
const untukMeetingsEvery = 5 * time.Minute

// MyMeetingsAPI lists the meetings the account organizes or attends in a
// period, across its Spaces.
type MyMeetingsAPI interface {
	MyMeetings(context.Context, id.ID) ([]api.Meeting, error)
}

func (a *App) myMeetingsService() (MyMeetingsAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(MyMeetingsAPI)
	return s, ok
}

// untukState is the page's: the meetings read, the filter, and the days
// opened past their first rows.
type untukState struct {
	period   id.ID
	loading  bool
	loaded   bool
	err      string
	fetched  time.Time
	meetings []api.Meeting
	filter   int // 0 all, 1 tasks, 2 meetings, 3 reminders
	expanded map[string]bool
	// done are the reminders finished from this page: their rows stay,
	// struck through, with Buka lagi, until the page is left.
	done map[id.ID]bool
	// task and meeting are what Detail tugas and Rapat show; from is the
	// page their back link returns to.
	task, meeting id.ID
	from          string
	mention       mentionState
	rsvp          rsvpState
	// drafts are the AI drafts waiting for the account (untukku_drafts.go).
	drafts aiDraftsState
	// actions are what the account's AIs did in the last 6 hours
	// (ai_history.go, #125).
	actions aiActionsState
	// jargon is the nama jargon prompt and editor (untukku_jargon.go).
	jargon jargonState
}

// ensureMyMeetings reads the period's meetings, again now and then.
func (a *App) ensureMyMeetings(now time.Time) {
	st := &a.untuk
	if st.period != a.periodID {
		*st = untukState{period: a.periodID, filter: st.filter}
	}
	if st.loading || a.periodID == id.Nil || a.isAdmin() {
		return
	}
	if (st.loaded || st.err != "") && now.Sub(st.fetched) < untukMeetingsEvery {
		return
	}
	svc, ok := a.myMeetingsService()
	if !ok {
		st.loaded, st.fetched = true, now
		return
	}
	gen, pid := a.gen, a.periodID
	st.loading, st.fetched = true, now
	a.async(func() func() {
		items, err := svc.MyMeetings(context.Background(), pid)
		return func() {
			if gen != a.gen || a.untuk.period != pid {
				return
			}
			st := &a.untuk
			st.loading = false
			if err != nil {
				st.err = a.failed(err)
				return
			}
			st.loaded, st.err, st.meetings = true, "", items
		}
	})
}

// Kinds of an Untukku row.
const (
	untukTask     = "task"
	untukMeeting  = "meeting"
	untukReminder = "reminder"
)

// untukItem is one row: what, when, where, and its action.
type untukItem struct {
	kind   string
	id     id.ID
	title  string
	sub    string
	at     time.Time // when it is due or begins
	timed  bool      // at has a time of day; else the whole day
	nodue  bool      // a task without a deadline
	late   bool
	status string // a task's status: Belum mulai, Dikerjakan, Perlu tinjauan
	space  api.Space
	index  int // the Space's place in the sidebar, -1 for none
	action string
	done   bool // a reminder finished from this page
}

// untukItems are the rows: every open task the user is PJ of (those
// without a deadline last), meetings of the next seven days not over,
// reminders of those days not done. Late tasks and reminders come
// whatever their date.
func (a *App) untukItems(now time.Time, loc *time.Location) []untukItem {
	end := startOfDay(now, loc).AddDate(0, 0, 7)
	var out []untukItem
	if a.tasks.personal && a.tasks.loaded {
		for _, t := range a.tasks.items {
			if t.Progress != api.TaskTodo && t.Progress != api.TaskDoing && t.Progress != api.TaskSubmitted {
				continue
			}
			it := untukItem{kind: untukTask, id: t.ID, title: t.Title, at: taskDue(t), timed: t.DeadlineAt != nil, late: taskLate(t, now), index: -1, action: "Buka", status: progressLabel(t.Progress)}
			switch {
			case t.DeadlineDate != nil:
				it.at = t.DeadlineDate.At(23, 59, loc)
			case t.DeadlineAt == nil:
				it.nodue = true
			}
			parts := []string{"Tugas"}
			if s, i, ok := a.taskSpace(t); ok {
				it.space, it.index = s, i
				parts = append(parts, s.Name)
			}
			if t.Assignee.ID == a.user.ID {
				parts = append(parts, "kamu PJ")
			}
			it.sub = strings.Join(parts, " · ")
			out = append(out, it)
		}
	}
	for _, m := range a.untuk.meetings {
		over := m.StartsAt.Add(2 * time.Hour)
		if m.EndsAt != nil {
			over = *m.EndsAt
		}
		if m.Cancelled || !now.Before(over) || !m.StartsAt.Before(end) {
			continue
		}
		it := untukItem{kind: untukMeeting, id: m.ID, title: m.Title, at: m.StartsAt, timed: true, index: -1, action: "Buka"}
		parts := []string{"Rapat"}
		for i, s := range a.access.spaces {
			if s.ID == m.SpaceID {
				it.space, it.index = s, i
				parts = append(parts, s.Name)
			}
		}
		if m.Location != "" {
			parts = append(parts, m.Location)
		}
		parts = append(parts, fmt.Sprintf("%d peserta", len(m.Participants)))
		it.sub = strings.Join(parts, " · ")
		out = append(out, it)
	}
	if a.reminders.loaded {
		for _, r := range a.reminders.items {
			if r.Completed && !a.untuk.done[r.ID] || (r.DueAt == nil && r.DueOn == nil) {
				continue
			}
			it := untukItem{kind: untukReminder, id: r.ID, title: r.Title, index: -1, action: "Buka", sub: "pengingat"}
			if r.DueAt != nil {
				it.at, it.timed = *r.DueAt, true
				it.late = r.DueAt.Before(now)
			} else {
				it.at = r.DueOn.At(23, 59, loc)
				it.late = it.at.Before(now)
			}
			if !it.late && !it.at.Before(end) {
				continue
			}
			if r.Relation == api.ReminderOwner && r.OwnerID == a.user.ID {
				it.action, it.sub = "Selesai", "Pengingat pribadi"
			} else {
				it.sub = "Pengingat · dibagikan kepadamu"
			}
			if it.late {
				it.sub = "Pengingat · lewat waktu"
			}
			if r.Completed {
				it.done, it.late, it.action, it.sub = true, false, "Buka lagi", "Pengingat · selesai"
			}
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.Before(out[j].at) })
	return out
}

func startOfDay(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

// untukGroup is a heading of the page and its rows.
type untukGroup struct {
	key, label, note, empty string
	late                    bool
	items                   []untukItem
}

var untukWeekdays = [...]string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
var untukMonths = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

func untukDate(t time.Time) string {
	return fmt.Sprintf("%s, %d %s", untukWeekdays[t.Weekday()], t.Day(), untukMonths[t.Month()-1])
}

// untukWeekEnd is the start of next Monday: "Minggu ini" runs from today
// to Sunday.
func untukWeekEnd(now time.Time, loc *time.Location) time.Time {
	today := startOfDay(now, loc)
	days := (7 - int(today.Weekday())) % 7 // to Sunday
	return today.AddDate(0, 0, days+1)
}

// untukGroups sorts the rows into Lewat tenggat, Minggu ini and Nanti.
// The groups are there even when empty, each saying so in one line.
func untukGroups(items []untukItem, now time.Time, loc *time.Location) []untukGroup {
	today, end := startOfDay(now, loc), untukWeekEnd(now, loc)
	last := end.AddDate(0, 0, -1)
	week := fmt.Sprintf("%d sampai %d %s", today.Day(), last.Day(), untukMonths[last.Month()-1])
	if today.Equal(last) {
		week = "hari ini"
	} else if today.Month() != last.Month() {
		week = fmt.Sprintf("%d %s sampai %d %s", today.Day(), untukMonths[today.Month()-1], last.Day(), untukMonths[last.Month()-1])
	}
	out := []untukGroup{
		{key: "late", label: "Lewat tenggat", late: true, empty: "Tidak ada yang lewat tenggat."},
		{key: "week", label: "Minggu ini", note: week, empty: "Tidak ada tenggat, rapat, atau pengingat minggu ini."},
		{key: "later", label: "Nanti", note: "setelah minggu ini", empty: "Belum ada tugas setelah minggu ini."},
	}
	for _, it := range items {
		switch {
		case it.late:
			out[0].items = append(out[0].items, it)
		case !it.nodue && it.at.Before(end):
			out[1].items = append(out[1].items, it)
		default:
			out[2].items = append(out[2].items, it)
		}
	}
	return out
}

// untukWhen is a row's time: "Hari ini · 16.06", "Besok · 10.00",
// "Rab, 16 Des · 15.59", "Tanpa tenggat".
func untukWhen(it untukItem, now time.Time, loc *time.Location) string {
	if it.nodue {
		return "Tanpa tenggat"
	}
	at := it.at.In(loc)
	day := fmt.Sprintf("%s, %d %s", shortDays[at.Weekday()], at.Day(), untukMonths[at.Month()-1])
	switch int(startOfDay(at, loc).Sub(startOfDay(now, loc)).Hours() / 24) {
	case 0:
		day = "Hari ini"
	case 1:
		day = "Besok"
	}
	if !it.timed && it.kind != untukTask {
		return day
	}
	return day + " · " + at.Format("15.04")
}

// untukFiltered keeps the rows of the filter chosen.
func untukFiltered(items []untukItem, filter int) []untukItem {
	if filter == 0 {
		return items
	}
	kind := []string{"", untukTask, untukMeeting, untukReminder}[filter]
	return slices.DeleteFunc(slices.Clone(items), func(it untukItem) bool { return it.kind != kind })
}

// untukNext is the next timed row still to come, for "Berikutnya".
func untukNext(items []untukItem, now time.Time) (untukItem, bool) {
	for _, it := range items {
		if it.timed && !it.late && it.at.After(now) {
			return it, true
		}
	}
	return untukItem{}, false
}

// untukCountdown is "dalam 2 j 14 m", "dalam 5 m", "sebentar lagi".
func untukCountdown(d time.Duration) string {
	m := int(d.Minutes())
	switch {
	case m < 1:
		return "sebentar lagi"
	case m < 60:
		return fmt.Sprintf("dalam %d m", m)
	case m < 24*60:
		return fmt.Sprintf("dalam %d j %d m", m/60, m%60)
	}
	return fmt.Sprintf("dalam %d hari", m/(24*60))
}

// untukkuView is the page.
func (a *App) untukkuView(c *ui.Context) {
	now := c.Now()
	a.ensureTasks(true)
	a.ensureReminders()
	a.ensureMyMeetings(now)
	t := c.Theme()
	loc := a.homeZone()
	all := a.untukItems(now, loc)
	st := &a.untuk
	items := untukFiltered(all, st.filter)
	phone := isMobile(c)
	waiting := (!a.tasks.loaded && a.tasks.err == "") || (!a.reminders.loaded && a.reminders.err == "" && !a.isAdmin()) || st.loading && !st.loaded
	ui.Scroll(c.Key("untukku")).Fill().Children(func() {
		ui.Column(c).FillWidth().MaxWidth(1080).Padding(phoneSize(phone, 16, 26), phoneSize(phone, 16, 32), 40, phoneSize(phone, 16, 32)).Gap(16).Children(func() {
			a.untukHead(c, all, now, loc, waiting)
			a.setupChecklist(c, phone)
			a.untukJargon(c, now, phone)
			a.untukDrafts(c, now, loc, phone)
			a.untukAIActions(c, now, loc, phone)
			if next, ok := untukNext(all, now); ok {
				a.untukNextStrip(c, next, now, loc)
			}
			a.untukSummary(c, all, now, loc, waiting)
			// What could not be read, each in its own words.
			for _, err := range []string{a.tasks.err, a.reminders.err} {
				if err != "" {
					muted(c, err).FontSize(12)
				}
			}
			if st.err != "" {
				muted(c, "Rapat belum dapat dimuat: "+st.err).FontSize(12)
			}
			switch {
			case waiting:
				// The canvas' Memuat: three rows shimmering.
				ui.Column(c.Key("untuk-loading")).FillWidth().Gap(8).Label("Memuat Untukku").Children(func() {
					for i := range 3 {
						ui.Box(c.Key(i)).FillWidth().Height(40).Radius(8).Background(t.Surface).Opacity(float32(.6 + .4*(1+math.Sin(float64(now.UnixMilli())/190+float64(i)))/2))
					}
				})
				c.After(80 * time.Millisecond)
			case len(items) == 0:
				a.untukEmpty(c, st.filter)
			default:
				for _, g := range untukGroups(items, now, loc) {
					a.untukGroupView(c, g, now, loc)
				}
			}
			ui.Row(c.Key("untuk-more")).FillWidth().Wrap().Gap(8).Padding(10, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
				// Named as the page it opens (audit F39).
				if accentLink(c, "Jobdesk saya").Clicked() {
					a.navigate(PathJobdesk)
				}
				if accentLink(c, "Semua pengingat").Clicked() {
					a.navigate(PathReminder)
				}
			})
		})
	})
	// The countdown moves by the minute.
	c.After(time.Minute - time.Duration(now.Second())*time.Second)
}

// untukNextStrip is C's "Berikutnya" as a thin strip: what comes next, and
// how soon.
func (a *App) untukNextStrip(c *ui.Context, it untukItem, now time.Time, loc *time.Location) {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("untuk-next")).Label("Berikutnya: "+it.title).FillWidth().Row().Gap(10).AlignItems(ui.Center).Padding(8, 12).Radius(10).Background(spaceMix(t.Accent, t.Surface, .9)).Border(1, spaceMix(t.Accent, t.Surface, .65))
	if b.Hovered() {
		b.Background(spaceMix(t.Accent, t.Surface, .84))
	}
	b.FocusRing(b.FocusVisible()).Children(func() {
		ui.Text(c, "Berikutnya").FontSize(12).FontWeight(600).TextColor(t.Accent).Shrink(0)
		ui.Text(c, untukCountdown(it.at.Sub(now))).Font(FontMono).FontSize(13).FontWeight(600).TextColor(t.Accent).Shrink(0)
		ui.Text(c, it.title).FontSize(13).FontWeight(500).Grow(1).MinWidth(0).MaxLines(1)
		ui.Text(c, it.at.In(loc).Format("15.04")).FontSize(12).TextColor(t.TextMuted).Shrink(0)
		if it.index >= 0 {
			spaceTile(c, it.space)
		}
	})
	if b.Clicked() {
		a.untukOpen(it)
	}
}

// untukSummary is the counts: late, today's meetings, tasks due this
// week and tasks due later.
func (a *App) untukSummary(c *ui.Context, items []untukItem, now time.Time, loc *time.Location, waiting bool) {
	t := c.Theme()
	today, end, week := startOfDay(now, loc), startOfDay(now, loc).AddDate(0, 0, 1), untukWeekEnd(now, loc)
	late, meetings, dues, later := 0, 0, 0, 0
	for _, it := range items {
		switch {
		case it.done:
		case it.late:
			late++
		case it.kind == untukMeeting && !it.at.Before(today) && it.at.Before(end):
			meetings++
		case it.kind == untukTask && !it.nodue && it.at.Before(week):
			dues++
		case it.kind == untukTask:
			later++
		}
	}
	ui.Row(c.Key("untuk-sum")).FillWidth().Wrap().Gap(8).Children(func() {
		chip := func(n int, label string, bad bool) {
			ui.Row(c.Key(label)).Gap(4).AlignItems(ui.Center).Padding(3, 10).Radius(8).Border(1, t.Border).Children(func() {
				if waiting {
					// Not counted yet: a skeleton, never 0 (1.0.7 report).
					skeletonNumber(c, label, 12)
				} else {
					num := ui.Text(c, fmt.Sprint(n)).Font(FontMono).FontSize(12).FontWeight(600)
					if bad && n > 0 {
						num.TextColor(t.Danger)
					}
				}
				ui.Text(c, label).FontSize(12).TextColor(t.TextMuted)
			})
		}
		chip(late, "lewat tenggat", true)
		chip(meetings, "rapat hari ini", false)
		chip(dues, "tenggat minggu ini", false)
		chip(later, "tugas nanti", false)
	})
}

// untukEmpty is a quiet week.
func (a *App) untukEmpty(c *ui.Context, filter int) {
	t := c.Theme()
	ui.Column(c.Key("untuk-empty")).FillWidth().Gap(6).Padding(24).Radius(12).Border(1, t.Border).AlignItems(ui.Center).Children(func() {
		head, body := "Minggu ini lapang", "Tidak ada tugas terbuka, rapat, atau pengingat. Tugas dan undangan rapat baru muncul di sini sendiri."
		if filter != 0 {
			head, body = "Tidak ada yang cocok", "Tidak ada "+[]string{"", "tugas", "rapat", "pengingat"}[filter]+" minggu ini."
		}
		ui.Text(c, head).FontSize(15).FontWeight(600)
		muted(c, body).FontSize(13)
		if onbSecondary(c, "Tambah pengingat pribadi", "+ Pengingat pribadi", true).Clicked() {
			a.newReminderFrom(PathUntukku)
		}
	})
}

// untukGroupView is a group's heading and rows: the first untukGroupRows,
// then "+N lainnya" until opened; an empty group says so in one line.
func (a *App) untukGroupView(c *ui.Context, g untukGroup, now time.Time, loc *time.Location) {
	t := c.Theme()
	st := &a.untuk
	ui.Column(c.Key("grp-" + g.key)).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Padding(0, 0, 8, 0).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			head := ui.Text(c, g.label).FontSize(14).FontWeight(600)
			if g.late && len(g.items) > 0 {
				head.TextColor(t.Danger)
			}
			ui.Text(c, fmt.Sprint(len(g.items))).Font(FontMono).FontSize(12).TextColor(faint(t))
			ui.Box(c).Grow(1)
			if g.note != "" {
				ui.Text(c, g.note).FontSize(12).TextColor(faint(t)).MaxLines(1)
			}
		})
		if len(g.items) == 0 {
			muted(c, g.empty).FontSize(13).Padding(4, 0, 8, 0)
			return
		}
		rows := g.items
		if len(rows) > untukGroupRows && !st.expanded[g.key] {
			rows = rows[:untukGroupRows]
		}
		for _, it := range rows {
			a.untukRow(c, it, now, loc)
		}
		if more := len(g.items) - len(rows); more > 0 {
			if accentLink(c.Key("more"), fmt.Sprintf("+%d lainnya", more)).Label(fmt.Sprintf("Tampilkan %d lainnya", more)).Clicked() {
				if st.expanded == nil {
					st.expanded = map[string]bool{}
				}
				st.expanded[g.key] = true
			}
		}
	})
}

// untukRow is one row as the canvas's card: its kind, title, where it is
// from, a task's status, when, and the way in. A click on the row opens
// it; a reminder's action does what it says.
func (a *App) untukRow(c *ui.Context, it untukItem, now time.Time, loc *time.Location) {
	t := c.Theme()
	when := untukWhen(it, now, loc)
	icon := map[string]string{untukTask: "task", untukMeeting: "users", untukReminder: "bell"}[it.kind]
	// On a phone the title gets the width: status and time go under it
	// (QA rc.1 finding 6: titles were cut to "[D…").
	phone := isMobile(c)
	row := ui.ButtonBase(c.Key(it.kind+it.id.String())).Label(it.title).FillWidth().MinWidth(0).Row().Gap(12).AlignItems(ui.Center).MinHeight(60).Padding(8, 14).Radius(10).Border(1, t.Border).Background(t.Surface)
	if phone {
		row.Padding(8, 10).Gap(10)
	}
	if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.FocusRing(row.FocusVisible()).Children(func() {
		ui.Icon(c, spaceIcon(icon)).Size(18, 18).TextColor(t.TextMuted).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			title := ui.Text(c, it.title).FontSize(14).MaxLines(2).MinWidth(0)
			if it.done {
				title.TextColor(faint(t)).Strikethrough()
			}
			sub := it.sub
			if phone {
				sub = when
				if it.status != "" {
					sub = it.status + " · " + when
				}
			}
			s := ui.Text(c, sub).FontSize(12).TextColor(t.TextMuted).MaxLines(1).MinWidth(0)
			if phone && it.late {
				s.TextColor(t.Danger)
			}
		})
		if !phone {
			// Fixed columns: status, when and the Space's tile line up on
			// every row, empty ones keeping their room.
			ui.Row(c.Key("status-col")).Width(118).Shrink(0).Justify(ui.End).Children(func() {
				if it.status != "" {
					ui.Text(c, it.status).FontSize(12).TextColor(t.TextMuted).Padding(3, 8).Radius(6).Border(1, t.Border).MinWidth(0).MaxLines(1).Tooltip(it.status)
				}
			})
			w := ui.Text(c, when).Font(FontMono).FontSize(12).TextColor(t.TextMuted).Width(140).Shrink(0).TextAlign(ui.End).MaxLines(1).Tooltip(when)
			if it.late {
				w.TextColor(t.Danger)
			}
			ui.Box(c.Key("space-col")).Width(24).Shrink(0).Children(func() {
				if it.index >= 0 {
					spaceTile(c, it.space)
				}
			})
		}
		// A fixed last column (the rule of rowActions): a reminder's
		// Selesai and the others' arrow end at the same place, so when and
		// the status line up on every row.
		ui.Row(c.Key("act-col")).Width(untukActionWidth).Shrink(0).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			if it.kind == untukReminder && (it.action == "Selesai" || it.action == "Buka lagi") {
				act := ui.ButtonBase(c.Key("act")).Label(it.action+" "+it.title).Tooltip(it.action+" "+it.title).Height(32).Padding(0, 10).Radius(7).Border(1, t.Border).Center().Shrink(0)
				if act.Hovered() {
					act.Background(t.Background)
				}
				act.FocusRing(act.FocusVisible()).Children(func() { ui.Text(c, it.action).FontSize(12).MaxLines(1) })
				if act.Clicked() {
					a.untukCompleteReminder(it.id, !it.done)
				}
				return
			}
			ui.Icon(c, spaceIcon("right")).Size(16, 16).TextColor(t.TextMuted).Shrink(0)
		})
	})
	if row.Clicked() {
		a.untukOpen(it)
	}
}

// untukActionWidth is a row's last column: room for "Buka lagi".
const untukActionWidth = 84

// untukOpen opens a row: a task's details here, a meeting in its Space's
// Rapat, a reminder in Reminder pribadi.
func (a *App) untukOpen(it untukItem) {
	switch it.kind {
	case untukTask:
		a.openUntukTask(it.id, PathUntukku)
	case untukMeeting:
		a.openUntukMeeting(it.id)
	case untukReminder:
		a.navigate(PathReminder)
		a.openReminder(it.id)
	}
}

// untukCompleteReminder finishes one of the user's reminders, or opens it
// again; finishing says so with Urungkan.
func (a *App) untukCompleteReminder(rid id.ID, done bool) {
	r := a.reminderByID(rid)
	if r == nil || r.Relation != api.ReminderOwner || r.OwnerID != a.user.ID {
		return
	}
	title := r.Title
	a.setRemindersDone([]id.ID{rid}, done, func() {
		if a.untuk.done == nil {
			a.untuk.done = map[id.ID]bool{}
		}
		a.untuk.done[rid] = true
		if done {
			a.toast("“"+title+"” selesai", func() { a.setRemindersDone([]id.ID{rid}, false, nil) })
		}
	})
}

// untukHead is the canvas' header: the week, today's date as the title,
// where it all comes from, the filter with its counts and + Pengingat.
func (a *App) untukHead(c *ui.Context, all []untukItem, now time.Time, loc *time.Location, waiting bool) {
	t := c.Theme()
	st := &a.untuk
	today := now.In(loc)
	_, week := today.ISOWeek()
	ui.Row(c.Key("untuk-head")).FillWidth().Wrap().Gap(16).AlignItems(ui.End).Padding(0, 0, 4, 0).Children(func() {
		ui.Column(c).Grow(1).MinWidth(260).Gap(4).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Untukku").FontSize(12).TextColor(faint(t))
				ui.Text(c, "·").FontSize(12).TextColor(faint(t))
				ui.Text(c, fmt.Sprintf("Minggu %d", week)).Font(FontMono).FontSize(12).TextColor(t.TextMuted)
			})
			ui.Text(c, fmt.Sprintf("%s, %d %s", untukWeekdays[today.Weekday()], today.Day(), monthName(today.Month()))).FontSize(22).FontWeight(600)
			ui.Row(c.Key("untuk-sub")).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
				muted(c, "Semua tugas terbuka, rapat, dan pengingatmu dari").FontSize(13)
				spaces := a.access.spaces
				for i, s := range spaces {
					if i > 0 {
						sep := ","
						if i == len(spaces)-1 {
							sep = "dan"
						}
						muted(c, sep).FontSize(13)
					}
					ui.Row(c.Key(s.ID)).Gap(4).AlignItems(ui.Center).Children(func() {
						spaceMark(c, s, 16)
						name := s.Name
						if i == len(spaces)-1 {
							name += ", diurutkan menurut waktu."
						}
						muted(c, name).FontSize(13)
					})
				}
				if len(spaces) == 0 {
					muted(c, "semua Space, diurutkan menurut waktu.").FontSize(13)
				}
			})
		})
		filters := ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0)
		if isMobile(c) {
			// + Pengingat goes under the filter instead of past the edge.
			filters.FillWidth().Wrap().Shrink(1).MinWidth(0)
		}
		filters.Children(func() {
			counts := make([]int, 4)
			for _, it := range all {
				if it.done {
					continue
				}
				counts[0]++
				counts[map[string]int{untukTask: 1, untukMeeting: 2, untukReminder: 3}[it.kind]]++
			}
			if waiting {
				counts = []int{-1, -1, -1, -1}
			}
			if i := quietSeg(c, "Tampilkan", []string{"Semua", "Tugas", "Rapat", "Pengingat"}, counts, st.filter); i >= 0 {
				st.filter = i
			}
			if !a.isAdmin() && onbSecondary(c, "Pengingat pribadi baru", "+ Pengingat", false).Clicked() {
				a.newReminderFrom(PathUntukku)
			}
		})
	})
}

// accentLink is a link in the accent: "Jobdesk saya ›", "+2 lainnya".
func accentLink(c *ui.Context, text string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("link-"+text)).Label(text).Row().Gap(4).AlignItems(ui.Center).Height(28).Padding(0, 6).Radius(6).Shrink(0).TextColor(t.Accent)
	touchTarget(c, b)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.FocusRing(b.FocusVisible()).Children(func() {
		ui.Text(c, text).FontSize(13)
		if !strings.HasPrefix(text, "+") {
			ui.Icon(c, spaceIcon("right")).Size(14, 14)
		}
	})
	return b
}
