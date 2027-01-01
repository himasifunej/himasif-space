package appui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// promoHarness is the shell on Untukku with the AI fake, onboarding off,
// at w×hgt, its list of connections loaded by the shell itself.
func promoHarness(t *testing.T, w, hgt int, conns ...api.AIConnection) (*harness, *aiFake) {
	t.Helper()
	h := redesignHarness(t)
	f := &aiFake{fakeAPI: h.api, conns: conns}
	h.app.api = f
	h.app.onb.off = true
	h.tt.SetSize(w, hgt)
	h.navigateUntukku()
	h.settle()
	return h, f
}

func aiConn(agent, name string) api.AIConnection {
	return api.AIConnection{ID: id.New(), Kind: "oauth", Name: name, Agent: agent, CreatedAt: time.Now().Add(-time.Hour)}
}

// Option A: with no AI, the sidebar's Hubungkan AI opens the dialog on
// any page, on its first step: examples for the member's role and the
// others, the four safety lines, the brief, then the usual steps. Once
// Izinkan made a connection, the entry says AI terhubung · 1 and lists it.
func TestAIPromoSidebarEntry(t *testing.T) {
	h, f := promoHarness(t, 1440, 900)
	if !h.app.integrations.loaded {
		t.Fatal("the shell did not load the connections for the sidebar")
	}
	h.want("Hubungkan AI")
	h.dontWant("AI terhubung")
	h.click("Hubungkan AI")
	h.settle()
	if h.app.router.Path() != PathUntukku {
		t.Fatalf("the entry left Untukku for %s", h.app.router.Path())
	}
	h.want("Minta AI-mu bekerja di Space")
	h.want("Yang bisa dilakukan AI-mu")
	h.want("peranmu")
	h.want("“Ingatkan aku Kamis jam 7 malam setor bukti poster.”")
	for _, s := range aiSafety {
		h.want(s.text)
	}
	h.want("Begitu terhubung, Space mengirim brief singkat sesuai peranmu ke AI-mu, jadi kamu tidak perlu menjelaskan apa itu Space.")
	h.want(aiSettingsNote)
	h.click("Kadiv & 45")
	h.want("“Ping anggota yang belum setor bukti minggu ini.”")
	h.want("bertanya dulu di chat")
	h.want("“Ubah jadwal Pengingat tugas jadi H-2 dan H-1, jam 7 pagi.”")
	h.want("Draf jadwal Pengingat")
	h.want(aiSettingsNote)
	h.dontWant("“Ingatkan aku Kamis jam 7 malam setor bukti poster.”")
	h.click("BPH")
	h.want("“Ringkas kemajuan divisi yang kupantau.”")
	h.dontWant("“Konten Medhum apa yang masih menunggu ACC?”")
	h.click("Mulai hubungkan")
	h.want("Langkah 1 dari 3")
	h.want("AI mana?")
	h.click("Lanjut")
	h.want("Kirim prompt ke Muse")
	h.click("Sudah kukirim")
	f.izinkan(api.AIAgentMuse, "Muse", api.ScopeRemindersRead)
	pollUntil(h, "Muse terhubung")
	h.click("Selesai")
	h.settle()
	h.want("AI terhubung · 1")
	h.click("AI terhubung · 1")
	h.want("sebatas hakmu")
	h.want("Hubungkan AI lain")
	h.want("Kelola, Riwayat, Putuskan")
	h.click("Kelola, Riwayat, Putuskan")
	h.settle()
	if h.app.router.Path() != PathPengaturan || h.app.chrome.settingsTab != "Integrasi" {
		t.Fatalf("Kelola opened %s %q", h.app.router.Path(), h.app.chrome.settingsTab)
	}
}

// #121: the intro also says an AI may read and prepare drafts of the
// reminder schedule, the WhatsApp bot templates and the Kaderisasi birthday
// settings, each change still approved by the member and in Riwayat AI.
func TestAIPromoSettingsNote(t *testing.T) {
	h, _ := promoHarness(t, 1440, 900)
	h.click("Hubungkan AI")
	h.settle()
	h.want(aiSettingsNote)
	for _, s := range []string{"jadwal Pengingat tugas", "template bot WhatsApp", "pengaturan Ulang Tahun Kaderisasi", "persetujuanmu", "Riwayat AI"} {
		if !strings.Contains(aiSettingsNote, s) {
			t.Errorf("aiSettingsNote lacks %q", s)
		}
	}
}

