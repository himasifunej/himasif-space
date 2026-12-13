package appui

import (
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// #127: the notch's Hari ini is Untukku's today: late first, then by
// time, three lines at most.
func TestIslandDay(t *testing.T) {
	h, _, now := untukFixture(t)
	h.settle()
	day := h.app.IslandDay(now)
	if day.Date != islandDate(now.In(h.app.homeZone())) || day.Count != 2 || len(day.Lines) != 2 {
		t.Fatalf("day %+v", day)
	}
	if l := day.Lines[0]; l.Title != "Laporan proker" || l.When != "lewat tenggat" || !l.Late {
		t.Errorf("first %+v", l)
	}
	if l := day.Lines[1]; l.Title != "Rapat Divisi" || l.Kind != untukMeeting || l.When != now.Add(90*time.Minute).In(h.app.homeZone()).Format("15.04") {
		t.Errorf("second %+v", l)
	}
	if got := islandDate(time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)); got != "Sab 12 Des" {
		t.Errorf("date %q", got)
	}
}

// #127: Aksi cepat are the Ace sheet's: Tugas baru opens a new task.
func TestIslandQuickActions(t *testing.T) {
	h, _, _ := untukFixture(t)
	h.settle()
	keys := map[string]bool{}
	for _, q := range h.app.IslandQuickActions() {
		keys[q.Key] = q.Enabled
	}
	if !keys["reminder"] || !keys["untukku"] {
		t.Fatalf("actions %+v", keys)
	}
	h.app.IslandQuickAct("reminder")
	if h.app.router.Path() != PathReminder {
		t.Errorf("Pengingat went to %q", h.app.router.Path())
	}
	h.app.IslandQuickAct("untukku")
	if h.app.router.Path() != PathUntukku {
		t.Errorf("Untukku went to %q", h.app.router.Path())
	}
}

// #127: "Baru dilakukan Muse · Batalkan" is news only of an action that
// appears while the app runs, for the card's window; Batalkan undoes it
// on the server (#125).
func TestIslandMuse(t *testing.T) {
	h, mf, now := untukFixture(t)
	af := &actionsFake{acts: historyActions(now), confirm: map[id.ID]bool{}, conns: func() []api.AIConnection { return nil }}
	h.app.api = &untukActionsFake{myMeetingsFake: mf, actionsFake: af}
	h.app.untuk.actions = aiActionsState{}
	const window = 10 * time.Second
	h.app.IslandMuse(now, window) // asks for the list
	h.settle()
	if m, ok := h.app.IslandMuse(now, window); ok {
		t.Fatalf("what was there at start is news: %+v", m)
	}
	fresh := api.AIAction{ID: id.New(), Kind: "task", Via: "Muse", Summary: "Membuat 3 tugas dari notulen rapat", CreatedAt: now.Add(-5 * time.Second), CanUndo: true, Active: true}
	af.acts = append(af.acts, fresh)
	h.app.untuk.actions.fetched = time.Time{}
	h.app.IslandMuse(now, window)
	h.settle()
	m, ok := h.app.IslandMuse(now, window)
	if !ok || m.ID != fresh.ID || m.Title != "Baru dilakukan Muse" || m.Summary != fresh.Summary || !m.Seen.Equal(now) {
		t.Fatalf("muse %+v %v", m, ok)
	}
	h.app.IslandMuseUndo(fresh.ID)
	h.settle()
	if len(af.undone) != 1 || af.undone[0] != fresh.ID {
		t.Fatalf("undone %+v", af.undone)
	}
	m, ok = h.app.IslandMuse(now.Add(time.Second), window)
	if !ok || m.Message == "" || m.Bad {
		t.Errorf("after Batalkan %+v %v", m, ok)
	}
	if _, ok := h.app.IslandMuse(now.Add(window), window); ok {
		t.Error("still shown after its window")
	}
}
