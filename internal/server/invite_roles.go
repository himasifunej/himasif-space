package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/authz"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// Roles in invitations and BPH titles (Space 1.0.4; canvas 41d6f8ca44ca,
// designs #2 A and #13 A).
//
// Who may invite what:
//   - Anggota: whoever holds invitations.manage (the kadiv, the admin).
//   - Kadiv: kadiv.manage, the organization admin only, in any division.
//     Accepting it follows setKadiv: refused while a 45 is active, the
//     previous kadiv stays a member.
//   - In BPH a title: Ketua Umum (kadiv + its custom role + org.monitor)
//     needs kadiv.manage like a kadiv; Sekretaris and Bendahara (member +
//     the custom role) need roles.manage, so the BPH kadiv may invite them
//     too, as they may give that custom role to a member already.
//
// A title is a custom role of BPH named after it (api.Jabatan), created
// by ensureJabatanRoles when first needed, once per period.

// inviteGrant checks what an invitation asks to give against the caller's
// scope, and returns the role and title to store.
func inviteGrant(req api.InviteRequest, sc *scope) (string, string, error) {
	role, jabatan := strings.TrimSpace(req.Role), strings.TrimSpace(req.Jabatan)
	if role == "" {
		role = api.RoleMember
	}
	if role != api.RoleMember && role != api.RoleKadiv {
		return "", "", badRequest("Role undangan harus member atau kadiv.")
	}
	if jabatan != "" {
		j, ok := api.JabatanByKey(jabatan)
		if !ok {
			return "", "", badRequest("Jabatan harus ketua_umum, sekretaris atau bendahara.")
		}
		if sc.division.Slug != api.DivisionSlugBPH {
			return "", "", badRequest("Jabatan Ketua Umum, Sekretaris dan Bendahara hanya ada di BPH.")
		}
		if req.Role != "" && role != j.Role {
			return "", "", badRequest(j.Name + " diundang sebagai " + api.InviteRoleLabel(j.Role, "") + ".")
		}
		role = j.Role
	}
	need := ""
	switch {
	case role == api.RoleKadiv:
		need = api.CapKadivManage
	case jabatan != "":
		need = api.CapRolesManage
	}
	if need != "" {
		if err := sc.require(need); err != nil {
			if errors.Is(err, errForbidden) {
				return "", "", fail(http.StatusForbidden, api.CodeForbidden, "Undangan sebagai "+api.InviteRoleLabel(role, jabatan)+" hanya dapat dibuat admin organisasi.")
			}
			return "", "", err
		}
	}
	return role, jabatan, nil
}

// makeKadiv makes u the kadiv of division did in period pid, as setKadiv
// and accepting a kadiv invitation do: refused while a 45 is active; the
// previous kadiv becomes a member; a membership is created (with source
// and invitation) when u has none. The caller holds the period locked for
// update. It returns the previous kadiv and whether anything changed.
func (s *Server) makeKadiv(ctx context.Context, q store.Querier, pid, did id.ID, u store.User, source string, invitation *id.ID, now time.Time) (*id.ID, bool, error) {
	if _, err := s.store.Active45(ctx, q, pid, did); err == nil {
		return nil, false, conflict("Divisi ini masih memiliki 45 aktif; kadiv asli harus mencopotnya terlebih dahulu.")
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, false, err
	}
	var prev *id.ID
	old, err := s.store.Kadiv(ctx, q, pid, did)
	switch {
	case err == nil && old.UserID == u.ID:
		return nil, false, nil
	case err == nil:
		prev = &old.UserID
		if err := s.store.SetMembershipRole(ctx, q, old.ID, api.RoleMember, now); err != nil {
			return nil, false, err
		}
		// The previous kadiv of BPH is no longer its Ketua Umum; org.monitor
		// stays until the admin revokes it.
		if err := s.dropKadivTitle(ctx, q, pid, did, old, now); err != nil {
			return nil, false, err
		}
	case !errors.Is(err, store.ErrNotFound):
		return nil, false, err
	}
	m, err := s.store.ActiveMembership(ctx, q, pid, did, u.ID)
	switch {
	case err == nil:
		err = s.store.SetMembershipRole(ctx, q, m.ID, api.RoleKadiv, now)
	case errors.Is(err, store.ErrNotFound):
		_, err = s.store.CreateMembership(ctx, q, pid, did, u.ID, api.RoleKadiv, source, invitation, now)
	}
	if errors.Is(err, store.ErrConflict) {
		return nil, false, conflict("Kadiv divisi ini baru saja berubah; muat ulang lalu coba lagi.")
	}
	return prev, err == nil, err
}

