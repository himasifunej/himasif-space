package appui

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// setupFake is the server's Siapkan divisi: a setup that tests change as
// the kadiv would by scanning, mapping or linking elsewhere.
type setupFake struct {
	*onbFake
	smu    sync.Mutex
	data   api.DivisionSetup
	gets   int
	tests  []api.WATestMessageRequest
	alerts []api.WAAlert
}

func (f *setupFake) DivisionSetup(context.Context, id.ID, id.ID) (api.DivisionSetup, error) {
	f.smu.Lock()
	defer f.smu.Unlock()
	f.gets++
	return f.data, nil
}

func (f *setupFake) SendWATestMessage(_ context.Context, _ id.ID, req api.WATestMessageRequest) (api.WATestMessage, error) {
	f.smu.Lock()
	defer f.smu.Unlock()
	f.tests = append(f.tests, req)
	at := time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)
	f.data.TestMessageSentAt, f.data.TestMessageStatus = &at, "queued"
	return api.WATestMessage{GroupID: req.GroupID, GroupName: f.data.GroupName, SentAt: at, Status: "queued"}, nil
}

func (f *setupFake) WAAlerts(context.Context, id.ID) ([]api.WAAlert, error) {
	f.smu.Lock()
	defer f.smu.Unlock()
	return f.alerts, nil
}

func (f *setupFake) set(change func(*api.DivisionSetup)) {
	f.smu.Lock()
	defer f.smu.Unlock()
	change(&f.data)
}

// setupHarness is a kadiv of Media dan Teknologi who finished the welcome,
// with a bot not yet connected; on a desktop with an island when ace.
func setupHarness(t *testing.T, ace bool) (*harness, *setupFake, *fakeAce) {
	t.Helper()
	h, f := onbHarness(t, api.RoleKadiv, api.OnboardWelcome, api.OnboardTour, api.OnboardChecklistHidden)
	sp := &h.app.access.spaces[0]
	sp.Roles[0].Capabilities = append(sp.Roles[0].Capabilities, api.CapWhatsAppManage, api.CapInvitationsManage)
	sp.Capabilities = append(sp.Capabilities, api.CapWhatsAppManage)
	cid := id.New()
	sf := &setupFake{onbFake: f, data: api.DivisionSetup{DivisionName: "Media dan Teknologi", ConnectionID: &cid, BotStatus: "disconnected"}}
	h.app.api = sf
	var fa *fakeAce
	if ace {
		fa = newFakeAce()
		fa.introduced = true
		h.app.Ace = fa
	}
	h.app.setup = setupState{}
	h.settle()
	h.settle()
	return h, sf, fa
}

func (h *harness) refreshSetup() {
	h.t.Helper()
	h.app.setup.fetched = time.Time{}
	h.tt.Frame()
	h.settle()
	h.settle()
}

func lastSaid(a *fakeAce) string {
	if len(a.said) == 0 {
		return ""
	}
	return a.said[len(a.said)-1]
}

