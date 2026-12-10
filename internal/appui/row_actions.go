package appui

import (
	"github.com/egoist/mygo/ui"
)

// One rule for what a list row does (owner's report on Pemantauan, 1.0.7:
// "gak konsisten letak ping dan buka rapat"): a row with one action shows
// it as a button in a fixed column at the right; a row with more shows its
// primary action (usually Lihat or Buka) and a ⋯ menu with the rest. The
// column has the same width on every row and keeps the ⋯ slot when a row
// has no menu, so nothing shifts from row to row. On a phone the menu is a
// sheet from the bottom.

// rowAction is one thing a list row does.
type rowAction struct {
	key string
	// text is the short word shown, "Lihat"; label names it for assistive
	// technology and the tooltip, "Lihat BPH" (text when empty).
	text, label string
	icon        string
	// hint is the menu line under text.
	hint             string
	danger, disabled bool
	run              func()
}

func (r rowAction) name() string {
	if r.label != "" {
		return r.label
	}
	return r.text
}

// rowActionsWidth is the actions column of a wide row: room for "Kirim
// ulang" or "Ping kadiv" and the ⋯ slot.
const rowActionsWidth = 156

// rowMenuSlot is the ⋯ button's side.
const rowMenuSlot = 32

// rowActionsSpec is a row's actions: primary shown, more in the ⋯ menu.
// title heads the menu ("Mediatek"). stacked lays them out for a card: the
// whole width, the primary button growing.
type rowActionsSpec struct {
	key     string
	title   string
	primary *rowAction
	more    []rowAction
	stacked bool
	// solo says no row of the list ever has a ⋯ menu (Rapat lintas
	// divisi, Arsip): the one action takes the menu's room too.
	solo bool
	// width is the column's width in a list whose primary action is
	// short (the Anggota table's Ping); rowActionsWidth when 0.
	width float32
}

// rowActions draws spec by the rule above and returns its column.
func (a *App) rowActions(c *ui.Context, spec rowActionsSpec) ui.Element {
	t := c.Theme()
	phone := isMobile(c)
	primary, more := spec.primary, spec.more
	// One action is one button, whichever list it came in.
	if primary == nil && len(more) == 1 {
		primary, more = &more[0], nil
	}
	slot := float32(rowMenuSlot)
	if phone {
		slot = touchMin
	}
	col := ui.Row(c.Key("row-actions-" + spec.key)).Gap(4).AlignItems(ui.Center).Justify(ui.End).Shrink(0)
	if spec.stacked {
		col.FillWidth()
	} else {
		w := spec.width
		if w == 0 {
			w = rowActionsWidth
		}
		col.Width(w)
	}
	col.Children(func() {
		if primary != nil {
			p := *primary
			b := spaceButton(c.Key("primary-"+p.key), p.text, p.icon, false).Label(p.name()).Tooltip(p.name()).Border(1, t.Border).Padding(4, 10).MinHeight(32).MinWidth(0).Shrink(1).Disabled(p.disabled)
			if p.danger {
				b.TextColor(t.Danger)
			}
			if spec.stacked {
				b.Grow(1).Justify(ui.Center)
			}
			if phone {
				b.MinHeight(touchMin)
			}
			if b.Clicked() && p.run != nil {
				p.run()
			}
		}
		if len(more) == 0 {
			if spec.solo {
				// No row of this list has a menu: nothing to line up with.
				return
			}
			// The ⋯ slot stays, so the primary button lines up with the
			// rows that have a menu.
			ui.Box(c.Key("menu-slot")).Size(slot, slot).Shrink(0)
			return
		}
		a.rowActionsMenu(c, spec, more, slot)
	})
	return col
}

