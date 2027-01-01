package server

import (
	"context"
	"net/http"
	"slices"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/store"
)

// Why a scope does not fit a member (#119, #120). The task scopes follow
// the capabilities the app itself checks (authz: kadiv, 45, pendamping and
// custom roles such as Bendahara all grant them through capabilities), so
// the reasons name the capability, as Pengaturan › Peran does, not a role.
const (
	fitNoTasksManage = `Perlu hak "Kelola tugas" di salah satu Space-mu`
	fitNoPing        = `Perlu hak "Kirim ping" di salah satu Space-mu`
	fitNoReview      = `Perlu hak "Tinjau hasil" di salah satu Space-mu`
	fitNoWhatsApp    = `Perlu hak "Kelola WhatsApp" di salah satu Space-mu`
	fitNotMonitor    = "Hanya untuk BPH yang memantau divisi"
	fitNotReflector  = "Hanya untuk Divisi Kaderisasi, BPH, dan kadiv"
	fitNotKader      = "Hanya untuk anggota Space Kaderisasi."
)

// aiBirthdayMember reports whether v opens the Kaderisasi Space as its
// member: a BPH monitor only opens it read-mostly (AccessMonitor) and an
// archive grant (AccessArchive) is read-only, so neither is a member
// (#121, found on SpaceDev: a monitor was offered settings:birthday:*).
func aiBirthdayMember(v api.Space) bool {
	return !v.ReadOnly && v.Access != api.AccessMonitor && v.Access != api.AccessArchive &&
		v.Kind == api.SpaceDivision &&
		slices.ContainsFunc(v.Divisions, func(d api.Division) bool { return d.Slug == "kader" || d.Slug == "kaderisasi" })
}

// aiScopeWhy is why each scope does not fit a member, given the Spaces they
// open (spaceViews), whether they hold org.monitor and read refleksi. A
// scope with no reason applies.
func aiScopeWhy(views []api.Space, monitor, reflections bool) map[string]string {
	why := map[string]string{}
	has := func(cap string) bool {
		return slices.ContainsFunc(views, func(v api.Space) bool { return !v.ReadOnly && slices.Contains(v.Capabilities, cap) })
	}
	if !has(api.CapTasksManage) {
		why[api.ScopeTasksWrite] = fitNoTasksManage
		why[api.ScopeNotificationSettingsWrite] = fitNoTasksManage
	}
	if !slices.ContainsFunc(views, func(v api.Space) bool { return !v.ReadOnly && slices.Contains(v.Capabilities, api.CapSpaceRead) }) {
		why[api.ScopeNotificationSettingsRead] = "Kamu belum punya akses baca Space."
	}
	if !slices.ContainsFunc(views, aiBirthdayMember) {
		why[api.ScopeBirthdaySettingsRead] = fitNotKader
		why[api.ScopeBirthdaySettingsWrite] = fitNotKader
	}
	if !has(api.CapPingSend) {
		why[api.ScopePingSend] = fitNoPing
	}
	if !has(api.CapWhatsAppManage) {
		why[api.ScopeWATemplatesRead] = fitNoWhatsApp
		why[api.ScopeWATemplatesWrite] = fitNoWhatsApp
	}
	// Medhum's shared ACC is also given by the content's PJ Humas, who
	// need not hold "Tinjau hasil" (decision register, enforced by the
	// server per task), so any shared Space keeps reviewing on offer.
	shared := slices.ContainsFunc(views, func(v api.Space) bool { return !v.ReadOnly && v.Kind != "division" })
	if !has(api.CapResultsReview) && !shared {
		why[api.ScopeTasksReview] = fitNoReview
	}
	if !monitor {
		why[api.ScopeMonitorRead] = fitNotMonitor
	}
	if !reflections {
		why[api.ScopeReflectionsRead] = fitNotReflector
	}
	return why
}

// aiScopeFit is every scope an AI may get, in AIScopeOrder, with whether
// it fits u's roles in their active period. Task, Ping and review scopes
// come from the member's Space capabilities (spaceViews, the same the app
// reads with spaceCan), so a change to a role's definition changes them
// too; no role is listed here. It only decides what is
// offered and ticked: every call is still checked against the member's
// rights. When Space cannot tell (no active period, a failed query), the
// scope is offered.
func (s *Server) aiScopeFit(ctx context.Context, u store.User) []api.AIScopeFit {
	p := &principal{User: u, monitor: &monitorState{}}
	why := map[string]string{}
	if period, views, _, err := s.aiSpaces(ctx, p); err == nil {
		monitor, reflections := true, true
		if ok, err := s.monitorActive(ctx, s.store.DB(), p, period); err == nil {
			monitor = ok
		}
		if role, err := s.reflectionRoleOf(ctx, s.store.DB(), p, period.ID); err == nil {
			reflections = role.reads()
		}
		why = aiScopeWhy(views, monitor, reflections)
	}
	out := []api.AIScopeFit{}
	for _, sc := range api.AIScopesOrdered() {
		out = append(out, api.AIScopeFit{Scope: sc, Label: api.AIScopeText(sc), Applies: why[sc] == "", Reason: why[sc]})
	}
	return out
}

// aiScopesFitting is the scopes of fit that apply.
func aiScopesFitting(fit []api.AIScopeFit) []string {
	out := []string{}
	for _, f := range fit {
		if f.Applies {
			out = append(out, f.Scope)
		}
	}
	return out
}

// listAIScopeFit answers GET /api/me/ai-scopes.
func (s *Server) listAIScopeFit(w http.ResponseWriter, r *http.Request, p *principal) error {
	if err := s.person(p); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.AIScopeFit]{Items: s.aiScopeFit(r.Context(), p.User)})
	return nil
}
