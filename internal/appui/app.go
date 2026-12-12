// Package appui is Space's interface, drawn with MyGo's native UI: the
// login, and the shell of pages after it. It holds the app's state and
// views and runs without a window, so tests drive it with ui.Tester.
//
// The view runs on the window's main thread. Network calls run on
// goroutines and hand their results back through the update function given
// to New, as mygo's Window.Update does.
package appui

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/workspaceui"
)

// API is what the interface needs of the server; *client.Client implements
// it. Its errors are those of package client: *client.Error for answers of
// the server, and errors for which client.IsUnreachable holds for no answer.
type API interface {
	Health(ctx context.Context) (api.Health, error)
	Login(ctx context.Context, req api.LoginRequest) (api.LoginResponse, error)
	Logout(ctx context.Context) error
	Me(ctx context.Context) (api.User, error)
	Periods(ctx context.Context) ([]api.Period, error)
	Divisions(ctx context.Context) ([]api.Division, error)
	// SetToken sets the session token later calls send; "" sends none.
	SetToken(token string)
}

// TokenStore keeps the session token between launches. Load returns "" and
// no error when there is none.
type TokenStore interface {
	Load() (string, error)
	Save(token string) error
	Clear() error
}

var _ API = (*client.Client)(nil)

// Timeouts of the calls the app makes, within the client's own.
const (
	logoutTimeout = 5 * time.Second
	// pingEvery is how often the shell checks the connection.
	pingEvery = 30 * time.Second
	// pingMisses failed checks in a row, pingRetry apart, show Offline.
	pingMisses = 2
	pingRetry  = 3 * time.Second
)

// Paths of the shell's pages.
const (
	PathJobdesk       = "/jobdesk"
	PathReminder      = "/reminder"
	PathSpaces        = "/spaces"
	PathMedhum        = "/medhum"
	PathEvaluasi      = "/evaluasi"
	PathArsip         = "/arsip"
	PathPengaturan    = "/pengaturan"
	PathOrganisasi    = "/organisasi"
	PathArchiveAccess = "/arsip/akses"
)

// screen is what the window shows.
type screen int

const (
	screenStarting screen = iota // loading the saved session
	screenLogin
	screenOffline // a saved session the server could not confirm
	screenShell
)

// Connection states, shown at the bottom of the sidebar.
type connState int

const (
	connConnecting connState = iota
	connOnline
	connOffline
)

