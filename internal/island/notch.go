//go:build !js

package island

import "time"

// Pulau Ace v3, option B "Takik widget" (canvas 6a2cfed869e9, owner's
// choice of 12 Dec 2026): on the desktop the island hangs from the top edge
// of the screen as a notch, with concave shoulders where it meets the edge.
// Opened at rest it is a carousel of widgets (Musik on Windows, Aksi cepat,
// Hari ini). Between notices it hides as the owner chose in Pengaturan ›
// Notifikasi dan pulau Ace: Ace's eyes peeking from the edge (the default),
// a thin line at the edge, or not at all. Phones keep option A, the bottom
// bar.

// NotchShoulder is the radius of the concave shoulders where the notch
// meets the top edge, in DIP.
const NotchShoulder = 10

// NotchGeometry is the notch's width, height and radius (of its bottom
// corners; the top ones are the shoulders), in DIP, as in option D of the
// canvas "Pulau Ace — terbuka compact" (de3d2b867c70, owner's choice of 13
// Dec 2026). Closed, every scene is one line, as B: at rest 176×32, a
// notice 380×38, Muse's undo 420×38, the meeting timer and a sync 280×38,
// an upload 320×38, the music 440×38. Opened, the default card of the
// scene (OpenGeometry): a notice's details, the timer's, else the card.
func NotchGeometry(s Scene, expanded bool) [3]float64 {
	switch {
	case expanded && s == SceneNotice:
		return OpenGeometry(OpenDetails)
	case expanded && s == SceneTimer:
		return OpenGeometry(OpenTimer)
	case expanded && s == SceneMedia:
		return OpenGeometry(OpenMusic)
	case expanded:
		return OpenGeometry(OpenCard)
	case s == SceneNotice:
		return [3]float64{380, 38, 19}
	case s == SceneMuse:
		return [3]float64{420, 38, 19}
	case s == SceneMedia:
		return [3]float64{440, 38, 19}
	case s == SceneUpload:
		return [3]float64{320, 38, 19}
	case s == SceneTimer, s == SceneSync:
		return [3]float64{280, 38, 19}
	}
	return [3]float64{176, 32, 16}
}

// HoverGeometry is Ace at rest under the pointer (option D): one line of
// its eyes, the time, the mode and the "+" of Aksi cepat, as B. The hover
// never opens a card; only a click does.
func HoverGeometry() [3]float64 { return [3]float64{340, 36, 18} }

// Open is what the opened notch shows.
type Open uint8

const (
	// OpenCard: Hari ini (or Musik) in the carousel, A.
	OpenCard Open = iota
	// OpenMusic: the music's card, A, its mic to the lyrics.
	OpenMusic
	// OpenLyrics: the music with its synced lyrics, A + lirik.
	OpenLyrics
	// OpenActions: Aksi cepat, C's row, from the "+".
	OpenActions
	// OpenDetails: a notice's details, A.
	OpenDetails
	// OpenTimer: the meeting timer's details, A.
	OpenTimer
)

// OpenGeometry is the opened notch, in DIP: never more than 440×148, A's
// cap, but for the lyrics, 520×148, as a line of lyrics at 15 px needs
// about 280 beside the cover and its controls.
func OpenGeometry(o Open) [3]float64 {
	switch o {
	case OpenMusic:
		return [3]float64{440, 140, 26}
	case OpenLyrics:
		return [3]float64{520, 148, 26}
	case OpenActions:
		return [3]float64{400, 80, 24}
	case OpenDetails:
		return [3]float64{440, 116, 26}
	case OpenTimer:
		return [3]float64{380, 72, 24}
	}
	return [3]float64{440, 128, 26}
}

// OpenAway is how long an opened notch stays once the pointer has left it,
// when nobody clicks elsewhere: a click outside closes it at once.
const OpenAway = 10 * time.Second

// Hide is how the notch waits between notices, when Ace stays on screen.
type Hide uint8

const (
	// HidePeek: Ace slides up out of the screen, its eyes peeking from
	// the edge (gaya C, the default).
	HidePeek Hide = iota
	// HideLine: the notch goes into the edge, a 72×4 line left there,
	// and drops out again as the pointer comes near (gaya B).
	HideLine
	// HideNone: the notch stays at rest, 176×32, with the clock.
	HideNone
)

// ParseHide reads a saved choice: "garis", "tidak", else the default.
func ParseHide(s string) Hide {
	switch s {
	case "garis":
		return HideLine
	case "tidak":
		return HideNone
	}
	return HidePeek
}

// String is what preferences keep: "intip", "garis" or "tidak".
func (h Hide) String() string {
	switch h {
	case HideLine:
		return "garis"
	case HideNone:
		return "tidak"
	}
	return "intip"
}