// The count follows a connection made in the AI's own app: another page
// opened after the list grew old asks for it again.
func TestAIPromoCountRefreshes(t *testing.T) {
	h, f := promoHarness(t, 1440, 900, aiConn(api.AIAgentClaude, "Claude"))
	h.want("AI terhubung · 1")
	f.mu.Lock()
	f.conns = append(f.conns, aiConn(api.AIAgentChatGPT, "ChatGPT"), aiConn(api.AIAgentGemini, "Gemini"))
	f.mu.Unlock()
	h.app.navigate(PathPanduan)
	h.tt.Advance(time.Second)
	h.settle()
	h.want("AI terhubung · 1")
	h.tt.Advance(aiPromoRefresh)
	h.app.navigate(PathUntukku)
	h.tt.Advance(400 * time.Millisecond)
	h.settle()
	h.want("AI terhubung · 3")
	// One page left open long enough: the count follows too.
	f.mu.Lock()
	f.conns = f.conns[:1]
	f.mu.Unlock()
	h.tt.Advance(aiPromoIdleRefresh + time.Second)
	h.settle()
	h.settle()
	h.want("AI terhubung · 1")
}

// The realtime "ai" event (#133) refreshes the count at once, on the same
// page and long before aiPromoRefresh: a connection made or ended in the
// AI's own app shows in the sidebar.
func TestAIPromoCountFollowsRealtime(t *testing.T) {
	h, f := promoHarness(t, 1440, 900, aiConn(api.AIAgentClaude, "Claude"))
	h.want("AI terhubung · 1")
	f.mu.Lock()
	f.conns = append(f.conns, aiConn(api.AIAgentChatGPT, "ChatGPT"))
	f.mu.Unlock()
	h.app.aiHeard()
	h.tt.Advance(100 * time.Millisecond)
	h.settle()
	h.want("AI terhubung · 2")
	f.mu.Lock()
	f.conns = f.conns[:0]
	f.mu.Unlock()
	h.app.aiHeard()
	h.tt.Advance(100 * time.Millisecond)
	h.settle()
	h.dontWant("AI terhubung")
	h.want("Hubungkan AI")
}

// The shared admin account cannot connect an AI: no entry, no action.
func TestAIPromoNotForAdmin(t *testing.T) {
	h, _ := promoHarness(t, 1440, 900)
	h.app.user.Kind = api.AccountOrganizationAdmin
	h.tt.Advance(time.Second)
	h.settle()
	h.dontWant("Hubungkan AI")
	for _, it := range h.app.navActions() {
		if it.title == "Hubungkan AI" {
			t.Fatal("Ctrl K offers Hubungkan AI to the admin")
		}
	}
}

// On a phone the row sits on top of Menu; connected, it names the AIs
// and opens Pengaturan → Integrasi.
func TestAIPromoMenuRow(t *testing.T) {
	h, _ := promoHarness(t, 390, 844)
	h.app.navigate(PathLainnya)
	h.tt.Advance(400 * time.Millisecond)
	h.settle()
	h.want("Hubungkan AI")
	h.want("Claude, ChatGPT, Gemini, Muse")
	h.click("Hubungkan AI")
	h.settle()
	h.want("Minta AI-mu bekerja di Space")
	h.click("Nanti saja")
	h.dontWant("Minta AI-mu bekerja di Space")

	h, _ = promoHarness(t, 390, 844, aiConn(api.AIAgentClaude, "Claude"), aiConn(api.AIAgentMuse, "Muse"))
	h.app.navigate(PathLainnya)
	h.tt.Advance(400 * time.Millisecond)
	h.settle()
	h.want("AI terhubung · 2")
	h.want("Claude, Muse · Riwayat, Putuskan")
	h.click("AI terhubung · 2")
	h.settle()
	if h.app.router.Path() != PathPengaturan || h.app.chrome.settingsTab != "Integrasi" {
		t.Fatalf("the row opened %s %q", h.app.router.Path(), h.app.chrome.settingsTab)
	}
}

