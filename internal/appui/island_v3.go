package appui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// What the desktop's Pulau Ace v3 (option B, the notch, #127) reads from
// the app, on the UI thread: the widgets Hari ini and Aksi cepat of its
// carousel, the "Baru dilakukan Muse" card, and the short activities
// (sync, upload). The web has no floating island; the phone keeps its
// bottom bar and Ace sheet, whose quick actions these are.

// IslandDay is the widget Hari ini: today's meetings, tasks due and
// reminders, from Untukku, the next first.
type IslandDay struct {
	Date  string // "Sab 12 Des"
	Count int    // what is left today, late included
	Lines []IslandDayLine
}

// IslandDayLine is one of IslandDay's: what and when ("14.00", "tenggat
// 16.00", "lewat tenggat").
type IslandDayLine struct {
	Kind  string // "meeting", "task", "reminder"
	Title string
	When  string
	Late  bool
}

// islandDayLines is how many lines the widget has room for.
const islandDayLines = 3

func (a *App) IslandDay(now time.Time) IslandDay {
	loc := a.homeZone()
	now = now.In(loc)
	day := IslandDay{Date: islandDate(now)}
	if a.screen != screenShell {
		return day
	}
	end := startOfDay(now, loc).AddDate(0, 0, 1)
	var today []untukItem
	for _, it := range a.untukItems(now, loc) {
		if it.done || it.nodue || (!it.late && !it.at.Before(end)) {
			continue
		}
		today = append(today, it)
	}
	sort.SliceStable(today, func(i, j int) bool {
		if today[i].late != today[j].late {
			return today[i].late
		}
		return today[i].at.Before(today[j].at)
	})
	day.Count = len(today)
	for _, it := range today {
		if len(day.Lines) == islandDayLines {
			break
		}
		at := it.at.In(loc).Format("15.04")
		when := at
		switch {
		case it.late && it.kind == untukTask:
			when = "lewat tenggat"
		case it.late:
			when = "lewat waktu"
		case it.kind == untukTask && it.timed:
			when = "tenggat " + at
		case it.kind == untukTask:
			when = "tenggat hari ini"
		case !it.timed:
			when = "hari ini"
		}
		day.Lines = append(day.Lines, IslandDayLine{Kind: it.kind, Title: it.title, When: when, Late: it.late})
	}
	if _, rem, ok := a.birthdayPendingSummary(); ok {
		day.Count++
		if len(day.Lines) < islandDayLines {
			day.Lines = append(day.Lines, IslandDayLine{
				Kind:  "birthday",
				Title: fmt.Sprintf("%d ulang tahun hari ini belum diucapkan", rem),
				When:  "hari ini",
			})
		}
	}
	return day
}

// islandDate is a day as the widget writes it: "Sab 12 Des".
func islandDate(t time.Time) string {
	days := [7]string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"}
	months := [12]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	return fmt.Sprintf("%s %d %s", days[t.Weekday()], t.Day(), months[t.Month()-1])
}

// IslandQuick is a button of the widget Aksi cepat: the phone's Ace sheet's
// quick actions, and Untukku.
type IslandQuick struct {
	Key, Label, Icon string
	Enabled          bool
}

func (a *App) IslandQuickActions() []IslandQuick {
	shell := a.screen == screenShell
	return []IslandQuick{
		{Key: "task", Label: "Tugas baru", Icon: "plus", Enabled: shell && !a.isAdmin() && len(a.manageableDivisions()) > 0},
		{Key: "ping", Label: "Kirim ping", Icon: "send", Enabled: shell && a.pingSpace() != nil},
		{Key: "reminder", Label: "Pengingat", Icon: "bell", Enabled: shell},
		{Key: "untukku", Label: "Untukku", Icon: "home", Enabled: shell},
	}
}

// IslandQuickAct does the quick action key in the app; the caller shows
// and focuses Space's window.
func (a *App) IslandQuickAct(key string) {
	if a.screen != screenShell {
		return
	}
	switch key {
	case "task":
		if !a.isAdmin() && len(a.manageableDivisions()) > 0 {
			a.startTaskFromAnywhere()
		}
	case "ping":
		if sp := a.pingSpace(); sp != nil {
			a.selectSpace(sp.ID)
			a.chrome.pingOpen = true
		}
	case "reminder":
		a.newReminderFrom(PathUntukku)
	case "untukku":
		a.navigate(PathUntukku)
	}
}

