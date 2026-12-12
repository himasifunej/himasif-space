//go:build !js

package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/island"
)

// islandNotchCase is a notch as one frame draws it: at rest, open,
// peeking, the thin line, sagging, and frames halfway through morphs.
type islandNotchCase struct {
	name string
	g    [4]float64
	oy   float64
}

func islandNotchCases() []islandNotchCase {
	mix := func(a, b [3]float64, q float64) [4]float64 {
		return [4]float64{a[0] + (b[0]-a[0])*q, a[1] + (b[1]-a[1])*q, a[2] + (b[2]-a[2])*q, 0}
	}
	rest := island.NotchGeometry(island.SceneIdle, false)
	open := island.NotchGeometry(island.SceneIdle, true)
	peek, peekTop := island.HiddenGeometry(island.HidePeek)
	line, lineTop := island.HiddenGeometry(island.HideLine)
	return []islandNotchCase{
		{"diam", mix(rest, rest, 0), 0},
		{"terbuka", mix(open, open, 0), 0},
		{"mengintip", mix(peek, peek, 0), peekTop},
		{"garis", mix(line, line, 0), lineTop},
		{"membuka-30", mix(rest, open, .3), 0},
		{"membuka-70", mix(rest, open, .7), 0},
		{"menyembunyi-50", mix(rest, peek, .5), peekTop * .5},
		{"menyembunyi-90", mix(rest, peek, .9), peekTop * .9},
		{"menggaris-60", mix(rest, line, .6), lineTop * .6},
		{"lelah-turun", mix(rest, rest, 0), 6},
	}
}

// Owner feedback on #127: the shoulders must never fold back into the
// bottom corners, however little of the notch shows.
func TestIslandNotchCutNeverFolds(t *testing.T) {
	for _, k := range islandNotchCases() {
		cut := islandNotchCut(k.g, 16, k.oy)
		if cut.Square <= 0 {
			continue
		}
		if bottom := k.oy + k.g[1]; cut.Shoulder+cut.Radius > bottom+1e-9 {
			t.Errorf("%s: shoulder %.2f + radius %.2f past %.2f", k.name, cut.Shoulder, cut.Radius, bottom)
		}
		if cut.Shoulder <= 0 {
			t.Errorf("%s: hanging without shoulders", k.name)
		}
	}
}

// notchTestInk is the notch's color in these tests: the dark brown of
// "Ikut tema" on a dark Space, where owners saw the black edge (#127c).
var notchTestInk = ui.RGB(46, 36, 30)

// islandNotchRender draws case k at scale s as the island's window holds
// it: the notch on nothing, w DIP wide (a multiple of 4, whole pixels at
// every scale).
func islandNotchRender(k islandNotchCase, s float32, w int) *image.RGBA {
	cut := islandNotchCut(k.g, notchTestOX, k.oy)
	h := 64
	if k.g[1] > 48 {
		h = int(k.g[1]) + 16
	}
	tt := ui.NewTester(func(c *ui.Context) {
		c.Root().Background(ui.Transparent)
		ui.Box(c).Size(float32(w), float32(h)).Children(func() {
			islandNotchBody(c, notchTestOX, float32(k.oy), float32(k.g[0]), float32(k.g[1]), cut, notchTestInk)
		})
	}, w, h)
	tt.SetScale(s)
	tt.Frame()
	return tt.Image()
}

const notchTestOX = 16

func notchTestWidth(k islandNotchCase) int { return (int(k.g[0]) + 2*notchTestOX + 3) / 4 * 4 }

var islandNotchScales = []float32{1, 1.25, 1.5, 2}

// notchOpaque reports whether pixel x, y of m is the notch's ink, whole.
func notchOpaque(m *image.RGBA, x, y int) bool {
	if !(image.Point{x, y}.In(m.Bounds())) {
		return false
	}
	c := m.RGBAAt(x, y)
	d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	return c.A == 255 && d(c.R, notchTestInk.R)+d(c.G, notchTestInk.G)+d(c.B, notchTestInk.B) <= 3
}