// dropKadivTitle takes the titles that come with being kadiv (Ketua Umum)
// away from m, a kadiv who is replaced.
func (s *Server) dropKadivTitle(ctx context.Context, q store.Querier, pid, did id.ID, m store.Membership, now time.Time) error {
	if len(m.CustomRoleIDs) == 0 {
		return nil
	}
	roles, err := s.store.CustomRoles(ctx, q, pid, did)
	if err != nil {
		return err
	}
	var drop []id.ID
	for _, r := range roles {
		if j, ok := api.JabatanByRoleName(r.Name); ok && j.Role == api.RoleKadiv && slices.Contains(m.CustomRoleIDs, r.ID) {
			drop = append(drop, r.ID)
		}
	}
	if len(drop) == 0 {
		return nil
	}
	return s.store.SetMembershipCustomRoles(ctx, q, m.ID, id.Nil, drop, now)
}

// ensureJabatanRoles creates the custom roles of the BPH titles that BPH
// lacks in period pid, with the capabilities of api.Jabatan, and returns
// all three by key. A role that exists (by name, any case) is kept as it
// is, its capabilities included: the kadiv may have changed them. It is
// idempotent; the caller holds the period locked for update.
func (s *Server) ensureJabatanRoles(ctx context.Context, q store.Querier, pid, bph id.ID, now time.Time) (map[string]api.CustomRole, []api.CustomRole, error) {
	roles, err := s.store.CustomRoles(ctx, q, pid, bph)
	if err != nil {
		return nil, nil, err
	}
	out, created := map[string]api.CustomRole{}, []api.CustomRole{}
	for _, r := range roles {
		if j, ok := api.JabatanByRoleName(r.Name); ok {
			if _, seen := out[j.Key]; !seen {
				out[j.Key] = r
			}
		}
	}
	for _, j := range api.Jabatan {
		if _, ok := out[j.Key]; ok {
			continue
		}
		r := api.CustomRole{ID: id.New(), PeriodID: pid, DivisionID: bph, Name: j.Name, Capabilities: authz.Normalize(j.Capabilities)}
		if err := s.store.SaveCustomRole(ctx, q, r, now); err != nil {
			return nil, nil, err
		}
		out[j.Key] = r
		created = append(created, r)
	}
	return out, created, nil
}

// applyJabatan gives the BPH membership m the title key ("" takes every
// title away), keeping its other custom roles. Ketua Umum also grants
// org.monitor for the period, by grantedBy, unless held already. The
// caller checked who may, and holds the period locked for update.
//
// Without p (accepting an invitation) the audit names actor, the account
// accepting it.
func (s *Server) applyJabatan(r *http.Request, q store.Querier, p *principal, actor *store.User, period api.Period, bph api.Division, m store.Membership, key string, grantedBy id.ID) error {
	ctx, now := r.Context(), s.now()
	record := func(e store.AuditEvent) error {
		if p == nil && actor != nil {
			e.ActorUserID, e.ActorKind = &actor.ID, actor.Kind
		}
		return s.record(r, q, p, e)
	}
	roles, created, err := s.ensureJabatanRoles(ctx, q, period.ID, bph.ID, now)
	if err != nil {
		return err
	}
	for _, c := range created {
		if err := record(store.AuditEvent{Action: "role.create", PeriodID: &period.ID, ScopeType: "division", ScopeID: &bph.ID,
			TargetType: "custom_role", TargetID: &c.ID, After: c}); err != nil {
			return err
		}
	}
	var add id.ID
	remove := []id.ID{}
	for k, role := range roles {
		if k == key {
			add = role.ID
		} else {
			remove = append(remove, role.ID)
		}
	}
	if err := s.store.SetMembershipCustomRoles(ctx, q, m.ID, add, remove, now); err != nil {
		return err
	}
	j, _ := api.JabatanByKey(key)
	if err := record(store.AuditEvent{Action: "member.jabatan", PeriodID: &period.ID, ScopeType: "division", ScopeID: &bph.ID,
		TargetType: "membership", TargetID: &m.ID, After: map[string]any{"userId": m.UserID, "jabatan": key, "name": j.Name}}); err != nil {
		return err
	}
	if !j.Monitor {
		return nil
	}
	held, err := s.store.MonitorActive(ctx, q, period.ID, m.UserID)
	if err != nil || held {
		return err
	}
	g := api.MonitorGrant{ID: id.New(), PeriodID: period.ID, UserID: m.UserID, DisplayName: m.DisplayName, GrantedBy: grantedBy, GrantedAt: now}
	if err := s.store.CreateMonitorGrant(ctx, q, g); err != nil && !errors.Is(err, store.ErrConflict) {
		return err
	}
	uid := m.UserID
	return record(store.AuditEvent{Action: "monitor.grant", PeriodID: &period.ID, TargetType: "user", TargetID: &uid,
		After: map[string]any{"detail": "Izin pemantauan bersama jabatan " + j.Name, "grant": g.ID, "capability": api.CapOrgMonitor}})
}

