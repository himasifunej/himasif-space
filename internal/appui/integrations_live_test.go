package appui

import (
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// The owner's #133: ChatGPT was connected in ChatGPT itself (Izinkan
// done) while Integrasi showed only Muse, "1 koneksi", until Hubungkan
// AI was opened. The server's word ("ai" on the realtime stream) now
// loads the list again by itself, and the web, without an island, tells
// it in a toast.
func TestIntegrationsShowsAIConnectedElsewhere(t *testing.T) {
	h, f := integrationsHarness(t, 1440, 900)
	f.conns = nil
	f.izinkan(api.AIAgentMuse, "Muse", api.ScopeRemindersRead)
	h.app.integrations = integrationsUIState{}
	h.tt.Frame()
	h.settle()
	h.want("1 koneksi")

	f.izinkan(api.AIAgentChatGPT, "ChatGPT", api.ScopeRemindersRead)
	h.app.aiHeard()
	h.tt.Frame()
	h.settle()
	h.want("2 koneksi")
	h.want("ChatGPT terhubung ke Space")

	// Revoked from the AI's side, or Putuskan on another device.
	f.mu.Lock()
	f.conns = f.conns[1:]
	f.mu.Unlock()
	h.app.aiHeard()
	h.tt.Frame()
	h.settle()
	h.want("1 koneksi")
	h.want("ChatGPT diputus dari Space")
}

// Opening Integrasi again, or the window coming back to the front, asks
// for the list again: a change the stream missed still shows.
func TestIntegrationsReloadsOnReopenAndFocus(t *testing.T) {
	h, f := integrationsHarness(t, 1440, 900)
	f.conns = nil
	h.app.integrations = integrationsUIState{}
	h.tt.Frame()
	h.settle()
	h.want("Belum ada AI yang terhubung")

	h.openSettings("Akun")
	h.settle()
	f.izinkan(api.AIAgentClaude, "Claude", api.ScopeRemindersRead)
	h.openSettings("Integrasi")
	h.tt.Frame()
	h.settle()
	h.want("1 koneksi")
	h.want("Claude terhubung ke Space")

	f.izinkan(api.AIAgentGemini, "Gemini", api.ScopeRemindersRead)
	h.app.integrations.loadedAt = time.Time{}
	h.app.Refocused()
	h.tt.Frame()
	h.settle()
	h.want("2 koneksi")
}

// At a desktop Ace says it from the island, on any page: the list is
// loaded on the server's word even when Integrasi was never opened, and
// only a recent connection counts as new then.
func TestIntegrationsAceSaysAIConnected(t *testing.T) {
	h := newChromeHarness(t, nil)
	ace := newFakeAce()
	h.app.Ace = ace
	f := &aiFake{fakeAPI: h.api}
	h.app.api = f
	f.conns = []api.AIConnection{{ID: id.New(), Kind: "token", Name: "Muse lama", CreatedAt: time.Now().Add(-time.Hour)}}
	f.izinkan(api.AIAgentChatGPT, "ChatGPT", api.ScopeRemindersRead)
	h.app.aiHeard()
	h.tt.Frame()
	h.settle()
	if len(ace.said) == 0 || ace.said[len(ace.said)-1] != "ChatGPT terhubung ke Space" {
		t.Fatalf("Ace said %q", ace.said)
	}
	for _, line := range ace.said {
		if line == "Muse lama terhubung ke Space" {
			t.Fatal("an old connection was told as new")
		}
	}
	// A change made here says itself; Ace stays quiet.
	n := len(ace.said)
	h.app.runIntegrations(func(s IntegrationsAPI) (string, error) {
		return "", s.RevokeAIConnection(t.Context(), f.conns[0].ID)
	})
	h.settle()
	if len(ace.said) != n {
		t.Fatalf("Ace told a change made here: %q", ace.said[n:])
	}
}