// App is the app's state. Make it with New, set the exported fields, then
// call Start once the window exists.
type App struct {
	// ServerURL is shown on the login and settings pages.
	ServerURL      string
	PickFile       func(maxBytes int64, done func(SelectedFile, error))
	ExportFile     func(name, mediaType string, data []byte) (string, error)
	Notifications  NotificationSink
	DeviceSettings func(*ui.Context)
	// PickTime opens the platform's own time picker on current ("HH:MM"
	// or empty) and calls done with the time chosen, "HH:MM"; nil where
	// there is none (the desktop), which keeps the typed clock (#122).
	PickTime func(current string, done func(clock string))
	// Ace is this device's Ace for the onboarding; nil on the web.
	Ace AceDevice
	// Web is what only the browser has; nil in the desktop app.
	Web WebPlatform
	// AppUpdates draws the app's own updates in Status layanan: the
	// desktop app's updater; nil on the web, which updates with the page.
	AppUpdates func(*ui.Context)
	// Updater feeds the update card (update_card.go); nil on the web.
	Updater Updater
	// FirstScreen is told once, from the UI thread, when the window has
	// drawn its first screen past "Menyambungkan" and the opening
	// animation (the updater's first check waits for it).
	FirstScreen func()
	// Splash shows the opening animation at launch (splash.go); the
	// desktop app sets it, tests leave it off. The web leaves it off: its
	// page shows the same animation before the WebAssembly runs, and keeps
	// it until ContentShown (one loader, not two).
	Splash         bool
	firstScreenRun bool
	// ContentShown is told once, from the UI thread, when a frame past
	// "Menyambungkan" shows content: the login, or the shell with its
	// period and divisions loaded and no skeleton standing in for a page.
	// The web page's opening gives way to the app then.
	ContentShown    func()
	contentShownRun bool
	// SystemScale is the scale factor of the window's monitor (1.5 for
	// Windows' 150%), for the display scale; nil where unknown (the web).
	SystemScale    func() float64
	SessionChanged func(id.ID)
	// Version is the app's version, shown in the settings.
	Version string
	// WhatsNew, set by the device after Space updated itself, shows once
	// what the new version brought; SeenWhatsNew is told when it is closed.
	WhatsNew     *WhatsNew
	SeenWhatsNew func(version string)
	// ClientName names the app to the server at login: "desktop" or "web".
	ClientName string
	// SignInPage is the server's sign-in page ("/masuk") on the web, whose
	// session is the server's cookie (web_signin.go); "" on the desktop.
	SignInPage string
	// signInSent is the session generation the browser was sent to the
	// sign-in page in; signInNext the route to come back to.
	signInSent int
	signInNext string
	// Notifier is the device's notification layer (notifier.go); nil where
	// the device has none.
	Notifier Notifier
	// PreferencesStore persists appearance on this device, separately from tokens.
	PreferencesStore PreferencesStore
	// NoteDrafts keeps account-scoped recovery copies on this device.
	PendingFiles      PendingFileStore
	NoteDrafts        NoteDraftStore
	preferencesLoaded bool
	chrome            chromeState
	undo              undoState
	realtime          realtimeUIState
	refleksi          refleksiUIState
	harih             harihUIState
	workspace         *workspaceui.State
	access            workspaceAccessState
	tasks             tasksUIState
	// lastCancelReason is the reason chip last used to cancel a task,
	// picked first next time; it lasts the session.
	lastCancelReason string
	reminders        remindersUIState
	notes            notesUIState
	meetings         meetingsState
	agenda           agendaState
	deliveries       deliveriesState
	updates          updateCardState
	// serverVersion is the server's, from the last health check (Tentang).
	serverVersion string
	// aboutOpen are the versions unfolded in Tentang; the newest starts open.
	aboutOpen                 map[string]bool
	kredit                    kreditState
	splash                    splashState
	operations                operationsUIState
	emergency                 emergencyUIState
	sheet                     sheetUIState
	offlineSync               offlineUIState
	notificationSettingsState notificationSettingsState
	pingHistory               pingHistoryState
	pingUI                    pingUIState
	card                      cardState
	untuk                     untukState
	uiPrefs                   uiPreferencesSync
	taskNotification          taskNotificationState
	organization              organizationUIState
	monitorAdmin              monitorAdminUIState
	monitoring                monitoringUIState
	digest                    monitorDigestUIState
	integrations              integrationsUIState
	knowledge                 knowledgeUIState
	proker                    prokerUIState
	harihMode                 harihModeState
	harihNote                 harihNoteState
	archives                  archiveAdminUIState
	account                   accountFlowState
	spaceTabs                 spaceTabsUIState
	loads                     loadCache
	jobdesk                   jobdeskUIState
	home                      homeUIState
	onb                       onboardingState
	setup                     setupState
	guide                     guideState

	api    API
	tokens TokenStore
	update func(func())
	// inflight counts the calls whose results have not been applied yet.
	inflight int
	// gen changes as the session does, so that results of an earlier
	// session are dropped.
	gen int
	// tokenSeq numbers the writes of the token store as they are asked for,
	// on the view's thread; tokenDone, guarded by tokenMu, is the last one
	// done, so that a write asked for earlier never undoes a later one.
	tokenSeq  uint64
	tokenMu   sync.Mutex
	tokenDone uint64

	screen screen
	notice string // shown on the login page, as why the session ended
	// startErr is why a saved session could not be confirmed.
	startErr string

	email, password string
	busy            bool
	loginErr        string
	// farewellGen is the session generation a deliberate Keluar ended in:
	// the login says goodbye until anything else happens.
	farewellGen int
	// sarangDoor and sarangPanel keep the honeycomb drawn (sarang.go).
	sarangDoor, sarangPanel sarangLayer
	// shownPasswords holds the password fields whose eye button shows
	// their text, by key (passwordInput).
	shownPasswords map[string]bool

	user     api.User
	conn     connState
	pinging  bool
	lastPing time.Time // by the view's clock
	// pingFails counts health checks failed in a row: one miss (a slow
	// request, a busy CPU) is checked again before the app shows Offline.
	pingFails int
	// pingSoon asks the next frame for a health check, after a request
	// found the server unreachable.
	pingSoon bool
	// syncedAt is the last time the server answered, shown in the sync pill.
	syncedAt   time.Time
	loggingOut bool

	periods        []api.Period
	periodsLoading bool
	periodsErr     string
	periodID       id.ID

	divisions        []api.Division
	divisionsLoading bool
	divisionsErr     string

	router     *ui.Router
	medhum     medhumState
	connectors connectorUIState
	whatsapp   whatsappUIState
	waContent  waContentUIState
	evaluation sopUIState
	sopMenu    sopMenuState
}

