package appui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// List hari-H is a kind of note (#121, note de930f6dd163, canvas option
// B), not a page of its own: a note of kind list_hari_h shows its list's
// two parts at the top, checked like a Catatan checklist with small
// columns (jumlah, milik, PJ, who checked and when), and "Mode hari-H"
// opens the dark full-screen mode. The items stay in 114's harih_items
// for what a plain checklist cannot do: checking together live with name
// and time, owner and PJ, the offline queue and the MCP tools. Only the
// division reads and checks them, as before.

// harihLegacyCallout is the first block 114 wrote into a list's note,
// pointing at the List hari-H page that no longer exists. The editor
// drops it; the next save removes it from the note.
const harihLegacyCallout = "List hari-H: item dan centangnya ada di halaman List hari-H divisi."

// harihNoteBlocks are a note's blocks without 114's stale callout.
func harihNoteBlocks(n api.Note) []api.NoteBlock {
	if n.Kind != api.NoteKindListHariH {
		return n.Content
	}
	return slices.DeleteFunc(slices.Clone(n.Content), func(b api.NoteBlock) bool {
		return b.Type == api.BlockCallout && len(b.Spans) == 1 && b.Spans[0].Text == harihLegacyCallout
	})
}

// harihNoteForm is the add row of each part inside the note.
type harihNoteForm struct {
	text, qty, owner, pic string
}

// harihNoteState is the note's own state beside harihUIState.
type harihNoteState struct {
	forms map[string]*harihNoteForm
	// newProker and copyFrom are the "Catatan baru" sheet's choice when
	// the kind is List hari-H.
	newProker string
	copyFrom  id.ID
	// begin asks the Catatan page to open the sheet for a List hari-H
	// once the Space's notes are read (from the proker page).
	begin       bool
	beginProker string
	// redirect: /hari-h asked for the Catatan page once.
	redirect bool
}

func (s *harihNoteState) form(section string) *harihNoteForm {
	if s.forms == nil {
		s.forms = map[string]*harihNoteForm{}
	}
	if s.forms[section] == nil {
		s.forms[section] = &harihNoteForm{}
	}
	return s.forms[section]
}

// harihSections are the two parts of a list, in order.
var harihSections = []struct{ key, name string }{{api.HariHPersiapan, "Persiapan"}, {api.HariHPulang, "Beres-beres pulang"}}

// harihListOfNote is the division's list whose note is nid, or nil.
func harihListOfNote(lists []api.HariHList, nid id.ID) *api.HariHList {
	for i := range lists {
		if lists[i].NoteID != nil && *lists[i].NoteID == nid {
			return &lists[i]
		}
	}
	return nil
}

// harihMember reports whether the account belongs to the division in the
// period: only members read and check its lists.
func (a *App) harihMember(div id.ID) bool {
	return slices.ContainsFunc(a.harihDivisions(), func(d harihDivision) bool { return d.div.ID == div })
}

// noteHariHList loads the lists of the note's division and opens the one
// of the note. It returns the open list (items read) or nil while loading
// or when the note has none.
func (a *App) noteHariHList(n *api.Note) *api.HariHList {
	st := &a.harih
	if st.period != n.PeriodID && !st.loading && !st.busy {
		*st = harihUIState{period: n.PeriodID}
	}
	if st.division != n.OwnerDivisionID && !st.loading && !st.busy {
		st.division, st.lists, st.open, st.loaded, st.err = n.OwnerDivisionID, nil, nil, false, ""
	}
	if st.division != n.OwnerDivisionID {
		return nil
	}
	if !st.loaded && !st.loading && !st.busy && st.err == "" {
		a.runHariH(nil)
		return nil
	}
	if st.open != nil && st.open.NoteID != nil && *st.open.NoteID == n.ID {
		if st.open.Items == nil && st.open.Total > 0 && !st.loading && !st.busy && st.err == "" {
			st.loaded = false
			a.runHariH(nil)
		}
		return st.open
	}
	l := harihListOfNote(st.lists, n.ID)
	if l == nil {
		return nil
	}
	cp := *l
	st.open = &cp
	if cp.Total > 0 && !st.loading && !st.busy {
		st.loaded = false
		a.runHariH(nil)
	}
	return st.open
}

