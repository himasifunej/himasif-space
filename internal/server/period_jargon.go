package server

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// Nama jargon (#132): HIMASIF does not name a board "kabinet" but after
// the jargon voted at its first big meeting, so a period's name is
// "HIMASIF <jargon> <label>". BPH of the period fills it whenever it is
// decided; Untukku asks them while it is empty.

const jargonBPHOnly = "Hanya BPH periode ini yang dapat mengisi nama jargon."

// periodBPH reports whether the caller is a member of BPH in period pid.
func periodBPH(ctx context.Context, q store.Querier, p *principal, pid id.ID) (bool, error) {
	if p.admin() {
		return false, nil
	}
	var ok bool
	err := q.QueryRow(ctx, `select exists(select 1 from memberships m join divisions d on d.id = m.division_id
		where m.user_id = $1 and m.period_id = $2 and m.removed_at is null and d.slug = $3)`,
		p.User.ID, pid, api.DivisionSlugBPH).Scan(&ok)
	return ok, err
}

// setPeriodJargon is PUT /api/periods/{periodId}/jargon.
func (s *Server) setPeriodJargon(w http.ResponseWriter, r *http.Request, p *principal) error {
	pid, err := pathID(r, "periodId")
	if err != nil {
		return err
	}
	var req api.PeriodJargonUpdate
	if err := readJSON(r, &req); err != nil {
		return err
	}
	jargon, err := text(strings.Join(strings.Fields(req.Jargon), " "), "nama jargon", 0, 80)
	if err != nil {
		return err
	}
	var out api.Period
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx := r.Context()
		cur, err := s.store.Period(ctx, q, pid, store.LockUpdate)
		if err != nil {
			return notFound(err, errNotFound)
		}
		ok, err := periodBPH(ctx, q, p, pid)
		if err != nil {
			return err
		}
		if !ok {
			return fail(http.StatusForbidden, api.CodeForbidden, jargonBPHOnly)
		}
		if cur.Status == api.PeriodClosed {
			return errPeriodClosed
		}
		if out, err = s.store.SetPeriodJargon(ctx, q, pid, jargon); err != nil {
			return err
		}
		return s.record(r, q, p, store.AuditEvent{Action: "period.jargon.set", PeriodID: &pid, TargetType: "period", TargetID: &pid,
			Before: map[string]any{"jargon": cur.Jargon}, After: map[string]any{"jargon": jargon}})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// runningBoard names the active period's board, "HIMASIF <jargon>
// <label>", or "" when no active period has its jargon filled.
func runningBoard(ctx context.Context, q store.Querier) (string, error) {
	var label, jargon string
	err := q.QueryRow(ctx, `select label, jargon from periods where status = $1 and jargon <> ''
		order by starts_on desc limit 1`, api.PeriodActive).Scan(&label, &jargon)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return api.PeriodName(api.Period{Label: label, Jargon: jargon}), nil
}
