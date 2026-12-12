package appui

import (
	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
)

// isAdmin reports whether the user is the organization's admin account.
func (a *App) isAdmin() bool { return a.user.Kind == api.AccountOrganizationAdmin }

// View builds the window's interface.
func (a *App) View(c *ui.Context) {
	a.loadPreferences()
	a.applyDisplayScale(c)
	a.decideLayout(c)
	dark := a.DarkAppearance(c.Theme().Dark)
	c.SetTheme(paletteTheme(dark, a.chrome.preferences))
	t := c.Theme()
	splash := false
	skeletons := skeletonsDrawn
	ui.Column(c).Fill().Background(t.Background).TextColor(t.Text).Children(func() {
		if bar := c.TitleBar(); bar.Height > 0 {
			ui.Row(c).FillWidth().Height(bar.Height).Shrink(0).Padding(0, bar.Right+12, 0, bar.Left+12).AlignItems(ui.Center).DragWindow().Background(t.Surface).Children(func() {
				ui.Text(c, "Space · Ruang Kerja HIMASIF").FontSize(11).TextColor(t.TextMuted)
			})
		}
		ui.Column(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
			if splash = a.splashing(c); splash {
				return
			}
			if a.accountFlowView(c) {
				return
			}
			switch a.screen {
			case screenStarting:
				a.starting(c)
			case screenOffline:
				a.offline(c)
			case screenShell:
				a.shell(c)
			default:
				a.loginView(c)
			}
		})
	})
	if a.screen != screenStarting && !splash && !a.firstScreenRun {
		a.firstScreenRun = true
		if a.FirstScreen != nil {
			a.FirstScreen()
		}
	}
	if !a.contentShownRun && a.ContentShown != nil && a.screen != screenStarting && !splash &&
		skeletonsDrawn == skeletons && a.shellSettled() {
		a.contentShownRun = true
		a.ContentShown()
	}
}

// shellSettled reports whether the shell has what every page stands on:
// the periods and divisions, loaded or failed. Other screens have nothing
// to wait for.
func (a *App) shellSettled() bool {
	return a.screen != screenShell || !a.periodsLoading && !a.divisionsLoading
}

// DarkAppearance resolves the device theme for auxiliary native windows too.
// Call from the UI thread, like View.
func (a *App) DarkAppearance(systemDark bool) bool {
	a.loadPreferences()
	if a.chrome.preferences.Theme == "system" {
		return systemDark
	}
	return a.chrome.preferences.Theme == "dark"
}

// muted builds a small secondary text.
func muted(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(12).TextColor(c.Theme().TextMuted)
}

// starting is the door while a saved session is confirmed: Ace runs on
// the island, nothing to fill in yet.
func (a *App) starting(c *ui.Context) {
	a.frontDoor(c, "Menyambungkan…", moodBusy, func() {
		doorTitle(c, "Space")
		doorLead(c, "Memuat tugas, rapat, dan catatan divisimu.")
	})
}

// offline is the door when the server could not be reached: the saved
// session stays, and Coba lagi starts again.
func (a *App) offline(c *ui.Context) {
	a.frontDoor(c, "Server belum terjangkau", moodError, func() {
		doorTitle(c, "Tidak ada koneksi")
		doorLead(c, "Space belum bisa menghubungi server. Periksa internet atau Wi-Fi, lalu coba lagi.")
		if a.startErr != "" {
			doorError(c, a.startErr)
		}
		if doorButton(c, "retry", "Coba lagi", true).Disabled(a.inflight > 0).Clicked() {
			a.Start()
		}
	})
}

// loginView is the door's login. The order of focus is the form's:
// email, password, its eye, Masuk, then the two links.
func (a *App) loginView(c *ui.Context) {
	// On the web the sign-in is the server's /masuk page, except the login
	// an account link waits for (an invitation to another account): that
	// flow resumes in the app after it.
	if a.cookieSession() && !a.account.awaitingLogin {
		a.webSignIn(c)
		return
	}
	farewell := a.farewellGen == a.gen && a.gen > 0 && a.loginErr == "" && !a.busy
	line, mood := loginIsland(a.busy, a.loginErr, a.notice, farewell)
	a.frontDoor(c, line, mood, func() {
		if farewell && a.notice == "" {
			doorTitle(c, "Kamu sudah keluar")
			doorLead(c, "Sesi di perangkat ini berakhir. Masuk lagi kapan saja.")
		} else {
			doorTitle(c, "Masuk ke Space")
			doorLead(c, "Pakai email dan kata sandi akunmu.")
		}
		if a.notice != "" {
			doorNote(c, "warn", "", a.notice)
		}
		submit := false
		ui.Field(c, "Email", func() {
			if doorInput(c, ui.TextInput(c.Key("email"), &a.email).Placeholder("nama@email.com").AutoFocus().Disabled(a.busy)).Submitted() {
				submit = true
			}
		})
		ui.Field(c, "Kata sandi", func() {
			if a.passwordField(c, "password", &a.password, a.busy, true).Submitted() {
				submit = true
			}
		})
		doorError(c, a.loginErr)
		if doorButton(c, "login", "Masuk", true).Disabled(a.busy).Clicked() {
			submit = true
		}
		if submit {
			a.login()
		}
		doorLinks(c, "login", func() {
			if doorLink(c, "forgot", "Lupa kata sandi?").Disabled(a.busy).Clicked() {
				a.openRecovery()
			}
			if doorLink(c, "paste", "Buka tautan dari email").Disabled(a.busy).Clicked() {
				a.openAccountLink()
			}
		})
		doorFine(c, "Akun dibuat lewat undangan dari kadiv.")
	})
}

// IslandTheme is Space's theme as the window draws it, for the desktop
// island's "Ikut tema" (UI thread): systemDark is the system's mode.
func (a *App) IslandTheme(systemDark bool) *ui.Theme {
	return paletteTheme(a.DarkAppearance(systemDark), a.chrome.preferences)
}
