package server

import (
	"errors"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// What an AI reads of a member's division tasks: the tasks they hold (PJ
// utama or participant) in the periods that are running, as Untukku shows
// them. Read only: tasks are made and changed by kadiv and 45 in Space, and
// are done once their result is ACCed there (ADR 0004).

type aiTaskFilter struct {
	// Status: aktif (the default: todo, doing, submitted), perlu_tinjauan
	// (submitted), selesai, semua.
	Status  string `json:"status,omitempty"`
	Sebelum string `json:"sebelum,omitempty"`
	Batas   int    `json:"batas,omitempty"`
}

type aiTaskOut struct {
	ID              string `json:"id"`
	Nomor           string `json:"nomor"`
	Judul           string `json:"judul"`
	HasilDiharapkan string `json:"hasilYangDiharapkan,omitempty"`
	Status          string `json:"status"`
	PJUtama         string `json:"pjUtama"`
	Tenggat         string `json:"tenggat,omitempty"`
	TenggatTeks     string `json:"tenggatTeks"`
	Terlambat       bool   `json:"terlambat,omitempty"`
	Tautan          string `json:"tautan"`
}

var aiTaskStatus = map[string]string{
	api.TaskTodo: "belum mulai", api.TaskDoing: "dikerjakan", api.TaskSubmitted: "menunggu tinjauan",
	api.TaskDone: "selesai", api.TaskCancelled: "dibatalkan",
}

func (s *Server) aiTaskOut(t api.Task) aiTaskOut {
	loc := timeutil.Zone(t.TimeZone)
	out := aiTaskOut{
		ID: "T-" + t.ID.String(), Judul: t.Title, HasilDiharapkan: t.ExpectedOutput,
		Status: aiTaskStatus[t.Progress], PJUtama: t.Assignee.DisplayName,
		TenggatTeks: "tanpa tenggat", Tautan: s.cardLink("task", t.ID),
	}
	if out.Status == "" {
		out.Status = t.Progress
	}
	var nums []int64
	for _, n := range t.Numbers {
		nums = append(nums, n)
	}
	if len(nums) > 0 {
		slices.Sort(nums)
		out.Nomor = "#T" + strconv.FormatInt(nums[0], 10)
	}
	open := t.Progress != api.TaskDone && t.Progress != api.TaskCancelled
	now := s.now().In(loc)
	switch {
	case t.DeadlineAt != nil:
		out.Tenggat = t.DeadlineAt.In(loc).Format(time.RFC3339)
		out.TenggatTeks = timeutil.Format(*t.DeadlineAt, loc, "Mon 2 Jan 2006 15.04 MST")
		out.Terlambat = open && t.DeadlineAt.Before(now)
	case t.DeadlineDate != nil:
		out.Tenggat = t.DeadlineDate.String()
		out.TenggatTeks = timeutil.Format(t.DeadlineDate.At(12, 0, loc), loc, "Mon 2 Jan 2006")
		out.Terlambat = open && out.Tenggat < now.Format("2006-01-02")
	}
	return out
}

// aiListTasks lists the member's tasks in the running periods, the nearest
// deadline first.
func (s *Server) aiListTasks(r *http.Request, p *principal, c *aiCaller, f aiTaskFilter) ([]aiTaskOut, error) {
	if err := c.need(api.ScopeTasksRead); err != nil {
		return nil, err
	}
	if f.Status == "" {
		f.Status = "aktif"
	}
	if !slices.Contains([]string{"aktif", "perlu_tinjauan", "selesai", "semua"}, f.Status) {
		return nil, badRequest("status harus aktif, perlu_tinjauan, selesai atau semua.")
	}
	var before string
	if f.Sebelum != "" {
		d, err := timeutil.ParseDate(f.Sebelum)
		if err != nil {
			return nil, badRequest("sebelum harus tanggal, misalnya 2026-12-21.")
		}
		before = d.String()
	}
	if f.Batas <= 0 || f.Batas > 100 {
		f.Batas = 50
	}
	ctx := r.Context()
	member, err := s.store.MemberPeriodIDs(ctx, p.User.ID)
	if err != nil {
		return nil, err
	}
	periods, err := s.store.Periods(ctx)
	if err != nil {
		return nil, err
	}
	type found struct {
		out aiTaskOut
		due string
	}
	var all []found
	err = s.store.Tx(ctx, func(q store.Querier) error {
		for _, period := range periods {
			if !member[period.ID] || period.Status != api.PeriodActive {
				continue
			}
			ids, err := s.store.TaskIDs(ctx, q, period.ID)
			if err != nil {
				return err
			}
			for _, tid := range ids {
				t, err := s.store.Task(ctx, q, tid, store.LockNone)
				if err != nil {
					return err
				}
				if t.Assignee.ID != p.User.ID && !slices.ContainsFunc(t.Participants, func(x api.PersonRef) bool { return x.ID == p.User.ID }) {
					continue
				}
				keep := false
				switch f.Status {
				case "aktif":
					keep = t.Progress == api.TaskTodo || t.Progress == api.TaskDoing || t.Progress == api.TaskSubmitted
				case "perlu_tinjauan":
					keep = t.Progress == api.TaskSubmitted
				case "selesai":
					keep = t.Progress == api.TaskDone
				case "semua":
					keep = true
				}
				if !keep {
					continue
				}
				if err := s.taskAccess(ctx, q, p, period, &t); errors.Is(err, errForbidden) {
					continue
				} else if err != nil {
					return err
				}
				o := s.aiTaskOut(t.Task)
				due := o.Tenggat
				if len(due) >= 10 {
					due = due[:10]
				}
				if before != "" && (due == "" || due >= before) {
					continue
				}
				all = append(all, found{o, due})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i].due, all[j].due
		if (a == "") != (b == "") {
			return b == ""
		}
		return a < b
	})
	out := []aiTaskOut{}
	for _, x := range all {
		if len(out) == f.Batas {
			break
		}
		out = append(out, x.out)
	}
	return out, nil
}
