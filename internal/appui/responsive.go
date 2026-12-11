package appui

import (
	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/workspaceui"
)

// PathLainnya lists, on phones, what the desktop sidebar and Space tabs hold.
const PathLainnya = "/lainnya"

// layoutMode follows the window width, not the device: the web app and a
// narrowed desktop window share one layout per width. Settings › Tampilan
// can pin it to the phone or the desktop layout (canvas 32706e367026,
// option B, #108).
type layoutMode int

const (
	layoutDesktop layoutMode = iota
	layoutTablet
	layoutMobile
)

const (
	// phoneBelow is where Otomatis switches to the phone layout, and
	// desktopFrom where it switches back: the gap keeps a window dragged
	// across the line from flickering between the two. Both are DIPs,
	// after Skala tampilan.
	phoneBelow     = 768
	desktopFrom    = 800
	tabletMaxWidth = 1024
	// mobileMaxWidth is phoneBelow under its older name, for code that
	// sizes a phone part by the width alone.
	mobileMaxWidth = phoneBelow
	// phoneColumn is the phone layout's width on a wider window when
	// Tampilan is Selalu HP: one column in the middle.
	phoneColumn = 480
)

// Layout preference values (Preferences.Layout).
const (
	layoutAuto       = ""
	layoutPinPhone   = "phone"
	layoutPinDesktop = "desktop"
)

// frameLayout is this frame's layout, decided once by App.decideLayout
// before anything is built; set is false outside a frame of the app (a
// part built alone in a test), where the width alone decides.
var frameLayout struct {
	set   bool
	phone bool
	// window is the window's width the decision was made for: a context
	// of another size (a part built alone) decides by its own width.
	window float32
	// x and w are the phone column on a wider window (Selalu HP); w is 0
	// when the phone layout takes the whole window.
	x, w float32
}

// phoneLayout decides the layout for a window w DIPs wide: the
// preference first, then the width with the gap between phoneBelow and
// desktopFrom, where the layout stays as it was (wasPhone).
func phoneLayout(pref string, w float32, wasPhone bool) bool {
	switch pref {
	case layoutPinPhone:
		return true
	case layoutPinDesktop:
		return false
	}
	if wasPhone {
		return w < desktopFrom
	}
	return w < phoneBelow
}

// decideLayout fixes this frame's layout, before the shell is built.
func (a *App) decideLayout(c *ui.Context) {
	w, _ := c.Size()
	a.chrome.phone = phoneLayout(a.chrome.preferences.Layout, w, a.chrome.phone)
	frameLayout.set, frameLayout.phone, frameLayout.window, frameLayout.x, frameLayout.w = true, a.chrome.phone, w, 0, 0
	if a.chrome.phone && w > phoneColumn+48 && a.chrome.preferences.Layout == layoutPinPhone {
		frameLayout.w = phoneColumn
		frameLayout.x = float32(int((w - phoneColumn) / 2))
	}
}

// The board (workspaceui) follows the same layout as the rest of the app.
func init() {
	workspaceui.Viewport = func(c *ui.Context) (float32, bool) {
		w, _ := viewSize(c)
		return w, isMobile(c)
	}
}

// frameDecided reports whether this frame's layout applies to c.
func frameDecided(c *ui.Context) bool {
	w, _ := c.Size()
	return frameLayout.set && frameLayout.window == w
}

func viewportMode(c *ui.Context) layoutMode {
	w, _ := c.Size()
	if frameDecided(c) {
		switch {
		case frameLayout.phone:
			return layoutMobile
		case w < tabletMaxWidth:
			return layoutTablet
		}
		return layoutDesktop
	}
	switch {
	case w < phoneBelow:
		return layoutMobile
	case w < tabletMaxWidth:
		return layoutTablet
	}
	return layoutDesktop
}

func isMobile(c *ui.Context) bool { return viewportMode(c) == layoutMobile }

// viewSize is the size the page is laid out in: the window, or the phone
// column when Selalu HP keeps the phone layout on a wider window.
func viewSize(c *ui.Context) (float32, float32) {
	w, h := c.Size()
	if frameDecided(c) && frameLayout.phone && frameLayout.w > 0 {
		return frameLayout.w, h
	}
	return w, h
}

// viewLeft is where the page's column starts in the window: 0, or the
// phone column's left edge (Selalu HP on a wider window). Overlays that
// place themselves in window coordinates add it.
func viewLeft() float32 {
	if frameLayout.set && frameLayout.phone {
		return frameLayout.x
	}
	return 0
}

