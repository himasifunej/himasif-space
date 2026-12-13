package appui

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Skeletons stand in for a page's content while it loads, in the shape of
// what comes (the owner's 1.0.7 report: switching tabs and Spaces jumped
// through empty states, and counters showed 0 before their number). They
// shimmer as Untukku's Memuat rows did; with reduced motion they stay
// still. A page that already has its data, even a little stale, shows it
// instead and refreshes behind it.

// skeletonsDrawn counts the skeleton blocks drawn, so View can tell a
// frame that shows content from one still waiting for it (ContentShown).
// Frames are built on the UI thread only.
var skeletonsDrawn int

// skeletonFrame is how often a shimmering skeleton redraws: slow enough to
// cost little, fast enough to look smooth.
const skeletonFrame = 80 * time.Millisecond

// skeletonOpacity is the shimmer of the i-th block at now: between .55 and
// 1, each block a little behind the one before.
func skeletonOpacity(c *ui.Context, i int) float32 {
	skeletonsDrawn++
	if c.Preferences().ReduceMotion {
		return .8
	}
	c.After(skeletonFrame)
	return float32(.55 + .45*(1+math.Sin(float64(c.Now().UnixMilli())/190-float64(i)*.6))/2)
}

// skeletonColor is the block's fill: the border's tone on the surface, so it
// reads on cards and on the page alike.
func skeletonColor(t *ui.Theme) ui.Color { return spaceMix(t.Border, t.Surface, .35) }

// skeletonBar is one grey block of w×h (w 0 fills the width); key tells
// it from its siblings, i is its place in the shimmer.
func skeletonBar(c *ui.Context, key string, i int, w, h float32) ui.Element {
	t := c.Theme()
	b := ui.Box(c.Key("sk-" + key)).Height(h).Radius(min(6, h/2)).Background(skeletonColor(t)).Opacity(skeletonOpacity(c, i)).Shrink(0)
	if w > 0 {
		b.Width(w).Shrink(1).MinWidth(0)
	} else {
		b.FillWidth()
	}
	return b
}

// skeletonNumber stands in for a count not loaded yet, never a 0: a block
// as tall as the number's line.
func skeletonNumber(c *ui.Context, key string, size float32) ui.Element {
	return ui.Box(c.Key("sk-num-"+key)).Width(size*1.2).Height(size*.8).Margin(size*.15, 0).Radius(4).
		Background(skeletonColor(c.Theme())).Opacity(skeletonOpacity(c, 0)).Shrink(0)
}

// skeletonRows are n rows of a list or a table: a round mark, a title and
// a line under it, as the member and content rows.
func skeletonRows(c *ui.Context, key, label string, n int) {
	t := c.Theme()
	ui.Column(c.Key("sk-rows-"+key)).FillWidth().MinWidth(0).Label(label).Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
		for i := range n {
			row := ui.Row(c.Key(i)).FillWidth().MinWidth(0).Gap(12).Padding(14, 16).AlignItems(ui.Center)
			if i > 0 {
				row.BorderWidth(1, 0, 0, 0).BorderColor(t.Border)
			}
			row.Children(func() {
				ui.Box(c.Key("dot")).Size(36, 36).Radius(18).Background(skeletonColor(t)).Opacity(skeletonOpacity(c, i)).Shrink(0)
				ui.Column(c.Key("lines")).Grow(1).MinWidth(0).Gap(8).Children(func() {
					skeletonBar(c, "title", i, float32(180+40*(i%3)), 12)
					skeletonBar(c, "line", i+1, float32(120+30*((i+1)%3)), 10)
				})
			})
		}
	})
}

// skeletonTiles are n stat tiles of a grid (Beranda's KPIs): a label, a
// number and a line, each the tile's own shape.
func skeletonTiles(c *ui.Context, key string, cols, n int, tall bool) {
	t := c.Theme()
	ui.Grid(c.Key("sk-tiles-" + key)).FillWidth().Columns(cols).Gap(16).Children(func() {
		for i := range n {
			ui.Column(c.Key(i)).MinWidth(0).Padding(16).Gap(10).Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
				skeletonBar(c, "label", i, 90, 10)
				skeletonBar(c, "value", i+1, 56, 24)
				if tall {
					skeletonBar(c, "detail", i+2, 0, 10)
					skeletonBar(c, "spark", i+3, 0, 30)
				}
			})
		}
	})
}

// skeletonPanel is a panel with a heading and a few lines, as Beranda's.
func skeletonPanel(c *ui.Context, key string, lines int, span float32, wide bool) {
	t := c.Theme()
	p := ui.Column(c.Key("sk-panel-"+key)).MinWidth(0).Padding(16).Gap(12).Radius(12).Background(t.Surface).Border(1, t.Border)
	if wide {
		p.Basis(0).Grow(span)
	} else {
		p.FillWidth()
	}
	p.Children(func() {
		skeletonBar(c, "head", 0, 140, 14)
		for i := range lines {
			skeletonBar(c, fmt.Sprint("line", i), i+1, 0, 28)
		}
	})
}

// skeletonBoard is the task board while its tasks load: four columns, each
// a heading and a few cards.
func skeletonBoard(c *ui.Context, phone bool) {
	t := c.Theme()
	cols := 4
	if phone {
		cols = 1
	}
	ui.Row(c.Key("sk-board")).Grow(1).MinHeight(0).FillWidth().MinWidth(0).Gap(12).Padding(phoneSize(phone, 12, 18), phoneSize(phone, 12, 22)).Label("Memuat tugas").Children(func() {
		for col := range cols {
			ui.Column(c.Key(col)).Basis(0).Grow(1).MinWidth(0).Gap(10).Children(func() {
				skeletonBar(c, "head", col, 96, 12).Margin(4, 0)
				for i := range 3 - col%2 {
					ui.Column(c.Key(fmt.Sprint("card", i))).FillWidth().Padding(12).Gap(8).Radius(10).Background(t.Surface).Border(1, t.Border).Children(func() {
						skeletonBar(c, "title", col+i, 0, 12)
						skeletonBar(c, "line", col+i+1, 110, 10)
						ui.Row(c).Gap(8).Padding(6, 0, 0, 0).Children(func() {
							ui.Box(c.Key("av")).Size(22, 22).Radius(11).Background(skeletonColor(t)).Opacity(skeletonOpacity(c, col+i)).Shrink(0)
							skeletonBar(c, "who", col+i+2, 70, 10).AlignSelf(ui.Center)
						})
					})
				}
			})
		}
	})
}
