package appui

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Notes in option B (1.1, canvas a1b40b292462): the list's kind chips
// with counts and its proker filter, the trash under the list, and
// "Batalkan" on an AI change in the history.

// NoteTrashAPI is the trash and undo of 1.1.
type NoteTrashAPI interface {
	NoteTrash(context.Context, id.ID) ([]api.TrashedNote, error)
	RestoreNote(context.Context, id.ID) (api.Note, error)
	UndoNoteEvent(context.Context, id.ID, id.ID) (api.Note, error)
}

var _ NoteTrashAPI = (*client.Client)(nil)

type noteTrashState struct {
	open, loading, busy bool
	loadedFor           id.ID
	items               []api.TrashedNote
	err                 string
	// undoing is the AI event being undone.
	undoing id.ID
}

func (a *App) noteTrashService() (NoteTrashAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(NoteTrashAPI)
	return s, ok
}

// noteKindCounts counts the notes of each kind ("" for none).
func noteKindCounts(items []api.Note) map[string]int {
	out := map[string]int{}
	for _, n := range items {
		out[n.Kind]++
	}
	return out
}

// noteAIEvent reports whether a history event is an AI change that can
// still be undone: note.ai.append, .create or .edit, not undone yet.
func noteAIEvent(ev api.NoteEvent, undone map[id.ID]bool) bool {
	switch ev.Action {
	case "note.ai.append", "note.ai.create", "note.ai.edit":
		return !undone[ev.ID]
	}
	return false
}

// noteUndoneEvents are the AI events a note.ai.undo already undid (its
// after holds the event's ID).
func noteUndoneEvents(events []api.NoteEvent) map[id.ID]bool {
	out := map[id.ID]bool{}
	for _, ev := range events {
		if ev.Action != "note.ai.undo" {
			continue
		}
		if m, ok := ev.After.(map[string]any); ok {
			if s, ok := m["event"].(string); ok {
				if eid, err := id.Parse(s); err == nil {
					out[eid] = true
				}
			}
		}
	}
	return out
}

// noteBLabel names the 1.1 events the history shows.
func noteBLabel(action string) (string, bool) {
	labels := map[string]string{
		"note.ai.append": "AI menambah blok", "note.ai.create": "Dibuat oleh AI", "note.ai.edit": "AI mengubah blok",
		"note.ai.undo": "Perubahan AI dibatalkan", "note.meta": "Jenis atau akses diubah", "note.delete": "Dipindahkan ke sampah",
		"note.restore": "Dipulihkan dari sampah",
	}
	l, ok := labels[action]
	return l, ok
}

// noteListFiltersB is the list's chips: every kind with its count, then a
// proker menu when a note has one.
func (a *App) noteListFiltersB(c *ui.Context) {
	st := &a.notes.meta
	counts := noteKindCounts(a.notes.items)
	prokers := []api.ProkerRef{}
	for _, n := range a.notes.items {
		if n.Proker != nil && !containsRef(prokers, n.Proker.ID) {
			prokers = append(prokers, *n.Proker)
		}
	}
	typed := len(a.notes.items) - counts[""]
	if typed == 0 && len(prokers) == 0 && st.kindFilter == "" && st.prokerFilter == id.Nil {
		return
	}
	t := c.Theme()
	chip := func(key, text string, n int, on bool) bool {
		b := ui.ButtonBase(c.Key(key)).Label(fmt.Sprintf("Saring: %s (%d)", text, n)).Row().Gap(5).Height(28).Padding(0, 11).Radius(14).AlignItems(ui.Center).Border(1, t.Border).Background(t.Surface).TextColor(t.Text)
		if on {
			b.BorderColor(t.Accent).Background(spaceMix(t.Accent, t.Surface, .88)).TextColor(t.Accent)
		} else if b.Hovered() {
			b.Background(t.SurfaceHover)
		}
		b.FocusRing(b.FocusVisible()).Children(func() {
			ui.Text(c, text).FontSize(12)
			ui.Text(c, fmt.Sprint(n)).FontSize(11).TextColor(t.TextMuted)
		})
		return b.Clicked()
	}
	ui.Row(c.Key("note-filters")).FillWidth().Wrap().Gap(6).Children(func() {
		if chip("f-all", "Semua", len(a.notes.items), st.kindFilter == "") {
			st.kindFilter = ""
		}
		for _, k := range api.NoteKinds {
			if (counts[k] > 0 || st.kindFilter == k) && chip("f-"+k, api.NoteKindLabel(k), counts[k], st.kindFilter == k) {
				st.kindFilter = k
			}
		}
		if counts[""] > 0 && typed > 0 && chip("f-none", "Tanpa jenis", counts[""], st.kindFilter == "none") {
			st.kindFilter = "none"
		}
		if len(prokers) > 0 {
			label := "Proker: semua"
			for _, p := range prokers {
				if p.ID == st.prokerFilter {
					label = "Proker: " + p.Name
				}
			}
			ui.MenuButton(c.Key("fp-menu"), label, func(m *ui.Menu) {
				if m.Item("Semua proker").Checked(st.prokerFilter == id.Nil).Chosen() {
					st.prokerFilter = id.Nil
				}
				for _, p := range prokers {
					if m.Item(p.Name).Checked(p.ID == st.prokerFilter).Chosen() {
						st.prokerFilter = p.ID
					}
				}
			})
		}
	})
}