// rowActionsMenu is the ⋯ button and its menu: a popover by the button on
// a desktop, a sheet from the bottom on a phone.
func (a *App) rowActionsMenu(c *ui.Context, spec rowActionsSpec, more []rowAction, slot float32) {
	t := c.Theme()
	key := "row-menu:" + spec.key
	open := a.chrome.rowMenu == key
	name := "Lainnya"
	if spec.title != "" {
		name += " untuk " + spec.title
	}
	b := ui.ButtonBase(c.Key("row-more")).Label(name).Tooltip("Lainnya").Size(slot, slot).Shrink(0).Center().Radius(7).Border(1, t.Border).TextColor(t.TextMuted)
	if open {
		b.Background(accentSoft(t)).TextColor(t.Text)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover).TextColor(t.Text)
	}
	b.FocusRing(b.FocusVisible()).Children(func() { ui.Icon(c, spaceIcon("more")).Size(16, 16) })
	if b.Clicked() {
		open = !open
	}
	items := func() {
		if spec.title != "" {
			ui.Text(c, spec.title).FontSize(12).FontWeight(600).TextColor(t.TextMuted).MaxLines(1).Padding(2, 8, 4, 8)
		}
		for _, m := range more {
			m := m
			if rowMenuItem(c, m) {
				open = false
				if m.run != nil {
					m.run()
				}
			}
		}
	}
	if isMobile(c) {
		if open {
			w, h := viewSize(c)
			ui.DialogBase(c.Key("row-sheet-"+spec.key), &open, func(backdrop, panel ui.Element) {
				dialogMotion(backdrop, panel)
				backdrop.Background(ui.RGBA(0, 0, 0, .45)).Justify(ui.End)
				panel.Width(w).MaxHeight(h-40).Radius(18, 18, 0, 0).Column().Padding(12, 12, 20, 12).Gap(2).Background(t.Surface).Border(1, t.Border).Label(name).Children(func() {
					ui.Box(c).Size(36, 4).Radius(2).Background(t.Border).AlignSelf(ui.Center).Margin(0, 0, 8, 0)
					items()
					if spaceButton(c.Key("row-sheet-close"), "Tutup", "", false).FillWidth().Justify(ui.Center).MinHeight(touchMin).Margin(8, 0, 0, 0).Clicked() {
						open = false
					}
				})
			})
		}
	} else {
		labeledPopover(c, b, &open, 260, name, items)
	}
	switch {
	case open:
		a.chrome.rowMenu = key
	case a.chrome.rowMenu == key:
		a.chrome.rowMenu = ""
	}
}

// rowMenuItem is one entry of a row's ⋯ menu: its icon, text and hint.
func rowMenuItem(c *ui.Context, m rowAction) bool {
	t := c.Theme()
	e := ui.ButtonBase(c.Key("item-"+m.key)).Label(m.name()).Row().FillWidth().MinHeight(40).Padding(6, 8).Gap(10).AlignItems(ui.Center).Radius(8).TextColor(t.Text).Disabled(m.disabled)
	if isMobile(c) {
		e.MinHeight(touchMin)
	}
	ink := t.TextMuted
	if m.danger {
		e.TextColor(t.Danger)
		ink = t.Danger
	}
	if e.Hovered() {
		e.Background(t.SurfaceHover)
		if m.danger {
			e.Background(spaceMix(t.Danger, t.Surface, .88))
		}
	}
	clicked := e.Clicked()
	e.FocusRing(e.FocusVisible()).Children(func() {
		ui.Box(c).Size(28, 28).Shrink(0).Radius(7).Center().Background(t.SurfacePressed).Children(func() {
			ui.Icon(c, spaceIcon(m.icon)).Size(15, 15).TextColor(ink)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, m.text).FontSize(13).FontWeight(500).MaxLines(1)
			if m.hint != "" {
				ui.Text(c, m.hint).FontSize(11).TextColor(faint(t)).MaxLines(1)
			}
		})
	})
	return clicked && !m.disabled
}

// listWidth is a list's width from the last frame, for choosing between
// the grid and the stacked cards. On the first frame the list has no
// bounds yet; the window less the sidebar stands in, so the first frame
// already draws the right layout and a quick click does not land on a
// card's button that is no longer there.
func listWidth(c *ui.Context, list ui.Element) float32 {
	if w := list.Bounds().W; w > 0 {
		return w
	}
	w, _ := viewSize(c)
	if !isMobile(c) {
		w -= 320
	}
	return float32(w)
}
