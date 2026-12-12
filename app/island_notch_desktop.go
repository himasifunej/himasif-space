//go:build !js

package main

import (
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/island"
)

// islandCut is how a notch is cut: the radius of its bottom corners, how
// far down its top corners are square, and its shoulders' size (0: none).
type islandCut struct {
	Radius, Square, Shoulder float64
}

// islandNotchCut is the cut of the notch g (width, height, radius) drawn
// oy DIP from the window's top: hanging from the edge (oy at most 0, up
// out of the window when peeking), its top corners are square and it has
// its concave shoulders, island.NotchShoulder at most; a tired Ace sagging
// below the edge is a pill again. Where little of it shows (peeking, the
// thin line), the shoulder and the bottom corner share what does, so the
// one curve never folds back on itself.
func islandNotchCut(g [4]float64, ox, oy float64) islandCut {
	r := math.Min(g[2], math.Min(g[1], g[0])/2)
	if oy > .5 {
		return islandCut{Radius: r}
	}
	bottom := oy + g[1] // how far the notch reaches into the window
	if bottom <= 0 {
		return islandCut{}
	}
	sh := float64(island.NotchShoulder)
	if sh+r > bottom {
		q := bottom / (sh + r)
		sh, r = sh*q, r*q
	}
	return islandCut{Radius: r, Square: math.Min(r, g[1]), Shoulder: sh}
}

// islandNotchOutline adds the notch's outline to path: w×h at ox, oy,
// cut as cut, in one piece with its shoulders. Closed, it is the shape to
// fill, its top edge above the window; open, it is the ring, which
// follows the shoulders, the sides and the bottom but not the edge.
func islandNotchOutline(path *ui.Path, ox, oy, w, h float32, cut islandCut, closed bool) {
	const k = .5523 // a quarter circle as one cubic
	r, sh, b := float32(cut.Radius), float32(cut.Shoulder), oy+h
	if cut.Square <= 0 {
		// A pill: every corner round.
		path.MoveTo(ox+r, oy).LineTo(ox+w-r, oy).
			CubeTo(ox+w-r+k*r, oy, ox+w, oy+r-k*r, ox+w, oy+r).
			LineTo(ox+w, b-r).
			CubeTo(ox+w, b-r+k*r, ox+w-r+k*r, b, ox+w-r, b).
			LineTo(ox+r, b).
			CubeTo(ox+r-k*r, b, ox, b-r+k*r, ox, b-r).
			LineTo(ox, oy+r).
			CubeTo(ox, oy+r-k*r, ox+r-k*r, oy, ox+r, oy).Close()
		return
	}
	top := min(oy, 0) - 1
	if closed {
		path.MoveTo(ox-sh, top).LineTo(ox-sh, 0)
	} else {
		path.MoveTo(ox-sh, 0)
	}
	if sh > 0 {
		// The left shoulder: a quarter of the circle about (ox-sh, sh),
		// from its top to its right, filled outside.
		path.CubeTo(ox-sh+k*sh, 0, ox, sh-k*sh, ox, sh)
	}
	path.LineTo(ox, b-r).
		CubeTo(ox, b-r+k*r, ox+r-k*r, b, ox+r, b).
		LineTo(ox+w-r, b).
		CubeTo(ox+w-r+k*r, b, ox+w, b-r+k*r, ox+w, b-r).
		LineTo(ox+w, sh)
	if sh > 0 {
		path.CubeTo(ox+w, sh-k*sh, ox+w+sh-k*sh, 0, ox+w+sh, 0)
	}
	if closed {
		path.LineTo(ox+w+sh, top).Close()
	}
}

// islandNotchBody draws the notch, w×h at ox, oy in its parent, and its
// shoulders as one filled shape in ink, under a ring of 1 DIP inside its
// outline: one path, so nothing between the shoulders and the notch can
// show a seam, at any scale and through every frame of a morph.
func islandNotchBody(c *ui.Context, ox, oy, w, h float32, cut islandCut, ink, ring ui.Color) {
	sh := float32(cut.Shoulder)
	ui.Box(c.Key("notch-body")).Absolute().Left(0).Top(0).Size(ox+w+sh+2, max(oy+h, 0)+2).Draw(func(p *ui.Painter, rc ui.Rect) {
		var fill, edge ui.Path
		islandNotchOutline(&fill, rc.X+ox, rc.Y+oy, w, h, cut, true)
		islandNotchOutline(&edge, rc.X+ox, rc.Y+oy, w, h, cut, false)
		p.FillPath(&fill, ink)
		if ring.A > 0 {
			// Stroked twice as wide and kept inside the fill: 1 DIP in.
			p.ClipPath(&fill, func() { p.StrokePath(&edge, 2, ring) })
		}
	})
}

// islandOutlineAt is a notch the window's region covers: its geometry
// (width, height, radius, second circle) at ox, oy DIP in the window.
type islandOutlineAt struct {
	G      [4]float64
	OX, OY float64
}

// islandRgnMargin is how many pixels the window's region reaches past the
// drawn outline: GDI regions are cut on whole pixels, without anti-aliasing,
// and its round shapes are approximations; the window around the drawing
// is transparent, so the margin keeps every soft edge pixel shown and
// clickable, and the desktop gets the rest.
const islandRgnMargin = 2