// Ace guides the kadiv: it points to the next step once, celebrates each
// step done (from the server's state, not a click) and nudges again later,
// never in quiet hours; the banner persists until the mandatory steps are
// done, is hidden for a session, and is back in the next.
func TestSetupAceGuidesKadiv(t *testing.T) {
	h, sf, ace := setupHarness(t, true)
	if !strings.Contains(lastSaid(ace), "hubungkan bot Media dan Teknologi") || ace.faces[len(ace.faces)-1] != AceFaceLook {
		t.Fatalf("Ace said %q", ace.said)
	}
	h.want("Siapkan divisi Media dan Teknologi: 0 dari 5")
	h.want("Siapkan divisi") // the checklist on Beranda
	h.want("Sebelum memindai: pakai nomor pribadi ada risikonya")
	h.want("Satu nomor untuk satu divisi. Satu nomor WhatsApp hanya bisa menautkan paling banyak 4 perangkat, jadi jangan pakai nomor yang sama untuk beberapa divisi.")
	h.dontWant("Buka di laptop")
	// Own WhatsApp waits for the bot; the pointer goes to the bot first.
	h.want("Setelah bot terhubung")
	said := len(ace.said)

	// The bot is scanned on a phone: the next answer has it connected.
	sf.set(func(d *api.DivisionSetup) { d.BotConnected, d.BotStatus = true, "connected" })
	h.refreshSetup()
	if len(ace.said) != said+1 || lastSaid(ace) != "Yes! Bot Media dan Teknologi sudah terhubung. Berikutnya: masukkan bot ke grup, lalu pilih grupnya." || ace.faces[len(ace.faces)-1] != AceFaceHappy {
		t.Fatalf("cheer %q", ace.said)
	}
	h.want("Siapkan divisi Media dan Teknologi: 1 dari 5")
	h.want("Yes! Bot Media dan Teknologi sudah terhubung. Berikutnya: masukkan bot ke grup, lalu pilih grupnya.")
	// Asked again with nothing new: no second cheer.
	h.refreshSetup()
	if len(ace.said) != said+1 {
		t.Fatalf("cheered twice: %q", ace.said)
	}

	// Hours later, still pending: Ace nudges, but not in quiet hours.
	ace.quietNow = true
	h.app.setup.nudged = h.app.setup.nudged.Add(-setupNudgeEvery - time.Minute)
	h.tt.Frame()
	if len(ace.said) != said+1 {
		t.Fatalf("nudged in quiet hours: %q", ace.said)
	}
	ace.quietNow = false
	h.tt.Frame()
	if !strings.HasPrefix(lastSaid(ace), "Psst, Siapkan divisi Media dan Teknologi masih 1 dari 5. Masukkan bot ke grup WhatsApp Media dan Teknologi") {
		t.Fatalf("nudge %q", lastSaid(ace))
	}

	// Hidden for the session; the checklist stays.
	h.click("Tutup sampai sesi berikutnya")
	h.tt.Frame()
	h.dontWant("Siapkan divisi Media dan Teknologi: 1 dari 5")
	h.want("KADIV MEDIA DAN TEKNOLOGI")
	// The next session shows it again.
	h.app.setup = setupState{}
	h.settle()
	h.settle()
	h.want("Siapkan divisi Media dan Teknologi: 1 dari 5")

	// Group chosen elsewhere; the test message is sent from the checklist.
	gid := id.New()
	sf.set(func(d *api.DivisionSetup) { d.GroupID, d.GroupName = &gid, "Grup Mediatek 26/27" })
	h.refreshSetup()
	// A group whose name starts with "Grup" is not called "Grup Grup".
	if lastSaid(ace) != "Grup Mediatek 26/27 sudah dipilih. Berikutnya: kirim pesan uji ke grup." {
		t.Fatalf("group cheer %q", lastSaid(ace))
	}
	h.click("Kirim pesan uji: Kirim pesan uji ke grup")
	h.settle()
	if len(sf.tests) != 1 || sf.tests[0].GroupID != gid {
		t.Fatalf("tests %+v", sf.tests)
	}
	if !strings.HasPrefix(lastSaid(ace), "Pesan uji meluncur. Cek grupnya ya!") {
		t.Fatalf("test cheer %q", lastSaid(ace))
	}
	h.want("Siapkan divisi Media dan Teknologi: 3 dari 5")

	// Own WhatsApp linked: the mandatory steps are done; the banner goes,
	// the checklist says the division is ready.
	sf.set(func(d *api.DivisionSetup) {
		d.OwnWhatsAppLinked, d.KadivWhatsAppLinked, d.KadivOnboarded = true, true, true
	})
	h.refreshSetup()
	if !strings.Contains(lastSaid(ace), "Divisi Media dan Teknologi siap") {
		t.Fatalf("done cheer %q", lastSaid(ace))
	}
	h.dontWant("Siapkan divisi Media dan Teknologi: 4 dari 5")
	h.want("Divisi Media dan Teknologi siap")
	h.want("Undang anggota")
}

