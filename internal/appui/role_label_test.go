package appui

import (
	"strings"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// bphSpace is the BPH Space as its member sees it, with jabatan as the
// server sends it in api.Access (1.0.6).
func bphSpace(role, jabatan string) api.Space {
	d := api.Division{ID: id.New(), Slug: api.DivisionSlugBPH, Name: "BPH"}
	return api.Space{ID: id.New(), Name: "BPH", Kind: api.SpaceDivision, Divisions: []api.Division{d}, Access: api.AccessMember,
		Roles: []api.Access{{DivisionID: d.ID, Roles: []string{role}, Jabatan: jabatan}}}
}

// Demo 1.0.5 #18: the BPH title shows wherever the role does, Ace too.
func TestRoleLabelsNameTheBPHTitle(t *testing.T) {
	cases := []struct {
		role, jabatan, picker, line, onboard string
	}{
		{api.RoleKadiv, api.JabatanKetuaUmum, "Ketua Umum", "Ketua Umum · BPH", "Ketua Umum"},
		{api.RoleMember, api.JabatanSekretaris, "Sekretaris", "Sekretaris · BPH", "Sekretaris"},
		{api.RoleMember, api.JabatanBendahara, "Bendahara", "Bendahara · BPH", "Bendahara"},
		// A server older than 1.0.6 sends no title: as before.
		{api.RoleKadiv, "", "Kadiv", "Kadiv · BPH", "Kadiv"},
		{api.RoleMember, "", "Anggota", "Anggota · BPH", "Anggota"},
	}
	for _, tc := range cases {
		h := newHarness(t, newFake(api.AccountPerson), "")
		h.app.user = h.api.user
		h.app.access.spaces = []api.Space{bphSpace(tc.role, tc.jabatan)}
		if got := spaceRoleLabel(h.app.access.spaces[0]); got != tc.picker {
			t.Errorf("%s/%s picker = %q, want %q", tc.role, tc.jabatan, got, tc.picker)
		}
		if got := h.app.userRoleLine(); got != tc.line {
			t.Errorf("%s/%s sidebar = %q, want %q", tc.role, tc.jabatan, got, tc.line)
		}
		if got := h.app.onboardRoleLabel(); got != tc.onboard {
			t.Errorf("%s/%s onboarding = %q, want %q", tc.role, tc.jabatan, got, tc.onboard)
		}
		if got := h.app.tourRoleLabel(h.app.onboardRole()); got != tc.onboard {
			t.Errorf("%s/%s tour = %q, want %q", tc.role, tc.jabatan, got, tc.onboard)
		}
		team := h.app.aceLineFor(aceStepTeam).text
		if tc.jabatan == api.JabatanKetuaUmum {
			if !strings.HasPrefix(team, "Kamu Ketua Umum BPH!") || strings.Contains(team, "kadiv") {
				t.Errorf("Ace to the Ketua Umum: %q", team)
			}
		} else if team != aceLines[aceStepTeam].text {
			t.Errorf("Ace to %s/%s changed: %q", tc.role, tc.jabatan, team)
		}
	}
	if !pickerLeadRole("Ketua Umum") || !pickerLeadRole("Kadiv · hanya baca") || pickerLeadRole("Sekretaris") {
		t.Error("picker lead roles")
	}
	ketum := bphSpace(api.RoleKadiv, api.JabatanKetuaUmum)
	if spaceKadivTitle(&ketum) != "Ketua Umum" || spaceKadivTitle(nil) != "Kadiv" {
		t.Error("checklist title")
	}
}

// Demo 1.0.5 #19: Kewenangan role never says just ".".
func TestCustomRoleSummaryDescribesTitles(t *testing.T) {
	for _, j := range api.Jabatan {
		got := customRoleSummary(api.CustomRole{Name: j.Name, Capabilities: j.Capabilities})
		if got != j.Description || len(got) < 40 {
			t.Errorf("%s: %q", j.Name, got)
		}
	}
	// The kadiv changed Bendahara's capabilities: they are listed instead.
	if got := customRoleSummary(api.CustomRole{Name: "Bendahara", Capabilities: []string{api.CapPingSend}}); got != "Kirim ping." {
		t.Errorf("changed Bendahara: %q", got)
	}
	if got := customRoleSummary(api.CustomRole{Name: "Humas eksternal"}); got != "Belum ada hak tambahan." {
		t.Errorf("empty role: %q", got)
	}
}
