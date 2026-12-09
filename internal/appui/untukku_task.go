package appui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// The comment box of Detail tugas (task_sheet.go), where typing @ tags
// people (the owner's ask, 12 Nov: the tagged hear it from Ace and the
// bell), and "Ingatkan aku sebelum tenggat".

// PathUntukTask opens Detail tugas over Untukku or Jobdesk saya; PathUntukRapat
// is Untukku's meeting page.
const (
	PathUntukTask  = "/untukku/tugas"
	PathUntukRapat = "/untukku/rapat"
)

// mentionAPI lists whom a comment on a task can tag.
type mentionAPI interface {
	TaskMentionCandidates(context.Context, id.ID) ([]api.TaskMentionCandidate, error)
}

func (a *App) mentionService() (mentionAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(mentionAPI)
	return s, ok
}

// mentionState is the comment box's @ list: the task's people, read once
// per task, those tagged so far, the row the keyboard is on, and the text
// the list was closed for with Esc.
type mentionState struct {
	task          id.ID
	loading, done bool
	err           string
	people        []api.TaskMentionCandidate
	picked        []api.TaskMentionCandidate
	active        int
	hover         pickHover
	dismissed     string
	focus         bool
	// gen renews the input after a name is put in, so the caret goes to
	// the end of the text.
	gen int
}

// maxMentionRows is how many names the @ list shows at once.
const maxMentionRows = 6

// openUntukTask opens a task's sheet over from (Untukku or Jobdesk saya),
// where closing it returns.
func (a *App) openUntukTask(tid id.ID, from string) {
	a.untuk.task, a.untuk.from = tid, from
	a.navigate(PathUntukTask)
}

// mentionQuery is what follows the @ being typed at the end of text: the
// name so far, and where the @ is. A space after a whole name, a new line
// or a long run of words ends it.
func mentionQuery(text string) (string, int, bool) {
	at := strings.LastIndexByte(text, '@')
	if at < 0 || at > 0 && !unicode.IsSpace(rune(text[at-1])) {
		return "", 0, false
	}
	q := text[at+1:]
	if len(q) > 40 || strings.HasSuffix(q, " ") && q != "" || strings.Count(q, " ") > 2 {
		return "", 0, false
	}
	for _, r := range q {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" .'-[]", r) {
			return "", 0, false
		}
	}
	return q, at, true
}