// The web has no island: the banner and the checklist speak for Ace.
func TestSetupAceOnWebSpeaksInApp(t *testing.T) {
	h, _, _ := setupHarness(t, false)
	h.want("Langkah berikutnya: hubungkan bot Media dan Teknologi. Siapkan HP nomor bot, lalu pindai QR.")
	h.click("Hubungkan: Hubungkan bot WhatsApp divisi")
	h.settle()
	h.tt.Frame()
	if h.app.chrome.tab != "Bot WhatsApp" || h.app.whatsapp.step != 1 {
		t.Fatalf("opened %q step %d", h.app.chrome.tab, h.app.whatsapp.step)
	}
	h.want("Sebelum memindai: pakai nomor pribadi ada risikonya")
	captureNativeUI(t, h, "siapkan-divisi-bot-1440")
}

// Demoted, the kadiv loses the banner and the checklist; promoted, gets them.
func TestSetupAceFollowsRole(t *testing.T) {
	h, sf, _ := setupHarness(t, false)
	h.want("Siapkan divisi Media dan Teknologi: 0 dari 5")
	h.app.access.spaces[0].Roles[0].Roles = []string{api.RoleMember}
	h.tt.Frame()
	h.tt.Frame()
	h.dontWant("Siapkan divisi Media dan Teknologi: 0 dari 5")
	h.dontWant("KADIV MEDIA DAN TEKNOLOGI")
	gets := sf.gets
	h.tt.Advance(setupRefresh + time.Second)
	h.settle()
	if sf.gets != gets {
		t.Fatal("asked for the setup of a division no longer led")
	}
	h.app.access.spaces[0].Roles[0].Roles = []string{api.RoleKadiv}
	h.tt.Frame()
	h.settle()
	h.settle()
	h.want("Siapkan divisi Media dan Teknologi: 0 dari 5")
}

// A bot that dropped out: the banner says so with Pindai ulang, which opens
// the QR step; Ace tells once.
func TestSetupAceBotAlert(t *testing.T) {
	h, sf, ace := setupHarness(t, true)
	sf.set(func(d *api.DivisionSetup) {
		d.BotConnected, d.BotStatus = false, "needs_pairing"
		d.Alert = &api.WAAlert{ID: id.New(), DivisionName: "Media dan Teknologi", Status: "needs_pairing", RaisedAt: time.Date(2026, 12, 9, 7, 5, 0, 0, time.UTC)}
	})
	h.refreshSetup()
	h.tt.Frame()
	h.want("Bot WhatsApp Media dan Teknologi terputus")
	if lastSaid(ace) != "Bot Media dan Teknologi terputus! Pindai ulang QR-nya biar pengingat jalan lagi." {
		t.Fatalf("Ace said %q", ace.said)
	}
	n := len(ace.said)
	h.tt.Frame()
	if len(ace.said) != n {
		t.Fatal("alert said twice")
	}
	h.click("Pindai ulang QR bot Media dan Teknologi")
	h.settle()
	h.tt.Frame()
	if h.app.chrome.tab != "Bot WhatsApp" || h.app.whatsapp.step != 1 {
		t.Fatalf("opened %q step %d", h.app.chrome.tab, h.app.whatsapp.step)
	}
}

// A notification about the bot (related kind whatsapp) opens its QR step.
func TestSetupAlertNotificationOpensQR(t *testing.T) {
	h, _, _ := setupHarness(t, false)
	sp := h.app.access.spaces[0]
	h.app.deliveries.navigation = &deliveryNavigation{delivery: api.Delivery{SourceKind: "whatsapp"}, period: h.app.periodID, spaces: []id.ID{sp.ID}, ready: true}
	h.app.applyNotificationNavigation()
	h.tt.Frame()
	h.tt.Frame()
	if h.app.chrome.tab != "Bot WhatsApp" || h.app.whatsapp.step != 1 {
		t.Fatalf("opened %q step %d", h.app.chrome.tab, h.app.whatsapp.step)
	}
}