// The notch and its shoulders are one shape: across the row just under
// the top edge, from one shoulder's curve to the other's, every pixel is
// the notch's ink, whole, with nothing between the shoulders and the
// notch (the seam owners saw on Windows, #127b).
func TestIslandNotchNoSeam(t *testing.T) {
	for _, k := range islandNotchCases() {
		cut := islandNotchCut(k.g, notchTestOX, k.oy)
		if cut.Square <= 0 {
			continue
		}
		for _, s := range islandNotchScales {
			m := islandNotchRender(k, s, notchTestWidth(k))
			sh := cut.Shoulder
			y := sh * .25
			// The shoulder's curve at y, then past its soft edge.
			in := sh - math.Sqrt(sh*sh-(sh-y)*(sh-y)) - 1.5
			from, to := notchTestOX-in, notchTestOX+k.g[0]+in
			if from >= notchTestOX {
				continue // too little shows for a row across the joint
			}
			py := int(y * float64(s))
			for px := int(math.Ceil(from * float64(s))); float64(px+1) <= to*float64(s); px++ {
				if !notchOpaque(m, px, py) {
					t.Errorf("%s at %.2fx: pixel %d,%d is %v, not the notch's ink", k.name, s, px, py, m.RGBAAt(px, py))
					break
				}
			}
		}
	}
}

// #127c: every pixel of the window's region is one the notch covers whole,
// so what the window holds where it draws nothing (black on owners'
// Windows) never shows, not even as a dark edge; and the region leaves out
// no more than the notch's soft edge.
func TestIslandRegionInsideNotch(t *testing.T) {
	for _, k := range islandNotchCases() {
		for _, s := range islandNotchScales {
			m := islandNotchRender(k, s, notchTestWidth(k))
			pieces := islandRegionPieces(islandOutlineAt{G: k.g, OX: notchTestOX, OY: k.oy}, float64(s))
			bad, lost := 0, 0
			b := m.Bounds()
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					switch in, op := islandRgnHas(pieces, x, y), notchOpaque(m, x, y); {
					case in && !op:
						if bad == 0 {
							t.Errorf("%s at %.2fx: region pixel %d,%d is %v, not the notch's ink", k.name, s, x, y, m.RGBAAt(x, y))
						}
						bad++
					case op && !in:
						edge := false
						for dy := -3; dy <= 3 && !edge; dy++ {
							for dx := -3; dx <= 3 && !edge; dx++ {
								edge = !notchOpaque(m, x+dx, y+dy) && (image.Point{x + dx, y + dy}.In(b))
							}
						}
						if !edge {
							lost++
						}
					}
				}
			}
			if bad > 0 {
				t.Errorf("%s at %.2fx: %d region pixels not the notch's ink", k.name, s, bad)
			}
			if lost > 0 {
				t.Errorf("%s at %.2fx: %d pixels inside the notch left out of the region", k.name, s, lost)
			}
		}
	}
}

func islandRgnHas(pieces []islandRgnPiece, x, y int) bool {
	for _, p := range pieces {
		if p.contains(x, y) {
			return true
		}
	}
	return false
}

// islandMorphFrames are the frames of a morph from a to b, n of them, the
// last one b.
func islandMorphFrames(name string, a, b islandNotchCase, n int) []islandNotchCase {
	out := make([]islandNotchCase, 0, n)
	for i := 1; i <= n; i++ {
		q := island.Ease(float64(i) / float64(n))
		var g [4]float64
		for j := range 3 {
			g[j] = a.g[j] + (b.g[j]-a.g[j])*q
		}
		k := islandNotchCase{fmt.Sprintf("%s-%02d", name, i), g, a.oy + (b.oy-a.oy)*q}
		if i == n {
			k.g, k.oy = b.g, b.oy
		}
		out = append(out, k)
	}
	return out
}

