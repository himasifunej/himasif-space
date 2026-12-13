package appui

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Hari-H mode (#116, canvas option B): one hari-H list full screen and
// dark, for the day of the event, checked together from phones. The data
// and the offline queue are 114's (harihUIState, toggleHariHItem); this
// file only draws them and orders them.

// harihModeState is the mode's own state beside harihUIState.
type harihModeState struct {
	// on: the open list fills the window.
	on bool
	// section is the tab: persiapan or pulang.
	section string
	// othersFirst turns "Punyamu dulu" off; onlyMine is the "PJ-ku" chip.
	othersFirst, onlyMine bool
	quick                 string
	// path is the page under the mode: leaving it closes the mode.
	path string
}

// The mode is dark whatever the theme: it is read outdoors and at night.
var (
	hhBG      = ui.Hex("#111110")
	hhSurface = ui.Hex("#1c1b19")
	hhLine    = ui.Hex("#2c2a27")
	hhText    = ui.Hex("#f2efe8")
	hhMuted   = ui.Hex("#9b968c")
	hhDone    = ui.Hex("#a8c9a0")
	hhAccent  = ui.Hex("#e9e3d6")
)

// harihMine reports whether the member brings or owns the item: matched
// by account, or by name for people typed in.
func harihMine(it api.HariHItem, me id.ID, myName string) bool {
	if me != id.Nil && ((it.PIC != nil && it.PIC.ID == me) || (it.Owner != nil && it.Owner.ID == me)) {
		return true
	}
	name := strings.TrimSpace(myName)
	return name != "" && (strings.EqualFold(strings.TrimSpace(it.PICName), name) || strings.EqualFold(strings.TrimSpace(it.OwnerName), name))
}

// harihOrder is a section's items as the mode shows them: the list's order,
// the member's own first ("Punyamu dulu") unless mineFirst is off, or only
// theirs with onlyMine.
func harihOrder(items []api.HariHItem, section string, me id.ID, myName string, mineFirst, onlyMine bool) []api.HariHItem {
	out := []api.HariHItem{}
	for _, it := range items {
		if it.Section != section {
			continue
		}
		if onlyMine && !harihMine(it, me, myName) {
			continue
		}
		out = append(out, it)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if mineFirst {
			mi, mj := harihMine(out[i], me, myName), harihMine(out[j], me, myName)
			if mi != mj {
				return mi
			}
		}
		return out[i].Position < out[j].Position
	})
	return out
}

// harihCount is how many of a section's items are checked, of all.
func harihCount(items []api.HariHItem, section string) (checked, total int) {
	for _, it := range items {
		if it.Section == section {
			total++
			if it.CheckedAt != nil {
				checked++
			}
		}
	}
	return checked, total
}

// harihCheckers are the people who checked items, first check first: the
// avatars of the mode's live row.
func harihCheckers(items []api.HariHItem) []api.PersonRef {
	type seen struct {
		p  api.PersonRef
		at time.Time
	}
	by := map[id.ID]seen{}
	for _, it := range items {
		if it.CheckedBy == nil || it.CheckedAt == nil {
			continue
		}
		if s, ok := by[it.CheckedBy.ID]; !ok || it.CheckedAt.Before(s.at) {
			by[it.CheckedBy.ID] = seen{*it.CheckedBy, *it.CheckedAt}
		}
	}
	list := make([]seen, 0, len(by))
	for _, s := range by {
		list = append(list, s)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].at.Before(list[j].at) })
	out := make([]api.PersonRef, len(list))
	for i, s := range list {
		out[i] = s.p
	}
	return out
}

// harihCopyItems turns an earlier list's items into requests, unchecked,
// people kept as accounts where they are.
func harihCopyItems(items []api.HariHItem) []api.HariHItemRequest {
	out := make([]api.HariHItemRequest, 0, len(items))
	for _, it := range items {
		r := api.HariHItemRequest{Section: it.Section, Text: it.Text, Quantity: it.Quantity, OwnerName: it.OwnerName, PICName: it.PICName}
		if it.Owner != nil {
			oid := it.Owner.ID
			r.OwnerID, r.OwnerName = &oid, ""
		}
		if it.PIC != nil {
			pid := it.PIC.ID
			r.PICID, r.PICName = &pid, ""
		}
		out = append(out, r)
	}
	return out
}

