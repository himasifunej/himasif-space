package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/authz"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// Catatan berjenis dan proker (1.1, #113; owner's decisions of 11 Dec
// 2026). No new kind of Space: notes gain a kind (pribadi, proker, rapat,
// list_hari_h, refleksi), a visibility (private, division, pengurus) and an
// optional proker. A proker is made by the kadiv of its organising
// division; its main note is made with it, and each meeting or eval of the
// proker gets a note of its own, which its notulen (anyone of the period)
// may write. Sie are section headings, not records.

// fillNoteMeta checks and sets a new note's kind, visibility and proker.
// A proker's note takes the main note's visibility unless one is asked.
func (s *Server) fillNoteMeta(ctx context.Context, q store.Querier, n *store.NoteRow, kind, visibility string, prokerID *id.ID, meeting bool) error {
	kind = strings.TrimSpace(kind)
	if !api.ValidNoteKind(kind) {
		return badRequest("Jenis catatan tidak dikenal.")
	}
	if visibility != "" && !api.ValidNoteVisibility(visibility) {
		return badRequest("Visibilitas catatan harus private, division atau pengurus.")
	}
	if prokerID != nil && *prokerID != id.Nil {
		pk, err := s.store.Proker(ctx, q, *prokerID)
		if err != nil || pk.PeriodID != n.PeriodID {
			return badRequest("Proker tidak ditemukan di periode ini.")
		}
		n.Proker = &api.ProkerRef{ID: pk.ID, Name: pk.Name}
		if kind == "" {
			kind = api.NoteKindProker
			if meeting {
				kind = api.NoteKindRapat
			}
		}
		if visibility == "" && pk.NoteID != nil {
			if main, err := s.store.Note(ctx, q, *pk.NoteID, store.LockNone); err == nil {
				visibility = main.Visibility
			}
		}
	}
	if kind == "" && meeting {
		kind = api.NoteKindRapat
	}
	if visibility == "" {
		visibility = api.NoteVisibilityDivision
		if kind == api.NoteKindPribadi {
			visibility = api.NoteVisibilityPrivate
		}
	}
	n.Kind, n.Visibility = kind, visibility
	return nil
}

