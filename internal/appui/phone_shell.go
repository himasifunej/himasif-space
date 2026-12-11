package appui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
)

// The phone layout of option B, "Pulau Ace" (canvas 32706e367026, #108):
// a header with the Space as a pill, the page, and a floating black bar at
// the bottom with Ace in its middle. Ace holds the notifications and the
// quick actions (the bell of wider windows is not on a phone), and short
// messages grow out of the bar.

const (
	// islandBarHeight is the floating bar; islandBarGap the room around it.
	islandBarHeight = 64
	islandBarGap    = 12
	// acePillW and acePillH are Ace in the middle of the bar.
	acePillW = 76
	acePillH = 48
)

// WebShell is what the web page tells about the browser around it, for
// a PWA: an optional addition to WebPlatform (the desktop app has none).
type WebShell interface {
	// Standalone reports whether Space runs installed (display-mode
	// standalone), not in a browser's tab.
	Standalone() bool
	// SafeArea is the screen's unsafe edges in CSS pixels (a notch, the
	// home bar): env(safe-area-inset-*) of the page.
	SafeArea() (top, right, bottom, left float32)
	// CanInstall reports whether the browser offered to install Space
	// (beforeinstallprompt); Install asks it to.
	CanInstall() bool
	Install()
	// IOS reports a Safari on iPhone or iPad, which installs from Share.
	IOS() bool
}

func (a *App) webShell() WebShell {
	if s, ok := a.Web.(WebShell); ok {
		return s
	}
	return nil
}

// safeArea is the room the page leaves at the top and the bottom of the
// screen for a notch and a home bar, in DIPs. It counts installed only:
// a browser's tab keeps its own bars around the page.
func (a *App) safeArea(c *ui.Context) (top, bottom float32) {
	s := a.webShell()
	if s == nil {
		return 0, 0
	}
	t, _, b, _ := s.SafeArea()
	z := c.Zoom()
	if z <= 0 {
		z = 1
	}
	return t / z, b / z
}

// mobileShell is the phone layout. Panels that sit beside the board on
// desktop open full screen. With Tampilan on Selalu HP and a wider window
// it is a column of phoneColumn DIPs in the middle.
func (a *App) mobileShell(c *ui.Context) {
	t := c.Theme()
	w, h := viewSize(c)
	top, bottom := a.safeArea(c)
	shell := func() {
		ui.Column(c.Key("mobile-shell")).Width(w).FillHeight().Background(t.Background).Children(func() {
			a.phoneHeader(c, top)
			a.setupBanner(c, true)
			a.router.View(c, func(r *ui.Route) { a.page(c, r) }).Grow(1).MinHeight(0).FillWidth().MinWidth(0)
			a.islandBar(c, bottom)
		})
	}
	if frameLayout.w > 0 {
		ui.Row(c.Key("phone-column")).Fill().Justify(ui.Center).Background(phoneColumnSurround(t)).Children(func() {
			ui.Box(c).FillHeight().Width(1).Background(t.Border)
			shell()
			ui.Box(c).FillHeight().Width(1).Background(t.Border)
		})
	} else {
		shell()
	}
	a.aceSheet(c, bottom)
	a.spaceSwitcherSheet(c, bottom)
	tid, sheet := a.sheetTask()
	overlay := a.chrome.appearance || sheet || (a.taskFormsVisible() && (a.tasks.draft != nil || a.tasks.forward != nil))
	if !overlay {
		return
	}
	ui.Overlay(c, func() {
		ui.Column(c.Key("mobile-panel")).Absolute().Left(viewLeft()).Top(0).Width(w).Height(h).Padding(top, 0, bottom, 0).Background(t.Background).Children(func() {
			switch {
			case a.chrome.appearance:
				a.appearance(c)
			case a.tasks.draft != nil:
				a.taskSheet(c)
			case a.tasks.forward != nil:
				a.taskForwardSheet(c)
			default:
				// The task's sheet takes the whole screen, over the bar;
				// its close button leads back.
				a.taskSheetPanel(c, tid)
			}
		})
	})
}

