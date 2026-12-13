package appui

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// sweepWidths are the widths the owner checks the app at (1.0.1): two
// phones (and a big one), a tablet, a small and a usual laptop; the
// medium widths of the 1.0.7 report (900, 1100), where the window is a
// desktop's but narrow; and both sides of the phone layout's gap (#108:
// phone below 768, desktop from 800).
var sweepWidths = [][2]int{{360, 740}, {390, 844}, {430, 932}, {767, 1024}, {768, 1024}, {800, 1024}, {900, 800}, {1024, 768}, {1100, 800}, {1440, 900}}

// sweepRoute is a page of the sweep: open puts the app on it.
type sweepRoute struct {
	name string
	open func(h *harness)
}

func sweepRoutes() []sweepRoute {
	nav := func(path string) func(*harness) {
		return func(h *harness) {
			h.app.selectSpace(h.app.access.spaces[0].ID)
			h.app.navigate(path)
		}
	}
	routes := []sweepRoute{
		{"untukku", nav(PathUntukku)},
		{"board-kosong", func(h *harness) {
			h.app.selectSpace(h.app.access.spaces[0].ID)
			h.app.chrome.tab = "Board tugas"
			h.app.tasks = tasksUIState{scope: h.app.selectedSpaceID(), loaded: true}
			h.app.navigate(PathSpaces)
		}},
		{"board", func(h *harness) {
			h.app.selectSpace(h.app.access.spaces[0].ID)
			h.app.chrome.tab = "Board tugas"
			h.app.tasks = tasksUIState{scope: h.app.selectedSpaceID(), loaded: true, items: []api.Task{
				{ID: id.New(), Title: "Desain Lesson Learned untuk unggahan Instagram minggu depan", Category: "Desain", Assignee: api.PersonRef{DisplayName: "Ani Wulandari"}, Progress: api.TaskDoing},
				{ID: id.New(), Title: "Konsep Mingper 11", Category: "Konten", Assignee: api.PersonRef{DisplayName: "PJ Humas"}, Progress: api.TaskTodo},
			}}
			h.app.navigate(PathSpaces)
		}},
		{"beranda", func(h *harness) {
			h.app.selectSpace(h.app.access.spaces[0].ID)
			h.app.chrome.tab = "Beranda"
			h.app.navigate(PathSpaces)
		}},
		{"anggota", func(h *harness) {
			h.app.selectSpace(h.app.access.spaces[0].ID)
			h.app.chrome.tab = "Anggota"
			h.app.navigate(PathSpaces)
		}},
		{"space-saya", func(h *harness) {
			h.app.selectSpace(id.Nil)
			h.app.navigate(PathSpaces)
		}},
		{"medhum", func(h *harness) {
			for _, s := range h.app.access.spaces {
				if s.Kind == api.SpaceShared {
					h.app.selectSpace(s.ID)
				}
			}
			h.app.navigate(PathMedhum)
		}},
		{"reminder", nav(PathReminder)},
		// Organisasi is the admin account's (its own harness).
		{"organisasi", func(h *harness) { h.app.router.Replace(PathOrganisasi) }},
		{"arsip", nav(PathArsip)},
		{"panduan", nav(PathPanduan)},
	}
	for _, tab := range []string{"Akun", "Perangkat", "Tampilan", "Sinkronisasi", "Space", "WhatsApp", "Pengingat", "Command", "Aktivitas", "Status layanan", "Darurat", "Tentang"} {
		routes = append(routes, sweepRoute{"pengaturan-" + strings.ToLower(strings.ReplaceAll(tab, " ", "-")), func(h *harness) {
			h.app.selectSpace(h.app.access.spaces[0].ID)
			h.app.chrome.settingsDetail = true
			h.app.chrome.settingsTab = tab
			h.app.navigate(PathPengaturan)
		}})
	}
	return routes
}