// startTaskFromAnywhere opens the creation form on the selected Space's
// board, or on the first Space the user may delegate in.
func (a *App) startTaskFromAnywhere() {
	if sp := a.selectedSpace(); sp == nil || sp.ReadOnly || !spaceCan(*sp, api.CapTasksManage) {
		for _, s := range a.access.spaces {
			if !s.ReadOnly && spaceCan(s, api.CapTasksManage) {
				a.selectSpace(s.ID)
				break
			}
		}
	}
	a.ensureTasks(false)
	a.beginTask()
	a.navigate(PathSpaces)
	a.chrome.tab = "Board tugas"
}

func spaceCan(s api.Space, capability string) bool {
	for _, r := range s.Roles {
		for _, c := range r.Capabilities {
			if c == capability {
				return true
			}
		}
	}
	for _, c := range s.Capabilities {
		if c == capability {
			return true
		}
	}
	return false
}

func sidebarRow(c *ui.Context, label string, active bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).FillWidth().Row().AlignItems(ui.Center).MinHeight(44).Padding(0, 10).Radius(8).TextColor(t.Text).Transition(motionState)
	if active {
		b.Background(t.SurfaceHover)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.FocusRing(b.FocusVisible()).Children(func() { ui.Text(c, label).MaxLines(1) })
	return b
}

func (a *App) mobileActiveTab() string {
	p := a.router.Path()
	switch {
	case p == PathUntukku || p == PathJobdesk || p == PathReminder || p == PathUntukTask || p == PathUntukRapat:
		return "untukku"
	case p == PathSpaces || p == PathMedhum:
		if sp := a.selectedSpace(); sp != nil && sp.Kind == api.SpaceShared {
			return ""
		}
		if a.chrome.tab == "Board tugas" {
			return "board"
		}
		if a.chrome.tab == "Beranda" || a.chrome.tab == "" {
			return "home"
		}
		// Another tab of the Space: its tab row shows where, and no
		// item of the bar is lit.
		return ""
	case p == PathLainnya:
		return "more"
	}
	return ""
}

func (a *App) openMobileTab(key string) {
	switch key {
	case "untukku":
		a.navigate(PathUntukku)
	case "home", "board":
		if sp := a.selectedSpace(); sp == nil || sp.Kind == api.SpaceShared {
			for _, s := range a.access.spaces {
				if s.Kind != api.SpaceShared {
					a.selectSpace(s.ID)
					break
				}
			}
		}
		a.chrome.tab = map[string]string{"home": "Beranda", "board": "Board tugas"}[key]
		a.navigate(PathSpaces)
	case "medhum":
		for _, s := range a.access.spaces {
			if s.Kind == api.SpaceShared {
				a.selectSpace(s.ID)
				a.chrome.tab = defaultSpaceTab(s)
				break
			}
		}
		a.navigate(PathSpaces)
	default:
		a.navigate(PathLainnya)
	}
}