// phoneColumnSurround is the window around the phone column: a step
// darker than the page, so the column reads as the app.
func phoneColumnSurround(t *ui.Theme) ui.Color {
	b := t.Background
	return ui.RGB(uint8(float32(b.R)*.7), uint8(float32(b.G)*.7), uint8(float32(b.B)*.7))
}

// phoneTitles names the pages that are not a Space in the header.
var phoneTitles = map[string]string{PathUntukku: "Untukku", PathUntukTask: "Detail tugas", PathUntukRapat: "Rapat", PathJobdesk: "Jobdesk saya", PathReminder: "Pengingat pribadi", PathArsip: "Arsip periode", PathPengaturan: "Pengaturan", PathOrganisasi: "Organisasi", PathEvaluasi: "Evaluasi SOP", PathLainnya: "Menu", PathPanduan: "Panduan", PathPemantauan: "Pemantauan", PathRefleksi: "Refleksi", PathHariH: "List hari-H"}

// phoneHeader is the top of the phone layout: the Space as a pill that
// opens the switcher, then search, the sync dot and the profile.
func (a *App) phoneHeader(c *ui.Context, top float32) {
	t := c.Theme()
	ui.Row(c.Key("mobile-top")).FillWidth().Height(56+top).Shrink(0).Padding(top, 8, 0, 12).Gap(4).AlignItems(ui.Center).Background(t.Background).Children(func() {
		title, inSpace := phoneTitles[a.router.Path()], false
		if title == "" {
			title, inSpace = a.spaceTitle(), true
		}
		pill := ui.ButtonBase(c.Key("mobile-space")).Label("Pindah Space").Tooltip("Pindah Space").Row().Gap(8).AlignItems(ui.Center).Height(touchMin).Padding(0, 12, 0, 8).Radius(touchMin/2).MinWidth(0).Shrink(1).Background(t.Surface).Border(1, t.Border).Transition(motionState)
		if pill.Pressed() || a.chrome.periodOpen {
			pill.Background(t.SurfaceHover)
		}
		pill.FocusRing(pill.FocusVisible()).Children(func() {
			if sp := a.selectedSpace(); sp != nil && inSpace {
				spaceMark(c, *sp, 26)
			} else {
				ui.Image(c, spaceBrand()).Size(26, 26).Shrink(0).Fit(ui.Contain)
			}
			ui.Text(c, title).FontSize(15).Bold().MaxLines(1).MinWidth(0).Shrink(1)
			ui.Icon(c, spaceIcon("down")).Size(14, 14).Shrink(0).TextColor(t.TextMuted)
		})
		if pill.Clicked() {
			a.chrome.periodOpen = !a.chrome.periodOpen
			a.chrome.notificationsOpen = false
		}
		ui.Box(c).Grow(1)
		search := spaceIconButton(c.Key("mobile-search"), "Buka pencarian", "search")
		focus := search.Clicked() && a.toggleSearch()
		w, _ := viewSize(c)
		popover(c, search, &a.chrome.searchOpen, min(w-24, 360), func() {
			input := ui.TextInput(c.Key("global-search"), &a.chrome.search).Label("Cari di Space").Placeholder(searchPlaceholder).FillWidth()
			if focus {
				input.Focus()
			}
			if input.Submitted() {
				a.chrome.searchSubmit = true
			}
			a.searchResults(c)
		})
		// The phone keeps the sync state to a dot; a tap syncs, and opens
		// the queue when changes wait or conflict.
		sync := a.syncState(t)
		dot := ui.ButtonBase(c.Key("mobile-sync")).Label(sync.label).Tooltip(sync.text).Size(touchMin, touchMin).Center()
		dot.FocusRing(dot.FocusVisible()).Children(func() {
			ui.Box(c).Size(8, 8).Radius(4).Background(sync.color)
		})
		if dot.Clicked() {
			a.ping(c.Now())
			a.refreshOffline(true)
			if sync.review || sync.queued > 0 {
				a.chrome.settingsTab = "Sinkronisasi"
				a.chrome.settingsDetail = true
				a.navigate(PathPengaturan)
			}
		}
		me := ui.ButtonBase(c.Key("mobile-me")).Label("Menu profil").Size(touchMin, touchMin).Radius(10).Center()
		me.FocusRing(me.FocusVisible()).Children(func() {
			ui.Box(c).Size(30, 30).Radius(15).Center().Background(t.Accent).Children(func() {
				ui.Text(c, personInitials(a.user.DisplayName)).FontSize(11).Bold().TextColor(t.AccentText)
			})
		})
		if me.Clicked() {
			a.navigate(PathLainnya)
		}
	})
}

