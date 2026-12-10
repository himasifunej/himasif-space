package appui

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Siapkan divisi (canvas 41d6f8ca44ca #6, option B), guided by Ace: whoever
// is kadiv of a division in the open period has five steps, in any order,
// none of them locking the app: link their own WhatsApp, connect the
// division's bot by QR, map the group, send a test message, and (optional)
// invite members. Done is what the server derives from real state
// (api.DivisionSetup), never a click. Ace points to the next step,
// celebrates each one done and nudges while one is pending, outside quiet
// hours; on the desktop from the island, on the web in the app (the banner
// speaks for Ace). The banner above every page and the checklist on Untukku
// and Beranda are what Ace drives. A kadiv who is demoted loses all of it;
// one promoted later gets it. The org admin sees bot alerts only.

// DivisionSetupAPI is the server's Siapkan divisi.
type DivisionSetupAPI interface {
	DivisionSetup(ctx context.Context, pid, did id.ID) (api.DivisionSetup, error)
	SendWATestMessage(ctx context.Context, cid id.ID, req api.WATestMessageRequest) (api.WATestMessage, error)
	WAAlerts(ctx context.Context, pid id.ID) ([]api.WAAlert, error)
}

func (a *App) setupService() (DivisionSetupAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(DivisionSetupAPI)
	return s, ok
}

const (
	// setupRefresh is how often the setup is asked again while a step is
	// pending (QR scanned on a phone, the group chosen elsewhere);
	// setupRefreshDone once the mandatory steps are done, for alerts.
	setupRefresh     = 30 * time.Second
	setupRefreshDone = 3 * time.Minute
	// setupNudgeEvery is how long Ace waits before reminding again.
	setupNudgeEvery = 4 * time.Hour
	// setupCelebrateFor is how long the banner keeps Ace's cheer.
	setupCelebrateFor = 10 * time.Second
	// adminAlertsRefresh is how often the admin asks for bot alerts.
	adminAlertsRefresh = 2 * time.Minute
)

type setupState struct {
	user, period, division id.ID
	// now is the last frame's time, for what answers bring between frames.
	now          time.Time
	off, loading bool
	err          string
	fetched      time.Time
	data         *api.DivisionSetup
	// done is what was done when last seen, so a step that becomes done
	// is celebrated once; nil until the first answer.
	done map[string]bool
	// pointed: Ace pointed to the next step in this session; nudged is
	// when Ace last spoke unasked.
	pointed bool
	nudged  time.Time
	// line is what Ace says now in the app (the banner), and when; cheer
	// marks a celebration, shown for setupCelebrateFor.
	line   aceLine
	lineAt time.Time
	cheer  bool
	// dismissed hides the banner for this session; the next session (a new
	// sign-in or start of the app) shows it again.
	dismissed      bool
	alertDismissed id.ID
	alertSaid      map[id.ID]bool
	testBusy       bool
	testErr        string
	// waStep opens a step of Bot WhatsApp once its state is ready.
	waStep int
	// again asks once more as soon as the answer under way is in: a QR
	// scanned or a group saved while it was asked would otherwise wait for
	// the next refresh, and the banner would point to a step already done.
	again bool
	// linkOpen is Tautkan WhatsApp-mu open over the page (setup_link.go);
	// linkAsked: its code was asked for.
	linkOpen, linkAsked bool
	// The admin's alerts.
	alerts        []api.WAAlert
	alertsFetched time.Time
	alertsLoading bool
	alertsOff     bool
}

// setupStep is one step of Siapkan divisi.
type setupStep struct {
	key, title, detail, action string
	done, ready, optional      bool
}

// setupSpace is the division Space where the account is kadiv now, in the
// open period: the selected one first. nil for everyone else.
func (a *App) setupSpace() *api.Space {
	if a.isAdmin() || a.screen != screenShell {
		return nil
	}
	p := a.period()
	if p == nil || p.Status == api.PeriodClosed {
		return nil
	}
	kadiv := func(sp *api.Space) bool {
		if sp == nil || sp.Kind != api.SpaceDivision || sp.ReadOnly || sp.PeriodID != p.ID {
			return false
		}
		return slices.ContainsFunc(sp.Roles, func(r api.Access) bool { return slices.Contains(r.Roles, api.RoleKadiv) })
	}
	if sp := a.selectedSpace(); kadiv(sp) {
		return sp
	}
	for i := range a.access.spaces {
		if sp := &a.access.spaces[i]; kadiv(sp) {
			return sp
		}
	}
	return nil
}

func setupDivision(sp *api.Space) id.ID {
	for _, r := range sp.Roles {
		if slices.Contains(r.Roles, api.RoleKadiv) {
			return r.DivisionID
		}
	}
	return id.Nil
}

// ensureSetup keeps the kadiv's setup fresh, and forgets it when the
// account is no longer kadiv there.
func (a *App) ensureSetup(now time.Time) {
	st := &a.setup
	if st.user != a.user.ID {
		*st = setupState{user: a.user.ID}
	}
	st.now = now
	if a.isAdmin() {
		a.ensureAdminAlerts(now)
		return
	}
	sp := a.setupSpace()
	if sp == nil {
		st.data, st.done, st.division, st.err = nil, nil, id.Nil, ""
		return
	}
	did := setupDivision(sp)
	if did != st.division || sp.PeriodID != st.period {
		st.division, st.period = did, sp.PeriodID
		st.data, st.done, st.err, st.off, st.pointed, st.fetched = nil, nil, "", false, false, time.Time{}
	}
	if st.loading || st.off || a.offlineMode() {
		return
	}
	every := setupRefresh
	if st.data != nil && st.data.Mandatory() && st.data.Alert == nil {
		every = setupRefreshDone
	}
	if !st.fetched.IsZero() && now.Sub(st.fetched) < every {
		return
	}
	svc, ok := a.setupService()
	if !ok {
		st.off = true
		return
	}
	gen, uid, pid := a.gen, a.user.ID, sp.PeriodID
	st.loading, st.fetched = true, now
	a.async(func() func() {
		data, err := svc.DivisionSetup(context.Background(), pid, did)
		return func() {
			st := &a.setup
			if gen != a.gen || st.user != uid || st.division != did {
				return
			}
			st.loading = false
			if uiPreferencesMissing(err) {
				st.off = true
				return
			}
			if err != nil {
				st.err = a.failed(err)
				return
			}
			st.err = ""
			a.applySetup(data, st.now)
		}
	})
}

// refreshSetupSoon asks for the setup of division did at the next frame,
// or right after the answer under way.
func (a *App) refreshSetupSoon(did id.ID) {
	st := &a.setup
	if did == id.Nil || st.division != did {
		return
	}
	if st.loading {
		st.again = true
		return
	}
	st.fetched = time.Time{}
}

// applySetup takes an answer: a step that became done since the last one
// is celebrated by Ace (the last such step, and the whole when it is).
func (a *App) applySetup(data api.DivisionSetup, now time.Time) {
	st := &a.setup
	prev := st.done
	cur := map[string]bool{}
	for _, s := range setupStepKeys {
		cur[s] = data.Done(s)
	}
	newAlert := data.Alert != nil && (st.data == nil || st.data.Alert == nil || st.data.Alert.ID != data.Alert.ID)
	st.data, st.done = &data, cur
	if data.OwnWhatsAppLinked && a.onb.loaded {
		a.onb.data.WhatsAppLinked = true
	}
	if newAlert {
		st.dismissed = false
	}
	if prev == nil {
		return
	}
	var just string
	for _, s := range setupStepKeys {
		if cur[s] && !prev[s] {
			just = s
		}
	}
	if just == "" {
		return
	}
	a.setupSay(a.setupCheerLine(just, data), now, true)
}

// setupStepKeys are the steps in the order of Bot WhatsApp's Langkah
// penyiapan (bot, group, test message, then the numbers), so the banner,
// the checklist and that page point to the same next step (demo 1.0.5,
// finding 9).
var setupStepKeys = []string{api.SetupStepBot, api.SetupStepGroup, api.SetupStepTest, api.SetupStepOwnWA, api.SetupStepInvite}

// setupSteps are the five steps as they stand.
func (a *App) setupSteps(d api.DivisionSetup) []setupStep {
	connected := d.BotConnected
	group := d.GroupID != nil
	testDetail := "Satu pesan dari bot ke grup; cek pesannya muncul."
	if d.TestMessageSentAt != nil {
		testDetail = "Terkirim " + timeutil.DateClock(*d.TestMessageSentAt, homeLoc())
		if words, _ := waOutboxStatus(d.TestMessageStatus); words != "" && d.TestMessageStatus != "" {
			testDetail += " · " + words
		}
	}
	groupDetail := "Masukkan nomor bot ke grup WhatsApp divisi, lalu pilih grupnya di Space."
	if group {
		groupDetail = "Grup: " + d.GroupName
	}
	ownDetail := "Pengingat pribadi dan ping sampai ke nomormu."
	if !connected && !d.OwnWhatsAppLinked {
		ownDetail = "Bisa setelah bot divisi terhubung: kodenya dikirim ke chat pribadi bot."
	}
	inviteDetail := "Opsional sekarang · lewat NIM, dari tab Anggota."
	if n := d.Members + d.PendingInvitations; n > 0 {
		inviteDetail = fmt.Sprintf("%d anggota, %d undangan menunggu.", d.Members, d.PendingInvitations)
	}
	return []setupStep{
		{api.SetupStepBot, "Hubungkan bot WhatsApp divisi", "Pindai QR dengan HP nomor bot: nomor khusus divisi atau nomormu sendiri.", "Hubungkan", connected, true, false},
		{api.SetupStepGroup, "Masukkan bot ke grup, lalu pilih grupnya", groupDetail, "Pilih grup", group, connected, false},
		{api.SetupStepTest, "Kirim pesan uji ke grup", testDetail, "Kirim pesan uji", d.TestMessageSentAt != nil, connected && group, false},
		{api.SetupStepOwnWA, "Tautkan WhatsApp-mu", ownDetail, "Tautkan", d.OwnWhatsAppLinked, connected, false},
		{api.SetupStepInvite, "Undang anggota", inviteDetail, "Undang", d.Done(api.SetupStepInvite), true, true},
	}
}

// setupNext is the step Ace points to: the first pending one that can be
// done now, the optional one last; -1 when none.
func setupNext(steps []setupStep) int {
	for _, optional := range []bool{false, true} {
		for i, s := range steps {
			if !s.done && s.ready && s.optional == optional {
				return i
			}
		}
	}
	return -1
}

func setupCount(steps []setupStep) int {
	n := 0
	for _, s := range steps {
		if s.done {
			n++
		}
	}
	return n
}

// setupPointLine is Ace pointing to a step.
func setupPointLine(key, division string) aceLine {
	switch key {
	case api.SetupStepOwnWA:
		return aceLine{"Tinggal satu yang wajib: tautkan WhatsApp-mu, biar pengingatku sampai ke HP-mu juga.", AceFaceWink}
	case api.SetupStepBot:
		return aceLine{"Langkah berikutnya: hubungkan bot " + division + ". Siapkan HP nomor bot, lalu pindai QR.", AceFaceLook}
	case api.SetupStepGroup:
		return aceLine{"Masukkan bot ke grup WhatsApp " + division + ", lalu pilih grupnya di sini.", AceFaceLook}
	case api.SetupStepTest:
		return aceLine{"Kirim pesan uji ke grup, lalu cek pesannya muncul.", AceFaceWink}
	case api.SetupStepInvite:
		return aceLine{"Yang wajib sudah beres! Mau undang anggota sekarang? Boleh nanti juga.", AceFaceHappy}
	}
	return aceLine{"Divisi " + division + " siap. Aku jaga pengingatnya ya!", AceFaceHappy}
}

// setupCheerLine is Ace celebrating a step just done, with what is next.
func (a *App) setupCheerLine(key string, d api.DivisionSetup) aceLine {
	cheer := map[string]string{
		api.SetupStepOwnWA:  "Mantap, WhatsApp-mu tertaut!",
		api.SetupStepBot:    "Yes! Bot " + d.DivisionName + " sudah terhubung.",
		api.SetupStepGroup:  groupLabel(d.GroupName) + " sudah dipilih.",
		api.SetupStepTest:   "Pesan uji meluncur. Cek grupnya ya!",
		api.SetupStepInvite: "Undangan sudah jalan.",
	}[key]
	steps := a.setupSteps(d)
	if d.Mandatory() && key != api.SetupStepInvite {
		return aceLine{cheer + " Divisi " + d.DivisionName + " siap: pengingat sudah bisa jalan.", AceFaceHappy}
	}
	if i := setupNext(steps); i >= 0 {
		return aceLine{cheer + " Berikutnya: " + lowerFirst(steps[i].title) + ".", AceFaceHappy}
	}
	return aceLine{cheer, AceFaceHappy}
}

// groupLabel names a WhatsApp group in a sentence: "Grup X", unless its
// name already starts with "Grup" (demo 1.0.5: "Grup Grup Uji Divisi").
func groupLabel(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Grupnya"
	}
	if f := strings.Fields(name); strings.EqualFold(f[0], "grup") || strings.EqualFold(f[0], "group") {
		return name
	}
	return "Grup " + name
}