// jabatanTaken refuses a second holder of a BPH title: an invitation (or
// its resend, except), or a member self given it in Anggota › Ubah akses,
// while another active member of BPH holds it, or while another
// invitation for it waits. "" is never taken. A BPH kadiv
// without the Ketua Umum title does not hold it: the admin may take the
// title away and invite the next Ketua Umum, who replaces the kadiv on
// accepting, as a Kadiv invitation does.
func (s *Server) jabatanTaken(ctx context.Context, q store.Querier, pid id.ID, bph api.Division, key string, except, self id.ID, now time.Time) error {
	j, ok := api.JabatanByKey(key)
	if !ok {
		return nil
	}
	ms, err := s.store.DivisionMemberships(ctx, q, pid, bph.ID)
	if err != nil {
		return err
	}
	roles, err := s.store.CustomRoles(ctx, q, pid, bph.ID)
	if err != nil {
		return err
	}
	byID := rolesByID(roles)
	for _, m := range ms {
		if m.UserID != self && jabatanOf(bph, m, byID) == key {
			return conflict("BPH sudah punya " + j.Name + " (" + m.DisplayName + "). Satu jabatan untuk satu orang; lepas jabatannya dulu di Anggota › Ubah akses.")
		}
	}
	other, err := s.store.PendingJabatanInvitation(ctx, q, pid, bph.ID, key, now)
	switch {
	case err == nil && other.ID != except:
		return conflict("Sudah ada undangan " + j.Name + " yang menunggu (" + other.Email + "); cabut undangan itu dulu.")
	case err != nil && !errors.Is(err, store.ErrNotFound):
		return err
	}
	return nil
}

// jabatanOf returns the BPH title of a membership of division d, or "".
func jabatanOf(d api.Division, m store.Membership, roles map[id.ID]api.CustomRole) string {
	if d.Slug != api.DivisionSlugBPH || len(m.CustomRoleIDs) == 0 {
		return ""
	}
	list := make([]api.CustomRole, 0, len(roles))
	for _, r := range roles {
		list = append(list, r)
	}
	return api.JabatanOf(api.Member{CustomRoleIDs: m.CustomRoleIDs}, list)
}

// ensureJabatan creates the BPH title roles of the period that are
// missing and lists BPH's custom roles (POST …/divisions/{bph}/roles/jabatan),
// for whoever may manage BPH's roles: the admin or the BPH kadiv. Calling
// it again changes nothing.
func (s *Server) ensureJabatan(w http.ResponseWriter, r *http.Request, p *principal) error {
	var out []api.CustomRole
	err := s.write(r, p, api.CapRolesManage, store.LockUpdate, func(q store.Querier, sc *scope) error {
		if sc.division.Slug != api.DivisionSlugBPH {
			return badRequest("Jabatan Ketua Umum, Sekretaris dan Bendahara hanya ada di BPH.")
		}
		_, created, err := s.ensureJabatanRoles(r.Context(), q, sc.period.ID, sc.division.ID, s.now())
		if err != nil {
			return err
		}
		for _, c := range created {
			if err := s.record(r, q, p, sc.audit(store.AuditEvent{Action: "role.create", TargetType: "custom_role", TargetID: &c.ID, After: c})); err != nil {
				return err
			}
		}
		out, err = s.store.CustomRoles(r.Context(), q, sc.period.ID, sc.division.ID)
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.CustomRole]{Items: nonNil(out)})
	return nil
}

