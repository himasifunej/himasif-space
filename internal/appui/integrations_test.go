package appui

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// aiFake is the fake server with the AI connections of Integrasi.
type aiFake struct {
	*fakeAPI
	mu    sync.Mutex
	conns []api.AIConnection
	made  []api.AITokenRequest
}

func (f *aiFake) AIConnections(context.Context) ([]api.AIConnection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]api.AIConnection(nil), f.conns...), nil
}

func (f *aiFake) CreateAIToken(_ context.Context, req api.AITokenRequest) (api.AITokenCreated, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.made = append(f.made, req)
	tok := "spc_pat_7Hq2kV9xR4mN8bT1wZ6cJ3pL5sD0fG2a"
	conn := api.AIConnection{ID: id.New(), Kind: "token", Name: req.Name, Scopes: req.Scopes, Agent: req.Agent, TokenHint: tok[len(tok)-4:], CreatedAt: time.Now()}
	f.conns = append([]api.AIConnection{conn}, f.conns...)
	return api.AITokenCreated{Token: tok, Connection: conn}, nil
}

func (f *aiFake) RevokeAIConnection(_ context.Context, cid id.ID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, c := range f.conns {
		if c.ID == cid {
			f.conns = append(f.conns[:i], f.conns[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("not found")
}

// use marks the newest connection as used at, or refused for scope.
func (f *aiFake) use(at time.Time, refusedScope string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := &f.conns[0]
	c.LastUsedAt = &at
	if refusedScope != "" {
		c.LastRefusedAt, c.LastRefusal, c.LastRefusalDetail = &at, "scope_missing", refusedScope
	}
}

func integrationsHarness(t *testing.T, w, hgt int) (*harness, *aiFake) {
	t.Helper()
	h := redesignHarness(t)
	f := &aiFake{fakeAPI: h.api}
	h.app.api = f
	h.tt.SetSize(w, hgt)
	h.app.chrome.settingsDetail = true
	h.openSettings("Integrasi")
	h.settle()
	return h, f
}

// izinkan adds the connection Izinkan (OAuth) makes when the member
// allows an AI on Space's page.
func (f *aiFake) izinkan(agent, name string, scopes ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	conn := api.AIConnection{ID: id.New(), Kind: "oauth", Name: name, Agent: agent, Scopes: scopes, CreatedAt: time.Now()}
	f.conns = append([]api.AIConnection{conn}, f.conns...)
}

// Hubungkan AI, the Izinkan way (#123): pick Muse, copy its OAuth prompt
// (no key, no User-Agent), and the dialog says Terhubung by itself once
// the member pressed Izinkan, watching for the new connection. At a
// desktop, a tablet and a phone.
func TestIntegrationsIzinkanFlow(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {768, 1024}, {390, 844}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			h, f := integrationsHarness(t, size[0], size[1])
			// An AI connected before is not the one this dialog waits for.
			f.conns = []api.AIConnection{{ID: id.New(), Kind: "token", Name: "Gemini lama", Agent: api.AIAgentGemini, TokenHint: "Ab12", CreatedAt: time.Now().Add(-time.Hour)}}
			h.app.integrations.loaded = false
			h.tt.Frame()
			h.settle()
			h.dontWant("Sambungkan AI-mu")
			h.dontWant("Buat token")
			h.click("Hubungkan AI baru")
			h.want("Langkah 1 dari 3")
			h.want("AI mana?")
			for _, ai := range []string{"Muse", "Claude", "ChatGPT", "Gemini", "Lainnya"} {
				h.want(ai)
			}
			h.want("Lewat Izinkan, tanpa key")
			h.click("Lanjut")
			h.want("Langkah 2 dari 3")
			h.want("Kirim prompt ke Muse")
			h.want("Salin prompt")
			for _, gone := range []string{"User-Agent", "1010", "Cloudflare", "spc_pat_"} {
				if strings.Contains(strings.Join(h.tt.Texts(), " "), gone) {
					t.Fatalf("the prompt says %q", gone)
				}
			}
			h.clickScrolled("Salin prompt")
			h.want("Tersalin")
			if len(f.made) != 0 {
				t.Fatal("Izinkan made a key")
			}
			h.click("Sudah kukirim")
			h.want("Langkah 3 dari 3")
			h.want("Tekan Izinkan di Space")
			h.want("Menunggu Izinkan…")
			// Two minutes without Izinkan: the help, with the way out to a key.
			h.tt.Advance(aiHelpAfter + time.Second)
			h.settle()
			h.want("Belum tersambung setelah 2 menit")
			h.want("AI-ku tidak mendukung Izinkan: pakai API key")
			// The member presses Izinkan: the next poll finds it.
			f.izinkan(api.AIAgentMuse, "Muse", api.ScopeRemindersRead, api.ScopeRemindersWrite)
			pollUntil(h, "Muse terhubung")
			h.want("Muse terhubung")
			h.want("Terhubung")
			h.want("Izin: baca Pengingat, ubah Pengingat")
			h.want("Diizinkan; menunggu permintaan pertamanya")
			h.click("Selesai")
			h.dontWant("Langkah 3 dari 3")
			h.want("2 koneksi")
		})
	}
}

// Izinkan is watched from the send step on: allowing the AI before
// pressing Sudah kukirim still ends at Terhubung.
func TestIntegrationsIzinkanWhileSending(t *testing.T) {
	h, f := integrationsHarness(t, 1440, 900)
	h.click("Hubungkan AI baru")
	h.click("Claude")
	h.click("Lanjut")
	h.want("Tambahkan Space di Claude")
	h.want("https://api.contoh.test/mcp")
	h.want("Tekan Hubungkan. Claude membuka halaman Izinkan Space")
	h.settle()
	f.izinkan(api.AIAgentClaude, "Claude", api.ScopeRemindersRead)
	pollUntil(h, "Claude terhubung")
	h.want("Claude terhubung")
	h.want("Langkah 3 dari 3")
}

// Hubungkan AI, the API key way: Lainnya, or "AI-ku tidak mendukung
// Izinkan". The scopes, then the prompt first, then the key, once, then
// waiting for its first request.
func TestIntegrationsKeyFlow(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			h, f := integrationsHarness(t, size[0], size[1])
			h.click("Hubungkan AI baru")
			h.click("Lainnya")
			h.want("Lewat API key")
			h.want("Langkah 1 dari 5")
			h.click("Lanjut")
			h.want("Langkah 2 dari 5")
			h.want("Izin untuk AI-mu")
			h.want("Boleh apa saja")
			h.want("AI-ku mendukung Izinkan (OAuth): tanpa key")
			h.click("Lanjut: prompt")
			h.want("Langkah 3 dari 5")
			h.want("Kirim prompt ke AI-mu dulu")
			if len(f.made) != 0 {
				t.Fatal("the key was made before the prompt went")
			}
			prompt := h.app.aiPrompt(api.AIAgentOther, "AI lain", true)
			if !strings.Contains(prompt, "halaman connect") || !strings.Contains(prompt, "Jangan minta key lewat chat") || strings.Contains(prompt, "User-Agent") {
				t.Fatalf("key prompt %q", prompt)
			}
			h.clickScrolled("Salin prompt")
			h.click("Sudah kukirim")
			h.settle()
			if len(f.made) != 1 || f.made[0].Agent != api.AIAgentOther || f.made[0].Name != "AI lain" || f.made[0].Days != 90 {
				t.Fatalf("made %+v", f.made)
			}
			h.want("Langkah 4 dari 5")
			h.want("spc_pat_7Hq2kV9xR4mN8bT1wZ6cJ3pL5sD0fG2a")
			h.want("Hanya tampil sekali")
			h.click("Salin key")
			h.want("Tersalin")
			h.click("Sudah kutempel di pengaturan server MCP AI-mu")
			h.click("Lanjut")
			h.settle()
			h.want("Langkah 5 dari 5")
			h.want("Menunggu AI-mu")
			h.tt.Advance(aiHelpAfter + time.Second)
			h.settle()
			h.want("Belum ada yang sampai ke Space setelah 2 menit")
			h.dontWant("1010")
			h.settle()
			f.use(h.tt.Now(), "")
			h.click("Cek lagi")
			h.settle()
			h.want("AI lain terhubung")
			h.click("Selesai")
			h.dontWant("spc_pat_7Hq2")
			h.want("…fG2a")
		})
	}
}