// setupAlertLine is Ace telling of a bot that dropped out.
func setupAlertLine(division string) aceLine {
	return aceLine{"Bot " + division + " terputus! Pindai ulang QR-nya biar pengingat jalan lagi.", AceFaceLook}
}

// setupQuiet tells whether Ace keeps quiet now: the island's quiet hours
// on the desktop, 22.00–06.00 on the web.
func (a *App) setupQuiet(now time.Time) bool {
	if a.Ace != nil {
		return a.Ace.Quiet(now)
	}
	return QuietAt(now.In(homeLoc()).Hour(), aceQuietFrom, aceQuietTo)
}

// setupSay has Ace say line: in the app always (the banner), from the
// island too unless the onboarding card or the tour has the island.
func (a *App) setupSay(line aceLine, now time.Time, cheer bool) {
	st := &a.setup
	st.line, st.lineAt, st.cheer = line, now, cheer
	if a.Ace != nil && !a.onb.welcome && !a.onb.tour.open {
		a.Ace.Say(line.text, line.face)
	}
}

// tickSetupAce is Ace's part each frame: point to the next step once a
// session, nudge again after a while, tell of a bot that dropped out;
// never in quiet hours, nor over the onboarding card or the tour.
func (a *App) tickSetupAce(now time.Time) {
	st := &a.setup
	d := st.data
	if d == nil || a.setupSpace() == nil || a.onb.welcome || a.onb.tour.open {
		return
	}
	if d.Alert != nil && !st.alertSaid[d.Alert.ID] && !a.setupQuiet(now) {
		if st.alertSaid == nil {
			st.alertSaid = map[id.ID]bool{}
		}
		st.alertSaid[d.Alert.ID] = true
		a.setupSay(setupAlertLine(d.DivisionName), now, false)
		st.nudged = now
		return
	}
	if d.Mandatory() {
		return
	}
	steps := a.setupSteps(*d)
	next := setupNext(steps)
	if next < 0 {
		return
	}
	switch {
	case !st.pointed:
		if a.setupQuiet(now) {
			return
		}
		st.pointed, st.nudged = true, now
		a.setupSay(setupPointLine(steps[next].key, d.DivisionName), now, false)
	case now.Sub(st.nudged) >= setupNudgeEvery:
		if a.setupQuiet(now) {
			return
		}
		st.nudged = now
		line := setupPointLine(steps[next].key, d.DivisionName)
		line.text = fmt.Sprintf("Psst, Siapkan divisi %s masih %d dari 5. ", d.DivisionName, setupCount(steps)) + line.text
		a.setupSay(line, now, false)
	}
}