// mentionMatches are the people whose name holds q: those on the task
// first, then by name.
func mentionMatches(people []api.TaskMentionCandidate, q string) []api.TaskMentionCandidate {
	q = strings.ToLower(strings.TrimSpace(q))
	var out []api.TaskMentionCandidate
	for _, p := range people {
		if q == "" || strings.Contains(strings.ToLower(p.DisplayName), q) {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(x, y api.TaskMentionCandidate) int {
		switch {
		case x.OnTask && !y.OnTask:
			return -1
		case !x.OnTask && y.OnTask:
			return 1
		}
		return 0
	})
	if len(out) > maxMentionRows {
		out = out[:maxMentionRows]
	}
	return out
}

// commentMentions are the people tagged whose @name is still in body.
func commentMentions(body string, picked []api.TaskMentionCandidate) []id.ID {
	var out []id.ID
	for _, p := range picked {
		if strings.Contains(body, "@"+p.DisplayName) && !slices.Contains(out, p.ID) {
			out = append(out, p.ID)
		}
	}
	return out
}

// roleLabel is the @ list's "Staf · Mediatek".
func roleLabel(p api.TaskMentionCandidate) string {
	role := map[string]string{api.RoleKadiv: "Kadiv", api.RoleCompanion: "Pendamping", api.RoleMember: "Staf"}[p.Role]
	if role == "" {
		role = "Anggota"
	}
	if p.Division == "" {
		return role
	}
	return role + " · " + p.Division
}

func (a *App) loadMentionPeople(tid id.ID) {
	st := &a.untuk.mention
	if st.task != tid {
		*st = mentionState{task: tid}
	}
	if st.loading || st.done {
		return
	}
	svc, ok := a.mentionService()
	if !ok {
		st.done = true
		return
	}
	gen := a.gen
	st.loading = true
	a.async(func() func() {
		people, err := svc.TaskMentionCandidates(context.Background(), tid)
		return func() {
			if gen != a.gen || a.untuk.mention.task != tid {
				return
			}
			st := &a.untuk.mention
			st.loading, st.done = false, true
			if err != nil {
				st.err = a.failed(err)
				return
			}
			st.people = people
		}
	})
}

// commentComposer is the comment box with its @ list at the foot of the
// task sheet: typing @ lists the
// task's people, Enter or Tab picks one, Esc closes the list.
func (a *App) commentComposer(c *ui.Context, t api.Task, placeholder string) {
	th := c.Theme()
	a.loadMentionPeople(t.ID)
	st := &a.untuk.mention
	q, at, typing := mentionQuery(a.tasks.comment)
	open := typing && a.tasks.comment != st.dismissed
	matches := mentionMatches(st.people, q)
	if st.active >= len(matches) {
		st.active = 0
	}
	if open {
		ui.Column(c.Key("cm-mention")).Label("Tandai orang").FillWidth().MaxWidth(320).Padding(4).Radius(10).Background(spaceMix(th.Surface, th.Accent, .06)).Border(1, spaceMix(th.Accent, th.Border, .3)).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .35)).Children(func() {
			head := "Tandai orang"
			if q != "" {
				head = "Cocok dengan “" + q + "”"
			}
			ui.Text(c, head).FontSize(11).TextColor(faint(th)).Padding(6, 8, 4, 8)
			switch {
			case st.loading:
				muted(c, "Memuat anggota…").FontSize(12).Padding(10, 8)
			case st.err != "":
				ui.Text(c, st.err).FontSize(12).TextColor(th.Danger).Padding(10, 8)
			case len(matches) == 0:
				muted(c, "Tidak ada anggota bernama itu.").FontSize(12).Padding(10, 8)
			}
			st.hover.begin()
			for i, p := range matches {
				o := ui.ButtonBase(c.Key(p.ID)).Label("Tandai "+p.DisplayName).Row().FillWidth().Height(40).Gap(10).AlignItems(ui.Center).Padding(0, 8).Radius(7)
				pickRow(c, o, i, &st.active, &st.hover)
				o.Children(func() {
					avatar(c, p.DisplayName, 24)
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, p.DisplayName).FontSize(13).FontWeight(500).MaxLines(1)
						ui.Text(c, roleLabel(p)).FontSize(11).TextColor(faint(th)).MaxLines(1)
					})
					if p.OnTask {
						ui.Text(c, "di tugas ini").FontSize(11).TextColor(faint(th)).Shrink(0)
					}
				})
				if o.Clicked() {
					a.chooseMention(p, at)
				}
			}
		})
	}
	ui.Row(c.Key("cm-form")).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		in := ui.TextInput(c.Key(fmt.Sprint("task-comment-", st.gen)), &a.tasks.comment).Label("Tulis komentar").Placeholder(placeholder).Grow(1).MinWidth(0).Disabled(a.taskWriteBlocked())
		if st.focus {
			in.Focus()
			st.focus = false
		}
		switch {
		case open && len(matches) > 0 && in.Shortcut(0, ui.KeyDown):
			st.active = (st.active + 1) % len(matches)
		case open && len(matches) > 0 && in.Shortcut(0, ui.KeyUp):
			st.active = (st.active - 1 + len(matches)) % len(matches)
		case open && in.Shortcut(0, ui.KeyEscape):
			st.dismissed = a.tasks.comment
		case open && len(matches) > 0 && (in.Submitted() || in.Shortcut(0, ui.KeyTab)):
			a.chooseMention(matches[st.active], at)
		case in.Submitted():
			a.sendComment(t)
		}
		if primarySpaceButton(c, "Kirim", "send").Shrink(0).Disabled(a.taskWriteBlocked() || strings.TrimSpace(a.tasks.comment) == "").Clicked() {
			a.sendComment(t)
		}
	})
	ui.Text(c, "Orang yang kamu tandai dapat notifikasi dari Ace.").FontSize(12).TextColor(faint(th))
}

