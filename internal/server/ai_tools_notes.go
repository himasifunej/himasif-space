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

	"github.com/himasifunej/himasif-space/internal/ai"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/authz"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// The MCP tools of Catatan and proker (1.1, #113; tools described in
// internal/ai/tools_notes.go). The AI writes as its member and never more:
// it needs notes:read or notes:write, and the member's rights in Space
// (noteAccess, the kadiv check of prokers) decide the rest. What it writes
// is new blocks marked with its name; it changes only blocks an AI wrote;
// what it deletes goes to the trash; each change is a note event that
// POST /api/notes/{id}/events/{event}/undo takes back.

func init() {
	registerMCPTool(ai.ToolCariCatatan, (*Server).mcpCariCatatan)
	registerMCPTool(ai.ToolDaftarProker, (*Server).mcpDaftarProker)
	registerMCPTool(ai.ToolBuatCatatan, (*Server).mcpBuatCatatan)
	registerMCPTool(ai.ToolTambahKeCatatan, (*Server).mcpTambahKeCatatan)
	registerMCPTool(ai.ToolUbahBlokCatatan, (*Server).mcpUbahBlokCatatan)
	registerMCPTool(ai.ToolHapusCatatan, (*Server).mcpHapusCatatan)
	registerMCPTool(ai.ToolBuatProker, (*Server).mcpBuatProker)
}

// aiNoteOut is a note as an AI reads it.
type aiNoteOut struct {
	ID          string        `json:"id"`
	Judul       string        `json:"judul"`
	Jenis       string        `json:"jenis"`
	Visibilitas string        `json:"visibilitas"`
	Proker      string        `json:"proker,omitempty"`
	Diubah      string        `json:"diubah"`
	Blok        []aiNoteBlock `json:"blok,omitempty"`
}

type aiNoteBlock struct {
	ID   string `json:"id,omitempty"`
	Teks string `json:"teks"`
	Oleh string `json:"oleh,omitempty"`
}

var aiVisibility = map[string]string{"pribadi": api.NoteVisibilityPrivate, "divisi": api.NoteVisibilityDivision, "semua_pengurus": api.NoteVisibilityPengurus}

func aiVisibilityName(v string) string {
	for k, x := range aiVisibility {
		if x == v {
			return k
		}
	}
	return "divisi"
}

func (s *Server) aiNoteOut(n api.Note, full bool) aiNoteOut {
	out := aiNoteOut{ID: "N-" + n.ID.String(), Judul: n.Title, Jenis: api.NoteKindLabel(n.Kind), Visibilitas: aiVisibilityName(n.Visibility),
		Diubah: n.UpdatedAt.In(zoneOrWIB("")).Format("2006-01-02 15:04")}
	if n.Proker != nil {
		out.Proker = n.Proker.Name
	}
	if full {
		for _, b := range n.Content {
			x := aiNoteBlock{ID: b.ID, Teks: ai.BlockText(b)}
			if b.Source != nil && b.Source.Kind == api.BlockSourceAI {
				x.Oleh = b.Source.Name
			}
			out.Blok = append(out.Blok, x)
		}
	}
	return out
}

// aiPeriod is the running period of the member: the newest active one
// they are a member of.
func (s *Server) aiPeriod(ctx context.Context, p *principal) (api.Period, error) {
	member, err := s.store.MemberPeriodIDs(ctx, p.User.ID)
	if err != nil {
		return api.Period{}, err
	}
	periods, err := s.store.Periods(ctx)
	if err != nil {
		return api.Period{}, err
	}
	var found *api.Period
	for i, period := range periods {
		if !member[period.ID] || period.Status != api.PeriodActive {
			continue
		}
		if found == nil || period.StartsOn.String() > found.StartsOn.String() {
			found = &periods[i]
		}
	}
	if found == nil {
		return api.Period{}, fail(http.StatusNotFound, api.CodeNotFound, "Anggota ini tidak tergabung di periode yang sedang berjalan.")
	}
	return *found, nil
}

