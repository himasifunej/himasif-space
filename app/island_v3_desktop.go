//go:build !js

package main

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/appui"
	"github.com/himasifunej/himasif-space/internal/island"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Pulau Ace v3 (#127), option B's notch, made compact by option D (canvas
// de3d2b867c70): the opened notch is a carousel of widgets (Musik, Hari
// ini) under a header line as Nusa's; Aksi cepat is C's row, opened by the
// "+"; Muse's last action is one line with Batalkan; a sync or an upload
// under way shows as an activity.

// islandMuteFor is how long Aksi cepat's "Senyapkan 1 jam" holds notices.
const islandMuteFor = time.Hour

// islandLate is a late item's color in Hari ini, on any island style.
var islandLate = ui.RGB(255, 105, 97)

// islandPageTitle names a widget of the carousel.
func islandPageTitle(p island.Page) string {
	switch p {
	case island.PageMusic:
		return "Musik"
	case island.PageActions:
		return "Aksi cepat"
	}
	return "Hari ini"
}

// muted tells whether Senyapkan 1 jam holds notices at t, and till when.
func (d *desktopDevice) muted(t time.Time) (bool, time.Time) {
	until := d.islandMute.Load()
	return t.UnixNano() < until, time.Unix(0, until)
}

// carousel is the opened notch at rest (A's card): a header line after
// Ace's eyes, with the widget's name, the dots, ‹ › and the "+" of Aksi
// cepat, then the widget.
func (p *islandPresenter) carousel(c *ui.Context, f islandFrame, now time.Time, reduced bool) {
	pages := island.Pages(f.hasMedia)
	page := p.pages.Page(pages)
	ui.Column(c).Fill().Gap(6).Children(func() {
		ui.Row(c).FillWidth().Height(18).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(island.EyePair + 10).Shrink(0)
			title := islandPageTitle(page)
			if page == island.PageToday && f.day.Count > 0 {
				title += fmt.Sprintf(" · %d hal", f.day.Count)
			}
			ui.Text(c, title).FontSize(12).FontWeight(600).Grow(1).MinWidth(0).MaxLines(1)
			// Back to the notices waiting, chosen away from.
			if page == island.PageToday && f.inbox > 0 && islandLink(c, fmt.Sprintf("Kabar · %d", f.inbox)) {
				p.showInbox()
			}
			if len(pages) > 1 {
				for i, pg := range pages {
					if p.islandDot(c, islandPageTitle(pg), i == p.pages.Index(pages)) {
						p.pages.Go(pg)
						c.After(0)
					}
				}
				if p.islandArrow(c, "Widget sebelumnya", islandIcons["left"]) {
					p.pages.Step(pages, -1)
					c.After(0)
				}
				if p.islandArrow(c, "Widget berikutnya", islandIcons["right"]) {
					p.pages.Step(pages, 1)
					c.After(0)
				}
			}
			if p.islandPlus(c, 18) {
				p.openActions()
			}
		})
		switch page {
		case island.PageMusic:
			p.mediaDetails(c, f.media, now, reduced)
		default:
			p.todayWidget(c, f.day)
		}
	})
}

// islandDot is a carousel's dot: wider for the widget shown.
func (p *islandPresenter) islandDot(c *ui.Context, label string, on bool) bool {
	b := ui.ButtonBase(c.Key("island-dot-"+label)).Label(label).Size(10, 18).Center().FocusRing(false)
	w, a := float32(4), float32(.32)
	if on {
		w, a = 12, 1
	} else if b.Hovered() {
		a = .6
	}
	if on {
		b.Width(16)
	}
	b.Children(func() {
		ui.Box(c).Size(w, 4).Radius(2).Background(ui.RGBA(islandText.R, islandText.G, islandText.B, a))
	})
	if b.Clicked() {
		islandChildHit = true
		return true
	}
	return false
}

// islandArrow is ‹ or ›.
func (p *islandPresenter) islandArrow(c *ui.Context, label string, icon *ui.SVG) bool {
	b := ui.ButtonBase(c.Key("island-arrow-"+label)).Label(label).Tooltip(label).Size(18, 18).Radius(9).Center().Shrink(0).FocusRing(false)
	bg, fg, ring := islandActionColors(false, b.Hovered(), b.Pressed())
	b.Background(bg)
	if b.FocusVisible() {
		b.Border(2, ring)
	}
	b.Children(func() { ui.Icon(c, icon).Size(11, 11).TextColor(fg) })
	if b.Clicked() {
		islandChildHit = true
		return true
	}
	return false
}