// sweepProblems lists what the frame draws past the window's edges, or
// squeezed: a text cut by the window's right edge (no page puts words
// against it on purpose), a text narrower than a few letters and taller
// than wide.
func sweepProblems(h *harness, w, hgt int) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range h.tt.Texts() {
		if seen[s] || utf8.RuneCountInString(s) < 4 {
			continue
		}
		seen[s] = true
		r, ok := h.tt.Find(s)
		if !ok || r.W == 0 || r.H == 0 || r.Y >= float32(hgt)-4 {
			continue
		}
		// A row that scrolls sideways (the board's columns, the Space
		// tabs) shows the start of its next item at the window's edge on
		// purpose: what starts in its last 60 px is that peek.
		peek := r.X > float32(w)-60
		switch {
		case r.X < 0 || r.X+r.W > float32(w)+0.5:
			out = append(out, fmt.Sprintf("%q outside the window at %+v", s, r))
		case r.X+r.W >= float32(w)-0.5 && r.X > 0.5 && r.H <= 48 && !peek:
			// A line of text cut by the window: nothing is meant to touch
			// its edge but areas and panels, taller than a line.
			out = append(out, fmt.Sprintf("%q cut at the right edge at %+v", s, r))
		// A one-line tab cut by the left of a row scrolled sideways (the
		// Space tabs scrolled to Anggota) is no taller than a line.
		case utf8.RuneCountInString(s) >= 10 && r.W < 40 && r.H > 2*r.W && r.H > 48 && r.Y > 0 && !peek,
			// A sentence in a column of a few letters ("Pilih perint-ah").
			utf8.RuneCountInString(s) >= 30 && r.W < 90 && r.H > 60 && r.Y > 0 && !peek:
			out = append(out, fmt.Sprintf("%q squeezed to %+v", s, r))
		}
	}
	return out
}

// The owner's 1.0.1 report: Space is not responsive; the board's empty
// card clipped its picture. Every main page at every width of the sweep
// keeps its words inside the window. SPACE_UI_CAPTURE_DIR keeps a picture
// of each.
func TestResponsiveSweep(t *testing.T) {
	for _, size := range sweepWidths {
		for _, route := range sweepRoutes() {
			name := fmt.Sprintf("%d/%s", size[0], route.name)
			if route.name == "organisasi" {
				h, _ := organizationHarness(t)
				h.tt.SetSize(size[0], size[1])
				route.open(h)
				h.tt.Advance(400 * time.Millisecond)
				h.tt.Frame()
				for _, p := range sweepProblems(h, size[0], size[1]) {
					t.Errorf("%s: %s", name, p)
				}
				captureNativeUI(t, h, fmt.Sprintf("sweep-%04d-%s", size[0], route.name))
				continue
			}
			h := redesignHarness(t)
			h.app.access.spaces = append(h.app.access.spaces, api.Space{ID: id.New(), PeriodID: h.app.periodID, Name: "Medhum", Kind: api.SpaceShared, Divisions: h.app.access.spaces[0].Divisions, Roles: h.app.access.spaces[0].Roles, Capabilities: h.app.access.spaces[0].Capabilities})
			h.app.access.loading, h.app.access.err = false, ""
			h.app.DeviceSettings = (&BrowserNotifications{Permission: func() string { return BrowserPermissionDefault }}).View
			h.tt.SetSize(size[0], size[1])
			route.open(h)
			h.tt.Advance(400 * time.Millisecond)
			h.tt.Frame()
			h.tt.Advance(400 * time.Millisecond)
			h.tt.Frame()
			for _, p := range sweepProblems(h, size[0], size[1]) {
				t.Errorf("%s: %s", name, p)
			}
			captureNativeUI(t, h, fmt.Sprintf("sweep-%04d-%s", size[0], route.name))
		}
	}
}

