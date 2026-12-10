package api

import "strings"

// BPH titles (canvas 41d6f8ca44ca, design #13 A): Ketua Umum, Sekretaris
// and Bendahara are custom roles of the BPH division, named after the
// title, one set per period; no built-in role or migration. The Ketua Umum
// is the BPH kadiv (its role is only a label) and holds org.monitor;
// Sekretaris and Bendahara are members with the role's capabilities.
const (
	JabatanKetuaUmum  = "ketua_umum"
	JabatanSekretaris = "sekretaris"
	JabatanBendahara  = "bendahara"
)

// DivisionSlugBPH is the slug of the BPH division (internal/seed).
const DivisionSlugBPH = "bph"

// JabatanDef is one BPH title: the name of its custom role, the built-in
// role its holder has, and the capabilities its custom role is created
// with (operational only, authz.ValidCustom).
type JabatanDef struct {
	Key          string
	Name         string
	Role         string
	Capabilities []string
	// Monitor tells whether the title comes with org.monitor.
	Monitor bool
	// Summary says in a line what it may do, for the invite form.
	Summary string
	// Description says what the title is and may do, for Kewenangan role.
	Description string
}

// Jabatan are the BPH titles, in the order forms show them.
var Jabatan = []JabatanDef{
	{Key: JabatanKetuaUmum, Name: "Ketua Umum", Role: RoleKadiv, Capabilities: []string{}, Monitor: true,
		Summary:     "Hak kadiv di BPH + pemantauan semua divisi.",
		Description: "Kadiv BPH: semua hak kadiv di BPH (role, undangan, Wakil kadiv (45) dan bot), ditambah pemantauan semua divisi."},
	{Key: JabatanSekretaris, Name: "Sekretaris", Role: RoleMember, Capabilities: []string{CapNotesManage, CapTasksManage},
		Summary:     "Catatan, rapat dan tugas BPH.",
		Description: "Mengelola Catatan dan notulen rapat BPH, serta membuat dan membagi tugas BPH."},
	{Key: JabatanBendahara, Name: "Bendahara", Role: RoleMember, Capabilities: []string{CapResultsReview, CapTasksManage},
		Summary:     "Tugas dan tinjauan hasil BPH.",
		Description: "Membuat dan membagi tugas BPH, serta meninjau hasil yang diserahkan."},
}

// JabatanByKey returns the title of key; false for "" and unknown keys.
func JabatanByKey(key string) (JabatanDef, bool) {
	for _, j := range Jabatan {
		if j.Key == key {
			return j, true
		}
	}
	return JabatanDef{}, false
}

// JabatanByRoleName returns the title whose custom role is named name,
// ignoring case and surrounding spaces.
func JabatanByRoleName(name string) (JabatanDef, bool) {
	name = strings.TrimSpace(name)
	for _, j := range Jabatan {
		if strings.EqualFold(j.Name, name) {
			return j, true
		}
	}
	return JabatanDef{}, false
}

// JabatanOf returns the title a BPH member holds through roles, the custom
// roles of BPH, or "": the first in Jabatan's order when several.
func JabatanOf(m Member, roles []CustomRole) string {
	held := map[string]bool{}
	for _, r := range roles {
		for _, rid := range m.CustomRoleIDs {
			if r.ID == rid {
				if j, ok := JabatanByRoleName(r.Name); ok {
					held[j.Key] = true
				}
			}
		}
	}
	for _, j := range Jabatan {
		if held[j.Key] {
			return j.Key
		}
	}
	return ""
}

// SetJabatanRequest gives a BPH member a title, replacing any other title
// role; "" removes the title. Ketua Umum needs kadiv.manage and a member
// who is already the BPH kadiv, and grants org.monitor for the period when
// it is not held yet; the others need roles.manage and a non-kadiv member.
type SetJabatanRequest struct {
	Jabatan string `json:"jabatan"`
}