// noteHariHPanel draws the list at the top of a note of kind
// list_hari_h.
func (a *App) noteHariHPanel(c *ui.Context, phone bool) {
	n := a.notes.note
	if n == nil || n.Kind != api.NoteKindListHariH {
		return
	}
	t := c.Theme()
	box := ui.Column(c.Key("harih-note")).FillWidth().MinWidth(0).Gap(12).Padding(14, 16).Radius(10).Border(1, t.Border).Background(t.Surface)
	if !a.harihMember(n.OwnerDivisionID) {
		box.Children(func() {
			ui.Text(c, "List hari-H").FontSize(13).Bold()
			muted(c, "Item, milik barang, PJ, dan centangnya hanya dibaca dan dicentang anggota divisi pemilik catatan ini.").FontSize(12)
		})
		return
	}
	if _, ok := a.refleksiService(); !ok {
		return
	}
	st := &a.harih
	l := a.noteHariHList(n)
	online := a.conn == connOnline
	// The columns need room; beside the note's panel the rows show them
	// as one muted line, as on a phone.
	phone = phone || a.harihNoteNarrow(c)
	box.Children(func() {
		ui.Row(c.Key("hn-head")).FillWidth().MinWidth(0).Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "List hari-H · Hanya Divisi "+a.harihDivisionName(n.OwnerDivisionID)).FontSize(13).Bold().MaxLines(1)
				status := "Memuat item…"
				if l != nil && l.Items != nil || l != nil && l.Total == 0 {
					status = fmt.Sprintf("%d dari %d dicentang", harihChecked(l), len(l.Items))
					if online {
						status = "Terhubung · " + status
					} else {
						status = "Luring · " + status
						if p := len(st.pending); p > 0 {
							status += fmt.Sprintf(" · %d menunggu sinkron", p)
						}
					}
				} else if st.loaded && l == nil {
					status = "Catatan ini belum punya item hari-H."
				}
				muted(c, status).FontSize(12)
			})
			if l != nil {
				if primarySpaceButton(c.Key("hn-mode"), "Mode hari-H", "check").Clicked() {
					a.openHariHMode(n.OwnerDivisionID, *l)
				}
			}
		})
		if st.err != "" {
			ui.Text(c.Key("hn-err"), st.err).FontSize(12).TextColor(t.Danger)
		}
		if st.notice != "" {
			muted(c.Key("hn-notice"), st.notice).FontSize(12)
		}
		if l == nil {
			if st.loaded {
				muted(c, "Item hari-H (milik barang, PJ, centang bersama) dibuat lewat Buat catatan → jenis List hari-H, atau dari halaman proker. Checklist biasa tetap bisa ditulis di bawah.").FontSize(12)
			}
			return
		}
		for _, sec := range harihSections {
			a.noteHariHSection(c, l, sec.key, sec.name, phone)
		}
		others := []api.HariHList{}
		for _, o := range st.lists {
			if o.ID != l.ID && o.Total > 0 {
				others = append(others, o)
			}
		}
		if len(others) > 0 {
			ui.MenuButton(c.Key("hn-copy"), "Salin dari acara sebelumnya", func(menu *ui.Menu) {
				for _, o := range others {
					if menu.Item(fmt.Sprintf("%s · %d item", o.Title, o.Total)).Chosen() {
						a.harihCopyFrom(o.ID)
					}
				}
			}).Disabled(st.busy || !online)
		}
	})
}

// harihNoteNarrow reports whether the document is too narrow for the
// item columns: the window less the sidebar, the notes list, the note's
// panel when shown and the document's padding.
func (a *App) harihNoteNarrow(c *ui.Context) bool {
	w, _ := viewSize(c)
	doc := w - 248 - 220 - 80
	if a.notePanelShown(c) {
		doc -= notePanelWidth
	}
	return min(doc, noteDocWidth) < 660
}

func harihChecked(l *api.HariHList) int {
	n := 0
	for _, it := range l.Items {
		if it.CheckedAt != nil {
			n++
		}
	}
	return n
}

