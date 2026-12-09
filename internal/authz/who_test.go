package authz

import (
	"slices"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
)

// The words follow the rules: whoever holds a capability by default is
// named, nobody else, and the one who can grant it is who to ask.
func TestWhoCanFollowsTheRules(t *testing.T) {
	for _, c := range append(slices.Clone(Operational), Administrative...) {
		h := WhoCan(c)
		for _, role := range []string{api.RoleKadiv, api.RoleCompanion} {
			if slices.Contains(RoleCaps(role), c) != slices.Contains(h.Roles, role) {
				t.Errorf("%s: %s named %v", c, role, h.Roles)
			}
		}
		if slices.Contains(Default45, c) != slices.Contains(h.Roles, api.Role45) {
			t.Errorf("%s: 45 named %v", c, h.Roles)
		}
	}
	for _, tc := range []struct{ cap, action, want string }{
		{api.CapTasksManage, "membuat tugas", "Hanya kadiv, Wakil kadiv (45) atau pendamping divisi ini yang bisa membuat tugas. Minta izin ke kadiv divisimu."},
		{api.CapWhatsAppManage, "menyambungkan bot WhatsApp", "Hanya kadiv atau Wakil kadiv (45) divisi ini yang bisa menyambungkan bot WhatsApp. Minta izin ke kadiv divisimu."},
		{api.CapInvitationsManage, "mengundang anggota", "Hanya kadiv divisi ini atau admin organisasi yang bisa mengundang anggota."},
		{api.CapKadivManage, "menetapkan kadiv", "Hanya admin organisasi yang bisa menetapkan kadiv. Minta ke admin organisasi."},
		{api.CapOrgMonitor, "membuka Pemantauan", "Hanya anggota BPH yang diberi izin pemantauan oleh admin organisasi yang bisa membuka Pemantauan. Minta ke admin organisasi."},
	} {
		if got := Denied(tc.cap, tc.action); got != tc.want {
			t.Errorf("Denied(%s)\n got %q\nwant %q", tc.cap, got, tc.want)
		}
	}
	if got := Ask(api.CapPingSend); got != "Hanya kadiv, Wakil kadiv (45) atau pendamping divisi ini" {
		t.Errorf("Ask(ping) = %q", got)
	}
}
