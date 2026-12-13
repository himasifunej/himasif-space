//go:build !js

package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/appui"
	"github.com/himasifunej/himasif-space/internal/island"
	"github.com/himasifunej/himasif-space/internal/lyrics"
)

// lrclibFake is LRCLIB for the island's tests: it knows "Pukul Tujuh" and
// nothing else, and records what it was sent. No test calls lrclib.net.
type lrclibFake struct {
	*httptest.Server
	mu    sync.Mutex
	asked []url.Values
	paths []string
	hold  chan struct{} // when set, answers wait for it
}

func newLRCLIBFake(t *testing.T) *lrclibFake {
	f := &lrclibFake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.asked = append(f.asked, r.URL.Query())
		f.paths = append(f.paths, r.URL.Path)
		hold := f.hold
		f.mu.Unlock()
		if hold != nil {
			<-hold
		}
		if r.URL.Path == "/api/get" && r.URL.Query().Get("track_name") == "Pukul Tujuh (contoh)" {
			w.Write([]byte(`{"duration":180,"instrumental":false,"syncedLyrics":"[00:00.00]Baris satu (contoh)\n[00:40.00]Baris dua (contoh)\n[01:00.00]Baris tiga (contoh)"}`))
			return
		}
		if r.URL.Path == "/api/search" {
			w.Write([]byte(`[]`))
			return
		}
		w.WriteHeader(404)
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *lrclibFake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.asked)
}

// useLRCLIB makes p's device read LRCLIB at f, with a cache of its own;
// changed is signalled when a search ends.
func useLRCLIB(t *testing.T, p *islandPresenter, f *lrclibFake) chan struct{} {
	t.Helper()
	s := newIslandLRCLIB(p.d, f.URL)
	s.f.Cache = lyrics.Cache{Dir: t.TempDir()}
	changed := make(chan struct{}, 8)
	s.f.Changed = func() { changed <- struct{}{} }
	old := islandLyricsFrom
	islandLyricsFrom = s
	t.Cleanup(func() { islandLyricsFrom = old })
	return changed
}

func waitChanged(t *testing.T, changed chan struct{}) {
	t.Helper()
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatal("the search did not end")
	}
}

// #139: lyrics come from LRCLIB only once the mic opens the card; the
// card never waits for it; it sends the song's title, artist, album and
// duration and nothing else; it names LRCLIB beside the lyrics.
func TestIslandLyricsFromLRCLIB(t *testing.T) {
	p := v3Presenter(t)
	f := newLRCLIBFake(t)
	changed := useLRCLIB(t, p, f)
	now := time.Date(2026, 12, 13, 0, 55, 0, 0, time.UTC)
	m := islandMedia{Title: "Pukul Tujuh (contoh)", Artist: "Band Kos-kosan", Album: "Kos (contoh)", Playing: true, Duration: 3 * time.Minute, Position: 50 * time.Second, At: now}

	// The music strip, drawn every frame, asks nobody.
	for range 20 {
		if got := islandMediaLine(m, p.lyricsOf(m), now); got != "Pukul Tujuh (contoh) · Band Kos-kosan" {
			t.Fatalf("strip %q", got)
		}
	}
	if n := f.count(); n != 0 {
		t.Fatalf("%d requests before the mic", n)
	}

	// The mic: the card says it is searching, without waiting.
	f.mu.Lock()
	f.hold = make(chan struct{})
	f.mu.Unlock()
	p.lyrics = true
	g := island.OpenGeometry(island.OpenLyrics)
	draw := func() *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			v3Notch(c, island.SceneMedia, true, g, 0, func() { p.lyricsCard(c, m, now, true) })
		}, 600, 200)
		tt.Frame()
		return tt
	}
	start := time.Now()
	for range 10 {
		if tt := draw(); !tt.HasText("Mencari lirik…") {
			t.Fatalf("searching: %q", tt.Texts())
		}
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("drawing waited %v for LRCLIB", d)
	}
	close(f.hold)
	waitChanged(t, changed)
	tt := draw()
	for _, want := range []string{"Baris dua (contoh)", "Baris tiga (contoh)", "Lirik dari LRCLIB"} {
		if !tt.HasText(want) {
			t.Fatalf("lyrics without %q: %q", want, tt.Texts())
		}
	}
	if got := islandMediaLine(m, p.lyricsOf(m), now); got != "Baris dua (contoh)" {
		t.Errorf("strip after the mic %q", got)
	}
	if n := f.count(); n != 1 {
		t.Errorf("%d requests", n)
	}
	got := f.asked[0]
	want := url.Values{"track_name": {"Pukul Tujuh (contoh)"}, "artist_name": {"Band Kos-kosan"}, "album_name": {"Kos (contoh)"}, "duration": {"180"}}
	if got.Encode() != want.Encode() {
		t.Errorf("sent %v, want %v", got, want)
	}
}

func TestIslandLyricsMissingAndOff(t *testing.T) {
	p := v3Presenter(t)
	f := newLRCLIBFake(t)
	changed := useLRCLIB(t, p, f)
	now := time.Date(2026, 12, 13, 0, 55, 0, 0, time.UTC)
	m := islandMedia{Title: "Lagu Lain (contoh)", Artist: "Siapa", Playing: true, Duration: 2 * time.Minute, At: now}
	p.lyrics = true
	g := island.OpenGeometry(island.OpenLyrics)
	draw := func() *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			v3Notch(c, island.SceneMedia, true, g, 0, func() { p.lyricsCard(c, m, now, true) })
		}, 600, 200)
		tt.Frame()
		return tt
	}
	draw()
	waitChanged(t, changed)
	if tt := draw(); !tt.HasText(islandLyricsNone) || tt.HasText("Lirik dari LRCLIB") {
		t.Fatalf("missing: %q", tt.Texts())
	}
	// Turned off in Pengaturan: nothing is sent.
	p.d.prefs.LyricsFetch = false
	p.d.notificationPrefs.Store(p.d.prefs)
	before := f.count()
	m.Title = "Lagu Ketiga (contoh)"
	if tt := draw(); !tt.HasText("Pengambilan lirik dimatikan di Pengaturan") {
		t.Fatalf("off: %q", tt.Texts())
	}
	if f.count() != before {
		t.Error("asked LRCLIB while off")
	}
}

// Pengaturan › Notifikasi dan pulau Ace: Ambil lirik, on by default,
// turned off and saved.
func TestLyricsSetting(t *testing.T) {
	prefs, _ := loadDevicePreferences(nil)
	if !prefs.LyricsFetch {
		t.Fatal("off by default")
	}
	if old, _ := loadDevicePreferences([]byte(`{"islandEnabled":true}`)); !old.LyricsFetch {
		t.Error("older files: off")
	}
	d := &desktopDevice{root: t.TempDir(), prefs: prefs}
	d.notificationPrefs.Store(prefs)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).Fill().Children(func() { appui.SettingsBlock(c, func() { d.lyricsSettings(c) }) })
	}, 900, 600)
	tt.Frame()
	if !tt.HasText("Ambil lirik") {
		t.Fatalf("no setting: %q", tt.Texts())
	}
	if err := tt.Click("Ambil lirik"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.prefs.LyricsFetch {
		t.Fatal("still on")
	}
	if saved, _ := loadDevicePreferences(readPrefs(t, d)); saved.LyricsFetch {
		t.Error("saved on")
	}
	if p := d.notificationPrefs.Load().(devicePreferences); p.LyricsFetch {
		t.Error("the island still reads on")
	}
}