// noteHariHSection is one part: its heading with the count, the rows,
// and the add row.
func (a *App) noteHariHSection(c *ui.Context, l *api.HariHList, section, name string, phone bool) {
	st := &a.harih
	t := c.Theme()
	online := a.conn == connOnline
	done, total := harihCount(l.Items, section)
	ui.Column(c.Key("hn-" + section)).FillWidth().MinWidth(0).Gap(2).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(0, 0, 4, 0).Children(func() {
			ui.Text(c, strings.ToUpper(name)).FontSize(11).FontWeight(600).TextColor(t.TextMuted)
			ui.Text(c, fmt.Sprintf("%d/%d", done, total)).FontSize(11).Font(FontMono).TextColor(t.TextMuted)
		})
		if !phone && total > 0 {
			ui.Row(c.Key("cols")).FillWidth().MinWidth(0).Gap(10).Padding(0, 0, 2, 28).Children(func() {
				hdr := func(s string, w float32) {
					h := ui.Text(c, s).FontSize(10).TextColor(t.TextMuted).MaxLines(1)
					if w > 0 {
						h.Width(w).Shrink(0)
					} else {
						h.Grow(1).MinWidth(0)
					}
				}
				hdr("Item", 0)
				hdr("Jumlah", harihColQty)
				hdr("Milik", harihColPerson)
				hdr("PJ", harihColPerson)
				hdr("Dicentang", harihColCheck)
				ui.Box(c).Width(28).Shrink(0)
			})
		}
		for _, it := range l.Items {
			if it.Section == section {
				a.noteHariHItem(c, it, phone)
			}
		}
		if total == 0 {
			muted(c, "Belum ada item.").FontSize(12).Padding(4, 0, 4, 28)
		}
		f := a.harihNote.form(section)
		blocked := st.busy || !online
		add := func() {
			text, qty := harihParseQuick(f.text)
			if n, err := strconv.Atoi(strings.TrimSpace(f.qty)); err == nil && n > 0 {
				qty = n
			}
			text = strings.TrimSpace(text)
			if text == "" || utf8.RuneCountInString(text) > 200 {
				return
			}
			item := api.HariHItemRequest{Section: section, Text: text, Quantity: qty, OwnerName: strings.TrimSpace(f.owner), PICName: strings.TrimSpace(f.pic)}
			lid := l.ID
			a.runHariH(func(s RefleksiHariHAPI) (string, error) {
				_, err := s.AddHariHItems(context.Background(), lid, []api.HariHItemRequest{item})
				if err == nil {
					a.update(func() { *f = harihNoteForm{} })
				}
				return "", err
			})
		}
		row := ui.Row(c.Key("add")).FillWidth().MinWidth(0).Gap(6).AlignItems(ui.Center).Padding(4, 0, 0, 0)
		if phone {
			row.Wrap()
		}
		row.Children(func() {
			ui.Icon(c, spaceIcon("plus")).Size(14, 14).TextColor(t.TextMuted).Shrink(0)
			in := ui.TextInput(c.Key("add-text"), &f.text).Placeholder("Tambah item ke " + name).Label("Tambah item ke " + name).Grow(1).MinWidth(140).Disabled(blocked)
			if in.Submitted() {
				add()
			}
			ui.TextInput(c.Key("add-qty"), &f.qty).Placeholder("Jml").Label("Jumlah").Width(harihColQty).Disabled(blocked)
			ui.TextInput(c.Key("add-owner"), &f.owner).Placeholder("Milik").Label("Milik siapa").Width(harihColPerson).Disabled(blocked)
			ui.TextInput(c.Key("add-pic"), &f.pic).Placeholder("PJ").Label("PJ").Width(harihColPerson).Disabled(blocked)
			if spaceButton(c.Key("add-btn"), "Tambah", "plus", false).Disabled(blocked || strings.TrimSpace(f.text) == "").Clicked() {
				add()
			}
		})
	})
}

const (
	harihColQty    = 56
	harihColPerson = 96
	harihColCheck  = 120
)

