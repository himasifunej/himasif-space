package appui

import (
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
)

// Audit F46, F47: a known page the account may not open names who may
// and whom to ask; the admin finds where to grant Pemantauan; only an
// unknown path is "tidak ditemukan".
func TestNoAccessPagesSayWhoMay(t *testing.T) {
	for _, w := range []int{1440, 390} {
		size := map[int]string{1440: "1440", 390: "390"}[w]
		f := newFake(api.AccountOrganizationAdmin)
		f.valid["tok"] = true
		h := newHarness(t, f, "tok")
		h.tt.SetSize(w, 900)
		h.app.Start()
		h.settle()
		h.app.router.Push(PathPemantauan)
		h.tt.Frame()
		h.want("Tidak punya akses")
		h.want("Sebagai admin, atur izinnya di Organisasi › Pemantauan.")
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
		captureNativeUI(t, h, "pemantauan-admin-"+size)
		h.click("Atur izin pemantauan")
		h.settle()
		if h.app.router.Path() != PathOrganisasi || h.app.organization.tab != "Pemantauan" {
			t.Fatalf("went to %s tab %q", h.app.router.Path(), h.app.organization.tab)
		}

		m := newFake(api.AccountPerson)
		m.valid["tok"] = true
		h = newHarness(t, m, "tok")
		h.tt.SetSize(w, 900)
		h.app.Start()
		h.settle()
		h.app.router.Push(PathOrganisasi)
		h.tt.Frame()
		h.want("Tidak punya akses")
		h.dontWant("Halaman tidak ditemukan")
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
		captureNativeUI(t, h, "organisasi-anggota-"+size)
		h.app.router.Push(PathPemantauan)
		h.tt.Frame()
		h.want("Hanya anggota BPH yang diberi izin pemantauan oleh admin organisasi yang bisa membuka Pemantauan. Minta ke admin organisasi.")
		h.app.router.Push("/tidak-ada")
		h.tt.Frame()
		h.want("Halaman tidak ditemukan")
	}
}

// Audit F44: on a phone, Lainnya offers a member nothing only a kadiv can
// do, and says what they find in Anggota and Bot WhatsApp.
func TestLainnyaFollowsTheRole(t *testing.T) {
	h := newChromeHarness(t, nil)
	h.tt.SetSize(390, 844)
	testAuthorizedSpace(h.app, h.api.divisions[0])
	h.app.navigate(PathLainnya)
	h.tt.Frame()
	h.dontWant("Kirim ping")
	h.dontWant("Role dan undangan")
	h.want("Siapa saja di divisimu")
	h.want("Tautkan WhatsApp-mu")
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	captureNativeUI(t, h, "lainnya-anggota-390")
	for i := range h.app.access.spaces {
		h.app.access.spaces[i].Capabilities = append(h.app.access.spaces[i].Capabilities, api.CapPingSend, api.CapInvitationsManage, api.CapWhatsAppManage)
	}
	h.tt.Frame()
	h.want("Kirim ping")
	h.want("Role dan undangan")
	h.want("Bot WhatsApp dan pengingat")
}

// The words come from the rules: the 45 is named as Wakil kadiv (45).
func TestDeniedTextNamesWakilKadiv(t *testing.T) {
	got := deniedText(api.CapWhatsAppManage, "menyambungkan bot")
	if !strings.Contains(got, "Wakil kadiv (45)") || !strings.HasSuffix(got, "Minta izin ke kadiv divisimu.") {
		t.Fatalf("deniedText = %q", got)
	}
}