// openHariHMode opens a list of a division in hari-H mode, from anywhere.
func (a *App) openHariHMode(div id.ID, l api.HariHList) {
	st := &a.harih
	if st.period != a.periodID {
		*st = harihUIState{period: a.periodID}
	}
	if st.division != div {
		st.division, st.lists = div, nil
	}
	cp := l
	st.open, st.loaded = &cp, false
	a.harihMode = harihModeState{on: true, section: api.HariHPersiapan, path: a.router.Path()}
	a.runHariH(nil)
}

func (a *App) harihDivisionName(div id.ID) string {
	for _, d := range a.harihDivisions() {
		if d.div.ID == div {
			return d.div.Name
		}
	}
	return "divisi"
}

// harihModeRoot draws the mode over the whole window; false when it is off.
func (a *App) harihModeRoot(c *ui.Context) bool {
	st := &a.harih
	if !a.harihMode.on || st.open == nil || a.router.Path() != a.harihMode.path {
		a.harihMode.on = false
		return false
	}
	if c.Shortcut(0, ui.KeyEscape) {
		a.harihMode.on = false
		return false
	}
	// The note that loads the open list is not drawn under the mode.
	if !st.loaded && !st.loading && !st.busy && st.err == "" {
		a.runHariH(nil)
	}
	ui.Column(c.Key("harih-mode")).Fill().Background(hhBG).Children(func() {
		ui.Scroll(c.Key("hh-scroll")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().MaxWidth(720).Padding(16, 16, 32, 16).Gap(14).Children(func() {
				a.harihModeBody(c)
			})
		}).AlignItems(ui.Center)
	})
	return true
}

