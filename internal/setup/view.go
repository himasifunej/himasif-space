package setup

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/island"
)

// The window of canvas f7630851126f, design C, in DIPs.
const (
	WindowWidth  = 460
	WindowHeight = 320
	// CellCount is the Sarang's cells across the progress.
	CellCount = 14
)

// Fonts the view names; tools/spacesetup registers the faces (the same
// IBM Plex as the app, internal/appui/assets/fonts).
const (
	FontSans = "IBM Plex Sans"
	FontMono = "IBM Plex Mono"
)

// The colours of the design: Sarang dark.
var (
	colBackground = ui.Hex("#151411")
	colHex        = ui.Hex("#2a2720")
	colBorder     = ui.Hex("#363229")
	colText       = ui.Hex("#e9e5dc")
	colMuted      = ui.Hex("#8a8376")
	colNote       = ui.Hex("#aaa294")
	colAccent     = ui.Hex("#d7c3a0")
	colAccentHov  = ui.Hex("#e3d2b3")
	colOnAccent   = ui.Hex("#1b1a16")
	colPill       = ui.Hex("#000000")
	colEyes       = ui.Hex("#f2efe8")
	colMarkBack   = ui.Hex("#25241f")
	colMark       = ui.Hex("#dfcba8")
	colGhost      = ui.Hex("#1d1c17")
	colGhostHov   = ui.Hex("#26241e")
	colControlHov = ui.Hex("#24221d")
	colDanger     = ui.Hex("#e0a48f")
)

// Window is the view's link to its window: tools/spacesetup gives the
// MyGo window's Minimize and Close.
type Window struct {
	Minimize, Close func()
}

// View draws the installer for c; eyes keeps Ace's blinking between
// frames.
type View struct {
	C    *Controller
	Win  Window
	eyes island.Eyes
}

// Draw is the window's content.
func (v *View) Draw(c *ui.Context) {
	ctl := v.C
	// Square: Windows 11 rounds the window itself (CornerRadius), and
	// Windows 10 keeps its corners square, where a drawn radius would show
	// the window's own corners.
	ui.Column(c).Fill().Background(colBackground).Border(1, colBorder).Clip().DragWindow().
		Draw(drawHoneycomb).Font(FontSans).TextColor(colText).AlignItems(ui.Center).Children(func() {
		v.controls(c)
		switch ctl.State {
		case Ready:
			v.pill(c, "open", "Hai, aku Ace.")
			v.mark(c, 52, "Space", "Ruang Kerja HIMASIF · "+ctl.Payload.Version)
			if primary(c, "install", ctl.Action()).Clicked() {
				ctl.Install()
			}
			ui.Text(c, ctl.Where()).Font(FontMono).FontSize(11.5).TextColor(colMuted).Margin(12, 24, 0, 24).MaxLines(1)
		case AskClose:
			v.pill(c, "open", "Space masih terbuka.")
			message(c, "Tutup Space dulu?", fmt.Sprintf("Pemasang akan menutup Space, lalu memasang Space %s. Setelah itu Space terbuka lagi.", ctl.Payload.Version))
			ui.Row(c).Gap(8).Margin(22, 0, 0, 0).Children(func() {
				if ghost(c, "back", "Batal", false).Clicked() {
					ctl.Back()
				}
				if ghost(c, "close-install", "Tutup Space dan pasang", true).Clicked() {
					ctl.CloseAndInstall()
				}
			})
		case Installing:
			v.pill(c, "open", "Sebentar ya…")
			title := map[string]string{"Perbarui Space": "Memperbarui Space", "Pasang ulang": "Memasang ulang Space"}[ctl.Action()]
			if title == "" {
				title = "Memasang Space"
			}
			v.mark(c, 44, title, ctl.Payload.Version)
			v.progress(c, ctl.Fraction, ctl.Doing)
		case Done:
			v.pill(c, "happy", "Siap! Membuka Space…")
			v.mark(c, 44, "Space terpasang", ctl.Payload.Version)
			v.progress(c, 1, ctl.Doing)
		case Failed:
			v.pill(c, "shut", "Aduh.")
			f := ctl.Failure
			if f == nil {
				f = &Failure{Title: "Pemasangan gagal"}
			}
			message(c, f.Title, f.Detail)
			ui.Row(c).Gap(8).Margin(22, 0, 0, 0).Children(func() {
				if ghost(c, "quit", "Tutup", ctl.sys == nil).Clicked() {
					v.close()
				}
				if ctl.sys != nil && ghost(c, "retry", "Coba lagi", true).Clicked() {
					ctl.Retry()
				}
			})
		}
	})
}