// setNoteMeta answers PUT /api/notes/{noteId}/meta: change kind,
// visibility or proker. Only who may manage the note, and only its writer
// makes a note private or takes it out of private.
func (s *Server) setNoteMeta(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.NoteMetaRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var out api.Note
	err := s.withNote(r, p, true, func(q store.Querier, period api.Period, n *store.NoteRow) error {
		ctx := r.Context()
		if !n.Permissions.Manage {
			return errForbidden
		}
		before := map[string]any{"kind": n.Kind, "visibility": n.Visibility, "proker": n.Proker}
		kind, vis := n.Kind, n.Visibility
		if req.Kind != nil {
			if !api.ValidNoteKind(*req.Kind) {
				return badRequest("Jenis catatan tidak dikenal.")
			}
			kind = *req.Kind
		}
		if req.Visibility != nil {
			if !api.ValidNoteVisibility(*req.Visibility) {
				return badRequest("Visibilitas catatan harus private, division atau pengurus.")
			}
			if (*req.Visibility == api.NoteVisibilityPrivate) != (vis == api.NoteVisibilityPrivate) && n.CreatedBy.ID != p.User.ID {
				return fail(http.StatusForbidden, api.CodeForbidden, "Hanya penulis catatan yang dapat menjadikannya Pribadi atau membukanya.")
			}
			vis = *req.Visibility
		}
		proker := n.ProkerIDPtr()
		if req.ClearProker {
			proker = nil
			n.Proker = nil
		} else if req.ProkerID != nil {
			pk, err := s.store.Proker(ctx, q, *req.ProkerID)
			if err != nil || pk.PeriodID != period.ID {
				return badRequest("Proker tidak ditemukan di periode ini.")
			}
			proker = &pk.ID
			n.Proker = &api.ProkerRef{ID: pk.ID, Name: pk.Name}
		}
		if err := s.store.SetNoteMeta(ctx, q, n.ID, kind, vis, proker); err != nil {
			return err
		}
		n.Kind, n.Visibility = kind, vis
		if err := s.noteEvent(r, q, p, n, "note.meta", "", before, map[string]any{"kind": kind, "visibility": vis, "proker": n.Proker}); err != nil {
			return err
		}
		if err := s.noteAccess(ctx, q, p, period, n); err != nil {
			return err
		}
		out = noteSummary(*n)
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// visibleNotes loads the notes of ids the caller may read.
func (s *Server) visibleNotes(ctx context.Context, q store.Querier, p *principal, period api.Period, ids []id.ID) ([]store.NoteRow, error) {
	out := []store.NoteRow{}
	for _, nid := range ids {
		n, err := s.store.Note(ctx, q, nid, store.LockNone)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := s.noteAccess(ctx, q, p, period, &n); errors.Is(err, errForbidden) || errors.Is(err, errNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

// listPeriodNotes answers GET /api/periods/{periodId}/notes: every note of
// the period the caller may read, across Spaces, filtered by kind
// (?kind=rapat, ?kind=none), proker (?proker=<id>) and text (?q=).
func (s *Server) listPeriodNotes(w http.ResponseWriter, r *http.Request, p *principal) error {
	pid, err := pathID(r, "periodId")
	if err != nil {
		return err
	}
	f := store.NoteFilter{Kind: r.URL.Query().Get("kind"), Query: r.URL.Query().Get("q"), Limit: 300}
	if f.Kind != "" && f.Kind != "none" && !api.ValidNoteKind(f.Kind) {
		return badRequest("Jenis catatan tidak dikenal.")
	}
	if v := r.URL.Query().Get("proker"); v != "" {
		pk, err := id.Parse(v)
		if err != nil {
			return badRequest("proker tidak valid.")
		}
		f.Proker = &pk
	}
	out := []api.Note{}
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		period, err := s.store.Period(r.Context(), q, pid, store.LockShare)
		if err != nil {
			return notFound(err, errNotFound)
		}
		ids, err := s.store.PeriodNoteIDs(r.Context(), q, pid, f)
		if err != nil {
			return err
		}
		notes, err := s.visibleNotes(r.Context(), q, p, period, ids)
		if err != nil {
			return err
		}
		for _, n := range notes {
			out = append(out, noteSummary(n))
		}
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Note]{Items: out})
	return nil
}

// TrashedNote is a note in the trash as its reader sees it.
type trashedNote struct {
	ID         id.ID     `json:"id"`
	SpaceID    id.ID     `json:"spaceId"`
	Title      string    `json:"title"`
	Kind       string    `json:"kind,omitempty"`
	Visibility string    `json:"visibility"`
	DeletedAt  time.Time `json:"deletedAt"`
	CanRestore bool      `json:"canRestore"`
}

// trashAccess answers whether the caller may see and restore a trashed
// note: as if it were live, with manage rights.
func (s *Server) trashAccess(ctx context.Context, q store.Querier, p *principal, period api.Period, t store.TrashedNote) (bool, error) {
	n := store.NoteRow{Note: api.Note{ID: t.ID, SpaceID: t.SpaceID, PeriodID: t.PeriodID, OwnerDivisionID: t.OwnerDivisionID,
		Title: t.Title, Kind: t.Kind, Visibility: t.Visibility, CreatedBy: api.PersonRef{ID: t.CreatedBy}}}
	if err := s.noteAccess(ctx, q, p, period, &n); errors.Is(err, errForbidden) || errors.Is(err, errNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return n.Permissions.Manage, nil
}

// listNoteTrash answers GET /api/periods/{periodId}/notes/trash.
func (s *Server) listNoteTrash(w http.ResponseWriter, r *http.Request, p *principal) error {
	pid, err := pathID(r, "periodId")
	if err != nil {
		return err
	}
	out := []trashedNote{}
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		period, err := s.store.Period(r.Context(), q, pid, store.LockShare)
		if err != nil {
			return notFound(err, errNotFound)
		}
		list, err := s.store.TrashedNotes(r.Context(), q, pid)
		if err != nil {
			return err
		}
		for _, t := range list {
			ok, err := s.trashAccess(r.Context(), q, p, period, t)
			if err != nil {
				return err
			}
			if ok {
				out = append(out, trashedNote{ID: t.ID, SpaceID: t.SpaceID, Title: t.Title, Kind: t.Kind, Visibility: t.Visibility, DeletedAt: t.DeletedAt, CanRestore: true})
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[trashedNote]{Items: out})
	return nil
}

// restoreNote answers POST /api/notes/{noteId}/restore.
func (s *Server) restoreNote(w http.ResponseWriter, r *http.Request, p *principal) error {
	nid, err := pathID(r, "noteId")
	if err != nil {
		return err
	}
	var out api.Note
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		n, err := s.restoreNoteTx(r, q, p, nid)
		out = n
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) restoreNoteTx(r *http.Request, q store.Querier, p *principal, nid id.ID) (api.Note, error) {
	ctx := r.Context()
	if p.admin() {
		return api.Note{}, errForbidden
	}
	t, err := s.store.TrashedNoteByID(ctx, q, nid)
	if err != nil {
		return api.Note{}, notFound(err, errNotFound)
	}
	period, err := s.store.Period(ctx, q, t.PeriodID, store.LockShare)
	if err != nil {
		return api.Note{}, err
	}
	if period.Status == api.PeriodClosed {
		return api.Note{}, errPeriodClosed
	}
	ok, err := s.trashAccess(ctx, q, p, period, t)
	if err != nil {
		return api.Note{}, err
	}
	if !ok {
		return api.Note{}, errNotFound
	}
	if err := s.store.RestoreNote(ctx, q, nid); err != nil {
		return api.Note{}, err
	}
	n, err := s.store.Note(ctx, q, nid, store.LockNone)
	if err != nil {
		return api.Note{}, err
	}
	if err := s.noteAccess(ctx, q, p, period, &n); err != nil {
		return api.Note{}, err
	}
	if err := s.noteEvent(r, q, p, &n, "note.restore", "", nil, map[string]any{"title": n.Title}); err != nil {
		return api.Note{}, err
	}
	return noteSummary(n), nil
}

// --- AI blocks: add, change, undo ---

// aiBlockSource is the source of blocks the AI of r writes.
func (s *Server) aiBlockSource(r *http.Request) *api.BlockSource {
	c := aiCallerOf(r.Context())
	src := &api.BlockSource{Kind: api.BlockSourceAI, Name: "AI", At: s.now().UTC().Truncate(time.Second)}
	if c != nil {
		cid := c.conn.ID
		src.Name, src.ConnectionID = c.conn.Name, &cid
	}
	return src
}

// markAIBlocks gives new blocks an ID and the AI's source.
func markAIBlocks(blocks []api.NoteBlock, src *api.BlockSource) []string {
	ids := []string{}
	for i := range blocks {
		blocks[i].ID = "b-" + id.New().String()
		blocks[i].Source = src
		ids = append(ids, blocks[i].ID)
	}
	return ids
}

// sectionEnd is the index after the section a heading at i opens: up to the
// next heading of the same or a higher level.
func sectionEnd(content []api.NoteBlock, i int) int {
	level := content[i].Level
	for j := i + 1; j < len(content); j++ {
		if content[j].Type == api.BlockHeading && content[j].Level <= level {
			return j
		}
	}
	return len(content)
}

func normTitle(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// insertIntoSection puts blocks at the end of the section headed section
// (matched without case), or under a new heading at the end of the note
// when there is none. section empty: at the end.
func insertIntoSection(content []api.NoteBlock, section string, blocks []api.NoteBlock, src *api.BlockSource) ([]api.NoteBlock, []string) {
	section = strings.TrimSpace(section)
	if section == "" {
		return append(content, blocks...), nil
	}
	for i, b := range content {
		if b.Type == api.BlockHeading && normTitle(b.Text) == normTitle(section) {
			at := sectionEnd(content, i)
			out := append(slices.Clone(content[:at]), blocks...)
			return append(out, content[at:]...), nil
		}
	}
	h := api.NoteBlock{Type: api.BlockHeading, Level: 2, Text: section}
	ids := markAIBlocks([]api.NoteBlock{h}, src)
	h.ID, h.Source = ids[0], src
	return append(append(content, h), blocks...), ids
}

// aiNoteWrite runs fn on a note the AI's member may manage, refusing
// while someone else holds the editor lock: an AI never writes over a
// person who is editing.
func (s *Server) aiNoteWrite(r *http.Request, p *principal, nid id.ID, fn func(q store.Querier, period api.Period, n *store.NoteRow) error) error {
	rr := r.Clone(r.Context())
	rr.SetPathValue("noteId", nid.String())
	return s.withNote(rr, p, true, func(q store.Querier, period api.Period, n *store.NoteRow) error {
		if !n.Permissions.Manage {
			return fail(http.StatusForbidden, api.CodeForbidden, "Kamu tidak dapat menulis catatan \""+n.Title+"\" di Space.")
		}
		if n.Lock != nil && !n.Lock.HeldByCaller {
			return &apiError{status: http.StatusConflict, code: api.CodeConflict,
				message: "Catatan \"" + n.Title + "\" sedang disunting " + n.Lock.Editor.DisplayName + ". Coba lagi setelah ia selesai.",
				data:    map[string]any{"reason": "note_locked", "editor": n.Lock.Editor.DisplayName, "until": n.Lock.ExpiresAt}}
		}
		return fn(q, period, n)
	})
}

// appendNoteBlocks adds blocks written by the AI of r to a note, at the end
// of section. It answers the note and the new blocks' IDs.
func (s *Server) appendNoteBlocks(r *http.Request, p *principal, nid id.ID, section string, blocks []api.NoteBlock) (api.Note, []string, error) {
	var out api.Note
	var ids []string
	err := s.aiNoteWrite(r, p, nid, func(q store.Querier, period api.Period, n *store.NoteRow) error {
		src := s.aiBlockSource(r)
		ids = markAIBlocks(blocks, src)
		content, headIDs := insertIntoSection(slices.Clone(n.Content), section, blocks, src)
		ids = append(headIDs, ids...)
		if err := api.ValidateNoteContent(content); err != nil {
			return badRequest(err.Error())
		}
		n.Content = content
		n.Version++
		n.UpdatedAt = s.now().UTC().Truncate(time.Microsecond)
		if err := s.store.SaveNote(r.Context(), q, *n); err != nil {
			return err
		}
		if err := s.noteEvent(r, q, p, n, "note.ai.append", "oleh "+src.Name, nil,
			map[string]any{"blockIds": ids, "bagian": section, "via": src.Name, "version": n.Version}); err != nil {
			return err
		}
		out = n.Note
		return nil
	})
	return out, ids, err
}

// findBlock returns the path to a block by ID: its index, and its index
// among a toggle's children (-1 for a top-level block).
func findBlock(content []api.NoteBlock, bid string) (int, int, bool) {
	for i, b := range content {
		if b.ID == bid {
			return i, -1, true
		}
		for j, c := range b.Children {
			if c.ID == bid {
				return i, j, true
			}
		}
	}
	return 0, 0, false
}

// replaceAIBlock changes one block an AI wrote. A block people wrote is
// never changed by an AI: it adds a block instead.
func (s *Server) replaceAIBlock(r *http.Request, p *principal, nid id.ID, bid string, blocks []api.NoteBlock) (api.Note, error) {
	var out api.Note
	err := s.aiNoteWrite(r, p, nid, func(q store.Querier, period api.Period, n *store.NoteRow) error {
		i, j, ok := findBlock(n.Content, bid)
		if !ok {
			return fail(http.StatusNotFound, api.CodeNotFound, "Blok "+bid+" tidak ada di catatan ini. Baca catatannya lagi untuk ID blok yang benar.")
		}
		old := n.Content[i]
		if j >= 0 {
			old = n.Content[i].Children[j]
		}
		if old.Source == nil || old.Source.Kind != api.BlockSourceAI {
			return fail(http.StatusForbidden, api.CodeForbidden, "Blok ini ditulis orang, bukan AI. AI tidak menimpa tulisan orang: tambahkan blok baru dengan tambah_ke_catatan.")
		}
		if j >= 0 && len(blocks) != 1 {
			return badRequest("Blok di dalam toggle hanya dapat diganti dengan satu blok.")
		}
		src := s.aiBlockSource(r)
		ids := markAIBlocks(blocks, src)
		blocks[0].ID = bid
		ids[0] = bid
		content := slices.Clone(n.Content)
		if j >= 0 {
			t := content[i]
			t.Children = slices.Clone(t.Children)
			t.Children[j] = blocks[0]
			content[i] = t
		} else {
			content = append(append(slices.Clone(content[:i]), blocks...), content[i+1:]...)
		}
		if err := api.ValidateNoteContent(content); err != nil {
			return badRequest(err.Error())
		}
		n.Content = content
		n.Version++
		n.UpdatedAt = s.now().UTC().Truncate(time.Microsecond)
		if err := s.store.SaveNote(r.Context(), q, *n); err != nil {
			return err
		}
		if err := s.noteEvent(r, q, p, n, "note.ai.edit", "oleh "+src.Name, map[string]any{"blocks": []api.NoteBlock{old}},
			map[string]any{"blockIds": ids, "blocks": blocks, "via": src.Name, "version": n.Version}); err != nil {
			return err
		}
		out = n.Note
		return nil
	})
	return out, err
}

// aiEventPayload is what an AI event of a note records.
type aiEventPayload struct {
	BlockIDs []string        `json:"blockIds"`
	Blocks   []api.NoteBlock `json:"blocks"`
	Via      string          `json:"via"`
}

// undoNoteEvent answers POST /api/notes/{noteId}/events/{eventId}/undo:
// undo what an AI did to a note. Added blocks are taken out (only those
// still there), a changed block gets its earlier text back, a note the AI
// made goes to the trash. What people wrote since is kept.
func (s *Server) undoNoteEvent(w http.ResponseWriter, r *http.Request, p *principal) error {
	eid, err := pathID(r, "eventId")
	if err != nil {
		return err
	}
	var out api.Note
	err = s.withNote(r, p, true, func(q store.Querier, period api.Period, n *store.NoteRow) error {
		ctx := r.Context()
		if !n.Permissions.Manage {
			return errForbidden
		}
		if n.Lock != nil && !n.Lock.HeldByCaller {
			return conflict("Catatan sedang disunting " + n.Lock.Editor.DisplayName + ". Coba lagi setelah ia selesai.")
		}
		var action string
		var beforeRaw, afterRaw []byte
		if err := q.QueryRow(ctx, `select action, before, after from note_events where id=$1 and note_id=$2`, eid, n.ID).Scan(&action, &beforeRaw, &afterRaw); err != nil {
			return errNotFound
		}
		var undone bool
		if err := q.QueryRow(ctx, `select exists(select 1 from note_events where note_id=$1 and action='note.ai.undo' and after->>'event'=$2)`, n.ID, eid.String()).Scan(&undone); err != nil {
			return err
		}
		if undone {
			return conflict("Perubahan ini sudah dibatalkan.")
		}
		var before, after aiEventPayload
		json.Unmarshal(beforeRaw, &before)
		json.Unmarshal(afterRaw, &after)
		content := slices.Clone(n.Content)
		switch action {
		case "note.ai.append", "note.ai.create":
			drop := map[string]bool{}
			for _, b := range after.BlockIDs {
				drop[b] = true
			}
			content = slices.DeleteFunc(content, func(b api.NoteBlock) bool { return b.ID != "" && drop[b.ID] })
		case "note.ai.edit":
			if len(before.Blocks) != 1 || len(after.BlockIDs) == 0 {
				return badRequest("Riwayat perubahan ini tidak dapat dibatalkan.")
			}
			drop := map[string]bool{}
			for _, b := range after.BlockIDs[1:] {
				drop[b] = true
			}
			content = slices.DeleteFunc(content, func(b api.NoteBlock) bool { return b.ID != "" && drop[b.ID] })
			if i, j, ok := findBlock(content, after.BlockIDs[0]); ok {
				if j >= 0 {
					t := content[i]
					t.Children = slices.Clone(t.Children)
					t.Children[j] = before.Blocks[0]
					content[i] = t
				} else {
					content[i] = before.Blocks[0]
				}
			}
		default:
			return badRequest("Hanya perubahan oleh AI yang dapat dibatalkan di sini.")
		}
		prev := n.Content
		n.Content = content
		n.Version++
		n.UpdatedAt = s.now().UTC().Truncate(time.Microsecond)
		if err := s.store.SaveNote(ctx, q, *n); err != nil {
			return err
		}
		if err := s.noteEvent(r, q, p, n, "note.ai.undo", "", map[string]any{"blocks": len(prev)},
			map[string]any{"event": eid.String(), "action": action, "version": n.Version}); err != nil {
			return err
		}
		out = n.Note
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.NoteUndoResult{Note: out})
	return nil
}

// --- prokers ---

// isLead reports whether uid leads a division's operations in a period:
// its kadiv or a pendamping (authz.LeadRoles), who make and manage its
// proker.
func (s *Server) isLead(ctx context.Context, q store.Querier, period, division, uid id.ID) (bool, error) {
	ks, err := s.store.DivisionLeads(ctx, q, period, division)
	return slices.Contains(ks, uid), err
}

func (s *Server) prokerView(ctx context.Context, q store.Querier, p *principal, pk *api.Proker) error {
	if p.admin() {
		return nil
	}
	ok, err := s.isLead(ctx, q, pk.PeriodID, pk.OwnerDivisionID, p.User.ID)
	pk.CanManage = ok
	return err
}

// prokerReader refuses a caller who is not a board member of the period
// (or the shared admin, who reads).
func (s *Server) prokerReader(ctx context.Context, q store.Querier, p *principal, period id.ID) error {
	if p.admin() {
		return nil
	}
	ok, err := s.store.ActivePeriodMember(ctx, q, period, p.User.ID)
	if err != nil {
		return err
	}
	if !ok {
		return errNotFound
	}
	return nil
}

func (s *Server) listProkers(w http.ResponseWriter, r *http.Request, p *principal) error {
	pid, err := pathID(r, "periodId")
	if err != nil {
		return err
	}
	var out []api.Proker
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		if err := s.prokerReader(r.Context(), q, p, pid); err != nil {
			return err
		}
		list, err := s.store.Prokers(r.Context(), q, pid)
		if err != nil {
			return err
		}
		for i := range list {
			if err := s.prokerView(r.Context(), q, p, &list[i]); err != nil {
				return err
			}
		}
		out = list
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Proker]{Items: nonNil(out)})
	return nil
}

func (s *Server) getProker(w http.ResponseWriter, r *http.Request, p *principal) error {
	kid, err := pathID(r, "prokerId")
	if err != nil {
		return err
	}
	var out api.Proker
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		pk, err := s.store.Proker(r.Context(), q, kid)
		if err != nil {
			return notFound(err, errNotFound)
		}
		if err := s.prokerReader(r.Context(), q, p, pk.PeriodID); err != nil {
			return err
		}
		out = pk
		return s.prokerView(r.Context(), q, p, &out)
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// prokerNoteContent is the main note of a new proker.
func prokerNoteContent() []api.NoteBlock {
	out := []api.NoteBlock{}
	for _, h := range []string{"Ringkasan proker", "Rapat inti", "Rapat divisi", "Evaluasi", "Keputusan penting", "Tindak lanjut"} {
		out = append(out, api.NoteBlock{Type: api.BlockHeading, Level: 2, Text: h})
	}
	return out
}

// createProkerTx makes a proker and its main note. Only the kadiv of the
// organising division makes one (1.1 decision 2).
func (s *Server) createProkerTx(r *http.Request, q store.Querier, p *principal, periodID id.ID, req api.ProkerRequest) (api.Proker, error) {
	ctx := r.Context()
	if p.admin() {
		return api.Proker{}, errForbidden
	}
	name, err := text(req.Name, "nama proker", 1, 120)
	if err != nil {
		return api.Proker{}, err
	}
	if req.Visibility != "" && !api.ValidNoteVisibility(req.Visibility) {
		return api.Proker{}, badRequest("Visibilitas catatan harus private, division atau pengurus.")
	}
	period, err := s.store.Period(ctx, q, periodID, store.LockUpdate)
	if err != nil {
		return api.Proker{}, notFound(err, errNotFound)
	}
	if period.Status == api.PeriodClosed {
		return api.Proker{}, errPeriodClosed
	}
	if _, err := s.lockedAccount(r, q, p); err != nil {
		return api.Proker{}, err
	}
	if req.DivisionID == id.Nil {
		// The caller's own division they lead (kadiv or pendamping), when
		// only one.
		rows, err := q.Query(ctx, `select division_id from memberships where period_id=$1 and user_id=$2 and role=any($3) and removed_at is null`, period.ID, p.User.ID, authz.LeadRoles)
		if err != nil {
			return api.Proker{}, err
		}
		var divs []id.ID
		for rows.Next() {
			var d id.ID
			if err := rows.Scan(&d); err != nil {
				rows.Close()
				return api.Proker{}, err
			}
			divs = append(divs, d)
		}
		rows.Close()
		if len(divs) == 1 {
			req.DivisionID = divs[0]
		}
	}
	kadiv, err := s.isLead(ctx, q, period.ID, req.DivisionID, p.User.ID)
	if err != nil {
		return api.Proker{}, err
	}
	if !kadiv {
		return api.Proker{}, fail(http.StatusForbidden, api.CodeForbidden, "Proker dibuat oleh kadiv atau pendamping divisi penyelenggara.")
	}
	now := s.now().UTC().Truncate(time.Microsecond)
	pk := api.Proker{ID: id.New(), PeriodID: period.ID, OwnerDivisionID: req.DivisionID, Name: name,
		CreatedBy: taskPerson(p), CreatedAt: now, UpdatedAt: now}
	if req.ChairID != nil && *req.ChairID != id.Nil {
		ok, err := s.store.ActivePeriodMember(ctx, q, period.ID, *req.ChairID)
		if err != nil {
			return api.Proker{}, err
		}
		if !ok {
			return api.Proker{}, badRequest("Ketua proker harus pengurus aktif periode ini.")
		}
		pk.Chair = &api.PersonRef{ID: *req.ChairID}
	}
	if err := s.store.InsertProker(ctx, q, pk); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return api.Proker{}, conflict("Sudah ada proker bernama \"" + name + "\" di periode ini.")
		}
		return api.Proker{}, err
	}
	// The main note, in the organising division's Space.
	spaces, err := s.store.Spaces(ctx, q, period.ID)
	if err != nil {
		return api.Proker{}, err
	}
	var sid id.ID
	for _, sp := range spaces {
		if sp.Kind == api.SpaceDivision && sp.HasDivision(req.DivisionID) {
			sid = sp.ID
			break
		}
	}
	if sid == id.Nil {
		return api.Proker{}, badRequest("Divisi penyelenggara belum punya Space di periode ini.")
	}
	vis := prokerNoteVisibility(req.Visibility)
	n := store.NoteRow{Note: api.Note{ID: id.New(), SpaceID: sid, PeriodID: period.ID, OwnerDivisionID: req.DivisionID,
		Title: "Catatan proker — " + name, Content: prokerNoteContent(), TemplateKind: api.TemplateFree, Version: 1,
		CreatedBy: taskPerson(p), CreatedAt: now, UpdatedAt: now,
		Kind: api.NoteKindProker, Visibility: vis, Proker: &api.ProkerRef{ID: pk.ID, Name: name}}}
	if err := s.store.InsertNote(ctx, q, n); err != nil {
		return api.Proker{}, err
	}
	pk.NoteID = &n.ID
	if err := s.store.UpdateProker(ctx, q, pk); err != nil {
		return api.Proker{}, err
	}
	if err := s.noteEvent(r, q, p, &n, "note.create", "proker", nil, n.Note); err != nil {
		return api.Proker{}, err
	}
	if err := s.record(r, q, p, store.AuditEvent{Action: "proker.create", TargetType: "proker", TargetID: &pk.ID, PeriodID: &period.ID,
		ScopeType: "division", ScopeID: &pk.OwnerDivisionID, After: pk}); err != nil {
		return api.Proker{}, err
	}
	out, err := s.store.Proker(ctx, q, pk.ID)
	if err != nil {
		return api.Proker{}, err
	}
	return out, s.prokerView(ctx, q, p, &out)
}

func (s *Server) createProker(w http.ResponseWriter, r *http.Request, p *principal) error {
	pid, err := pathID(r, "periodId")
	if err != nil {
		return err
	}
	var req api.ProkerRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var out api.Proker
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		out, err = s.createProkerTx(r, q, p, pid, req)
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// updateProker answers PATCH /api/prokers/{prokerId}: name and chair, by
// the organising division's kadiv.
func (s *Server) updateProker(w http.ResponseWriter, r *http.Request, p *principal) error {
	kid, err := pathID(r, "prokerId")
	if err != nil {
		return err
	}
	var req api.ProkerRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var out api.Proker
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx := r.Context()
		pk, err := s.store.Proker(ctx, q, kid)
		if err != nil {
			return notFound(err, errNotFound)
		}
		period, err := s.store.Period(ctx, q, pk.PeriodID, store.LockUpdate)
		if err != nil {
			return err
		}
		if period.Status == api.PeriodClosed {
			return errPeriodClosed
		}
		if p.admin() {
			return errForbidden
		}
		if ok, err := s.isLead(ctx, q, pk.PeriodID, pk.OwnerDivisionID, p.User.ID); err != nil {
			return err
		} else if !ok {
			return fail(http.StatusForbidden, api.CodeForbidden, "Proker diubah oleh kadiv divisi penyelenggara.")
		}
		before := pk
		if strings.TrimSpace(req.Name) != "" {
			if pk.Name, err = text(req.Name, "nama proker", 1, 120); err != nil {
				return err
			}
		}
		if req.ChairID != nil {
			pk.Chair = nil
			if *req.ChairID != id.Nil {
				ok, err := s.store.ActivePeriodMember(ctx, q, pk.PeriodID, *req.ChairID)
				if err != nil {
					return err
				}
				if !ok {
					return badRequest("Ketua proker harus pengurus aktif periode ini.")
				}
				pk.Chair = &api.PersonRef{ID: *req.ChairID}
			}
		}
		pk.UpdatedAt = s.now().UTC().Truncate(time.Microsecond)
		if err := s.store.UpdateProker(ctx, q, pk); err != nil {
			if errors.Is(err, store.ErrConflict) {
				return conflict("Sudah ada proker bernama \"" + pk.Name + "\" di periode ini.")
			}
			return err
		}
		if err := s.record(r, q, p, store.AuditEvent{Action: "proker.update", TargetType: "proker", TargetID: &pk.ID, PeriodID: &pk.PeriodID,
			ScopeType: "division", ScopeID: &pk.OwnerDivisionID, Before: before, After: pk}); err != nil {
			return err
		}
		out, err = s.store.Proker(ctx, q, pk.ID)
		if err != nil {
			return err
		}
		return s.prokerView(ctx, q, p, &out)
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// applyMeetingProker sets a meeting's proker and notulen from req (nil
// keeps, the zero ID removes) and gives a proker meeting without a note
// its own note, of kind rapat, linked to the proker.
func (s *Server) applyMeetingProker(r *http.Request, q store.Querier, p *principal, m *api.Meeting, req api.MeetingRequest) error {
	ctx := r.Context()
	if req.ProkerID == nil && req.NotetakerID == nil {
		return nil
	}
	var proker, notetaker *id.ID
	if m.Proker != nil {
		v := m.Proker.ID
		proker = &v
	}
	if m.Notetaker != nil {
		v := m.Notetaker.ID
		notetaker = &v
	}
	var pk *api.Proker
	if req.ProkerID != nil {
		proker = nil
		m.Proker = nil
		if *req.ProkerID != id.Nil {
			got, err := s.store.Proker(ctx, q, *req.ProkerID)
			if err != nil || got.PeriodID != m.PeriodID {
				return badRequest("Proker tidak ditemukan di periode rapat ini.")
			}
			pk = &got
			proker = &got.ID
			m.Proker = &api.ProkerRef{ID: got.ID, Name: got.Name}
		}
	}
	if req.NotetakerID != nil {
		notetaker = nil
		m.Notetaker = nil
		if *req.NotetakerID != id.Nil {
			ok, err := s.store.ActivePeriodMember(ctx, q, m.PeriodID, *req.NotetakerID)
			if err != nil {
				return err
			}
			if !ok {
				return badRequest("Notulen harus pengurus aktif periode ini.")
			}
			notetaker = req.NotetakerID
			var name string
			if err := q.QueryRow(ctx, `select display_name from users where id=$1`, *notetaker).Scan(&name); err != nil {
				return err
			}
			m.Notetaker = &api.PersonRef{ID: *notetaker, DisplayName: name}
		}
	}
	if err := s.store.SetMeetingProker(ctx, q, m.ID, proker, notetaker); err != nil {
		return err
	}
	if pk == nil || m.NoteID != nil || m.Cancelled {
		return nil
	}
	now := s.now().UTC().Truncate(time.Microsecond)
	content := meetingNoteContent(*m)
	template := api.TemplateMeeting
	if strings.Contains(strings.ToLower(m.Title), "eval") {
		content, template = builtinTemplateContent(api.TemplateEvaluation), api.TemplateEvaluation
	}
	n := store.NoteRow{Note: api.Note{ID: id.New(), SpaceID: m.SpaceID, PeriodID: m.PeriodID, OwnerDivisionID: m.OwnerDivisionID,
		Title: m.Title, Content: content, TemplateKind: template, MeetingID: &m.ID, Version: 1, CreatedBy: taskPerson(p),
		CreatedAt: now, UpdatedAt: now}}
	if err := s.fillNoteMeta(ctx, q, &n, api.NoteKindRapat, "", &pk.ID, true); err != nil {
		return err
	}
	if err := s.store.InsertNote(ctx, q, n); err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `update meetings set note_id=$2 where id=$1 and note_id is null`, m.ID, n.ID); err != nil {
		return err
	}
	m.NoteID = &n.ID
	return s.noteEvent(r, q, p, &n, "note.create", "rapat proker", nil, n.Note)
}

// --- the notulen chain (1.1 decision 3) ---

// notulenSteps: H+1 the notulen, H+2 the ketua proker, H+3 the kadiv, each
// at 09.00 in the meeting's zone, while the meeting's note is still empty.
const notulenHour = 9

// scheduleNotulen queues the notulen chain for meetings that ended in the
// last four days and whose note is empty. Each step is queued once (its
// event key) and only on its own day, never back-filled later. It rides on
// the scheduler's tick and its delivery (device and WhatsApp).
func (s *Server) scheduleNotulen(ctx context.Context, q store.Querier) error {
	now := s.now().UTC()
	list, err := s.store.UnfilledMeetings(ctx, q, now.Add(-4*24*time.Hour), now)
	if err != nil {
		return err
	}
	for _, m := range list {
		loc := zoneOrWIB(m.TimeZone)
		end := m.EndsAt.In(loc)
		for step := 1; step <= 3; step++ {
			slot := time.Date(end.Year(), end.Month(), end.Day()+step, notulenHour, 0, 0, 0, loc)
			if now.Before(slot) || !now.Before(slot.Add(24*time.Hour)) {
				continue
			}
			recipients, err := s.notulenRecipients(ctx, q, m, step)
			if err != nil {
				return err
			}
			if len(recipients) == 0 {
				continue
			}
			title := "Notulen belum diisi: " + m.Title
			body := "Catatan rapat \"" + m.Title + "\" belum diisi."
			if m.Proker != "" {
				body = "Catatan rapat \"" + m.Title + "\" (proker " + m.Proker + ") belum diisi."
			}
			switch step {
			case 2:
				body += " Notulen sudah diingatkan kemarin; mohon bantu pastikan, ketua proker."
			case 3:
				body += " Sudah tiga hari; notulen dan ketua proker sudah diingatkan."
			}
			key := "notulen:" + m.ID.String() + ":" + strconv.Itoa(step)
			space := m.SpaceID
			if err := s.enqueue(ctx, q, key, "ping", m.ID, int64(step), &space, title, body, m.TimeZone, slot, recipients, []string{"device", "whatsapp"},
				deliveryMessage{Key: "notulen", Args: []string{m.Title, body}, RelatedKind: "meeting", RelatedID: m.ID}); err != nil {
				return err
			}
		}
	}
	return nil
}

// notulenRecipients is who hears step of the chain. Step 1 is the
// notulen (or the organiser when none was chosen), step 2 the ketua proker
// (or the organiser), step 3 the kadiv of the organising division.
func (s *Server) notulenRecipients(ctx context.Context, q store.Querier, m store.UnfilledMeeting, step int) ([]id.ID, error) {
	switch step {
	case 1:
		if m.Notetaker != nil {
			return []id.ID{*m.Notetaker}, nil
		}
		return []id.ID{m.OrganizerID}, nil
	case 2:
		if m.Chair != nil {
			return []id.ID{*m.Chair}, nil
		}
		return []id.ID{m.OrganizerID}, nil
	}
	return s.store.DivisionLeads(ctx, q, m.PeriodID, m.OwnerDivisionID)
}

// keepBlockMeta gives back the ID and AI source of blocks a client wrote
// back without them: clients before 1.1 do not know these fields and drop
// them on save. A block keeps them when its content is unchanged; an
// edited block becomes the person's.
func keepBlockMeta(old, next []api.NoteBlock) []api.NoteBlock {
	bare := func(b api.NoteBlock) string {
		b.ID, b.Source = "", nil
		for i := range b.Children {
			b.Children[i].ID, b.Children[i].Source = "", nil
		}
		raw, _ := json.Marshal(b)
		return string(raw)
	}
	pool := map[string][]api.NoteBlock{}
	seen := map[string]bool{}
	for _, b := range next {
		if b.ID != "" {
			seen[b.ID] = true
		}
	}
	for _, b := range old {
		if b.ID != "" && !seen[b.ID] {
			k := bare(cloneBlock(b))
			pool[k] = append(pool[k], b)
		}
	}
	if len(pool) == 0 {
		return next
	}
	out := slices.Clone(next)
	for i, b := range out {
		if b.ID != "" {
			continue
		}
		k := bare(cloneBlock(b))
		if c := pool[k]; len(c) > 0 {
			out[i].ID, out[i].Source = c[0].ID, c[0].Source
			pool[k] = c[1:]
		}
	}
	return out
}

func cloneBlock(b api.NoteBlock) api.NoteBlock {
	b.Children = slices.Clone(b.Children)
	return b
}

// prokerNoteVisibility is who reads a new proker's main note: the one asked
// for, else every pengurus of the period.
func prokerNoteVisibility(v string) string {
	if v == "" {
		return api.NoteVisibilityPengurus
	}
	return v
}