// New returns the app's state. update runs a function on the view's thread
// and redraws, as mygo's Window.Update.
func New(api API, tokens TokenStore, update func(func())) *App {
	return &App{
		ClientName: "desktop",
		api:        api,
		tokens:     tokens,
		update:     update,
		router:     ui.NewRouter(PathUntukku),
		chrome:     chromeState{preferences: DefaultPreferences(), tab: "Beranda", settingsTab: "Akun"},
		workspace:  workspaceui.New(),
	}
}

// async runs work on a goroutine, then the function it returns, if not
// nil, through update.
func (a *App) async(work func() func()) {
	a.inflight++
	go func() {
		apply := work()
		a.update(func() {
			a.inflight--
			if apply != nil {
				apply()
			}
		})
	}()
}

// Start shows the saved session, if there is one the server confirms, or
// the login.
func (a *App) Start() {
	a.loadPreferences()
	a.screen = screenStarting
	a.startErr = ""
	a.conn = connConnecting
	a.gen++
	gen := a.gen
	write := a.tokenWrite()
	cookie := a.cookieSession()
	route := a.router.Path()
	a.async(func() func() {
		if cookie {
			a.startCookieSession()
		} else {
			token, err := a.tokens.Load()
			if err != nil || token == "" {
				return func() {
					if gen == a.gen {
						a.screen = screenLogin
					}
				}
			}
			a.api.SetToken(token)
		}
		user, err := a.api.Me(context.Background())
		if client.IsUnauthenticated(err) {
			a.api.SetToken("")
			write("")
		}
		return func() {
			if gen != a.gen {
				return
			}
			switch {
			case err == nil:
				a.enterShell(user)
			case client.IsUnauthenticated(err) && cookie:
				// No cookie session (or no more): the sign-in page, back
				// to this route after.
				a.signInNext = route
				a.screen = screenLogin
			case client.IsUnauthenticated(err):
				a.notice = "Sesi berakhir. Silakan masuk lagi."
				a.screen = screenLogin
			default:
				// Unreachable, or the server failed: keep the token, to
				// try again.
				a.conn = connOffline
				a.startErr = errorText(err)
				a.screen = screenOffline
			}
		}
	})
}

// login signs in with the email and password typed.
func (a *App) login() {
	if a.busy {
		return
	}
	a.notice = ""
	if a.email == "" || a.password == "" {
		a.loginErr = "Isi email dan kata sandi."
		return
	}
	a.busy, a.loginErr = true, ""
	a.gen++
	gen := a.gen
	req := api.LoginRequest{Email: a.email, Password: a.password, Client: a.ClientName}
	write := a.tokenWrite()
	a.async(func() func() {
		r, err := a.api.Login(context.Background(), req)
		if err == nil {
			a.api.SetToken(r.Token)
			write(r.Token)
		}
		return func() {
			if gen != a.gen {
				return
			}
			a.busy = false
			if err != nil {
				a.loginErr = errorText(err)
				return
			}
			a.password = ""
			a.enterShell(r.User)
		}
	})
}

