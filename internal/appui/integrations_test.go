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

// Buat token, option A (canvas 5bfe8399a67b, designs 9 and 10): the four
// steps in a dialog, at a desktop, a tablet and a phone. The token shows
// once, Salin turns into Tersalin, the prompt holds no token, and the
// waiting step learns from the list when the AI used Space.
func TestIntegrationsTokenFlow(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {768, 1024}, {390, 844}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			h, f := integrationsHarness(t, size[0], size[1])
			h.want("Sambungkan AI-mu")
			h.want("Belum ada AI yang terhubung")
			h.click("Buat token")
			h.want("Langkah 1 dari 4")
			h.want("AI mana?")
			for _, ai := range []string{"Muse", "Claude", "ChatGPT", "Gemini", "Lainnya"} {
				h.want(ai)
			}
			h.click("Claude")
			h.click("Muse")
			h.click("Buat token sekarang")
			h.settle()
			if len(f.made) != 1 || f.made[0].Agent != api.AIAgentMuse || f.made[0].Name != "Muse" ||
				strings.Join(f.made[0].Scopes, " ") != "reminders:read knowledge:read knowledge:propose reminders:write tasks:read tasks:evidence tasks:write tasks:review ping:send members:read monitor:read reflections:write notes:read notes:write" || f.made[0].Days != 90 {
				t.Fatalf("made %+v", f.made)
			}
			h.want("Langkah 2 dari 4")
			h.want("spc_pat_7Hq2kV9xR4mN8bT1wZ6cJ3pL5sD0fG2a")
			h.want("Hanya tampil sekali")
			h.click("Salin token")
			h.want("Tersalin")
			h.click("Sudah kutempel di halaman connect Muse")
			h.click("Lanjut: prompt untuk Muse")
			h.want("Langkah 3 dari 4")
			h.want("User-Agent")
			if h.tt.HasText("spc_pat_7Hq2") {
				t.Fatal("the prompt shows the token")
			}
			h.click("Salin prompt")
			h.click("Sudah kukirim")
			h.settle()
			h.want("Langkah 4 dari 4")
			h.want("Menunggu Muse")
			h.want("Belum ada permintaan yang sampai ke Space")
			// Two minutes without a request: the help.
			h.tt.Advance(aiHelpAfter + time.Second)
			h.settle()
			h.want("Belum ada yang sampai ke Space setelah 2 menit")
			h.want("error 1010")
			// Muse uses Space: the next poll says so.
			h.settle()
			f.use(h.tt.Now(), "")
			h.click("Cek lagi")
			h.settle()
			h.want("Muse terhubung")
			h.want("Muse terakhir memakai baru saja")
			h.click("Selesai")
			h.dontWant("Langkah 4 dari 4")
			h.dontWant("spc_pat_7Hq2")
			h.want("1 koneksi")
			h.want("…fG2a")
		})
	}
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
	h.want("Token ChatGPT tidak diberi izin baca tugasku")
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
	if s, line, fix := aiStatus(c, now); s != "bad" || !strings.Contains(line, "izin kurang (ubah Pengingat)") || !strings.Contains(fix, "Buat token baru") {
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
		p := a.aiPrompt(ag, aiAgentOf(ag).label)
		if strings.Contains(p, "spc_pat_") {
			t.Fatalf("%s prompt holds a token", ag)
		}
	}
	if p := a.aiPrompt(api.AIAgentMuse, "Muse"); !strings.Contains(p, "https://spacedev.himasif.id/mcp") || !strings.Contains(p, "User-Agent") || !strings.Contains(p, "Muse/1.0") {
		t.Fatalf("muse prompt %q", p)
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

// Buat token ticks everything that fits the member's roles, shows what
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
			h.click("Buat token")
			h.settle()
			h.want("Kosongkan")
			if tc.name == "anggota" {
				h.want("Hanya untuk Divisi Kaderisasi, BPH, dan kadiv")
			}
			h.click("Buat token sekarang")
			h.settle()
			if len(f.made) != 1 || strings.Join(f.made[0].Scopes, " ") != tc.want {
				t.Fatalf("made %+v", f.made)
			}
		})
	}
	t.Run("kosongkan-pilih-semua", func(t *testing.T) {
		h, f := integrationsHarness(t, 390, 844)
		h.app.api = &aiFitFake{aiFake: f, fit: fitFor(anggota)}
		h.click("Buat token")
		h.settle()
		h.click("Kosongkan")
		h.want("Pilih semua")
		h.click("Buat token sekarang")
		h.settle()
		if len(f.made) != 1 || strings.Join(f.made[0].Scopes, " ") != "reminders:read knowledge:read knowledge:propose" {
			t.Fatalf("after Kosongkan made %+v", f.made)
		}
	})
	t.Run("pilih-semua", func(t *testing.T) {
		h, f := integrationsHarness(t, 1440, 900)
		h.app.api = &aiFitFake{aiFake: f, fit: fitFor(nil)}
		h.click("Buat token")
		h.settle()
		h.click("Kosongkan")
		h.click("Pilih semua")
		h.want("Kosongkan")
		h.click("Buat token sekarang")
		h.settle()
		if len(f.made) != 1 || !strings.Contains(strings.Join(f.made[0].Scopes, " "), "reflections:read") {
			t.Fatalf("after Pilih semua made %+v", f.made)
		}
	})
}
