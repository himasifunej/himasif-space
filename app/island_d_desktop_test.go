//go:build !js

package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/appui"
	"github.com/himasifunej/himasif-space/internal/island"
)

// Option D: under the pointer Ace at rest is one line, out at once and for
// island.RevealHold after; a drag or anything but rest shows none.
func TestIslandStripOnHover(t *testing.T) {
	p := &islandPresenter{}
	now := time.Unix(100, 0)
	if p.stripFor(now, true, false, false) {
		t.Fatal("strip without the pointer")
	}
	if !p.stripFor(now, true, false, true) {
		t.Fatal("no strip under the pointer")
	}
	if !p.stripFor(now.Add(island.RevealHold-time.Millisecond), true, false, false) {
		t.Fatal("strip went before the hold")
	}
	if p.stripFor(now.Add(island.RevealHold+time.Second), true, false, false) {
		t.Fatal("strip stayed after the hold")
	}
	if p.stripFor(now, false, false, true) {
		t.Fatal("strip over a notice or an opened card")
	}
	p.drag.on = true
	if p.stripFor(now.Add(5*time.Second), true, false, true) {
		t.Fatal("strip while dragged")
	}
}

// Option D's rules, frame by frame: the pointer alone opens nothing; a
// click opens the card (440×128); the "+" Aksi cepat (400×80); a click
// outside closes; with music the card is Musik (440×140) and its mic the
// lyrics (520×148), the mic again back to the card.
func TestIslandOpensOnClickAsTheCanvas(t *testing.T) {
	p, _ := inboxPresenter(t, 0)
	fr := newFrames(p)
	fr.over = true
	fr.run(3 * time.Second)
	if fr.f.expanded {
		t.Fatal("the pointer alone opened the card")
	}
	p.click(fr.tt.Now(), fr.f)
	fr.run(50 * time.Millisecond)
	if !fr.f.expanded || fr.f.open != island.OpenCard || island.OpenGeometry(fr.f.open) != [3]float64{440, 128, 26} {
		t.Fatalf("click: expanded %v open %v", fr.f.expanded, fr.f.open)
	}
	// Opened, the pointer away keeps it until OpenAway; a click outside
	// closes it at once.
	fr.over = false
	fr.run(2 * time.Second)
	if !fr.f.expanded {
		t.Fatal("closed as the pointer left")
	}
	p.closeOutside(fr.tt.Now())
	fr.run(50 * time.Millisecond)
	if fr.f.expanded {
		t.Fatal("a click outside did not close")
	}
	p.openActions()
	fr.run(50 * time.Millisecond)
	if !fr.f.expanded || fr.f.open != island.OpenActions {
		t.Fatalf(`"+": open %v`, fr.f.open)
	}
	p.closeOutside(fr.tt.Now())
	fr.run(50 * time.Millisecond)
	if fr.f.expanded {
		t.Fatal("Aksi cepat stayed after a click outside")
	}

	// Music: the strip is the music's line; a click opens Musik.
	m := islandMedia{Title: "Lagu Uji", Artist: "Artis Dummy", Playing: true, Duration: 3 * time.Minute, At: fr.tt.Now()}
	p.spikeLive = func(time.Time) (appui.IslandTimer, bool, islandMedia, bool) {
		return appui.IslandTimer{}, false, m, true
	}
	fr.run(50 * time.Millisecond)
	if fr.f.scene != island.SceneMedia || island.NotchGeometry(fr.f.scene, false) != [3]float64{440, 38, 19} {
		t.Fatalf("music: scene %v", fr.f.scene)
	}
	p.scene = fr.f.scene // as view keeps it
	p.click(fr.tt.Now(), fr.f)
	fr.run(50 * time.Millisecond)
	if fr.f.open != island.OpenMusic {
		t.Fatalf("click on the music: open %v", fr.f.open)
	}
	p.lyrics = true // the mic
	fr.run(50 * time.Millisecond)
	if fr.f.open != island.OpenLyrics || island.OpenGeometry(fr.f.open) != [3]float64{520, 148, 26} {
		t.Fatalf("mic: open %v", fr.f.open)
	}
	p.lyrics = false // the mic again: the card without lyrics
	fr.run(50 * time.Millisecond)
	if fr.f.open != island.OpenMusic {
		t.Fatalf("mic off: open %v", fr.f.open)
	}
}

// The lyrics card says when a song has no lyrics (no source yet), keeps
// the mic on and the X; with lyrics, the line sung shows.
func TestIslandLyricsCard(t *testing.T) {
	p := v3Presenter(t)
	now := time.Date(2026, 12, 12, 0, 55, 0, 0, time.UTC)
	m := islandMedia{Title: "Pukul Tujuh (contoh)", Artist: "Band Kos-kosan", Playing: true, Duration: 3 * time.Minute, Position: 50 * time.Second, At: now}
	p.lyrics = true
	g := island.OpenGeometry(island.OpenLyrics)
	draw := func() *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			v3Notch(c, island.SceneMedia, true, g, 0, func() { p.lyricsCard(c, m, now, true) })
		}, 600, 200)
		tt.Frame()
		return tt
	}
	tt := draw()
	for _, want := range []string{"Pukul Tujuh (contoh)", "Lirik belum tersedia untuk lagu ini", "Matikan lirik", "Tutup lirik"} {
		if !tt.HasText(want) {
			t.Fatalf("lyrics card without %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Matikan lirik"); err != nil {
		t.Fatal(err)
	}
	if p.lyrics {
		t.Fatal("the mic did not turn the lyrics off")
	}
	old := islandLyricsFrom
	t.Cleanup(func() { islandLyricsFrom = old })
	islandLyricsFrom = fixedLyrics{{0, "Baris satu (contoh)"}, {40 * time.Second, "Baris dua (contoh)"}, {60 * time.Second, "Baris tiga (contoh)"}}
	tt = draw()
	for _, want := range []string{"Baris dua (contoh)", "Baris tiga (contoh)"} {
		if !tt.HasText(want) {
			t.Fatalf("lyrics without %q: %q", want, tt.Texts())
		}
	}
	if got := islandMediaLine(m, p.lyricsOf(m), now); got != "Baris dua (contoh)" {
		t.Fatalf("strip line %q", got)
	}
}

type fixedLyrics []islandLyric

func (l fixedLyrics) Lyrics(islandMedia) []islandLyric { return l }

func TestIslandLyricAt(t *testing.T) {
	lines := []islandLyric{{2 * time.Second, "a"}, {6 * time.Second, "b"}}
	for at, want := range map[time.Duration]int{0: -1, 2 * time.Second: 0, 5 * time.Second: 0, 6 * time.Second: 1, time.Minute: 1} {
		if got := islandLyricAt(lines, at); got != want {
			t.Errorf("at %v: %d, want %d", at, got, want)
		}
	}
	m := islandMedia{Title: "Judul", Artist: "Artis"}
	if got := islandMediaLine(m, nil, time.Now()); got != "Judul · Artis" {
		t.Errorf("no lyrics: %q", got)
	}
}
