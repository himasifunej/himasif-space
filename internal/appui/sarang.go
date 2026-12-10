package appui

import (
	_ "embed"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// Sarang, direction B of the front door (canvas 50a3046c12de, chosen by
// the owner): the honeycomb of the HIMASIF logo and Space's cube behind
// every screen before the shell, and Ace's island as the centre of it,
// which greets, loads and reports what went wrong. On a phone the island
// sits at the top of the screen, as the Dynamic Island does.
//
// The honeycomb is one small tile (the web boot's SVG, 84 × 144) drawn
// across the window, faded by an ellipse around the island and dimmed
// behind the form, each edge by where it is; a dozen cells
// near the island light up and fade in a ripple, changing only their
// opacity. No video, no blur. With less motion the pattern stands still.

//go:embed assets/sarang-sel.svg
var sarangCellData []byte

var (
	sarangCell = ui.MustParseSVG(sarangCellData)
)

const (
	// sarangTileW × sarangTileH is the tile: a hexagon and the line down
	// to the next row, which make the offset hexagons between.
	sarangTileW, sarangTileH = 84, 144
	// sarangCycle is a cell's: lit within the first 18%, dark again by 36%.
	sarangCycle = 9 * time.Second
	sarangPeak  = .09
)

// Ace's island never changes colour with the theme: Ace is black.
var (
	islandBlack  = ui.Hex("#000000")
	islandBorder = ui.Hex("#2b2821")
	islandText   = ui.Hex("#efebe3")
	islandEye    = ui.Hex("#ffffff")
	sarangAccent = ui.Hex("#d7c3a0")
)

// islandMood is what Ace is doing.
type islandMood int

const (
	moodCalm  islandMood = iota
	moodBusy             // the island runs, as a progress bar
	moodError            // the eyes squint
)

// doorDims are the front door's sizes: the desktop's, or the phone's
// below mobileMaxWidth.
type doorDims struct {
	phone                    bool
	islandTop, islandH       float32
	eyeW, eyeH, eyeGap, font float32
	padTop, side             float32
}

func doorDimsFor(c *ui.Context) doorDims {
	if isMobile(c) {
		return doorDims{phone: true, islandTop: 10, islandH: 38, eyeW: 8, eyeH: 12, eyeGap: 6, font: 13, padTop: 84, side: 16}
	}
	return doorDims{islandTop: 96, islandH: 52, eyeW: 10, eyeH: 16, eyeGap: 8, font: 15, padTop: 196, side: 32}
}

// sarangColors are the door's background and the honeycomb's line on the
// current theme: on the dark one a little darker than the shell, as the
// design's #11110f.
func sarangColors(t *ui.Theme) (bg, line ui.Color) {
	if t.Dark {
		bg = spaceMix(t.Background, ui.Hex("#000000"), .19)
		return bg, spaceMix(t.Border, bg, .3)
	}
	return t.Background, spaceMix(t.Border, t.Background, .45)
}

// sarangFalloff is a radial gradient's stops, from the centre (0) to
// the ellipse's edge (1).
func sarangFalloff(d float64, stops [][2]float64) float64 {
	if d <= stops[0][0] {
		return stops[0][1]
	}
	for i := 1; i < len(stops); i++ {
		if d <= stops[i][0] {
			a, b := stops[i-1], stops[i]
			return a[1] + (b[1]-a[1])*(d-a[0])/(b[0]-a[0])
		}
	}
	return stops[len(stops)-1][1]
}

// sarangAlpha is how much of the honeycomb's line shows at (x, y) of a
// w × h door: the mask around the island, less the shade behind the form.
func sarangAlpha(x, y, w, h float64, phone bool) float64 {
	ell := func(cx, cy, rx, ry float64) float64 {
		return math.Hypot((x-cx)/rx, (y-cy)/ry)
	}
	if phone {
		m := sarangFalloff(ell(w*.5, h*.08, w*.95, h*.7), [][2]float64{{0, 1}, {.6, .4}, {.9, 0}})
		v := sarangFalloff(ell(w*.5, h*.45, w*.8, h*.45), [][2]float64{{0, .9}, {.75, 0}})
		return m * (1 - v)
	}
	m := sarangFalloff(ell(w*.5, h*.2, w*.7, h*.8), [][2]float64{{0, 1}, {.55, .35}, {.85, 0}})
	v := sarangFalloff(ell(w*.5, h*.62, w*.6, h*.55), [][2]float64{{0, .92}, {.7, 0}})
	return m * (1 - v)
}

// sarangLit is a lit cell: where its hexagon is, and its delay in the
// ripple.
type sarangLit struct {
	x, y  float32
	delay time.Duration
}

var (
	sarangLitMu    sync.Mutex
	sarangLitCache = map[[3]int][]sarangLit{}
)

// sarangCells are the dozen cells around the island at (cx, cy) of a
// door w wide and h high that light up, the delay growing with their
// distance from the island.
func sarangCells(w, h, cx, cy float32) []sarangLit {
	key := [3]int{int(w), int(h), int(cy)}
	sarangLitMu.Lock()
	defer sarangLitMu.Unlock()
	if cells, ok := sarangLitCache[key]; ok {
		return cells
	}
	type centre struct{ x, y, d float64 }
	var cs []centre
	for j := -1; j <= int(h)/sarangTileH+1; j++ {
		for i := -1; i <= int(w)/sarangTileW+1; i++ {
			for _, p := range [][2]float64{{42 + 84*float64(i), 48 + 144*float64(j)}, {84 * float64(i), 120 + 144*float64(j)}} {
				cs = append(cs, centre{p[0], p[1], math.Hypot(p[0]-float64(cx), p[1]-float64(cy))})
			}
		}
	}
	sort.SliceStable(cs, func(a, b int) bool { return cs[a].d < cs[b].d })
	var out []sarangLit
	for _, n := range []int{1, 2, 4, 6, 9, 11, 15, 19, 24, 30, 37, 45} {
		if n < len(cs) {
			p := cs[n]
			out = append(out, sarangLit{float32(p.x - 42), float32(p.y - 48), time.Duration(p.d / 140 * float64(time.Second))})
		}
	}
	if len(sarangLitCache) > 16 {
		clear(sarangLitCache)
	}
	sarangLitCache[key] = out
	return out
}

// sarangLight is a cell's opacity at elapsed into its cycle.
func sarangLight(elapsed time.Duration) float32 {
	f := float64(elapsed%sarangCycle) / float64(sarangCycle)
	if f < 0 {
		f++
	}
	ease := func(x float64) float64 { return (1 - math.Cos(math.Pi*x)) / 2 }
	switch {
	case f < .18:
		return float32(sarangPeak * ease(f/.18))
	case f < .36:
		return float32(sarangPeak * (1 - ease((f-.18)/.18)))
	}
	return 0
}

// sarangStill is a cell's opacity when the desktop asks for less motion:
// a pattern that stays, lighter as it goes out.
func sarangStill(i int) float32 { return float32(.06 - .004*float64(i)) }

// sarangEdges are the tile's own edges (sarang.svg's path, the web
// boot's tile): five sides of the hexagon and the line down; the left
// side is the tile before's right one.
var sarangEdges = [][4]float32{{42, 0, 84, 24}, {84, 24, 84, 72}, {84, 72, 42, 96}, {42, 96, 0, 72}, {0, 24, 42, 0}, {42, 96, 42, 144}}

// sarangLayer is the honeycomb's lines drawn once into a canvas, again
// only when the door's size, the theme or the layout changes.
type sarangLayer struct {
	cv    *ui.Canvas
	key   [4]int
	color ui.Color
}

// sarangPainter paints the honeycomb into r, under the element's
// children: the lines, each edge as bright as the mask says where it is,
// then the lit cells around the island islandY DIPs from the top. still
// stops the cells.
func (a *App) sarangPainter(c *ui.Context, layer *sarangLayer, islandY float32, phone, still bool) func(p *ui.Painter, r ui.Rect) {
	_, line := sarangColors(c.Theme())
	return func(p *ui.Painter, r ui.Rect) {
		s := p.Scale()
		pw, ph := int(math.Ceil(float64(r.W*s))), int(math.Ceil(float64(r.H*s)))
		phoneKey := 0
		if phone {
			phoneKey = 1
		}
		key := [4]int{pw, ph, phoneKey, int(s * 100)}
		if layer.cv == nil || layer.key != key || layer.color != line {
			layer.cv, layer.key, layer.color = ui.NewCanvas(pw, ph), key, line
			// Each edge a small stroke of its own: drawn once, the layer
			// shows as an image until the size or theme changes.
			layer.cv.Draw(p, func(cp *ui.Painter) {
				var path ui.Path
				for j := 0; j <= int(r.H/sarangTileH)+1; j++ {
					for i := -1; i <= int(r.W/sarangTileW)+1; i++ {
						x0, y0 := float32(i*sarangTileW), float32(j*sarangTileH)
						for _, e := range sarangEdges {
							mx, my := x0+(e[0]+e[2])/2, y0+(e[1]+e[3])/2
							al := sarangAlpha(float64(mx), float64(my), float64(r.W), float64(r.H), phone)
							if al < .02 {
								continue
							}
							path.Reset().MoveTo((x0+e[0])*s, (y0+e[1])*s).LineTo((x0+e[2])*s, (y0+e[3])*s)
							cp.StrokePath(&path, s, line.Alpha(float32(al)))
						}
					}
				}
			})
		}
		p.Image(layer.cv.Bitmap(), r, ui.FillBox)
		now := p.Now()
		for i, cell := range sarangCells(r.W, r.H, r.W/2, islandY) {
			o := sarangStill(i)
			if !still {
				o = sarangLight(time.Duration(now.UnixNano()) - cell.delay)
			}
			if o <= .002 {
				continue
			}
			p.Icon(sarangCell, ui.Rect{X: r.X + cell.x, Y: r.Y + cell.y, W: 84, H: 96}, sarangAccent.Alpha(o))
		}
		if !still {
			// Opacity alone, slow: a low rate is as smooth.
			p.AnimationFrameRate(20)
		}
	}
}

// aceIsland is Ace with a line: the black pill, its eyes, and what it
// says. Busy, a fill runs through it; an error, the eyes squint. Less
// motion: no run and no blink, a still fill for busy.
func aceIsland(c *ui.Context, d doorDims, line string, mood islandMood) {
	still := c.Preferences().ReduceMotion
	h := d.islandH
	ui.Box(c.Key("ace-halo")).Padding(6).Radius(h/2 + 6).Background(sarangAccent.Alpha(.05)).MaxWidth(islandMax(c, d)).Children(func() {
		isl := ui.Row(c.Key("ace-island")).Height(h).Radius(h/2).Background(islandBlack).Border(1, islandBorder).Clip().
			AlignItems(ui.Center).Gap(d.eyeGap+6).Padding(0, h*.42, 0, h*.35).MinWidth(0).
			Role(ui.RoleStatus).Label("Ace: " + line)
		isl.Draw(func(p *ui.Painter, r ui.Rect) {
			if mood != moodBusy {
				return
			}
			part := float32(.6)
			if !still {
				part = splashFloat(p.Now(), 1400*time.Millisecond)
				p.AnimationFrame()
			}
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * part, H: r.H}, sarangAccent.Alpha(.2), r.H/2)
		})
		isl.Children(func() {
			eyes := ui.Box(c.Key("ace-eyes")).Size(d.eyeW*2+d.eyeGap, d.eyeH).Shrink(0)
			eyes.Draw(func(p *ui.Painter, r ui.Rect) {
				open := float32(1)
				if mood == moodError {
					open = .55
				}
				if !still {
					open *= aceBlink(p.Now())
					p.After(aceNextBlink(p.Now()))
				}
				eh := d.eyeH * open
				for i := range 2 {
					x := r.X + float32(i)*(d.eyeW+d.eyeGap)
					p.Fill(ui.Rect{X: x, Y: r.Y + (d.eyeH-eh)/2, W: d.eyeW, H: eh}, islandEye, min(d.eyeW/2, eh/2))
				}
			})
			if line != "" {
				ui.Text(c, line).FontSize(d.font).TextColor(islandText).MaxLines(1).MinWidth(0).Shrink(1)
			}
		})
	})
}

