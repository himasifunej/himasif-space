package appui

import (
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
)

// An anggota cannot load the bot's connection: Bot WhatsApp reads the bot's
// state from their own link status, so a connected bot is not called
// "belum terhubung" (demo 1.0.5 #15).
func TestBotWhatsAppMemberSeesConnectedBot(t *testing.T) {
	h, sp := newSpaceTabsHarness(t, &fakePreferences{})
	h.tt.SetSize(1440, 900)
	did := sp.Divisions[0].ID
	h.app.chrome.tab = "Bot WhatsApp"
	h.tt.Frame()
	if h.app.waCanManage() {
		t.Fatal("harness account may manage the bot")
	}
	st := &h.app.whatsapp
	set := func(ls *api.WALinkStatus) {
		st.division, st.loaded, st.loading = did, true, false
		st.linkStatus, st.linkStatusFor, st.linkStatusLoading, st.linkErr = ls, did, false, ""
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
	}
	set(&api.WALinkStatus{BotReady: true})
	h.want("Bot divisi aktif")
	h.dontWant("Bot belum terhubung")
	set(&api.WALinkStatus{BotReady: true, Linked: true, Phone: "+62 812-••••-4471"})
	h.want("WhatsApp-mu tertaut. Ping dan pengingat tenggat masuk ke WhatsApp-mu.")
	h.dontWant("Bot belum terhubung")
	set(&api.WALinkStatus{})
	h.want("Bot belum terhubung")
}