// setJabatan gives a BPH member a title, or takes it away
// (PUT …/divisions/{bph}/members/{userId}/jabatan). Ketua Umum is for the
// BPH kadiv and needs kadiv.manage; Sekretaris and Bendahara are for other
// members and need roles.manage. Setting the title held already changes
// nothing but is not an error, so a script may run it again.
func (s *Server) setJabatan(w http.ResponseWriter, r *http.Request, p *principal) error {
	uid, err := pathID(r, "userId")
	if err != nil {
		return err
	}
	var req api.SetJabatanRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	key := strings.TrimSpace(req.Jabatan)
	j, ok := api.JabatanByKey(key)
	if key != "" && !ok {
		return badRequest("Jabatan harus ketua_umum, sekretaris, bendahara, atau kosong.")
	}
	var out api.Member
	err = s.write(r, p, api.CapRolesManage, store.LockUpdate, func(q store.Querier, sc *scope) error {
		if sc.division.Slug != api.DivisionSlugBPH {
			return badRequest("Jabatan Ketua Umum, Sekretaris dan Bendahara hanya ada di BPH.")
		}
		m, err := s.store.ActiveMembership(r.Context(), q, sc.period.ID, sc.division.ID, uid)
		if err != nil {
			return notFound(err, errNotFound)
		}
		current, err := s.member(r, q, sc, uid)
		if err != nil {
			return err
		}
		// Taking Ketua Umum away, like giving it, is the admin's.
		if j.Monitor || current.Jabatan == api.JabatanKetuaUmum {
			if err := sc.require(api.CapKadivManage); err != nil {
				return fail(http.StatusForbidden, api.CodeForbidden, "Jabatan Ketua Umum diatur admin organisasi.")
			}
		}
		switch {
		case key == "":
		case j.Role == api.RoleKadiv && m.Role != api.RoleKadiv:
			return conflict("Ketua Umum adalah kadiv BPH; tetapkan dia sebagai kadiv BPH terlebih dahulu.")
		case j.Role != api.RoleKadiv && m.Role == api.RoleKadiv:
			return conflict("Kadiv BPH memegang jabatan Ketua Umum; " + j.Name + " untuk anggota BPH lain.")
		}
		if key != "" && current.Jabatan != key {
			if err := s.jabatanTaken(r.Context(), q, sc.period.ID, sc.division, key, id.Nil, uid, s.now()); err != nil {
				return err
			}
		}
		if err := s.applyJabatan(r, q, p, nil, sc.period, sc.division, m, key, p.User.ID); err != nil {
			return err
		}
		out, err = s.member(r, q, sc, uid)
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// divisionStatuses returns the setup status of every division of a
// period, by name, with the kadiv's BPH title.
func (s *Server) divisionStatuses(ctx context.Context, q store.Querier, period api.Period) ([]api.DivisionStatus, error) {
	facts, err := s.store.DivisionStatuses(ctx, q, period.ID, s.now())
	if err != nil {
		return nil, err
	}
	out := make([]api.DivisionStatus, 0, len(facts))
	for _, st := range facts {
		if st.DivisionSlug == api.DivisionSlugBPH && st.Kadiv != nil {
			bph := api.Division{ID: st.DivisionID, Slug: st.DivisionSlug, Name: st.DivisionName}
			m, err := s.store.ActiveMembership(ctx, q, period.ID, st.DivisionID, st.Kadiv.ID)
			if err != nil {
				return nil, err
			}
			roles, err := s.store.CustomRoles(ctx, q, period.ID, st.DivisionID)
			if err != nil {
				return nil, err
			}
			st.KadivJabatan = jabatanOf(bph, m, rolesByID(roles))
		}
		out = append(out, *st)
	}
	slices.SortFunc(out, func(a, b api.DivisionStatus) int {
		return strings.Compare(strings.ToLower(a.DivisionName), strings.ToLower(b.DivisionName))
	})
	return out, nil
}

// listDivisionStatus is the admin's table of how far each division of a
// period is set up (GET /api/periods/{periodId}/division-status). Admin
// only; status only, no QR, number or group ID.
func (s *Server) listDivisionStatus(w http.ResponseWriter, r *http.Request, p *principal) error {
	if !p.admin() {
		return errForbidden
	}
	pid, err := pathID(r, "periodId")
	if err != nil {
		return err
	}
	ctx, q := r.Context(), s.store.DB()
	period, err := s.store.Period(ctx, q, pid, store.LockNone)
	if err != nil {
		return notFound(err, errNotFound)
	}
	items, err := s.divisionStatuses(ctx, q, period)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.DivisionStatusList{PeriodID: pid, Items: items})
	return nil
}