// On a phone, the QR step says it cannot be scanned from the same phone and
// sends the link to a laptop; pairing codes are only announced.
func TestSetupPhoneQRExplains(t *testing.T) {
	h := waHarness(t, 390, 844, "pairing", false, nil)
	h.app.whatsapp.step = 1
	h.tt.Frame()
	h.want("Buka di laptop untuk memindai")
	h.want("QR tidak bisa dipindai dari HP yang sama yang menampilkannya. Buka Space di laptop (atau HP lain), masuk dengan akunmu, lalu pindai QR-nya dengan HP nomor bot.")
	h.want("Kode tautan tanpa QR (pairing code) sedang direncanakan.")
	h.want("Sebelum memindai: pakai nomor pribadi ada risikonya")
	h.click("Buka di laptop: salin tautan")
	h.tt.Frame()
	h.want("Tautan disalin. Buka di laptop, masuk, lalu ikuti Siapkan divisi.")
	captureNativeUI(t, h, "siapkan-divisi-qr-390")
	// On a laptop the QR is simply shown, with the warning.
	h = waHarness(t, 1440, 900, "pairing", false, nil)
	h.app.whatsapp.step = 1
	h.tt.Frame()
	h.dontWant("Buka di laptop untuk memindai")
	h.want("Sebelum memindai: pakai nomor pribadi ada risikonya")
}

// The banner and checklist on a phone and on a laptop, for the captures.
func TestSetupScreens(t *testing.T) {
	h, sf, _ := setupHarness(t, false)
	sf.set(func(d *api.DivisionSetup) { d.BotConnected, d.BotStatus = true, "connected" })
	h.refreshSetup()
	h.tt.SetSize(1440, 900)
	h.navigateUntukku()
	h.want("KADIV MEDIA DAN TEKNOLOGI")
	captureNativeUI(t, h, "siapkan-divisi-untukku-1440")
	h.tt.SetSize(390, 844)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.want("Siapkan divisi 1/5")
	captureNativeUI(t, h, "siapkan-divisi-untukku-390")
}

func (h *harness) navigateUntukku() {
	h.t.Helper()
	h.app.navigate(PathUntukku)
	h.tt.Advance(400 * time.Millisecond)
	h.settle()
}

// The anggota's short way (option A): profile, WhatsApp as a real step,
// the tour; while the division's bot is not ready, a line says so.
func TestAceOnboardingAnggotaShortWay(t *testing.T) {
	h, f, ace := aceHarness(t, api.RoleMember)
	h.want("1 DARI 4 · PROFIL")
	h.click("Simpan dan lanjut")
	h.tt.Frame()
	// On the desktop the short way has Ace's island step too.
	h.want("2 DARI 4 · AKTIFKAN ACE")
	h.click("Lanjut")
	h.tt.Frame()
	h.want("3 DARI 4 · WHATSAPP")
	h.want("Tautkan WhatsApp-mu")
	h.want("Pengingat tenggat, ping dari kadiv, dan undangan rapat dikirim bot Media dan Teknologi ke WhatsApp-mu. Kamu menautkan lewat chat pribadi ke bot, bukan di grup; nomormu tidak terlihat oleh anggota lain.")
	if lastSaid(ace) != aceLines[aceStepWA].text {
		t.Fatalf("Ace said %q", ace.said)
	}
	h.app.whatsapp.linkStatus = &api.WALinkStatus{BotReady: false}
	h.tt.Frame()
	h.want("Bot divisimu belum siap")
	captureNativeUI(t, h, "anggota-whatsapp-1440")
	// Linked from the phone meanwhile: the step says so.
	f.mu.Lock()
	f.data.WhatsAppLinked = true
	f.mu.Unlock()
	h.app.onb.data.WhatsAppLinked = true
	h.tt.Frame()
	h.want("WhatsApp-mu sudah tertaut.")
	h.click("Lanjut")
	h.tt.Frame()
	h.want("4 DARI 4 · TUR")
	h.want("Notifikasi di perangkat ini")
	h.want("WhatsApp tertaut")
	h.click("Mulai tur · 1 menit")
	h.settle()
	h.want("TUR UNTUK ANGGOTA")
	if !f.marked(api.OnboardWelcome) || !ace.introduced {
		t.Fatal("welcome not finished")
	}
}