// enterShell shows the shell of the user's pages, at the page the router
// shows.
func (a *App) enterShell(u api.User) {
	a.hidePasswords()
	a.resetWorkspace()
	a.user = u
	a.screen = screenShell
	if a.SessionChanged != nil {
		a.SessionChanged(u.ID)
	}
	a.conn, a.syncedAt = connOnline, time.Now()
	a.notice, a.startErr, a.loginErr = "", "", ""
	a.lastPing = time.Time{}
	a.periods, a.periodID, a.periodsErr = nil, id.ID{}, ""
	a.divisions, a.divisionsErr = nil, ""
	a.loadPeriods()
	a.loadDivisions()
	a.resumeAccountFlow()
	a.leaveAccountLinkRoute()
}

// failed handles an error of a call of the shell's: a rejected session
// ends it, no answer shows the app offline. It returns the text to show.
func (a *App) failed(err error) string {
	switch {
	case client.IsUnauthenticated(err):
		a.expire()
	case client.IsUnreachable(err):
		// One failed request is not yet "offline": check the server
		// first (QA rc.1 finding 8). The check sets the state.
		if a.conn == connOnline {
			a.pingSoon = true
		} else {
			a.conn = connOffline
		}
	}
	return errorText(err)
}

// expire ends a session the server no longer accepts.
func (a *App) expire() {
	a.toLogin("Sesi berakhir. Silakan masuk lagi.")
	write := a.tokenWrite()
	a.async(func() func() {
		write("")
		return nil
	})
}

// toLogin forgets the session and shows the login with a notice.
func (a *App) toLogin(notice string) {
	if a.SessionChanged != nil {
		a.SessionChanged(id.Nil)
	}
	a.accountSessionEnded()
	a.hidePasswords()
	a.resetWorkspace()
	a.gen++
	a.api.SetToken("")
	a.user = api.User{}
	a.screen = screenLogin
	a.notice = notice
	a.busy, a.loggingOut, a.pinging = false, false, false
	a.periods, a.divisions = nil, nil
	// The next session starts at the first page. A session restored at
	// launch keeps the page the router starts at, as a browser's reload
	// of "#/spaces".
	a.router.Replace(PathUntukku)
}

func (a *App) loadPeriods() {
	a.periodsLoading, a.periodsErr = true, ""
	gen := a.gen
	a.async(func() func() {
		ps, err := a.api.Periods(context.Background())
		return func() {
			if gen != a.gen {
				return
			}
			a.periodsLoading = false
			if err != nil {
				a.periodsErr = a.failed(err)
				return
			}
			a.conn, a.syncedAt = connOnline, time.Now()
			a.periods = ps
			if a.period() == nil {
				a.periodID = defaultPeriod(ps)
			}
			a.loadSpaces()
			a.tasksContextChanged()
		}
	})
}

func (a *App) loadDivisions() {
	a.divisionsLoading, a.divisionsErr = true, ""
	gen := a.gen
	a.async(func() func() {
		ds, err := a.api.Divisions(context.Background())
		return func() {
			if gen != a.gen {
				return
			}
			a.divisionsLoading = false
			if err != nil {
				a.divisionsErr = a.failed(err)
				return
			}
			a.conn, a.syncedAt = connOnline, time.Now()
			a.divisions = ds
		}
	})
}

// ping checks the connection, and loads again what failed for want of it.
func (a *App) ping(now time.Time) {
	if a.pinging {
		return
	}
	a.pinging, a.lastPing = true, now
	if a.conn == connOffline {
		a.conn = connConnecting
	}
	gen := a.gen
	a.async(func() func() {
		h, err := a.api.Health(context.Background())
		return func() {
			if gen != a.gen {
				return
			}
			a.pinging = false
			if err != nil {
				a.pingFails++
				if a.pingFails >= pingMisses || a.conn != connOnline {
					a.conn = connOffline
					return
				}
				// Check again soon, still showing the last good state.
				a.lastPing = now.Add(pingRetry - pingEvery)
				return
			}
			a.pingFails = 0
			a.conn = connOnline
			a.serverVersion = h.Version
			a.syncedAt = now
			if a.periodsErr != "" && !a.periodsLoading {
				a.loadPeriods()
			}
			if a.divisionsErr != "" && !a.divisionsLoading {
				a.loadDivisions()
			}
			if a.access.err != "" && !a.access.loading {
				a.loadSpaces()
			}
		}
	})
}

