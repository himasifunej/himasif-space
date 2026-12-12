package appui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Pemantauan › Divisi as a grid (owner's report, 1.0.7): fixed columns so
// the bar, %, beban berat, rapat and SOP line up on every row whatever
// their text, long names cut with a tooltip, and the actions by the one
// rule of rowActions. Narrower than monitorGridMin, each division is a
// card with the same actions.

// monitorGridMin is the width from which the rows are a grid.
const monitorGridMin = 900

// The grid's fixed columns; the bar takes what is left.
const (
	monitorColName    = 190
	monitorColPercent = 44
	monitorColHeavy   = 92
	monitorColMeeting = 180
	monitorColSOP     = 150
	monitorColGap     = 14
)

func monitorGridHead(c *ui.Context) {
	t := c.Theme()
	cell := func(text string, w float32) {
		e := ui.Text(c, text).FontSize(11).TextColor(faint(t)).MaxLines(1)
		if w > 0 {
			e.Width(w).Shrink(0)
		} else {
			e.Grow(1).MinWidth(0)
		}
	}
	ui.Row(c.Key("monitor-head")).FillWidth().MinWidth(0).Gap(monitorColGap).Padding(0, 0, 6, 0).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		cell("Divisi", monitorColName)
		cell("Progres", 0)
		cell("Beban berat", monitorColHeavy)
		cell("Rapat terakhir", monitorColMeeting)
		cell("SOP", monitorColSOP)
		cell("", rowActionsWidth)
	})
}

// monitorSpaceActions are a division's Lihat and, for another division
// with a kadiv, Ping kadiv in its ⋯ menu.
func (a *App) monitorSpaceActions(s api.MonitorSpaceSummary, name string, stacked bool) rowActionsSpec {
	open := rowAction{key: "open", text: "Lihat", label: "Lihat " + s.Name, icon: "arrow", disabled: a.monitoring.opening != id.Nil, run: func() { a.openMonitoredSpace(s.SpaceID) }}
	if a.monitoring.opening == s.SpaceID {
		open.text = "Membuka…"
	}
	spec := rowActionsSpec{key: s.SpaceID.String(), title: name, primary: &open, stacked: stacked}
	if !s.Own && len(s.Kadiv) > 0 {
		ping := rowAction{key: "ping", text: "Ping kadiv", label: "Ping kadiv " + s.Name, icon: "send", hint: "Kirim ping ke kadiv dan pendamping " + s.Name, disabled: a.monitoring.pinging[s.SpaceID] || a.conn != connOnline, run: func() { a.pingMonitoredKadiv(s) }}
		if sent, ok := a.monitoring.pinged[s.SpaceID]; ok {
			ping.hint = fmt.Sprintf("Kadiv di-ping %02d.%02d", sent.Hour(), sent.Minute())
		}
		spec.more = append(spec.more, ping)
	}
	return spec
}

func (a *App) monitorSpaceRow(c *ui.Context, s api.MonitorSpaceSummary, wide bool) {
	t := c.Theme()
	name := s.Name
	if s.Kind == api.SpaceShared {
		name += " (bersama)"
	}
	status := fmt.Sprintf("%d berjalan · %s", s.Running, monitorStatus(s))
	heavy := fmt.Sprint(s.Heavy)
	heavyColor := t.TextMuted
	if s.Heavy > 0 {
		heavyColor = t.Warning
	}
	bar := func() ui.Element {
		return ui.Row(c.Key("bar")).Grow(1).MinWidth(60).Height(8).Radius(4).Background(t.SurfaceHover).Clip().Children(func() {
			if s.Progress > 0 {
				ui.Box(c).WidthPercent(float32(s.Progress)).FillHeight().Background(homeDoing)
			}
		})
	}
	percent := fmt.Sprintf("%d%%", s.Progress)
	if wide {
		ui.Row(c.Key(s.SpaceID)).FillWidth().MinWidth(0).Gap(monitorColGap).Padding(10, 0).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			ui.Column(c.Key("name")).Width(monitorColName).Shrink(0).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, name).FontSize(13).Bold().MaxLines(1).Tooltip(name)
				muted(c, status).FontSize(12).MaxLines(1).Tooltip(status)
			})
			ui.Row(c.Key("progress")).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
				bar()
				ui.Text(c, percent).Font(FontMono).FontSize(12).TextColor(t.TextMuted).Width(monitorColPercent).Shrink(0).TextAlign(ui.End)
			})
			ui.Text(c, heavy).Font(FontMono).FontSize(12).TextColor(heavyColor).Width(monitorColHeavy).Shrink(0).Label("Beban berat " + heavy)
			date := monitorDate(s)
			muted(c, date).FontSize(12).MaxLines(1).Width(monitorColMeeting).Shrink(0).Tooltip(date)
			sop := monitorSOP(s)
			muted(c, sop).FontSize(12).MaxLines(1).Width(monitorColSOP).Shrink(0).Tooltip("SOP: " + sop)
			a.rowActions(c, a.monitorSpaceActions(s, name, false))
		})
		return
	}
	// A card: name, bar, three facts, then the same actions.
	ui.Column(c.Key(s.SpaceID)).FillWidth().MinWidth(0).Gap(10).Padding(12, 0).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		ui.Column(c).FillWidth().MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(14).Bold().MaxLines(1).Tooltip(name)
			muted(c, status).FontSize(12).MaxLines(1)
		})
		ui.Row(c).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
			bar()
			ui.Text(c, percent).Font(FontMono).FontSize(12).TextColor(t.TextMuted).Width(monitorColPercent).Shrink(0).TextAlign(ui.End)
		})
		ui.Column(c).FillWidth().MinWidth(0).Gap(4).Children(func() {
			for _, f := range []struct {
				label, value string
				color        ui.Color
			}{{"Beban berat", heavy, heavyColor}, {"Rapat terakhir", monitorDate(s), t.TextMuted}, {"SOP", monitorSOP(s), t.TextMuted}} {
				ui.Row(c.Key(f.label)).FillWidth().MinWidth(0).Gap(8).Children(func() {
					ui.Text(c, f.label).FontSize(12).TextColor(faint(t)).Width(110).Shrink(0)
					ui.Text(c, f.value).FontSize(12).TextColor(f.color).Grow(1).MinWidth(0).MaxLines(1).Tooltip(f.value)
				})
			}
		})
		a.rowActions(c, a.monitorSpaceActions(s, name, true))
	})
}
