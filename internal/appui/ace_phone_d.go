package appui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// Pulau Ace on the phone, option D (canvas "Pulau Ace — terbuka compact",
// de3d2b867c70, the owner's choice of 13 Dec 2026). A phone has no hover:
// a tap on Ace opens A's card above the bar (Hari ini, then Aksi cepat as
// C's row), 358 wide and about 176 high, where the sheet took up to 86% of
// the screen; all the news are a tap further ("Semua kabar"). A new notice
// is one line above the bar, as B, for aceStripFor; a tap opens its
// details in A's card.

// aceStripFor is how long a new notice's line stays above the bar.
const aceStripFor = 7 * time.Second

// aceStripFresh is how recent a notice must be to come up as a line: older
// ones, already there when Space opened, wait in the news.
const aceStripFresh = 2 * time.Minute

// aceState is Ace's card and line on the phone.
type aceState struct {
	card bool // the card a tap on Ace opens
	// The line of a new notice: its row's key, since when it shows, and
	// whether its details are open; seen is the newest row already
	// shown or there before (seeded is whether seen was read yet).
	stripKey   string
	stripSince time.Time
	stripOpen  bool
	seen       string
	seeded     bool
}

// toggleAceCard opens or closes Ace's card; opening loads the news.
func (a *App) toggleAceCard() {
	open := !a.ace.card
	a.chrome.membersOpen, a.chrome.searchOpen, a.chrome.profileOpen, a.chrome.periodOpen = false, false, false, false
	a.chrome.notificationsOpen = false
	a.ace.card, a.ace.stripOpen = open, false
	if open {
		a.PollDeliveries()
		a.loadTaskNotifications()
	}
}

// aceNewest is the newest unread row of the news, if any.
func aceNewest(items []bellItem) (bellItem, bool) {
	for _, it := range items {
		if it.unread() {
			return it, true
		}
	}
	return bellItem{}, false
}

// aceStrip is the line of a new notice to show now, if any: the newest
// unread row, come in since the last one shown and recently, for
// aceStripFor (or while its details are open).
func (a *App) aceStrip(items []bellItem, now time.Time) (bellItem, bool) {
	it, ok := aceNewest(items)
	if !a.ace.seeded {
		a.ace.seeded = true
		if ok {
			a.ace.seen = it.key // there before: no line
		}
		return bellItem{}, false
	}
	if ok && it.key != a.ace.seen && now.Sub(it.at) < aceStripFresh {
		a.ace.seen, a.ace.stripKey, a.ace.stripSince, a.ace.stripOpen = it.key, it.key, now, false
	}
	if a.ace.stripKey == "" || !ok || it.key != a.ace.stripKey {
		return bellItem{}, false
	}
	if !a.ace.stripOpen && now.Sub(a.ace.stripSince) >= aceStripFor {
		return bellItem{}, false
	}
	return it, true
}

// aceAbove is what grows out of the bar above it: a new notice's line or
// details, or Ace's card.
func (a *App) aceAbove(c *ui.Context) {
	now := c.Now()
	items := a.bell(now)
	enter := ui.ElementTransition{Duration: motionDuration, Ease: motionEase, Enter: &ui.Motion{Opacity: 0, Y: 12, Scale: .94}, Exit: &ui.Motion{Opacity: 0, Y: 12, Scale: .94}}
	if !a.ace.card && a.aceBirthdayPendingStrip(c, enter) {
		return
	}
	if it, ok := a.aceStrip(items, now); ok && !a.ace.card {
		if !a.ace.stripOpen {
			c.After(max(time.Millisecond, a.ace.stripSince.Add(aceStripFor).Sub(now)))
		}
		a.aceNotice(c, it, enter)
		return
	}
	if a.ace.card {
		a.aceCard(c, now, bellUnread(items), enter)
	}
}

// aceSurface is the black of Ace's line and card above the bar.
func aceSurface(e ui.Element, enter ui.ElementTransition) ui.Element {
	return e.FillWidth().Radius(22).Background(islandBlack).Border(1, islandBorder).TextColor(islandText).
		Shadow(0, 10, 28, 0, ui.RGBA(0, 0, 0, .35)).Transition(enter)
}

// aceNotice is a new notice: one line, a tap to its details (A's card:
// title, body, Buka and Tutup).
func (a *App) aceNotice(c *ui.Context, it bellItem, enter ui.ElementTransition) {
	muted := ui.RGBA(islandText.R, islandText.G, islandText.B, .68)
	if !a.ace.stripOpen {
		b := ui.ButtonBase(c.Key("ace-strip")).Label("Kabar: "+it.title).Height(44).Padding(0, 14).Gap(9).AlignItems(ui.Center)
		aceSurface(b, enter).FocusRing(b.FocusVisible()).Children(func() {
			ui.Icon(c, spaceIcon("bell")).Size(15, 15).TextColor(sarangAccent)
			ui.Text(c, it.title).FontSize(13).Bold().MaxLines(1).Shrink(0).MaxWidth(170)
			ui.Text(c, "· "+it.body).FontSize(13).MaxLines(1).Grow(1).MinWidth(0).TextColor(muted)
		})
		if b.Clicked() {
			a.ace.stripOpen = true
		}
		return
	}
	aceSurface(ui.Column(c.Key("ace-notice")), enter).Padding(10, 14, 12, 14).Gap(4).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, spaceIcon("bell")).Size(12, 12).TextColor(sarangAccent)
			ui.Text(c, "Kabar").FontSize(12).TextColor(muted).Grow(1)
		})
		ui.Text(c, it.title).FontSize(14).Bold().MaxLines(1)
		ui.Text(c, it.body).FontSize(12.5).MaxLines(2).TextColor(muted)
		ui.Row(c).Gap(8).Margin(4, 0, 0, 0).Children(func() {
			if aceButton(c, "Buka", true).Clicked() {
				a.ace.stripOpen, a.ace.stripKey = false, ""
				a.openBell(it)
			}
			if aceButton(c, "Tutup", false).Clicked() {
				a.ace.stripOpen, a.ace.stripKey = false, ""
			}
		})
	})
}

