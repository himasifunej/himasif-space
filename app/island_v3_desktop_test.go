//go:build !js

package main

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/appui"
	"github.com/himasifunej/himasif-space/internal/island"
)

// #127: Muse's last action leads, then the meeting timer, a sync or an
// upload, music; the circle beside is only the timer's or the music's.
func TestIslandLiveOrder(t *testing.T) {
	all := islandLive(true, true, "upload", true, false)
	if want := []island.Scene{island.SceneMuse, island.SceneTimer, island.SceneUpload, island.SceneMedia}; !slices.Equal(all, want) {
		t.Fatalf("order %v, want %v", all, want)
	}
	if s := islandSecond(all, 1); s != island.SceneTimer {
		t.Errorf("second %v", s)
	}
	swapped := islandLive(false, true, "sync", true, true)
	if want := []island.Scene{island.SceneMedia, island.SceneSync, island.SceneTimer}; !slices.Equal(swapped, want) {
		t.Fatalf("swapped %v, want %v", swapped, want)
	}
	if s := islandSecond(swapped, 1); s != island.SceneTimer {
		t.Errorf("second after the swap %v", s)
	}
	if s := islandSecond(islandLive(true, false, "sync", false, false), 1); s != island.SceneIdle {
		t.Errorf("a circle for %v", s)
	}
	if live := islandLive(false, false, "", false, true); len(live) != 0 {
		t.Errorf("nothing going on: %v", live)
	}
}

// Ace hides at rest only when kept on screen, set to hide, with nothing
// unread and not dragged.
func TestIslandCanHide(t *testing.T) {
	prefs, _ := loadDevicePreferences(nil)
	if !islandCanHide(prefs, true, 0, false) {
		t.Fatal("the default (eyes peeking) does not hide")
	}
	for name, ok := range map[string]bool{
		"details open": islandCanHide(prefs, false, 0, false),
		"unread":       islandCanHide(prefs, true, 2, false),
		"dragged":      islandCanHide(prefs, true, 0, true),
	} {
		if ok {
			t.Errorf("%s: hides", name)
		}
	}
	none := prefs
	none.IslandHide = "tidak"
	off := prefs
	off.IslandAlwaysOn = false
	if islandCanHide(none, true, 0, false) || islandCanHide(off, true, 0, false) {
		t.Error("hides though set not to, or not kept on screen")
	}
}

// Senyapkan 1 jam holds device notices as the quiet hours do, for an hour.
func TestIslandMuteHoldsNotices(t *testing.T) {
	prefs, _ := loadDevicePreferences(nil)
	d := &desktopDevice{prefs: prefs}
	now := time.Date(2026, 12, 12, 3, 0, 0, 0, time.UTC) // 10.00 WIB
	ace := aceDevice{d}
	if ace.Quiet(now) {
		t.Fatal("quiet before muting")
	}
	d.islandMute.Store(now.Add(islandMuteFor).UnixNano())
	if !ace.Quiet(now.Add(59 * time.Minute)) {
		t.Error("not quiet while muted")
	}
	if ace.Quiet(now.Add(61 * time.Minute)) {
		t.Error("still quiet after the hour")
	}
}

func v3Presenter(t *testing.T) *islandPresenter {
	t.Helper()
	prefs, _ := loadDevicePreferences(nil)
	d := &desktopDevice{root: t.TempDir(), prefs: prefs}
	d.notificationPrefs.Store(prefs)
	p := &islandPresenter{d: d}
	d.island = p
	islandPaletteFor(devicePreferences{IslandTheme: islandThemeBlack}, nil).use()
	return p
}

func v3Frame() islandFrame {
	return islandFrame{
		day: appui.IslandDay{Date: "Sab 12 Des", Count: 3, Lines: []appui.IslandDayLine{
			{Kind: "task", Title: "Desain poster Dies Natalis", When: "lewat tenggat", Late: true},
			{Kind: "meeting", Title: "Rapat Divisi Mediatek", When: "14.00"},
			{Kind: "reminder", Title: "Kirim notulen", When: "hari ini"},
		}},
		quick: []appui.IslandQuick{
			{Key: "task", Label: "Tugas baru", Icon: "plus", Enabled: true},
			{Key: "ping", Label: "Kirim ping", Icon: "send", Enabled: true},
			{Key: "reminder", Label: "Pengingat", Icon: "bell", Enabled: true},
			{Key: "untukku", Label: "Untukku", Icon: "home", Enabled: true},
		},
	}
}

