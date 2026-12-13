package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/himasifunej/himasif-space/internal/ai"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// MCP tools of the hari-H list (#114). The AI works in the divisions its
// member belongs to in the running periods, nowhere else.

func init() {
	registerMCPTool(ai.BuatListHariH, (*Server).mcpBuatListHariH)
	registerMCPTool(ai.TambahItemList, (*Server).mcpTambahItemList)
	registerMCPTool(ai.CentangItem, (*Server).mcpCentangItem)
	registerMCPTool(ai.LihatList, (*Server).mcpLihatList)
}

type aiDivision struct {
	period id.ID
	div    api.Division
}

// aiDivisions are the member's divisions in the running periods.
func (s *Server) aiDivisions(ctx context.Context, q store.Querier, p *principal) ([]aiDivision, error) {
	rows, err := q.Query(ctx, `select m.period_id,d.id,d.slug,d.name from memberships m join divisions d on d.id=m.division_id join periods p on p.id=m.period_id
		where m.user_id=$1 and m.removed_at is null and p.status='active' order by p.starts_on desc,d.name`, p.User.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []aiDivision
	for rows.Next() {
		var d aiDivision
		if err := rows.Scan(&d.period, &d.div.ID, &d.div.Slug, &d.div.Name); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// aiLists are the open lists of the member's divisions.
func (s *Server) aiLists(ctx context.Context, q store.Querier, p *principal) ([]api.HariHList, map[id.ID]string, error) {
	divs, err := s.aiDivisions(ctx, q, p)
	if err != nil {
		return nil, nil, err
	}
	names := map[id.ID]string{}
	out := []api.HariHList{}
	for _, d := range divs {
		names[d.div.ID] = d.div.Name
		ls, err := s.harihDivisionLists(ctx, q, p, d.period, d.div.ID, false)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, ls...)
	}
	return out, names, nil
}

// aiPickList finds a list by ID or by title (exact, then the only one that
// contains the words).
func aiPickList(lists []api.HariHList, want string) (api.HariHList, error) {
	want = strings.TrimSpace(want)
	if want == "" {
		if len(lists) == 1 {
			return lists[0], nil
		}
		return api.HariHList{}, badRequest("Sebutkan list yang dimaksud (id atau judul dari lihat_list).")
	}
	low := strings.ToLower(want)
	var hits []api.HariHList
	for _, l := range lists {
		if l.ID.String() == want || strings.EqualFold(l.Title, want) {
			return l, nil
		}
		if strings.Contains(strings.ToLower(l.Title), low) || strings.EqualFold(l.Proker, want) {
			hits = append(hits, l)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return api.HariHList{}, badRequest("List \"" + want + "\" tidak ditemukan di divisimu.")
	}
	names := []string{}
	for _, h := range hits {
		names = append(names, "\""+h.Title+"\"")
	}
	return api.HariHList{}, badRequest("Ada beberapa list yang cocok: " + strings.Join(names, ", ") + ". Sebutkan yang mana.")
}

type aiItemIn struct {
	Bagian string `json:"bagian"`
	Teks   string `json:"teks"`
	Jumlah int    `json:"jumlah"`
	Milik  string `json:"milik"`
	PIC    string `json:"pic"`
}

func (in aiItemIn) request() api.HariHItemRequest {
	return api.HariHItemRequest{Section: in.Bagian, Text: in.Teks, Quantity: in.Jumlah, OwnerName: in.Milik, PICName: in.PIC}
}

func itemLine(it api.HariHItem) string {
	s := it.Text
	if it.Quantity > 0 {
		s = fmt.Sprintf("%s (%d)", s, it.Quantity)
	}
	if o := ownerOf(it); o != "" {
		s += ", punya " + o
	}
	if p := picOf(it); p != "" {
		s += ", dibawa " + p
	}
	if it.CheckedBy != nil {
		s += ", dicentang " + it.CheckedBy.DisplayName
	}
	return s
}

func ownerOf(it api.HariHItem) string {
	if it.Owner != nil {
		return it.Owner.DisplayName
	}
	return it.OwnerName
}

func picOf(it api.HariHItem) string {
	if it.PIC != nil {
		return it.PIC.DisplayName
	}
	return it.PICName
}

func itemView(it api.HariHItem) map[string]any {
	v := map[string]any{"id": it.ID, "bagian": it.Section, "teks": it.Text, "dicentang": it.CheckedAt != nil}
	if it.Quantity > 0 {
		v["jumlah"] = it.Quantity
	}
	if o := ownerOf(it); o != "" {
		v["milik"] = o
	}
	if p := picOf(it); p != "" {
		v["pic"] = p
	}
	if it.CheckedBy != nil {
		v["dicentangOleh"], v["dicentangPada"] = it.CheckedBy.DisplayName, it.CheckedAt
	}
	return v
}

func listView(l api.HariHList, divName string, all bool) map[string]any {
	v := map[string]any{"id": l.ID, "judul": l.Title, "divisi": divName, "jumlahItem": l.Total, "sudahDicentang": l.Checked}
	if l.Proker != "" {
		v["proker"] = l.Proker
	}
	if l.EventOn != nil {
		v["tanggal"] = l.EventOn.String()
	}
	if l.Items != nil {
		items := []map[string]any{}
		for _, it := range l.Items {
			if all || it.CheckedAt == nil {
				items = append(items, itemView(it))
			}
		}
		v["item"] = items
	}
	return v
}

func harihText(l api.HariHList, all bool) string {
	var b strings.Builder
	for _, sec := range []struct{ key, name string }{{api.HariHPersiapan, "Persiapan"}, {api.HariHPulang, "Beres-beres pulang"}} {
		lines := []string{}
		for _, it := range l.Items {
			if it.Section == sec.key && (all || it.CheckedAt == nil) {
				mark := "[ ]"
				if it.CheckedAt != nil {
					mark = "[x]"
				}
				lines = append(lines, mark+" "+itemLine(it))
			}
		}
		if len(lines) > 0 {
			b.WriteString("\n" + sec.name + ":\n" + strings.Join(lines, "\n"))
		}
	}
	return b.String()
}

func (s *Server) mcpBuatListHariH(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Judul     string     `json:"judul"`
		Proker    string     `json:"proker"`
		Tanggal   string     `json:"tanggal"`
		Divisi    string     `json:"divisi"`
		SalinDari string     `json:"salin_dari"`
		Item      []aiItemIn `json:"item"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	if err := s.aiLimit(c, 1); err != nil {
		return nil, err
	}
	req := api.HariHListRequest{Title: in.Judul, Proker: in.Proker}
	if t := strings.TrimSpace(in.Tanggal); t != "" {
		d, err := timeutil.ParseDate(t)
		if err != nil {
			return nil, badRequest("tanggal: tulis seperti 2026-12-20.")
		}
		req.EventOn = &d
	}
	for _, it := range in.Item {
		req.Items = append(req.Items, it.request())
	}
	var out api.HariHList
	var divName string
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx := r.Context()
		divs, err := s.aiDivisions(ctx, q, p)
		if err != nil {
			return err
		}
		var pick []aiDivision
		for _, d := range divs {
			if in.Divisi == "" || strings.EqualFold(d.div.Slug, in.Divisi) || strings.EqualFold(d.div.Name, in.Divisi) {
				pick = append(pick, d)
			}
		}
		if len(pick) == 0 {
			return badRequest("Kamu bukan anggota divisi itu di periode berjalan.")
		}
		if len(pick) > 1 {
			return badRequest("Kamu anggota beberapa divisi; sebutkan divisi untuk list ini.")
		}
		divName = pick[0].div.Name
		if in.SalinDari != "" {
			lists, _, err := s.aiLists(ctx, q, p)
			if err != nil {
				return err
			}
			// Earlier lists include archived ones of the division.
			arch, err := s.harihDivisionLists(ctx, q, p, pick[0].period, pick[0].div.ID, true)
			if err != nil {
				return err
			}
			src, err := aiPickList(append(lists, arch...), in.SalinDari)
			if err != nil {
				return err
			}
			req.CopyFrom = &src.ID
		}
		out, err = s.createHariHList(ctx, r, q, p, pick[0].period, pick[0].div.ID, req)
		return err
	})
	if err != nil {
		return nil, err
	}
	msg := fmt.Sprintf("List hari-H \"%s\" dibuat untuk divisi %s dengan %d item. Semua anggota divisi bisa melihat dan mencentangnya.", out.Title, divName, len(out.Items))
	return mcpResult(msg+harihText(out, true), map[string]any{"list": listView(out, divName, true)}), nil
}

func (s *Server) aiFindList(r *http.Request, p *principal, want string) (api.HariHList, string, error) {
	var l api.HariHList
	var name string
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		lists, names, err := s.aiLists(r.Context(), q, p)
		if err != nil {
			return err
		}
		if l, err = aiPickList(lists, want); err != nil {
			return err
		}
		name = names[l.DivisionID]
		l, err = s.readHariH(r.Context(), q, p, l.ID, false)
		return err
	})
	return l, name, err
}

func (s *Server) mcpTambahItemList(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		List string     `json:"list"`
		Item []aiItemIn `json:"item"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	if err := s.aiLimit(c, 1); err != nil {
		return nil, err
	}
	l, name, err := s.aiFindList(r, p, in.List)
	if err != nil {
		return nil, err
	}
	items := []api.HariHItemRequest{}
	for _, it := range in.Item {
		items = append(items, it.request())
	}
	out, ids, err := s.addItems(r, p, l.ID, items)
	if err != nil {
		return nil, err
	}
	msg := fmt.Sprintf("%d item ditambahkan ke \"%s\" (%d item, %d sudah dicentang).", len(ids), out.Title, out.Total, out.Checked)
	return mcpResult(msg, map[string]any{"list": listView(out, name, true), "ditambahkan": ids}), nil
}

func (s *Server) mcpCentangItem(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Item    string `json:"item"`
		List    string `json:"list"`
		Teks    string `json:"teks"`
		Centang *bool  `json:"centang"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	if err := s.aiLimit(c, 1); err != nil {
		return nil, err
	}
	checked := in.Centang == nil || *in.Centang
	iid, err := id.Parse(strings.TrimSpace(in.Item))
	if err != nil {
		if strings.TrimSpace(in.Teks) == "" {
			return nil, badRequest("Sebutkan item: id dari lihat_list, atau list dan teks item.")
		}
		l, _, err := s.aiFindList(r, p, in.List)
		if err != nil {
			return nil, err
		}
		var hits []api.HariHItem
		for _, it := range l.Items {
			if strings.EqualFold(it.Text, strings.TrimSpace(in.Teks)) {
				hits = []api.HariHItem{it}
				break
			}
			if strings.Contains(strings.ToLower(it.Text), strings.ToLower(strings.TrimSpace(in.Teks))) {
				hits = append(hits, it)
			}
		}
		if len(hits) != 1 {
			return nil, badRequest(fmt.Sprintf("%d item cocok dengan \"%s\"; sebutkan id item dari lihat_list.", len(hits), in.Teks))
		}
		iid = hits[0].ID
	}
	out, err := s.withHariHItemID(r, p, iid, func(q store.Querier, l api.HariHList, iid id.ID) error {
		return s.setHariHChecked(r, q, p, l, iid, checked)
	})
	if err != nil {
		return nil, err
	}
	var it api.HariHItem
	for _, x := range out.Items {
		if x.ID == iid {
			it = x
		}
	}
	msg := "Dicentang: " + itemLine(it) + "."
	if !checked {
		msg = "Centang dibatalkan: " + it.Text + "."
	}
	msg += fmt.Sprintf(" \"%s\": %d dari %d sudah dicentang.", out.Title, out.Checked, out.Total)
	return mcpResult(msg, map[string]any{"item": itemView(it), "list": map[string]any{"id": out.ID, "judul": out.Title, "jumlahItem": out.Total, "sudahDicentang": out.Checked}}), nil
}

func (s *Server) mcpLihatList(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		List  string `json:"list"`
		Semua bool   `json:"semua"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.List) == "" {
		var lists []api.HariHList
		var names map[id.ID]string
		err := s.store.Tx(r.Context(), func(q store.Querier) error {
			var err error
			lists, names, err = s.aiLists(r.Context(), q, p)
			return err
		})
		if err != nil {
			return nil, err
		}
		views, lines := []map[string]any{}, []string{}
		for _, l := range lists {
			views = append(views, listView(l, names[l.DivisionID], false))
			lines = append(lines, fmt.Sprintf("- %s (%s): %d/%d dicentang", l.Title, names[l.DivisionID], l.Checked, l.Total))
		}
		msg := fmt.Sprintf("%d list hari-H.", len(lists))
		if len(lines) > 0 {
			msg += "\n" + strings.Join(lines, "\n")
		}
		return mcpResult(msg, map[string]any{"list": views}), nil
	}
	l, name, err := s.aiFindList(r, p, in.List)
	if err != nil {
		return nil, err
	}
	left := l.Total - l.Checked
	msg := fmt.Sprintf("\"%s\": %d belum dicentang dari %d.", l.Title, left, l.Total)
	return mcpResult(msg+harihText(l, in.Semua), map[string]any{"list": listView(l, name, in.Semua)}), nil
}