// chooseMention puts "@Name " where the @ being typed is.
func (a *App) chooseMention(p api.TaskMentionCandidate, at int) {
	st := &a.untuk.mention
	a.tasks.comment = a.tasks.comment[:at] + "@" + p.DisplayName + " "
	if !slices.ContainsFunc(st.picked, func(x api.TaskMentionCandidate) bool { return x.ID == p.ID }) {
		st.picked = append(st.picked, p)
	}
	st.active, st.focus = 0, true
	st.gen++
}

// sendComment posts the comment with the people still tagged in it.
func (a *App) sendComment(t api.Task) {
	body := strings.TrimSpace(a.tasks.comment)
	if body == "" {
		return
	}
	st := &a.untuk.mention
	mentions := commentMentions(body, st.picked)
	var names []string
	for _, p := range st.picked {
		if slices.Contains(mentions, p.ID) {
			names = append(names, p.DisplayName)
		}
	}
	tid := t.ID
	a.mutateTask("Komentar", func(s TasksAPI) error {
		_, err := s.AddTaskComment(context.Background(), tid, api.TaskCommentRequest{Body: body, Mentions: mentions})
		return err
	}, func() {
		a.tasks.comment = ""
		a.untuk.mention.picked, a.untuk.mention.dismissed = nil, ""
		if len(names) > 0 {
			a.toast("Ace memberi tahu "+strings.Join(names, ", "), nil)
		}
	})
}

// commentBody is a comment with its @names in the accent.
func commentBody(c *ui.Context, cm api.TaskComment) {
	th := c.Theme()
	if len(cm.Mentions) == 0 {
		ui.Text(c, cm.Body).FontSize(13)
		return
	}
	var spans []ui.Span
	rest := cm.Body
	for rest != "" {
		at, who := -1, ""
		for _, m := range cm.Mentions {
			if i := strings.Index(rest, "@"+m.DisplayName); i >= 0 && (at < 0 || i < at) {
				at, who = i, "@"+m.DisplayName
			}
		}
		if at < 0 {
			spans = append(spans, ui.Span{Text: rest})
			break
		}
		if at > 0 {
			spans = append(spans, ui.Span{Text: rest[:at]})
		}
		spans = append(spans, ui.Span{Text: who, Weight: 500, Color: th.Accent, Background: accentSoft(th), Radius: 4})
		rest = rest[at+len(who):]
	}
	ui.RichText(c, spans...).FontSize(13).FillWidth().MinWidth(0)
}

// remindBeforeDeadline makes a personal reminder an hour before the
// deadline, or on its morning for a deadline without a time.
func (a *App) remindBeforeDeadline(t api.Task) {
	svc, ok := a.reminderService()
	if !ok || a.reminderCreateBlocked() {
		return
	}
	req := api.ReminderRequest{Title: "Tenggat: " + t.Title, TimeZone: timeutil.DefaultZoneName}
	if len([]rune(req.Title)) > 200 {
		req.Title = string([]rune(req.Title)[:199]) + "…"
	}
	what := "1 jam sebelum tenggat"
	switch {
	case t.DeadlineAt != nil:
		at := t.DeadlineAt.Add(-time.Hour)
		req.DueKind, req.DueAt = api.DueInstant, &at
	case t.DeadlineDate != nil:
		d := *t.DeadlineDate
		req.DueKind, req.DueOn = api.DueDate, &d
		what = "pagi hari tenggat, 06.00"
	default:
		return
	}
	gen := a.gen
	a.reminders.busy = true
	a.async(func() func() {
		r, err := svc.CreateReminder(context.Background(), req)
		return func() {
			if gen != a.gen {
				return
			}
			a.reminders.busy = false
			if err != nil {
				a.toast("Pengingat belum dibuat: "+a.failed(err), nil)
				return
			}
			a.replaceReminder(r)
			rid := r.ID
			a.toast("Pengingat dibuat: "+what+" · lihat di Reminder pribadi", func() {
				a.reminders.selected = rid
				a.reminders.deleteConfirm = true
				a.deleteReminder()
			})
		}
	})
}