// IslandMuse is "Baru dilakukan Muse": an action an AI connected to the
// account did (#125), offered to be undone for island.MuseUndo from when
// the app first saw it.
type IslandMuse struct {
	ID      id.ID
	Title   string // "Baru dilakukan Muse": the AI, as its connection is named
	Summary string
	Seen    time.Time
	Busy    bool   // Batalkan is under way
	Message string // what came of Batalkan
	Bad     bool
}

// islandMuseFresh: an action older than this when first seen is history,
// not news (the list is read once a minute, and at start).
const islandMuseFresh = 2 * time.Minute

// IslandMuse is the newest undoable action seen within window of now,
// for the island to show while now is before its Seen plus window. It
// asks for the list now and then, as Untukku does.
func (a *App) IslandMuse(now time.Time, window time.Duration) (IslandMuse, bool) {
	if a.screen != screenShell || a.isAdmin() {
		return IslandMuse{}, false
	}
	a.ensureAIActions(now)
	st := &a.untuk.actions
	if a.island.museSeen == nil {
		a.island.museSeen = map[id.ID]time.Time{}
	}
	// The first list read is what was there before: no news of it.
	if !a.island.musePrimed {
		if st.loading || st.fetched.IsZero() {
			return IslandMuse{}, false
		}
		for _, act := range st.items {
			a.island.museSeen[act.ID] = time.Time{}
		}
		a.island.musePrimed = true
	}
	var best *api.AIAction
	var seen time.Time
	for i := range st.items {
		act := &st.items[i]
		at, ok := a.island.museSeen[act.ID]
		if !ok {
			if now.Sub(act.CreatedAt) < islandMuseFresh {
				at = now
			}
			a.island.museSeen[act.ID] = at
		}
		if at.IsZero() || now.Sub(at) >= window || !(act.CanUndo || act.ID == a.island.museUndone) {
			continue
		}
		if best == nil || act.CreatedAt.After(best.CreatedAt) {
			best, seen = act, at
		}
	}
	if best == nil {
		return IslandMuse{}, false
	}
	m := IslandMuse{ID: best.ID, Title: "Baru dilakukan " + islandViaName(best.Via), Summary: best.Summary, Seen: seen, Busy: st.busy == best.ID}
	if best.ID == a.island.museUndone && st.busy != best.ID {
		m.Message, m.Bad = st.msg, st.bad
		if m.Message == "" && best.UndoneAt != nil {
			m.Message = "Dibatalkan"
		}
	}
	return m, true
}

// IslandMuseUndo is the card's Batalkan.
func (a *App) IslandMuseUndo(action id.ID) {
	st := &a.untuk.actions
	for _, act := range st.items {
		if act.ID == action && act.CanUndo {
			a.island.museUndone = action
			a.undoAIAction(st, act)
			return
		}
	}
}

// IslandActivity is a short activity the notch shows while it lasts:
// queued changes being sent ("Menyinkronkan 3 perubahan"), or a file being
// uploaded (its name; no percent: the upload does not report one).
type IslandActivity struct {
	Kind  string // "sync", "upload"
	Title string
}

func (a *App) IslandActivity() (IslandActivity, bool) {
	if a.screen != screenShell {
		return IslandActivity{}, false
	}
	if up := a.tasks.files.upload; up != nil && a.tasks.busy {
		return IslandActivity{Kind: "upload", Title: up.name}, true
	}
	queued := 0
	for _, p := range a.offlineSync.items {
		if p.State != "conflict" && p.State != "rejected" {
			queued++
		}
	}
	if cl := a.offlineClient(); cl != nil && queued > 0 {
		if off, syncing, _, _ := cl.OfflineStatus(); syncing && !off {
			return IslandActivity{Kind: "sync", Title: fmt.Sprintf("Menyinkronkan %d perubahan", queued)}, true
		}
	}
	return IslandActivity{}, false
}

// islandState is the island's own memory in the app: which AI actions it
// has seen, and the one whose Batalkan it pressed.
type islandState struct {
	museSeen   map[id.ID]time.Time
	musePrimed bool
	museUndone id.ID
}

// islandViaName is how the card names the AI: as its connection is
// named, "AI" when it has no name.
func islandViaName(via string) string {
	if strings.TrimSpace(via) == "" {
		return "AI"
	}
	return via
}
