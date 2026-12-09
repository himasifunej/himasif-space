package authz

import (
	"slices"
	"strings"

	"github.com/himasifunej/himasif-space/internal/api"
)

// Who can do what, in words (audit H-07, F44–F47): a message that says no
// names who may do it and whom to ask, from the same rules the server
// enforces. Role names follow the glossary: "Wakil kadiv (45)".

// Holders are who hold a capability without anyone granting it.
type Holders struct {
	// Roles are the built-in division roles holding it by default, in
	// the order Kadiv → 45 → Pendamping.
	Roles []string
	// Admin: the organization admin holds it in every division.
	Admin bool
	// Monitor: a BPH holder of the monitoring permission holds it in
	// the divisions they monitor.
	Monitor bool
	// Grantor grants it to others: "kadiv" (a custom role or the 45's
	// appointment), "admin", or "" when nobody can.
	Grantor string
}

// WhoCan returns who holds c and who grants it.
func WhoCan(c string) Holders {
	var h Holders
	for _, role := range []string{api.RoleKadiv, api.Role45, api.RoleCompanion} {
		caps := RoleCaps(role)
		if role == api.Role45 {
			caps = Default45
		}
		if slices.Contains(caps, c) {
			h.Roles = append(h.Roles, role)
		}
	}
	h.Admin = slices.Contains(AdminCaps, c)
	h.Monitor = slices.Contains(MonitorCaps, c)
	switch {
	case c == api.CapKadivManage || c == api.CapPeriodsManage || c == api.CapOrgMonitor:
		h.Grantor = "admin"
		h.Admin = true
	case slices.Contains(Operational, c):
		h.Grantor = "kadiv"
	}
	return h
}

// RoleName is a built-in role as people read it, the 45 explained.
func RoleName(role string) string {
	switch role {
	case api.RoleKadiv:
		return "kadiv"
	case api.Role45:
		return "Wakil kadiv (45)"
	case api.RoleCompanion:
		return "pendamping"
	}
	return role
}

// Denied says that only the holders of c may do action ("membuat
// tugas"), and whom to ask: "Hanya kadiv atau Wakil kadiv (45) divisi ini
// yang bisa membuat tugas. Minta izin ke kadiv divisimu."
func Denied(c, action string) string {
	s := "Hanya " + whoText(c) + " yang bisa " + action + "."
	switch WhoCan(c).Grantor {
	case "kadiv":
		s += " Minta izin ke kadiv divisimu."
	case "admin":
		s += " Minta ke admin organisasi."
	}
	return s
}

// Ask is the short reason on a disabled button: "Hanya kadiv atau Wakil
// kadiv (45) divisi ini", without the request.
func Ask(c string) string { return "Hanya " + whoText(c) }

// whoText names the holders of c: "kadiv atau Wakil kadiv (45) divisi
// ini", "kadiv divisi ini atau admin organisasi".
func whoText(c string) string {
	if c == api.CapOrgMonitor {
		return "anggota BPH yang diberi izin pemantauan oleh admin organisasi"
	}
	h := WhoCan(c)
	var who []string
	for _, r := range h.Roles {
		who = append(who, RoleName(r))
	}
	if len(who) > 0 {
		who[len(who)-1] += " divisi ini"
	}
	if h.Admin && c != api.CapSpaceRead && c != api.CapMembersRead {
		who = append(who, "admin organisasi")
	}
	if len(who) == 0 {
		return "yang diberi izin"
	}
	return joinOr(who)
}

func joinOr(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " atau " + xs[len(xs)-1]
}