type mobileTab struct{ key, label, icon string }

// islandBar is the floating bar: Beranda, Untukku, Ace, Board and Menu,
// with a line above it while something loads.
func (a *App) islandBar(c *ui.Context, bottom float32) {
	t := c.Theme()
	active := a.mobileActiveTab()
	unread := bellUnread(a.bell(c.Now()))
	ui.Column(c.Key("island-area")).FillWidth().Shrink(0).Padding(4, islandBarGap, 8+bottom, islandBarGap).Gap(6).Background(t.Background).Children(func() {
		if msg := a.islandBusy(); msg != "" {
			// A message grows out of the bar while Space loads.
			ui.Row(c.Key("island-msg")).AlignSelf(ui.Center).Height(28).Padding(0, 14).Gap(8).Radius(14).AlignItems(ui.Center).Background(islandBlack).Border(1, islandBorder).
				Transition(ui.ElementTransition{Duration: motionDuration, Ease: motionEase, Enter: &ui.Motion{Opacity: 0, Y: 12, Scale: .9}, Exit: &ui.Motion{Opacity: 0, Y: 12, Scale: .9}}).
				Children(func() {
					ui.Spinner(c).Size(12, 12).TextColor(islandText)
					ui.Text(c, msg).FontSize(12).TextColor(islandText).MaxLines(1)
				})
		}
		nav := ui.Row(c.Key("mobile-nav"))
		a.tourTarget("mobile-nav", nav)
		nav.FillWidth().Height(islandBarHeight).Padding(0, 6).Radius(islandBarHeight/2).Background(islandBlack).Border(1, islandBorder).AlignItems(ui.Center).
			Shadow(0, 10, 28, 0, ui.RGBA(0, 0, 0, .35)).Children(func() {
			item := func(tab mobileTab) {
				on := active == tab.key
				b := ui.ButtonBase(c.Key(tab.key)).Label(tab.label).Grow(1).MinWidth(0).FillHeight().Column().Center().Gap(3).TextColor(ui.RGBA(islandText.R, islandText.G, islandText.B, .6))
				if on {
					b.TextColor(islandText)
				}
				b.FocusRing(b.FocusVisible()).Children(func() {
					icon := ui.Icon(c, spaceIcon(tab.icon)).Size(20, 20)
					if on {
						icon.TextColor(t.Accent)
					}
					ui.Text(c, tab.label).FontSize(10).MaxLines(1)
				})
				if b.Clicked() {
					a.openMobileTab(tab.key)
				}
			}
			item(mobileTab{"home", "Beranda", "home"})
			item(mobileTab{"untukku", "Untukku", "task"})
			a.acePill(c, unread)
			item(mobileTab{"board", "Board", "board"})
			item(mobileTab{"more", "Menu", "more"})
		})
	})
}

