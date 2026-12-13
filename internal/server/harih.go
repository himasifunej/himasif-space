package server

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
	"github.com/jackc/pgx/v5"
)

// List hari-H (#114): a division's checklist for a proker or event, in two
// parts (persiapan, beres-beres pulang). Only the division's members read
// and change it: not the admin, not a BPH monitor, not another division.
// Checking is shared and live (realtime triggers of 0048) and idempotent,
// so two phones checking the same item at once both succeed and the first
// one is kept as who checked it. A phone without connection queues the
// check (offline kind "harih.check").

const harihMaxItems = 300

func (s *Server) harihRoutes(mux *http.ServeMux) {
	div := "/api/periods/{periodId}/divisions/{divisionId}"
	mux.Handle("GET "+div+"/harih", s.handle(s.listHariH))
	mux.Handle("POST "+div+"/harih", s.handle(s.createHariH))
	mux.Handle("GET /api/harih/{listId}", s.handle(s.getHariH))
	mux.Handle("PATCH /api/harih/{listId}", s.handle(s.updateHariH))
	mux.Handle("POST /api/harih/{listId}/items", s.handle(s.addHariHItems))
	mux.Handle("PATCH /api/harih-items/{itemId}", s.handle(s.updateHariHItem))
	mux.Handle("DELETE /api/harih-items/{itemId}", s.handle(s.deleteHariHItem))
	mux.Handle("POST /api/harih-items/{itemId}/check", s.handle(s.checkHariHItem))
}

// harihMember reports whether p is a member of the division in the period.
func harihMember(ctx context.Context, q store.Querier, p *principal, periodID, divisionID id.ID) (bool, error) {
	if p.admin() {
		return false, nil
	}
	var ok bool
	err := q.QueryRow(ctx, `select exists(select 1 from memberships where period_id=$1 and division_id=$2 and user_id=$3 and removed_at is null)`,
		periodID, divisionID, p.User.ID).Scan(&ok)
	return ok, err
}

// harihScope checks that p may use the lists of a division in a period;
// write also needs the period to be open.
func (s *Server) harihScope(ctx context.Context, q store.Querier, p *principal, periodID, divisionID id.ID, write bool) error {
	period, err := s.store.Period(ctx, q, periodID, store.LockNone)
	if err != nil {
		return notFound(err, errNotFound)
	}
	ok, err := harihMember(ctx, q, p, periodID, divisionID)
	if err != nil {
		return err
	}
	if !ok {
		return errNotFound
	}
	if write && period.Status == api.PeriodClosed {
		return errPeriodClosed
	}
	return nil
}

const harihListCols = `l.id,l.period_id,l.division_id,l.title,l.proker,l.event_on,l.meeting_id,l.copied_from,u.id,u.display_name,l.created_at,l.updated_at,l.archived_at is not null,
	(select count(*) from harih_items i where i.list_id=l.id),(select count(*) from harih_items i where i.list_id=l.id and i.checked_at is not null),l.note_id`

func scanHariHList(row pgx.Row) (api.HariHList, error) {
	var l api.HariHList
	var ev *timeutil.Date
	err := row.Scan(&l.ID, &l.PeriodID, &l.DivisionID, &l.Title, &l.Proker, &ev, &l.MeetingID, &l.CopiedFrom, &l.CreatedBy.ID, &l.CreatedBy.DisplayName,
		&l.CreatedAt, &l.UpdatedAt, &l.Archived, &l.Total, &l.Checked, &l.NoteID)
	l.EventOn = ev
	l.CreatedAt, l.UpdatedAt = l.CreatedAt.UTC(), l.UpdatedAt.UTC()
	return l, err
}