// noteHariHItem is one row, like a Catatan checklist item: the box, the
// text, then the small columns (on a phone, one muted line under it).
func (a *App) noteHariHItem(c *ui.Context, it api.HariHItem, phone bool) {
	st := &a.harih
	t := c.Theme()
	on := it.CheckedAt != nil
	checked := ""
	if on {
		// The time first: a long name is cut in the column.
		checked = timeutil.Clock(*it.CheckedAt, homeLoc())
		if it.CheckedBy != nil {
			checked += " · " + it.CheckedBy.DisplayName
		}
	}
	if st.pending[it.ID] {
		checked = strings.TrimPrefix(checked+" · menunggu sinkron", " · ")
	}
	qty := ""
	if it.Quantity > 0 {
		qty = "×" + strconv.Itoa(it.Quantity)
	}
	row := ui.Row(c.Key("hi-"+it.ID.String())).FillWidth().MinWidth(0).Gap(10).AlignItems(ui.Center).Padding(5, 0).Radius(6)
	hover := row.Hovered()
	row.Children(func() {
		box := ui.ButtonBase(c.Key("box")).Label("Centang "+it.Text).Size(18, 18).Radius(4).Shrink(0).Center().Border(1.5, t.TextMuted).Disabled(st.busy)
		if on {
			box.Background(t.Accent).BorderColor(t.Accent).Children(func() { ui.Icon(c, spaceIcon("check")).Size(13, 13).TextColor(ui.Hex("#ffffff")) })
		}
		if box.Clicked() {
			a.toggleHariHItem(it, !on)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			title := ui.Text(c, it.Text).FontSize(14).MaxLines(2)
			if on {
				title.TextColor(t.TextMuted).Strikethrough()
			}
			if phone {
				meta := []string{}
				if qty != "" {
					meta = append(meta, qty)
				}
				if o := harihOwner(it); o != "" {
					meta = append(meta, "milik "+o)
				}
				if p := harihPIC(it); p != "" {
					meta = append(meta, "PJ "+p)
				}
				if checked != "" {
					meta = append(meta, "✓ "+checked)
				}
				if len(meta) > 0 {
					muted(c, strings.Join(meta, " · ")).FontSize(11).MaxLines(2)
				}
			}
		})
		if !phone {
			col := func(s string, w float32) {
				ui.Text(c, firstNonEmpty(s, "—")).FontSize(12).TextColor(t.TextMuted).Width(w).Shrink(0).MaxLines(1)
			}
			col(qty, harihColQty)
			col(harihOwner(it), harihColPerson)
			col(harihPIC(it), harihColPerson)
			col(checked, harihColCheck)
		}
		del := ui.ButtonBase(c.Key("del")).Label("Hapus item "+it.Text).Size(28, 28).Radius(6).Shrink(0).Center().Disabled(st.busy || a.conn != connOnline)
		del.Children(func() {
			if hover || del.Hovered() || phone {
				ui.Icon(c, spaceIcon("trash")).Size(14, 14).TextColor(t.TextMuted)
			}
		})
		if del.Clicked() {
			iid := it.ID
			a.runHariH(func(s RefleksiHariHAPI) (string, error) {
				_, err := s.DeleteHariHItem(context.Background(), iid)
				return "", err
			})
		}
	})
}

// ---- Making a list: Catatan baru, the proker page, the old route ----

// harihSpaceOf is the account's own Space of a division in the period.
func (a *App) harihSpaceOf(div id.ID) *api.Space {
	for i := range a.access.spaces {
		sp := &a.access.spaces[i]
		if sp.Kind == api.SpaceDivision && sp.PeriodID == a.periodID && spaceHasDivision(sp, div) {
			return sp
		}
	}
	return nil
}

// openHariHNotes is where /hari-h goes now: the Catatan of the member's
// division, filtered to List hari-H.
func (a *App) openHariHNotes() {
	if divs := a.harihDivisions(); len(divs) > 0 {
		if sp := a.harihSpaceOf(divs[0].div.ID); sp != nil {
			a.selectSpace(sp.ID)
		}
	}
	a.navigate(PathSpaces)
	a.chrome.tab = "Catatan"
	// ensureNotes resets the notes of a newly chosen Space: the filter
	// goes after it.
	a.ensureNotes()
	a.notes.meta.kindFilter, a.notes.meta.prokerFilter = api.NoteKindListHariH, id.Nil
}

// beginHariHNote opens "Catatan baru" in the division's Space with the
// kind List hari-H and the proker chosen (the proker page's "+ List
// hari-H").
func (a *App) beginHariHNote(div id.ID, proker string) bool {
	sp := a.harihSpaceOf(div)
	if sp == nil {
		return false
	}
	a.selectSpace(sp.ID)
	a.navigate(PathSpaces)
	a.chrome.tab = "Catatan"
	a.ensureNotes()
	a.harihNote.begin, a.harihNote.beginProker = true, proker
	a.harihBeginPending()
	return true
}

// harihBeginPending opens the sheet beginHariHNote asked for once the
// notes are read (called from the Catatan page).
func (a *App) harihBeginPending() {
	hs := &a.harihNote
	if !hs.begin || !a.notes.loaded || a.notesWriteBlocked() {
		return
	}
	hs.begin = false
	a.notes.createOpen = false
	a.beginNote()
	if !a.notes.createOpen {
		return
	}
	a.notes.meta.newKind, a.notes.meta.newVisibility = api.NoteKindListHariH, ""
	hs.newProker, hs.copyFrom = hs.beginProker, id.Nil
	if hs.beginProker != "" {
		a.notes.newTitle = "Hari-H " + hs.beginProker
	}
}

// spaceDivisionID is the one division of a division Space, or nil.
func spaceDivisionID(sp *api.Space) id.ID {
	if sp == nil || sp.Kind != api.SpaceDivision || len(sp.Divisions) != 1 {
		return id.Nil
	}
	return sp.Divisions[0].ID
}