// islandMax keeps the island inside a phone's screen.
func islandMax(c *ui.Context, d doorDims) float32 {
	w, _ := c.Size()
	if d.phone {
		return max(120, w-24)
	}
	return min(560, w-48)
}

// splashFloat is how far now is through a loop of period, eased in and out.
func splashFloat(now time.Time, period time.Duration) float32 {
	x := float64(time.Duration(now.UnixNano())%period) / float64(period)
	return float32(splashInOut(x))
}

// aceBlink is how open Ace's eyes are at now: a blink every five seconds,
// shut and open again within 150 ms.
func aceBlink(now time.Time) float32 {
	const every = 5 * time.Second
	at := time.Duration(now.UnixNano()) % every
	if at > 150*time.Millisecond {
		return 1
	}
	x := float64(at) / float64(150*time.Millisecond)
	return float32(1 - .85*math.Sin(math.Pi*x))
}

// aceNextBlink is when the eyes next move.
func aceNextBlink(now time.Time) time.Duration {
	const every = 5 * time.Second
	at := time.Duration(now.UnixNano()) % every
	if at <= 150*time.Millisecond {
		return 16 * time.Millisecond
	}
	return every - at
}

// frontDoor is a screen of the door: the honeycomb, Ace's island saying
// line, the form body in a column 392 wide under it, and the footer. The
// form scrolls under the island on a short window.
func (a *App) frontDoor(c *ui.Context, line string, mood islandMood, body func()) {
	t := c.Theme()
	d := doorDimsFor(c)
	bg, _ := sarangColors(t)
	still := c.Preferences().ReduceMotion
	_, wh := c.Size()
	if bar := c.TitleBar(); bar.Height > 0 {
		wh -= bar.Height
	}
	ui.Box(c.Key("door")).Fill().Background(bg).Clip().Draw(a.sarangPainter(c, &a.sarangDoor, d.islandTop+d.islandH/2, d.phone, still)).Children(func() {
		ui.Scroll(c.Key("door-scroll")).Fill().Children(func() {
			ui.Column(c.Key("door-page")).FillWidth().MinHeight(wh).AlignItems(ui.Center).Padding(d.padTop, d.side, 16, d.side).Children(func() {
				ui.Column(c.Key("door-form")).FillWidth().MaxWidth(392).Gap(16).Children(body)
				ui.Box(c.Key("door-gap")).Grow(1).MinHeight(40)
				a.doorFoot(c, d)
			})
		})
		ww, _ := c.Size()
		ui.Row(c.Key("door-island")).Absolute().Left(0).Top(d.islandTop - 6).Width(ww).Justify(ui.Center).PassThrough().Children(func() {
			aceIsland(c, d, line, mood)
		})
	})
}

