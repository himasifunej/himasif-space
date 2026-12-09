package appui

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
)

// f07NoteAPI creates notes and grants the editor as the server does
// (acquireNoteLock): a free or expired lock is granted, a live one held by
// someone else is a conflict.
type f07NoteAPI struct {
	*c2NoteAPI
	acquires int
}

func (f *f07NoteAPI) CreateNote(_ context.Context, sid id.ID, req api.NoteCreateRequest) (api.Note, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := f.note
	n.ID, n.SpaceID, n.Title, n.Version, n.MeetingID, n.Lock = id.New(), sid, req.Title, 1, nil, nil
	n.Content = []api.NoteBlock{{Type: api.BlockParagraph, Spans: []api.Span{{Text: "Agenda 1."}}}}
	n.Permissions = api.NotePermissions{Manage: true, Comment: true}
	f.note = n
	return cloneNote(n), nil
}

func (f *f07NoteAPI) AcquireNoteLock(context.Context, id.ID) (api.NoteLock, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.acquires++
	if l := f.note.Lock; l != nil && !l.HeldByCaller && time.Now().Before(l.ExpiresAt) {
		return api.NoteLock{}, &client.Error{Status: http.StatusConflict, Code: api.CodeConflict, Message: l.Editor.DisplayName + " sedang mencatat."}
	}
	lock := api.NoteLock{Editor: api.PersonRef{ID: f.user.ID, DisplayName: f.user.DisplayName}, AcquiredAt: time.Now(), ExpiresAt: time.Now().Add(5 * time.Minute), HeldByCaller: true}
	f.note.Lock = &lock
	return lock, nil
}

func f07Harness(t *testing.T) (*harness, *f07NoteAPI) {
	h, c2 := c2Harness(t, false)
	f := &f07NoteAPI{c2NoteAPI: c2}
	h.app.api = f
	h.tt.SetSize(1440, 900)
	h.app.router.Push(PathSpaces)
	h.app.chrome.tab = "Catatan"
	h.tt.Frame()
	return h, f
}

// F07: the creator of a new note writes at once, without "Ambil editor".
func TestNoteCreatorGetsTheEditor(t *testing.T) {
	h, f := f07Harness(t)
	a := h.app
	a.beginNote()
	a.notes.share.fromMeeting = false
	a.notes.newTitle = "Rapat kerja Desember"
	a.createNote()
	drainNotes(t, h)
	drainNotes(t, h)
	h.tt.Frame()
	if f.acquires != 1 || !a.notesCanEdit() {
		t.Fatalf("creator did not get the editor: acquires %d, can edit %v", f.acquires, a.notesCanEdit())
	}
	h.want("Kamu memegang editor")
	h.dontWant("Ambil editor untuk menulis")
	if !a.notes.editor.editable {
		t.Fatal("the new note's document is read-only")
	}
}

// Opening a note made by someone else does not take its editor by
// itself, nor does a new note whose editor somebody already holds.
func TestNoteAutoEditorOnlyForOwnFreshNote(t *testing.T) {
	h, f := f07Harness(t)
	a := h.app
	a.notes.note.Permissions.Manage = true
	a.openNote(a.notes.items[0].ID)
	drainNotes(t, h)
	if f.acquires != 0 || a.notesCanEdit() {
		t.Fatalf("opening a note took its editor: acquires %d", f.acquires)
	}

	a.notes.autoEdit = a.notes.selected // as if just created, but held
	a.loadNoteDetail(true)
	drainNotes(t, h)
	if f.acquires != 0 || a.notesCanEdit() {
		t.Fatalf("auto editor took a live lock: acquires %d", f.acquires)
	}
}

// F07: a click into the text without the editor says what to do, in one
// line under the document, with the button; it no longer does nothing.
func TestNoteClickWithoutEditorShowsTakePrompt(t *testing.T) {
	h, f := f07Harness(t)
	a := h.app
	f.note.Lock, f.note.Permissions.Manage = nil, true
	a.notes.note.Lock, a.notes.note.Permissions.Manage = nil, true
	h.tt.Frame()
	h.dontWant("Ambil editor untuk menulis")
	h.click("Rapat berikutnya Senin 16 Nov di sekretariat.")
	h.tt.Frame()
	h.want("Ambil editor untuk menulis")
	captureNativeUI(t, h, "b3-catatan-ajakan-editor-1440")
	h.click("Ambil editor dan mulai menulis")
	drainNotes(t, h)
	h.tt.Frame()
	if f.acquires != 1 || !a.notesCanEdit() || a.notes.takePrompt {
		t.Fatalf("the prompt's button did not take the editor: acquires %d prompt %v", f.acquires, a.notes.takePrompt)
	}
	h.dontWant("Ambil editor untuk menulis")

	// Someone else writing: the line names them and offers the takeover
	// confirmation, never a silent takeover.
	h2, f2 := f07Harness(t)
	h2.app.notes.note.Permissions.Manage = true
	f2.note.Permissions.Manage = true
	h2.tt.Frame()
	h2.click("Rapat berikutnya Senin 16 Nov di sekretariat.")
	h2.tt.Frame()
	h2.want("Sinta Notulis sedang mencatat. Ambil alih editor untuk menulis.")
	h2.tt.SetSize(390, 844)
	h2.tt.Frame()
	captureNativeUI(t, h2, "b3-catatan-ajakan-editor-390")
	h2.tt.SetSize(1440, 900)
	h2.tt.Frame()
	h2.click("Ambil alih editor")
	h2.tt.Frame()
	if !h2.app.notes.takeoverConfirm || f2.acquires != 0 {
		t.Fatalf("takeover skipped its confirmation: confirm %v acquires %d", h2.app.notes.takeoverConfirm, f2.acquires)
	}

	// A reader without the right to manage gets no prompt.
	h3, _ := f07Harness(t)
	h3.click("Rapat berikutnya Senin 16 Nov di sekretariat.")
	h3.tt.Frame()
	h3.dontWant("Ambil editor untuk menulis")
}