// islandBusy is what the bar says while Space loads, or "".
func (a *App) islandBusy() string {
	switch {
	case a.loggingOut:
		return "Keluar…"
	case a.tasks.loading && !a.tasks.loaded:
		return "Memuat tugas…"
	case a.deliveries.loading && a.chrome.notificationsOpen:
		return "Memuat kabar…"
	}
	return ""
}

// acePill is Ace in the middle of the bar: a tap opens the notifications
// and the quick actions. The count of unread news sits on its corner.
func (a *App) acePill(c *ui.Context, unread int) {
	t := c.Theme()
	label := "Ace · notifikasi dan aksi cepat"
	if unread > 0 {
		label = fmt.Sprintf("Ace · %d notifikasi belum dibaca", unread)
	}
	b := ui.ButtonBase(c.Key("ace-pill")).Label(label).Tooltip(label).Size(acePillW, acePillH).Shrink(0).Margin(0, 4).Radius(acePillH/2).Center().Background(ui.Hex("#1d1c17")).Border(1, islandBorder).Transition(motionState)
	if b.Pressed() || a.chrome.notificationsOpen {
		b.Background(ui.Hex("#2b2821")).Border(1, t.Accent)
	}
	b.FocusRing(b.FocusVisible()).Children(func() {
		face := ""
		if unread > 0 {
			face = AceFaceHappy
		}
		ui.Row(c).Gap(7).Center().Children(func() {
			for side := range 2 {
				h := float32(16)
				if face == AceFaceHappy {
					h = 8
				}
				ui.Box(c.Key(side)).Size(7, h).Radius(3.5).Background(ui.RGB(255, 255, 255)).Transition(motionState)
			}
		})
		if unread > 0 {
			text := fmt.Sprint(unread)
			if unread > 9 {
				text = "9+"
			}
			ui.Box(c.Key("ace-count")).Absolute().Top(-4).Right(-2).MinWidth(18).Height(18).Padding(0, 5).Radius(9).Center().Background(t.Danger).Border(2, islandBlack).
				Transition(ui.ElementTransition{Duration: motionDuration, Ease: motionEase, Enter: &ui.Motion{Opacity: 0, Scale: .6}, Exit: &ui.Motion{Opacity: 0, Scale: .6}}).
				Children(func() {
					ui.Text(c, text).FontSize(10).FontWeight(700).FontFeatures("tnum").TextColor(ui.RGB(255, 255, 255))
				})
		}
	})
	if b.Clicked() {
		a.toggleAce()
	}
}

// toggleAce opens or closes Ace's sheet; opening loads the news.
func (a *App) toggleAce() {
	open := !a.chrome.notificationsOpen
	a.chrome.membersOpen, a.chrome.searchOpen, a.chrome.profileOpen, a.chrome.periodOpen = false, false, false, false
	a.chrome.notificationsOpen = open
	if open {
		a.chrome.bell.limit = bellPage
		a.PollDeliveries()
		a.loadTaskNotifications()
	}
}

// phoneSheet is a sheet from the bottom of the phone layout, above the
// home bar: a grabber, a title row, and body.
func (a *App) phoneSheet(c *ui.Context, key, title string, open *bool, bottom float32, head func(), body func()) {
	t := c.Theme()
	w, h := viewSize(c)
	ui.DialogBase(c.Key(key), open, func(backdrop, panel ui.Element) {
		dialogMotion(backdrop, panel)
		backdrop.Background(ui.RGBA(0, 0, 0, .5)).Justify(ui.End).AlignItems(ui.Center)
		panel.Width(w).MaxHeight(h*.86).Radius(22, 22, 0, 0).Column().Background(t.Surface).Border(1, t.Border).Padding(0, 0, bottom, 0).Label(title).Children(func() {
			ui.Box(c).Width(36).Height(4).Radius(2).Background(t.Border).AlignSelf(ui.Center).Margin(8, 0, 4, 0).Shrink(0)
			ui.Row(c.Key("sheet-title")).FillWidth().Shrink(0).Padding(4, 8, 8, 18).Gap(10).AlignItems(ui.Center).Children(func() {
				head()
				if spaceIconButton(c, "Tutup", "close").Clicked() {
					*open = false
				}
			})
			body()
		})
	})
}

