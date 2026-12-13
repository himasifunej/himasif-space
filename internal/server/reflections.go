package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Refleksi periode (#114, owner's decisions of 11 Dec 2026).
//
// Who does what, in one period:
//   - every member of the period fills their own reflection while a round
//     is open, and reads and changes it until the round closes;
//   - Divisi Kaderisasi and BPH (any member of either) open and change
//     rounds, read every reflection and the recap of who has filled;
//   - a kadiv reads the reflections and the recap of the members of their
//     own division;
//   - the organization admin sets which division is Kaderisasi and reads
//     nothing (reflections are personal, not division data; ADR 0002 does
//     not reach them), and neither does org.monitor.
//
// Reflections are not anonymous. Every place a member fills one says who
// reads it (api.ReflectionNotice).

func (s *Server) reflectionRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/periods/{periodId}/reflections", s.handle(s.getReflections))
	mux.Handle("POST /api/periods/{periodId}/reflection-rounds", s.handle(s.createReflectionRound))
	mux.Handle("PATCH /api/reflection-rounds/{roundId}", s.handle(s.updateReflectionRound))
	mux.Handle("PUT /api/reflection-rounds/{roundId}/mine", s.handle(s.putMyReflection))
	mux.Handle("GET /api/reflection-rounds/{roundId}/recap", s.handle(s.reflectionRecap))
	mux.Handle("GET /api/reflection-rounds/{roundId}/reflections", s.handle(s.listReflections))
	mux.Handle("GET /api/reflection-settings", s.handle(s.getReflectionSettings))
	mux.Handle("PUT /api/reflection-settings", s.handle(s.putReflectionSettings))
}

// reflectionRole is what the caller is in refleksi of one period.
type reflectionRole struct {
	member     bool    // has a membership in the period
	kaderisasi bool    // member of Divisi Kaderisasi
	bph        bool    // member of BPH
	kadivOf    []id.ID // divisions the caller is kadiv of
}

func (r reflectionRole) manage() bool   { return r.kaderisasi || r.bph }
func (r reflectionRole) readsAll() bool { return r.kaderisasi || r.bph }
func (r reflectionRole) reads() bool    { return r.readsAll() || len(r.kadivOf) > 0 }