// islandTile is a button of Aksi cepat, as C's row: its icon over its name.
func (p *islandPresenter) islandTile(c *ui.Context, key, label, icon string, enabled bool) bool {
	b := ui.ButtonBase(c.Key("island-tile-" + key)).Label(label).Tooltip(label).Height(42).Radius(10).Column().Gap(3).Center().Grow(1).Basis(0).MinWidth(0).FocusRing(false)
	bg, fg, ring := islandActionColors(false, b.Hovered() && enabled, b.Pressed() && enabled)
	if !b.Hovered() && !b.Pressed() {
		bg = ui.Transparent
	}
	b.Background(bg)
	if !enabled {
		b.Disabled(true).Opacity(.45)
	}
	if b.FocusVisible() {
		b.Border(2, ring)
	}
	b.Children(func() {
		if ic := islandIcons[icon]; ic != nil {
			ui.Icon(c, ic).Size(14, 14).TextColor(islandCream)
		}
		ui.Text(c, label).FontSize(11).TextColor(fg).MaxLines(1).MinWidth(0)
	})
	if enabled && b.Clicked() {
		islandChildHit = true
		p.happyUntil = time.Now().Add(420 * time.Millisecond)
		return true
	}
	return false
}

// islandTileLabel is a quick action's name short enough for C's row.
func islandTileLabel(key, label string) string {
	switch key {
	case "task":
		return "Tugas"
	case "ping":
		return "Ping"
	case "reminder":
		return "Ingatkan"
	}
	return label
}

// actionsWidget is Aksi cepat (option D, C's row, 400×80), opened by the
// "+": a header line with the day and an X, then the quick actions and
// Senyap, which open Space where they act.
func (p *islandPresenter) actionsWidget(c *ui.Context, f islandFrame, now time.Time) {
	day, quick := f.day, f.quick
	ui.Column(c).Fill().Gap(4).Children(func() {
		ui.Row(c).FillWidth().Height(18).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(island.EyePair + 10).Shrink(0)
			ui.Text(c, "Aksi cepat").FontSize(12).FontWeight(600).Shrink(0)
			ui.Text(c, "· "+islandDayLine(day)).FontSize(12).MaxLines(1).Grow(1).MinWidth(0).TextColor(islandMuted)
			if p.islandArrow(c, "Tutup Aksi cepat", islandIcons["close"]) {
				p.actions.Reset()
			}
		})
		ui.Row(c.Key("island-quick")).FillWidth().Gap(2).Children(func() {
			for _, q := range quick {
				if p.islandTile(c, q.Key, islandTileLabel(q.Key, q.Label), q.Icon, q.Enabled) {
					key := q.Key
					p.actions.Reset()
					p.d.win.Update(func() {
						p.d.win.Show()
						p.d.win.Focus()
						p.d.app.IslandQuickAct(key)
					})
				}
			}
			on, _ := p.d.muted(now)
			label := "Senyap"
			if on {
				label = "Bunyikan"
			}
			if p.islandTile(c, "mute", label, "moon", true) {
				if on {
					p.d.islandMute.Store(0)
				} else {
					p.d.islandMute.Store(now.Add(islandMuteFor).UnixNano())
				}
			}
		})
	})
}

// islandDayLine is the day in a line: "Hari ini · Rapat Divisi 14.00 · 3
// hal".
func islandDayLine(d appui.IslandDay) string {
	if d.Count == 0 {
		return "Tidak ada lagi hari ini"
	}
	s := "Hari ini"
	if len(d.Lines) > 0 {
		s += " · " + d.Lines[0].Title
		if d.Lines[0].When != "" {
			s += " " + d.Lines[0].When
		}
	}
	return s + fmt.Sprintf(" · %d hal", d.Count)
}

// todayWidget is Hari ini (A's card): Untukku's today and late, three at
// most, and the ways into Space.
func (p *islandPresenter) todayWidget(c *ui.Context, day appui.IslandDay) {
	ui.Column(c).FillWidth().Gap(3).Children(func() {
		if day.Count == 0 {
			ui.Text(c, "Tidak ada lagi hari ini").FontSize(12.5).MaxLines(1).TextColor(islandMuted)
		}
		for i, l := range day.Lines {
			ui.Row(c.Key(fmt.Sprintf("island-day-%d", i))).FillWidth().Height(19).Gap(8).AlignItems(ui.Center).Children(func() {
				when := islandMuted
				if l.Late {
					when = islandLate
				}
				ui.Text(c, l.Title).FontSize(12.5).MaxLines(1).Grow(1).MinWidth(0)
				ui.Text(c, l.When).FontSize(11.5).MaxLines(1).TextColor(when).FontFeatures("tnum")
			})
		}
		ui.Row(c).Gap(4).Children(func() {
			if islandLink(c, "Buka Untukku") {
				p.act("")
			}
			if islandLink(c, "Pengaturan pulau Ace") {
				p.d.win.Update(func() {
					p.d.win.Show()
					p.d.win.Focus()
					p.d.app.OpenDeviceSettings()
				})
			}
		})
	})
}