// setupLineNow is the line the banner speaks: a fresh cheer, else the
// pointer to the next step.
func (a *App) setupLineNow(now time.Time, steps []setupStep) aceLine {
	st := &a.setup
	if st.cheer && now.Sub(st.lineAt) < setupCelebrateFor {
		return st.line
	}
	d := st.data
	if next := setupNext(steps); next >= 0 {
		return setupPointLine(steps[next].key, d.DivisionName)
	}
	return setupPointLine("", d.DivisionName)
}

// doSetupStep runs a step's action.
func (a *App) doSetupStep(key string) {
	sp := a.setupSpace()
	if sp == nil {
		return
	}
	switch key {
	case api.SetupStepOwnWA:
		a.openSetupLink()
	case api.SetupStepBot:
		a.openBotStep(sp.ID, 1)
	case api.SetupStepGroup:
		a.openBotStep(sp.ID, 2)
	case api.SetupStepTest:
		if d := a.setup.data; d != nil && d.BotConnected && d.GroupID != nil {
			a.sendSetupTest()
		} else {
			a.openBotStep(sp.ID, 3)
		}
	case api.SetupStepInvite:
		a.selectSpace(sp.ID)
		a.chrome.tab = "Anggota"
		a.access.openInvite = true
		a.navigate(PathSpaces)
	}
}