// kaderisasiDivision is the division set as Kaderisasi, else the one with
// slug kader or kaderisasi (seed: "kader"); nil when there is none.
func (s *Server) kaderisasiDivision(ctx context.Context, q store.Querier) (*api.Division, error) {
	var d api.Division
	err := q.QueryRow(ctx, `select d.id,d.slug,d.name from divisions d where d.id=(select kaderisasi_division_id from reflection_settings where id)
		union all (select id,slug,name from divisions where slug in ('kader','kaderisasi') order by slug='kader' desc limit 1) limit 1`).Scan(&d.ID, &d.Slug, &d.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Server) reflectionRoleOf(ctx context.Context, q store.Querier, p *principal, periodID id.ID) (reflectionRole, error) {
	var role reflectionRole
	if p.admin() {
		return role, nil
	}
	kader, err := s.kaderisasiDivision(ctx, q)
	if err != nil {
		return role, err
	}
	kaderID := id.Nil
	if kader != nil {
		kaderID = kader.ID
	}
	rows, err := q.Query(ctx, `select m.division_id,d.slug,m.role from memberships m join divisions d on d.id=m.division_id
		where m.period_id=$1 and m.user_id=$2 and m.removed_at is null`, periodID, p.User.ID)
	if err != nil {
		return role, err
	}
	defer rows.Close()
	for rows.Next() {
		var div id.ID
		var slug, r string
		if err := rows.Scan(&div, &slug, &r); err != nil {
			return role, err
		}
		role.member = true
		if div == kaderID {
			role.kaderisasi = true
		}
		if slug == "bph" {
			role.bph = true
		}
		if r == api.RoleKadiv {
			role.kadivOf = append(role.kadivOf, div)
		}
	}
	return role, rows.Err()
}

// canReadReflectionOf reports whether role may read the reflection of
// author in the period.
func (s *Server) canReadReflectionOf(ctx context.Context, q store.Querier, role reflectionRole, periodID, author id.ID) (bool, error) {
	if role.readsAll() {
		return true, nil
	}
	if len(role.kadivOf) == 0 {
		return false, nil
	}
	var ok bool
	err := q.QueryRow(ctx, `select exists(select 1 from memberships where period_id=$1 and user_id=$2 and removed_at is null and division_id=any($3))`,
		periodID, author, role.kadivOf).Scan(&ok)
	return ok, err
}

const reflectionRoundCols = `r.id,r.period_id,r.kind,r.title,r.questions,r.opens_at,r.closes_at,r.time_zone,u.id,u.display_name`

func scanRound(row pgx.Row, now time.Time) (api.ReflectionRound, error) {
	var rd api.ReflectionRound
	var qs []byte
	err := row.Scan(&rd.ID, &rd.PeriodID, &rd.Kind, &rd.Title, &qs, &rd.OpensAt, &rd.ClosesAt, &rd.TimeZone, &rd.CreatedBy.ID, &rd.CreatedBy.DisplayName)
	if err != nil {
		return rd, err
	}
	if err := json.Unmarshal(qs, &rd.Questions); err != nil {
		return rd, err
	}
	rd.OpensAt, rd.ClosesAt = rd.OpensAt.UTC(), rd.ClosesAt.UTC()
	rd.Open = !now.Before(rd.OpensAt) && now.Before(rd.ClosesAt)
	return rd, nil
}

func (s *Server) reflectionRound(ctx context.Context, q store.Querier, rid id.ID, lock bool) (api.ReflectionRound, error) {
	sql := `select ` + reflectionRoundCols + ` from reflection_rounds r join users u on u.id=r.created_by where r.id=$1`
	if lock {
		sql += ` for update of r`
	}
	rd, err := scanRound(q.QueryRow(ctx, sql, rid), s.now())
	if errors.Is(err, pgx.ErrNoRows) {
		return rd, errNotFound
	}
	return rd, err
}

// reflectionExpected are the members expected to fill a reflection in a
// period: active personal accounts with a membership in it.
const reflectionExpected = `select u.id,u.display_name,array_agg(d.name order by d.name) from memberships m join users u on u.id=m.user_id join divisions d on d.id=m.division_id
	where m.period_id=$1 and m.removed_at is null and u.kind='person' and u.disabled_at is null`

func (s *Server) reflectionCounts(ctx context.Context, q store.Querier, rd *api.ReflectionRound) error {
	return q.QueryRow(ctx, `select (select count(*) from reflections where round_id=$2),
		(select count(distinct m.user_id) from memberships m join users u on u.id=m.user_id where m.period_id=$1 and m.removed_at is null and u.kind='person' and u.disabled_at is null)`,
		rd.PeriodID, rd.ID).Scan(&rd.Submitted, &rd.Expected)
}

const reflectionCols = `f.id,f.round_id,u.id,u.display_name,f.answers,f.via,f.submitted_at,f.updated_at,
	coalesce((select array_agg(d.name order by d.name) from memberships m join divisions d on d.id=m.division_id where m.period_id=f.period_id and m.user_id=f.user_id and m.removed_at is null),'{}')`

func scanReflection(row pgx.Row) (api.Reflection, error) {
	var f api.Reflection
	var ans []byte
	err := row.Scan(&f.ID, &f.RoundID, &f.Author.ID, &f.Author.DisplayName, &ans, &f.Via, &f.SubmittedAt, &f.UpdatedAt, &f.Divisions)
	if err != nil {
		return f, err
	}
	f.SubmittedAt, f.UpdatedAt = f.SubmittedAt.UTC(), f.UpdatedAt.UTC()
	return f, json.Unmarshal(ans, &f.Answers)
}

func (s *Server) myReflection(ctx context.Context, q store.Querier, rd api.ReflectionRound, uid id.ID) (*api.Reflection, error) {
	f, err := scanReflection(q.QueryRow(ctx, `select `+reflectionCols+` from reflections f join users u on u.id=f.user_id where f.round_id=$1 and f.user_id=$2`, rd.ID, uid))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f.Editable = rd.Open
	return &f, nil
}

// reflectionOverview is what p sees of refleksi in a period.
func (s *Server) reflectionOverview(ctx context.Context, q store.Querier, p *principal, period api.Period) (api.ReflectionOverview, error) {
	out := api.ReflectionOverview{Rounds: []api.ReflectionRound{}, Notice: api.ReflectionNotice}
	role, err := s.reflectionRoleOf(ctx, q, p, period.ID)
	if err != nil {
		return out, err
	}
	if !role.member {
		return out, errForbidden
	}
	if out.Kaderisasi, err = s.kaderisasiDivision(ctx, q); err != nil {
		return out, err
	}
	out.CanManage, out.CanRead = role.manage() && period.Status != api.PeriodClosed, role.reads()
	rows, err := q.Query(ctx, `select `+reflectionRoundCols+` from reflection_rounds r join users u on u.id=r.created_by where r.period_id=$1 order by r.opens_at`, period.ID)
	if err != nil {
		return out, err
	}
	now := s.now()
	for rows.Next() {
		rd, err := scanRound(rows, now)
		if err != nil {
			rows.Close()
			return out, err
		}
		out.Rounds = append(out.Rounds, rd)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	for i := range out.Rounds {
		rd := &out.Rounds[i]
		if role.reads() {
			if err := s.reflectionCounts(ctx, q, rd); err != nil {
				return out, err
			}
		}
		if rd.Mine, err = s.myReflection(ctx, q, *rd, p.User.ID); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (s *Server) reflectionPeriod(r *http.Request, q store.Querier) (api.Period, error) {
	pid, err := pathID(r, "periodId")
	if err != nil {
		return api.Period{}, err
	}
	period, err := s.store.Period(r.Context(), q, pid, store.LockNone)
	return period, notFound(err, errNotFound)
}

func (s *Server) getReflections(w http.ResponseWriter, r *http.Request, p *principal) error {
	var out api.ReflectionOverview
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		period, err := s.reflectionPeriod(r, q)
		if err != nil {
			return err
		}
		out, err = s.reflectionOverview(r.Context(), q, p, period)
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// cleanQuestions checks a round's questions: 1 to 10, each 1–300
// characters, IDs unique (given ones kept, missing ones made q1, q2, …).
func cleanQuestions(in []api.ReflectionQuestion) ([]api.ReflectionQuestion, error) {
	if len(in) == 0 || len(in) > 10 {
		return nil, badRequest("Refleksi perlu 1 sampai 10 pertanyaan.")
	}
	out := make([]api.ReflectionQuestion, 0, len(in))
	seen := map[string]bool{}
	for i, qn := range in {
		t, err := text(qn.Text, fmt.Sprintf("pertanyaan %d", i+1), 1, 300)
		if err != nil {
			return nil, err
		}
		qid := strings.TrimSpace(qn.ID)
		if qid == "" || len(qid) > 20 {
			qid = fmt.Sprintf("q%d", i+1)
		}
		for seen[qid] {
			qid += "x"
		}
		seen[qid] = true
		out = append(out, api.ReflectionQuestion{ID: qid, Text: t})
	}
	return out, nil
}

func (s *Server) defaultQuestions(ctx context.Context, q store.Querier, kind string) ([]api.ReflectionQuestion, error) {
	var raw []byte
	col := "questions_awal"
	if kind == api.ReflectionAkhir {
		col = "questions_akhir"
	}
	err := q.QueryRow(ctx, `select `+col+` from reflection_settings where id`).Scan(&raw)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var qs []api.ReflectionQuestion
	if len(raw) > 0 {
		json.Unmarshal(raw, &qs)
	}
	if len(qs) == 0 {
		qs = slices.Clone(api.DefaultReflectionQuestions[kind])
	}
	return qs, nil
}

func (s *Server) createReflectionRound(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.ReflectionRoundRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Kind != api.ReflectionAwal && req.Kind != api.ReflectionAkhir {
		return badRequest("Jenis putaran refleksi: awal atau akhir.")
	}
	var out api.ReflectionRound
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx := r.Context()
		period, err := s.reflectionPeriod(r, q)
		if err != nil {
			return err
		}
		if period.Status == api.PeriodClosed {
			return errPeriodClosed
		}
		role, err := s.reflectionRoleOf(ctx, q, p, period.ID)
		if err != nil {
			return err
		}
		if !role.manage() {
			return errForbidden
		}
		now := s.now().UTC()
		opens := now
		if req.OpensAt != nil {
			opens = req.OpensAt.UTC()
		}
		closes := req.ClosesAt.UTC()
		if !closes.After(opens) || !closes.After(now) {
			return badRequest("Tenggat refleksi harus setelah waktu buka dan belum lewat.")
		}
		if closes.Sub(opens) > 92*24*time.Hour {
			return badRequest("Putaran refleksi paling lama 3 bulan.")
		}
		qs := req.Questions
		if len(qs) == 0 {
			if qs, err = s.defaultQuestions(ctx, q, req.Kind); err != nil {
				return err
			}
		}
		if qs, err = cleanQuestions(qs); err != nil {
			return err
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = "Refleksi " + req.Kind + " periode " + period.Label
		}
		if title, err = text(title, "judul", 1, 120); err != nil {
			return err
		}
		qb, _ := json.Marshal(qs)
		rid := id.New()
		_, err = q.Exec(ctx, `insert into reflection_rounds(id,period_id,kind,title,questions,opens_at,closes_at,time_zone,created_by,created_at,updated_at)
			values($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10)`, rid, period.ID, req.Kind, title, qb, opens, closes, period.TimeZone, p.User.ID, now)
		if isUniqueViolation(err) {
			return conflict("Putaran refleksi " + req.Kind + " untuk periode ini sudah ada. Ubah tenggatnya bila perlu.")
		}
		if err != nil {
			return err
		}
		if out, err = s.reflectionRound(ctx, q, rid, false); err != nil {
			return err
		}
		pid := period.ID
		return s.record(r, q, p, store.AuditEvent{Action: "reflection.round.create", PeriodID: &pid, TargetType: "reflection_round", TargetID: &rid,
			After: map[string]any{"kind": req.Kind, "closesAt": closes, "questions": len(qs)}})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Server) updateReflectionRound(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.ReflectionRoundUpdate
	if err := readJSON(r, &req); err != nil {
		return err
	}
	rid, err := pathID(r, "roundId")
	if err != nil {
		return err
	}
	var out api.ReflectionRound
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx := r.Context()
		rd, err := s.reflectionRound(ctx, q, rid, true)
		if err != nil {
			return err
		}
		period, err := s.store.Period(ctx, q, rd.PeriodID, store.LockNone)
		if err != nil {
			return err
		}
		role, err := s.reflectionRoleOf(ctx, q, p, period.ID)
		if err != nil {
			return err
		}
		if !role.member {
			return errNotFound
		}
		if !role.manage() {
			return errForbidden
		}
		if period.Status == api.PeriodClosed {
			return errPeriodClosed
		}
		now := s.now().UTC()
		title, qs, closes := rd.Title, rd.Questions, rd.ClosesAt
		if req.Title != nil {
			if title, err = text(*req.Title, "judul", 1, 120); err != nil {
				return err
			}
		}
		if req.Questions != nil {
			if qs, err = cleanQuestions(*req.Questions); err != nil {
				return err
			}
		}
		if req.ClosesAt != nil {
			closes = req.ClosesAt.UTC()
			if !closes.After(rd.OpensAt) || !closes.After(now) {
				return badRequest("Tenggat refleksi harus setelah waktu buka dan belum lewat.")
			}
		}
		if req.CloseNow {
			closes = now
			if !closes.After(rd.OpensAt) {
				closes = rd.OpensAt.Add(time.Second)
			}
		}
		qb, _ := json.Marshal(qs)
		bump := !closes.Equal(rd.ClosesAt)
		if _, err := q.Exec(ctx, `update reflection_rounds set title=$2,questions=$3,closes_at=$4,updated_at=$5,version=version+case when $6 then 1 else 0 end where id=$1`,
			rid, title, qb, closes, now, bump); err != nil {
			return err
		}
		if out, err = s.reflectionRound(ctx, q, rid, false); err != nil {
			return err
		}
		pid := period.ID
		return s.record(r, q, p, store.AuditEvent{Action: "reflection.round.update", PeriodID: &pid, TargetType: "reflection_round", TargetID: &rid,
			Before: map[string]any{"closesAt": rd.ClosesAt, "questions": len(rd.Questions)}, After: map[string]any{"closesAt": closes, "questions": len(qs), "closeNow": req.CloseNow}})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// submitReflection writes p's reflection of a round: new, or a change of
// their own while the round is open. Answers to questions the round does
// not have are refused; empty answers are left out; at least one is needed.
func (s *Server) submitReflection(r *http.Request, p *principal, rid id.ID, answers []api.ReflectionAnswer, via string) (api.Reflection, api.ReflectionRound, bool, error) {
	var out api.Reflection
	var rd api.ReflectionRound
	created := false
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx := r.Context()
		var err error
		if rd, err = s.reflectionRound(ctx, q, rid, true); err != nil {
			return err
		}
		period, err := s.store.Period(ctx, q, rd.PeriodID, store.LockNone)
		if err != nil {
			return err
		}
		role, err := s.reflectionRoleOf(ctx, q, p, period.ID)
		if err != nil {
			return err
		}
		if !role.member {
			return errNotFound
		}
		if period.Status == api.PeriodClosed {
			return errPeriodClosed
		}
		if !rd.Open {
			if s.now().Before(rd.OpensAt) {
				return conflict("Putaran refleksi ini belum dibuka.")
			}
			return conflict("Putaran refleksi ini sudah ditutup; jawaban tidak bisa diubah lagi.")
		}
		clean := []api.ReflectionAnswer{}
		seen := map[string]bool{}
		for _, a := range answers {
			qid := strings.TrimSpace(a.QuestionID)
			if !slices.ContainsFunc(rd.Questions, func(x api.ReflectionQuestion) bool { return x.ID == qid }) {
				return badRequest("Pertanyaan " + qid + " tidak ada di putaran ini. Pakai id pertanyaan dari putaran_refleksi_aktif.")
			}
			if seen[qid] {
				return badRequest("Pertanyaan " + qid + " dijawab dua kali.")
			}
			seen[qid] = true
			t := strings.TrimSpace(a.Text)
			if t == "" {
				continue
			}
			if utf8.RuneCountInString(t) > 4000 || strings.ContainsRune(t, 0) {
				return badRequest("Jawaban paling panjang 4000 karakter.")
			}
			clean = append(clean, api.ReflectionAnswer{QuestionID: qid, Text: t})
		}
		if len(clean) == 0 {
			return badRequest("Isi setidaknya satu jawaban.")
		}
		// Keep the round's order.
		slices.SortFunc(clean, func(a, b api.ReflectionAnswer) int {
			return slices.IndexFunc(rd.Questions, func(x api.ReflectionQuestion) bool { return x.ID == a.QuestionID }) -
				slices.IndexFunc(rd.Questions, func(x api.ReflectionQuestion) bool { return x.ID == b.QuestionID })
		})
		ab, _ := json.Marshal(clean)
		now := s.now().UTC()
		var fid id.ID
		err = q.QueryRow(ctx, `insert into reflections(id,round_id,period_id,user_id,answers,via,submitted_at,updated_at) values($1,$2,$3,$4,$5,$6,$7,$7)
			on conflict(round_id,user_id) do update set answers=excluded.answers,via=excluded.via,updated_at=excluded.updated_at,version=reflections.version+1
			returning id,(xmax=0)`, id.New(), rd.ID, rd.PeriodID, p.User.ID, ab, via, now).Scan(&fid, &created)
		if err != nil {
			return err
		}
		// Its private note of kind refleksi (#113): the writer's own copy.
		if err := s.reflectionNote(r, q, p, rd, rd.PeriodID, fid, clean); err != nil {
			return err
		}
		mine, err := s.myReflection(ctx, q, rd, p.User.ID)
		if err != nil || mine == nil {
			return errors.Join(err, errNotFound)
		}
		out = *mine
		pid := period.ID
		action := "reflection.update"
		if created {
			action = "reflection.submit"
		}
		// The audit keeps that it happened, not what was answered.
		return s.record(r, q, p, store.AuditEvent{Action: action, PeriodID: &pid, TargetType: "reflection", TargetID: &fid,
			After: map[string]any{"round": rd.ID, "answers": len(clean)}})
	})
	return out, rd, created, err
}

func (s *Server) putMyReflection(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.ReflectionSubmit
	if err := readJSON(r, &req); err != nil {
		return err
	}
	rid, err := pathID(r, "roundId")
	if err != nil {
		return err
	}
	out, _, created, err := s.submitReflection(r, p, rid, req.Answers, "")
	if err != nil {
		return err
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, out)
	return nil
}

// readableRound loads a round and checks that p reads reflections in it.
func (s *Server) readableRound(ctx context.Context, q store.Querier, p *principal, rid id.ID) (api.ReflectionRound, reflectionRole, error) {
	rd, err := s.reflectionRound(ctx, q, rid, false)
	if err != nil {
		return rd, reflectionRole{}, err
	}
	role, err := s.reflectionRoleOf(ctx, q, p, rd.PeriodID)
	if err != nil {
		return rd, role, err
	}
	if !role.member {
		return rd, role, errNotFound
	}
	if !role.reads() {
		return rd, role, errForbidden
	}
	return rd, role, nil
}

// readReflections returns the reflections of a round p may read, oldest
// first.
func (s *Server) readReflections(ctx context.Context, q store.Querier, p *principal, rid id.ID) (api.ReflectionRound, []api.Reflection, error) {
	rd, role, err := s.readableRound(ctx, q, p, rid)
	if err != nil {
		return rd, nil, err
	}
	sql := `select ` + reflectionCols + ` from reflections f join users u on u.id=f.user_id where f.round_id=$1`
	args := []any{rid}
	if !role.readsAll() {
		sql += ` and exists(select 1 from memberships m where m.period_id=f.period_id and m.user_id=f.user_id and m.removed_at is null and m.division_id=any($2))`
		args = append(args, role.kadivOf)
	}
	rows, err := q.Query(ctx, sql+` order by f.submitted_at,f.id`, args...)
	if err != nil {
		return rd, nil, err
	}
	defer rows.Close()
	out := []api.Reflection{}
	for rows.Next() {
		f, err := scanReflection(rows)
		if err != nil {
			return rd, nil, err
		}
		f.Editable = f.Author.ID == p.User.ID && rd.Open
		out = append(out, f)
	}
	return rd, out, rows.Err()
}

func (s *Server) listReflections(w http.ResponseWriter, r *http.Request, p *principal) error {
	rid, err := pathID(r, "roundId")
	if err != nil {
		return err
	}
	var out []api.Reflection
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		_, out, err = s.readReflections(r.Context(), q, p, rid)
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Reflection]{Items: out})
	return nil
}

// recap is who has and has not filled a round, of the members p may see:
// all for Kaderisasi and BPH, their division's for a kadiv.
func (s *Server) recap(ctx context.Context, q store.Querier, p *principal, rid id.ID) (api.ReflectionRecap, error) {
	var out api.ReflectionRecap
	rd, role, err := s.readableRound(ctx, q, p, rid)
	if err != nil {
		return out, err
	}
	if err := s.reflectionCounts(ctx, q, &rd); err != nil {
		return out, err
	}
	out.Round = rd
	sql := reflectionExpected
	args := []any{rd.PeriodID, rd.ID}
	if !role.readsAll() {
		sql += ` and u.id in (select user_id from memberships where period_id=$1 and removed_at is null and division_id=any($3))`
		args = append(args, role.kadivOf)
	}
	rows, err := q.Query(ctx, `with e as (`+sql+` group by u.id,u.display_name) select e.*,f.id,f.submitted_at from e left join reflections f on f.round_id=$2 and f.user_id=e.id
		order by f.submitted_at is not null,e.display_name,e.id`, args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.People = []api.ReflectionRecapEntry{}
	for rows.Next() {
		var e api.ReflectionRecapEntry
		if err := rows.Scan(&e.Person.ID, &e.Person.DisplayName, &e.Divisions, &e.ReflectionID, &e.SubmittedAt); err != nil {
			return out, err
		}
		if e.SubmittedAt != nil {
			t := e.SubmittedAt.UTC()
			e.SubmittedAt = &t
			out.Submitted++
		}
		out.People = append(out.People, e)
	}
	out.Total = len(out.People)
	return out, rows.Err()
}

func (s *Server) reflectionRecap(w http.ResponseWriter, r *http.Request, p *principal) error {
	rid, err := pathID(r, "roundId")
	if err != nil {
		return err
	}
	var out api.ReflectionRecap
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		out, err = s.recap(r.Context(), q, p, rid)
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) reflectionSettings(ctx context.Context, q store.Querier) (api.ReflectionSettings, error) {
	var out api.ReflectionSettings
	var awal, akhir []byte
	err := q.QueryRow(ctx, `select kaderisasi_division_id,questions_awal,questions_akhir from reflection_settings where id`).Scan(&out.KaderisasiDivisionID, &awal, &akhir)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	json.Unmarshal(awal, &out.QuestionsAwal)
	json.Unmarshal(akhir, &out.QuestionsAkhir)
	if len(out.QuestionsAwal) == 0 {
		out.QuestionsAwal = slices.Clone(api.DefaultReflectionQuestions[api.ReflectionAwal])
	}
	if len(out.QuestionsAkhir) == 0 {
		out.QuestionsAkhir = slices.Clone(api.DefaultReflectionQuestions[api.ReflectionAkhir])
	}
	out.Kaderisasi, err = s.kaderisasiDivision(ctx, q)
	return out, err
}

// settingsManager: the admin, or Kaderisasi/BPH of an active period.
func (s *Server) reflectionSettingsRole(ctx context.Context, q store.Querier, p *principal) (bool, error) {
	if p.admin() {
		return false, nil
	}
	rows, err := q.Query(ctx, `select id from periods where status='active'`)
	if err != nil {
		return false, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[id.ID])
	if err != nil {
		return false, err
	}
	for _, pid := range ids {
		role, err := s.reflectionRoleOf(ctx, q, p, pid)
		if err != nil {
			return false, err
		}
		if role.manage() {
			return true, nil
		}
	}
	return false, nil
}

func (s *Server) getReflectionSettings(w http.ResponseWriter, r *http.Request, p *principal) error {
	var out api.ReflectionSettings
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		manager, err := s.reflectionSettingsRole(r.Context(), q, p)
		if err != nil {
			return err
		}
		if !p.admin() && !manager {
			return errForbidden
		}
		out, err = s.reflectionSettings(r.Context(), q)
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) putReflectionSettings(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.ReflectionSettingsUpdate
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var out api.ReflectionSettings
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx := r.Context()
		manager, err := s.reflectionSettingsRole(ctx, q, p)
		if err != nil {
			return err
		}
		// Which division is Kaderisasi: the admin. The questions: Kaderisasi
		// and BPH.
		if req.KaderisasiDivisionID != nil && !p.admin() || (req.QuestionsAwal != nil || req.QuestionsAkhir != nil) && !manager {
			return errForbidden
		}
		if _, err := q.Exec(ctx, `insert into reflection_settings(id) values(true) on conflict do nothing`); err != nil {
			return err
		}
		now := s.now().UTC()
		if req.KaderisasiDivisionID != nil {
			var div *id.ID
			if *req.KaderisasiDivisionID != id.Nil {
				var ok bool
				if err := q.QueryRow(ctx, `select exists(select 1 from divisions where id=$1)`, *req.KaderisasiDivisionID).Scan(&ok); err != nil {
					return err
				}
				if !ok {
					return badRequest("Divisi tidak ditemukan.")
				}
				div = req.KaderisasiDivisionID
			}
			if _, err := q.Exec(ctx, `update reflection_settings set kaderisasi_division_id=$1,updated_by=$2,updated_at=$3 where id`, div, p.User.ID, now); err != nil {
				return err
			}
		}
		for col, qs := range map[string]*[]api.ReflectionQuestion{"questions_awal": req.QuestionsAwal, "questions_akhir": req.QuestionsAkhir} {
			if qs == nil {
				continue
			}
			clean, err := cleanQuestions(*qs)
			if err != nil {
				return err
			}
			b, _ := json.Marshal(clean)
			if _, err := q.Exec(ctx, `update reflection_settings set `+col+`=$1,updated_by=$2,updated_at=$3 where id`, b, p.User.ID, now); err != nil {
				return err
			}
		}
		if out, err = s.reflectionSettings(ctx, q); err != nil {
			return err
		}
		return s.record(r, q, p, store.AuditEvent{Action: "reflection.settings", TargetType: "reflection_settings",
			After: map[string]any{"kaderisasi": out.KaderisasiDivisionID, "questions": req.QuestionsAwal != nil || req.QuestionsAkhir != nil}})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// reflectionReminderSources plans the reminders of open rounds for the
// scheduler: when a round opens, to every member; one day before it
// closes (and on its last day when it is shorter), to those who have not
// filled. Recipients are taken when the event is made, so one who fills
// later is skipped by deliveryVisible.
func (s *Server) scheduleReflections(ctx context.Context, q store.Querier, now time.Time) error {
	rows, err := q.Query(ctx, `select r.id,r.title,r.time_zone,r.opens_at,r.closes_at,r.version,r.period_id from reflection_rounds r join periods p on p.id=r.period_id
		where p.status<>'closed' and r.closes_at>$1 and r.opens_at<=$2`, now, now.Add(48*time.Hour))
	if err != nil {
		return err
	}
	type round struct {
		id, period    id.ID
		title, zone   string
		opens, closes time.Time
		version       int64
	}
	var rounds []round
	for rows.Next() {
		var rd round
		if err := rows.Scan(&rd.id, &rd.title, &rd.zone, &rd.opens, &rd.closes, &rd.version, &rd.period); err != nil {
			rows.Close()
			return err
		}
		rounds = append(rounds, rd)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, rd := range rounds {
		for _, sl := range reflectionSlots(rd.opens, rd.closes) {
			// A slot is made once it is due, never backfilled for long.
			if sl.at.After(now) || now.Sub(sl.at) > 6*time.Hour {
				continue
			}
			rows, err := q.Query(ctx, `select distinct u.id from memberships m join users u on u.id=m.user_id where m.period_id=$1 and m.removed_at is null and u.kind='person' and u.disabled_at is null
				and not exists(select 1 from reflections f where f.round_id=$2 and f.user_id=u.id) order by u.id`, rd.period, rd.id)
			if err != nil {
				return err
			}
			recipients, err := pgx.CollectRows(rows, pgx.RowTo[id.ID])
			if err != nil {
				return err
			}
			if len(recipients) == 0 {
				continue
			}
			key := fmt.Sprintf("reflection:%s:%d:%s", rd.id, rd.version, sl.stage)
			message := deliveryMessage{Key: "reminder", Args: []string{sl.body(rd.title)}}
			if err := s.enqueue(ctx, q, key, "reflection", rd.id, rd.version, nil, rd.title, sl.body(rd.title), rd.zone, sl.at, recipients, []string{"device"}, message); err != nil {
				return err
			}
		}
	}
	return nil
}

type reflectionSlot struct {
	stage string
	at    time.Time
}

func (sl reflectionSlot) body(title string) string {
	if sl.stage == "open" {
		return "Refleksi dibuka: " + title + ". Isi sebelum tenggat."
	}
	return "Refleksi ditutup besok: " + title + ". Kamu belum mengisi."
}

// reflectionSlots: at opening, and 24 hours before closing when that is
// at least 12 hours after opening.
func reflectionSlots(opens, closes time.Time) []reflectionSlot {
	out := []reflectionSlot{{stage: "open", at: opens}}
	if last := closes.Add(-24 * time.Hour); last.Sub(opens) >= 12*time.Hour {
		out = append(out, reflectionSlot{stage: "h-1", at: last})
	}
	return out
}

// reflectionDeliveryVisible: a reflection reminder shows while the round
// is open and the member has not filled it.
func reflectionDeliveryVisible(ctx context.Context, q store.Querier, now time.Time, uid, rid id.ID) bool {
	var ok bool
	err := q.QueryRow(ctx, `select exists(select 1 from reflection_rounds r where r.id=$1 and r.opens_at<=$3 and r.closes_at>$3
		and not exists(select 1 from reflections f where f.round_id=r.id and f.user_id=$2))`, rid, uid, now).Scan(&ok)
	return err == nil && ok
}

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}