func islandMorphs() map[string][2]islandNotchCase {
	c := islandNotchCases()
	return map[string][2]islandNotchCase{"buka": {c[0], c[1]}, "tutup": {c[1], c[0]}, "intip": {c[0], c[2]}, "muncul": {c[2], c[0]}}
}

// #127c: through a morph, the region of each frame lies inside both that
// frame's picture and the one before, whichever Windows shows with it:
// no black frame, no black box, while it opens and closes.
func TestIslandRegionDuringMorph(t *testing.T) {
	const w = 600
	for name, ab := range islandMorphs() {
		frames := islandMorphFrames(name, ab[0], ab[1], 12)
		for _, s := range []float32{1, 1.5} {
			prev, prevPic := ab[0], islandNotchRender(ab[0], s, w)
			for _, k := range frames {
				pic := islandNotchRender(k, s, w)
				pieces := islandRegionFor(islandOutlineAt{G: k.g, OX: notchTestOX, OY: k.oy}, islandOutlineAt{G: prev.g, OX: notchTestOX, OY: prev.oy}, float64(s))
				b := pic.Bounds()
				for y := b.Min.Y; y < b.Max.Y; y++ {
					for x := b.Min.X; x < b.Max.X; x++ {
						if islandRgnHas(pieces, x, y) && !(notchOpaque(pic, x, y) && notchOpaque(prevPic, x, y)) {
							t.Fatalf("%s at %.2fx: region pixel %d,%d left empty by this frame or the last", k.name, s, x, y)
						}
					}
				}
				prev, prevPic = k, pic
			}
		}
	}
}

// islandComposite is what Windows shows of the window m with the region
// pieces over a wallpaper: the region's pixels as the window holds them
// over black (what owners saw where it draws nothing), the wallpaper
// elsewhere.
func islandComposite(m *image.RGBA, pieces []islandRgnPiece, wall color.RGBA) *image.RGBA {
	out := image.NewRGBA(m.Bounds())
	for y := out.Rect.Min.Y; y < out.Rect.Max.Y; y++ {
		for x := out.Rect.Min.X; x < out.Rect.Max.X; x++ {
			if islandRgnHas(pieces, x, y) {
				c := m.RGBAAt(x, y) // premultiplied: over black, as it is
				out.SetRGBA(x, y, color.RGBA{c.R, c.G, c.B, 255})
			} else {
				out.SetRGBA(x, y, wall)
			}
		}
	}
	return out
}

// Pictures for the handoff: each case at each scale and frames of the
// morphs, as Windows would show them over a light and a dark wallpaper,
// what the window holds where it draws nothing taken as black.
func TestIslandNotchPictures(t *testing.T) {
	dir := os.Getenv("SPACE_UI_CAPTURE_DIR")
	if dir == "" {
		t.Skip("SPACE_UI_CAPTURE_DIR unset")
	}
	walls := map[string]color.RGBA{"terang": {236, 232, 224, 255}, "gelap": {24, 30, 44, 255}}
	shoot := func(k islandNotchCase, s float32, w int, name string) {
		m := islandNotchRender(k, s, w)
		pieces := islandRegionPieces(islandOutlineAt{G: k.g, OX: notchTestOX, OY: k.oy}, float64(s))
		for wn, wall := range walls {
			writePNG(t, filepath.Join(dir, fmt.Sprintf("%s-%s.png", name, wn)), islandComposite(m, pieces, wall))
		}
	}
	for _, k := range islandNotchCases() {
		for _, s := range islandNotchScales {
			shoot(k, s, notchTestWidth(k), fmt.Sprintf("takik-%s-%d", k.name, int(s*100)))
		}
	}
	for name, ab := range islandMorphs() {
		for _, k := range islandMorphFrames(name, ab[0], ab[1], 6) {
			shoot(k, 1.25, 600, "gerak-"+k.name+"-125")
		}
	}
}