// openBotStep opens Bot WhatsApp of a Space at a setup step.
func (a *App) openBotStep(sid id.ID, step int) {
	a.selectSpace(sid)
	a.chrome.tab = "Bot WhatsApp"
	a.navigate(PathSpaces)
	if a.whatsapp.space == sid && a.whatsapp.user == a.user.ID {
		a.whatsapp.step = step
		return
	}
	a.setup.waStep = step
}

// sendSetupTest has the bot send its test message to the division's
// group; Ace cheers once the server has it.
func (a *App) sendSetupTest() {
	if d := a.setup.data; d != nil && d.ConnectionID != nil && d.GroupID != nil {
		a.sendWATest(*d.ConnectionID, *d.GroupID)
	}
}

// sendWATest sends the test message to a mapped group, from the checklist
// or from Bot WhatsApp alike.
func (a *App) sendWATest(cid, gid id.ID) {
	st := &a.setup
	svc, ok := a.setupService()
	if !ok || st.testBusy || a.offlineMode() {
		return
	}
	gen, uid := a.gen, a.user.ID
	req := api.WATestMessageRequest{GroupID: gid}
	st.testBusy, st.testErr = true, ""
	a.async(func() func() {
		out, err := svc.SendWATestMessage(context.Background(), cid, req)
		return func() {
			st := &a.setup
			if gen != a.gen || st.user != uid {
				return
			}
			st.testBusy = false
			if err != nil {
				st.testErr = "Pesan uji belum terkirim: " + a.failed(err)
				return
			}
			if conn := a.whatsapp.connection; conn != nil && conn.ID == cid {
				for i := range conn.Groups {
					if conn.Groups[i].ID == out.GroupID {
						at := out.SentAt
						conn.Groups[i].TestMessageSentAt = &at
					}
				}
			}
			if d := st.data; d != nil && d.ConnectionID != nil && *d.ConnectionID == cid && d.GroupID != nil && *d.GroupID == out.GroupID {
				next := *d
				at := out.SentAt
				next.TestMessageSentAt, next.TestMessageStatus = &at, out.Status
				next.KadivOnboarded = next.KadivWhatsAppLinked && next.BotConnected
				a.applySetup(next, st.now)
				// Ask again soon for how the message went.
				st.fetched = st.now.Add(-setupRefresh + 5*time.Second)
			} else {
				a.addNotice("Pesan uji dikirim ke " + out.GroupName + ".")
			}
		}
	})
}