// aceSheet is what Ace opens: the quick actions, then the news that the
// bell lists on wider windows.
func (a *App) aceSheet(c *ui.Context, bottom float32) {
	if !a.chrome.notificationsOpen {
		return
	}
	t := c.Theme()
	if !a.tasks.notificationsLoaded && !a.tasks.notificationsBusy && a.tasks.notificationsErr == "" {
		a.loadTaskNotifications()
	}
	items := a.bell(c.Now())
	unread := bellUnread(items)
	a.phoneSheet(c, "ace-sheet", "Ace", &a.chrome.notificationsOpen, bottom, func() {
		aceEyes(c, AceFaceHappy, .9)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, "Ace").FontSize(16).Bold()
			muted(c, "Kabar dan aksi cepat").MaxLines(1)
		})
	}, func() {
		ui.Row(c.Key("ace-actions")).FillWidth().Shrink(0).Padding(0, 14, 12, 14).Gap(8).Children(func() {
			quick := func(text, label, icon string, enabled bool, open func()) {
				b := ui.ButtonBase(c.Key(text)).Label(label).Grow(1).Basis(0).MinWidth(0).Column().Gap(6).Padding(12, 6).Radius(14).Center().Background(t.Background).Border(1, t.Border).TextColor(t.Text).Transition(motionState)
				if !enabled {
					b.Disabled(true).Opacity(.45)
				} else if b.Pressed() {
					b.Background(t.SurfacePressed)
				}
				b.FocusRing(b.FocusVisible()).Children(func() {
					ui.Icon(c, spaceIcon(icon)).Size(20, 20).TextColor(t.Accent)
					ui.Text(c, text).FontSize(12).FontWeight(600).MaxLines(1)
				})
				if enabled && b.Clicked() {
					a.chrome.notificationsOpen = false
					open()
				}
			}
			quick("Buat tugas", "Buat tugas", "plus", !a.isAdmin() && len(a.manageableDivisions()) > 0, a.startTaskFromAnywhere)
			quick("Kirim ping", "Kirim ping", "send", a.anySpaceCap(api.CapPingSend), func() {
				if a.selectedSpace() == nil {
					a.openMobileTab("home")
				}
				a.chrome.pingOpen = true
			})
			quick("Pengingat", "Buka pengingat pribadi", "bell", true, func() { a.navigate(PathReminder) })
		})
		a.aceNotulenCards(c, c.Now())
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(t.Border)
		ui.Row(c.Key("ace-news-head")).FillWidth().Shrink(0).Padding(10, 10, 2, 18).Gap(8).AlignItems(ui.Center).Children(func() {
			head := "Kabar baru"
			if unread > 0 {
				head = fmt.Sprintf("Kabar baru · %d", unread)
			}
			ui.Text(c, head).FontSize(13).Bold().Grow(1)
			if bellAction(c, "Tandai semua dibaca", "check", bellQuiet, unread == 0, "Semua sudah dibaca").Clicked() {
				a.markBellRead(items)
			}
		})
		for _, msg := range []string{a.deliveries.notificationErr, a.deliveries.err, a.tasks.notificationsErr} {
			if msg != "" {
				muted(c, msg).Padding(0, 18, 6, 18)
			}
		}
		ui.Scroll(c.Key("ace-scroll")).FillWidth().Grow(1).Shrink(1).MinHeight(0).Children(func() {
			ui.Column(c.Key("bell-rows")).FillWidth().Padding(0, 8, 12, 8).Gap(2).Children(func() {
				a.bellRows(c, items)
			})
		})
	})
}