// aiResolveProker finds a proker of a period by name: the same name
// (ignoring case), else the one name that contains it. Two or more are
// refused with the choices: an AI never guesses.
func (s *Server) aiResolveProker(ctx context.Context, q store.Querier, period id.ID, name string) (api.Proker, error) {
	list, err := s.store.Prokers(ctx, q, period)
	if err != nil {
		return api.Proker{}, err
	}
	want := normTitle(name)
	var part []api.Proker
	names := []string{}
	for _, pk := range list {
		names = append(names, pk.Name)
		if normTitle(pk.Name) == want {
			return pk, nil
		}
		if want != "" && strings.Contains(normTitle(pk.Name), want) {
			part = append(part, pk)
		}
	}
	switch len(part) {
	case 1:
		return part[0], nil
	case 0:
		msg := "Proker \"" + name + "\" tidak ada di periode ini."
		if len(names) > 0 {
			msg += " Yang ada: " + strings.Join(names, ", ") + "."
		}
		return api.Proker{}, &apiError{status: http.StatusNotFound, code: api.CodeNotFound, message: msg, data: map[string]any{"reason": "proker_not_found", "pilihan": names}}
	}
	choices := []string{}
	for _, pk := range part {
		choices = append(choices, pk.Name)
	}
	return api.Proker{}, &apiError{status: http.StatusConflict, code: api.CodeConflict,
		message: "Nama proker \"" + name + "\" cocok dengan beberapa proker: " + strings.Join(choices, ", ") + ". Tanyakan ke anggota yang mana.",
		data:    map[string]any{"reason": "ambiguous", "pilihan": choices}}
}

// aiResolveNote finds a note by "N-<id>", an ID, or its exact title among
// the notes the member may read in the running period.
func (s *Server) aiResolveNote(r *http.Request, p *principal, ref string) (id.ID, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return id.Nil, badRequest("Sebutkan catatan (ID N-… atau judulnya) atau proker.")
	}
	if nid, err := id.Parse(strings.TrimPrefix(ref, "N-")); err == nil {
		return nid, nil
	}
	ctx := r.Context()
	period, err := s.aiPeriod(ctx, p)
	if err != nil {
		return id.Nil, err
	}
	var found []api.Note
	err = s.store.Tx(ctx, func(q store.Querier) error {
		ids, err := s.store.PeriodNoteIDs(ctx, q, period.ID, store.NoteFilter{Query: ref, Limit: 50})
		if err != nil {
			return err
		}
		notes, err := s.visibleNotes(ctx, q, p, period, ids)
		for _, n := range notes {
			if normTitle(n.Title) == normTitle(ref) {
				found = append(found, n.Note)
			}
		}
		return err
	})
	if err != nil {
		return id.Nil, err
	}
	switch len(found) {
	case 1:
		return found[0].ID, nil
	case 0:
		return id.Nil, fail(http.StatusNotFound, api.CodeNotFound, "Catatan \""+ref+"\" tidak ditemukan. Pakai cari_catatan untuk ID-nya.")
	}
	choices := []string{}
	for _, n := range found {
		choices = append(choices, "N-"+n.ID.String())
	}
	return id.Nil, &apiError{status: http.StatusConflict, code: api.CodeConflict,
		message: "Ada beberapa catatan berjudul \"" + ref + "\". Pakai ID-nya: " + strings.Join(choices, ", ") + ".",
		data:    map[string]any{"reason": "ambiguous", "pilihan": choices}}
}