// aceButton is a small round button of Ace's card; primary is light.
func aceButton(c *ui.Context, label string, primary bool) ui.Element {
	b := ui.ButtonBase(c.Key("ace-btn-"+label)).Label(label).Height(32).Padding(0, 14).Radius(16).Center()
	if primary {
		b.Background(islandText).TextColor(islandBlack)
	} else {
		b.Background(ui.Hex("#2b2821")).TextColor(islandText)
	}
	b.FocusRing(b.FocusVisible()).Children(func() { ui.Text(c, label).FontSize(12.5).Bold() })
	return b
}

// aceCard is what a tap on Ace opens (A's card with C's row): the day in a
// header line and its next two, Aksi cepat, and the way to all the news.
func (a *App) aceCard(c *ui.Context, now time.Time, unread int, enter ui.ElementTransition) {
	t := c.Theme()
	muted := ui.RGBA(islandText.R, islandText.G, islandText.B, .68)
	day := a.IslandDay(now)
	aceSurface(ui.Column(c.Key("ace-card")), enter).Padding(10, 14, 10, 14).Gap(5).Label("Ace").Children(func() {
		ui.Row(c).FillWidth().Height(20).Gap(8).AlignItems(ui.Center).Children(func() {
			head := "Hari ini"
			if day.Count > 0 {
				head = fmt.Sprintf("Hari ini · %d hal", day.Count)
			}
			ui.Text(c, head).FontSize(12.5).Bold().Grow(1).MinWidth(0).MaxLines(1)
			ui.Text(c, now.In(a.homeZone()).Format("15.04")).FontSize(12).FontFeatures("tnum").TextColor(muted)
			if spaceIconButton(c.Key("ace-card-close"), "Tutup Ace", "close").Clicked() {
				a.ace.card = false
			}
		})
		if day.Count == 0 {
			ui.Text(c, "Tidak ada lagi hari ini").FontSize(12.5).TextColor(muted)
		}
		for i, l := range day.Lines {
			if i == 2 {
				break
			}
			when := muted
			if l.Late {
				when = t.Danger
			}
			if l.Kind == "birthday" {
				b := ui.ButtonBase(c.Key(fmt.Sprint("ace-day-", i))).Label(l.Title).Row().FillWidth().Height(24).Gap(8).Radius(6).AlignItems(ui.Center)
				if b.Pressed() {
					b.Background(ui.Hex("#2b2821"))
				}
				b.FocusRing(b.FocusVisible()).Children(func() {
					ui.Icon(c, spaceIcon("cake")).Size(13, 13).TextColor(sarangAccent).Shrink(0)
					ui.Text(c, l.Title).FontSize(12.5).TextColor(islandText).MaxLines(1).Grow(1).MinWidth(0)
					ui.Text(c, l.When).FontSize(11.5).TextColor(sarangAccent).Shrink(0)
				})
				if b.Clicked() {
					a.OpenBirthdaySummary()
				}
				continue
			}
			ui.Row(c.Key(fmt.Sprint("ace-day-", i))).FillWidth().Height(19).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, l.Title).FontSize(12.5).MaxLines(1).Grow(1).MinWidth(0)
				ui.Text(c, l.When).FontSize(11.5).FontFeatures("tnum").TextColor(when)
			})
		}
		ui.Text(c, "Aksi cepat").FontSize(11).Bold().TextColor(muted).Margin(2, 0, 0, 0)
		ui.Row(c.Key("ace-quick")).FillWidth().Gap(2).Children(func() {
			for _, q := range a.IslandQuickActions() {
				label := map[string]string{"task": "Tugas", "ping": "Ping", "reminder": "Ingatkan"}[q.Key]
				if label == "" {
					label = q.Label
				}
				b := ui.ButtonBase(c.Key("ace-quick-" + q.Key)).Label(q.Label).Grow(1).Basis(0).MinWidth(0).Height(46).Column().Gap(3).Radius(12).Center()
				if !q.Enabled {
					b.Disabled(true).Opacity(.45)
				} else if b.Pressed() {
					b.Background(ui.Hex("#2b2821"))
				}
				b.FocusRing(b.FocusVisible()).Children(func() {
					ui.Icon(c, spaceIcon(q.Icon)).Size(16, 16).TextColor(sarangAccent)
					ui.Text(c, label).FontSize(11).MaxLines(1).TextColor(islandText)
				})
				if q.Enabled && b.Clicked() {
					a.ace.card = false
					a.IslandQuickAct(q.Key)
				}
			}
		})
		label := "Semua kabar"
		if unread > 0 {
			label = fmt.Sprintf("Semua kabar · %d", unread)
		}
		all := ui.ButtonBase(c.Key("ace-all")).Label(label).Height(26).Padding(0, 4).Radius(8).AlignSelf(ui.Start)
		all.FocusRing(all.FocusVisible()).Children(func() {
			ui.Text(c, label+" ›").FontSize(12).TextColor(sarangAccent)
		})
		if all.Clicked() {
			a.ace.card = false
			a.chrome.notificationsOpen = true
			a.chrome.bell.limit = bellPage
		}
	})
}
