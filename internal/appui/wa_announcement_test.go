package appui

import (
	"strings"
	"testing"
)

// Demo 1.0.6: the announcement says the kadiv posts it in the group and
// each member links in a private chat with the bot, not in the group.
func TestWALinkAnnouncementSaysPrivateChat(t *testing.T) {
	for _, s := range []string{"Bot WhatsApp → Tautkan WhatsApp → Buka WhatsApp", "chat pribadi bot (bukan ke grup ini)", "Cukup sekali per periode."} {
		if !strings.Contains(waLinkMessage, s) {
			t.Fatalf("announcement %q lacks %q", waLinkMessage, s)
		}
	}
	if waLinkCopyHint != "Tempel di grup divisi. Anggota menautkan lewat chat pribadi ke bot." {
		t.Fatalf("hint %q", waLinkCopyHint)
	}
}

// Step 4 of Langkah penyiapan: the button names the group, the line under
// it says members link in a private chat, and it copies the announcement.
func TestWAMembersStepCopiesAnnouncement(t *testing.T) {
	h := waHarness(t, 1440, 1400, "connected", true, []bool{true, false, false})
	h.app.whatsapp.step = 4
	h.tt.Frame()
	h.want(waLinkCopyHint)
	h.want(waLinkMessage)
	h.click("Salin pengumuman untuk grup divisi")
	h.tt.Frame()
	if got := h.tt.Clipboard(); got != waLinkMessage {
		t.Fatalf("copied %q", got)
	}
}
