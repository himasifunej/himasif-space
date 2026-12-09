package appui

import (
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// A kadiv of one division opens Pengaturan with no Space open: it starts
// on Profil dan keamanan, and the "Divisi …" pages open on that division
// instead of "Pilih Space" (audit F10).
func TestSettingsDivisionPagesPickTheKadivsDivision(t *testing.T) {
	h := newChromeHarness(t, nil)
	h.tt.SetSize(1440, 900)
	p := h.app.periodID
	member, kadiv := h.api.divisions[1], h.api.divisions[0]
	own := api.Space{ID: id.New(), PeriodID: p, Name: kadiv.Name, Kind: api.SpaceDivision, Divisions: []api.Division{kadiv},
		Roles: []api.Access{{DivisionID: kadiv.ID, Roles: []string{api.RoleKadiv}, Capabilities: []string{api.CapSpaceRead, api.CapMembersRead, api.CapTasksManage, api.CapWhatsAppManage}}}}
	other := api.Space{ID: id.New(), PeriodID: p, Name: member.Name, Kind: api.SpaceDivision, Divisions: []api.Division{member},
		Roles: []api.Access{{DivisionID: member.ID, Roles: []string{api.RoleMember}, Capabilities: []string{api.CapSpaceRead, api.CapMembersRead}}}}
	shared := api.Space{ID: id.New(), PeriodID: p, Name: "Medhum", Kind: api.SpaceShared, Divisions: []api.Division{member, kadiv}, Roles: own.Roles}
	h.app.access.spaces = []api.Space{shared, other, own}
	h.app.selectSpace(id.Nil)
	h.app.navigate(PathPengaturan)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	if h.app.chrome.settingsTab != "Akun" {
		t.Fatalf("Pengaturan opened on %q, want Akun", h.app.chrome.settingsTab)
	}
	h.want("Akun dan aplikasi")
	h.want("DIVISI " + strings.ToUpper(kadiv.Name))
	if h.app.selectedSpace() != nil {
		t.Fatal("the account page picked a Space")
	}
	for _, page := range []struct{ label, title string }{
		{"Identitas space", "Identitas space"}, {"Tautan dan bot WhatsApp", "WhatsApp"}, {"Pengingat dan ping", "Pengingat dan ping"}, {"Command bot", "Command bot"},
	} {
		h.click(page.label)
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
		h.tt.Frame()
		if h.app.selectedSpaceID() != own.ID {
			t.Fatalf("%s: Space %v, want the kadiv's %s", page.label, h.app.selectedSpaceID(), own.Name)
		}
		h.dontWant("Pilih Space")
		h.want("DIVISI " + strings.ToUpper(kadiv.Name))
		if page.label == "Identitas space" {
			h.want(kadiv.Name + ", periode")
			captureNativeUI(t, h, "b3-pengaturan-identitas-1440")
		}
		h.app.chrome.settingsTab = "Akun"
		h.app.selectSpace(id.Nil)
		h.app.access.lastSpace = id.Nil
		h.tt.Frame()
	}

	// The Space opened last wins over the managed one.
	h.app.access.lastSpace = other.ID
	h.click("Pengingat dan ping")
	h.tt.Frame()
	if h.app.selectedSpaceID() != other.ID {
		t.Fatalf("Space %v, want the last opened %s", h.app.selectedSpaceID(), other.Name)
	}
}