// The admin cannot show a division's QR: the banner says who must scan.
func TestSetupAdminAlertBanner(t *testing.T) {
	h, f := onbHarness(t, api.RoleMember, api.OnboardWelcome, api.OnboardTour, api.OnboardChecklistHidden)
	sf := &setupFake{onbFake: f, alerts: []api.WAAlert{{ID: id.New(), DivisionName: "Humas", Status: "needs_pairing", RaisedAt: time.Date(2026, 12, 9, 7, 5, 0, 0, time.UTC)}}}
	h.app.api = sf
	h.app.user.Kind = api.AccountOrganizationAdmin
	h.app.setup = setupState{}
	h.tt.Frame()
	h.settle()
	h.settle()
	h.want("Bot WhatsApp Humas terputus sejak Rab, 9 Des · 14.05")
	h.want("Kadiv Humas sudah diberi tahu dan perlu memindai ulang QR di Bot WhatsApp; admin tidak bisa menampilkan QR divisi.")
	h.click("Tutup peringatan bot Humas")
	h.tt.Frame()
	h.dontWant("Bot WhatsApp Humas terputus sejak Rab, 9 Des · 14.05")
}

// setupMembersFake adds the Anggota tab to setupFake: the kadiv's access
// with invitations.manage, no members yet.
type setupMembersFake struct {
	*setupFake
	WorkspaceAPI
	spaces []api.Space
}

func (f *setupMembersFake) Spaces(context.Context, id.ID) ([]api.Space, error) {
	return f.spaces, nil
}
func (f *setupMembersFake) DivisionAccess(context.Context, id.ID, id.ID) (api.Access, error) {
	return api.Access{Roles: []string{api.RoleKadiv}, Capabilities: []string{api.CapMembersRead, api.CapInvitationsManage, api.CapWhatsAppManage}}, nil
}
func (f *setupMembersFake) Members(context.Context, id.ID, id.ID) ([]api.Member, error) {
	return []api.Member{}, nil
}
func (f *setupMembersFake) Roles(context.Context, id.ID, id.ID) ([]api.CustomRole, error) {
	return []api.CustomRole{}, nil
}
func (f *setupMembersFake) Invitations(context.Context, id.ID, id.ID) ([]api.Invitation, error) {
	return []api.Invitation{}, nil
}

// Siapkan divisi's Undang step lands on the Anggota tab with its invite
// form open: the form of 1.0.4 that picks the role (Anggota or Kadiv for
// the admin, Anggota for a kadiv).
func TestSetupInviteStepOpensInviteForm(t *testing.T) {
	h, sf, _ := setupHarness(t, false)
	sp := &h.app.access.spaces[0]
	sp.Roles[0].Capabilities = append(sp.Roles[0].Capabilities, api.CapMembersRead)
	sp.Capabilities = append(sp.Capabilities, api.CapMembersRead, api.CapInvitationsManage)
	h.app.api = &setupMembersFake{setupFake: sf, spaces: slices.Clone(h.app.access.spaces)}
	h.app.doSetupStep(api.SetupStepInvite)
	for range 3 {
		h.tt.Frame()
		h.settle()
	}
	if h.app.chrome.tab != "Anggota" || !h.app.access.members.inviteOpen || h.app.access.openInvite {
		t.Fatalf("tab %q, invite form open %v, pending %v; texts %q", h.app.chrome.tab, h.app.access.members.inviteOpen, h.app.access.openInvite, h.tt.Texts())
	}
	h.want("Kirim undangan")
	h.want(privacyInviteText)
	if _, ok := h.tt.Find("NIM atau email"); !ok {
		t.Fatalf("no invite input; texts %q", h.tt.Texts())
	}
	// Leaving the Space drops a request not yet served.
	h.app.access.openInvite = true
	h.app.selectSpace(id.Nil)
	if h.app.access.openInvite {
		t.Fatal("openInvite kept after leaving the Space")
	}
}

