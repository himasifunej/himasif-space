package appui

import (
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Audit F26, F-13: drafts hold the clock as people read it, "16.30";
// a colon typed by habit is read the same, and what is sent is the same
// instant.
func TestTypedClocksAreTwentyFourHour(t *testing.T) {
	loc := timeutil.Zone("Asia/Jakarta")
	for _, clock := range []string{"16.30", "16:30"} {
		at, err := parseDateClock("2026-12-09", clock, loc)
		if err != nil || !at.Equal(time.Date(2026, 12, 9, 9, 30, 0, 0, time.UTC)) {
			t.Fatalf("parseDateClock(%q) = %v %v", clock, at, err)
		}
		if got := whenText("2026-12-09", clock); got != "Rab, 9 Des 2026 · 16.30" {
			t.Fatalf("whenText(%q) = %q", clock, got)
		}
	}
	if _, err := parseDateClock("2026-12-09", "4 PM", loc); err == nil {
		t.Fatal("AM/PM accepted")
	}
	due := time.Date(2026, 12, 9, 9, 30, 0, 0, time.UTC)
	if _, clock := draftDate(nil, &due, "Asia/Jakarta"); clock != "16.30" {
		t.Fatalf("draft clock %q", clock)
	}
	if _, at, err := parseTaskDate("2026-12-09", "16.30", "Asia/Jakarta", true); err != nil || !at.Equal(due) {
		t.Fatalf("parseTaskDate = %v %v", at, err)
	}
}

// The task's Jadwal dialog: Indonesian day heads and one 24-hour clock,
// on a laptop and on a phone (audit F26, F27).
func TestScheduleDialogTwentyFourHour(t *testing.T) {
	for _, w := range []int{1440, 390} {
		h := newChromeHarness(t, nil)
		h.tt.SetSize(w, 900)
		sp := testAuthorizedSpace(h.app, h.api.divisions[0])
		h.app.router.Push(PathSpaces)
		h.app.chrome.tab = "Board tugas"
		h.app.tasks = tasksUIState{scope: sp.ID, loaded: true}
		h.app.tasks.draft = &taskDraft{owner: sp.Divisions[0].ID, title: "Poster kegiatan", output: "Desain siap posting", plannedStart: "2026-11-02", deadline: "2026-11-05", deadlineTime: "16:00", shared: map[id.ID]bool{}}
		h.tt.Frame()
		h.click("Jadwal tugas")
		h.tt.Frame()
		h.click("Edit Tenggat")
		// One clock (#122): a typed field and its arrows; no grid of
		// hours, no quarter hours, no slider, no AM/PM.
		h.want("Jam")
		for _, s := range []string{"Jam 23", "Menit 45", "Menit", "AM", "PM", "Ubah AM atau PM"} {
			h.dontWant(s)
		}
		h.click("Majukan jam 5 menit")
		if got := h.app.tasks.draft.deadlineTime; got != "16.05" {
			t.Fatalf("%d: deadline time after +5 %q", w, got)
		}
		h.click("Mundurkan jam 5 menit")
		h.click("Mundurkan jam 5 menit")
		if got := h.app.tasks.draft.deadlineTime; got != "15.55" {
			t.Fatalf("%d: deadline time after -5 -5 %q", w, got)
		}
		h.want("Tenggat")
		captureNativeUI(t, h, map[int]string{1440: "jadwal-jam-24-1440", 390: "jadwal-jam-24-390"}[w])
		if w >= 600 {
			for _, s := range []string{"Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"} {
				h.want(s)
			}
		}
	}
}