// islandRgnPiece is one part of the window's region, in pixels: a
// rectangle (L, T, R, B, GDI's right and bottom exclusive), rounded by
// Round pixels when Round > 0, or an ellipse in it when Ellipse, less the
// ellipse in Hole when it has one (not all zero).
type islandRgnPiece struct {
	L, T, R, B int
	Round      int
	Ellipse    bool
	Hole       [4]int
}

// islandRegionPieces are the region's parts covering the outlines o at
// scale s (pixels per DIP): the notch, its square top, its shoulders, the
// second circle, each islandRgnMargin pixels past what is drawn.
func islandRegionPieces(o []islandOutlineAt, s float64) []islandRgnPiece {
	const m = islandRgnMargin
	lo := func(v float64) int { return int(math.Floor(v*s)) - m }
	hi := func(v float64) int { return int(math.Ceil(v*s)) + m }
	var out []islandRgnPiece
	for _, a := range o {
		g, ox, oy := a.G, a.OX, a.OY
		cut := islandNotchCut(g, ox, oy)
		if g[0] > 0 && g[1] > 0 && oy+g[1] > 0 {
			round := int(math.Ceil(2*cut.Radius*s)) + 2*m
			out = append(out, islandRgnPiece{L: lo(ox), T: lo(oy), R: hi(ox + g[0]), B: hi(oy + g[1]), Round: round})
			if cut.Square > 0 {
				// Hanging: square from above the edge to the bottom corners.
				out = append(out, islandRgnPiece{L: lo(ox), T: min(lo(oy), 0), R: hi(ox + g[0]), B: hi(oy + g[1] - cut.Radius)})
			}
			if sh := cut.Shoulder; sh > 0 {
				rad := sh*s - m // the circle drawn outside, m pixels smaller
				for _, left := range [2]bool{true, false} {
					cx := ox - sh
					p := islandRgnPiece{L: lo(ox - sh), T: min(lo(oy), 0), R: lo(ox) + 1, B: hi(sh)}
					if !left {
						cx = ox + g[0] + sh
						p.L, p.R = hi(ox+g[0])-1, hi(ox+g[0]+sh)
					}
					if rad > 0 {
						x, y := cx*s, sh*s
						p.Hole = [4]int{int(math.Round(x - rad)), int(math.Round(y - rad)), int(math.Round(x+rad)) + 1, int(math.Round(y+rad)) + 1}
					}
					out = append(out, p)
				}
			}
		}
		if g[3] > .5 {
			x := ox + g[0] + 8 // island.BubbleGap
			out = append(out, islandRgnPiece{L: lo(x), T: lo(0), R: hi(x + g[3]), B: hi(g[3]), Ellipse: true})
		}
	}
	return out
}

// contains reports whether pixel x, y is in the piece, the way GDI cuts
// it (near enough: its round shapes may differ by a pixel, which the
// margin takes).
func (p islandRgnPiece) contains(x, y int) bool {
	in := func(l, t, r, b int, ellipse bool, round int) bool {
		if x < l || x >= r || y < t || y >= b {
			return false
		}
		fx, fy := float64(x)+.5, float64(y)+.5
		if ellipse {
			rx, ry := float64(r-l)/2, float64(b-t)/2
			dx, dy := (fx-float64(l)-rx)/rx, (fy-float64(t)-ry)/ry
			return dx*dx+dy*dy <= 1
		}
		if round <= 0 {
			return true
		}
		rr := math.Min(float64(round)/2, math.Min(float64(r-l), float64(b-t))/2)
		cx := math.Max(float64(l)+rr, math.Min(fx, float64(r)-rr))
		cy := math.Max(float64(t)+rr, math.Min(fy, float64(b)-rr))
		return (fx-cx)*(fx-cx)+(fy-cy)*(fy-cy) <= rr*rr
	}
	if !in(p.L, p.T, p.R, p.B, p.Ellipse, p.Round) {
		return false
	}
	return p.Hole == [4]int{} || !in(p.Hole[0], p.Hole[1], p.Hole[2], p.Hole[3], true, 0)
}

// islandRgnStep is the grid, in DIP, a moving notch's region snaps out to.
const islandRgnStep = 8

// islandRegionFor is the window's region at scale s for the notch now, the
// last frame's (prev) and where it is going (target). Settled, it is the
// notch's own shape. Moving, it is one rectangle around all three, out to
// a grid of islandRgnStep DIP: a region that changes on every frame of a
// morph makes Windows compose the window anew each time, which flickered;
// this one changes a few times a morph, and the clear window around the
// notch shows nothing where it is wider.
func islandRegionFor(now, prev, target islandOutlineAt, settled bool, s float64) []islandRgnPiece {
	if settled {
		return islandRegionPieces([]islandOutlineAt{now}, s)
	}
	all := islandRegionPieces([]islandOutlineAt{now, prev, target}, s)
	if len(all) == 0 {
		return nil
	}
	b := all[0]
	for _, p := range all[1:] {
		b.L, b.T, b.R, b.B = min(b.L, p.L), min(b.T, p.T), max(b.R, p.R), max(b.B, p.B)
	}
	q := max(1, int(math.Round(islandRgnStep*s)))
	down := func(v int) int { return int(math.Floor(float64(v)/float64(q))) * q }
	up := func(v int) int { return int(math.Ceil(float64(v)/float64(q))) * q }
	return []islandRgnPiece{{L: down(b.L), T: min(down(b.T), 0), R: up(b.R), B: up(b.B)}}
}
