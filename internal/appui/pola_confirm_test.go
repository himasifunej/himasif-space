package appui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Audit F-02, F-04: every question before an action is the one
// ConfirmDialog, "Batal" at the left and the verb with its object at the
// right; never "Kembali", "Batal keluarkan" or "Ya, kirim".
func TestConfirmDialogsShareOnePattern(t *testing.T) {
	h, _ := drawerHarness(t, nil)
	h.app.tasks.draft = nil
	h.app.chrome.tab = "Rapat"
	m := api.Meeting{ID: id.New(), Title: "Rapat koordinasi", StartsAt: time.Now().Add(24 * time.Hour), TimeZone: "Asia/Jakarta", Version: 2}
	h.app.meetings = meetingsState{space: h.app.selectedSpaceID(), loaded: true, items: []api.Meeting{m}}
	h.app.meetings.confirmOpen, h.app.meetings.confirmID = true, m.ID
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.want("Batalkan Rapat koordinasi?")
	h.want("Batalkan rapat")
	if _, ok := h.tt.Find("Kembali"); ok {
		t.Fatal("the dialog still says Kembali")
	}
	captureNativeUI(t, h, "confirm-rapat-1440")
	h.click("Batal")
	h.tt.Frame()
	if h.app.meetings.confirmOpen {
		t.Fatal("Batal left the dialog open")
	}
	// Esc closes it the same way.
	h.app.meetings.confirmOpen = true
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Frame()
	if h.app.meetings.confirmOpen {
		t.Fatal("Esc left the dialog open")
	}
}

// Lepas tautan (the member's own WhatsApp) asks in the ConfirmDialog, no
// longer an inline yes/no under the number.
func TestWAUnlinkAsksInConfirmDialog(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		h := newChromeHarness(t, nil)
		h.tt.SetSize(size[0], size[1])
		d := h.api.divisions[0]
		testAuthorizedSpace(h.app, d)
		h.app.access.spaces[0].Roles = []api.Access{{DivisionID: d.ID, Roles: []string{api.RoleMember}, Capabilities: []string{api.CapSpaceRead, api.CapTasksOwn}}}
		h.app.router.Push(PathSpaces)
		h.app.chrome.tab = "Bot WhatsApp"
		h.tt.Frame()
		st := &h.app.whatsapp
		st.loaded, st.division = true, d.ID
		st.linkStatus, st.linkStatusFor = &api.WALinkStatus{BotReady: true, Linked: true, Phone: "+62 811-1111-1111"}, d.ID
		h.tt.Frame()
		h.want("Bukan nomormu? Lepas tautan")
		h.dontWant("Lepas tautan WhatsApp?")
		st.unlinkAsk = true
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
		h.want("Lepas tautan WhatsApp?")
		h.want("Pengingat dari Space tidak lagi sampai ke nomor ini sampai kamu menautkan lagi.")
		r, ok := h.tt.Find("Lepas tautan")
		if !ok || r.W <= 0 {
			t.Fatalf("%dx%d: no Lepas tautan action", size[0], size[1])
		}
		if size[0] < mobileMaxWidth && r.H < touchMin-0.5 {
			t.Fatalf("Lepas tautan %+v below %d px on a phone", r, touchMin)
		}
		captureNativeUI(t, h, map[int]string{1440: "confirm-lepas-tautan-1440", 390: "confirm-lepas-tautan-390"}[size[0]])
		h.click("Batal")
		h.tt.Frame()
		if st.unlinkAsk {
			t.Fatal("Batal kept the question")
		}
		h.dontWant("Lepas tautan WhatsApp?")
	}
}

// Audit F50: Tetapkan kadiv and Aktifkan periode ask in a dialog over the
// page, not in a card inserted above it with "Batal konfirmasi
// administrasi".
func TestOrganizationConfirmationIsADialog(t *testing.T) {
	h, f := organizationHarness(t)
	h.tt.SetSize(1440, 900)
	h.app.router.Replace(PathOrganisasi)
	h.app.organization.tab = "Kadiv"
	h.app.organization.kadivUser = f.users[1].ID
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.app.requestOrganizationAction("kadiv", f.users[1].ID)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.dontWant("Batal konfirmasi administrasi")
	h.dontWant("Konfirmasi kadiv")
	h.want("Tetapkan kadiv")
	if _, ok := h.tt.Find("Tetapkan " + h.app.organizationUserName(f.users[1].ID) + " sebagai kadiv?"); !ok {
		t.Fatalf("no dialog title in %q", h.tt.Texts())
	}
	captureNativeUI(t, h, "confirm-kadiv-1440")
	h.click("Batal")
	h.tt.Frame()
	if h.app.organization.confirm != nil || len(f.kadivCalls) != 0 {
		t.Fatal("Batal did not drop the confirmation, or it ran")
	}
}
