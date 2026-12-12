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
// its concave shoulders, as tall as it, island.NotchShoulder at most; a
// tired Ace sagging below the edge is a pill again.
func islandNotchCut(g [4]float64, ox, oy float64) islandCut {
	r := math.Min(g[2], g[1]/2)
	if oy > .5 {
		return islandCut{Radius: r}
	}
	bottom := oy + g[1] // how far the notch reaches into the window
	if bottom <= 0 {
		return islandCut{}
	}
	return islandCut{
		Radius:   r,
		Square:   math.Min(r, g[1]),
		Shoulder: math.Min(island.NotchShoulder, bottom),
	}
}

// islandShoulders draws the notch's concave shoulders, of size sh, at the
// top edge beside a notch from ox to ox+w, in color.
func islandShoulders(c *ui.Context, ox, w, sh float32, color ui.Color) {
	if sh <= 0 {
		return
	}
	const k = .5523 // a quarter circle as one cubic
	for _, right := range [2]bool{false, true} {
		x := ox - sh
		if right {
			x = ox + w
		}
		ui.Box(c).Absolute().Left(x).Top(0).Size(sh, sh).Draw(func(p *ui.Painter, r ui.Rect) {
			var path ui.Path
			if right {
				// From the notch's side, along the edge, then the curve back.
				path.MoveTo(r.X, r.Y).LineTo(r.X+sh, r.Y).
					CubeTo(r.X+sh-k*sh, r.Y, r.X, r.Y+sh-k*sh, r.X, r.Y+sh).Close()
			} else {
				path.MoveTo(r.X+sh, r.Y).LineTo(r.X+sh, r.Y+sh).
					CubeTo(r.X+sh, r.Y+sh-k*sh, r.X+k*sh, r.Y, r.X, r.Y).Close()
			}
			p.FillPath(&path, color)
		})
	}
}