// logout ends the session on the server, as it can, forgets the token and
// shows the login.
func (a *App) logout() {
	if a.loggingOut {
		return
	}
	a.loggingOut = true
	a.clearAccountFlow()
	gen := a.gen
	write := a.tokenWrite()
	// Deletes still waiting to be undone are sent while the session lasts.
	deletes := a.takePendingDeletes()
	a.async(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), logoutTimeout)
		for _, commit := range deletes {
			_ = commit(ctx)
		}
		err := a.api.Logout(ctx) // best effort: the token is forgotten anyway
		cancel()
		if a.cookieSession() && client.IsUnreachable(err) {
			// The web's cookie can only be ended by the server: stay
			// signed in rather than seem signed out.
			return func() {
				a.loggingOut = false
				a.toastError("Keluar perlu koneksi ke server. Coba lagi saat terhubung.")
			}
		}
		write("")
		return func() {
			if gen == a.gen {
				a.toLogin("")
				a.farewellGen = a.gen
			}
		}
	})
}

// tokenWrite returns a function, for any goroutine, that saves a token in
// the store, or clears it for "", unless a write asked for after this one
// has been done already. Failures are left alone: a token that cannot be
// kept still serves this launch.
func (a *App) tokenWrite() func(token string) {
	a.tokenSeq++
	seq := a.tokenSeq
	return func(token string) {
		a.tokenMu.Lock()
		defer a.tokenMu.Unlock()
		if seq < a.tokenDone {
			return
		}
		a.tokenDone = seq
		if token == "" {
			_ = a.tokens.Clear()
		} else {
			_ = a.tokens.Save(token)
		}
	}
}

// period returns the period chosen, or nil.
func (a *App) period() *api.Period {
	for i := range a.periods {
		if a.periods[i].ID == a.periodID {
			return &a.periods[i]
		}
	}
	return nil
}

// defaultPeriod returns the period the account belongs to — active, being
// prepared, then closed — else the active period, else the one being
// prepared, else the first. During a change of period the new one is
// active before its people are invited; its old people keep opening their
// own period.
func defaultPeriod(ps []api.Period) id.ID {
	for _, status := range []string{api.PeriodActive, api.PeriodPreparing, api.PeriodClosed} {
		for _, p := range ps {
			if p.Member && p.Status == status {
				return p.ID
			}
		}
	}
	for _, status := range []string{api.PeriodActive, api.PeriodPreparing} {
		for _, p := range ps {
			if p.Status == status {
				return p.ID
			}
		}
	}
	if len(ps) > 0 {
		return ps[0].ID
	}
	return id.ID{}
}

// periodLabel returns a period's label with its status, as
// "2025/2026 (aktif)".
func periodLabel(p api.Period) string {
	switch p.Status {
	case api.PeriodActive:
		return p.Label + " (aktif)"
	case api.PeriodClosed:
		return p.Label + " (ditutup)"
	case api.PeriodPreparing:
		return p.Label + " (persiapan)"
	}
	return p.Label
}

// errorText returns what to tell the user of err.
func errorText(err error) string {
	if client.IsUnreachable(err) {
		return "Tidak dapat menghubungi server. Periksa koneksi, lalu coba lagi."
	}
	var e *client.Error
	if errors.As(err, &e) && e.Message != "" {
		return e.Message
	}
	return "Terjadi kesalahan. Coba lagi."
}

// HoldTouchPan, set on the web, keeps the finger pressing an element that
// it drags (a clock face, a resize edge) from scrolling the page instead.
var HoldTouchPan func()

// holdTouchPan keeps a touch on e a drag of e, not a scroll, while e is pressed.
func holdTouchPan(e ui.Element) {
	if HoldTouchPan != nil && e.Pressed() {
		HoldTouchPan()
	}
}