// doorFoot is the door's footer: HIMASIF, and the server and version.
func (a *App) doorFoot(c *ui.Context, d doorDims) {
	t := c.Theme()
	ui.Row(c.Key("door-foot")).FillWidth().Wrap().Justify(ui.Center).AlignItems(ui.Center).Gap(24).Children(func() {
		ui.Row(c.Key("door-org")).AlignItems(ui.Center).Gap(8).Children(func() {
			if logo := divisionLogo("bph"); logo != nil {
				ui.Image(c, logo).Size(20, 20).Fit(ui.Contain).Label("HIMASIF")
			}
			// The phone's line is the design's, short enough for one line.
			org, size := "Ruang Kerja HIMASIF · Sistem Informasi · Universitas Jember", float32(12)
			if d.phone {
				org, size = "HIMASIF · Sistem Informasi · Universitas Jember", 11
			}
			ui.Text(c, org).FontSize(size).TextColor(t.TextMuted).MaxLines(1)
		})
		server := strings.TrimSuffix(a.ServerURL, "/")
		if a.Version != "" {
			server += " · " + a.Version
		}
		if server != "" {
			ui.Text(c, server).FontSize(12).Font(FontMono).TextColor(t.TextMuted).TextAlign(ui.Center)
		}
	})
}

// doorTitle and doorLead open a door's form.
func doorTitle(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(24).FontWeight(600).LineHeight(1.25).FillWidth().TextAlign(ui.Center).Role(ui.RoleText)
}