// harihCreateMeta is the sheet's part for a List hari-H: its proker and
// an earlier list to copy. The note is made with the list (the server
// makes the note of kind list_hari_h, division-only, tied to the proker).
func (a *App) harihCreateMeta(c *ui.Context) {
	if a.notes.meta.newKind != api.NoteKindListHariH {
		return
	}
	div := spaceDivisionID(a.selectedSpace())
	if div == id.Nil || !a.harihMember(div) {
		formSection(c, "List hari-H", "", func() {
			formHint(c, "List hari-H dibuat di Space divisimu: hanya anggota divisi yang melihat dan mencentang.")
		})
		return
	}
	hs := &a.harihNote
	if !a.proker.loaded && !a.proker.loading && a.proker.err == "" {
		a.loadProkers()
	}
	hh := &a.harih
	if (hh.period != a.periodID || hh.division != div) && !hh.loading && !hh.busy {
		*hh = harihUIState{period: a.periodID, division: div}
	}
	if hh.division == div && !hh.loaded && !hh.loading && !hh.busy && hh.err == "" {
		a.runHariH(nil)
	}
	formSection(c, "List hari-H", "Dua bagian, Persiapan dan Beres-beres pulang, hanya untuk divisi ini. Item dicentang bersama dengan nama dan jamnya.", func() {
		prokers := []api.Proker{}
		for _, pk := range a.proker.items {
			if pk.OwnerDivisionID == div {
				prokers = append(prokers, pk)
			}
		}
		if len(prokers) > 0 {
			muted(c, "Proker").FontSize(11)
			ui.Row(c.Key("hn-prokers")).FillWidth().Wrap().Gap(6).Children(func() {
				if spaceButton(c.Key("hn-pk-none"), "Tanpa proker", "", hs.newProker == "").Disabled(a.notes.busy).Clicked() {
					hs.newProker = ""
				}
				for _, pk := range prokers {
					if spaceButton(c.Key("hn-pk-"+pk.ID.String()), pk.Name, "", strings.EqualFold(hs.newProker, pk.Name)).Disabled(a.notes.busy).Clicked() {
						hs.newProker = pk.Name
						if strings.TrimSpace(a.notes.newTitle) == "" {
							a.notes.newTitle = "Hari-H " + pk.Name
						}
					}
				}
			})
		}
		lists := []api.HariHList{}
		for _, l := range hh.lists {
			if l.Total > 0 {
				lists = append(lists, l)
			}
		}
		if len(lists) > 0 {
			muted(c, "Salin dari acara sebelumnya (opsional)").FontSize(11)
			ui.Row(c.Key("hn-copyfrom")).FillWidth().Wrap().Gap(6).Children(func() {
				for _, l := range lists {
					on := hs.copyFrom == l.ID
					if spaceButton(c.Key("hn-cp-"+l.ID.String()), fmt.Sprintf("%s · %d item", l.Title, l.Total), "note", on).Disabled(a.notes.busy).Clicked() {
						if on {
							hs.copyFrom = id.Nil
						} else {
							hs.copyFrom = l.ID
						}
					}
				}
			})
		}
	})
}

// createHariHNote makes a List hari-H from the sheet: the list, whose
// note the server makes, then opens that note.
func (a *App) createHariHNote(title string) {
	svc, ok := a.refleksiService()
	div := spaceDivisionID(a.selectedSpace())
	if !ok || div == id.Nil || !a.harihMember(div) {
		a.notes.err = "List hari-H dibuat di Space divisimu."
		return
	}
	if title == "" || utf8.RuneCountInString(title) > 120 {
		a.notes.err = "Isi judul list hari-H, maksimal 120 karakter."
		return
	}
	req := api.HariHListRequest{Title: title, Proker: a.harihNote.newProker}
	if a.harihNote.copyFrom != id.Nil {
		cp := a.harihNote.copyFrom
		req.CopyFrom = &cp
	}
	period := a.periodID
	a.writeNote(func(NotesAPI) (func(), error) {
		l, err := svc.CreateHariH(context.Background(), period, div, req)
		return func() {
			a.notes.createOpen = false
			a.notes.meta.newKind, a.notes.meta.newVisibility = "", ""
			a.harihNote.newProker, a.harihNote.copyFrom = "", id.Nil
			hh := &a.harih
			if hh.division == div {
				hh.lists = append([]api.HariHList{l}, hh.lists...)
				cp := l
				hh.open = &cp
			}
			if l.NoteID == nil {
				a.notes.notice = "List hari-H dibuat, tetapi divisi ini belum punya Space untuk catatannya."
				return
			}
			nid := *l.NoteID
			a.notes.notice = "List hari-H dibuat"
			// Opened once the list, read again, has it (prokerOpenPending).
			a.proker.openNote = nid
			a.notes.loaded = false
			a.loadNotes()
		}, err
	})
}