// aiNoteKept answers a request whose idempotency key was seen before; the
// kept answer is returned as it was.
func (s *Server) aiNoteKept(r *http.Request, c *aiCaller, key, hash string) (map[string]any, bool, error) {
	if key == "" {
		return nil, false, nil
	}
	if len(key) > 200 {
		return nil, false, badRequest("Kunci paling panjang 200 karakter.")
	}
	kept, response, err := s.store.AIRequest(r.Context(), s.store.DB(), c.conn.ID, "notes:"+key)
	if errors.Is(err, store.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if kept != hash {
		return nil, false, conflict("Kunci ini sudah dipakai untuk permintaan lain. Pakai kunci baru.")
	}
	var out map[string]any
	if err := json.Unmarshal(response, &out); err != nil {
		return nil, false, err
	}
	out["duplikat"] = true
	return out, true, nil
}

func (s *Server) aiNoteKeep(r *http.Request, c *aiCaller, key, hash string, out map[string]any) error {
	if key == "" {
		return nil
	}
	return s.store.SaveAIRequest(r.Context(), s.store.DB(), c.conn.ID, "notes:"+key, hash, out, s.now().UTC())
}

func aiBlocksOf(isi string) ([]api.NoteBlock, error) {
	if len([]rune(isi)) > 20000 {
		return nil, badRequest("Isi paling panjang 20.000 karakter.")
	}
	blocks := ai.NoteBlocks(isi)
	if len(blocks) == 0 {
		return nil, badRequest("Isi kosong: tidak ada yang ditambahkan.")
	}
	return blocks, nil
}

// --- tools ---

func (s *Server) mcpCariCatatan(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Kata   string `json:"kata"`
		Jenis  string `json:"jenis"`
		Proker string `json:"proker"`
		ID     string `json:"id"`
		Batas  int    `json:"batas"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	ctx := r.Context()
	if strings.TrimSpace(in.ID) != "" {
		nid, err := id.Parse(strings.TrimPrefix(strings.TrimSpace(in.ID), "N-"))
		if err != nil {
			return nil, badRequest("id catatan tidak valid; pakai N-… dari cari_catatan.")
		}
		rr := r.Clone(ctx)
		rr.SetPathValue("noteId", nid.String())
		var out aiNoteOut
		err = s.withNote(rr, p, false, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
			out = s.aiNoteOut(n.Note, true)
			return nil
		})
		if err != nil {
			if errors.Is(err, errNotFound) {
				return nil, fail(http.StatusNotFound, api.CodeNotFound, "Catatan tidak ditemukan atau tidak boleh dibaca anggota ini.")
			}
			return nil, err
		}
		lines := []string{}
		for _, b := range out.Blok {
			l := b.Teks
			if b.Oleh != "" {
				l += "  (oleh " + b.Oleh + ")"
			}
			if b.ID != "" {
				l = "[" + b.ID + "] " + l
			}
			lines = append(lines, l)
		}
		return mcpResult("Catatan \""+out.Judul+"\":\n"+strings.Join(lines, "\n"), map[string]any{"catatan": out}), nil
	}
	if in.Batas <= 0 || in.Batas > 50 {
		in.Batas = 20
	}
	period, err := s.aiPeriod(ctx, p)
	if err != nil {
		return nil, err
	}
	f := store.NoteFilter{Kind: in.Jenis, Query: in.Kata, Limit: 300}
	if f.Kind != "" && !api.ValidNoteKind(f.Kind) {
		return nil, badRequest("jenis harus pribadi, proker, rapat, list_hari_h atau refleksi.")
	}
	found := []aiNoteOut{}
	err = s.store.Tx(ctx, func(q store.Querier) error {
		if in.Proker != "" {
			pk, err := s.aiResolveProker(ctx, q, period.ID, in.Proker)
			if err != nil {
				return err
			}
			f.Proker = &pk.ID
		}
		ids, err := s.store.PeriodNoteIDs(ctx, q, period.ID, f)
		if err != nil {
			return err
		}
		notes, err := s.visibleNotes(ctx, q, p, period, ids)
		if err != nil {
			return err
		}
		for _, n := range notes {
			if len(found) == in.Batas {
				break
			}
			found = append(found, s.aiNoteOut(n.Note, false))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	lines := []string{}
	for _, n := range found {
		l := "- " + n.ID + " \"" + n.Judul + "\" (" + n.Jenis
		if n.Proker != "" {
			l += ", proker " + n.Proker
		}
		lines = append(lines, l+", "+n.Visibilitas+")")
	}
	msg := fmt.Sprintf("%d catatan.", len(found))
	if len(lines) > 0 {
		msg += "\n" + strings.Join(lines, "\n")
	}
	return mcpResult(msg, map[string]any{"catatan": found}), nil
}

type aiProkerOut struct {
	Nama          string `json:"nama"`
	Divisi        string `json:"divisi"`
	Ketua         string `json:"ketua,omitempty"`
	CatatanUtama  string `json:"catatanUtama,omitempty"`
	JumlahRapat   int    `json:"jumlahRapat"`
	BolehDiKelola bool   `json:"bolehDikelola"`
}

func aiProker(pk api.Proker) aiProkerOut {
	out := aiProkerOut{Nama: pk.Name, Divisi: pk.DivisionName, JumlahRapat: pk.Meetings, BolehDiKelola: pk.CanManage}
	if pk.Chair != nil {
		out.Ketua = pk.Chair.DisplayName
	}
	if pk.NoteID != nil {
		out.CatatanUtama = "N-" + pk.NoteID.String()
	}
	return out
}

func (s *Server) mcpDaftarProker(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	ctx := r.Context()
	period, err := s.aiPeriod(ctx, p)
	if err != nil {
		return nil, err
	}
	out := []aiProkerOut{}
	err = s.store.Tx(ctx, func(q store.Querier) error {
		list, err := s.store.Prokers(ctx, q, period.ID)
		if err != nil {
			return err
		}
		for _, pk := range list {
			if err := s.prokerView(ctx, q, p, &pk); err != nil {
				return err
			}
			out = append(out, aiProker(pk))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	lines := []string{}
	for _, pk := range out {
		l := "- " + pk.Nama + " (" + pk.Divisi
		if pk.Ketua != "" {
			l += ", ketua " + pk.Ketua
		}
		lines = append(lines, l+fmt.Sprintf(", %d rapat)", pk.JumlahRapat))
	}
	msg := fmt.Sprintf("%d proker di periode %s.", len(out), period.Label)
	if len(lines) > 0 {
		msg += "\n" + strings.Join(lines, "\n")
	}
	return mcpResult(msg, map[string]any{"proker": out}), nil
}

func (s *Server) mcpBuatCatatan(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Judul       string `json:"judul"`
		Isi         string `json:"isi"`
		Jenis       string `json:"jenis"`
		Visibilitas string `json:"visibilitas"`
		Space       string `json:"space"`
		Proker      string `json:"proker"`
		Kunci       string `json:"kunci"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	key := strings.TrimSpace(in.Kunci)
	in.Kunci = ""
	hash := aiRequestHash(in)
	if out, found, err := s.aiNoteKept(r, c, key, hash); err != nil || found {
		return out, err
	}
	title, err := validateNoteTitle(in.Judul)
	if err != nil {
		return nil, err
	}
	if in.Jenis != "" && !api.ValidNoteKind(in.Jenis) {
		return nil, badRequest("jenis harus pribadi, proker, rapat, list_hari_h atau refleksi.")
	}
	vis := ""
	if in.Visibilitas != "" {
		var ok bool
		if vis, ok = aiVisibility[in.Visibilitas]; !ok {
			return nil, badRequest("visibilitas harus pribadi, divisi atau semua_pengurus.")
		}
	}
	blocks := []api.NoteBlock{}
	if strings.TrimSpace(in.Isi) != "" {
		if blocks, err = aiBlocksOf(in.Isi); err != nil {
			return nil, err
		}
	}
	if p.admin() {
		return nil, errForbidden
	}
	if err := s.aiLimit(c, 1); err != nil {
		return nil, err
	}
	ctx := r.Context()
	period, err := s.aiPeriod(ctx, p)
	if err != nil {
		return nil, err
	}
	var out api.Note
	err = s.store.Tx(ctx, func(q store.Querier) error {
		now := s.now().UTC().Truncate(time.Microsecond)
		if _, err := s.store.Period(ctx, q, period.ID, store.LockUpdate); err != nil {
			return err
		}
		if _, err := s.lockedAccount(r, q, p); err != nil {
			return err
		}
		spaces, err := s.store.Spaces(ctx, q, period.ID)
		if err != nil {
			return err
		}
		// Division Spaces first; a named Space by name or code.
		slices.SortStableFunc(spaces, func(a, b store.Space) int {
			if (a.Kind == api.SpaceDivision) == (b.Kind == api.SpaceDivision) {
				return 0
			}
			if a.Kind == api.SpaceDivision {
				return -1
			}
			return 1
		})
		var sp *store.Space
		var did id.ID
		names := []string{}
		for i := range spaces {
			want := normTitle(in.Space)
			if want != "" && !strings.Contains(normTitle(spaces[i].Name), want) && normTitle(spaces[i].Code) != want {
				continue
			}
			d, err := s.ownerDivisionFor(ctx, q, p, spaces[i], period)
			if errors.Is(err, errForbidden) {
				continue
			}
			if err != nil {
				return err
			}
			names = append(names, spaces[i].Name)
			if sp == nil {
				sp, did = &spaces[i], d
			}
		}
		if sp == nil {
			if in.Space != "" {
				return fail(http.StatusNotFound, api.CodeNotFound, "Anggota ini tidak dapat menulis catatan di Space \""+in.Space+"\".")
			}
			return fail(http.StatusForbidden, api.CodeForbidden, "Anggota ini tidak dapat menulis catatan di Space mana pun.")
		}
		if in.Space != "" && len(names) > 1 {
			return &apiError{status: http.StatusConflict, code: api.CodeConflict, message: "Nama Space \"" + in.Space + "\" cocok dengan beberapa: " + strings.Join(names, ", ") + ".",
				data: map[string]any{"reason": "ambiguous", "pilihan": names}}
		}
		var prokerID *id.ID
		if in.Proker != "" {
			pk, err := s.aiResolveProker(ctx, q, period.ID, in.Proker)
			if err != nil {
				return err
			}
			prokerID = &pk.ID
		}
		src := s.aiBlockSource(r)
		ids := markAIBlocks(blocks, src)
		if err := api.ValidateNoteContent(blocks); err != nil {
			return badRequest(err.Error())
		}
		n := store.NoteRow{Note: api.Note{ID: id.New(), SpaceID: sp.ID, PeriodID: period.ID, OwnerDivisionID: did,
			Title: title, Content: blocks, TemplateKind: api.TemplateFree, Version: 1, CreatedBy: taskPerson(p), CreatedAt: now, UpdatedAt: now}}
		if err := s.fillNoteMeta(ctx, q, &n, in.Jenis, vis, prokerID, false); err != nil {
			return err
		}
		if err := s.store.InsertNote(ctx, q, n); err != nil {
			return err
		}
		if err := s.noteEvent(r, q, p, &n, "note.ai.create", "oleh "+src.Name, nil,
			map[string]any{"blockIds": ids, "via": src.Name, "title": n.Title, "version": 1}); err != nil {
			return err
		}
		out = n.Note
		return nil
	})
	if err != nil {
		return nil, err
	}
	o := s.aiNoteOut(out, false)
	res := mcpResult("Catatan dibuat: \""+o.Judul+"\" ("+o.Jenis+", terbaca: "+api.NoteVisibilityLabel(out.Visibility)+"), "+o.ID+".", map[string]any{"catatan": o})
	return res, s.aiNoteKeep(r, c, key, hash, res)
}

func (s *Server) mcpTambahKeCatatan(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Catatan string `json:"catatan"`
		Proker  string `json:"proker"`
		Bagian  string `json:"bagian"`
		Isi     string `json:"isi"`
		Kunci   string `json:"kunci"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	key := strings.TrimSpace(in.Kunci)
	in.Kunci = ""
	hash := aiRequestHash(in)
	if out, found, err := s.aiNoteKept(r, c, key, hash); err != nil || found {
		return out, err
	}
	blocks, err := aiBlocksOf(in.Isi)
	if err != nil {
		return nil, err
	}
	ctx := r.Context()
	var nid id.ID
	section := strings.TrimSpace(in.Bagian)
	where := ""
	switch {
	case strings.TrimSpace(in.Catatan) != "":
		if nid, err = s.aiResolveNote(r, p, in.Catatan); err != nil {
			return nil, err
		}
	case strings.TrimSpace(in.Proker) != "":
		period, err := s.aiPeriod(ctx, p)
		if err != nil {
			return nil, err
		}
		err = s.store.Tx(ctx, func(q store.Querier) error {
			pk, err := s.aiResolveProker(ctx, q, period.ID, in.Proker)
			if err != nil {
				return err
			}
			if pk.NoteID == nil {
				return fail(http.StatusNotFound, api.CodeNotFound, "Proker "+pk.Name+" belum punya catatan utama.")
			}
			nid, where = *pk.NoteID, "catatan proker "+pk.Name
			if section == "" {
				return nil
			}
			// A meeting or eval of the proker by title: its own note.
			type mt struct {
				id    id.ID
				title string
				note  *id.ID
			}
			rows, err := q.Query(ctx, `select id, title, note_id from meetings where proker_id=$1 and not cancelled order by starts_at, id`, pk.ID)
			if err != nil {
				return err
			}
			var all []mt
			for rows.Next() {
				var m mt
				if err := rows.Scan(&m.id, &m.title, &m.note); err != nil {
					rows.Close()
					return err
				}
				all = append(all, m)
			}
			rows.Close()
			var exact, part []mt
			for _, m := range all {
				if normTitle(m.title) == normTitle(section) {
					exact = append(exact, m)
				} else if strings.Contains(normTitle(m.title), normTitle(section)) {
					part = append(part, m)
				}
			}
			pick := exact
			if len(pick) == 0 {
				pick = part
			}
			switch {
			case len(pick) == 1:
				if pick[0].note == nil {
					return fail(http.StatusNotFound, api.CodeNotFound, "Rapat \""+pick[0].title+"\" belum punya catatan.")
				}
				nid, where, section = *pick[0].note, "catatan rapat \""+pick[0].title+"\" (proker "+pk.Name+")", ""
			case len(pick) > 1:
				choices := []string{}
				for _, m := range pick {
					choices = append(choices, m.title)
				}
				return &apiError{status: http.StatusConflict, code: api.CodeConflict,
					message: "Bagian \"" + in.Bagian + "\" cocok dengan beberapa rapat proker " + pk.Name + ": " + strings.Join(choices, ", ") + ". Tanyakan ke anggota yang mana.",
					data:    map[string]any{"reason": "ambiguous", "pilihan": choices}}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	default:
		return nil, badRequest("Sebutkan catatan (ID N-… atau judulnya) atau proker.")
	}
	if err := s.aiLimit(c, 1); err != nil {
		return nil, err
	}
	n, ids, err := s.appendNoteBlocks(r, p, nid, section, blocks)
	if err != nil {
		return nil, err
	}
	o := s.aiNoteOut(n, false)
	if where == "" {
		where = "catatan \"" + o.Judul + "\""
	}
	msg := fmt.Sprintf("%d blok ditambahkan ke %s", len(blocks), where)
	if section != "" {
		msg += ", bagian \"" + section + "\""
	}
	res := mcpResult(msg+". Bisa dibatalkan dari riwayat catatan di Space.", map[string]any{"catatan": o, "bagian": section, "blokBaru": ids})
	return res, s.aiNoteKeep(r, c, key, hash, res)
}

func (s *Server) mcpUbahBlokCatatan(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Catatan string `json:"catatan"`
		Blok    string `json:"blok"`
		Isi     string `json:"isi"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	blocks, err := aiBlocksOf(in.Isi)
	if err != nil {
		return nil, err
	}
	nid, err := s.aiResolveNote(r, p, in.Catatan)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Blok) == "" {
		return nil, badRequest("Sebutkan blok (ID b-… dari cari_catatan).")
	}
	if err := s.aiLimit(c, 1); err != nil {
		return nil, err
	}
	n, err := s.replaceAIBlock(r, p, nid, strings.TrimSpace(in.Blok), blocks)
	if err != nil {
		return nil, err
	}
	o := s.aiNoteOut(n, false)
	return mcpResult("Blok "+in.Blok+" di \""+o.Judul+"\" diubah. Isi sebelumnya ada di riwayat dan bisa dikembalikan.", map[string]any{"catatan": o, "blok": in.Blok}), nil
}

