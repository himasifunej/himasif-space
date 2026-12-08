package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/jackc/pgx/v5"
)

// Forwarding a task to a newer period (PRD PER-06, AC-11, PER-08).
//
// Who may forward: whoever may manage tasks (tasks.manage) of the target
// division in the target period, a kadiv, 45, Pendamping or a custom role
// with it, and who can read the origin task (a member of the old Space, or
// through an archive grant). The organization admin, who manages no tasks
// otherwise (authz.AdminCaps), may forward anyone's unfinished task to a
// division of a newer period (owner's decision, 8 Dec 2026): the period
// change is theirs to run. The origin row is never changed: its PJ and
// progress stay, and from then on it is frozen, read-only, even while its
// period is still active (taskAccess); the new task records its origin, and
// both get a history entry. Reminders follow the new task only: the
// scheduler skips a task that was forwarded.

// taskOpen reports whether t is still work: not done, not cancelled.
func taskOpen(t *store.TaskRow) bool {
	return t.Progress != api.TaskDone && t.Progress != api.TaskCancelled
}

// managesNewerPeriod reports whether p manages tasks in some division of a
// period newer than origin that is not closed: the hint behind
// TaskPermissions.Forward. The answer is kept for the request.
func (s *Server) managesNewerPeriod(ctx context.Context, q store.Querier, p *principal, origin api.Period) (bool, error) {
	if v, ok := p.forwardTargets[origin.ID]; ok {
		return v, nil
	}
	rows, err := q.Query(ctx, `select id from periods where status<>'closed' and starts_on>$1::date order by starts_on,id`, origin.StartsOn.String())
	if err != nil {
		return false, err
	}
	pids, err := pgx.CollectRows(rows, pgx.RowTo[id.ID])
	if err != nil {
		return false, err
	}
	found := p.admin() && len(pids) > 0
	for _, pid := range pids {
		if found {
			break
		}
		ms, err := s.store.UserMemberships(ctx, q, p.User.ID, pid)
		if err != nil {
			return false, err
		}
		roles := map[id.ID]map[id.ID]api.CustomRole{}
		for _, m := range ms {
			if roles[m.DivisionID] == nil {
				rs, err := s.store.CustomRoles(ctx, q, pid, m.DivisionID)
				if err != nil {
					return false, err
				}
				roles[m.DivisionID] = rolesByID(rs)
			}
			if slices.Contains(bindingOf(m, roles[m.DivisionID]).Capabilities(), api.CapTasksManage) {
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if p.forwardTargets == nil {
		p.forwardTargets = map[id.ID]bool{}
	}
	p.forwardTargets[origin.ID] = found
	return found, nil
}

// forwardTask copies an unfinished task into a Space of a newer period
// with a new PJ (POST /api/tasks/{taskId}/forward).
func (s *Server) forwardTask(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.TaskForwardRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.TargetSpaceID == id.Nil || req.AssigneeID == id.Nil {
		return badRequest("Pilih Space tujuan dan PJ baru.")
	}
	if req.DeadlineDate != nil && req.DeadlineAt != nil {
		return badRequest("Pilih satu tenggat: tanggal saja atau tanggal dan jam.")
	}
	if req.DeadlineAt != nil && (req.DeadlineAt.IsZero() || req.DeadlineAt.Year() < 1 || req.DeadlineAt.Year() > 9999) {
		return badRequest("Waktu tidak valid.")
	}
	reason, err := text(req.Reason, "alasan", 0, 2000)
	if err != nil {
		return err
	}
	tid, err := pathID(r, "taskId")
	if err != nil {
		return err
	}
	ctx, db := r.Context(), s.store.DB()
	originPID, err := s.store.TaskPeriod(ctx, db, tid)
	if err != nil {
		return notFound(err, errNotFound)
	}
	target, err := s.store.SpaceByID(ctx, db, req.TargetSpaceID)
	if err != nil {
		return notFound(err, badRequest("Space tujuan tidak ditemukan."))
	}
	if target.PeriodID == originPID {
		return badRequest("Tugas hanya bisa diteruskan ke periode lain yang lebih baru.")
	}
	var out api.Task
	err = s.store.Tx(ctx, func(q store.Querier) error {
		// Periods first, older then newer, as other writes lock a period
		// before accounts and tasks.
		originPeriod, err := s.store.Period(ctx, q, originPID, store.LockShare)
		if err != nil {
			return err
		}
		period, err := s.store.Period(ctx, q, target.PeriodID, store.LockUpdate)
		if err != nil {
			return err
		}
		if !originPeriod.StartsOn.Before(period.StartsOn) {
			return badRequest("Tugas hanya bisa diteruskan ke periode lain yang lebih baru.")
		}
		if err = s.lockTaskAccounts(ctx, q, []id.ID{p.User.ID, req.AssigneeID}); err != nil {
			return err
		}
		if _, err = s.lockedAccount(r, q, p); err != nil {
			return err
		}
		origin, err := s.store.Task(ctx, q, tid, store.LockUpdate)
		if err != nil {
			return notFound(err, errNotFound)
		}
		if err = s.taskAccess(ctx, q, p, originPeriod, &origin); err != nil {
			return err
		}
		did := req.OwnerDivisionID
		if target.Kind == api.SpaceDivision && len(target.Divisions) == 1 {
			if did != id.Nil && did != target.Divisions[0].ID {
				return badRequest("Divisi pemilik harus divisi Space tujuan.")
			}
			did = target.Divisions[0].ID
		}
		if did == id.Nil || !target.HasDivision(did) {
			return badRequest("Pilih divisi pemilik yang ada di Space tujuan.")
		}
		rr := r.Clone(ctx)
		rr.SetPathValue("periodId", period.ID.String())
		rr.SetPathValue("divisionId", did.String())
		sc, err := s.loadScope(ctx, q, rr, p, store.LockNone)
		if err != nil {
			return err
		}
		if period.Status == api.PeriodClosed {
			return errPeriodClosed
		}
		if !p.admin() {
			if err = sc.require(api.CapTasksManage); err != nil {
				return err
			}
		}
		if _, err = s.spaceView(ctx, q, p, target.ID); err != nil {
			return err
		}
		if !taskOpen(&origin) {
			return conflict("Tugas yang sudah selesai atau dibatalkan tidak perlu diteruskan.")
		}
		if origin.ForwardedTo != nil {
			return conflict(fmt.Sprintf("Tugas ini sudah diteruskan ke periode %s.", origin.ForwardedTo.PeriodLabel))
		}
		links, err := s.taskLinks(ctx, q, period.ID, did, target.ID, nil)
		if err != nil {
			return err
		}
		assignee, err := s.taskAssignee(ctx, q, period.ID, did, req.AssigneeID)
		if err != nil {
			return err
		}
		deadlineDate, deadlineAt := origin.DeadlineDate, origin.DeadlineAt
		if req.DeadlineDate != nil || req.DeadlineAt != nil {
			deadlineDate, deadlineAt = req.DeadlineDate, req.DeadlineAt
			if deadlineAt != nil {
				at := deadlineAt.UTC()
				deadlineAt = &at
			}
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		t := store.TaskRow{Task: api.Task{ID: id.New(), PeriodID: period.ID, OwnerDivisionID: did, SpaceIDs: links,
			Title: origin.Title, Description: origin.Description, ExpectedOutput: origin.ExpectedOutput, Category: origin.Category,
			Assignee: assignee, DeadlineDate: deadlineDate, DeadlineAt: deadlineAt, TimeZone: period.TimeZone,
			Progress: api.TaskTodo, MatchStatus: api.MatchNone, Version: 1, CreatedBy: taskPerson(p), CreatedAt: now, UpdatedAt: now,
			Participants: []api.PersonRef{}, Evidence: []api.TaskEvidence{}, Comments: []api.TaskComment{}, HelpRequests: []api.TaskHelpRequest{},
			ForwardedFrom: &api.TaskForwardLink{TaskID: origin.ID, PeriodID: originPeriod.ID}}, ResumeProgress: api.TaskTodo}
		if t.Rank, err = s.store.TaskRank(ctx, q, period.ID, t.ID, id.Nil, api.TaskTodo); err != nil {
			return err
		}
		if err = s.store.InsertTask(ctx, q, &t); errors.Is(err, store.ErrConflict) {
			return conflict("Tugas ini sudah diteruskan.")
		} else if err != nil {
			return err
		}
		// Reload both ends so each carries its link as clients see it.
		if t, err = s.store.Task(ctx, q, t.ID, store.LockNone); err != nil {
			return err
		}
		if origin, err = s.store.Task(ctx, q, origin.ID, store.LockNone); err != nil {
			return err
		}
		if err = s.taskAccess(ctx, q, p, period, &t); err != nil {
			return err
		}
		from := map[string]any{"taskId": origin.ID, "periodId": originPeriod.ID, "periodLabel": originPeriod.Label, "assignee": origin.Assignee, "progress": origin.Progress}
		to := map[string]any{"taskId": t.ID, "periodId": period.ID, "periodLabel": period.Label, "spaceId": target.ID, "assignee": t.Assignee, "deadlineDate": t.DeadlineDate, "deadlineAt": t.DeadlineAt}
		if err = s.taskEvent(r, q, p, &origin, "task.forward", reason, nil, map[string]any{"forwardedTo": to}); err != nil {
			return err
		}
		if err = s.taskEvent(r, q, p, &t, "task.forwarded_in", reason, nil, map[string]any{"forwardedFrom": from, "task": t.Task}); err != nil {
			return err
		}
		if err = s.taskNotify(r, q, &t, "Tugas baru", t.Title, t.Assignee.ID); err != nil {
			return err
		}
		out = t.Task
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// remainingTasks lists the unfinished tasks of a period the caller can
// read, forwarded or not, for the handover (PER-07): ForwardedTo says
// which went on to a newer period.
func (s *Server) remainingTasks(w http.ResponseWriter, r *http.Request, p *principal) error {
	pid, err := pathID(r, "periodId")
	if err != nil {
		return err
	}
	out := []api.Task{}
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		period, err := s.store.Period(r.Context(), q, pid, store.LockShare)
		if err != nil {
			return notFound(err, errNotFound)
		}
		rows, err := q.Query(r.Context(), `select id from tasks where period_id=$1 and progress not in ('done','cancelled') order by progress,rank,id`, pid)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[id.ID])
		if err != nil {
			return err
		}
		for _, tid := range ids {
			t, err := s.store.Task(r.Context(), q, tid, store.LockNone)
			if err != nil {
				return err
			}
			if err = s.taskAccess(r.Context(), q, p, period, &t); errors.Is(err, errForbidden) {
				continue
			} else if err != nil {
				return err
			}
			out = append(out, t.Task)
		}
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Task]{Items: out})
	return nil
}