// Ace greets once per account and device, after a while, only while no
// AI is connected; from the island where there is one, else a toast with
// Lihat. A member with an AI is never greeted.
func TestAIPromoGreetsOnce(t *testing.T) {
	h, _ := promoHarness(t, 1440, 900)
	ace := &fakeAce{speaks: true}
	h.app.Ace = ace
	// Other lines (the island's own news) may come; only the greeting counts.
	greets := func() int {
		n := 0
		for _, s := range ace.said {
			if s == aiGreetLine {
				n++
			}
		}
		return n
	}
	h.tt.Advance(aiGreetAfter / 2)
	h.settle()
	if greets() != 0 {
		t.Fatalf("Ace greeted too soon: %q", ace.said)
	}
	h.tt.Advance(aiGreetAfter)
	h.settle()
	if greets() != 1 {
		t.Fatalf("Ace said %q", ace.said)
	}
	if !h.app.aiGreeted() {
		t.Fatal("the greeting was not remembered")
	}
	h.tt.Advance(aiGreetFor + time.Second)
	h.settle()
	if ace.hushed == 0 {
		t.Fatal("the greeting never ended")
	}
	// Again later, and in a new session on this device: not again.
	h.app.aiPromo = aiPromoState{}
	h.tt.Advance(2 * aiGreetAfter)
	h.settle()
	if greets() != 1 {
		t.Fatalf("Ace greeted twice: %q", ace.said)
	}

	// Not during the tour; once it is closed, yes.
	h, _ = promoHarness(t, 1440, 900)
	ace = &fakeAce{speaks: true}
	h.app.Ace = ace
	h.app.onb.tour.open = true
	h.tt.Advance(2 * aiGreetAfter)
	h.settle()
	if greets() != 0 {
		t.Fatal("Ace greeted over the tour")
	}
	h.app.onb.tour.open = false
	h.tt.Advance(time.Second)
	h.settle()
	if greets() != 1 {
		t.Fatalf("not greeted after the tour: %q", ace.said)
	}

	// The web: no island, a toast whose Lihat opens the intro.
	h, _ = promoHarness(t, 1440, 900)
	h.tt.Advance(aiGreetAfter + time.Second)
	h.settle()
	h.want("AI-mu bisa bekerja di Space")
	h.click("Lihat")
	h.settle()
	h.want("Minta AI-mu bekerja di Space")

	// Connected already: never.
	h, _ = promoHarness(t, 1440, 900, aiConn(api.AIAgentClaude, "Claude"))
	ace = &fakeAce{speaks: true}
	h.app.Ace = ace
	h.tt.Advance(2 * aiGreetAfter)
	h.settle()
	if greets() != 0 || h.app.aiGreeted() {
		t.Fatalf("a member with an AI was greeted: %q", ace.said)
	}
	h.dontWant("AI-mu bisa bekerja di Space")
}

// Ctrl K finds Hubungkan AI by the AIs' names, and it opens the intro.
func TestAIPromoQuicknav(t *testing.T) {
	h, _ := promoHarness(t, 1440, 900)
	index := h.app.navIndex()
	for _, q := range []string{"ai", "claude", "gpt", "gemini", "muse", "hubungkan ai"} {
		got := navMatches(index, q)
		found := false
		for i, it := range got {
			if it.title == "Hubungkan AI" && i < 3 {
				found = true
			}
		}
		if !found {
			titles := []string{}
			for _, it := range got[:min(len(got), 5)] {
				titles = append(titles, it.title)
			}
			t.Errorf("%q does not list Hubungkan AI near the top: %q", q, titles)
		}
	}
	h.tt.Key(ui.Ctrl, ui.KeyK)
	h.tt.Type("gemini")
	h.want("Hubungkan AI")
	h.tt.Key(0, ui.KeyEnter)
	h.settle()
	h.want("Minta AI-mu bekerja di Space")
}

// Pelajari opens the docs site's page on Hubungkan AI (#136) on the
// member's own server, and closes nothing behind it.
func TestAIPromoLearn(t *testing.T) {
	h, _ := promoHarness(t, 1440, 900)
	h.app.ServerURL = "https://spacedev.himasif.id/"
	h.click("Hubungkan AI")
	h.settle()
	h.click("Pelajari Hubungkan AI")
	h.settle()
	got := h.tt.OpenedURLs()
	if len(got) != 1 || got[0] != "https://spacedev.himasif.id/docs/ai" {
		t.Fatalf("Pelajari opened %q", got)
	}
	if h.app.router.Path() == PathPanduan {
		t.Error("Pelajari also went to Panduan")
	}
}

// Onboarding holds the greeting only while it has the member's
// attention: a member who finished it, with a division Space, is greeted.
func TestAIPromoOnboardingBusy(t *testing.T) {
	h, _ := promoHarness(t, 1440, 900)
	o := &h.app.onb
	if h.app.onboardingSpace() == nil {
		t.Fatal("the harness has no division Space")
	}
	o.off, o.loaded, o.user, o.welcome, o.profileOpen = false, true, h.app.user.ID, false, false
	if h.app.aiOnboardingBusy() {
		t.Error("a member past onboarding counts as busy")
	}
	o.welcome = true
	if !h.app.aiOnboardingBusy() {
		t.Error("the welcome does not hold the greeting")
	}
	o.welcome, o.profileOpen = false, true
	if !h.app.aiOnboardingBusy() {
		t.Error("the profile dialog does not hold the greeting")
	}
}