// The owner's 1.0.1 report: the board's empty card clipped its picture
// (Belum mulai / Dikerjakan / Perlu tinjauan / Selesai, cut to "Belum…",
// lines past their cards). From a tablet to a laptop the picture's four
// columns stay inside it, it stays inside the window, and the words do
// not run under it; a phone leaves the picture out.
func TestBoardEmptyPictureFits(t *testing.T) {
	for _, size := range sweepWidths {
		h := redesignHarness(t)
		h.tt.SetSize(size[0], size[1])
		h.app.selectSpace(h.app.access.spaces[0].ID)
		h.app.chrome.tab = "Board tugas"
		h.app.tasks = tasksUIState{scope: h.app.selectedSpaceID(), loaded: true}
		h.app.navigate(PathSpaces)
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
		h.want("Belum ada tugas")
		frame, ok := h.tt.Find("Ilustrasi board")
		if size[0] < mobileMaxWidth {
			if ok && frame.W > 0 {
				t.Errorf("%d: a picture on a phone at %+v", size[0], frame)
			}
			continue
		}
		if !ok || frame.W < 200 || frame.X < 0 || frame.X+frame.W > float32(size[0]) {
			t.Fatalf("%d: picture at %+v (%v)", size[0], frame, ok)
		}
		for _, col := range []string{"Belum mulai", "Dikerjakan", "Perlu tinjauan", "Selesai"} {
			r, ok := h.tt.Find(col) // the picture's, above the board's columns
			if !ok || r.W == 0 || r.X < frame.X || r.X+r.W > frame.X+frame.W || r.Y < frame.Y || r.Y+r.H > frame.Y+frame.H {
				t.Errorf("%d: %q at %+v, outside the picture %+v", size[0], col, r, frame)
			}
			// Whole: on one line as wide as it is drawn alone, or wrapped
			// to two, never cut to "Belum…".
			nat := naturalTextSize(col, 10)
			if r.W < nat.W-1 && r.H < 1.5*nat.H {
				t.Errorf("%d: %q cut to %+v (whole it is %+v)", size[0], col, r, nat)
			}
		}
		title, _ := h.tt.Find("Belum ada tugas")
		beside := title.X >= frame.X+frame.W
		under := title.Y >= frame.Y+frame.H
		if !beside && !under {
			t.Errorf("%d: the title %+v runs into the picture %+v", size[0], title, frame)
		}
		captureNativeUI(t, h, fmt.Sprintf("board-kosong-%04d", size[0]))
	}
}

// naturalTextSize is the box of s drawn alone at size, with room to spare.
func naturalTextSize(s string, size float32) ui.Rect {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Children(func() { ui.Text(c, s).FontSize(size) })
	}, 800, 200)
	tt.Frame()
	r, _ := tt.Find(s)
	return r
}

// A row whose control goes under its label on a narrow page kept the
// label's 180 px basis as a height: a blank between the words and the
// choices (Hari pengingat, Pusat darurat's steps), under 1100 px.
func TestStackedSettingRowHasNoBlank(t *testing.T) {
	settingsPage.query, settingsPage.words = "", nil
	for _, w := range []int{360, 768, 1024} {
		tt := ui.NewTester(func(c *ui.Context) {
			SettingsLayout(c, "Pengingat", "Halaman uji.", nil, nil, func() {
				SettingSection(c, "Jadwal", "", func() {
					SettingRow(c, "Hari pengingat", "Sebelum dan pada hari tenggat.", func() {
						for _, d := range []string{"H-3", "H-2", "H-1", "Hari H"} {
							SettingButton(c, d, "")
						}
					})
				})
			})
		}, w, 800)
		tt.Frame()
		desc, _ := tt.Find("Sebelum dan pada hari tenggat.")
		first, _ := tt.Find("H-3")
		if gap := first.Y - (desc.Y + desc.H); gap < 0 || gap > 30 {
			t.Errorf("%d: %v px between the description %+v and the choices %+v", w, gap, desc, first)
		}
	}
}