// spaceSwitcherSheet is the Space pill's sheet: the periods as a segment,
// then the Spaces of the open period as cards.
func (a *App) spaceSwitcherSheet(c *ui.Context, bottom float32) {
	if !a.chrome.periodOpen {
		return
	}
	t := c.Theme()
	a.phoneSheet(c, "space-switcher", "Pindah Space", &a.chrome.periodOpen, bottom, func() {
		ui.Text(c, "Pindah Space").FontSize(16).Bold().Grow(1)
	}, func() {
		ui.Scroll(c.Key("switcher-scroll")).FillWidth().Grow(1).Shrink(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Padding(0, 16, 16, 16).Gap(14).Children(func() {
				if len(a.periods) > 1 {
					labels := make([]string, len(a.periods))
					sel := 0
					for i, p := range a.periods {
						labels[i] = periodLabel(p)
						if p.Status == api.PeriodClosed {
							labels[i] += " · arsip"
						}
						if p.ID == a.periodID {
							sel = i
						}
					}
					if i := segmented(c, "Periode", labels, sel); i >= 0 && i != sel {
						a.changePeriod(a.periods[i].ID)
					}
				}
				if len(a.access.spaces) == 0 {
					muted(c, "Belum ada Space di periode ini.")
					return
				}
				for _, group := range []struct {
					label  string
					shared bool
				}{{"Divisi", false}, {"Space bersama", true}} {
					var spaces []api.Space
					for _, s := range a.access.spaces {
						if (s.Kind == api.SpaceShared) == group.shared {
							spaces = append(spaces, s)
						}
					}
					if len(spaces) == 0 {
						continue
					}
					ui.Text(c.Key("group-"+group.label), group.label).FontSize(11).FontWeight(600).TextColor(faint(t))
					ui.Grid(c.Key("cards-" + group.label)).FillWidth().Columns(2).Gap(10).Children(func() {
						for _, s := range spaces {
							a.spaceCard(c, s)
						}
					})
				}
				if b := spaceButton(c.Key("switcher-archive"), "Arsip periode", "archive", false); b.Clicked() {
					a.chrome.periodOpen = false
					a.navigate(PathArsip)
				}
			})
		})
	})
}

// spaceCard is one Space in the switcher.
func (a *App) spaceCard(c *ui.Context, s api.Space) {
	t := c.Theme()
	on := a.selectedSpaceID() == s.ID && (a.router.Path() == PathSpaces || a.router.Path() == PathMedhum)
	b := ui.ButtonBase(c.Key(s.ID)).Label(s.Name).Column().Gap(10).Padding(12).MinHeight(96).MinWidth(0).Radius(14).AlignItems(ui.Start).Background(t.Background).Border(1, t.Border).Transition(motionState)
	switch {
	case on:
		b.Border(1, t.Accent).Background(accentSoft(t))
	case b.Pressed():
		b.Background(t.SurfacePressed)
	}
	b.FocusRing(b.FocusVisible()).Children(func() {
		spaceMark(c, s, 30)
		ui.Column(c).FillWidth().MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, s.Name).FontSize(14).FontWeight(600).MaxLines(1)
			detail := "Divisi"
			switch {
			case s.Kind == api.SpaceShared:
				detail = "Space bersama"
			case s.Access == api.AccessMonitor:
				detail = "Pemantauan"
			case s.ReadOnly:
				detail = "Hanya baca"
			}
			ui.Text(c, detail).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
		})
	})
	if b.Clicked() {
		a.selectSpace(s.ID)
		a.chrome.tab = defaultSpaceTab(s)
		a.navigate(PathSpaces)
		a.chrome.periodOpen = false
	}
}