// setupBanner is the strip above every page: the kadiv's progress, or a
// bot that dropped out; the admin's bot alerts.
func (a *App) setupBanner(c *ui.Context, phone bool) {
	if a.isAdmin() {
		a.adminAlertBanner(c, phone)
		return
	}
	st := &a.setup
	d := st.data
	if d == nil || a.setupSpace() == nil {
		return
	}
	t := c.Theme()
	now := c.Now()
	if al := d.Alert; al != nil && st.alertDismissed != al.ID {
		setupStrip(c, "setup-alert", spaceMix(t.Danger, t.Surface, .88), spaceMix(t.Danger, t.Surface, .55), phone, func() {
			ui.Icon(c, spaceIcon("alert")).Size(18, 18).TextColor(t.Danger).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "Bot WhatsApp "+d.DivisionName+" terputus").FontSize(13).FontWeight(600).MaxLines(1)
				if !phone {
					muted(c, setupAlertLine(d.DivisionName).text+" Sejak "+timeutil.DateClock(al.RaisedAt, homeLoc())+".").FontSize(12).MaxLines(2)
				}
			})
			if onbPrimary(c, "Pindai ulang QR bot "+d.DivisionName, "Pindai ulang", true).Clicked() {
				a.doSetupStep(api.SetupStepBot)
			}
			if setupClose(c, "Tutup peringatan bot").Clicked() {
				st.alertDismissed = al.ID
			}
		})
		return
	}
	// The step that finishes the mandatory ones is cheered here too
	// before the banner goes (demo 1.0.5, finding 12).
	cheering := st.cheer && now.Sub(st.lineAt) < setupCelebrateFor
	if (d.Mandatory() && !cheering) || st.dismissed {
		return
	}
	steps := a.setupSteps(*d)
	n := setupCount(steps)
	next := setupNext(steps)
	line := a.setupLineNow(now, steps)
	if cheering {
		c.After(setupCelebrateFor - now.Sub(st.lineAt))
	}
	setupStrip(c, "setup-banner", spaceMix(t.Accent, t.Surface, .9), spaceMix(t.Accent, t.Surface, .6), phone, func() {
		aceEyes(c, line.face, .8)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			head := fmt.Sprintf("Siapkan divisi %s: %d dari 5", d.DivisionName, n)
			switch {
			case d.Mandatory():
				head = "Divisi " + d.DivisionName + " siap"
			case phone:
				head = fmt.Sprintf("Siapkan divisi %d/5", n)
			}
			ui.Text(c, head).FontSize(13).FontWeight(600).MaxLines(1)
			muted(c, line.text).FontSize(12).MaxLines(2)
		})
		if next >= 0 && !d.Mandatory() {
			s := steps[next]
			if onbPrimary(c, s.action+": "+s.title, s.action, true).Disabled(s.key == api.SetupStepTest && st.testBusy).Clicked() {
				a.doSetupStep(s.key)
			}
		}
		if !phone && onbLink(c, "Lihat checklist Siapkan divisi", "Lihat checklist").Clicked() {
			a.navigate(PathUntukku)
		}
		if setupClose(c, "Tutup sampai sesi berikutnya").Clicked() {
			st.dismissed = true
		}
	})
}

// setupStrip is a banner's frame.
func setupStrip(c *ui.Context, key string, bg, border ui.Color, phone bool, body func()) {
	row := ui.Row(c.Key(key)).FillWidth().MinWidth(0).Gap(12).AlignItems(ui.Center).Padding(8, 20).Background(bg).BorderWidth(0, 0, 1, 0).BorderColor(border).Transition(onbEnter)
	if phone {
		row.Padding(8, 12).Gap(8)
	}
	row.Children(body)
}

func setupClose(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Tooltip(label).Size(28, 28).Radius(7).Center().Shrink(0).TextColor(t.TextMuted)
	touchTarget(c, b)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.FocusRing(b.FocusVisible()).Children(func() { ui.Icon(c, spaceIcon("close")).Size(14, 14) })
	return b
}

