package server

import (
	"context"
	"net/http"
	"slices"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/store"
)

// Why a role-bound scope does not apply to a member (#119).
const (
	fitNotManager   = "Hanya untuk kadiv atau Wakil kadiv (45)"
	fitNotReviewer  = "Hanya untuk kadiv, 45, atau peninjau bukti"
	fitNotMonitor   = "Hanya untuk BPH yang memantau divisi"
	fitNotReflector = "Hanya untuk Divisi Kaderisasi, BPH, dan kadiv"
)

// aiScopeFit is every scope an AI may get, in AIScopeOrder, with whether
// it fits u's roles in their active period. It only decides what is
// offered and ticked: every call is still checked against the member's
// rights. When Space cannot tell (no active period, a failed query), the
// scope is offered.
func (s *Server) aiScopeFit(ctx context.Context, u store.User) []api.AIScopeFit {
	p := &principal{User: u, monitor: &monitorState{}}
	why := map[string]string{}
	if period, views, _, err := s.aiSpaces(ctx, p); err == nil {
		has := func(cap string) bool {
			return slices.ContainsFunc(views, func(v api.Space) bool { return !v.ReadOnly && slices.Contains(v.Capabilities, cap) })
		}
		manage := has(api.CapTasksManage)
		if !manage {
			why[api.ScopeTasksWrite] = fitNotManager
		}
		if !has(api.CapPingSend) {
			why[api.ScopePingSend] = fitNotManager
		}
		// Medhum's shared ACC is also given by Humas PJ who are not
		// managers, so any shared Space keeps reviewing on offer.
		shared := slices.ContainsFunc(views, func(v api.Space) bool { return !v.ReadOnly && v.Kind != "division" })
		if !manage && !has(api.CapResultsReview) && !shared {
			why[api.ScopeTasksReview] = fitNotReviewer
		}
		if ok, err := s.monitorActive(ctx, s.store.DB(), p, period); err == nil && !ok {
			why[api.ScopeMonitorRead] = fitNotMonitor
		}
		if role, err := s.reflectionRoleOf(ctx, s.store.DB(), p, period.ID); err == nil && !role.reads() {
			why[api.ScopeReflectionsRead] = fitNotReflector
		}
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
