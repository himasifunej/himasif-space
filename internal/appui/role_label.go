package appui

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
)

// Role labels with the BPH title (hotfix 1.0.6, onboarding demo #18): a
// BPH member with a jabatan is called by it wherever their role shows,
// "Ketua Umum · BPH" rather than "Kadiv · BPH", "Sekretaris" rather than
// "Anggota". The title comes from the server in api.Access.Jabatan; a
// server older than 1.0.6 sends none and the built-in role shows as before.

// spaceJabatan is the caller's BPH title in a Space, if any.
func spaceJabatan(s api.Space) (api.JabatanDef, bool) {
	for _, r := range s.Roles {
		if j, ok := api.JabatanByKey(r.Jabatan); ok {
			return j, true
		}
	}
	return api.JabatanDef{}, false
}

// spaceKadivTitle is what the kadiv of a Space is called: "Ketua Umum"
// for the BPH kadiv holding it, else "Kadiv".
func spaceKadivTitle(s *api.Space) string {
	if s != nil {
		if j, ok := spaceJabatan(*s); ok && j.Role == api.RoleKadiv {
			return j.Name
		}
	}
	return "Kadiv"
}

// onboardRoleLabel is the account's role in the onboarding Space as
// onboarding shows it: its BPH title, else the guide role's name.
func (a *App) onboardRoleLabel() string {
	if s := a.onboardingSpace(); s != nil {
		if j, ok := spaceJabatan(*s); ok {
			return j.Name
		}
	}
	return guideRoleName(a.onboardRole())
}

// aceLineFor is what Ace says on an onboarding step, naming the BPH title
// instead of "kadiv" for the Ketua Umum.
func (a *App) aceLineFor(key string) aceLine {
	line := aceLines[key]
	if key == aceStepTeam {
		if s := a.onboardingSpace(); s != nil {
			if j, ok := spaceJabatan(*s); ok && j.Role == api.RoleKadiv {
				line.text = "Kamu " + j.Name + " " + s.Name + "! Aku pandu Siapkan divisi: lima langkah, urutan bebas. Mulai dengan ajak timmu?"
			}
		}
	}
	return line
}

// onbRoleLabelChip is onbRoleChip with label as its text: the BPH title
// on the guide role's colors.
func onbRoleLabelChip(c *ui.Context, role, label string) {
	t := c.Theme()
	chip := ui.Row(c).Height(22).Padding(0, 8).Radius(6).AlignItems(ui.Center).Background(spaceMix(t.Border, t.Surface, .4))
	text := ui.Color(t.TextMuted)
	switch role {
	case api.GuideRoleKadiv:
		chip.Background(t.Text)
		text = t.Surface
	case api.GuideRole45:
		chip.Background(spaceMix(t.Accent, t.Surface, .88)).Border(1, spaceMix(t.Accent, t.Surface, .6))
		text = t.Accent
	}
	chip.Children(func() { ui.Text(c, label).FontSize(12).TextColor(text) })
}

// tourRoleLabel is the tour's "Tur untuk …": the BPH title when the tour
// is for the account's own role.
func (a *App) tourRoleLabel(role string) string {
	if role == a.onboardRole() {
		return a.onboardRoleLabel()
	}
	return guideRoleName(role)
}

// pickerLeadRole tells whether a Space picker role is a division's lead,
// shown in the accent color: Kadiv, or the Ketua Umum of BPH.
func pickerLeadRole(role string) bool {
	return strings.HasPrefix(role, "Kadiv") || strings.HasPrefix(role, "Ketua Umum")
}

// customRoleSummary is a custom role's line in Kewenangan role: a BPH
// title's description while it keeps the title's capabilities (the
// kadiv may change them), else its capabilities; never an empty ".".
func customRoleSummary(r api.CustomRole) string {
	if j, ok := api.JabatanByRoleName(r.Name); ok && (j.Role == api.RoleKadiv || sameCaps(r.Capabilities, j.Capabilities)) {
		return j.Description
	}
	if labels := memberCapLabels(r.Capabilities); labels != "" {
		return labels + "."
	}
	return "Belum ada hak tambahan."
}

func sameCaps(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, c := range a {
		if !slices.Contains(b, c) {
			return false
		}
	}
	return true
}