// setupChecklist is the kadiv's one checklist on Untukku and Beranda
// (demo 1.0.5, finding 8: Siapkan divisi, Langkah pertama and Serah terima
// divisi used to be three cards counting differently): the five steps of
// Siapkan divisi with Ace's line, then what is left for the kadiv's own
// account (kadivOwnSteps). Once the mandatory steps are done the first
// part is one line, cheered when it just happened.
func (a *App) setupChecklist(c *ui.Context, phone bool) {
	st := &a.setup
	if a.setupSpace() == nil {
		return
	}
	d := st.data
	now := c.Now()
	cheering := st.cheer && now.Sub(st.lineAt) < setupCelebrateFor
	var steps []setupStep
	if d != nil {
		steps = a.setupSteps(*d)
	}
	showSetup := d != nil && (setupCount(steps) < len(steps) || cheering)
	own := a.kadivOwnSteps()
	if !showSetup && len(own) == 0 {
		return
	}
	t := c.Theme()
	card := ui.Column(c.Key("setup-checklist")).Transition(onbEnter).FillWidth().MinWidth(0).Padding(16, 20).Gap(4).Radius(12).Background(t.Surface).Border(1, t.Border)
	if phone {
		card.Padding(14, 16)
	}
	card.Children(func() {
		if showSetup {
			a.setupChecklistSteps(c, *d, steps, phone, now, cheering)
		}
		if len(own) > 0 {
			a.kadivOwnSection(c, own, phone, showSetup)
		}
	})
}

// setupChecklistSteps is the checklist's Siapkan divisi part.
func (a *App) setupChecklistSteps(c *ui.Context, d api.DivisionSetup, steps []setupStep, phone bool, now time.Time, cheering bool) {
	st := &a.setup
	t := c.Theme()
	n := setupCount(steps)
	if d.Mandatory() {
		if cheering {
			c.After(setupCelebrateFor - now.Sub(st.lineAt))
		}
		ui.Row(c.Key("setup-ready")).FillWidth().MinWidth(0).Gap(12).AlignItems(ui.Center).Transition(onbPop).Children(func() {
			ui.Box(c.Key("burst")).Size(26, 26).Shrink(0).Children(func() {
				onbCheck(c, true, 26)
				if cheering {
					onbBurst(c, st.lineAt, now)
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "Divisi "+d.DivisionName+" siap").FontSize(15).Bold()
				note := "Bot terhubung, grup dipilih, pesan uji terkirim, WhatsApp-mu tertaut. Undang anggota kapan saja."
				if n == len(steps) {
					note = "Bot terhubung, grup dipilih, pesan uji terkirim, WhatsApp-mu tertaut, anggota diundang."
				}
				muted(c, note).FontSize(12)
			})
			if !d.Done(api.SetupStepInvite) && onbSecondary(c, "Undang anggota", "Undang anggota", true).Clicked() {
				a.doSetupStep(api.SetupStepInvite)
			}
		})
		if cheering {
			a.aceSaysInCard(c, st.line)
		}
		return
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, toUpper(spaceKadivTitle(a.setupSpace())+" "+d.DivisionName)).FontSize(11).TextColor(faint(t))
			ui.Text(c, "Siapkan divisi").FontSize(15).Bold()
		})
		ui.Text(c, fmt.Sprintf("%d dari 5", n)).Font(FontMono).FontSize(12).TextColor(t.TextMuted)
	})
	onbProgress(c, "setup-progress", float32(n)/5)
	line := a.setupLineNow(now, steps)
	if a.Ace == nil || st.cheer {
		a.aceSaysInCard(c, line)
	}
	muted(c, "Wajib untuk kadiv, urutan bebas; aplikasi tetap bisa dipakai. Ace mengingatkan yang belum.").FontSize(12)
	next := setupNext(steps)
	for i, s := range steps {
		a.setupRow(c, s, i, i == next, phone)
	}
}

// kadivOwnSteps are the kadiv's own steps still to show after Siapkan
// divisi: notifications on this device, the profile, the handover guide
// and the tour. WhatsApp is Siapkan divisi's own step, so it is not here
// twice. None once hidden or all done.
func (a *App) kadivOwnSteps() []onbStep {
	if !a.onboardingActive() || a.onb.data.Done(api.OnboardChecklistHidden) {
		return nil
	}
	var out []onbStep
	pending := false
	for _, s := range a.onboardingSteps() {
		switch s.key {
		case "wa", api.OnboardTasks:
			continue
		case api.OnboardTour:
			out = append(out, onbStep{api.OnboardHandover, "Baca panduan serah terima", "Catatan dari kadiv lama, role Wakil kadiv (45), dan apa yang disiapkan ulang tiap periode.", "Baca panduan", "book", a.onb.data.Done(api.OnboardHandover)})
		}
		out = append(out, s)
	}
	for _, s := range out {
		pending = pending || !s.done
	}
	if !pending {
		return nil
	}
	return out
}

