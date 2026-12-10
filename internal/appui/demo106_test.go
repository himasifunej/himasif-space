package appui

import (
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
)

// The invitation page names the role or BPH title it gives, as the email
// does (demo 1.0.5 #2).
func TestInvitationPageNamesRole(t *testing.T) {
	h, f := accountHarness(t, api.AccountPerson, false)
	f.preview.Role, f.preview.Jabatan = api.RoleKadiv, api.JabatanKetuaUmum
	if err := h.app.HandleAccountLink("#/undangan?token=invite"); err != nil {
		t.Fatal(err)
	}
	h.app.inspectInvitation()
	h.settle()
	h.want("Sebagai")
	h.want("Ketua Umum")
	h.want("Kirim verifikasi email")
}

// On a phone every Organisasi tab is in sight (demo 1.0.5 #4).
func TestOrganizationTabsFitOnPhone(t *testing.T) {
	h, _ := organizationHarness(t)
	h.tt.SetSize(390, 844)
	h.app.navigate(PathOrganisasi)
	h.settle()
	for _, tab := range organizationTabs {
		r, ok := h.tt.Find(tab.name)
		if !ok {
			t.Fatalf("tab %q not found", tab.name)
		}
		if r.X < 0 || r.X+r.W > 390 {
			t.Fatalf("tab %q at %+v is out of a 390px window", tab.name, r)
		}
	}
}