// Muse without Izinkan takes the link to the key way, with a prompt for
// its connect page.
func TestIntegrationsMuseKeyLink(t *testing.T) {
	h, f := integrationsHarness(t, 390, 844)
	h.click("Hubungkan AI baru")
	h.click("Lanjut")
	h.clickScrolled("AI-ku tidak mendukung Izinkan: pakai API key")
	h.want("Izin untuk Muse")
	h.click("Lanjut: prompt")
	h.want("Kirim prompt ke Muse dulu")
	h.click("Sudah kukirim")
	h.settle()
	if len(f.made) != 1 || f.made[0].Agent != api.AIAgentMuse || f.made[0].Name != "Muse" {
		t.Fatalf("made %+v", f.made)
	}
	h.want("Key untuk Muse")
	h.want("Salin, lalu tempel di halaman connect Muse (jalur API key / Bearer).")
}

// A refusal shows in the list with its fix, and Putuskan asks first.
func TestIntegrationsRefusalAndRevoke(t *testing.T) {
	h, f := integrationsHarness(t, 1440, 900)
	now := h.tt.Now()
	f.conns = []api.AIConnection{{ID: id.New(), Name: "ChatGPT", Agent: api.AIAgentChatGPT, TokenHint: "Qm4x", Scopes: []string{api.ScopeRemindersRead}}}
	f.use(now.Add(-time.Hour), api.ScopeTasksRead)
	h.app.integrations.loaded = false
	h.tt.Frame()
	h.settle()
	h.want("Ditolak")
	h.want("izin kurang (baca tugasku)")
	h.want("ChatGPT tidak diberi izin baca tugasku")
	h.click("Putuskan")
	h.want("Putuskan ChatGPT?")
	h.want("Pengingat yang sudah dibuat tetap ada")
	// The row's Putuskan is found first; the dialog's sits right of Batal.
	r, ok := h.tt.Find("Batal")
	if !ok {
		t.Fatalf("no Batal: %q", h.tt.Texts())
	}
	h.tt.ClickAt(r.X+r.W+8+30, r.Y+r.H/2)
	h.settle()
	if len(f.conns) != 0 {
		t.Fatalf("not revoked: %+v", f.conns)
	}
	h.want("ChatGPT sudah diputus")
	h.want("Belum ada AI yang terhubung")
}