// kadivOwnSection is the checklist's part for the kadiv's own account.
func (a *App) kadivOwnSection(c *ui.Context, steps []onbStep, phone, below bool) {
	t := c.Theme()
	n, next := 0, -1
	for i, s := range steps {
		if s.done {
			n++
		} else if next < 0 {
			next = i
		}
	}
	head := ui.Row(c.Key("own-head")).FillWidth().AlignItems(ui.Center).Gap(10)
	if below {
		head.Margin(12, 0, 0, 0)
	}
	head.Children(func() {
		ui.Text(c, "Untuk akunmu").FontSize(13).FontWeight(600)
		ui.Text(c, fmt.Sprintf("%d dari %d", n, len(steps))).Font(FontMono).FontSize(12).TextColor(t.TextMuted)
		ui.Box(c).Grow(1)
		if onbLink(c, "Sembunyikan langkah untuk akunmu", "Sembunyikan").Clicked() {
			a.markOnboarding(api.OnboardChecklistHidden)
		}
	})
	for i, s := range steps {
		// The division's steps lead: while they show, none of these is
		// the primary button.
		a.checklistRow(c, s, i == next && !below, phone)
	}
}

func toUpper(s string) string {
	r := []rune(s)
	for i, ch := range r {
		if ch >= 'a' && ch <= 'z' {
			r[i] = ch - 'a' + 'A'
		}
	}
	return string(r)
}

func (a *App) setupRow(c *ui.Context, s setupStep, i int, next, phone bool) {
	t := c.Theme()
	st := &a.setup
	ui.Column(c.Key("setup-"+s.key)).FillWidth().MinWidth(0).Gap(8).Padding(10, 0).BorderWidth(1, 0, 0, 0).BorderColor(spaceMix(t.Border, t.Surface, .45)).Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
			onbCheck(c, s.done, 22)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				title := ui.Text(c, fmt.Sprintf("%d. %s", i+1, s.title)).FontWeight(500)
				if s.done {
					title.TextColor(t.TextMuted)
				}
				muted(c, s.detail).FontSize(12)
			})
			switch {
			case s.done && s.key != api.SetupStepTest:
			case !s.ready:
				muted(c, "Setelah bot terhubung").FontSize(12).Shrink(0)
			default:
				label := s.action
				if s.done {
					label = "Kirim lagi"
				}
				if s.key == api.SetupStepTest && st.testBusy {
					label = "Mengirim…"
				}
				var b ui.Element
				if next {
					b = onbPrimary(c, label+": "+s.title, label, true)
				} else {
					b = onbSecondary(c, label+": "+s.title, label, true)
				}
				if b.Disabled(s.key == api.SetupStepTest && st.testBusy).Clicked() {
					a.doSetupStep(s.key)
				}
			}
		})
		if s.key == api.SetupStepTest && st.testErr != "" {
			ui.Text(c, st.testErr).FontSize(12).TextColor(t.Danger)
		}
		if s.key == api.SetupStepBot && !s.done {
			ui.Column(c).FillWidth().MinWidth(0).Gap(8).Padding(0, 0, 0, 34).Children(func() {
				if phone {
					a.waPhoneQRNote(c)
				}
				waRiskNote(c, phone)
			})
		}
	})
}

// waRiskNote is the honest warning before the QR: what a bot on a personal
// number risks, and how to move to a number of the division's own.
func waRiskNote(c *ui.Context, phone bool) {
	t := c.Theme()
	ui.Column(c.Key("wa-risk")).FillWidth().MinWidth(0).Gap(4).Padding(10, 12).Radius(8).Background(spaceMix(t.Warning, t.Surface, .9)).Border(1, spaceMix(t.Warning, t.Surface, .55)).Children(func() {
		ui.Text(c, "Sebelum memindai: pakai nomor pribadi ada risikonya").FontSize(13).FontWeight(600)
		lines := []string{
			"WhatsApp bisa membatasi atau memblokir nomor yang dipakai bot (bot memakai jalur tidak resmi). Kalau diblokir, chat pribadi di nomor itu ikut terdampak.",
			"Semua pengingat dan balasan bot keluar atas nama nomor ini.",
			"Satu nomor untuk satu divisi. Satu nomor WhatsApp hanya bisa menautkan paling banyak 4 perangkat, jadi jangan pakai nomor yang sama untuk beberapa divisi.",
			"Nanti bisa pindah ke nomor khusus divisi: Bot WhatsApp › Keluarkan akun bot, lalu pindai dengan HP nomor baru. Pemetaan grup dan tautan anggota tetap; nomor baru perlu dimasukkan ke grup.",
		}
		if phone {
			lines = lines[:3]
		}
		for _, l := range lines {
			muted(c, "• "+l).FontSize(12)
		}
	})
}