func doorLead(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(14).LineHeight(1.55).TextColor(c.Theme().TextMuted).FillWidth().TextAlign(ui.Center)
}

// doorFine is the small print under a form.
func doorFine(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(12).LineHeight(1.5).TextColor(c.Theme().TextMuted).FillWidth()
}

// doorInputBg is an input's well, darker than the door on the dark theme.
func doorInputBg(t *ui.Theme) ui.Color {
	bg, _ := sarangColors(t)
	if t.Dark {
		return bg
	}
	return t.Surface
}

// doorInput styles a text input of the door: 44 high, rounded, its well.
func doorInput(c *ui.Context, e ui.Element) ui.Element {
	t := c.Theme()
	return e.MinHeight(44).Radius(10).Background(doorInputBg(t))
}

// doorButton is a door's full-width button, 44 high: primary in the
// accent, otherwise outlined.
func doorButton(c *ui.Context, key, label string, primary bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Label(label).Row().FillWidth().Center().Gap(8).MinHeight(44).Padding(0, 18).Radius(10).Transition(motionState)
	if primary {
		b.Background(t.Accent).TextColor(t.AccentText).Border(1, t.Accent)
		if b.Hovered() {
			b.Background(t.AccentHover)
		}
	} else {
		b.Background(t.Surface).TextColor(t.Text).Border(1, t.Border)
		if b.Hovered() {
			b.Background(t.SurfaceHover)
		}
	}
	b.FocusRing(b.FocusVisible())
	b.Children(func() { ui.Text(c, label).FontSize(14).FontWeight(500).MaxLines(1) })
	return onbPress(b)
}

