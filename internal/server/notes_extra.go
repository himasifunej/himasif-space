package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// --- editor lock (NTE-06, NTE-08) ---

// acquireNoteLock takes or renews the editor lock. A free, expired, or
// own lock is granted; a live lock held by someone else is a conflict.
func (s *Server) acquireNoteLock(w http.ResponseWriter, r *http.Request, p *principal) error {
	var out api.NoteLock
	err := s.withNote(r, p, true, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		if !n.Permissions.Manage {
			return errForbidden
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		if n.Lock != nil && !n.Lock.HeldByCaller && now.Before(n.Lock.ExpiresAt) {
			return lockConflict(*n.Lock)
		}
		acquired := now
		if n.Lock != nil && n.Lock.HeldByCaller && now.Before(n.Lock.ExpiresAt) {
			acquired = n.Lock.AcquiredAt
		}
		expires := now.Add(noteLockTTL)
		if err := s.store.SetNoteLock(r.Context(), q, n.ID, p.User.ID, p.Session.ID, acquired, expires); err != nil {
			return err
		}
		out = api.NoteLock{Editor: taskPerson(p), AcquiredAt: acquired, ExpiresAt: expires, HeldByCaller: true}
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// takeoverNoteLock takes over a lock held by someone else: allowed when the
// lock is expired (the editor dropped), or a manager forces it. It never
// discards the previous editor's draft (NTE-08).
func (s *Server) takeoverNoteLock(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.NoteLockRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var out api.NoteLock
	err := s.withNote(r, p, true, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		if !n.Permissions.Manage {
			return errForbidden
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		if n.Lock != nil && !n.Lock.HeldByCaller && now.Before(n.Lock.ExpiresAt) && !req.Force {
			return lockConflict(*n.Lock)
		}
		before := map[string]any{"editor": nil}
		if n.Lock != nil {
			before["editor"] = n.Lock.Editor.ID
		}
		expires := now.Add(noteLockTTL)
		if err := s.store.SetNoteLock(r.Context(), q, n.ID, p.User.ID, p.Session.ID, now, expires); err != nil {
			return err
		}
		out = api.NoteLock{Editor: taskPerson(p), AcquiredAt: now, ExpiresAt: expires, HeldByCaller: true}
		return s.noteEvent(r, q, p, n, "note.lock.takeover", "", before, map[string]any{"editor": p.User.ID})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) releaseNoteLock(w http.ResponseWriter, r *http.Request, p *principal) error {
	err := s.withNote(r, p, true, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		if _, err := s.store.ReleaseNoteLock(r.Context(), q, n.ID, p.User.ID, p.Session.ID); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// lockConflict returns a 409 whose error carries the current holder.
func lockConflict(l api.NoteLock) error {
	return &apiError{status: http.StatusConflict, code: api.CodeConflict,
		message: "Note ini sedang diedit oleh " + l.Editor.DisplayName + ".", data: l}
}

// --- drafts (NTE-08) ---

func (s *Server) saveNoteDraft(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.NoteDraftRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if _, err := text(req.Title, "judul draf", 0, 200); err != nil {
		return err
	}
	if err := api.ValidateNoteContent(req.Content); err != nil {
		return badRequest(err.Error())
	}
	var out api.NoteDraft
	err := s.withNote(r, p, true, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		if !n.Permissions.Manage {
			return errForbidden
		}
		if req.BaseVersion < 1 || req.BaseVersion > n.Version {
			return badRequest("Versi dasar draf harus versi note yang sudah ada.")
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		d := api.NoteDraft{Title: req.Title, Content: req.Content, BaseVersion: req.BaseVersion, SavedAt: now}
		d, err := s.store.SaveNoteDraft(r.Context(), q, n.ID, p.User.ID, p.Session.ID, d)
		if err != nil {
			return err
		}
		d.Stale = req.BaseVersion < n.Version
		out = d
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) getNoteDraft(w http.ResponseWriter, r *http.Request, p *principal) error {
	var out api.NoteDraft
	var found bool
	err := s.withNote(r, p, false, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		d, err := s.store.NoteDraft(r.Context(), q, n.ID, p.User.ID, p.Session.ID)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		d.Stale = d.BaseVersion < n.Version
		out, found = d, true
		return nil
	})
	if err != nil {
		return err
	}
	if !found {
		return errNotFound
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) deleteNoteDraft(w http.ResponseWriter, r *http.Request, p *principal) error {
	err := s.withNote(r, p, true, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		_, err := s.store.DeleteNoteDraft(r.Context(), q, n.ID, p.User.ID, p.Session.ID)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// listNoteDrafts lets a read-authorized caller recover their own copies after
// a reconnect, another device's save, or closing the period. No session IDs or
// other accounts' drafts are returned.
func (s *Server) listNoteDrafts(w http.ResponseWriter, r *http.Request, p *principal) error {
	var out []api.NoteDraft
	err := s.withNote(r, p, false, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		drafts, err := s.store.NoteDrafts(r.Context(), q, n.ID, p.User.ID, p.Session.ID)
		if err != nil {
			return err
		}
		for i := range drafts {
			drafts[i].Stale = drafts[i].BaseVersion < n.Version
		}
		out = drafts
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.NoteDraft]{Items: nonNil(out)})
	return nil
}

func (s *Server) deleteNoteRecoveryDraft(w http.ResponseWriter, r *http.Request, p *principal) error {
	draftID, err := pathID(r, "draftId")
	if err != nil {
		return err
	}
	err = s.withNote(r, p, true, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		removed, err := s.store.DeleteNoteDraftByID(r.Context(), q, n.ID, p.User.ID, draftID)
		if err != nil {
			return err
		}
		if !removed {
			return errNotFound
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// --- comments (NTE-06) ---

func (s *Server) addNoteComment(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.NoteCommentRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	body, err := text(req.Body, "komentar", 1, 10000)
	if err != nil {
		return err
	}
	var out api.NoteComment
	err = s.withNote(r, p, true, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		if !n.Permissions.Comment {
			return errForbidden
		}
		out = api.NoteComment{ID: id.New(), Author: taskPerson(p), Body: body, CreatedAt: s.now().UTC().Truncate(time.Microsecond)}
		if err := s.store.AddNoteComment(r.Context(), q, n.ID, out); err != nil {
			return err
		}
		return s.noteEvent(r, q, p, n, "note.comment", "", nil, out)
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// --- attachments (NTE-09) ---

func (s *Server) addNoteAttachment(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.NoteAttachmentRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name, err := text(req.Name, "nama lampiran", 1, 300)
	if err != nil {
		return err
	}
	ct, err := text(req.ContentType, "tipe konten", 0, 200)
	if err != nil {
		return err
	}
	if req.SizeBytes < 0 {
		return badRequest("Ukuran lampiran tidak valid.")
	}
	link := strings.TrimSpace(req.URL)
	status := api.AttachmentPending
	if link != "" {
		if u, err := url.Parse(link); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return badRequest("Tautan lampiran harus http:// atau https://.")
		}
		status = api.AttachmentReady
	}
	var out api.NoteAttachment
	err = s.withNote(r, p, true, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		if !n.Permissions.Manage {
			return errForbidden
		}
		out = api.NoteAttachment{ID: id.New(), Name: name, URL: link, Status: status, ContentType: ct,
			SizeBytes: req.SizeBytes, AddedBy: taskPerson(p), CreatedAt: s.now().UTC().Truncate(time.Microsecond)}
		if err := s.store.AddNoteAttachment(r.Context(), q, n.ID, out); err != nil {
			return err
		}
		return s.noteEvent(r, q, p, n, "note.attachment.add", "", nil, out)
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Server) deleteNoteAttachment(w http.ResponseWriter, r *http.Request, p *principal) error {
	aid, err := pathID(r, "attachmentId")
	if err != nil {
		return err
	}
	err = s.withNote(r, p, true, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		if !n.Permissions.Manage {
			return errForbidden
		}
		removed, err := s.store.DeleteNoteAttachment(r.Context(), q, n.ID, aid)
		if err != nil {
			return err
		}
		if !removed {
			return errNotFound
		}
		if _, err = q.Exec(r.Context(), `update attachment_upload_receipts set removed_at=$3 where id=$1 and note_id=$2 and removed_at is null`, aid, n.ID, s.now()); err != nil {
			return err
		}
		return s.noteEvent(r, q, p, n, "note.attachment.remove", "", map[string]any{"attachmentId": aid}, nil)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// --- links to tasks/reminders (NTE-05, NTE-07) ---

func (s *Server) listNoteLinks(w http.ResponseWriter, r *http.Request, p *principal) error {
	var out []api.NoteLink
	err := s.withNote(r, p, false, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		links, err := s.store.NoteLinks(r.Context(), q, n.ID)
		if err != nil {
			return err
		}
		for _, link := range links {
			visible, err := s.noteLinkVisible(r.Context(), q, p, link.TargetType, link.TargetID)
			if err != nil {
				return err
			}
			if visible {
				out = append(out, link)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.NoteLink]{Items: nonNil(out)})
	return nil
}

// addNoteLink records that a note gave rise to a task or reminder. It is a
// reference only; it does not open the note's content (NTE-07). The caller
// must manage the note and own/authorize the target.
func (s *Server) addNoteLink(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.NoteLinkRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.TargetType != api.NoteLinkTask && req.TargetType != api.NoteLinkReminder {
		return badRequest("targetType harus task atau reminder.")
	}
	if req.TargetID == id.Nil {
		return badRequest("Pilih objek tujuan.")
	}
	var out api.NoteLink
	err := s.withNote(r, p, true, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		if !n.Permissions.Manage {
			return errForbidden
		}
		ctx := r.Context()
		switch req.TargetType {
		case api.NoteLinkTask:
			ok, err := s.noteLinkVisible(ctx, q, p, req.TargetType, req.TargetID)
			if err != nil {
				return err
			}
			if !ok {
				return errNotFound
			}
		case api.NoteLinkReminder:
			// A personal reminder links only from its owner, so a note never
			// exposes someone else's private reminder (PRI-08, NTE-07).
			owned, err := s.store.ReminderOwnedBy(ctx, q, req.TargetID, p.User.ID)
			if err != nil {
				return err
			}
			if !owned {
				return badRequest("Pengingat tujuan tidak ditemukan atau bukan milik Anda.")
			}
		}
		out = api.NoteLink{ID: id.New(), TargetType: req.TargetType, TargetID: req.TargetID,
			CreatedBy: taskPerson(p), CreatedAt: s.now().UTC().Truncate(time.Microsecond)}
		if err := s.store.AddNoteLink(ctx, q, n.ID, out); errors.Is(err, store.ErrConflict) {
			return conflict("Tautan ke objek ini sudah ada.")
		} else if err != nil {
			return err
		}
		return s.noteEvent(r, q, p, n, "note.link.add", "", nil, out)
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Server) deleteNoteLink(w http.ResponseWriter, r *http.Request, p *principal) error {
	lid, err := pathID(r, "linkId")
	if err != nil {
		return err
	}
	err = s.withNote(r, p, true, func(q store.Querier, _ api.Period, n *store.NoteRow) error {
		if !n.Permissions.Manage {
			return errForbidden
		}
		links, err := s.store.NoteLinks(r.Context(), q, n.ID)
		if err != nil {
			return err
		}
		var before *api.NoteLink
		for i := range links {
			if links[i].ID == lid {
				before = &links[i]
				break
			}
		}
		if before == nil {
			return errNotFound
		}
		removed, err := s.store.DeleteNoteLink(r.Context(), q, n.ID, lid)
		if err != nil {
			return err
		}
		if !removed {
			return errNotFound
		}
		return s.noteEvent(r, q, p, n, "note.link.remove", "", before, nil)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// A source note does not authorize its linked objects. Recompute visibility on
// every read so revoked reminder shares or task/Space access also hide links
// and their history. Target reads need no extra period locks: they do not
// mutate the target, and cross-period links must not reverse lock ordering.
func (s *Server) noteLinkVisible(ctx context.Context, q store.Querier, p *principal, kind string, target id.ID) (bool, error) {
	switch kind {
	case api.NoteLinkReminder:
		if p.admin() {
			return false, nil
		}
		_, err := s.store.ReminderVisibleTo(ctx, q, target, p.User.ID)
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return err == nil, err
	case api.NoteLinkTask:
		task, err := s.store.Task(ctx, q, target, store.LockNone)
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		period, err := s.store.Period(ctx, q, task.PeriodID, store.LockNone)
		if err != nil {
			return false, err
		}
		err = s.taskAccess(ctx, q, p, period, &task)
		if errors.Is(err, errForbidden) || errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return err == nil, err
	default:
		return false, nil
	}
}

// Older removal events only stored linkId and cannot prove what they refer to.
// Hide those events rather than expose an unclassified private relationship.
func noteEventLink(event api.NoteEvent) (api.NoteLink, bool) {
	value := event.After
	if event.Action == "note.link.remove" {
		value = event.Before
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return api.NoteLink{}, false
	}
	var link api.NoteLink
	if err := json.Unmarshal(raw, &link); err != nil {
		return link, false
	}
	return link, link.TargetID != id.Nil && (link.TargetType == api.NoteLinkTask || link.TargetType == api.NoteLinkReminder)
}

// --- templates (NTE-02, NTE-09) ---

// listNoteTemplates returns the built-in templates plus the saved templates
// of the space's divisions the caller may read.
func (s *Server) listNoteTemplates(w http.ResponseWriter, r *http.Request, p *principal) error {
	sid, err := pathID(r, "spaceId")
	if err != nil {
		return err
	}
	out := builtinTemplates()
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		view, err := s.spaceView(r.Context(), q, p, sid)
		if err != nil {
			return err
		}
		if !slices.Contains(view.Capabilities, api.CapNotesRead) {
			return errForbidden
		}
		saved, err := s.store.SpaceTemplates(r.Context(), q, sid)
		if err != nil {
			return err
		}
		out = append(out, saved...)
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.NoteTemplate]{Items: out})
	return nil
}

func (s *Server) createNoteTemplate(w http.ResponseWriter, r *http.Request, p *principal) error {
	if p.admin() {
		return errForbidden
	}
	var req api.NoteTemplateRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name, err := text(req.Name, "nama template", 1, 120)
	if err != nil {
		return err
	}
	if err := api.ValidateNoteContent(req.Content); err != nil {
		return badRequest(err.Error())
	}
	sid, err := pathID(r, "spaceId")
	if err != nil {
		return err
	}
	var out api.NoteTemplate
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx, now := r.Context(), s.now().UTC().Truncate(time.Microsecond)
		sp, err := s.store.SpaceByID(ctx, q, sid)
		if err != nil {
			return notFound(err, errNotFound)
		}
		period, err := s.store.Period(ctx, q, sp.PeriodID, store.LockShare)
		if err != nil {
			return err
		}
		if _, err := s.lockedAccount(r, q, p); err != nil {
			return err
		}
		if period.Status == api.PeriodClosed {
			return errPeriodClosed
		}
		did, err := s.ownerDivisionFor(ctx, q, p, sp, period)
		if err != nil {
			return err
		}
		out = api.NoteTemplate{ID: id.New(), SpaceID: &sid, Kind: api.TemplateCustom, Name: name,
			Builtin: false, Content: req.Content, CreatedAt: &now, UpdatedAt: &now}
		if err := s.store.InsertTemplate(ctx, q, out, period.ID, did, p.User.ID, now); err != nil {
			return err
		}
		return s.record(r, q, p, store.AuditEvent{Action: "note.template.create", TargetType: "note_template",
			TargetID: &out.ID, PeriodID: &period.ID, ScopeType: "division", ScopeID: &did, After: out})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Server) updateNoteTemplate(w http.ResponseWriter, r *http.Request, p *principal) error {
	if p.admin() {
		return errForbidden
	}
	var req api.NoteTemplateRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name, err := text(req.Name, "nama template", 1, 120)
	if err != nil {
		return err
	}
	if err := api.ValidateNoteContent(req.Content); err != nil {
		return badRequest(err.Error())
	}
	tid, err := pathID(r, "templateId")
	if err != nil {
		return err
	}
	var out api.NoteTemplate
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx, now := r.Context(), s.now().UTC().Truncate(time.Microsecond)
		tmpl, pid, did, err := s.store.Template(ctx, q, tid)
		if err != nil {
			return notFound(err, errNotFound)
		}
		period, err := s.store.Period(ctx, q, pid, store.LockShare)
		if err != nil {
			return err
		}
		if _, err := s.lockedAccount(r, q, p); err != nil {
			return err
		}
		if period.Status == api.PeriodClosed {
			return errPeriodClosed
		}
		if err := s.requireDivision(ctx, q, p, period, did, api.CapNotesManage); err != nil {
			return err
		}
		before := tmpl
		if err := s.store.UpdateTemplate(ctx, q, tid, name, req.Content, now); err != nil {
			return err
		}
		tmpl.Name, tmpl.Content, tmpl.UpdatedAt = name, req.Content, &now
		out = tmpl
		return s.record(r, q, p, store.AuditEvent{Action: "note.template.update", TargetType: "note_template",
			TargetID: &tid, PeriodID: &pid, ScopeType: "division", ScopeID: &did, Before: before, After: out})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) deleteNoteTemplate(w http.ResponseWriter, r *http.Request, p *principal) error {
	if p.admin() {
		return errForbidden
	}
	tid, err := pathID(r, "templateId")
	if err != nil {
		return err
	}
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx := r.Context()
		tmpl, pid, did, err := s.store.Template(ctx, q, tid)
		if err != nil {
			return notFound(err, errNotFound)
		}
		period, err := s.store.Period(ctx, q, pid, store.LockShare)
		if err != nil {
			return err
		}
		if _, err := s.lockedAccount(r, q, p); err != nil {
			return err
		}
		if period.Status == api.PeriodClosed {
			return errPeriodClosed
		}
		if err := s.requireDivision(ctx, q, p, period, did, api.CapNotesManage); err != nil {
			return err
		}
		if err := s.store.DeleteTemplate(ctx, q, tid); err != nil {
			return err
		}
		return s.record(r, q, p, store.AuditEvent{Action: "note.template.delete", TargetType: "note_template",
			TargetID: &tid, PeriodID: &pid, ScopeType: "division", ScopeID: &did, Before: tmpl})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// requireDivision fails unless the caller holds capability c on division did
// of the period (open-period write check included).
func (s *Server) requireDivision(ctx context.Context, q store.Querier, p *principal, period api.Period, did id.ID, c string) error {
	rr := &http.Request{}
	rr.SetPathValue("periodId", period.ID.String())
	rr.SetPathValue("divisionId", did.String())
	sc, err := s.loadScope(ctx, q, rr, p, store.LockNone)
	if err != nil {
		return err
	}
	return sc.require(c)
}

// --- built-in templates (NTE-03, NTE-04) ---

func heading(level int, text string) api.NoteBlock {
	return api.NoteBlock{Type: api.BlockHeading, Level: level, Text: text}
}
func emptyPara() api.NoteBlock { return api.NoteBlock{Type: api.BlockParagraph, Spans: []api.Span{}} }

func builtinTemplateContent(kind string) []api.NoteBlock {
	for _, t := range builtinTemplates() {
		if t.Kind == kind {
			return t.Content
		}
	}
	return []api.NoteBlock{}
}

// builtinTemplates returns the built-in templates (C5: Notulen rapat
// divisi, Evaluasi, Rapat singkat, Kosong; and Tabel Jadwal). They are not
// rows: the server supplies them so every space has them (NTE-02).
func builtinTemplates() []api.NoteTemplate {
	meeting := meetingTemplateContent(nil)
	schedule := []api.NoteBlock{
		heading(1, "Tabel Jadwal"),
		{Type: api.BlockTable, Columns: []string{"Tanggal", "Jam", "Kegiatan", "PJ", "Keterangan"},
			Rows: [][][]api.Span{{{}, {}, {}, {}, {}}}},
	}
	free := []api.NoteBlock{emptyPara()}
	evaluation := []api.NoteBlock{
		heading(2, "Yang berjalan baik"), bullets(),
		heading(2, "Yang perlu diperbaiki"), bullets(),
		heading(2, "Penyebab"), emptyPara(),
		heading(2, "Rencana perbaikan"), checklist(),
	}
	brief := []api.NoteBlock{
		heading(2, "Topik"), emptyPara(),
		heading(2, "Keputusan"), bullets(),
		heading(2, "Action item"), checklist(),
	}
	return []api.NoteTemplate{
		{ID: id.Nil, SpaceID: nil, Kind: api.TemplateMeeting, Name: "Notulen rapat divisi", Builtin: true, Content: meeting},
		{ID: id.Nil, SpaceID: nil, Kind: api.TemplateEvaluation, Name: "Evaluasi", Builtin: true, Content: evaluation},
		{ID: id.Nil, SpaceID: nil, Kind: api.TemplateBrief, Name: "Rapat singkat", Builtin: true, Content: brief},
		{ID: id.Nil, SpaceID: nil, Kind: api.TemplateFree, Name: "Kosong", Builtin: true, Content: free},
		{ID: id.Nil, SpaceID: nil, Kind: api.TemplateSchedule, Name: "Tabel Jadwal", Builtin: true, Content: schedule},
	}
}
