package appui

import (
	"context"
	"strings"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// harihNoteAPI is the notes fake of C2 with the hari-H calls of 114.
type harihNoteAPI struct {
	*c2NoteAPI
	rf    *refleksiFake
	notes []api.Note
}

func (f *harihNoteAPI) SpaceNotes(context.Context, id.ID) ([]api.Note, error) { return f.notes, nil }
func (f *harihNoteAPI) NoteTemplates(context.Context, id.ID) ([]api.NoteTemplate, error) {
	return nil, nil
}
func (f *harihNoteAPI) Reflections(ctx context.Context, p id.ID) (api.ReflectionOverview, error) {
	return f.rf.Reflections(ctx, p)
}
func (f *harihNoteAPI) OpenReflectionRound(ctx context.Context, p id.ID, r api.ReflectionRoundRequest) (api.ReflectionRound, error) {
	return f.rf.OpenReflectionRound(ctx, p, r)
}
func (f *harihNoteAPI) UpdateReflectionRound(ctx context.Context, r id.ID, u api.ReflectionRoundUpdate) (api.ReflectionRound, error) {
	return f.rf.UpdateReflectionRound(ctx, r, u)
}
func (f *harihNoteAPI) SubmitReflection(ctx context.Context, r id.ID, s api.ReflectionSubmit) (api.Reflection, error) {
	return f.rf.SubmitReflection(ctx, r, s)
}
func (f *harihNoteAPI) ReflectionRecap(ctx context.Context, r id.ID) (api.ReflectionRecap, error) {
	return f.rf.ReflectionRecap(ctx, r)
}
func (f *harihNoteAPI) RoundReflections(ctx context.Context, r id.ID) ([]api.Reflection, error) {
	return f.rf.RoundReflections(ctx, r)
}
func (f *harihNoteAPI) HariHLists(ctx context.Context, p, d id.ID) ([]api.HariHList, error) {
	return f.rf.HariHLists(ctx, p, d)
}
func (f *harihNoteAPI) CreateHariH(ctx context.Context, p, d id.ID, r api.HariHListRequest) (api.HariHList, error) {
	return f.rf.CreateHariH(ctx, p, d, r)
}
func (f *harihNoteAPI) HariH(ctx context.Context, l id.ID) (api.HariHList, error) {
	return f.rf.HariH(ctx, l)
}
func (f *harihNoteAPI) AddHariHItems(ctx context.Context, l id.ID, items []api.HariHItemRequest) (api.HariHList, error) {
	return f.rf.AddHariHItems(ctx, l, items)
}
func (f *harihNoteAPI) CheckHariHItem(ctx context.Context, i id.ID, on bool) (api.HariHList, error) {
	return f.rf.CheckHariHItem(ctx, i, on)
}
func (f *harihNoteAPI) DeleteHariHItem(ctx context.Context, i id.ID) (api.HariHList, error) {
	return f.rf.DeleteHariHItem(ctx, i)
}

// harihNoteHarness opens a note of kind list_hari_h whose list has two
// items, as a member of the division.
func harihNoteHarness(t *testing.T) (*harness, *harihNoteAPI, api.HariHItem) {
	t.Helper()
	h, c2 := c2Harness(t, true)
	h.app.access.spaces[0].Access = api.AccessMember
	n := h.app.notes.note
	n.Kind, n.MeetingID, n.TemplateKind = api.NoteKindListHariH, nil, api.TemplateFree
	n.Title = "Hari-H Gathering (contoh)"
	n.Content = []api.NoteBlock{{Type: api.BlockCallout, Variant: "info", Spans: []api.Span{{Text: harihLegacyCallout}}}, kindParaTest("Bawa jas almamater.")}
	h.app.notes.items[0] = cloneNote(*n)
	c2.note = cloneNote(*n)
	h.app.notes.editor = newNoteDocumentEditor(harihNoteBlocks(*n))
	nid := n.ID
	item := api.HariHItem{ID: id.New(), Section: api.HariHPersiapan, Text: "Kabel roll", Quantity: 2, OwnerName: "Bagas", PICName: "Mira", Position: 1}
	list := api.HariHList{ID: id.New(), Title: n.Title, Proker: "Gathering (contoh)", Total: 2, NoteID: &nid}
	old := api.HariHList{ID: id.New(), Title: "Hari-H Makrab lama (contoh)", Total: 4}
	detail := list
	detail.Items = []api.HariHItem{item, {ID: id.New(), Section: api.HariHPulang, Text: "Sapu ruangan", Position: 2}}
	rf := &refleksiFake{fakeAPI: h.api, checks: map[id.ID]bool{}, lists: []api.HariHList{list, old}, detail: detail}
	f := &harihNoteAPI{c2NoteAPI: c2, rf: rf, notes: h.app.notes.items}
	h.app.api = f
	return h, f, item
}

func kindParaTest(s string) api.NoteBlock {
	return api.NoteBlock{Type: api.BlockParagraph, Spans: []api.Span{{Text: s}}}
}

func hasTextSuffix(h *harness, suffix string) bool {
	for _, s := range h.tt.Texts() {
		if strings.HasSuffix(s, suffix) {
			return true
		}
	}
	return false
}

// A list hari-H shows inside its note: the two parts, the small columns,
// checking with name and time, adding an item, the mode; 114's stale
// pointer to the old page is gone (#121).
func TestHariHInNote(t *testing.T) {
	h, f, item := harihNoteHarness(t)
	openNotes(h)
	h.drain()
	h.want("List hari-H · Hanya Divisi " + h.api.divisions[0].Name)
	// Beside the note's panel the columns are one line under the item.
	h.want("×2 · milik Bagas · PJ Mira")
	h.app.notes.panelPref = 2
	h.tt.Frame()
	for _, s := range []string{"PERSIAPAN", "BERES-BERES PULANG", "Kabel roll", "Jumlah", "Milik", "Dicentang", "×2", "Bagas", "Mira", "Sapu ruangan", "Mode hari-H", "Salin dari acara sebelumnya"} {
		h.want(s)
	}
	h.dontWant(harihLegacyCallout)
	if b := h.app.notes.editor.blocks; len(b) != 1 || b[0].Type != api.BlockParagraph {
		t.Fatalf("editor blocks %+v", b)
	}
	h.click("Centang Kabel roll")
	h.drain()
	if !f.rf.checks[item.ID] {
		t.Fatalf("check not sent: %v", f.rf.checks)
	}
	if !hasTextSuffix(h, " · Ani Wulandari") {
		t.Fatalf("who checked not shown: %v", h.tt.Texts())
	}
	h.app.harihNote.form(api.HariHPersiapan).text = "Lakban x3"
	h.app.harihNote.form(api.HariHPersiapan).owner = "Sekre"
	h.tt.Frame()
	h.click("Tambah")
	h.drain()
	if len(f.rf.addItems) != 1 || f.rf.addItems[0][0].Text != "Lakban" || f.rf.addItems[0][0].Quantity != 3 || f.rf.addItems[0][0].OwnerName != "Sekre" || f.rf.addItems[0][0].Section != api.HariHPersiapan {
		t.Fatalf("added %+v", f.rf.addItems)
	}
	h.click("Mode hari-H")
	h.drain()
	h.want("Mode hari-H · Hanya Divisi " + h.api.divisions[0].Name)
	h.click("Tutup mode hari-H")
	h.drain()
	h.want("PERSIAPAN")
	if h.app.router.Path() != PathSpaces || h.app.chrome.tab != "Catatan" {
		t.Fatalf("closing the mode left %q %q", h.app.router.Path(), h.app.chrome.tab)
	}
}

// A member of another division reads the note without the items.
func TestHariHInNoteOutsider(t *testing.T) {
	h, _, _ := harihNoteHarness(t)
	h.app.access.spaces[0].Access = api.AccessMonitor
	openNotes(h)
	h.drain()
	h.want("Item, milik barang, PJ, dan centangnya hanya dibaca dan dicentang anggota divisi pemilik catatan ini.")
	h.dontWant("Kabel roll")
}

// "Catatan baru" with the kind List hari-H makes the list (its note comes
// with it) with the proker and the list to copy; the old /hari-h opens
// Catatan filtered to the kind.
func TestHariHCreateFromNotesAndOldRoute(t *testing.T) {
	h, f, _ := harihNoteHarness(t)
	nid := id.New()
	f.rf.detail = api.HariHList{ID: id.New(), Title: "Hari-H Seminar (contoh)", NoteID: &nid}
	h.app.proker.loaded = true
	h.app.proker.items = []api.Proker{{ID: id.New(), Name: "Seminar (contoh)", OwnerDivisionID: h.api.divisions[0].ID}}
	openNotes(h)
	h.drain()
	h.app.closeNote()
	h.tt.Frame()
	h.click("Buat catatan")
	if !h.app.notes.createOpen {
		t.Fatalf("sheet closed: blocked=%v can=%v busy=%v loading=%v detail=%v", h.app.notesWriteBlocked(), h.app.notesCanCreate(), h.app.notes.busy, h.app.notes.loading, h.app.notes.detailLoading)
	}
	// The sheet's kind chip (the list's filter chip has the same name).
	h.app.notes.meta.newKind = api.NoteKindListHariH
	h.drain()
	h.want("Dua bagian, Persiapan dan Beres-beres pulang, hanya untuk divisi ini. Item dicentang bersama dengan nama dan jamnya.")
	h.dontWant("Template awal")
	h.click("Seminar (contoh)")
	h.click("Hari-H Makrab lama (contoh) · 4 item")
	if h.app.notes.newTitle != "Hari-H Seminar (contoh)" {
		t.Fatalf("title %q", h.app.notes.newTitle)
	}
	f.notes = append(f.notes, api.Note{ID: nid, SpaceID: h.app.notes.space, OwnerDivisionID: h.api.divisions[0].ID, Title: "Hari-H Seminar (contoh)", Kind: api.NoteKindListHariH})
	h.app.createNote()
	h.drain()
	if h.app.notes.selected != nid {
		t.Fatalf("the new list's note is not open: %v", h.app.notes.selected)
	}
	if len(f.rf.created) != 1 || f.rf.created[0].Title != "Hari-H Seminar (contoh)" || f.rf.created[0].Proker != "Seminar (contoh)" || f.rf.created[0].CopyFrom == nil {
		t.Fatalf("created %+v", f.rf.created)
	}
	if h.app.notes.createOpen {
		t.Fatal("sheet still open")
	}

	// From another Space's page: the Space changes, the filter stays.
	h.app.access.selected, h.app.notes = id.Nil, notesUIState{}
	h.app.router.Push(PathHariH)
	h.drain()
	if h.app.router.Path() != PathSpaces || h.app.chrome.tab != "Catatan" || h.app.notes.meta.kindFilter != api.NoteKindListHariH {
		t.Fatalf("/hari-h went to %q %q %q", h.app.router.Path(), h.app.chrome.tab, h.app.notes.meta.kindFilter)
	}
	// Buat catatan from that filter starts a List hari-H.
	h.app.notes.meta.newKind = ""
	h.click("Buat catatan")
	if !h.app.notes.createOpen || h.app.notes.meta.newKind != api.NoteKindListHariH {
		t.Fatalf("sheet %v kind %q", h.app.notes.createOpen, h.app.notes.meta.newKind)
	}
}