// doorLink is a quiet text button under a form, 44 high to tap.
func doorLink(c *ui.Context, key, label string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Label(label).Row().AlignItems(ui.Center).MinHeight(44).Padding(0, 2).Radius(8).TextColor(t.TextMuted).Transition(motionState)
	if b.Hovered() || b.Pressed() {
		b.TextColor(t.Text)
	}
	b.FocusRing(b.FocusVisible())
	b.Children(func() { ui.Text(c, label).FontSize(13).FontWeight(500).MaxLines(1) })
	return b
}

// doorLinks lays links out across the form, the first at the start.
func doorLinks(c *ui.Context, key string, fn func()) {
	ui.Row(c.Key("door-links-"+key)).FillWidth().Wrap().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Margin(-6, 0, 0, 0).Children(fn)
}

// doorError is a form's error, in a box with the alert icon, read out.
func doorError(c *ui.Context, msg string) {
	if msg == "" {
		return
	}
	t := c.Theme()
	ui.Row(c.Key("door-error")).FillWidth().Gap(10).AlignItems(ui.Start).Padding(12, 14).Radius(10).
		Background(spaceMix(t.Danger, t.Background, .88)).Border(1, spaceMix(t.Danger, t.Background, .6)).Role(ui.RoleStatus).Label(msg).Children(func() {
		ui.Icon(c, spaceIcon("alert")).Size(16, 16).TextColor(t.Danger).Shrink(0).Margin(1, 0, 0, 0)
		ui.Text(c, msg).FontSize(13).LineHeight(1.45).Grow(1).MinWidth(0)
	})
}

// doorNote is a quiet box with a title and a line: ok, info or warn.
func doorNote(c *ui.Context, kind, title, text string) {
	t := c.Theme()
	icon, color := "info", t.TextMuted
	switch kind {
	case "ok":
		icon, color = "check", t.Success
	case "warn":
		icon, color = "alert", t.Accent
	}
	ui.Row(c.Key("door-note-"+title)).FillWidth().Gap(10).AlignItems(ui.Start).Padding(12, 14).Radius(10).
		Background(spaceMix(t.Surface, t.Background, .4)).Border(1, t.Border).Role(ui.RoleStatus).Children(func() {
		ui.Icon(c, spaceIcon(icon)).Size(16, 16).TextColor(color).Shrink(0).Margin(1, 0, 0, 0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			if title != "" {
				ui.Text(c, title).FontSize(13).FontWeight(600)
			}
			if text != "" {
				ui.Text(c, text).FontSize(13).LineHeight(1.45).TextColor(t.TextMuted)
			}
		})
	})
}