func (a *App) harihModeBody(c *ui.Context) {
	st, m := &a.harih, &a.harihMode
	l := st.open
	if m.section == "" {
		m.section = api.HariHPersiapan
	}
	online := a.conn == connOnline
	// Header: close, whose list, which event.
	ui.Row(c.Key("hh-head")).FillWidth().MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
		close := ui.ButtonBase(c.Key("hh-close")).Label("Tutup mode hari-H").Size(40, 40).Radius(20).Center().Shrink(0)
		close.Children(func() { ui.Icon(c, spaceIcon("close")).Size(20, 20).TextColor(hhText) })
		if close.Clicked() {
			m.on = false
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, "Mode hari-H · Hanya Divisi "+a.harihDivisionName(st.division)).FontSize(12).TextColor(hhMuted)
			when := "hari ini"
			if l.EventOn != nil {
				if d := timeutil.DateOf(time.Now().In(homeLoc())); *l.EventOn != d {
					when = l.EventOn.String()
				}
			}
			ui.Text(c, l.Title+" · "+when).FontSize(20).Bold().TextColor(hhText).MaxLines(2)
		})
	})
	// Live row: connection, who checked.
	ui.Row(c.Key("hh-live")).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		dot, label := hhDone, "Terhubung"
		if !online {
			dot, label = ui.Hex("#d9a35b"), "Luring"
			if n := len(st.pending); n > 0 {
				label = fmt.Sprintf("Luring · %d menunggu sinkron", n)
			}
		}
		ui.Box(c).Size(8, 8).Radius(4).Background(dot)
		ui.Text(c, label).FontSize(12).TextColor(hhMuted)
		who := harihCheckers(l.Items)
		if len(who) > 0 {
			ui.Row(c).Gap(-6).Children(func() {
				for i, p := range who {
					if i == 5 {
						break
					}
					avatar(c.Key("w"+p.ID.String()), p.DisplayName, 26).Border(2, hhBG)
				}
			})
			ui.Text(c, fmt.Sprintf("%d mencentang", len(who))).FontSize(12).TextColor(hhMuted)
		}
	})
	if st.err != "" {
		ui.Text(c.Key("hh-err"), st.err).FontSize(13).TextColor(ui.Hex("#e8a39a"))
	}
	if st.notice != "" {
		ui.Text(c.Key("hh-notice"), st.notice).FontSize(12).TextColor(hhMuted)
	}
	// Tabs.
	ui.Row(c.Key("hh-tabs")).FillWidth().Padding(4).Gap(4).Radius(14).Background(hhSurface).Border(1, hhLine).Children(func() {
		for _, s := range []struct{ key, name string }{{api.HariHPersiapan, "Persiapan"}, {api.HariHPulang, "Beres-beres pulang"}} {
			done, total := harihCount(l.Items, s.key)
			on := m.section == s.key
			b := ui.ButtonBase(c.Key("tab-" + s.key)).Label(s.name).Grow(1).Height(44).Radius(11).Center().Gap(8)
			if on {
				b.Background(hhAccent)
			}
			fg := hhMuted
			if on {
				fg = hhBG
			}
			b.Children(func() {
				ui.Text(c, s.name).FontSize(14).FontWeight(600).TextColor(fg).MaxLines(1)
				ui.Text(c, fmt.Sprintf("%d/%d", done, total)).FontSize(12).TextColor(fg).Font(FontMono)
			})
			if b.Clicked() {
				m.section = s.key
			}
		}
	})
	// Chips.
	ui.Row(c.Key("hh-chips")).FillWidth().Wrap().Gap(8).Children(func() {
		harihChip(c, "chip-mine-first", "Punyamu dulu", !m.othersFirst, func() { m.othersFirst = !m.othersFirst })
		harihChip(c, "chip-only-mine", "PJ-ku", m.onlyMine, func() { m.onlyMine = !m.onlyMine })
	})
	// Items.
	items := harihOrder(l.Items, m.section, a.user.ID, a.user.DisplayName, !m.othersFirst, m.onlyMine)
	ui.Column(c.Key("hh-items")).FillWidth().Radius(14).Background(hhSurface).Border(1, hhLine).Children(func() {
		if len(items) == 0 {
			msg := "Belum ada item di bagian ini."
			if m.onlyMine {
				msg = "Tidak ada item dengan PJ kamu di bagian ini."
			}
			ui.Text(c.Key("hh-empty"), msg).FontSize(13).TextColor(hhMuted).Padding(18)
		}
		for i, it := range items {
			a.harihModeItem(c, it, i > 0)
		}
	})
	// Add an item to this section quickly.
	ui.Row(c.Key("hh-quick")).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c.Key("hh-quick-in"), &m.quick).Placeholder("Tambah item ke bagian ini").Label("Tambah item").Grow(1).MinWidth(0).Disabled(st.busy || !online)
		if harihButton(c, "hh-quick-add", "Tambah", st.busy || !online || strings.TrimSpace(m.quick) == "") {
			text, qty := harihParseQuick(m.quick)
			item := api.HariHItemRequest{Section: m.section, Text: text, Quantity: qty}
			lid := l.ID
			a.runHariH(func(s RefleksiHariHAPI) (string, error) {
				_, err := s.AddHariHItems(context.Background(), lid, []api.HariHItemRequest{item})
				if err == nil {
					a.update(func() { m.quick = "" })
				}
				return "", err
			})
		}
	})
	// Copy from an earlier event.
	others := []api.HariHList{}
	for _, o := range st.lists {
		if o.ID != l.ID && o.Total > 0 {
			others = append(others, o)
		}
	}
	if len(others) > 0 {
		ui.MenuButton(c.Key("hh-copy"), "Salin list dari acara sebelumnya", func(menu *ui.Menu) {
			for _, o := range others {
				o := o
				if menu.Item(fmt.Sprintf("%s · %d item", o.Title, o.Total)).Chosen() {
					a.harihCopyFrom(o.ID)
				}
			}
		}).FillWidth().Disabled(st.busy || !online)
	}
}