func (v *View) close() {
	if v.C.Busy() {
		return
	}
	if v.Win.Close != nil {
		v.Win.Close()
	}
}

// controls are the window's own minimize and close, at the top right.
func (v *View) controls(c *ui.Context) {
	ui.Row(c.Key("controls")).Absolute().Top(6).Right(6).Gap(2).Children(func() {
		if control(c, "minimize", "Kecilkan", false, func(p *ui.Painter, r ui.Rect, col ui.Color) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			p.Line(cx-5, cy, cx+5, cy, 1.4, col)
		}).Clicked() && v.Win.Minimize != nil {
			v.Win.Minimize()
		}
		if control(c, "close", "Tutup jendela", v.C.Busy(), func(p *ui.Painter, r ui.Rect, col ui.Color) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			var x ui.Path
			x.MoveTo(cx-5, cy-5).LineTo(cx+5, cy+5).MoveTo(cx-5, cy+5).LineTo(cx+5, cy-5)
			p.StrokePath(&x, 1.4, col)
		}).Clicked() {
			v.close()
		}
	})
}

func control(c *ui.Context, key, label string, disabled bool, glyph func(p *ui.Painter, r ui.Rect, col ui.Color)) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Size(30, 28).Radius(7).Disabled(disabled)
	if b.Hovered() && !disabled {
		b.Background(colControlHov)
	}
	col := colMuted
	if disabled {
		col = colMuted.Alpha(.4)
	}
	b.Draw(func(p *ui.Painter, r ui.Rect) { glyph(p, r, col) })
	return b
}

// pill is Ace speaking: the black island with its eyes, as on the
// desktop.
func (v *View) pill(c *ui.Context, face, line string) {
	ui.Row(c.Key("pill")).Height(30).Padding(0, 14).Radius(15).Background(colPill).Gap(8).AlignItems(ui.Center).Margin(22, 0, 0, 0).Shrink(0).Children(func() {
		v.aceEyes(c, face)
		ui.Text(c, line).FontSize(12).TextColor(colEyes).MaxLines(1)
	})
}

// aceEyes draws Ace's two capsules: blinking now and then (still when the
// desktop asks for less motion), happy arcs, or shut.
func (v *View) aceEyes(c *ui.Context, face string) {
	open := 1.0
	reduced := c.Preferences().ReduceMotion
	if face == "open" && !reduced {
		var next time.Time
		now := c.Now()
		open, _, next = v.eyes.Frame(now, false)
		c.After(max(next.Sub(now), 16*time.Millisecond))
	}
	ui.Box(c.Key("eyes")).Size(19, 14).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		for i := range 2 {
			x := r.X + float32(i)*12
			switch face {
			case "happy":
				var path ui.Path
				path.MoveTo(x, r.Y+10).QuadTo(x+3.5, r.Y+1, x+7, r.Y+10)
				p.StrokePath(&path, 2.4, colEyes)
			case "shut":
				p.Fill(ui.Rect{X: x, Y: r.Y + 6, W: 7, H: 2.4}, colEyes, 1.2)
			default:
				h := float32(math.Max(2.4, 14*open))
				p.Fill(ui.Rect{X: x, Y: r.Y + (14-h)/2, W: 7, H: h}, colEyes, 3.5)
			}
		}
	})
}

// mark is Space's mark with a title and a line under it.
func (v *View) mark(c *ui.Context, size float32, title, sub string) {
	ui.Row(c.Key("mark")).Gap(12).AlignItems(ui.Center).Margin(22, 0, 0, 0).Children(func() {
		ui.Box(c.Key("logo")).Size(size, size).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) { drawMark(p, r) })
		ui.Column(c).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(22).FontWeight(600).MaxLines(1)
			ui.Text(c, sub).Font(FontMono).FontSize(11).TextColor(colMuted).MaxLines(1)
		})
	})
}