func TestAIStatusLines(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	used := now.Add(-5 * time.Minute)
	c := api.AIConnection{Name: "Muse"}
	if s, line, _ := aiStatus(c, now); s != "wait" || !strings.Contains(line, "Belum ada permintaan") {
		t.Fatalf("new: %s %s", s, line)
	}
	c.LastUsedAt = &used
	if s, line, _ := aiStatus(c, now); s != "ok" || line != "Muse terakhir memakai 5 menit lalu" {
		t.Fatalf("used: %s %s", s, line)
	}
	// Refused at the same request that marked it used: refused.
	c.LastRefusedAt, c.LastRefusal, c.LastRefusalDetail = &used, "scope_missing", api.ScopeRemindersWrite
	if s, line, fix := aiStatus(c, now); s != "bad" || !strings.Contains(line, "izin kurang (ubah Pengingat)") || !strings.Contains(fix, "Hubungkan lagi") {
		t.Fatalf("refused: %s %s %s", s, line, fix)
	}
	// Used well after the refusal: fine again.
	later := now.Add(-time.Minute)
	c.LastUsedAt = &later
	c.LastRefusedAt = ptrTime(now.Add(-10 * time.Minute))
	if s, _, _ := aiStatus(c, now); s != "ok" {
		t.Fatalf("used after refusal: %s", s)
	}
}

func TestAIPromptHoldsNoToken(t *testing.T) {
	a := &App{ServerURL: "https://spacedev.himasif.id"}
	for _, ag := range api.AIAgents {
		for _, key := range []bool{false, true} {
			p := a.aiPrompt(ag, aiAgentOf(ag).label, key)
			if strings.Contains(p, "spc_pat_") || strings.Contains(p, "User-Agent") || strings.Contains(p, "1010") {
				t.Fatalf("%s prompt (key %v) %q", ag, key, p)
			}
		}
	}
	// Muse's is the OAuth prompt of note d9b96e2067b6 §10b, without tests.
	p := a.aiPrompt(api.AIAgentMuse, "Muse", false)
	for _, want := range []string{"Halo Muse", "https://spacedev.himasif.id/mcp", "Dynamic Client Registration", "PKCE (S256)", "\"resource\" = https://spacedev.himasif.id/mcp", "tautan Izinkan", "https://spacedev.himasif.id/developers"} {
		if !strings.Contains(p, want) {
			t.Fatalf("muse prompt lacks %q: %q", want, p)
		}
	}
	if strings.Contains(p, "buat_pengingat") || strings.Contains(p, "siapkan_tugas") {
		t.Fatalf("muse prompt has test steps: %q", p)
	}
}

// aiFitFake also says which scopes fit the member (#119).
type aiFitFake struct {
	*aiFake
	fit []api.AIScopeFit
}

