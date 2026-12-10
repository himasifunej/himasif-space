package appui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// monitorHarness opens Pemantauan for a monitor with BPH (own, no Ping),
// Humas (a kadiv to ping, a long last meeting) and a division whose name
// is long.
func monitorHarness(t *testing.T, w, hgt int) *harness {
	t.Helper()
	h, _ := newSpaceTabsHarness(t, &fakePreferences{})
	h.tt.SetSize(w, hgt)
	for i := range h.app.periods {
		if h.app.periods[i].ID == h.app.periodID {
			h.app.periods[i].Monitor = true
		}
	}
	at := time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)
	h.app.monitoring = monitoringUIState{period: h.app.periodID, loaded: true, overview: api.MonitorOverview{HeavyLoad: 4, Spaces: []api.MonitorSpaceSummary{
		{SpaceID: id.New(), Name: "BPH", Kind: api.SpaceDivision, Own: true},
		{SpaceID: id.New(), Name: "Humas", Kind: api.SpaceDivision, Running: 3, Done: 1, Progress: 25, Heavy: 1, LastMeeting: "Rapat evaluasi konten bulanan Mediatek dan Humas", LastMeetingAt: &at, Kadiv: []api.PersonRef{{ID: id.New(), DisplayName: "Kadiv Humas"}}},
		{SpaceID: id.New(), Name: "Pengembangan Sumber Daya Mahasiswa", Kind: api.SpaceDivision, SOPFindings: 3, SOPNeedsReview: 2, Kadiv: []api.PersonRef{{ID: id.New(), DisplayName: "Kadiv PSDM"}}},
	}}}
	h.app.navigate(PathPemantauan)
	h.settle()
	h.tt.Frame()
	h.tt.Frame()
	return h
}

func find(t *testing.T, h *harness, s string) ui.Rect {
	t.Helper()
	r, ok := h.tt.Find(s)
	if !ok {
		t.Fatalf("%q not found; texts %q", s, h.tt.Texts())
	}
	return r
}

func near(a, b float32) bool { return math.Abs(float64(a-b)) < 1 }

// Owner's report (1.0.7): Lihat and Ping moved per row. Now every row's
// Lihat sits at the same place, BPH (no Ping) included, Ping kadiv is in
// ⋯, and the facts start at the same x on every row.
func TestMonitorRowsLineUp(t *testing.T) {
	h := monitorHarness(t, 1440, 1000)
	bph := find(t, h, "Lihat BPH")
	humas := find(t, h, "Lihat Humas")
	psdm := find(t, h, "Lihat Pengembangan Sumber Daya Mahasiswa")
	if !near(bph.X, humas.X) || !near(bph.W, humas.W) || !near(humas.X, psdm.X) {
		t.Fatalf("Lihat moves: BPH %+v, Humas %+v, PSDM %+v", bph, humas, psdm)
	}
	h.dontWant("Ping kadiv Humas")
	more := find(t, h, "Lainnya untuk Humas")
	if _, ok := h.tt.Find("Lainnya untuk BPH"); ok {
		t.Fatal("BPH has a ⋯ with nothing in it")
	}
	if more.X < humas.X+humas.W {
		t.Fatalf("⋯ %+v is not right of Lihat %+v", more, humas)
	}
	h.click("Lainnya untuk Humas")
	h.tt.Frame()
	find(t, h, "Ping kadiv Humas")
	if h.app.monitoring.opening != id.Nil || h.app.router.Path() != PathPemantauan {
		t.Fatalf("⋯ opened the division: opening %v, path %q", h.app.monitoring.opening, h.app.router.Path())
	}
	// The facts' columns: SOP starts at the same x on every row.
	a := find(t, h, "Belum ada")
	b := find(t, h, "3 temuan, 2 perlu tinjau")
	if !near(a.X, b.X) {
		t.Fatalf("SOP column moves: %+v vs %+v", a, b)
	}
	find(t, h, "Rapat terakhir")
}

// At 1024, 768 and 390 each division is a card with the same rule: Lihat
// the whole width, Ping kadiv in ⋯, inside the window.
func TestMonitorRowsStackWhenNarrow(t *testing.T) {
	for _, s := range []struct{ w, h int }{{1024, 2000}, {768, 2000}, {390, 2400}} {
		h := monitorHarness(t, s.w, s.h)
		bph := find(t, h, "Lihat BPH")
		humas := find(t, h, "Lihat Humas")
		if !near(bph.W, humas.W) || !near(bph.X, humas.X) {
			t.Fatalf("%d: Lihat differs: %+v vs %+v", s.w, bph, humas)
		}
		if humas.X+humas.W > float32(s.w) || humas.W < 150 {
			t.Fatalf("%d: Lihat %+v is not the card's width", s.w, humas)
		}
		find(t, h, "Lainnya untuk Humas")
	}
}

// On a phone the ⋯ menu is a sheet from the bottom.
func TestRowMenuIsSheetOnPhone(t *testing.T) {
	h := monitorHarness(t, 390, 2400)
	h.click("Lainnya untuk Humas")
	h.settle()
	h.tt.Frame()
	ping := find(t, h, "Ping kadiv Humas")
	find(t, h, "Tutup")
	if ping.Y < 2400/2 || ping.W < 300 {
		t.Fatalf("Ping kadiv at %+v; want a sheet at the bottom, the whole width", ping)
	}
}