// progress is the Sarang's cells, the percentage and what is being done.
func (v *View) progress(c *ui.Context, fraction float64, doing string) {
	track := ui.Row(c.Key("cells")).Gap(4).Margin(28, 0, 0, 0)
	shown := float64(track.Animate("shown", float32(fraction), 250*time.Millisecond))
	if v.C.State != Done {
		fraction = shown
	}
	on := Cells(fraction, CellCount)
	track.Label(fmt.Sprintf("Kemajuan %d%%", int(fraction*100))).Children(func() {
		for i := range CellCount {
			cell := ui.Box(c.Key(i)).Size(24, 27)
			target := float32(0)
			if i < on {
				target = 1
			}
			t := cell.Animate("on", target, 250*time.Millisecond)
			cell.Draw(func(p *ui.Painter, r ui.Rect) {
				var path ui.Path
				path.MoveTo(r.X+r.W/2, r.Y).LineTo(r.X+r.W, r.Y+r.H/4).LineTo(r.X+r.W, r.Y+r.H*3/4).
					LineTo(r.X+r.W/2, r.Y+r.H).LineTo(r.X, r.Y+r.H*3/4).LineTo(r.X, r.Y+r.H/4).Close()
				p.FillPath(&path, colHex.Mix(colAccent, t))
			})
		}
	})
	ui.Text(c, fmt.Sprintf("%d%%", int(math.Floor(fraction*100)))).Font(FontMono).FontSize(28).FontWeight(600).Margin(14, 0, 0, 0)
	ui.Text(c, doing).FontSize(13).TextColor(colNote).Margin(2, 0, 0, 0).MaxLines(1)
}

// message is a title and its explanation, centred.
func message(c *ui.Context, title, detail string) {
	ui.Column(c.Key("message")).AlignItems(ui.Center).Gap(6).Margin(20, 32, 0, 32).Children(func() {
		ui.Text(c, title).FontSize(20).FontWeight(600).TextAlign(ui.Center)
		if detail != "" {
			ui.Text(c, detail).FontSize(13).TextColor(colNote).TextAlign(ui.Center).MaxWidth(360)
		}
	})
}

// primary is the main button: wide, in the accent.
func primary(c *ui.Context, key, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(44).MinWidth(220).Padding(0, 22).Radius(12).Margin(26, 0, 0, 0).Center().Background(colAccent)
	if b.Hovered() {
		b.Background(colAccentHov)
	}
	b.Children(func() { ui.Text(c, label).FontSize(14.5).FontWeight(600).TextColor(colOnAccent) })
	return b
}

// ghost is a dialog's button; pri gives it the accent.
func ghost(c *ui.Context, key, label string, pri bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(40).Padding(0, 18).Radius(10).Center().Border(1, colBorder).Background(colGhost)
	text := colText
	switch {
	case pri:
		b.Background(colAccent).Border(1, colAccent)
		if b.Hovered() {
			b.Background(colAccentHov)
		}
		text = colOnAccent
	case b.Hovered():
		b.Background(colGhostHov)
	}
	b.Children(func() { ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(text) })
	return b
}

// drawMark is Space's mark (the cube of the app's icon) in r: a rounded
// square with the cube's lines, from its 48-unit drawing.
func drawMark(p *ui.Painter, r ui.Rect) {
	s := r.W / 48
	p.Fill(r, colMarkBack, 14*s)
	pt := func(x, y float32) (float32, float32) { return r.X + x*s, r.Y + y*s }
	var path ui.Path
	move := func(x, y float32) { path.MoveTo(pt(x, y)) }
	line := func(x, y float32) { path.LineTo(pt(x, y)) }
	move(24, 8)
	line(38, 16)
	line(38, 32)
	line(24, 40)
	line(10, 32)
	line(10, 16)
	path.Close()
	move(10, 16)
	line(24, 24)
	line(38, 16)
	move(24, 24)
	line(24, 40)
	move(17, 12)
	line(17, 20)
	line(31, 28)
	line(31, 36)
	path.Join(ui.RoundJoin)
	p.StrokePath(&path, 2.4*s, colMark)
}

// drawHoneycomb is the Sarang behind the window: the canvas's 56×97 tile
// of hexagons, in thin lines.
func drawHoneycomb(p *ui.Painter, r ui.Rect) {
	var path ui.Path
	for ty := float32(0); ty < r.H; ty += 97 {
		for tx := float32(0); tx < r.W+56; tx += 56 {
			x, y := r.X+tx, r.Y+ty
			path.MoveTo(x+28, y).LineTo(x+56, y+16).LineTo(x+56, y+48).LineTo(x+28, y+64).LineTo(x, y+48).LineTo(x, y+16).Close()
			path.MoveTo(x+28, y+64).LineTo(x+28, y+97)
			path.MoveTo(x, y+16).LineTo(x-28, y)
			path.MoveTo(x+56, y+16).LineTo(x+84, y)
		}
	}
	p.Clip(r, 0, func() { p.StrokePath(&path, 1.2, colHex) })
}
