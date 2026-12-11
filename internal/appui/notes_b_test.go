package appui

import (
	"context"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

func TestNoteKindCountsAndUndone(t *testing.T) {
	items := []api.Note{{Kind: api.NoteKindProker}, {Kind: api.NoteKindRapat}, {Kind: api.NoteKindRapat}, {}}
	got := noteKindCounts(items)
	if got[api.NoteKindRapat] != 2 || got[api.NoteKindProker] != 1 || got[""] != 1 {
		t.Fatalf("counts %v", got)
	}
	append1, append2 := id.New(), id.New()
	events := []api.NoteEvent{
		{ID: id.New(), Action: "note.ai.undo", After: map[string]any{"event": append1.String(), "action": "note.ai.append"}},
		{ID: append1, Action: "note.ai.append"},
		{ID: append2, Action: "note.ai.edit"},
		{ID: id.New(), Action: "note.update"},
	}
	undone := noteUndoneEvents(events)
	if !undone[append1] || undone[append2] {
		t.Fatalf("undone %v", undone)
	}
	if noteAIEvent(events[1], undone) || !noteAIEvent(events[2], undone) || noteAIEvent(events[3], undone) {
		t.Error("undoable events wrong")
	}
	if l := noteEventLabel("note.ai.append"); l != "AI menambah blok" {
		t.Errorf("label %q", l)
	}
}

// trashNoteAPI is the C2 fake with the 1.1 trash and undo.
type trashNoteAPI struct {
	*c2NoteAPI
	trashed  []api.TrashedNote
	restored []id.ID
	undone   []id.ID
}

func (f *trashNoteAPI) NoteTrash(context.Context, id.ID) ([]api.TrashedNote, error) {
	return f.trashed, nil
}

func (f *trashNoteAPI) RestoreNote(_ context.Context, nid id.ID) (api.Note, error) {
	f.restored = append(f.restored, nid)
	return api.Note{ID: nid}, nil
}

func (f *trashNoteAPI) UndoNoteEvent(_ context.Context, _, eid id.ID) (api.Note, error) {
	f.undone = append(f.undone, eid)
	return api.Note{}, nil
}

// The list shows each kind with its count and filters by it; Sampah lists
// the deleted notes with Pulihkan; an AI change in Riwayat has Batalkan (TestNoteKindCountsAndUndone).
func TestNotesBListTrashUndo(t *testing.T) {
	h, f := c2Harness(t, true)
	tr := &trashNoteAPI{c2NoteAPI: f, trashed: []api.TrashedNote{{ID: id.New(), Title: "Draf lama (contoh)", Kind: api.NoteKindPribadi, DeletedAt: time.Now(), CanRestore: true}}}
	h.app.api = tr
	ref := &api.ProkerRef{ID: id.New(), Name: "ITC (contoh)"}
	base := h.app.notes.items[0]
	base.Kind, base.Proker = api.NoteKindRapat, ref
	h.app.notes.items = []api.Note{base,
		{ID: id.New(), SpaceID: base.SpaceID, Title: "Catatan proker — ITC (contoh)", Kind: api.NoteKindProker, Proker: ref},
		{ID: id.New(), SpaceID: base.SpaceID, Title: "Ide konten (contoh)", Kind: api.NoteKindPribadi, Visibility: api.NoteVisibilityPrivate}}
	openNotes(h)
	for _, want := range []string{"Saring: Semua (3)", "Saring: Proker (1)", "Saring: Rapat/Notulensi (1)", "Saring: Pribadi (1)"} {
		if _, ok := h.tt.Find(want); !ok {
			t.Errorf("no chip %q", want)
		}
	}
	h.click("Saring: Pribadi (1)")
	if h.tt.HasText("Catatan proker — ITC (contoh)") {
		t.Error("filter kept a proker note")
	}
	h.click("Saring: Semua (3)")
	h.click("Sampah")
	h.settle()
	h.tt.Frame()
	h.want("Draf lama (contoh)")
	h.click("Pulihkan")
	h.settle()
	if len(tr.restored) != 1 {
		t.Errorf("restored %v", tr.restored)
	}
}

func (f *trashNoteAPI) SpaceNotes(context.Context, id.ID) ([]api.Note, error) {
	return []api.Note{f.note}, nil
}

func (f *trashNoteAPI) NoteTemplates(context.Context, id.ID) ([]api.NoteTemplate, error) {
	return nil, nil
}