// waPhoneQRNote explains, on a phone, why the QR wants another screen, and
// sends the link to a laptop.
func (a *App) waPhoneQRNote(c *ui.Context) {
	t := c.Theme()
	link := a.ServerURL + "/#" + PathSpaces
	ui.Column(c.Key("wa-phone-qr")).FillWidth().MinWidth(0).Gap(8).Padding(10, 12).Radius(8).Background(spaceMix(t.Accent, t.Surface, .9)).Border(1, spaceMix(t.Accent, t.Surface, .6)).Children(func() {
		ui.Text(c, "Buka di laptop untuk memindai").FontSize(13).FontWeight(600)
		muted(c, "QR tidak bisa dipindai dari HP yang sama yang menampilkannya. Buka Space di laptop (atau HP lain), masuk dengan akunmu, lalu pindai QR-nya dengan HP nomor bot.").FontSize(12)
		ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
			if onbPrimary(c, "Buka di laptop: salin tautan", "Buka di laptop", false).Clicked() {
				c.WriteClipboard(link)
				c.AddToast(ui.Toast{Title: "Tautan disalin. Buka di laptop, masuk, lalu ikuti Siapkan divisi.", Type: "success", Timeout: 5 * time.Second})
			}
			if onbSecondary(c, "Kirim tautan ke WhatsApp-ku", "Kirim ke WhatsApp", false).Clicked() {
				c.OpenURL("https://wa.me/?text=" + url.QueryEscape("Buka Space di laptop untuk memindai QR bot divisi: "+link))
			}
		})
		muted(c, "Kode tautan tanpa QR (pairing code) sedang direncanakan.").FontSize(12)
	})
}

// ensureAdminAlerts keeps the admin's bot alerts fresh.
func (a *App) ensureAdminAlerts(now time.Time) {
	st := &a.setup
	p := a.period()
	if p == nil || st.alertsLoading || st.alertsOff || a.offlineMode() || a.screen != screenShell {
		return
	}
	if !st.alertsFetched.IsZero() && now.Sub(st.alertsFetched) < adminAlertsRefresh {
		return
	}
	svc, ok := a.setupService()
	if !ok {
		st.alertsOff = true
		return
	}
	gen, uid, pid := a.gen, a.user.ID, p.ID
	st.alertsLoading, st.alertsFetched = true, now
	a.async(func() func() {
		alerts, err := svc.WAAlerts(context.Background(), pid)
		return func() {
			st := &a.setup
			if gen != a.gen || st.user != uid {
				return
			}
			st.alertsLoading = false
			if uiPreferencesMissing(err) {
				st.alertsOff = true
				return
			}
			if err == nil {
				st.alerts = alerts
			}
		}
	})
}

// adminAlertBanner is the admin's strip of bots that dropped out: who must
// scan again, since the admin cannot show a division's QR.
func (a *App) adminAlertBanner(c *ui.Context, phone bool) {
	st := &a.setup
	t := c.Theme()
	now := c.Now()
	for _, al := range st.alerts {
		if al.ResolvedAt != nil || st.alertDismissed == al.ID {
			continue
		}
		if !st.alertSaid[al.ID] && !a.setupQuiet(now) {
			if st.alertSaid == nil {
				st.alertSaid = map[id.ID]bool{}
			}
			st.alertSaid[al.ID] = true
			if a.Ace != nil {
				a.Ace.Say("Bot "+al.DivisionName+" terputus. Minta kadivnya memindai ulang QR di Bot WhatsApp.", AceFaceLook)
			}
		}
		setupStrip(c, "admin-alert-"+al.ID.String(), spaceMix(t.Danger, t.Surface, .88), spaceMix(t.Danger, t.Surface, .55), phone, func() {
			ui.Icon(c, spaceIcon("alert")).Size(18, 18).TextColor(t.Danger).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "Bot WhatsApp "+al.DivisionName+" terputus sejak "+timeutil.DateClock(al.RaisedAt, homeLoc())).FontSize(13).FontWeight(600).MaxLines(1)
				muted(c, "Kadiv "+al.DivisionName+" sudah diberi tahu dan perlu memindai ulang QR di Bot WhatsApp; admin tidak bisa menampilkan QR divisi.").FontSize(12).MaxLines(2)
			})
			if setupClose(c, "Tutup peringatan bot "+al.DivisionName).Clicked() {
				st.alertDismissed = al.ID
			}
		})
		return
	}
}
