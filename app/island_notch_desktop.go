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
// shoulders as one filled shape in ink: one path, so nothing between the
// shoulders and the notch can show a seam. It has no ring: the window's
// region (islandRegionPieces) cuts its edge a pixel inside the outline,
// where a ring would show as broken bits of line.
func islandNotchBody(c *ui.Context, ox, oy, w, h float32, cut islandCut, ink ui.Color) {
	sh := float32(cut.Shoulder)
	ui.Box(c.Key("notch-body")).Absolute().Left(0).Top(0).Size(ox+w+sh+2, max(oy+h, 0)+2).Draw(func(p *ui.Painter, rc ui.Rect) {
		var fill ui.Path
		islandNotchOutline(&fill, rc.X+ox, rc.Y+oy, w, h, cut, true)
		p.FillPath(&fill, ink)
	})
}

// islandOutlineAt is a notch the window's region covers: its geometry
// (width, height, radius, second circle) at ox, oy DIP in the window.
type islandOutlineAt struct {
	G      [4]float64
	OX, OY float64
	// Inner, when set, is the cut (islandInner's) in place of the one
	// islandNotchCut would give.
	Inner *islandCut
}

// cut is how the outline is cut.
func (o islandOutlineAt) cut() islandCut {
	if o.Inner != nil {
		return *o.Inner
	}
	return islandNotchCut(o.G, o.OX, o.OY)
}

// islandRgnInset is how many pixels inside the drawn outline the window's
// region keeps to. Owners saw what the window holds where it draws nothing
// as black, not as the desktop (#127c): the region of #127b, reaching 2
// pixels past the drawing, drew a dark line around the island, and its
// rectangle while moving black boxes. So every pixel of the region is one
// the notch covers whole, its soft edge outside the region: the edge is
// GDI's, on whole pixels, and clean on any wallpaper.
const islandRgnInset = 1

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

// islandRegionPieces are the region's parts for the outline o at scale s
// (pixels per DIP): the notch, its square top, its shoulders and the
// second circle, each islandRgnInset pixels inside what is drawn.
func islandRegionPieces(o islandOutlineAt, s float64) []islandRgnPiece {
	const m = islandRgnInset
	lo := func(v float64) int { return int(math.Ceil(v*s)) + m }  // a left or top edge
	hi := func(v float64) int { return int(math.Floor(v*s)) - m } // a right or bottom edge
	g, ox, oy := o.G, o.OX, o.OY
	var out []islandRgnPiece
	cut := o.cut()
	if g[0] > 0 && g[1] > 0 && oy+g[1] > 0 {
		round := max(0, int(math.Floor(2*(cut.Radius*s-m))))
		body := islandRgnPiece{L: lo(ox), T: lo(oy), R: hi(ox + g[0]), B: hi(oy + g[1]), Round: round}
		if cut.Square > 0 {
			// Hanging from the edge: its top goes up out of the window,
			// far enough that the rounding of its bottom corners is whole
			// (GDI flattens it in a shorter rectangle).
			body.T = min(body.T, -m, body.B-round-1)
		}
		if body.R > body.L && body.B > body.T {
			out = append(out, body)
			if cut.Square > 0 {
				// Square from above the edge down to the bottom corners.
				if b := int(math.Floor((oy + g[1] - cut.Radius) * s)); b > body.T {
					out = append(out, islandRgnPiece{L: body.L, T: body.T, R: body.R, B: b})
				}
			}
		}
		if sh := cut.Shoulder; sh > 0 && cut.Square > 0 && body.R > body.L {
			rad := sh*s + m // the circle drawn outside, m pixels larger
			y := sh * s
			for _, left := range [2]bool{true, false} {
				cx := (ox - sh) * s
				p := islandRgnPiece{L: int(math.Floor(cx)), T: -m, R: body.L, B: int(math.Floor(y))}
				if !left {
					cx = (ox + g[0] + sh) * s
					p.L, p.R = body.R, int(math.Ceil(cx))
				}
				p.Hole = [4]int{int(math.Floor(cx - rad)), int(math.Floor(y - rad)), int(math.Ceil(cx+rad)) + 1, int(math.Ceil(y+rad)) + 1}
				if p.R > p.L && p.B > p.T {
					out = append(out, p)
				}
			}
		}
	}
	if g[3] > .5 {
		x := ox + g[0] + 8 // island.BubbleGap
		d := islandRgnPiece{L: lo(x), T: lo(0), R: hi(x + g[3]), B: hi(g[3]), Ellipse: true}
		if d.R > d.L && d.B > d.T {
			out = append(out, d)
		}
	}
	return out
}

// contains reports whether pixel x, y is in the piece, the way GDI cuts
// it (near enough: its round shapes may differ by a pixel, which the
// inset takes).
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

// islandInner is a notch inside both a and b: what two frames of a morph
// both draw (islandRegionFor). Its box is in both boxes, its bottom
// corners as round as the rounder, its shoulders as small as the smaller,
// and square at the top only where both hang from the edge.
func islandInner(a, b islandOutlineAt) islandOutlineAt {
	if a.Inner == nil && b.Inner == nil && a.G == b.G && a.OX == b.OX && a.OY == b.OY {
		return a
	}
	left := math.Max(a.OX, b.OX)
	right := math.Min(a.OX+a.G[0], b.OX+b.G[0])
	top := math.Max(a.OY, b.OY)
	bottom := math.Min(a.OY+a.G[1], b.OY+b.G[1])
	if right <= left || bottom <= top || bottom <= 0 {
		return islandOutlineAt{}
	}
	ca, cb := a.cut(), b.cut()
	w, h := right-left, bottom-top
	cut := islandCut{Radius: math.Min(math.Max(ca.Radius, cb.Radius), math.Min(w, h)/2)}
	if ca.Square > 0 && cb.Square > 0 {
		// Hanging, what is above the window does not count.
		cut.Radius = math.Min(math.Max(ca.Radius, cb.Radius), math.Min(w/2, bottom))
		cut.Square = math.Min(cut.Radius, h)
		cut.Shoulder = math.Max(0, math.Min(math.Min(ca.Shoulder, cb.Shoulder), bottom-cut.Radius))
	}
	return islandOutlineAt{G: [4]float64{w, h, cut.Radius, math.Min(a.G[3], b.G[3])}, OX: left, OY: top, Inner: &cut}
}

// islandRegionFor is the window's region at scale s while the island
// draws now, the last frame having drawn prev: inside both, as Windows
// may show the new region with either frame's picture, so none of its
// pixels is ever one that picture leaves empty (black, #127c). Settled,
// it is the notch's own.
func islandRegionFor(now, prev islandOutlineAt, s float64) []islandRgnPiece {
	return islandRegionPieces(islandInner(now, prev), s)
}