func (f *aiFitFake) AIScopeFit(context.Context) ([]api.AIScopeFit, error) { return f.fit, nil }

func fitFor(notFit map[string]string) []api.AIScopeFit {
	out := []api.AIScopeFit{}
	for _, sc := range api.AIScopesOrdered() {
		out = append(out, api.AIScopeFit{Scope: sc, Label: api.AIScopeText(sc), Applies: notFit[sc] == "", Reason: notFit[sc]})
	}
	return out
}

// The key way ticks everything that fits the member's roles, shows what
// does not fit with its reason, and Pilih semua / Kosongkan change every
// row the member may change. The token carries only what was ticked and
// fits (#119).
func TestIntegrationsScopeDefaultsByRole(t *testing.T) {
	anggota := map[string]string{
		api.ScopeTasksWrite: `Perlu hak "Kelola tugas" di salah satu Space-mu`, api.ScopePingSend: `Perlu hak "Kirim ping" di salah satu Space-mu`,
		api.ScopeTasksReview: `Perlu hak "Tinjau hasil" di salah satu Space-mu`, api.ScopeMonitorRead: "Hanya untuk BPH yang memantau divisi",
		api.ScopeReflectionsRead: "Hanya untuk Divisi Kaderisasi, BPH, dan kadiv",
	}
	for _, tc := range []struct {
		name   string
		notFit map[string]string
		want   string
	}{
		{"anggota", anggota, "reminders:read knowledge:read knowledge:propose reminders:write tasks:read tasks:evidence members:read reflections:write notes:read notes:write"},
		{"kadiv", map[string]string{api.ScopeMonitorRead: "Hanya untuk BPH yang memantau divisi"},
			"reminders:read knowledge:read knowledge:propose reminders:write tasks:read tasks:evidence tasks:write tasks:review ping:send members:read reflections:write reflections:read notes:read notes:write"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, f := integrationsHarness(t, 1440, 900)
			ff := &aiFitFake{aiFake: f, fit: fitFor(tc.notFit)}
			h.app.api = ff
			openKeyScopes(h)
			h.want("Kosongkan")
			if tc.name == "anggota" {
				h.want("Hanya untuk Divisi Kaderisasi, BPH, dan kadiv")
			}
			makeKey(h)
			if len(f.made) != 1 || strings.Join(f.made[0].Scopes, " ") != tc.want {
				t.Fatalf("made %+v", f.made)
			}
		})
	}
	t.Run("kosongkan-pilih-semua", func(t *testing.T) {
		h, f := integrationsHarness(t, 390, 844)
		h.app.api = &aiFitFake{aiFake: f, fit: fitFor(anggota)}
		openKeyScopes(h)
		h.click("Kosongkan")
		h.want("Pilih semua")
		makeKey(h)
		if len(f.made) != 1 || strings.Join(f.made[0].Scopes, " ") != "reminders:read knowledge:read knowledge:propose" {
			t.Fatalf("after Kosongkan made %+v", f.made)
		}
	})
	t.Run("pilih-semua", func(t *testing.T) {
		h, f := integrationsHarness(t, 1440, 900)
		h.app.api = &aiFitFake{aiFake: f, fit: fitFor(nil)}
		openKeyScopes(h)
		h.click("Kosongkan")
		h.click("Pilih semua")
		h.want("Kosongkan")
		makeKey(h)
		if len(f.made) != 1 || !strings.Contains(strings.Join(f.made[0].Scopes, " "), "reflections:read") {
			t.Fatalf("after Pilih semua made %+v", f.made)
		}
	})
}

// openKeyScopes opens Hubungkan AI on the key way's scopes, for Muse.
func openKeyScopes(h *harness) {
	h.t.Helper()
	h.click("Hubungkan AI baru")
	h.settle()
	h.click("Lanjut")
	h.clickScrolled("AI-ku tidak mendukung Izinkan: pakai API key")
}

// makeKey goes from the scopes through the prompt to the key.
func makeKey(h *harness) {
	h.t.Helper()
	h.click("Lanjut: prompt")
	h.click("Sudah kukirim")
	h.settle()
}

// pollUntil lets the dialog's polls run, a few seconds at a time, until
// text shows (or a minute passed).
func pollUntil(h *harness, text string) {
	h.t.Helper()
	for range 12 {
		if h.tt.HasText(text) {
			return
		}
		h.tt.Advance(5 * time.Second)
		h.settle()
	}
	h.want(text)
}