// HideChoices are Pengaturan's labels, in the order of the Hide values.
var HideChoices = []string{"Mata Ace mengintip", "Garis tipis", "Tidak disembunyikan"}

// HiddenGeometry is the notch hidden as h chooses, and how far from the
// top edge it is drawn (negative: up out of the screen). Peeking, Ace is a
// 96×32 pill 17 DIP up, its eyes' lower half showing; the line is 72×4 at
// the edge; not hidden, the notch at rest.
func HiddenGeometry(h Hide) (g [3]float64, top float64) {
	switch h {
	case HidePeek:
		return [3]float64{96, 32, 16}, -17
	case HideLine:
		return [3]float64{72, 4, 2}, 0
	}
	return NotchGeometry(SceneIdle, false), 0
}

// Reveal shows the hidden notch again while the pointer is near it, and
// hides it once the pointer has been away for 600 ms, so that a pointer
// passing by the top of the screen does not make it flicker. Near is
// within RevealReach of the hidden shape below the edge and RevealReach
// past either end of the notch at rest.
type Reveal struct {
	Shown     bool
	awaySince time.Time
}

// RevealReach is how near, in DIP, the pointer brings the notch out.
const RevealReach = 24

// RevealHold is how long the notch stays out after the pointer has gone.
const RevealHold = 600 * time.Millisecond

// Near tells whether the pointer at (x, y), relative to the middle of the
// notch's top edge, is near enough to bring it out: within the width of
// the notch at rest, plus RevealReach on each side, and RevealReach below
// the edge (or the notch at rest's height, once out).
func (r *Reveal) Near(x, y float64) bool {
	g := NotchGeometry(SceneIdle, false)
	reach := float64(RevealReach)
	if r.Shown {
		reach = max(reach, g[1]+8)
	}
	return y >= -2 && y <= reach && x >= -(g[0]/2+RevealReach) && x <= g[0]/2+RevealReach
}

// Tick follows the pointer: near (or a notice, an activity, the details)
// brings the notch out at once; away for RevealHold hides it.
func (r *Reveal) Tick(now time.Time, near bool) {
	if near {
		r.Shown, r.awaySince = true, time.Time{}
		return
	}
	if !r.Shown {
		return
	}
	if r.awaySince.IsZero() {
		r.awaySince = now
	}
	if now.Sub(r.awaySince) >= RevealHold {
		r.Shown, r.awaySince = false, time.Time{}
	}
}

// HidesAt is when the notch hides, if the pointer stays away; zero while
// it is near or hidden.
func (r *Reveal) HidesAt() time.Time {
	if !r.Shown || r.awaySince.IsZero() {
		return time.Time{}
	}
	return r.awaySince.Add(RevealHold)
}

// Page is a widget of the opened notch's carousel.
type Page uint8

const (
	PageMusic Page = iota
	PageActions
	PageToday
)

// Pages are the carousel's widgets: Musik only while Windows says
// something plays (there is no music on the web), then Hari ini. Aksi
// cepat is not a page since option D: the "+" opens it.
func Pages(media bool) []Page {
	if media {
		return []Page{PageMusic, PageToday}
	}
	return []Page{PageToday}
}

// Carousel is which widget the opened notch shows. It keeps the widget,
// not its index, so that Musik coming or going does not move the user to
// another widget.
type Carousel struct {
	At Page
	// set: chosen with ‹ ›, a dot or the keys; else the carousel opens
	// on Musik while something plays and on Hari ini otherwise.
	set bool
}

// Page is the widget shown, of pages.
func (c *Carousel) Page(pages []Page) Page {
	if c.set {
		for _, p := range pages {
			if p == c.At {
				return p
			}
		}
	}
	return pages[0]
}

// Index is where Page is in pages, for the dots.
func (c *Carousel) Index(pages []Page) int {
	at := c.Page(pages)
	for i, p := range pages {
		if p == at {
			return i
		}
	}
	return 0
}

// Step moves by d widgets (‹ -1, › +1), round from the last to the first.
func (c *Carousel) Step(pages []Page, d int) {
	n := len(pages)
	i := ((c.Index(pages)+d)%n + n) % n
	c.At, c.set = pages[i], true
}

// Go shows widget p, as a dot chooses it.
func (c *Carousel) Go(p Page) { c.At, c.set = p, true }

// Reset forgets the choice, as the notch closes.
func (c *Carousel) Reset() { *c = Carousel{} }

// MuseUndo is how long the "Baru dilakukan Muse" card offers Batalkan,
// its ring running down meanwhile.
const MuseUndo = 10 * time.Second