// v3Notch draws a notch g hanging lift DIP above the top of a strip of
// desktop, with its shoulders, Ace's eyes and fn's content, as view does.
func v3Notch(c *ui.Context, s island.Scene, expanded bool, g [3]float64, lift float64, fn func()) {
	const ox = 16
	w, h, r := float32(g[0]), float32(g[1]), float32(g[2])
	cut := islandNotchCut(islandShape(g, 0), ox, lift)
	r = float32(cut.Radius)
	radii := []float32{r}
	if cut.Square > 0 {
		radii = []float32{0, 0, r, r}
	}
	ui.Box(c).Size(w+2*ox, float32(max(64, g[1]+lift+16))).Background(ui.RGB(96, 110, 140)).Children(func() {
		islandNotchBody(c, ox, float32(lift), w, h, cut, islandInk)
		ui.Box(c).Absolute().Left(ox).Top(float32(lift)).Size(w, h).Radius(radii...).TextColor(islandText).Clip().Children(func() {
			ex, ey := island.EyesAt(s, expanded, g[0], g[1])
			eyeH := float32(island.EyeHeight)
			switch {
			case lift < 0:
				ey, eyeH = (g[1]-lift)/2, 9
			case s == island.SceneIdle && !expanded && fn == nil:
				ex -= islandClockRoom / 2
			}
			if h >= 12 {
				for _, side := range []float64{-1, 1} {
					tiredEye(c, float32(ex+side*(island.EyePair-island.EyeWidth)/2), float32(ey), island.EyeWidth, eyeH, 0, 0)
				}
			}
			switch {
			case fn != nil:
				left := float32(island.ContentLeft(s, expanded))
				box := ui.Box(c).Absolute().Left(left).Top(0).Width(w - left - 16).Height(h)
				if expanded {
					box = ui.Box(c).Absolute().Left(left).Top(24).Width(w - left - 28).Height(h - 24)
				}
				box.Children(fn)
			case s == island.SceneIdle && lift == 0 && h >= 12:
				ui.Box(c).Absolute().Left(float32(ex) + island.EyePair/2 + 8).Top(0).Height(h).Center().Children(func() {
					ui.Text(c, "07.55").FontSize(13).FontWeight(600).FontFeatures("tnum").TextColor(islandMuted)
				})
			}
		})
	})
}

