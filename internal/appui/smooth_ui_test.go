package appui

import (
	"fmt"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// The owner's 1.0.7 report, at the medium widths a narrowed laptop window
// has: what wrapped, squeezed or slid out of view. Each case is checked at
// every width of the sweep where the desktop layout shows.
var mediumWidths = []int{768, 900, 1024, 1100, 1440}

func (h *harness) frames() {
	for range 3 {
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
	}
}

func medhumHarness(t *testing.T, w int) (*harness, api.Space) {
	h := redesignHarness(t)
	base := h.app.access.spaces[0]
	sp := api.Space{ID: id.New(), PeriodID: h.app.periodID, Name: "Medhum", Code: "medhum", Kind: api.SpaceShared, Divisions: base.Divisions, Roles: base.Roles, Capabilities: base.Capabilities}
	h.app.access.spaces = append(h.app.access.spaces, sp)
	h.app.access.loading, h.app.access.err = false, ""
	h.tt.SetSize(w, 900)
	h.app.selectSpace(sp.ID)
	h.app.chrome.tab = medhumSpaceTab
	h.app.navigate(PathSpaces)
	return h, sp
}

// Panduan's role filter stays on one line: a segmented control that
// scrolls, never two rows.
func TestPanduanRolesOneLine(t *testing.T) {
	for _, w := range mediumWidths {
		h := redesignHarness(t)
		h.tt.SetSize(w, 900)
		h.app.navigate(PathPanduan)
		h.frames()
		first, ok1 := h.tt.Find("Anggota")
		last, ok2 := h.tt.Find("Kadiv")
		mid, ok3 := h.tt.Find("Wakil kadiv (45)")
		if !ok1 || !ok2 || !ok3 {
			t.Fatalf("%d: roles not shown (%v %v %v)", w, ok1, ok3, ok2)
		}
		if mid.Y != first.Y || last.Y != first.Y {
			t.Errorf("%d: the roles wrap: %+v %+v %+v", w, first, mid, last)
		}
		if mid.H > 40 { // the button, one line high
			t.Errorf("%d: %q on two lines at %+v", w, "Wakil kadiv (45)", mid)
		}
	}
}

// Konten's five sub-tabs stay on one line that scrolls, and its stage tiles
// are compact: one line of label each, never cut short, never two columns
// of tall cards.
func TestMedhumTabsAndTilesCompact(t *testing.T) {
	for _, w := range append([]int{390}, mediumWidths...) {
		h, sp := medhumHarness(t, w)
		h.app.medhum = medhumState{space: sp.ID, loaded: true}
		h.frames()
		row, ok := h.tt.Find("Sub-tab Medhum")
		if !ok {
			t.Fatalf("%d: no sub-tab row", w)
		}
		if row.H > 60 {
			t.Errorf("%d: the sub-tabs take %v px: they wrap", w, row.H)
		}
		first, _ := h.tt.Find("Daftar konten")
		for _, label := range []string{"Kalender posting", "Broadcast masuk", "Sumber dan sinkron", "Aturan jam"} {
			if r, ok := h.tt.Find(label); ok && r.W > 0 && (r.Y-first.Y > 2 || first.Y-r.Y > 2) {
				t.Errorf("%d: %q on another line (%+v, first %+v)", w, label, r, first)
			}
		}
		if w < mobileMaxWidth {
			// A phone shows one bar with the stages as chips (#108),
			// each name whole.
			flow, ok := h.tt.Find("Alur konten")
			if !ok || flow.X+flow.W > float32(w)+.5 {
				t.Errorf("%d: the flow card at %+v", w, flow)
			}
			for _, label := range medhumStageShort {
				r, ok := h.tt.Find(label)
				if nat := naturalTextSize(label, 12); !ok || r.W < nat.W-1 {
					t.Errorf("%d: chip %q cut to %+v (whole %+v)", w, label, r, nat)
				}
			}
			continue
		}
		tiles, ok := h.tt.Find("Jumlah konten per tahap")
		if !ok || tiles.H > 90 || tiles.X+tiles.W > float32(w)+.5 {
			t.Errorf("%d: stage tiles at %+v: not one compact row", w, tiles)
		}
		for _, label := range []string{"Konsep belum masuk", "Bukti perlu tinjauan", "Terposting bulan ini"} {
			r, ok := h.tt.Find(label)
			nat := naturalTextSize(label, 12)
			if ok && r.X+nat.W > float32(w)-24 {
				continue // scrolled past the edge, to see by scrolling
			}
			if !ok || r.W < nat.W-1 {
				t.Errorf("%d: %q cut to %+v (whole %+v)", w, label, r, nat)
			}
		}
	}
}

// Counters never show 0 for "not loaded yet": Konten's tiles and the
// members chip show a skeleton until their numbers come.
func TestCountersNotZeroBeforeLoad(t *testing.T) {
	h, sp := medhumHarness(t, 1440)
	h.app.medhum = medhumState{space: sp.ID, loading: true}
	h.frames()
	if h.tt.HasText("0") {
		for _, s := range h.tt.Texts() {
			if s == "0" {
				t.Fatalf("a 0 while Konten loads: %q", h.tt.Texts())
			}
		}
	}
	h.app.medhum.loading, h.app.medhum.loaded = false, true
	h.frames()
	if !h.tt.HasText("0") {
		t.Fatal("loaded and empty: the tiles should count 0")
	}

	h = redesignHarness(t)
	h.app.selectSpace(h.app.access.spaces[0].ID)
	h.app.chrome.tab = "Board tugas"
	h.app.navigate(PathSpaces)
	h.app.access.members = memberManagementState{}
	h.app.chrome.members = headerMembersState{space: h.app.selectedSpaceID(), loading: true}
	h.tt.Frame()
	if h.tt.HasText("0 anggota") || h.tt.HasText("Anggota Space") && h.tt.HasText(" anggota") {
		t.Fatalf("the chip counts before its people load: %q", h.tt.Texts())
	}
}

// Going back to a Space (here: back to the account's own tasks) shows
// what it had, at once, and refreshes behind it: no skeleton between.
func TestSpaceSwitchKeepsLastTasks(t *testing.T) {
	h, f := taskHarness(t)
	if !h.app.tasks.loaded || len(h.app.tasks.items) != 1 {
		t.Fatal("fixture tasks not loaded")
	}
	first := h.app.periodID
	h.app.periodID = id.New() // another scope, never opened
	h.app.ensureTasks(true)
	if h.app.tasks.loaded && !h.app.tasks.stale {
		t.Fatal("a scope never opened shows another's tasks")
	}
	if h.app.tasks.stale {
		t.Fatal("a scope never opened has nothing to keep")
	}
	h.settle()
	gate := make(chan struct{})
	f.listGate = gate
	calls := f.listCalls
	h.app.periodID = first
	h.app.ensureTasks(true)
	if !h.app.tasks.loaded || !h.app.tasks.stale || len(h.app.tasks.items) != 1 || h.app.tasks.items[0].Title != "Poster" {
		t.Fatalf("back: loaded %v stale %v items %v", h.app.tasks.loaded, h.app.tasks.stale, h.app.tasks.items)
	}
	if !h.app.tasks.loading {
		t.Fatal("the kept tasks are not refreshed")
	}
	f.items[0].Title = "Poster baru"
	close(gate)
	h.settle()
	if f.listCalls != calls+1 || h.app.tasks.stale || h.app.tasks.items[0].Title != "Poster baru" {
		t.Fatalf("after the refresh: calls %d stale %v items %v", f.listCalls-calls, h.app.tasks.stale, h.app.tasks.items)
	}
}

// The sync pill stands at the same place whatever the title, and keeps
// its width as the time changes.
func TestSyncPillStaysPut(t *testing.T) {
	h := redesignHarness(t)
	h.tt.SetSize(1440, 900)
	at := func(path string) (x, w float32) {
		h.app.selectSpace(h.app.access.spaces[0].ID)
		h.app.navigate(path)
		h.frames()
		r, ok := h.tt.Find("Terhubung")
		if !ok {
			t.Fatalf("%s: no sync pill", path)
		}
		return r.X, r.W
	}
	x1, w1 := at(PathUntukku)
	x2, w2 := at(PathPengaturan)
	x3, w3 := at(PathPanduan)
	if x1 != x2 || x2 != x3 || w1 != w2 || w2 != w3 {
		t.Errorf("the pill moves: %v/%v, %v/%v, %v/%v", x1, w1, x2, w2, x3, w3)
	}
	if w1 != syncPillWidth {
		t.Errorf("pill %v wide, want %v", w1, syncPillWidth)
	}
	// The widest text it holds fits.
	if nat := naturalTextSize("Tersinkron · 23.59", 12); nat.W+7+6+20 > syncPillWidth {
		t.Errorf("\"Tersinkron · 23.59\" (%v) does not fit %v", nat.W, syncPillWidth)
	}
}

// A tab picked from elsewhere (quick navigation, a link) comes into the
// tab row's view instead of staying past its right edge.
func TestActiveSpaceTabInView(t *testing.T) {
	for _, w := range []int{768, 900, 1100} {
		h := redesignHarness(t)
		h.tt.SetSize(w, 900)
		h.app.selectSpace(h.app.access.spaces[0].ID)
		h.app.chrome.tab = "Beranda"
		h.app.navigate(PathSpaces)
		h.frames()
		tabs := h.app.spaceTabsVisible(h.app.selectedSpace())
		last := tabs[len(tabs)-1].title
		h.app.chrome.tab = last
		h.frames()
		strip, _ := h.tt.Find("Tab space")
		var r = struct{ X, W float32 }{}
		found := false
		for _, s := range []string{last} {
			if b, ok := h.tt.Find(s); ok {
				r.X, r.W, found = b.X, b.W, true
			}
		}
		if !found || r.X < strip.X-.5 || r.X+r.W > strip.X+strip.W+.5 {
			t.Errorf("%d: the active tab %q at x %v w %v, outside the row %+v", w, last, r.X, r.W, strip)
		}
	}
}

// The members page of a division with nobody yet keeps its hints whole
// ("NIM ke email kampus / NIM@mail.unej.ac.id" went one letter a line).
func TestMembersEmptyHintsWhole(t *testing.T) {
	for _, w := range append([]int{390}, mediumWidths...) {
		h := redesignHarness(t)
		h.tt.SetSize(w, 900)
		h.app.selectSpace(h.app.access.spaces[0].ID)
		h.app.chrome.tab = "Anggota"
		h.app.navigate(PathSpaces)
		h.frames()
		m := &h.app.access.members
		m.loaded, m.loading, m.members = true, false, []api.Member{}
		h.frames()
		for _, s := range []string{"NIM ke email kampus", "NIM@" + api.StudentEmailDomain} {
			r, ok := h.tt.Find(s)
			if !ok {
				t.Fatalf("%d: %q not shown", w, s)
			}
			if r.W < 90 || r.H > 40 {
				t.Errorf("%d: %q squeezed to %+v", w, s, r)
			}
		}
		captureNativeUI(t, h, fmt.Sprintf("anggota-kosong-%04d", w))
	}
}