// museCard is "Baru dilakukan Muse", one line (option D): what it did,
// and Batalkan while island.MuseUndo lasts, a ring running out around it.
func (p *islandPresenter) museCard(c *ui.Context, m appui.IslandMuse, now time.Time) {
	ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, m.Title+" ·").FontSize(12).MaxLines(1).Shrink(0).TextColor(islandMuted)
		body, color := m.Summary, islandText
		if m.Message != "" {
			body = m.Message
			if m.Bad {
				color = islandLate
			}
		}
		ui.Text(c, body).FontSize(13).FontWeight(600).MaxLines(1).Grow(1).MinWidth(0).TextColor(color)
		switch {
		case m.Busy:
			ui.Text(c, "Membatalkan…").FontSize(12).TextColor(islandMuted)
		case m.Message == "":
			left := 1 - now.Sub(m.Seen).Seconds()/island.MuseUndo.Seconds()
			islandUndoRing(c, float32(math.Max(0, math.Min(1, left))))
			if p.islandAction(c, "Batalkan", nil, true) {
				id := m.ID
				p.d.win.Update(func() { p.d.app.IslandMuseUndo(id) })
			}
		}
	})
}

// islandUndoRing is the time left to undo, q of a full circle.
func islandUndoRing(c *ui.Context, q float32) {
	ui.Box(c).Size(18, 18).Shrink(0).Draw(func(pt *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		var track, arc ui.Path
		track.Circle(cx, cy, 7)
		pt.StrokePath(&track, 2, ui.RGBA(islandText.R, islandText.G, islandText.B, .18))
		if q > 0 {
			arc.Circle(cx, cy, 7)
			pt.StrokePath(arc.Trim(0, q), 2, islandText)
		}
	})
}

// activity is a sync or an upload under way: what, and a bar going to and
// fro, as neither says how far it is.
func (p *islandPresenter) activity(c *ui.Context, a appui.IslandActivity, now time.Time, reduced bool) {
	ui.Row(c).Fill().AlignItems(ui.Center).Gap(10).Children(func() {
		icon := islandIcons["sync"]
		if a.Kind == "upload" {
			icon = islandIcons["upload"]
		}
		ui.Icon(c, icon).Size(16, 16).TextColor(islandText).Shrink(0)
		ui.Text(c, a.Title).FontSize(13).MaxLines(1).Grow(1).MinWidth(0)
		const w, seg = 56, 22
		x := float32(w-seg) / 2
		if !reduced {
			t := now.Sub(p.born).Seconds() / 1.4
			x = float32((w - seg) * (.5 - .5*math.Cos(2*math.Pi*t)))
		}
		ui.Box(c).Size(w, 4).Radius(2).Shrink(0).Background(ui.RGBA(islandText.R, islandText.G, islandText.B, .16)).Clip().Children(func() {
			ui.Box(c).Absolute().Left(x).Top(0).Size(seg, 4).Radius(2).Background(islandText)
		})
	})
}

// islandClock is the time beside Ace's eyes, on the notch at rest when it
// does not hide.
func islandClock(now time.Time) string {
	return now.In(timeutil.Zone(timeutil.DefaultZoneName)).Format("15.04")
}

// islandLive is what goes on, first first: Muse's last action while it
// can be undone, the meeting timer, a sync or an upload (activity, its
// kind), music; swap puts the music before the timer, its circle clicked.
func islandLive(muse, timer bool, activity string, media, swap bool) []island.Scene {
	var live []island.Scene
	if muse {
		live = append(live, island.SceneMuse)
	}
	if timer {
		live = append(live, island.SceneTimer)
	}
	switch activity {
	case "":
	case "upload":
		live = append(live, island.SceneUpload)
	default:
		live = append(live, island.SceneSync)
	}
	if media {
		live = append(live, island.SceneMedia)
	}
	if swap && timer && media {
		for i, s := range live {
			switch s {
			case island.SceneTimer:
				live[i] = island.SceneMedia
			case island.SceneMedia:
				live[i] = island.SceneTimer
			}
		}
	}
	return live
}

// islandSecond is the second activity's circle beside what leads, from
// live[from:]: only the timer and the music have one.
func islandSecond(live []island.Scene, from int) island.Scene {
	for _, s := range live[min(from, len(live)):] {
		if s == island.SceneTimer || s == island.SceneMedia {
			return s
		}
	}
	return island.SceneIdle
}

// islandCanHide tells whether Ace at rest hides at the top edge: kept on
// screen ("Selalu tampil"), set to hide, nothing unread, not dragged.
func islandCanHide(prefs devicePreferences, rest bool, inbox int, dragged bool) bool {
	return rest && inbox == 0 && prefs.IslandAlwaysOn && island.ParseHide(prefs.IslandHide) != island.HideNone && !dragged
}