func (s *Server) mcpHapusCatatan(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Catatan string `json:"catatan"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	nid, err := s.aiResolveNote(r, p, in.Catatan)
	if err != nil {
		return nil, err
	}
	if err := s.aiLimit(c, 1); err != nil {
		return nil, err
	}
	var title string
	err = s.aiNoteWrite(r, p, nid, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		title = n.Title
		before := n.Note
		if err := s.store.DeleteNote(r.Context(), q, n.ID, s.now().UTC().Truncate(time.Microsecond), p.User.ID); err != nil {
			return err
		}
		return s.noteEvent(r, q, p, n, "note.ai.trash", "oleh "+c.conn.Name, map[string]any{"title": before.Title}, map[string]any{"via": c.conn.Name})
	})
	if err != nil {
		return nil, err
	}
	return mcpResult("Catatan \""+title+"\" dipindahkan ke sampah. Bisa dipulihkan dari sampah di Space.", map[string]any{"id": "N-" + nid.String(), "judul": title, "diSampah": true}), nil
}

func (s *Server) mcpBuatProker(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Nama        string `json:"nama"`
		Ketua       string `json:"ketua"`
		Divisi      string `json:"divisi"`
		Visibilitas string `json:"visibilitas"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	req := api.ProkerRequest{Name: in.Nama}
	if in.Visibilitas != "" {
		v, ok := aiVisibility[in.Visibilitas]
		if !ok {
			return nil, badRequest("visibilitas harus pribadi, divisi atau semua_pengurus.")
		}
		req.Visibility = v
	}
	if err := s.aiLimit(c, 1); err != nil {
		return nil, err
	}
	ctx := r.Context()
	period, err := s.aiPeriod(ctx, p)
	if err != nil {
		return nil, err
	}
	var out api.Proker
	err = s.store.Tx(ctx, func(q store.Querier) error {
		if in.Divisi != "" {
			rows, err := q.Query(ctx, `select d.id, d.name from memberships m join divisions d on d.id=m.division_id where m.period_id=$1 and m.user_id=$2 and m.role=any($3) and m.removed_at is null`, period.ID, p.User.ID, authz.LeadRoles)
			if err != nil {
				return err
			}
			for rows.Next() {
				var did id.ID
				var name string
				if err := rows.Scan(&did, &name); err != nil {
					rows.Close()
					return err
				}
				if strings.Contains(normTitle(name), normTitle(in.Divisi)) {
					req.DivisionID = did
				}
			}
			rows.Close()
		}
		if strings.TrimSpace(in.Ketua) != "" {
			rows, err := q.Query(ctx, `select distinct u.id, u.display_name from memberships m join users u on u.id=m.user_id
				where m.period_id=$1 and m.removed_at is null and u.disabled_at is null and u.kind='person' and lower(u.display_name) like $2 order by u.display_name`,
				period.ID, "%"+strings.ToLower(strings.TrimSpace(in.Ketua))+"%")
			if err != nil {
				return err
			}
			var ids []id.ID
			var names []string
			for rows.Next() {
				var uid id.ID
				var name string
				if err := rows.Scan(&uid, &name); err != nil {
					rows.Close()
					return err
				}
				if normTitle(name) == normTitle(in.Ketua) {
					ids, names = []id.ID{uid}, []string{name}
					break
				}
				ids, names = append(ids, uid), append(names, name)
			}
			rows.Close()
			switch {
			case len(ids) == 0:
				return fail(http.StatusNotFound, api.CodeNotFound, "Tidak ada pengurus bernama \""+in.Ketua+"\" di periode ini.")
			case len(ids) > 1:
				return &apiError{status: http.StatusConflict, code: api.CodeConflict, message: "Nama ketua \"" + in.Ketua + "\" cocok dengan beberapa pengurus: " + strings.Join(names, ", ") + ".",
					data: map[string]any{"reason": "ambiguous", "pilihan": names}}
			}
			req.ChairID = &ids[0]
		}
		var err error
		out, err = s.createProkerTx(r, q, p, period.ID, req)
		return err
	})
	if err != nil {
		return nil, err
	}
	o := aiProker(out)
	return mcpResult("Proker "+o.Nama+" dibuat, dengan catatan utama "+o.CatatanUtama+" ("+prokerNoteReaders(req.Visibility)+").", map[string]any{"proker": o}), nil
}

// prokerNoteReaders says, in buat_proker's reply, who reads the main note.
func prokerNoteReaders(v string) string {
	switch prokerNoteVisibility(v) {
	case api.NoteVisibilityPrivate:
		return "Pribadi: hanya terbaca olehmu"
	case api.NoteVisibilityDivision:
		return "Hanya divisi ini"
	}
	return "terbaca semua pengurus"
}
