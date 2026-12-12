//go:build !js

package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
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

var (
	notchTestBack = color.RGBA{40, 90, 200, 255}
	notchTestInk  = ui.RGB(10, 10, 10)
	notchTestRing = ui.RGB(230, 30, 30)
)

// islandNotchRender draws case k at scale s, as the island draws it, on a
// blue desktop.
func islandNotchRender(k islandNotchCase, s float32) (*image.RGBA, float32) {
	const ox = 16
	cut := islandNotchCut(k.g, ox, k.oy)
	w, h := (int(k.g[0])+2*ox+3)/4*4, 64 // whole pixels at every scale
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Size(float32(w), float32(h)).Background(ui.RGB(notchTestBack.R, notchTestBack.G, notchTestBack.B)).Children(func() {
			islandNotchBody(c, ox, float32(k.oy), float32(k.g[0]), float32(k.g[1]), cut, notchTestInk, notchTestRing)
		})
	}, w, h)
	tt.SetScale(s)
	tt.Frame()
	return tt.Image(), ox
}

var islandNotchScales = []float32{1, 1.25, 1.5, 2}

// The notch and its shoulders are one shape: across the row just under
// the top edge, from one shoulder's curve to the other's, every pixel is
// the notch's ink, with neither the ring nor the desktop between the
// shoulders and the notch (the seam owners saw on Windows).
func TestIslandNotchNoSeam(t *testing.T) {
	for _, k := range islandNotchCases() {
		cut := islandNotchCut(k.g, 16, k.oy)
		if cut.Square <= 0 {
			continue
		}
		for _, s := range islandNotchScales {
			m, ox := islandNotchRender(k, s)
			sh := cut.Shoulder
			y := sh * .25
			// The shoulder's curve at y, then in past the ring (1 DIP
			// across its slope, and the soft edge).
			in := sh - math.Sqrt(sh*sh-(sh-y)*(sh-y)) - 2.5
			from, to := float64(ox)-in, float64(ox)+k.g[0]+in
			if from >= float64(ox) {
				continue // too little shows for a row across the joint
			}
			py := int(y * float64(s))
			for px := int(math.Ceil(from * float64(s))); float64(px+1) <= to*float64(s); px++ {
				c := m.RGBAAt(px, py)
				if int(c.R)+int(c.G)+int(c.B) > 3*24 {
					t.Errorf("%s at %.2fx: pixel %d,%d is %v, not the notch's ink", k.name, s, px, py, c)
					break
				}
			}
		}
	}
}

// The window's region holds every pixel the notch draws, at every scale
// and through the morphs, so Windows never cuts its soft edge; and it
// reaches no more than a few pixels past it, so the desktop around keeps
// its clicks.
func TestIslandRegionCoversNotch(t *testing.T) {
	near := islandRgnMargin + 3 // the thin line's shoulders are smaller than the margin
	for _, k := range islandNotchCases() {
		for _, s := range islandNotchScales {
			m, ox := islandNotchRender(k, s)
			pieces := islandRegionPieces([]islandOutlineAt{{G: k.g, OX: float64(ox), OY: k.oy}}, float64(s))
			in := func(x, y int) bool {
				for _, p := range pieces {
					if p.contains(x, y) {
						return true
					}
				}
				return false
			}
			b := m.Bounds()
			drawn := func(x, y int) bool {
				if !(image.Point{x, y}.In(b)) {
					return false
				}
				return m.RGBAAt(x, y) != notchTestBack
			}
			missed, extra := 0, 0
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					switch d, r := drawn(x, y), in(x, y); {
					case d && !r:
						if missed == 0 {
							t.Errorf("%s at %.2fx: drawn pixel %d,%d outside the region", k.name, s, x, y)
						}
						missed++
					case r && !d:
						found := false
						for dy := -near; dy <= near && !found; dy++ {
							for dx := -near; dx <= near && !found; dx++ {
								found = drawn(x+dx, y+dy)
							}
						}
						if !found {
							extra++
						}
					}
				}
			}
			if missed > 0 {
				t.Errorf("%s at %.2fx: %d drawn pixels outside the region", k.name, s, missed)
			}
			if extra > 0 {
				t.Errorf("%s at %.2fx: %d region pixels more than %d from the drawing", k.name, s, extra, near)
			}
		}
	}
}