// installCard is "Pasang Space" in Menu: only in a browser's tab, not
// once installed, and until it is put off.
func (a *App) installCard(c *ui.Context) {
	s := a.webShell()
	if s == nil || s.Standalone() || a.Web.Get(installLaterKey) != "" {
		return
	}
	t := c.Theme()
	ui.Row(c.Key("install-card")).FillWidth().Padding(14).Gap(12).Radius(14).Background(t.Surface).Border(1, t.Border).AlignItems(ui.Start).Children(func() {
		ui.Image(c, spaceBrand()).Size(36, 36).Shrink(0).Fit(ui.Contain)
		ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
			ui.Text(c, "Pasang Space").FontSize(14).Bold()
			how := "Buka menu browser, lalu pilih Instal aplikasi atau Tambahkan ke layar utama."
			switch {
			case s.CanInstall():
				how = "Buka Space dari layar utama seperti aplikasi, tanpa bilah browser."
			case s.IOS():
				how = "Ketuk Bagikan di Safari, lalu Tambahkan ke Layar Utama."
			}
			muted(c, how)
			ui.Row(c).Gap(8).Children(func() {
				if s.CanInstall() && spaceButton(c.Key("install-now"), "Pasang", "plus", true).Clicked() {
					s.Install()
				}
				if spaceButton(c.Key("install-later"), "Nanti saja", "", false).Clicked() {
					a.Web.Set(installLaterKey, time.Now().UTC().Format(time.DateOnly))
				}
			})
		})
	})
}

// installLaterKey keeps, in this browser, that Pasang Space was put off.
const installLaterKey = "space.install.later"

// menuHeader opens Menu: Space's hexagon and who is signed in.
func (a *App) menuHeader(c *ui.Context) {
	ui.Row(c.Key("menu-head")).FillWidth().Padding(16).Gap(14).Radius(18).AlignItems(ui.Center).Background(islandBlack).Border(1, islandBorder).Children(func() {
		ui.Image(c, spaceBrand()).Size(44, 44).Shrink(0).Fit(ui.Contain)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, "Menu").FontSize(20).Bold().TextColor(islandText)
			name := a.user.DisplayName
			if sp := a.selectedSpace(); sp != nil {
				name += " · " + sp.Name
			}
			ui.Text(c, name).FontSize(12).TextColor(ui.RGBA(islandText.R, islandText.G, islandText.B, .65)).MaxLines(1)
		})
	})
}

// layoutChoices are Tampilan's options, in Preferences.Layout's values.
var layoutChoices = []struct{ value, label string }{
	{layoutAuto, "Otomatis"},
	{layoutPinPhone, "Selalu HP"},
	{layoutPinDesktop, "Selalu desktop"},
}

// layoutSection is Tampilan's "Tata letak": the phone or the desktop
// layout, by the window's width or always one. Saved on this device.
func (a *App) layoutSection(c *ui.Context) {
	p := &a.chrome.preferences
	SettingSection(c, "Tata letak", "", func() {
		SettingRow(c, "Tampilan", "Otomatis memakai tampilan HP di bawah 768 px dan kembali ke desktop dari 800 px, agar tidak berganti-ganti saat jendela diubah. Disimpan di perangkat ini.", func() {
			labels := make([]string, len(layoutChoices))
			sel := 0
			for i, o := range layoutChoices {
				labels[i] = o.label
				if o.value == p.Layout {
					sel = i
				}
			}
			if i := segmented(c, "Tampilan", labels, sel); i >= 0 && i != sel {
				p.Layout = layoutChoices[i].value
				// The page stays open as the layout changes around it: a
				// phone shows Pengaturan's list unless a page is open.
				a.chrome.settingsDetail = true
				a.savePreferences(c)
			}
		})
		now := "Sekarang: tampilan desktop"
		if a.chrome.phone {
			now = "Sekarang: tampilan HP"
			if p.Layout == layoutPinPhone && frameLayout.w > 0 {
				now += ", satu kolom di tengah jendela"
			}
		}
		settingsRowBody(c, "layout-now", func() {
			ui.Text(c.Key("layout-now"), now).FontSize(12).TextColor(c.Theme().TextMuted)
		})
	})
}