// lainnyaPage gathers, for phones, what the sidebar, the profile menu and
// the Space tabs reach on wider windows.
func (a *App) lainnyaPage(c *ui.Context) {
	t := c.Theme()
	type entry struct {
		label, detail, icon string
		open                func()
	}
	space := func(tab string) func() {
		return func() {
			if a.selectedSpace() == nil {
				a.openMobileTab("home")
			}
			a.chrome.tab = tab
			a.navigate(PathSpaces)
		}
	}
	// What only some roles may do shows only to them, or says what the
	// others find there (audit F44).
	members, bot := "Siapa saja di divisimu", "Tautkan WhatsApp-mu"
	if a.anySpaceCap(api.CapMembersManage) || a.anySpaceCap(api.CapInvitationsManage) {
		members = "Role dan undangan"
	}
	if a.anySpaceCap(api.CapWhatsAppManage) {
		bot = "Bot WhatsApp dan pengingat"
	}
	entries := []entry{{"Pengingat pribadi", "Privat, hanya ke perangkatmu", "bell", func() { a.navigate(PathReminder) }}}
	if a.anySpaceCap(api.CapPingSend) {
		entries = append(entries, entry{"Kirim ping", "Colek anggota divisi", "send", func() {
			if a.selectedSpace() == nil {
				a.openMobileTab("home")
			}
			a.chrome.pingOpen = true
		}})
	}
	entries = append(entries, []entry{
		{"Agenda", "Rapat dan kehadiran", "calendar", space("Agenda")},
		{"Catatan", "Catatan dan template", "note", space("Catatan")},
		{"Anggota", members, "users", space("Anggota")},
		{"Bot WhatsApp", bot, "whatsapp", space("Bot WhatsApp")},
		{"Refleksi", "Refleksi periode untuk Kaderisasi", "note", func() { a.navigate(PathRefleksi) }},
		{"List hari-H", "Checklist acara divisi", "check", func() { a.navigate(PathHariH) }},
		{"Arsip periode", "Periode lama", "archive", func() { a.navigate(PathArsip) }},
		{"Panduan", "Cara pakai Space, per peran", "book", func() { a.guide.open = ""; a.navigate(PathPanduan) }},
		{"Pengaturan", "Perangkat, akun, sinkronisasi", "settings", func() { a.chrome.settingsDetail = false; a.navigate(PathPengaturan) }},
		{"Tampilan", "Tema, aksen, HP atau desktop", "palette", func() { a.openSettings("Tampilan", "") }},
	}...)
	if a.sopMenuVisible() {
		entries = append(entries, entry{"Evaluasi SOP", "Temuan dan laporan", "shield", func() { a.navigate(PathEvaluasi) }})
	}
	if a.isAdmin() {
		entries = append(entries, entry{"Organisasi", "Periode dan kadiv", "shield", func() { a.navigate(PathOrganisasi) }})
	}
	if a.isMonitor() {
		entries = append(entries, entry{"Pemantauan", "Semua divisi, hanya-baca", "eye", func() { a.navigate(PathPemantauan) }})
	}
	ui.Scroll(c.Key("lainnya")).Fill().Label("Menu lainnya").Children(func() {
		ui.Column(c).FillWidth().Padding(16, 16, 32, 16).Gap(14).Children(func() {
			a.menuHeader(c)
			a.installCard(c)
			ui.Grid(c).FillWidth().Columns(2).Gap(10).Children(func() {
				for _, e := range entries {
					b := ui.ButtonBase(c.Key(e.label)).Label(e.label).Column().Gap(10).Padding(14).MinHeight(92).Radius(14).Background(t.Surface).Border(1, t.Border).AlignItems(ui.Start)
					if b.Hovered() {
						b.Background(t.SurfaceHover)
					}
					b.FocusRing(b.FocusVisible()).Children(func() {
						ui.Icon(c, spaceIcon(e.icon)).Size(20, 20).TextColor(t.Accent)
						ui.Column(c).Gap(2).Children(func() {
							ui.Text(c, e.label).FontSize(14).MaxLines(1)
							ui.Text(c, e.detail).FontSize(11).TextColor(t.TextMuted).MaxLines(2)
						})
					})
					if b.Clicked() {
						e.open()
					}
				}
			})
			ui.Row(c).FillWidth().Padding(12).Gap(12).Radius(14).Background(t.Surface).Border(1, t.Border).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(36, 36).Radius(18).Center().Background(t.Accent).Children(func() {
					ui.Text(c, personInitials(a.user.DisplayName)).Bold().TextColor(t.AccentText)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, a.user.DisplayName).Bold().MaxLines(1)
					muted(c, a.user.Email).MaxLines(1)
				})
				if spaceButton(c, "Keluar akun", "logout", false).Disabled(a.loggingOut).Clicked() {
					a.logout()
				}
			})
			// The profile menu of wider windows: the phone's avatar opens
			// this page, so its entries are here (demo 1.0.5 #14).
			if a.onboardingActive() || a.tourAvailable() || a.welcomeAvailable() {
				ui.Row(c.Key("lainnya-profile")).FillWidth().Gap(8).Wrap().Children(func() {
					if a.onboardingActive() && spaceButton(c, "Ubah profil", "user", false).Clicked() {
						a.doOnboardingStep(api.OnboardProfile)
					}
					if a.tourAvailable() && spaceButton(c, "Ulangi tur", "compass", false).Clicked() {
						a.startTour()
					}
					if a.welcomeAvailable() && spaceButton(c, "Ulangi sambutan Ace", "spark", false).Clicked() {
						a.replayWelcome()
					}
				})
			}
			muted(c, "Space · "+a.Version)
		})
	})
}

// defaultSpaceTab is the tab a Space opens on: Medhum opens on its content,
// as on canvas A; division Spaces on their Beranda.
func defaultSpaceTab(s api.Space) string {
	if s.Code == "medhum" {
		return medhumSpaceTab
	}
	return "Beranda"
}