// doorFacts are an invitation's facts, label and value per line.
func doorFacts(c *ui.Context, rows [][2]string) {
	t := c.Theme()
	ui.Column(c.Key("door-facts")).FillWidth().Gap(8).Padding(14, 16).Radius(10).Border(1, t.Border).Children(func() {
		for _, row := range rows {
			value := strings.TrimSpace(row[1])
			if value == "" {
				value = "Belum tersedia"
			}
			ui.Row(c.Key(row[0])).FillWidth().Gap(16).AlignItems(ui.Start).Children(func() {
				ui.Text(c, row[0]).FontSize(13).TextColor(t.TextMuted).Width(112).Shrink(0)
				ui.Text(c, value).FontSize(13).Grow(1).MinWidth(0).Selectable()
			})
		}
	})
}

// loginIsland is what Ace says on the login: busy signing in, the
// error, the notice that brought the person here, a goodbye, or hello.
// Server errors are matched by their words, which internal/server says.
func loginIsland(busy bool, loginErr, notice string, farewell bool) (string, islandMood) {
	switch {
	case busy:
		return "Memeriksa akunmu", moodBusy
	case loginErr != "":
		for _, m := range []struct{ has, line string }{
			{"Terlalu banyak", "Istirahat sebentar, lalu coba lagi"},
			{"banyak permintaan masuk", "Server sedang ramai, coba lagi sebentar"},
			{"dinonaktifkan", "Akun ini sedang dinonaktifkan"},
			{"kata sandi salah", "Kata sandinya belum cocok"},
			{"Isi email dan kata sandi", "Isi email dan kata sandimu dulu, ya"},
			{"menghubungi server", "Server belum terjangkau"},
		} {
			if strings.Contains(loginErr, m.has) {
				return m.line, moodError
			}
		}
		return "Ada yang belum beres", moodError
	case notice != "":
		for _, m := range []struct{ has, line string }{
			{"Sesi berakhir", "Sesimu berakhir, masuk lagi, ya"},
			{"Kata sandi berhasil dipulihkan", "Kata sandi baru tersimpan"},
			{"Serah terima admin berhasil", "Serah terima selesai"},
			{"admin organisasi", "Masuk sebagai admin dulu, ya"},
			{"email undangan", "Masuk dengan email undangan, ya"},
		} {
			if strings.Contains(notice, m.has) {
				return m.line, moodCalm
			}
		}
		return "Halo, masuk dulu, ya", moodCalm
	case farewell:
		return "Sampai jumpa lagi", moodCalm
	}
	return "Halo, masuk dulu, ya", moodCalm
}

// noSpaceSarang is Space saya with no Space at all: a piece of the
// door's honeycomb with Ace saying so, how to join, and the way out.
func (a *App) noSpaceSarang(c *ui.Context) {
	t := c.Theme()
	bg, _ := sarangColors(t)
	d := doorDimsFor(c)
	// The island here is the phone's, at any width: a panel, not a page.
	d.islandTop, d.islandH, d.eyeW, d.eyeH, d.eyeGap, d.font = 24, 38, 8, 12, 6, 13
	still := c.Preferences().ReduceMotion
	ui.Box(c.Key("no-space")).FillWidth().Radius(16).Border(1, t.Border).Background(bg).Clip().Draw(a.sarangPainter(c, &a.sarangPanel, d.islandTop+d.islandH/2, true, still)).Children(func() {
		ui.Column(c.Key("no-space-body")).FillWidth().AlignItems(ui.Center).Padding(d.islandTop, 16, 24, 16).Gap(24).Children(func() {
			aceIsland(c, d, "Belum ada Space untukmu", moodCalm)
			ui.Column(c.Key("no-space-form")).FillWidth().MaxWidth(392).Gap(16).Children(func() {
				doorTitle(c, "Belum ada Space")
				doorLead(c, "Gunakan undangan dari kadiv atau hubungi pengelola untuk mendapatkan akses.")
				doorNote(c, "info", "Cara bergabung", "Minta undangan dari kadiv divisimu. Begitu undangan diterima, Space-nya langsung muncul di sini.")
				if doorButton(c, "no-space-paste", "Buka tautan undangan", true).Clicked() {
					a.openAccountLink()
				}
				doorLinks(c, "no-space", func() {
					if doorLink(c, "no-space-out", "Keluar").Disabled(a.loggingOut).Clicked() {
						a.logout()
					}
				})
			})
		})
	})
}