// Pictures for the handoff: each case at each scale, drawn on the blue
// desktop, with the window's region outlined in yellow where it reaches
// past the drawing.
func TestIslandNotchPictures(t *testing.T) {
	dir := os.Getenv("SPACE_UI_CAPTURE_DIR")
	if dir == "" {
		t.Skip("SPACE_UI_CAPTURE_DIR unset")
	}
	for _, k := range islandNotchCases() {
		for _, s := range islandNotchScales {
			m, ox := islandNotchRender(k, s)
			name := fmt.Sprintf("takik-%s-%d.png", k.name, int(s*100))
			writePNG(t, filepath.Join(dir, name), m)
			pieces := islandRegionPieces([]islandOutlineAt{{G: k.g, OX: float64(ox), OY: k.oy}}, float64(s))
			r := image.NewRGBA(m.Bounds())
			copy(r.Pix, m.Pix)
			for y := r.Rect.Min.Y; y < r.Rect.Max.Y; y++ {
				for x := r.Rect.Min.X; x < r.Rect.Max.X; x++ {
					for _, p := range pieces {
						if p.contains(x, y) && m.RGBAAt(x, y) == notchTestBack {
							r.SetRGBA(x, y, color.RGBA{240, 200, 40, 255})
							break
						}
					}
				}
			}
			writePNG(t, filepath.Join(dir, "region-"+name), r)
		}
	}
}

// #127 flicker: a morph from rest to open cuts the window a few times,
// not on each of its frames, and every region holds the frame before,
// this one and the target; settled, the region is the notch's own.
func TestIslandRegionDuringMorph(t *testing.T) {
	rest := island.NotchGeometry(island.SceneIdle, false)
	open := island.NotchGeometry(island.SceneIdle, true)
	at := func(g [3]float64) islandOutlineAt {
		x := islandShape(g, 0)
		return islandOutlineAt{G: x, OX: islandOffset(x, 0, .5), OY: 0}
	}
	target := at(open)
	for _, s := range islandNotchScales {
		var last []islandRgnPiece
		cuts := 0
		prev := at(rest)
		const frames = 24
		for i := 1; i <= frames; i++ {
			q := island.Ease(float64(i) / frames)
			now := at([3]float64{rest[0] + (open[0]-rest[0])*q, rest[1] + (open[1]-rest[1])*q, rest[2] + (open[2]-rest[2])*q})
			if i == frames {
				now = target // the springs snap to it
			}
			pieces := islandRegionFor(now, prev, target, now == target, float64(s))
			for _, o := range []islandOutlineAt{now, prev, target} {
				for _, p := range islandRegionPieces([]islandOutlineAt{o}, float64(s)) {
					for y := max(p.T, 0); y < p.B; y++ {
						for x := p.L; x < p.R; x++ {
							if !p.contains(x, y) {
								continue
							}
							inside := false
							for _, r := range pieces {
								inside = inside || r.contains(x, y)
							}
							if !inside {
								t.Fatalf("%.2fx frame %d: pixel %d,%d of a notch outside the region", s, i, x, y)
							}
						}
					}
				}
			}
			if !slices.Equal(pieces, last) {
				cuts++
				last = pieces
			}
			prev = now
		}
		if want := islandRegionPieces([]islandOutlineAt{target}, float64(s)); !slices.Equal(last, want) {
			t.Errorf("%.2fx: settled region %+v, want the notch's own", s, last)
		}
		t.Logf("%.2fx: %d region changes in %d frames", s, cuts, frames)
		if cuts > 8 {
			t.Errorf("%.2fx: %d region changes in %d frames", s, cuts, frames)
		}
	}
}
