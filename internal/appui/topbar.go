package appui

import (
	"fmt"
	"github.com/himasifunej/himasif-space/internal/api"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// header is canvas A's topbar: the breadcrumb above the page title, the
// sync pill, search, the Space's members, the bell, Ping and Buat tugas.
// The connection and sync state live in the pill; there is no separate sync
// row or status bar.
func (a *App) header(c *ui.Context) {
	t := c.Theme()
	w, _ := viewSize(c)
	if a.chrome.preferences.SidebarCollapsed || viewportMode(c) == layoutTablet {
		w -= 60
	} else {
		w -= 248
	}
	path := a.router.Path()
	title := pageTitle(path)
	if title == "" {
		title = a.spaceTitle()
	}
	crumb := ""
	if p := a.period(); p != nil {
		crumb = "Periode " + p.Label
	}
	if (path == PathSpaces || path == PathMedhum) && a.selectedSpace() != nil {
		crumb = strings.TrimSuffix("Space · "+crumb, " · ")
	}
	bar := ui.Row(c.Key("topbar")).FillWidth().Height(60).Shrink(0).Padding(0, 28).Gap(12).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
	// The width the bar had last frame, when known, rather than the
	// window's less the sidebar: a zoomed page or a sidebar of another
	// width then still picks the layout that fits (demo 1.0.6).
	if bw := bar.Bounds().W; bw > 0 {
		w = bw
	}
	header := headerLayoutFor(w)
	searchWidth, narrow := header.search, header.narrow
	if narrow {
		bar.Padding(0, 16).Gap(8)
	}
	bar.Children(func() {
		ui.Column(c).Shrink(1).MinWidth(0).Gap(1).Children(func() {
			switch sp := a.selectedSpace(); {
			case (path == PathSpaces || path == PathMedhum) && sp != nil && !narrow:
				a.spaceCrumbs(c, *sp)
			case crumb != "" && !narrow:
				ui.Text(c, crumb).FontSize(11).TextColor(faint(t)).MaxLines(1)
			}
			ui.Text(c, title).FontSize(20).FontWeight(600).MaxLines(1)
		})
		// The pill sits right of the spacer, so a longer or shorter title
		// never moves it (the owner's 1.0.7 report: it jumped on every tab
		// and Space).
		ui.Box(c).Grow(1).MinWidth(0)
		a.syncPill(c, narrow)
		if narrow {
			a.headerSearchButton(c)
		} else {
			a.headerSearch(c, searchWidth)
		}
		a.headerMembers(c, header.membersLabel)
		a.helpButton(c, 34)
		a.headerBell(c)
		if canPing(a.selectedSpace()) && path == PathSpaces {
			ping := ui.ButtonBase(c).Label("Ping").Tooltip("Kirim ping ke anggota").Row().AlignItems(ui.Center).Justify(ui.Center).Gap(8).Height(36).Shrink(0).Padding(0, 12).Radius(8).Border(1, t.Border).TextColor(t.Text)
			if !header.pingLabel {
				ping.Width(36).Padding(0)
			}
			if ping.Hovered() || a.chrome.pingOpen || a.pingUI.boxOpen {
				ping.Background(t.SurfaceHover)
			}
			ping.FocusRing(ping.FocusVisible()).Children(func() {
				ui.Icon(c, chromeIcon("ping")).Size(16, 16)
				if header.pingLabel {
					ui.Text(c, "Ping")
				}
			})
			// Wide windows get option C's name box under the button; narrow
			// ones the dialog, which fits them.
			if ping.Clicked() {
				if narrow {
					a.chrome.pingOpen = true
				} else {
					a.pingUI.boxOpen = !a.pingUI.boxOpen
				}
			}
			if !narrow {
				a.pingNameBox(c, ping)
			}
		}
		a.taskHeaderAction(c)
	})
}

// headerLayout is what the topbar shows at a width: the search field's
// width, the members chip's "3 anggota", Ping's word, and whether it is
// narrow (no breadcrumb, the pill a dot, search and Ping as icon buttons,
// Ping opening the dialog instead of the name box).
type headerLayout struct {
	search                  float32
	narrow                  bool
	membersLabel, pingLabel bool
}

func headerLayoutFor(w float32) headerLayout {
	switch {
	case w < 900:
		return headerLayout{search: 150, narrow: true}
	case w < 1100:
		// Room for the title first: the chip and Ping lose their words.
		return headerLayout{search: 180}
	default:
		return headerLayout{search: 250, membersLabel: true, pingLabel: true}
	}
}

// searchPlaceholder says what quick navigation finds.
const searchPlaceholder = "Cari apa saja"

func (a *App) headerSearch(c *ui.Context, width float32) {
	t := c.Theme()
	ui.Column(c).Width(width).Shrink(0).Children(func() {
		var input ui.Element
		shortcut := c.Shortcut(ui.Ctrl, ui.KeyK) || c.Shortcut(ui.Cmd, ui.KeyK)
		anchor := ui.Row(c).FillWidth().Height(34).Padding(0, 10).Gap(8).AlignItems(ui.Center).Radius(8).Background(t.Surface).Border(1, t.Border).Children(func() {
			ui.Icon(c, chromeIcon("search")).Size(16, 16).TextColor(faint(t)).Shrink(0)
			input = ui.TextInput(c.Key("global-search"), &a.chrome.search).Label("Cari di Space").Placeholder(searchPlaceholder).Search().Grow(1).MinWidth(0).Background(ui.RGBA(0, 0, 0, 0)).BorderWidth(0)
			if shortcut && a.toggleSearch() {
				input.Focus()
			}
			if !a.chrome.searchOpen && (input.Clicked() || input.Changed()) {
				a.toggleSearch()
			}
			// Enter runs the chosen result only while the results show;
			// with them closed it shows them first.
			if input.Submitted() {
				if a.chrome.searchOpen {
					a.chrome.searchSubmit = true
				} else {
					a.toggleSearch()
				}
			}
			if width >= 200 {
				kbd(c, "Ctrl K")
			}
		})
		popover(c, anchor, &a.chrome.searchOpen, max(width, 280), func() { a.searchResults(c) })
	})
}

// headerSearchButton is the narrow topbar's search: an icon button whose
// popover holds the search field and its results.
func (a *App) headerSearchButton(c *ui.Context) {
	t := c.Theme()
	shortcut := c.Shortcut(ui.Ctrl, ui.KeyK) || c.Shortcut(ui.Cmd, ui.KeyK)
	b := ui.ButtonBase(c.Key("search-button")).Label("Buka pencarian").Tooltip("Cari · Ctrl K").Size(34, 34).Shrink(0).Center().Radius(8).Border(1, t.Border).TextColor(t.TextMuted).Transition(motionState)
	if b.Hovered() || a.chrome.searchOpen {
		b.Background(t.SurfaceHover).TextColor(t.Text)
	}
	b.FocusRing(b.FocusVisible()).Children(func() { ui.Icon(c, chromeIcon("search")).Size(16, 16) })
	focus := (shortcut || b.Clicked()) && a.toggleSearch()
	popover(c, b, &a.chrome.searchOpen, 320, func() {
		input := ui.TextInput(c.Key("global-search"), &a.chrome.search).Label("Cari di Space").Placeholder(searchPlaceholder).Search().FillWidth()
		if focus {
			input.Focus()
		}
		if input.Submitted() {
			a.chrome.searchSubmit = true
		}
		a.searchResults(c)
	})
}

func (a *App) headerBell(c *ui.Context) {
	b := a.bellButton(c, "bell", 34, 16, bellUnread(a.bell(c.Now())))
	a.bellPanel(c, b, 420)
}

// syncState is what the sync pill and the phone's status dot show.
type syncState struct {
	// text is the pill's, as "Tersinkron · 07.15" or "Luring · 3 antre";
	// label names the connection for assistive technology.
	text, label, tip string
	color            ui.Color
	// review is set when queued changes need the user: a conflict, a
	// rejection or an error.
	review bool
	queued int
}

func (a *App) syncState(t *ui.Theme) syncState {
	s := syncState{text: "Tersinkron", label: "Terhubung", color: t.Success}
	var last time.Time
	syncing, errText, offline := false, a.offlineSync.err, a.conn == connOffline
	if cl := a.offlineClient(); cl != nil {
		var off bool
		var err string
		off, syncing, last, err = cl.OfflineStatus()
		offline = offline || off
		if errText == "" {
			errText = err
		}
	}
	for _, p := range a.offlineSync.items {
		switch p.State {
		case "conflict", "rejected":
			s.review = true
		default:
			s.queued++
		}
	}
	for _, at := range []time.Time{a.syncedAt, a.realtime.lastRefresh} {
		if at.After(last) {
			last = at
		}
	}
	queued := ""
	if s.queued > 0 {
		queued = fmt.Sprintf("%d antre", s.queued)
	}
	switch {
	case offline:
		s.text, s.label, s.color = strings.TrimSuffix("Luring · "+queued, " · "), "Tidak ada koneksi", t.Danger
		s.tip = "Tidak ada koneksi. Perubahan yang bisa diantrekan tersimpan di perangkat. Klik untuk mencoba lagi."
	case a.conn == connConnecting:
		s.text, s.label, s.color = "Menyambungkan…", "Menyambungkan…", t.Warning
	case syncing && s.queued > 0:
		s.text, s.color = "Menyinkronkan…", t.Warning
	case s.review:
		s.text, s.color = "Ada bentrok", t.Danger
		s.tip = "Ada perubahan perangkat yang bentrok atau ditolak. Klik untuk meninjau."
	case errText != "":
		s.text, s.color, s.review = "Gagal sinkron", t.Danger, true
		s.tip = "Klik untuk meninjau antrean sinkronisasi."
	case s.queued > 0:
		s.text, s.color = queued, t.Warning
		s.tip = "Perubahan tersimpan di perangkat — belum tersinkron. Klik untuk sinkronkan."
	case !last.IsZero():
		s.text += " · " + showAt(last, homeLoc(), "15.04")
	}
	if s.tip == "" {
		s.tip = "Diperiksa setiap 30 detik. Klik untuk sinkronkan sekarang."
		if a.realtime.connected {
			s.tip = "Pembaruan langsung aktif. Klik untuk sinkronkan sekarang."
		}
	}
	if errText != "" {
		s.tip += "\n" + errText
	}
	return s
}

// syncPillWidth is the pill's width beside the title: room for
// "Tersinkron · 23.59" and "Menyinkronkan…", so the minute ticking or the
// state changing never resizes it.
const syncPillWidth = 148

// syncPill shows the connection and sync state in the topbar. A click
// syncs; with changes queued or in conflict it opens Pengaturan ›
// Sinkronisasi too. compact keeps the dot and the time alone.
func (a *App) syncPill(c *ui.Context, compact bool) {
	t := c.Theme()
	s := a.syncState(t)
	b := ui.ButtonBase(c.Key("sync-pill")).Label(s.label).Tooltip(s.tip).Row().AlignItems(ui.Center).Gap(6).Shrink(0).Padding(4, 10).Radius(999).Background(t.SurfaceHover).TextColor(t.TextMuted).Transition(motionState)
	if !compact {
		b.Width(syncPillWidth)
	}
	if b.Hovered() {
		b.TextColor(t.Text)
	}
	b.FocusRing(b.FocusVisible()).Children(func() {
		ui.Box(c).Size(7, 7).Radius(3.5).Background(s.color).Shrink(0)
		text := s.text
		if compact {
			// Synced: the dot alone, as canvas A · Tablet; the tooltip
			// keeps the time. Otherwise the part that needs attention.
			if strings.HasPrefix(text, "Tersinkron") {
				return
			}
			if i := strings.LastIndex(text, " · "); i >= 0 {
				text = text[i+len(" · "):]
			}
		}
		ui.Text(c, text).FontSize(12).FontFeatures("tnum").MaxLines(1).MinWidth(0)
	})
	if b.Clicked() {
		a.ping(c.Now())
		a.refreshOffline(true)
		if s.review || s.queued > 0 {
			a.chrome.settingsTab = "Sinkronisasi"
			a.chrome.settingsDetail = true
			a.navigate(PathPengaturan)
		}
	}
}

// spaceCrumbs are the breadcrumbs over a Space's title: Space saya (back
// to the picker) › the Space › its tab.
func (a *App) spaceCrumbs(c *ui.Context, sp api.Space) {
	t := c.Theme()
	ui.Row(c.Key("crumbs")).Gap(4).AlignItems(ui.Center).MinWidth(0).Children(func() {
		back := ui.ButtonBase(c.Key("crumb-spaces")).Label("Kembali ke Space saya").Padding(0, 2).Radius(4).TextColor(faint(t))
		if back.Hovered() {
			back.TextColor(t.Text)
		}
		back.FocusRing(back.FocusVisible()).Children(func() { ui.Text(c, "Space saya").FontSize(11) })
		if back.Clicked() {
			a.openSpacePicker()
		}
		sep := func() { ui.Text(c, "›").FontSize(11).TextColor(faint(t)) }
		sep()
		ui.Text(c, sp.Name).FontSize(11).TextColor(t.TextMuted).MaxLines(1).MinWidth(0)
		if tab := a.chrome.tab; tab != "" {
			sep()
			ui.Text(c, tab).FontSize(11).TextColor(faint(t)).MaxLines(1).MinWidth(0)
		}
	})
}