// harihParseQuick reads "Kabel roll x2" or "Kabel roll ×2" as text and a
// quantity.
func harihParseQuick(s string) (string, int) {
	s = strings.TrimSpace(s)
	for _, sep := range []string{" ×", " x", " X"} {
		if i := strings.LastIndex(s, sep); i > 0 {
			if n, err := strconv.Atoi(strings.TrimSpace(s[i+len(sep):])); err == nil && n > 0 {
				return strings.TrimSpace(s[:i]), n
			}
		}
	}
	return s, 0
}

// harihCopyFrom adds an earlier list's items, unchecked, to the open list.
func (a *App) harihCopyFrom(from id.ID) {
	st := &a.harih
	if st.open == nil {
		return
	}
	lid := st.open.ID
	a.runHariH(func(s RefleksiHariHAPI) (string, error) {
		src, err := s.HariH(context.Background(), from)
		if err != nil {
			return "", err
		}
		reqs := harihCopyItems(src.Items)
		if len(reqs) == 0 {
			return "List itu kosong.", nil
		}
		if _, err := s.AddHariHItems(context.Background(), lid, reqs); err != nil {
			return "", err
		}
		return fmt.Sprintf("%d item disalin dari %s, belum dicentang.", len(reqs), src.Title), nil
	})
}

func (a *App) harihModeItem(c *ui.Context, it api.HariHItem, divider bool) {
	st := &a.harih
	on := it.CheckedAt != nil
	row := ui.ButtonBase(c.Key("it-"+it.ID.String())).Label(it.Text).FillWidth().MinWidth(0).Padding(14, 16).Gap(14).AlignItems(ui.Center)
	if divider {
		row.BorderWidth(1, 0, 0, 0).BorderColor(hhLine)
	}
	row.Children(func() {
		circle := ui.Box(c).Size(32, 32).Radius(16).Shrink(0).Center()
		if on {
			circle.Background(hhDone).Children(func() { ui.Icon(c, spaceIcon("check")).Size(18, 18).TextColor(hhBG) })
		} else {
			circle.Border(2, hhMuted)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			title := ui.Text(c, it.Text).FontSize(17).FontWeight(600).MaxLines(2)
			if on {
				title.TextColor(hhMuted).Strikethrough()
			} else {
				title.TextColor(hhText)
			}
			meta := []string{}
			if it.Quantity > 0 {
				meta = append(meta, "×"+strconv.Itoa(it.Quantity))
			}
			if o := harihOwner(it); o != "" {
				meta = append(meta, "milik "+o)
			}
			if p := harihPIC(it); p != "" {
				if harihMine(it, a.user.ID, a.user.DisplayName) {
					p += " (kamu)"
				}
				meta = append(meta, "PJ "+p)
			}
			if st.pending[it.ID] {
				meta = append(meta, "menunggu sinkron")
			}
			if len(meta) > 0 {
				ui.Text(c, strings.Join(meta, " · ")).FontSize(12).TextColor(hhMuted).MaxLines(2)
			}
		})
		if on && it.CheckedAt != nil {
			ui.Text(c, timeutil.Clock(*it.CheckedAt, homeLoc())).FontSize(12).Font(FontMono).TextColor(hhMuted).Shrink(0)
			if it.CheckedBy != nil {
				avatar(c, it.CheckedBy.DisplayName, 28)
			}
		}
	})
	if row.Clicked() && !st.busy {
		a.toggleHariHItem(it, !on)
	}
}

func harihChip(c *ui.Context, key, label string, on bool, toggle func()) {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(36).Padding(0, 14).Radius(18).Center().Border(1, hhLine)
	fg := hhText
	if on {
		b.Background(hhAccent)
		fg = hhBG
	}
	b.Children(func() { ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(fg) })
	if b.Clicked() {
		toggle()
	}
}

func harihButton(c *ui.Context, key, label string, disabled bool) bool {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(40).Padding(0, 16).Radius(10).Center().Background(hhAccent).Disabled(disabled)
	b.Children(func() { ui.Text(c, label).FontSize(14).FontWeight(600).TextColor(hhBG) })
	return b.Clicked()
}