func (s *Server) harihList(ctx context.Context, q store.Querier, lid id.ID, lock bool) (api.HariHList, error) {
	sql := `select ` + harihListCols + ` from harih_lists l join users u on u.id=l.created_by where l.id=$1`
	if lock {
		sql += ` for update of l`
	}
	l, err := scanHariHList(q.QueryRow(ctx, sql, lid))
	if errors.Is(err, pgx.ErrNoRows) {
		return l, errNotFound
	}
	return l, err
}

func (s *Server) harihItems(ctx context.Context, q store.Querier, lid id.ID) ([]api.HariHItem, error) {
	rows, err := q.Query(ctx, `select i.id,i.section,i.text,coalesce(i.quantity,0),o.id,o.display_name,i.owner_name,c.id,c.display_name,i.pic_name,i.position,i.checked_at,k.id,k.display_name
		from harih_items i left join users o on o.id=i.owner_id left join users c on c.id=i.pic_id left join users k on k.id=i.checked_by
		where i.list_id=$1 order by i.section='pulang',i.position,i.id`, lid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []api.HariHItem{}
	for rows.Next() {
		var it api.HariHItem
		var oid, cid, kid *id.ID
		var oname, cname, kname *string
		if err := rows.Scan(&it.ID, &it.Section, &it.Text, &it.Quantity, &oid, &oname, &it.OwnerName, &cid, &cname, &it.PICName, &it.Position, &it.CheckedAt, &kid, &kname); err != nil {
			return nil, err
		}
		it.Owner, it.PIC, it.CheckedBy = personRef(oid, oname), personRef(cid, cname), personRef(kid, kname)
		if it.CheckedAt != nil {
			t := it.CheckedAt.UTC()
			it.CheckedAt = &t
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func personRef(uid *id.ID, name *string) *api.PersonRef {
	if uid == nil || name == nil {
		return nil
	}
	return &api.PersonRef{ID: *uid, DisplayName: *name}
}

// readHariH loads a list with its items after checking p's access.
func (s *Server) readHariH(ctx context.Context, q store.Querier, p *principal, lid id.ID, write bool) (api.HariHList, error) {
	l, err := s.harihList(ctx, q, lid, write)
	if err != nil {
		return l, err
	}
	if err := s.harihScope(ctx, q, p, l.PeriodID, l.DivisionID, write); err != nil {
		return l, err
	}
	l.Items, err = s.harihItems(ctx, q, lid)
	return l, err
}

func (s *Server) harihDivisionLists(ctx context.Context, q store.Querier, p *principal, periodID, divisionID id.ID, archived bool) ([]api.HariHList, error) {
	if err := s.harihScope(ctx, q, p, periodID, divisionID, false); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `select `+harihListCols+` from harih_lists l join users u on u.id=l.created_by
		where l.period_id=$1 and l.division_id=$2 and ($3 or l.archived_at is null) order by l.event_on desc nulls last,l.created_at desc`, periodID, divisionID, archived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []api.HariHList{}
	for rows.Next() {
		l, err := scanHariHList(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func scopeIDs(r *http.Request) (id.ID, id.ID, error) {
	pid, err := pathID(r, "periodId")
	if err != nil {
		return pid, pid, err
	}
	did, err := pathID(r, "divisionId")
	return pid, did, err
}

func (s *Server) listHariH(w http.ResponseWriter, r *http.Request, p *principal) error {
	pid, did, err := scopeIDs(r)
	if err != nil {
		return err
	}
	var out []api.HariHList
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		out, err = s.harihDivisionLists(r.Context(), q, p, pid, did, r.URL.Query().Get("archived") == "1")
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.HariHList]{Items: out})
	return nil
}

// cleanHariHItem checks one item and resolves its people: a member ID must
// be a member of the division; a free name ("Bagas", "sekret") is kept as
// written.
func cleanHariHItem(ctx context.Context, q store.Querier, periodID, divisionID id.ID, in api.HariHItemRequest) (api.HariHItemRequest, error) {
	in.Section = strings.ToLower(strings.TrimSpace(in.Section))
	switch in.Section {
	case "", api.HariHPersiapan:
		in.Section = api.HariHPersiapan
	case api.HariHPulang, "beres-beres", "beres", "pulang/beres-beres":
		in.Section = api.HariHPulang
	default:
		return in, badRequest("Bagian item: persiapan atau pulang.")
	}
	var err error
	if in.Text, err = text(in.Text, "nama barang", 1, 200); err != nil {
		return in, err
	}
	if in.Quantity < 0 || in.Quantity > 10000 {
		return in, badRequest("Jumlah 1–10000, atau kosong.")
	}
	if in.OwnerName, err = text(in.OwnerName, "milik siapa", 0, 80); err != nil {
		return in, err
	}
	if in.PICName, err = text(in.PICName, "PIC atau pembawa", 0, 80); err != nil {
		return in, err
	}
	for _, uid := range []*id.ID{in.OwnerID, in.PICID} {
		if uid == nil || *uid == id.Nil {
			continue
		}
		var ok bool
		if err := q.QueryRow(ctx, `select exists(select 1 from memberships where period_id=$1 and division_id=$2 and user_id=$3 and removed_at is null)`, periodID, divisionID, *uid).Scan(&ok); err != nil {
			return in, err
		}
		if !ok {
			return in, badRequest("Orang yang dipilih bukan anggota divisi ini; tulis namanya saja.")
		}
	}
	if in.OwnerID != nil && *in.OwnerID == id.Nil {
		in.OwnerID = nil
	}
	if in.PICID != nil && *in.PICID == id.Nil {
		in.PICID = nil
	}
	return in, nil
}

// insertHariHItems appends items to a list, after the last of their part.
func (s *Server) insertHariHItems(ctx context.Context, q store.Querier, p *principal, l api.HariHList, items []api.HariHItemRequest) ([]id.ID, error) {
	var count int
	if err := q.QueryRow(ctx, `select count(*) from harih_items where list_id=$1`, l.ID).Scan(&count); err != nil {
		return nil, err
	}
	if count+len(items) > harihMaxItems {
		return nil, badRequest("Satu list hari-H paling banyak 300 item.")
	}
	ids := []id.ID{}
	now := s.now().UTC()
	for _, in := range items {
		it, err := cleanHariHItem(ctx, q, l.PeriodID, l.DivisionID, in)
		if err != nil {
			return nil, err
		}
		var qty *int
		if it.Quantity > 0 {
			qty = &it.Quantity
		}
		iid := id.New()
		if _, err := q.Exec(ctx, `insert into harih_items(id,list_id,section,text,quantity,owner_id,owner_name,pic_id,pic_name,position,created_by,created_at,updated_at)
			values($1,$2,$3,$4,$5,$6,$7,$8,$9,(select coalesce(max(position),0)+1 from harih_items where list_id=$2 and section=$3),$10,$11,$11)`,
			iid, l.ID, it.Section, it.Text, qty, it.OwnerID, it.OwnerName, it.PICID, it.PICName, p.User.ID, now); err != nil {
			return nil, err
		}
		ids = append(ids, iid)
	}
	if len(ids) > 0 {
		if _, err := q.Exec(ctx, `update harih_lists set updated_at=$2 where id=$1`, l.ID, now); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// createHariHList makes a list for a division; with CopyFrom it copies
// the items of an earlier list of the same division, unchecked.
func (s *Server) createHariHList(ctx context.Context, r *http.Request, q store.Querier, p *principal, periodID, divisionID id.ID, req api.HariHListRequest) (api.HariHList, error) {
	var out api.HariHList
	if err := s.harihScope(ctx, q, p, periodID, divisionID, true); err != nil {
		return out, err
	}
	title, err := text(req.Title, "judul list", 1, 120)
	if err != nil {
		return out, err
	}
	proker, err := text(req.Proker, "proker", 0, 80)
	if err != nil {
		return out, err
	}
	if req.MeetingID != nil {
		var ok bool
		if err := q.QueryRow(ctx, `select exists(select 1 from meetings m join space_divisions sd on sd.space_id=m.space_id where m.id=$1 and m.period_id=$2 and sd.division_id=$3)`,
			*req.MeetingID, periodID, divisionID).Scan(&ok); err != nil {
			return out, err
		}
		if !ok {
			return out, badRequest("Rapat atau acara itu bukan milik divisi ini.")
		}
	}
	var copied []api.HariHItemRequest
	if req.CopyFrom != nil {
		src, err := s.harihList(ctx, q, *req.CopyFrom, false)
		if err != nil || src.DivisionID != divisionID {
			return out, badRequest("List yang disalin tidak ditemukan di divisi ini.")
		}
		if err := s.harihScope(ctx, q, p, src.PeriodID, src.DivisionID, false); err != nil {
			return out, badRequest("List yang disalin tidak ditemukan di divisi ini.")
		}
		items, err := s.harihItems(ctx, q, src.ID)
		if err != nil {
			return out, err
		}
		for _, it := range items {
			c := api.HariHItemRequest{Section: it.Section, Text: it.Text, Quantity: it.Quantity, OwnerName: it.OwnerName, PICName: it.PICName}
			// People of another period may not be members now: keep names.
			if it.Owner != nil {
				if src.PeriodID == periodID {
					c.OwnerID = &it.Owner.ID
				} else if c.OwnerName == "" {
					c.OwnerName = it.Owner.DisplayName
				}
			}
			if it.PIC != nil {
				if src.PeriodID == periodID {
					c.PICID = &it.PIC.ID
				} else if c.PICName == "" {
					c.PICName = it.PIC.DisplayName
				}
			}
			copied = append(copied, c)
		}
		if proker == "" {
			proker = src.Proker
		}
	}
	lid := id.New()
	now := s.now().UTC()
	if _, err := q.Exec(ctx, `insert into harih_lists(id,period_id,division_id,title,proker,event_on,meeting_id,copied_from,created_by,created_at,updated_at)
		values($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10)`, lid, periodID, divisionID, title, proker, req.EventOn, req.MeetingID, req.CopyFrom, p.User.ID, now); err != nil {
		return out, err
	}
	l, err := s.harihList(ctx, q, lid, false)
	if err != nil {
		return out, err
	}
	if _, err := s.insertHariHItems(ctx, q, p, l, append(copied, req.Items...)); err != nil {
		return out, err
	}
	// Its note of kind list_hari_h among the division's notes (#113).
	if err := s.harihNote(r, q, p, l, periodID, divisionID); err != nil {
		return out, err
	}
	if out, err = s.readHariH(ctx, q, p, lid, false); err != nil {
		return out, err
	}
	pid, did := periodID, divisionID
	return out, s.record(r, q, p, store.AuditEvent{Action: "harih.create", PeriodID: &pid, ScopeType: "division", ScopeID: &did, TargetType: "harih_list", TargetID: &lid,
		After: map[string]any{"title": title, "proker": proker, "copiedFrom": req.CopyFrom, "items": len(out.Items)}})
}

func (s *Server) createHariH(w http.ResponseWriter, r *http.Request, p *principal) error {
	pid, did, err := scopeIDs(r)
	if err != nil {
		return err
	}
	var req api.HariHListRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var out api.HariHList
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		out, err = s.createHariHList(r.Context(), r, q, p, pid, did, req)
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Server) getHariH(w http.ResponseWriter, r *http.Request, p *principal) error {
	lid, err := pathID(r, "listId")
	if err != nil {
		return err
	}
	var out api.HariHList
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		out, err = s.readHariH(r.Context(), q, p, lid, false)
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) updateHariH(w http.ResponseWriter, r *http.Request, p *principal) error {
	lid, err := pathID(r, "listId")
	if err != nil {
		return err
	}
	var req api.HariHListUpdate
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var out api.HariHList
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx := r.Context()
		l, err := s.readHariH(ctx, q, p, lid, true)
		if err != nil {
			return err
		}
		title, proker, ev := l.Title, l.Proker, l.EventOn
		if req.Title != nil {
			if title, err = text(*req.Title, "judul list", 1, 120); err != nil {
				return err
			}
		}
		if req.Proker != nil {
			if proker, err = text(*req.Proker, "proker", 0, 80); err != nil {
				return err
			}
		}
		if req.EventOn != nil {
			ev = req.EventOn
			if ev.IsZero() {
				ev = nil
			}
		}
		archived := l.Archived
		if req.Archived != nil {
			archived = *req.Archived
		}
		if _, err := q.Exec(ctx, `update harih_lists set title=$2,proker=$3,event_on=$4,updated_at=$5,
			archived_at=case when $6 then coalesce(archived_at,$5) else null end where id=$1`, lid, title, proker, ev, s.now().UTC(), archived); err != nil {
			return err
		}
		if out, err = s.readHariH(ctx, q, p, lid, false); err != nil {
			return err
		}
		pid := l.PeriodID
		return s.record(r, q, p, store.AuditEvent{Action: "harih.update", PeriodID: &pid, TargetType: "harih_list", TargetID: &lid,
			After: map[string]any{"title": title, "proker": proker, "archived": archived}})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// addItems appends items to a list p may change.
func (s *Server) addItems(r *http.Request, p *principal, lid id.ID, items []api.HariHItemRequest) (api.HariHList, []id.ID, error) {
	var out api.HariHList
	var ids []id.ID
	if len(items) == 0 {
		return out, nil, badRequest("Tambahkan setidaknya satu item.")
	}
	if len(items) > 100 {
		return out, nil, badRequest("Paling banyak 100 item sekaligus.")
	}
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx := r.Context()
		l, err := s.readHariH(ctx, q, p, lid, true)
		if err != nil {
			return err
		}
		if l.Archived {
			return conflict("List ini sudah diarsipkan.")
		}
		if ids, err = s.insertHariHItems(ctx, q, p, l, items); err != nil {
			return err
		}
		if out, err = s.readHariH(ctx, q, p, lid, false); err != nil {
			return err
		}
		pid := l.PeriodID
		return s.record(r, q, p, store.AuditEvent{Action: "harih.items.add", PeriodID: &pid, TargetType: "harih_list", TargetID: &lid, After: map[string]any{"items": len(ids)}})
	})
	return out, ids, err
}

func (s *Server) addHariHItems(w http.ResponseWriter, r *http.Request, p *principal) error {
	lid, err := pathID(r, "listId")
	if err != nil {
		return err
	}
	var req api.HariHItemsRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	out, _, err := s.addItems(r, p, lid, req.Items)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// withHariHItem runs fn on an item of a list p may change.
func (s *Server) withHariHItem(r *http.Request, p *principal, fn func(q store.Querier, l api.HariHList, iid id.ID) error) (api.HariHList, error) {
	iid, err := pathID(r, "itemId")
	if err != nil {
		return api.HariHList{}, err
	}
	return s.withHariHItemID(r, p, iid, fn)
}

func (s *Server) withHariHItemID(r *http.Request, p *principal, iid id.ID, fn func(q store.Querier, l api.HariHList, iid id.ID) error) (api.HariHList, error) {
	var out api.HariHList
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx := r.Context()
		var lid id.ID
		err := q.QueryRow(ctx, `select list_id from harih_items where id=$1`, iid).Scan(&lid)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		l, err := s.harihList(ctx, q, lid, false)
		if err != nil {
			return err
		}
		if err := s.harihScope(ctx, q, p, l.PeriodID, l.DivisionID, true); err != nil {
			return err
		}
		if err := fn(q, l, iid); err != nil {
			return err
		}
		out, err = s.readHariH(ctx, q, p, lid, false)
		return err
	})
	return out, err
}

func (s *Server) updateHariHItem(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.HariHItemRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	out, err := s.withHariHItem(r, p, func(q store.Querier, l api.HariHList, iid id.ID) error {
		it, err := cleanHariHItem(r.Context(), q, l.PeriodID, l.DivisionID, req)
		if err != nil {
			return err
		}
		var qty *int
		if it.Quantity > 0 {
			qty = &it.Quantity
		}
		if _, err := q.Exec(r.Context(), `update harih_items set section=$2,text=$3,quantity=$4,owner_id=$5,owner_name=$6,pic_id=$7,pic_name=$8,updated_at=$9 where id=$1`,
			iid, it.Section, it.Text, qty, it.OwnerID, it.OwnerName, it.PICID, it.PICName, s.now().UTC()); err != nil {
			return err
		}
		pid := l.PeriodID
		return s.record(r, q, p, store.AuditEvent{Action: "harih.item.update", PeriodID: &pid, TargetType: "harih_item", TargetID: &iid, After: map[string]any{"text": it.Text}})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) deleteHariHItem(w http.ResponseWriter, r *http.Request, p *principal) error {
	out, err := s.withHariHItem(r, p, func(q store.Querier, l api.HariHList, iid id.ID) error {
		if _, err := q.Exec(r.Context(), `delete from harih_items where id=$1`, iid); err != nil {
			return err
		}
		pid := l.PeriodID
		return s.record(r, q, p, store.AuditEvent{Action: "harih.item.delete", PeriodID: &pid, TargetType: "harih_item", TargetID: &iid})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// setHariHChecked checks or unchecks an item. Checking an item already
// checked keeps who checked it first; it is not an error, so two phones
// checking at once both succeed.
func (s *Server) setHariHChecked(r *http.Request, q store.Querier, p *principal, l api.HariHList, iid id.ID, checked bool) error {
	now := s.now().UTC()
	if checked {
		ct, err := q.Exec(r.Context(), `update harih_items set checked_at=$2,checked_by=$3,updated_at=$2 where id=$1 and checked_at is null`, iid, now, p.User.ID)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return nil
		}
	} else {
		ct, err := q.Exec(r.Context(), `update harih_items set checked_at=null,checked_by=null,updated_at=$2 where id=$1 and checked_at is not null`, iid, now)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return nil
		}
	}
	pid := l.PeriodID
	return s.record(r, q, p, store.AuditEvent{Action: "harih.item.check", PeriodID: &pid, TargetType: "harih_item", TargetID: &iid, After: map[string]any{"checked": checked}})
}

func (s *Server) checkHariHItem(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.HariHCheck
	if err := readJSON(r, &req); err != nil {
		return err
	}
	out, err := s.withHariHItem(r, p, func(q store.Querier, l api.HariHList, iid id.ID) error {
		return s.setHariHChecked(r, q, p, l, iid, req.Checked)
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// syncOfflineHariH applies a check queued on a device without connection:
// Action "check" or "uncheck", TargetID the item. Checks are idempotent,
// so a replay or a check someone else made first is not a conflict.
func (s *Server) syncOfflineHariH(r *http.Request, p *principal, req api.OfflineMutation, out *api.OfflineResult) error {
	if req.Action != "check" && req.Action != "uncheck" {
		return badRequest("Antrean hari-H hanya mendukung centang dan batal centang.")
	}
	l, err := s.withHariHItemID(r, p, req.TargetID, func(q store.Querier, l api.HariHList, iid id.ID) error {
		done, err := s.offlineReceipt(r, q, p, req, out)
		if err != nil || done {
			return err
		}
		if err := s.setHariHChecked(r, q, p, l, iid, req.Action == "check"); err != nil {
			return err
		}
		return s.saveOfflineReceipt(r, q, p, req, *out)
	})
	if err != nil {
		return err
	}
	out.HariH = &l
	return nil
}