func (a *App) loadNoteTrash() {
	svc, ok := a.noteTrashService()
	st := &a.notes.trash
	if !ok || st.loading || a.periodID == id.Nil {
		return
	}
	gen, pid := a.gen, a.periodID
	st.loading, st.err, st.loadedFor = true, "", pid
	a.async(func() func() {
		items, err := svc.NoteTrash(context.Background(), pid)
		return func() {
			if gen != a.gen {
				return
			}
			st.loading = false
			if err != nil {
				st.err = a.failed(err)
				return
			}
			st.items = items
		}
	})
}

func (a *App) restoreTrashedNote(n api.TrashedNote) {
	svc, ok := a.noteTrashService()
	st := &a.notes.trash
	if !ok || st.busy {
		return
	}
	gen := a.gen
	st.busy, st.err = true, ""
	a.async(func() func() {
		_, err := svc.RestoreNote(context.Background(), n.ID)
		return func() {
			if gen != a.gen {
				return
			}
			st.busy = false
			if err != nil {
				st.err = a.failed(err)
				return
			}
			st.loadedFor = id.Nil
			a.notes.notice = "\"" + n.Title + "\" dipulihkan."
			a.notes.loaded = false
		}
	})
}

// noteTrashSection is "Sampah" under the list: deleted notes of the
// period the account may restore, with Pulihkan.
func (a *App) noteTrashSection(c *ui.Context) {
	if _, ok := a.noteTrashService(); !ok {
		return
	}
	st := &a.notes.trash
	t := c.Theme()
	label := "Sampah"
	if st.loadedFor == a.periodID && !st.loading {
		label = fmt.Sprintf("Sampah · %d catatan", len(st.items))
	}
	b := ui.ButtonBase(c.Key("note-trash")).Label(label).Row().Gap(6).Height(30).Padding(0, 4).AlignItems(ui.Center).TextColor(t.Accent)
	if b.Hovered() {
		b.TextColor(t.AccentHover)
	}
	b.FocusRing(b.FocusVisible()).Children(func() {
		ui.Icon(c, spaceIcon("trash")).Size(14, 14)
		ui.Text(c, label).FontSize(12)
	})
	if b.Clicked() {
		st.open = !st.open
		if st.open && st.loadedFor != a.periodID {
			a.loadNoteTrash()
		}
	}
	if !st.open {
		return
	}
	ui.Column(c.Key("note-trash-list")).FillWidth().MinWidth(0).Gap(6).Padding(10).Radius(9).Background(t.Surface).Border(1, t.Border).Children(func() {
		muted(c, "Catatan yang dihapus di periode ini. Yang bisa kamu sunting bisa dipulihkan.").FontSize(11)
		if st.err != "" {
			ui.Text(c, st.err).FontSize(12).TextColor(t.Danger)
		}
		if st.loading {
			muted(c, "Memuat…").FontSize(12)
			return
		}
		if len(st.items) == 0 {
			muted(c, "Sampah kosong.").FontSize(12)
		}
		for _, n := range st.items {
			n := n
			ui.Row(c.Key(n.ID.String())).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, n.Title).FontSize(12).MaxLines(1)
					kind := api.NoteKindLabel(n.Kind)
					muted(c, kind+" · dihapus "+timeutil.DateClock(n.DeletedAt, homeLoc())).FontSize(10)
				})
				if n.CanRestore && spaceButton(c.Key("restore"), "Pulihkan", "undo", false).Disabled(st.busy || a.conn != connOnline).Clicked() {
					a.restoreTrashedNote(n)
				}
			})
		}
	})
}

// undoNoteAI undoes an AI change, then reloads the note.
func (a *App) undoNoteAI(ev api.NoteEvent) {
	svc, ok := a.noteTrashService()
	n := a.notes.note
	st := &a.notes.trash
	if !ok || n == nil || st.undoing != id.Nil {
		return
	}
	if a.notes.dirty {
		a.notes.notice = "Simpan atau buang perubahanmu dulu sebelum membatalkan perubahan AI."
		return
	}
	gen, nid := a.gen, n.ID
	st.undoing = ev.ID
	a.async(func() func() {
		_, err := svc.UndoNoteEvent(context.Background(), nid, ev.ID)
		return func() {
			if gen != a.gen {
				return
			}
			st.undoing = id.Nil
			if err != nil {
				a.notes.notice = a.failed(err)
				return
			}
			a.notes.notice = "Perubahan AI dibatalkan."
			if a.notes.selected == nid {
				a.loadNoteDetail(false)
			}
		}
	})
}

// noteUndoButton is "Batalkan" on an AI event of the history.
func (a *App) noteUndoButton(c *ui.Context, ev api.NoteEvent, undone map[id.ID]bool) {
	if !noteAIEvent(ev, undone) || a.notes.note == nil || !a.notes.note.Permissions.Manage {
		return
	}
	if _, ok := a.noteTrashService(); !ok {
		return
	}
	busy := a.notes.trash.undoing != id.Nil || a.conn != connOnline
	if spaceButton(c.Key("undo-"+ev.ID.String()), "Batalkan", "undo", false).Disabled(busy).Clicked() {
		a.undoNoteAI(ev)
	}
}