// The kadiv's flow from the onboarding demo (1.0.5, findings 8, 9, 11, 12):
// one checklist on Beranda, Tautkan opens the link itself over the page,
// and linking the last mandatory step ticks it everywhere at once and is
// cheered in the banner and the checklist before they settle.
func TestSetupKadivOneChecklistLinkAndCheer(t *testing.T) {
	h, sf, _ := setupHarness(t, false)
	// Their own steps show again in the same card.
	sf.mu.Lock()
	delete(sf.onbFake.data.Marks, api.OnboardChecklistHidden)
	sf.mu.Unlock()
	delete(h.app.onb.data.Marks, api.OnboardChecklistHidden)
	gid := id.New()
	at := time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)
	sf.set(func(d *api.DivisionSetup) {
		d.BotConnected, d.BotStatus = true, "connected"
		d.GroupID, d.GroupName = &gid, "Grup Uji Divisi"
		d.TestMessageSentAt = &at
	})
	h.refreshSetup()
	h.want("KADIV MEDIA DAN TEKNOLOGI")
	h.want("Untuk akunmu")
	h.want("Baca panduan serah terima")
	h.dontWant("Langkah pertama")
	h.dontWant("Serah terima divisi")
	h.want("Grup: Grup Uji Divisi")
	// Bot, group and test done: once the cheer is over, banner and
	// checklist point to the link.
	h.tt.Advance(setupCelebrateFor + time.Second)
	h.tt.Frame()
	h.want("Tinggal satu yang wajib: tautkan WhatsApp-mu, biar pengingatku sampai ke HP-mu juga.")
	tab := h.app.chrome.tab
	// A link status read before the bot connected (bot not ready) is
	// asked again, or no code would be made (seen on the local instance).
	h.app.ensureWhatsApp()
	h.app.whatsapp.linkStatus = &api.WALinkStatus{BotReady: false}
	h.app.whatsapp.linkStatusFor = h.app.whatsapp.division
	h.click("Tautkan: Tautkan WhatsApp-mu")
	if h.app.whatsapp.linkStatus != nil && !h.app.whatsapp.linkStatus.BotReady {
		t.Fatal("stale link status kept when Tautkan opened")
	}
	h.tt.Frame()
	if !h.app.setup.linkOpen || h.app.chrome.tab != tab {
		t.Fatalf("link open %v, tab %q (was %q)", h.app.setup.linkOpen, h.app.chrome.tab, tab)
	}
	h.want("Pengingat pribadi dan ping sampai ke WhatsApp-mu lewat bot Media dan Teknologi. Ketuk Buka WhatsApp dan kirim kodenya ke chat pribadi bot; status di sini berubah sendiri.")

	// The bot got the code: the server says linked.
	sf.set(func(d *api.DivisionSetup) {
		d.OwnWhatsAppLinked, d.KadivWhatsAppLinked, d.KadivOnboarded = true, true, true
	})
	h.app.whatsapp.linkStatus = &api.WALinkStatus{Linked: true, BotReady: true, Phone: "62812••••90"}
	h.app.whatsapp.linkStatusFor = h.app.whatsapp.division
	h.refreshSetup()
	if !h.app.onb.data.WhatsAppLinked {
		t.Fatal("Tautkan WhatsApp not ticked until the next refresh")
	}
	cheer := "Mantap, WhatsApp-mu tertaut! Divisi Media dan Teknologi siap: pengingat sudah bisa jalan."
	h.want(cheer)
	h.want("Divisi Media dan Teknologi siap")
	h.click("Selesai")
	h.tt.Frame()
	if h.app.setup.linkOpen {
		t.Fatal("link still open")
	}
	h.want(cheer)
	// After the cheer the banner goes; the checklist keeps one line.
	h.tt.Advance(setupCelebrateFor + time.Second)
	h.tt.Frame()
	h.dontWant(cheer)
	h.want("Divisi Media dan Teknologi siap")
}

func TestGroupLabel(t *testing.T) {
	for in, want := range map[string]string{"Grup Uji Divisi": "Grup Uji Divisi", "grup mediatek": "grup mediatek", "Mediatek 26/27": "Grup Mediatek 26/27", "Group A": "Group A", "": "Grupnya", "Grupie": "Grup Grupie"} {
		if got := groupLabel(in); got != want {
			t.Errorf("groupLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
