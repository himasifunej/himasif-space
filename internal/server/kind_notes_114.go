package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// Refleksi and List hari-H are notes of their own kinds (#113 contract,
// migration 0047): each list hari-H and each member's reflection has a
// note in the division's Space, of kind list_hari_h (visible to the
// division) or refleksi (private: its writer only). The feature's own
// tables stay the source of truth and of the read rules (Kaderisasi,
// kadiv, BPH read reflections there); the note is how the work shows up
// among the Space's notes, with its kind, and refers back by note_id.

// divisionSpace is the period's own Space of a division, or nil.
func divisionSpace(ctx context.Context, q store.Querier, periodID, divisionID id.ID) (*id.ID, error) {
	var sid id.ID
	err := q.QueryRow(ctx, `select s.id from spaces s join space_divisions sd on sd.space_id=s.id and sd.period_id=s.period_id
		where s.period_id=$1 and sd.division_id=$2 and s.kind='division' order by s.created_at limit 1`, periodID, divisionID).Scan(&sid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sid, nil
}

// prokerByName is the period's proker whose name matches, or nil.
func (s *Server) prokerByName(ctx context.Context, q store.Querier, periodID id.ID, name string) *id.ID {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	pks, err := s.store.Prokers(ctx, q, periodID)
	if err != nil {
		return nil
	}
	for _, pk := range pks {
		if strings.EqualFold(strings.TrimSpace(pk.Name), name) {
			pid := pk.ID
			return &pid
		}
	}
	return nil
}

// kindNote creates, or when existing is set rewrites, the note of a
// list hari-H or a reflection. It returns the note's id, or nil when the
// division has no Space in the period (the feature works without it).
func (s *Server) kindNote(r *http.Request, q store.Querier, p *principal, existing *id.ID, periodID, divisionID id.ID,
	title, kind, visibility string, prokerID *id.ID, content []api.NoteBlock) (*id.ID, error) {
	ctx := r.Context()
	now := s.now().UTC().Truncate(time.Microsecond)
	if existing != nil {
		n, err := s.store.Note(ctx, q, *existing, store.LockUpdate)
		if err == nil {
			n.Title, n.Content, n.Version, n.UpdatedAt = title, content, n.Version+1, now
			return existing, s.store.SaveNote(ctx, q, n)
		}
		if !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		// The note was deleted: make a new one.
	}
	sid, err := divisionSpace(ctx, q, periodID, divisionID)
	if err != nil || sid == nil {
		return nil, err
	}
	n := store.NoteRow{Note: api.Note{ID: id.New(), SpaceID: *sid, PeriodID: periodID, OwnerDivisionID: divisionID,
		Title: title, Content: content, TemplateKind: api.TemplateFree, Version: 1, CreatedBy: taskPerson(p), CreatedAt: now, UpdatedAt: now}}
	if err := s.fillNoteMeta(ctx, q, &n, kind, visibility, prokerID, false); err != nil {
		return nil, err
	}
	if err := s.store.InsertNote(ctx, q, n); err != nil {
		return nil, err
	}
	// The event keeps the kind, not a reflection's answers.
	if err := s.noteEvent(r, q, p, &n, "note.create", kind, nil, map[string]any{"title": n.Title, "kind": n.Kind, "visibility": n.Visibility}); err != nil {
		return nil, err
	}
	return &n.ID, nil
}

func kindPara(text string) api.NoteBlock {
	return api.NoteBlock{Type: api.BlockParagraph, Spans: []api.Span{{Text: text}}}
}

// harihNoteCallout is the first block of a list's note. The items live in
// harih_items and show, checked live, at the top of the note itself
// (#121); the note's own blocks stay free text and checklists.
const harihNoteCallout = "Persiapan dan Beres-beres pulang dicentang bersama di bagian atas catatan ini, atau dalam Mode hari-H."

// harihNoteContent is the note's first content: the callout, the proker
// and the date.
func harihNoteContent(l api.HariHList) []api.NoteBlock {
	out := []api.NoteBlock{{Type: api.BlockCallout, Variant: "info", Spans: []api.Span{{Text: harihNoteCallout}}}}
	if l.Proker != "" {
		out = append(out, kindPara("Proker/acara: "+l.Proker))
	}
	if l.EventOn != nil {
		out = append(out, kindPara("Tanggal: "+l.EventOn.String()))
	}
	return out
}

// harihNote makes the list's note once, at creation.
func (s *Server) harihNote(r *http.Request, q store.Querier, p *principal, l api.HariHList, periodID, divisionID id.ID) error {
	nid, err := s.kindNote(r, q, p, nil, periodID, divisionID, l.Title, api.NoteKindListHariH, api.NoteVisibilityDivision,
		s.prokerByName(r.Context(), q, periodID, l.Proker), harihNoteContent(l))
	if err != nil || nid == nil {
		return err
	}
	_, err = q.Exec(r.Context(), `update harih_lists set note_id=$2 where id=$1`, l.ID, *nid)
	return err
}

// reflectionNote writes the member's reflection into their private note
// of kind refleksi, in the Space of their first division of the period.
func (s *Server) reflectionNote(r *http.Request, q store.Querier, p *principal, rd api.ReflectionRound, periodID, fid id.ID, answers []api.ReflectionAnswer) error {
	ctx := r.Context()
	var existing *id.ID
	if err := q.QueryRow(ctx, `select note_id from reflections where id=$1`, fid).Scan(&existing); err != nil {
		return err
	}
	var did id.ID
	err := q.QueryRow(ctx, `select division_id from memberships where period_id=$1 and user_id=$2 and removed_at is null
		order by created_at limit 1`, periodID, p.User.ID).Scan(&did)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	content := []api.NoteBlock{{Type: api.BlockCallout, Variant: "info", Spans: []api.Span{{Text: api.ReflectionNotice}}}}
	for _, qn := range rd.Questions {
		for _, a := range answers {
			if a.QuestionID == qn.ID {
				content = append(content, api.NoteBlock{Type: api.BlockHeading, Level: 3, Text: qn.Text}, kindPara(a.Text))
			}
		}
	}
	title := rd.Title
	if title == "" {
		title = "Refleksi " + rd.Kind
	}
	nid, err := s.kindNote(r, q, p, existing, periodID, did, title, api.NoteKindRefleksi, api.NoteVisibilityPrivate, nil, content)
	if err != nil || nid == nil || existing != nil {
		return err
	}
	_, err = q.Exec(ctx, `update reflections set note_id=$2 where id=$1`, fid, *nid)
	return err
}