// The carousel (option D): Hari ini without music, its "+" to Aksi cepat;
// Musik leads while something plays, with the mic to the lyrics, and the
// dots page through.
func TestIslandCarousel(t *testing.T) {
	p := v3Presenter(t)
	f := v3Frame()
	now := time.Date(2026, 12, 12, 0, 55, 0, 0, time.UTC)
	g := island.OpenGeometry(island.OpenCard)
	tt := ui.NewTester(func(c *ui.Context) {
		v3Notch(c, island.SceneIdle, true, g, 0, func() { p.carousel(c, f, now, true) })
	}, 600, 240)
	tt.Frame()
	for _, want := range []string{"Hari ini · 3 hal", "Desain poster Dies Natalis", "lewat tenggat", "Buka Untukku"} {
		if !tt.HasText(want) {
			t.Fatalf("Hari ini without %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Aksi cepat"); err != nil { // the "+"
		t.Fatal(err)
	}
	if !p.actions.Expanded {
		t.Fatal(`the "+" did not open Aksi cepat`)
	}
	// Music playing: Musik is a widget too, first, with the mic.
	p.actions.Reset()
	p.pages.Reset()
	f.hasMedia, f.media = true, islandMedia{Title: "Lagu Uji", Artist: "Artis Dummy", App: "Spotify", Playing: true}
	tt.Frame()
	for _, want := range []string{"Musik", "Lagu Uji", "Lirik"} {
		if !tt.HasText(want) {
			t.Fatalf("Musik without %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Lirik"); err != nil {
		t.Fatal(err)
	}
	if !p.lyrics {
		t.Fatal("the mic did not turn the lyrics on")
	}
	p.lyrics = false
	if err := tt.Click("Hari ini"); err != nil { // its dot
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Kirim notulen") {
		t.Fatalf("the dot did not go to Hari ini: %q", tt.Texts())
	}
	// Music stopping keeps the widget chosen.
	f.hasMedia = false
	tt.Frame()
	if !tt.HasText("Kirim notulen") {
		t.Fatalf("music stopping moved the carousel: %q", tt.Texts())
	}
}

// Aksi cepat (option D, C's row): the quick actions and Senyap, which
// mutes; its X closes it.
func TestIslandActionsRow(t *testing.T) {
	p := v3Presenter(t)
	f := v3Frame()
	now := time.Date(2026, 12, 12, 0, 55, 0, 0, time.UTC)
	p.openActions()
	g := island.OpenGeometry(island.OpenActions)
	tt := ui.NewTester(func(c *ui.Context) {
		v3Notch(c, island.SceneIdle, true, g, 0, func() { p.actionsWidget(c, f, now) })
	}, 460, 120)
	tt.Frame()
	for _, want := range []string{"Aksi cepat", "Tugas", "Ping", "Ingatkan", "Untukku", "Senyap"} {
		if !tt.HasText(want) {
			t.Fatalf("Aksi cepat without %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Senyap"); err != nil {
		t.Fatal(err)
	}
	if on, _ := p.d.muted(now.Add(time.Minute)); !on {
		t.Fatal("Senyap did not mute")
	}
	p.d.islandMute.Store(0)
	if err := tt.Click("Tutup Aksi cepat"); err != nil {
		t.Fatal(err)
	}
	if p.actions.Expanded {
		t.Fatal("the X did not close Aksi cepat")
	}
}

// Muse's card: what it did and Batalkan with its ring; what came of
// Batalkan instead, once done.
func TestIslandMuseCard(t *testing.T) {
	p := v3Presenter(t)
	now := time.Date(2026, 12, 12, 0, 55, 0, 0, time.UTC)
	m := appui.IslandMuse{Title: "Baru dilakukan Muse", Summary: "Membuat 3 tugas dari notulen rapat", Seen: now.Add(-3 * time.Second)}
	g := island.NotchGeometry(island.SceneMuse, false)
	tt := ui.NewTester(func(c *ui.Context) {
		v3Notch(c, island.SceneMuse, false, g, 0, func() { p.museCard(c, m, now) })
	}, 460, 100)
	tt.Frame()
	for _, want := range []string{"Baru dilakukan Muse", "Membuat 3 tugas dari notulen rapat", "Batalkan"} {
		if !tt.HasText(want) {
			t.Fatalf("card without %q: %q", want, tt.Texts())
		}
	}
	m.Message = "Dibatalkan"
	tt.Frame()
	if tt.HasText("Batalkan") || !tt.HasText("Dibatalkan") {
		t.Fatalf("after Batalkan: %q", tt.Texts())
	}
}

// Each state of the notch, in Hitam; SPACE_UI_CAPTURE_DIR keeps them
// (docs/screenshots/127-pulau-ace-v3).
func TestIslandV3Pictures(t *testing.T) {
	p := v3Presenter(t)
	f := v3Frame()
	now := time.Date(2026, 12, 12, 0, 55, 0, 0, time.UTC)
	shot := func(w, h int, fn func(c *ui.Context)) image.Image {
		tt := ui.NewTester(fn, w, h)
		tt.Frame()
		return cloneImage(tt.Image())
	}
	peek, peekTop := island.HiddenGeometry(island.HidePeek)
	line, lineTop := island.HiddenGeometry(island.HideLine)
	open := island.NotchGeometry(island.SceneIdle, true)
	states := map[string]image.Image{
		"1-mata-mengintip": shot(128, 64, func(c *ui.Context) { v3Notch(c, island.SceneIdle, false, peek, peekTop, nil) }),
		"2-garis-tipis":    shot(104, 64, func(c *ui.Context) { v3Notch(c, island.SceneIdle, false, line, lineTop, nil) }),
		"3-diam-jam": shot(208, 64, func(c *ui.Context) {
			v3Notch(c, island.SceneIdle, false, island.NotchGeometry(island.SceneIdle, false), 0, nil)
		}),
		"4-aksi-cepat": shot(592, 212, func(c *ui.Context) {
			p.pages.Go(island.PageActions)
			v3Notch(c, island.SceneIdle, true, open, 0, func() { p.carousel(c, f, now, true) })
		}),
		"5-hari-ini": shot(592, 212, func(c *ui.Context) {
			p.pages.Go(island.PageToday)
			v3Notch(c, island.SceneIdle, true, open, 0, func() { p.carousel(c, f, now, true) })
		}),
		"6-musik": shot(592, 212, func(c *ui.Context) {
			mf := f
			mf.hasMedia, mf.media = true, islandMedia{Title: "Lagu Uji", Artist: "Artis Dummy", App: "Spotify", Playing: true}
			p.pages.Go(island.PageMusic)
			v3Notch(c, island.SceneMedia, true, open, 0, func() { p.carousel(c, mf, now, true) })
		}),
		"7-muse": shot(452, 80, func(c *ui.Context) {
			m := appui.IslandMuse{Title: "Baru dilakukan Muse", Summary: "Membuat 3 tugas dari notulen rapat", Seen: now.Add(-3 * time.Second)}
			v3Notch(c, island.SceneMuse, false, island.NotchGeometry(island.SceneMuse, false), 0, func() { p.museCard(c, m, now) })
		}),
		"8-sinkron": shot(312, 64, func(c *ui.Context) {
			v3Notch(c, island.SceneSync, false, island.NotchGeometry(island.SceneSync, false), 0, func() {
				p.activity(c, appui.IslandActivity{Kind: "sync", Title: "Menyinkronkan 3 perubahan"}, now, true)
			})
		}),
		"9-unggah": shot(352, 64, func(c *ui.Context) {
			v3Notch(c, island.SceneUpload, false, island.NotchGeometry(island.SceneUpload, false), 0, func() {
				p.activity(c, appui.IslandActivity{Kind: "upload", Title: "notulen-rapat.pdf 64%"}, now, true)
			})
		}),
	}
	for name, m := range states {
		if m.Bounds().Empty() {
			t.Errorf("%s: empty", name)
		}
	}
	if dir := os.Getenv("SPACE_UI_CAPTURE_DIR"); dir != "" {
		for name, m := range states {
			writePNG(t, filepath.Join(dir, "pulau-ace-v3-"+name+".png"), m)
		}
	}
}
