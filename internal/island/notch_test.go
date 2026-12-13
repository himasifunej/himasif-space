//go:build !js

package island

import (
	"testing"
	"time"
)

// The canvas's option D (de3d2b867c70), in DIP.
func TestNotchGeometryIsTheCanvas(t *testing.T) {
	for _, c := range []struct {
		s        Scene
		expanded bool
		want     [3]float64
	}{
		{SceneIdle, false, [3]float64{176, 32, 16}},
		{SceneNotice, false, [3]float64{380, 38, 19}},
		{SceneMuse, false, [3]float64{420, 38, 19}},
		{SceneTimer, false, [3]float64{280, 38, 19}},
		{SceneSync, false, [3]float64{280, 38, 19}},
		{SceneUpload, false, [3]float64{320, 38, 19}},
		{SceneMedia, false, [3]float64{440, 38, 19}},
		{SceneIdle, true, [3]float64{440, 128, 26}},
		{SceneNotice, true, [3]float64{440, 116, 26}},
		{SceneTimer, true, [3]float64{380, 72, 24}},
		{SceneMedia, true, [3]float64{440, 140, 26}},
	} {
		if got := NotchGeometry(c.s, c.expanded); got != c.want {
			t.Errorf("scene %d expanded %v: %v, want %v", c.s, c.expanded, got, c.want)
		}
	}
}

func TestHideChoices(t *testing.T) {
	for _, h := range []Hide{HidePeek, HideLine, HideNone} {
		if ParseHide(h.String()) != h {
			t.Errorf("%v does not read back", h)
		}
	}
	// Never chosen, or unreadable: Ace's eyes peek (gaya C).
	for _, s := range []string{"", "C", "nonsense"} {
		if ParseHide(s) != HidePeek {
			t.Errorf("%q: %v", s, ParseHide(s))
		}
	}
	if len(HideChoices) != 3 || HideChoices[HidePeek] != "Mata Ace mengintip" {
		t.Errorf("choices %q", HideChoices)
	}
	if g, top := HiddenGeometry(HidePeek); g != [3]float64{96, 32, 16} || top != -17 {
		t.Errorf("peek %v at %v", g, top)
	}
	if g, top := HiddenGeometry(HideLine); g != [3]float64{72, 4, 2} || top != 0 {
		t.Errorf("line %v at %v", g, top)
	}
	if g, _ := HiddenGeometry(HideNone); g != NotchGeometry(SceneIdle, false) {
		t.Errorf("not hidden %v", g)
	}
}

func TestRevealFollowsThePointer(t *testing.T) {
	var r Reveal
	t0 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	// Far below the edge, or past the ends: still hidden.
	for _, p := range [][2]float64{{0, 200}, {200, 4}, {-200, 4}} {
		if r.Near(p[0], p[1]) {
			t.Errorf("%v is near", p)
		}
	}
	if !r.Near(0, 4) || !r.Near(100, 20) {
		t.Error("the edge's middle is not near")
	}
	r.Tick(t0, true)
	if !r.Shown {
		t.Fatal("not shown")
	}
	// Out, the notch at rest is near too: the pointer can reach it.
	if !r.Near(0, 36) {
		t.Error("the notch at rest is not near once out")
	}
	r.Tick(t0.Add(100*time.Millisecond), false)
	if !r.Shown || r.HidesAt() != t0.Add(100*time.Millisecond+RevealHold) {
		t.Errorf("hid at once, or hides at %v", r.HidesAt())
	}
	r.Tick(t0.Add(500*time.Millisecond), true) // back before the hold ends
	r.Tick(t0.Add(time.Second), false)
	r.Tick(t0.Add(time.Second+RevealHold-time.Millisecond), false)
	if !r.Shown {
		t.Error("hid before the hold")
	}
	r.Tick(t0.Add(time.Second+RevealHold), false)
	if r.Shown || !r.HidesAt().IsZero() {
		t.Error("still shown after the hold")
	}
}

func TestCarousel(t *testing.T) {
	var c Carousel
	media, still := Pages(true), Pages(false)
	if c.Page(media) != PageMusic || c.Page(still) != PageToday {
		t.Fatalf("opens on %v and %v", c.Page(media), c.Page(still))
	}
	c.Step(media, -1) // ‹ from Musik goes round to Hari ini
	if c.Page(media) != PageToday || c.Index(media) != 1 {
		t.Errorf("‹ %v", c.Page(media))
	}
	c.Step(media, 1)
	if c.Page(media) != PageMusic {
		t.Errorf("› %v", c.Page(media))
	}
	// Hari ini chosen stays Hari ini when the music stops.
	c.Go(PageToday)
	if c.Page(still) != PageToday || c.Index(still) != 0 {
		t.Errorf("music stopped: %v", c.Page(still))
	}
	// Musik chosen, then the music stops: the first widget left.
	c.Go(PageMusic)
	if c.Page(still) != PageToday {
		t.Errorf("music gone: %v", c.Page(still))
	}
	c.Reset()
	if c.Page(media) != PageMusic {
		t.Error("reset does not open on Musik")
	}
}

// Option D's opened shapes: A's cap of 440×148, but for the lyrics, 520×148;
// the hover is one line, as B.
func TestOpenGeometryKeepsToTheCap(t *testing.T) {
	want := map[Open][3]float64{
		OpenCard:    {440, 128, 26},
		OpenMusic:   {440, 140, 26},
		OpenLyrics:  {520, 148, 26},
		OpenActions: {400, 80, 24},
		OpenDetails: {440, 116, 26},
		OpenTimer:   {380, 72, 24},
	}
	for o, g := range want {
		got := OpenGeometry(o)
		if got != g {
			t.Errorf("open %d: %v, want %v", o, got, g)
		}
		if got[1] > 148 || (o != OpenLyrics && got[0] > 440) {
			t.Errorf("open %d %v is past 440×148", o, got)
		}
	}
	if g := HoverGeometry(); g != [3]float64{340, 36, 18} {
		t.Errorf("hover %v", g)
	}
	for _, s := range []Scene{SceneIdle, SceneNotice, SceneTimer, SceneMedia, SceneMuse, SceneSync, SceneUpload} {
		if g := NotchGeometry(s, false); g[1] > 38 {
			t.Errorf("scene %d closed is %v: more than one line", s, g)
		}
	}
}
