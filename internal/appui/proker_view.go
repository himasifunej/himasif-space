package appui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
)

// The Proker tab (1.1, canvas f2edc5446160 option A, "Kartu & Bagian"):
// the built-in Ulang Tahun card on top, the division's own prokers as a
// grid of cards with "+ Tambah proker", and the other divisions' prokers
// folded as read-only. A card opens the proker's page with its main note,
// its meetings and evals in order with their notulen status and reminder
// chain, its hari-H lists and its team. The server decides who may do what
// (113, NTP-02); this hides what the account cannot do.

// ProkerAPI is what the tab asks the server.
type ProkerAPI interface {
	ListProkers(context.Context, id.ID) ([]api.Proker, error)
	CreateProker(context.Context, id.ID, api.ProkerRequest) (api.Proker, error)
	UpdateProker(context.Context, id.ID, api.ProkerRequest) (api.Proker, error)
	PeriodNotes(context.Context, id.ID, string, *id.ID, string) ([]api.Note, error)
	SpaceMeetings(context.Context, id.ID) ([]api.Meeting, error)
	MeetingCandidates(context.Context, id.ID) ([]api.PersonRef, error)
}

var _ ProkerAPI = (*client.Client)(nil)

type prokerUIState struct {
	period                id.ID
	loaded, loading, busy bool
	err, notice           string
	items                 []api.Proker
	// selected is the proker whose page is open; its meetings (from the
	// organising division's Space) and notes (any kind, of the period).
	selected     id.ID
	detailFor    id.ID
	detailBusy   bool
	meetings     []api.Meeting
	notes        []api.Note
	meetingsNote string
	// chain is the meeting whose reminder chain is open (Urus notulen).
	chain id.ID
	// allNotes are the period's notes, read once for the cards' counts
	// (filled notulen and attached notes); noteCounts is the per-proker
	// tally built with them, so a card reads it in O(1) each frame.
	allNotes   []api.Note
	noteCounts map[id.ID]prokerNoteCount
	notesFor   id.ID
	// othersOpen folds the other divisions' prokers.
	othersOpen bool
	// The create modal: open, name, chair, inline picker state, and whether
	// the main note is read by every board member (default) or the division only.
	creating     bool
	name         string
	chair        id.ID
	chairOpen    bool
	chairQuery   string
	divisionOnly bool
	people       []api.PersonRef
	peopleFor    id.ID
	// openNote is a note to open once the Catatan tab of its Space has
	// loaded its list.
	openNote id.ID
}

// prokerNoteCount is a proker's tally of attached notes and filled notulen.
type prokerNoteCount struct {
	catatan, filled int
}

func prokerNoteCounts(notes []api.Note) map[id.ID]prokerNoteCount {
	counts := make(map[id.ID]prokerNoteCount)
	for _, n := range notes {
		if n.Proker == nil {
			continue
		}
		c := counts[n.Proker.ID]
		if n.Kind == api.NoteKindRapat {
			if n.Version > 1 {
				c.filled++
			}
		} else {
			c.catatan++
		}
		counts[n.Proker.ID] = c
	}
	return counts
}

func (a *App) prokerService() (ProkerAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(ProkerAPI)
	return s, ok
}

// loadProkers reads the period's prokers.
func (a *App) loadProkers() {
	svc, ok := a.prokerService()
	st := &a.proker
	if !ok || st.loading || a.periodID == id.Nil {
		return
	}
	gen, pid := a.gen, a.periodID
	st.loading, st.err, st.period = true, "", pid
	a.async(func() func() {
		list, err := svc.ListProkers(context.Background(), pid)
		return func() {
			if gen != a.gen || pid != a.periodID {
				return
			}
			st.loading = false
			if err != nil {
				st.err = a.failed(err)
				return
			}
			st.items, st.loaded = list, true
			if st.selected != id.Nil && !slices.ContainsFunc(list, func(p api.Proker) bool { return p.ID == st.selected }) {
				st.selected = id.Nil
			}
		}
	})
}

// loadProkerNotes reads the period's notes once for the cards' counts.
func (a *App) loadProkerNotes() {
	svc, ok := a.prokerService()
	st := &a.proker
	if !ok || st.notesFor == a.periodID || a.periodID == id.Nil {
		return
	}
	gen, pid := a.gen, a.periodID
	st.notesFor = pid
	a.async(func() func() {
		list, err := svc.PeriodNotes(context.Background(), pid, "", nil, "")
		return func() {
			if gen == a.gen && pid == a.periodID && err == nil {
				st.allNotes = list
				st.noteCounts = prokerNoteCounts(list)
			}
		}
	})
}

// prokerSpace is the organising division's Space of pk among the
// account's, nil when it has none.
func (a *App) prokerSpace(pk api.Proker) *api.Space {
	for i := range a.access.spaces {
		sp := &a.access.spaces[i]
		if sp.Kind == api.SpaceDivision && sp.PeriodID == pk.PeriodID && spaceHasDivision(sp, pk.OwnerDivisionID) {
			return sp
		}
	}
	return nil
}

// loadProkerDetail reads the notes of pk and the meetings of its Space.
func (a *App) loadProkerDetail(pk api.Proker) {
	svc, ok := a.prokerService()
	st := &a.proker
	if !ok || st.detailBusy {
		return
	}
	gen, kid := a.gen, pk.ID
	sp := a.prokerSpace(pk)
	st.detailBusy, st.detailFor = true, kid
	a.async(func() func() {
		ctx := context.Background()
		notes, err := svc.PeriodNotes(ctx, pk.PeriodID, "", &kid, "")
		var meetings []api.Meeting
		meetNote := ""
		if err == nil {
			if sp != nil {
				all, merr := svc.SpaceMeetings(ctx, sp.ID)
				if merr == nil {
					meetings = prokerMeetings(all, kid)
				} else {
					meetNote = "Rapat proker ini belum bisa dibaca: " + merr.Error()
				}
			} else {
				meetNote = "Rapat proker ini ada di Space " + pk.DivisionName + ", yang tidak kamu buka. Catatannya tetap tampil di bawah."
			}
		}
		return func() {
			if gen != a.gen || st.detailFor != kid {
				return
			}
			st.detailBusy = false
			if err != nil {
				st.err = a.failed(err)
				return
			}
			st.notes, st.meetings, st.meetingsNote = notes, meetings, meetNote
		}
	})
}

func (a *App) createProker() {
	svc, ok := a.prokerService()
	st := &a.proker
	sp := a.selectedSpace()
	div := spaceKadivDivision(sp)
	if !ok || st.busy || div == id.Nil {
		return
	}
	name := strings.TrimSpace(st.name)
	if name == "" {
		st.err = "Isi nama proker."
		return
	}
	req := api.ProkerRequest{Name: name, DivisionID: div, Visibility: api.NoteVisibilityPengurus}
	if st.divisionOnly {
		req.Visibility = api.NoteVisibilityDivision
	}
	if st.chair != id.Nil {
		chair := st.chair
		req.ChairID = &chair
	}
	gen, pid := a.gen, a.periodID
	st.busy, st.err = true, ""
	a.async(func() func() {
		pk, err := svc.CreateProker(context.Background(), pid, req)
		return func() {
			if gen != a.gen {
				return
			}
			st.busy = false
			if err != nil {
				st.err = a.failed(err)
				return
			}
			st.creating, st.name, st.chair, st.chairOpen, st.chairQuery, st.divisionOnly = false, "", id.Nil, false, "", false
			st.items = append(st.items, pk)
			st.selected, st.detailFor = pk.ID, id.Nil
			st.notice = "Proker " + pk.Name + " dibuat, dengan catatan utamanya."
			// The Catatan tab shows the new main note on its next load.
			if a.notes.space == a.selectedSpaceID() {
				a.notes.loaded = false
			}
		}
	})
}

// loadProkerPeople reads who may chair a proker: the period's people the
// Space invites to meetings.
func (a *App) loadProkerPeople() {
	svc, ok := a.prokerService()
	st := &a.proker
	sid := a.selectedSpaceID()
	if !ok || sid == id.Nil || st.peopleFor == sid {
		return
	}
	st.peopleFor = sid
	gen := a.gen
	a.async(func() func() {
		people, err := svc.MeetingCandidates(context.Background(), sid)
		return func() {
			if gen == a.gen && err == nil {
				st.people = people
			}
		}
	})
}

// openProkerNote opens a note of a proker in the Catatan tab of its Space,
// switching Space when it is another the account opens.
func (a *App) openProkerNote(n api.Note) {
	if n.SpaceID != a.selectedSpaceID() {
		if !slices.ContainsFunc(a.access.spaces, func(s api.Space) bool { return s.ID == n.SpaceID }) {
			a.proker.notice = "Catatan \"" + n.Title + "\" ada di Space yang tidak kamu buka."
			return
		}
		a.selectSpace(n.SpaceID)
	}
	a.chrome.tab = "Catatan"
	a.ensureNotes()
	if slices.ContainsFunc(a.notes.items, func(x api.Note) bool { return x.ID == n.ID }) {
		a.openNote(n.ID)
		return
	}
	a.proker.openNote = n.ID
	a.notes.loaded = false
	a.ensureNotes()
}

// prokerOpenPending opens the note a proker page asked for once the
// Catatan list has it (called from the notes page).
func (a *App) prokerOpenPending() {
	nid := a.proker.openNote
	if nid == id.Nil || !a.notes.loaded || a.notes.busy {
		return
	}
	a.proker.openNote = id.Nil
	a.openNote(nid)
}

// prokerNewMeeting opens the meeting form in the Rapat tab with the
// proker chosen.
func (a *App) prokerNewMeeting(pk api.Proker) {
	if sp := a.prokerSpace(pk); sp != nil && sp.ID != a.selectedSpaceID() {
		a.selectSpace(sp.ID)
	}
	a.chrome.tab = "Rapat"
	a.ensureMeetings()
	a.beginMeeting(nil)
	if d := a.meetings.draft; d != nil {
		d.proker, d.prokerSet = pk.ID, true
		a.meetings.draftStart = *d
	}
}

func (a *App) prokerByID(pid id.ID) *api.Proker {
	for i := range a.proker.items {
		if a.proker.items[i].ID == pid {
			return &a.proker.items[i]
		}
	}
	return nil
}

// prokerPage is the Proker tab.
func (a *App) prokerPage(c *ui.Context) {
	if a.birthday != nil && !a.birthday.current(a) {
		a.resetBirthdays()
	}
	if a.birthday == nil && a.birthdayAllowed(a.selectedSpace()) {
		// Load the counts on the program card before the panel opens.
		a.openBirthdays()
		a.birthday.closed = true
	}
	st := &a.proker
	if st.period != a.periodID {
		*st = prokerUIState{}
	}
	if !st.loaded && !st.loading && st.err == "" {
		a.loadProkers()
	}
	a.loadProkerNotes()
	if st.notice != "" {
		a.toast(st.notice, nil)
		st.notice = ""
	}
	sp := a.selectedSpace()
	var divisions []api.Division
	if sp != nil {
		divisions = sp.Divisions
	}
	own, others := prokerSplit(st.items, divisions)
	bdayOpen := a.birthday != nil && !a.birthday.closed
	var pk *api.Proker
	if !bdayOpen {
		pk = a.prokerByID(st.selected)
		if pk != nil && st.detailFor != pk.ID && !st.detailBusy {
			a.loadProkerDetail(*pk)
		}
	}
	phone := isMobile(c)
	ui.Scroll(c.Key("proker-scroll")).Fill().Children(func() {
		body := ui.Column(c).FillWidth().MinWidth(0).MaxWidth(pageMaxWidth).Padding(24).Gap(16)
		if phone {
			body.Padding(16).Gap(12)
		}
		body.Children(func() {
			a.birthdayHeader(c)
			if bdayOpen {
				a.birthdayPage(c, phone)
				return
			}
			if pk != nil {
				if m := a.prokerChainMeeting(); m != nil {
					a.prokerChainView(c, *pk, *m)
					return
				}
				a.prokerDetail(c, *pk, phone)
				return
			}
			if a.birthday != nil {
				prokerSectionHead(c, "Bawaan", "")
				a.birthdayCard(c)
			}
			if st.err != "" {
				pageNotice(c, "alert", "Belum berhasil", st.err)
			}
			if !st.loaded {
				prokerSkeleton(c)
				return
			}
			a.prokerList(c, own, others, phone)
		})
	})
	if st.creating {
		a.prokerCreateModal(c, phone)
	}
}

// prokerSectionHead is a section label with an optional aside on the right.
func prokerSectionHead(c *ui.Context, title, aside string) {
	t := c.Theme()
	ui.Row(c.Key("sec-" + title)).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, title).FontSize(11).FontWeight(600).LetterSpacing(.4).TextColor(t.TextMuted).Grow(1).MinWidth(0)
		if aside != "" {
			ui.Text(c, aside).FontSize(12).TextColor(t.TextMuted).Shrink(0)
		}
	})
}

// prokerSectionTitle names the own-division section after the Space.
func prokerSectionTitle(sp *api.Space) string {
	if sp == nil {
		return "Proker"
	}
	if sp.Kind == api.SpaceDivision && len(sp.Divisions) == 1 {
		return "Proker " + sp.Divisions[0].Name
	}
	return "Proker " + sp.Name
}

// prokerMeta is a proker's chair and state line.
func prokerMeta(pk api.Proker) string {
	chair := "—"
	if pk.Chair != nil && pk.Chair.DisplayName != "" {
		chair = pk.Chair.DisplayName
	}
	return "Ketua: " + chair + " · Berjalan"
}

// prokerBadge is a small outlined tag of a card or row.
func prokerBadge(c *ui.Context, text string, color ui.Color) {
	ui.Row(c.Key("tag-"+text)).Shrink(0).Height(20).Padding(0, 7).Radius(10).Border(1, color).AlignItems(ui.Center).Children(func() {
		ui.Text(c, text).FontSize(10).TextColor(color).MaxLines(1)
	})
}

// prokerList is the Varian A layout: the own prokers as cards with
// "+ Tambah proker", then the other divisions' prokers folded behind a
// read-only section.
func (a *App) prokerList(c *ui.Context, own, others []api.Proker, phone bool) {
	sp := a.selectedSpace()
	cols := 3
	if phone {
		cols = 1
	} else if w, _ := viewSize(c); w < tabletMaxWidth {
		cols = 2
	}
	canCreate := spaceKadivDivision(sp) != id.Nil && !a.isAdmin()
	prokerSectionHead(c, prokerSectionTitle(sp), fmt.Sprintf("%d proker", len(own)))
	ui.Grid(c.Key("proker-cards")).FillWidth().MinWidth(0).Columns(cols).Gap(10).Children(func() {
		for _, pk := range own {
			a.prokerOwnCard(c, pk)
		}
		if canCreate {
			a.prokerAddCard(c)
		}
	})
	if len(own) == 0 && len(others) == 0 && !canCreate {
		pageEmpty(c, "folder", "Belum ada proker", "Proker divisi ini dibuat kadiv. Setiap proker langsung punya catatan utama, dan setiap rapat atau evalnya punya catatan sendiri.")
	}
	if len(others) > 0 {
		a.prokerOthers(c, others)
	}
}

// prokerOwnCard is a card of the own division: name, chair and state,
// a bar of filled notulen and the meeting and note counts. A click opens
// the proker's page.
func (a *App) prokerOwnCard(c *ui.Context, pk api.Proker) {
	st := &a.proker
	t := c.Theme()
	counts := st.noteCounts[pk.ID]
	catatan, filled := counts.catatan, counts.filled
	var ratio float32
	if pk.Meetings > 0 {
		ratio = min(float32(filled)/float32(pk.Meetings), 1)
	}
	b := ui.ButtonBase(c.Key("pcard-"+pk.ID.String())).Label(pk.Name).Column().FillWidth().MinWidth(0).AlignItems(ui.Stretch).Justify(ui.Start).Gap(7).Padding(13, 14).MinHeight(112).Radius(12).Background(t.Surface).Border(1, t.Border).TextColor(t.Text).Transition(motionState)
	if b.Hovered() {
		b.BorderColor(spaceMix(t.Accent, t.Border, .5))
	}
	b.FocusRing(b.FocusVisible())
	touchTarget(c, b)
	b.Children(func() {
		ui.Text(c, pk.Name).FontWeight(600).MaxLines(2)
		muted(c, prokerMeta(pk)).FontSize(12).MaxLines(1)
		ui.Row(c.Key("bar")).FillWidth().Height(4).Radius(2).Background(t.Border).Children(func() {
			if ratio > 0 {
				ui.Box(c).WidthPercent(ratio * 100).Height(4).Radius(2).Background(t.Accent)
			}
		})
		ui.Box(c).Height(1).Grow(1)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			muted(c, fmt.Sprintf("%d rapat", pk.Meetings)).FontSize(11)
			muted(c, "·").FontSize(11)
			muted(c, fmt.Sprintf("%d catatan", catatan)).FontSize(11)
		})
	})
	if b.Clicked() {
		st.selected, st.chain = pk.ID, id.Nil
	}
}

// prokerAddCard is the dashed "+ Tambah proker" card, always active for
// kadiv/pendamping (no division quota, NTP-02).
func (a *App) prokerAddCard(c *ui.Context) {
	st := &a.proker
	t := c.Theme()
	b := ui.ButtonBase(c.Key("pk-add")).Label("Tambah proker").Column().FillWidth().MinWidth(0).AlignItems(ui.Center).Justify(ui.Center).Gap(2).Padding(13, 14).MinHeight(112).Radius(12).Border(1, t.Border).BorderStyle(ui.BorderDashed).TextColor(t.TextMuted).Transition(motionState)
	if b.Hovered() {
		b.BorderColor(t.Accent)
	}
	b.FocusRing(b.FocusVisible())
	touchTarget(c, b)
	b.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, spaceIcon("plus")).Size(14, 14).TextColor(t.Accent)
			ui.Text(c, "Tambah proker").FontSize(14).FontWeight(600).TextColor(t.Accent)
		})
		muted(c, "Buat program kerja baru").FontSize(12)
	})
	if b.Clicked() {
		st.creating, st.err, st.chairOpen, st.chairQuery = true, "", false, ""
		a.loadProkerPeople()
	}
}

// prokerOthers is the other divisions' prokers, folded behind a header
// with a read-only badge; each row opens the proker's page.
func (a *App) prokerOthers(c *ui.Context, others []api.Proker) {
	st := &a.proker
	t := c.Theme()
	label := fmt.Sprintf("Proker divisi lain · %d", len(others))
	ui.Column(c.Key("pk-others-card")).FillWidth().MinWidth(0).Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
		head := ui.ButtonBase(c.Key("pk-others")).Label(label).Row().FillWidth().AlignItems(ui.Center).Gap(8).Padding(12, 14).TextColor(t.TextMuted)
		if head.Hovered() {
			head.Background(t.SurfaceHover)
		}
		head.FocusRing(head.FocusVisible()).Children(func() {
			icon := "right"
			if st.othersOpen {
				icon = "down"
			}
			ui.Icon(c, spaceIcon(icon)).Size(14, 14).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, label).FontSize(13).Grow(1).MinWidth(0).MaxLines(1)
			prokerBadge(c, "baca saja", t.TextMuted)
		})
		if head.Clicked() {
			st.othersOpen = !st.othersOpen
		}
		if !st.othersOpen {
			return
		}
		for _, pk := range others {
			row := ui.ButtonBase(c.Key("prow-"+pk.ID.String())).Label(pk.Name).Row().FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(8).Padding(10, 14).TextColor(t.Text)
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			row.FocusRing(row.FocusVisible()).Children(func() {
				ui.Text(c, pk.Name).FontWeight(600).Grow(1).MinWidth(0).MaxLines(1)
				if pk.DivisionName != "" {
					prokerBadge(c, pk.DivisionName, t.TextMuted)
				}
				muted(c, prokerMeta(pk)).FontSize(12).MaxLines(1)
			})
			if row.Clicked() {
				st.selected, st.chain = pk.ID, id.Nil
			}
		}
	})
}

func prokerSkeleton(c *ui.Context) {
	t := c.Theme()
	for i := range 3 {
		ui.Box(c.Key(i)).FillWidth().Height(64).Radius(10).Background(t.SurfaceHover)
	}
}

// prokerChip is a pill of the proker row.
func prokerChip(c *ui.Context, key, text string, on bool) bool {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Label(text).Height(32).Padding(0, 14).Radius(16).AlignItems(ui.Center).Border(1, t.Border).Background(t.Surface)
	if on {
		b.BorderColor(t.Accent).Background(spaceMix(t.Accent, t.Surface, .88)).TextColor(t.Accent)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.FocusRing(b.FocusVisible()).Children(func() { ui.Text(c, text).FontSize(13).MaxLines(1) })
	return b.Clicked() && !on
}

// prokerCreateModal is "+ Tambah proker" (canvas 4f34086ab80b Design 8 & 9):
// a centered dialog on desktop and a bottom sheet on mobile, with an inline
// searchable Ketua proker picker in normal flow so it never overlaps the
// visibility options below.
func (a *App) prokerCreateModal(c *ui.Context, phone bool) {
	st := &a.proker
	t := c.Theme()
	w, h := viewSize(c)
	sp := a.selectedSpace()
	divName := "divisi ini"
	if sp != nil {
		if len(sp.Divisions) == 1 && sp.Divisions[0].Name != "" {
			divName = "divisi " + sp.Divisions[0].Name
		} else if sp.Name != "" {
			divName = sp.Name
		}
	}
	chairLabel := "Belum ditentukan"
	chairInit := "—"
	for _, p := range st.people {
		if p.ID == st.chair {
			chairLabel = p.DisplayName
			chairInit = personInitials(p.DisplayName)
			break
		}
	}

	ui.DialogBase(c.Key("pk-create-modal"), &st.creating, func(backdrop, panel ui.Element) {
		dialogMotion(backdrop, panel)
		backdrop.Background(ui.RGBA(0, 0, 0, .55))
		if phone {
			backdrop.Justify(ui.End)
			panel.Width(w).MaxHeight(h-36).Radius(16, 16, 0, 0)
		} else {
			panel.Width(min(float32(560), w-48)).MaxHeight(h - 64).Radius(12)
		}
		panel.Column().Background(t.Surface).Border(1, t.Border).Shadow(0, 20, 48, 0, ui.RGBA(0, 0, 0, .45)).Clip().Children(func() {
			if phone {
				ui.Box(c).Width(40).Height(4).Radius(2).Background(t.Border).AlignSelf(ui.Center).Margin(10, 0, 0, 0).Shrink(0)
			}
			// Modal header
			ui.Row(c.Key("pk-modal-head")).FillWidth().MinWidth(0).Padding(16, 20).Gap(12).AlignItems(ui.Start).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Shrink(0).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, "Tambah proker").FontSize(18).Bold()
					muted(c, "Catatan utama dibuat bersamaan, berisi Ringkasan, Rapat inti, Rapat divisi, Evaluasi, Keputusan penting, dan Tindak lanjut.").FontSize(12)
				})
				if spaceIconButton(c.Key("pk-modal-close"), "Tutup", "close").Disabled(st.busy).Clicked() {
					st.creating = false
				}
			})

			// Scrollable body
			ui.Scroll(c.Key("pk-modal-scroll")).FillWidth().Grow(1).Shrink(1).MinHeight(0).Children(func() {
				bodyPad := float32(20)
				if phone {
					bodyPad = 16
				}
				ui.Column(c.Key("pk-modal-body")).FillWidth().MinWidth(0).Padding(bodyPad).Gap(16).Children(func() {
					if st.err != "" {
						pageNotice(c, "alert", "Belum berhasil", st.err)
					}
					ui.Column(c.Key("pk-field-name")).FillWidth().MinWidth(0).Gap(6).Children(func() {
						ui.Text(c, "Nama proker").FontSize(13).FontWeight(600)
						ui.TextInput(c.Key("pk-name"), &st.name).Label("Nama proker").Placeholder("mis. ITC 2027").FillWidth().Disabled(st.busy)
					})

					// Inline searchable Ketua proker picker (no floating overlay)
					ui.Column(c.Key("pk-field-chair")).FillWidth().MinWidth(0).Gap(8).Children(func() {
						ui.Row(c).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "Ketua proker").FontSize(13).FontWeight(600)
							muted(c, "· opsional, bisa diubah nanti").FontSize(12)
						})
						trig := ui.ButtonBase(c.Key("pk-chair-trigger")).Label("Ketua proker: "+chairLabel).Row().FillWidth().MinWidth(0).MinHeight(phoneSize(phone, touchMin, 40)).Padding(0, 12).Gap(10).AlignItems(ui.Center).Justify(ui.SpaceBetween).Radius(8).Background(t.Background).Border(1, t.Border).Disabled(st.busy).Transition(motionState)
						if st.chairOpen {
							trig.BorderColor(t.Accent)
						} else if trig.Hovered() {
							trig.Background(t.SurfaceHover)
						}
						trig.FocusRing(trig.FocusVisible()).Children(func() {
							ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Box(c).Size(24, 24).Radius(12).Background(t.SurfaceHover).Border(1, t.Border).Center().Shrink(0).Children(func() {
									ui.Text(c, chairInit).FontSize(10).FontWeight(600).TextColor(t.Accent)
								})
								ui.Text(c, chairLabel).FontSize(13).TextColor(t.Text).MaxLines(1).Grow(1).MinWidth(0)
							})
							chev := "down"
							if st.chairOpen {
								chev = "up"
							}
							ui.Icon(c, spaceIcon(chev)).Size(16, 16).TextColor(t.TextMuted).Shrink(0)
						})
						if trig.Clicked() {
							st.chairOpen = !st.chairOpen
						}

						if st.chairOpen {
							ui.Column(c.Key("pk-chair-panel")).FillWidth().MinWidth(0).Radius(8).Background(t.Background).Border(1, t.Border).Clip().Children(func() {
								ui.Box(c).FillWidth().Padding(8).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
									ui.TextInput(c.Key("pk-chair-search"), &st.chairQuery).Label("Cari anggota divisi").Placeholder("Cari anggota divisi…").Search().FillWidth()
								})
								q := strings.ToLower(strings.TrimSpace(st.chairQuery))
								ui.Scroll(c.Key("pk-chair-list")).FillWidth().MaxHeight(180).Children(func() {
									ui.Column(c).FillWidth().Padding(4).Gap(2).Children(func() {
										shown := 0
										pickerItem := func(key string, pid id.ID, name, initText, role string) {
											selected := st.chair == pid
											row := ui.ButtonBase(c.Key("pk-c-"+key)).Label(name).Row().FillWidth().MinWidth(0).MinHeight(phoneSize(phone, touchMin, 36)).Padding(6, 10).Gap(10).Radius(6).AlignItems(ui.Center).Justify(ui.SpaceBetween).Transition(motionState)
											if selected {
												row.Background(accentSoft(t))
											} else if row.Hovered() {
												row.Background(t.SurfaceHover)
											}
											row.FocusRing(row.FocusVisible()).Children(func() {
												ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
													ui.Box(c).Size(24, 24).Radius(12).Background(t.SurfaceHover).Border(1, t.Border).Center().Shrink(0).Children(func() {
														ui.Text(c, initText).FontSize(10).FontWeight(600).TextColor(t.Accent)
													})
													ui.Text(c, name).FontSize(13).TextColor(t.Text).MaxLines(1).Grow(1).MinWidth(0)
												})
												if selected {
													ui.Text(c, "Dipilih").FontSize(12).FontWeight(600).TextColor(t.Accent).Shrink(0)
												} else if role != "" {
													muted(c, role).FontSize(12).Shrink(0)
												}
											})
											if row.Clicked() {
												st.chair = pid
												st.chairOpen = false
												st.chairQuery = ""
											}
											shown++
										}
										if q == "" || strings.Contains("belum ditentukan", q) {
											pickerItem("none", id.Nil, "Belum ditentukan", "—", "Opsional")
										}
										for _, p := range st.people {
											if q != "" && !strings.Contains(strings.ToLower(p.DisplayName), q) {
												continue
											}
											pickerItem(p.ID.String(), p.ID, p.DisplayName, personInitials(p.DisplayName), "Anggota")
										}
										if shown == 0 {
											ui.Box(c).FillWidth().Padding(10).Children(func() {
												muted(c, "Tidak ada anggota yang cocok.").FontSize(12)
											})
										}
									})
								})
							})
						}
					})

					// Visibility radio cards (always in flow below the picker, zero overlap)
					ui.Column(c.Key("pk-field-vis")).FillWidth().MinWidth(0).Gap(8).Children(func() {
						ui.Text(c, "Siapa yang bisa membaca catatan utama").FontSize(13).FontWeight(600)
						visCard := func(key, title, desc string, selected bool) bool {
							card := ui.ButtonBase(c.Key(key)).Label(title).Row().FillWidth().MinWidth(0).Padding(12).Gap(10).Radius(8).AlignItems(ui.Start).Background(t.Background).Border(1, t.Border).Transition(motionState)
							if selected {
								card.Background(accentSoft(t)).BorderColor(spaceMix(t.Accent, t.Border, .45))
							} else if card.Hovered() {
								card.Background(t.SurfaceHover)
							}
							card.FocusRing(card.FocusVisible())
							touchTarget(c, card)
							card.Children(func() {
								ringColor := t.TextMuted
								if selected {
									ringColor = t.Accent
								}
								ui.Box(c).Size(16, 16).Radius(8).Margin(2, 0, 0, 0).Border(1.5, ringColor).Center().Shrink(0).Children(func() {
									if selected {
										ui.Box(c).Size(8, 8).Radius(4).Background(t.Accent)
									}
								})
								ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
									ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(t.Text)
									muted(c, desc).FontSize(12)
								})
							})
							return card.Clicked()
						}
						visCols := 2
						if phone {
							visCols = 1
						}
						ui.Grid(c.Key("pk-vis-grid")).FillWidth().MinWidth(0).Columns(visCols).Gap(10).Children(func() {
							if visCard("pk-vis-all", "Semua pengurus", "Terbuka untuk seluruh divisi periode aktif.", !st.divisionOnly) {
								st.divisionOnly = false
							}
							if visCard("pk-vis-div", "Hanya divisi ini", "Terbatas untuk anggota "+divName+".", st.divisionOnly) {
								st.divisionOnly = true
							}
						})
					})
				})
			})

			// Footer
			foot := ui.Row(c.Key("pk-modal-foot")).FillWidth().Padding(14, 20).Gap(8).AlignItems(ui.Center).Justify(ui.End).Background(spaceMix(t.Surface, t.Background, .5)).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Shrink(0)
			if phone {
				foot.Padding(12, 16)
			}
			foot.Children(func() {
				cancel := spaceButton(c.Key("pk-cancel"), "Batal", "", false).Border(1, t.Border).Background(t.Surface).Disabled(st.busy)
				save := primarySpaceButton(c.Key("pk-save"), "Buat proker", "check").Disabled(st.busy || a.conn != connOnline)
				if phone {
					cancel.Grow(1).Justify(ui.Center)
					save.Grow(1).Justify(ui.Center)
				}
				if cancel.Clicked() {
					st.creating = false
				}
				if save.Clicked() {
					a.createProker()
				}
			})
		})
	})
	if !st.creating {
		st.chairOpen, st.chairQuery = false, ""
	}
}

// prokerPill is a small outlined label of the header.
func prokerPill(c *ui.Context, key, icon, text string, color ui.Color) {
	t := c.Theme()
	ui.Row(c.Key(key)).Shrink(0).Height(24).Padding(0, 8).Gap(5).Radius(6).Border(1, t.Border).Background(t.Surface).AlignItems(ui.Center).Children(func() {
		if icon != "" {
			ui.Icon(c, spaceIcon(icon)).Size(12, 12).TextColor(color)
		}
		ui.Text(c, text).FontSize(12).TextColor(color).MaxLines(1)
	})
}

// prokerDetail is a proker's page: header, then the meetings and evals
// beside the main note, hari-H lists and team (one column on a phone).
func (a *App) prokerDetail(c *ui.Context, pk api.Proker, phone bool) {
	st := &a.proker
	t := c.Theme()
	now := time.Now()
	ui.Column(c.Key("pk-back")).Children(func() {
		if backLink(c, "Program Kerja").Clicked() {
			st.selected, st.chain = id.Nil, id.Nil
		}
	})
	ui.Row(c.Key("pk-head")).FillWidth().MinWidth(0).Wrap().Gap(12).AlignItems(ui.End).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			muted(c, "Proker · "+pk.DivisionName).FontSize(12)
			ui.Text(c, pk.Name).FontSize(24).Bold().MaxLines(2)
			ui.Row(c).Wrap().Gap(6).Children(func() {
				if w := prokerWaiting(st.meetings, st.notes, now); w > 0 {
					prokerPill(c, "pill-wait", "alert", fmt.Sprintf("%d belum dinotulen", w), t.Warning)
				} else {
					prokerPill(c, "pill-ok", "check", "Berjalan", t.Success)
				}
				chair := "Ketua belum ditentukan"
				if pk.Chair != nil {
					chair = "Ketua: " + pk.Chair.DisplayName
				}
				prokerPill(c, "pill-chair", "user", chair, t.TextMuted)
				if main := noteByID(st.notes, pk.NoteID); main != nil {
					prokerPill(c, "pill-vis", "globe", "Catatan: "+api.NoteVisibilityLabel(main.Visibility), t.TextMuted)
				}
			})
		})
		if sp := a.prokerSpace(pk); sp != nil && !sp.ReadOnly {
			if primarySpaceButton(c.Key("pk-meet"), "Rapat atau eval", "plus").Disabled(a.conn != connOnline).Clicked() {
				a.prokerNewMeeting(pk)
			}
		}
	})
	main := func() {
		ui.Text(c, "RAPAT DAN EVAL · CATATAN MASING-MASING").FontSize(11).Bold().TextColor(t.TextMuted)
		if st.detailBusy && st.detailFor == pk.ID && len(st.meetings) == 0 {
			prokerSkeleton(c)
		}
		if st.meetingsNote != "" {
			muted(c, st.meetingsNote).FontSize(12)
		}
		if !st.detailBusy && len(st.meetings) == 0 && st.meetingsNote == "" {
			pageEmpty(c, "calendar", "Belum ada rapat", "Rapat atau eval yang dibuat dengan proker ini muncul di sini berurutan, masing-masing dengan catatannya sendiri.")
		}
		for _, m := range st.meetings {
			a.prokerMeetingRow(c, pk, m, now)
		}
	}
	side := func() {
		a.prokerMainNoteCard(c, pk)
		a.prokerHariHCard(c, pk)
		a.prokerTeamCard(c, pk)
	}
	if phone {
		ui.Column(c.Key("pk-body")).FillWidth().MinWidth(0).Gap(12).Children(func() {
			a.prokerMainNoteCard(c, pk)
			main()
			a.prokerHariHCard(c, pk)
			a.prokerTeamCard(c, pk)
		})
		return
	}
	ui.Row(c.Key("pk-body")).FillWidth().MinWidth(0).Gap(20).AlignItems(ui.Start).Children(func() {
		ui.Column(c.Key("pk-main")).Grow(1).MinWidth(0).Gap(12).Children(main)
		ui.Column(c.Key("pk-side")).Width(340).Shrink(0).Gap(12).Children(side)
	})
}

// prokerMeetingRow is one meeting or eval: day, title, status badge,
// chain dots while it waits, and Buka catatan / Urus notulen.
func (a *App) prokerMeetingRow(c *ui.Context, pk api.Proker, m api.Meeting, now time.Time) {
	st := &a.proker
	t := c.Theme()
	note := noteByID(st.notes, m.NoteID)
	state, step := prokerMeetingStatus(m, note, now)
	loc := meetingLoc(m)
	card := ui.Column(c.Key("m-"+m.ID.String())).FillWidth().MinWidth(0).Padding(14, 16).Gap(8).Radius(10).Background(t.Surface).Border(1, t.Border)
	if state == prokerMeetingWaiting {
		card.BorderColor(spaceMix(t.Warning, t.Border, .5))
	}
	card.Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, meetingDay(m.StartsAt.In(loc))).FontSize(12).TextColor(t.TextMuted).Width(84).Shrink(0)
			ui.Text(c, m.Title).Bold().Grow(1).MinWidth(0).MaxLines(2)
			color := t.TextMuted
			switch state {
			case prokerMeetingFilled:
				color = t.Success
			case prokerMeetingWaiting:
				color = t.Warning
			case prokerMeetingCancelled:
				color = t.Danger
			}
			statusPill(c, prokerStatusLabel(state, step), color)
		})
		ui.Row(c).FillWidth().MinWidth(0).Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
			info := prokerMeetingKind(m)
			switch {
			case state == prokerMeetingPlanned:
				info += " · Terjadwal " + meetingClock(m.StartsAt.In(loc))
			case m.Notetaker != nil:
				info += " · Notulen " + m.Notetaker.DisplayName
			}
			muted(c, info).FontSize(12).Grow(1).MinWidth(0)
			if state == prokerMeetingWaiting {
				prokerChainDots(c, step)
			}
			if state == prokerMeetingWaiting {
				if accentLink(c.Key("chain"), "Urus notulen").Clicked() {
					st.chain = m.ID
				}
			} else if note != nil {
				if accentLink(c.Key("open"), "Buka catatan").Clicked() {
					a.openProkerNote(*note)
				}
			}
		})
	})
}

// prokerChainDots is H+1 ▬ H+2 ▬ H+3, filled up to the step reached.
func prokerChainDots(c *ui.Context, step int) {
	t := c.Theme()
	ui.Row(c.Key("dots")).Gap(5).AlignItems(ui.Center).Children(func() {
		for i := 1; i <= 3; i++ {
			ui.Text(c.Key(i), fmt.Sprintf("H+%d", i)).FontSize(10).TextColor(t.TextMuted)
			color := t.Border
			if i <= step {
				color = t.Success
				if i == min(step, 3) {
					color = t.Warning
				}
			}
			ui.Box(c.Key(fmt.Sprint("b", i))).Size(18, 5).Radius(3).Background(color)
		}
	})
}

func prokerCard(c *ui.Context, key, icon, title, aside string, fn func()) {
	t := c.Theme()
	ui.Column(c.Key(key)).FillWidth().MinWidth(0).Padding(16).Gap(10).Radius(11).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, spaceIcon(icon)).Size(16, 16).TextColor(t.Text)
			ui.Text(c, title).Bold().Grow(1).MinWidth(0)
			if aside != "" {
				muted(c, aside).FontSize(12)
			}
		})
		fn()
	})
}

func (a *App) prokerMainNoteCard(c *ui.Context, pk api.Proker) {
	st := &a.proker
	prokerCard(c, "pk-note", "note", "Catatan utama", "otomatis", func() {
		main := noteByID(st.notes, pk.NoteID)
		if main == nil {
			muted(c, "Catatan utama belum terbaca. Mungkin hanya untuk divisi penyelenggara.").FontSize(12)
			return
		}
		meetings := 0
		for _, n := range st.notes {
			if n.Kind == api.NoteKindRapat {
				meetings++
			}
		}
		muted(c, fmt.Sprintf("Ringkasan, rapat inti, rapat divisi, evaluasi, keputusan, dan tindak lanjut. %d catatan rapat terhubung.", meetings)).FontSize(12)
		if accentLink(c.Key("open-main"), "Buka catatan utama").Clicked() {
			a.openProkerNote(*main)
		}
	})
}

// prokerHariHCard lists the proker's hari-H lists (114's harih_lists whose
// proker is this one) for members of the organising division: the title
// opens the list's note, "Mode hari-H" the mode, "+ List hari-H" the
// Catatan baru sheet with the kind and the proker (#121). Others see the
// list notes they may read.
func (a *App) prokerHariHCard(c *ui.Context, pk api.Proker) {
	st := &a.proker
	prokerCard(c, "pk-harih", "task", "List hari-H", "Divisi", func() {
		member := false
		for _, d := range a.harihDivisions() {
			member = member || d.div.ID == pk.OwnerDivisionID
		}
		if !member {
			lists := []api.Note{}
			for _, n := range st.notes {
				if n.Kind == api.NoteKindListHariH {
					lists = append(lists, n)
				}
			}
			if len(lists) == 0 {
				muted(c, "List persiapan dan beres-beres pulang hanya dibaca divisi "+pk.DivisionName+".").FontSize(12)
			}
			for _, n := range lists {
				n := n
				if accentLink(c.Key("hh-"+n.ID.String()), n.Title).Clicked() {
					a.openProkerNote(n)
				}
			}
			return
		}
		hh := &a.harih
		if hh.period != a.periodID {
			*hh = harihUIState{period: a.periodID}
		}
		if hh.division != pk.OwnerDivisionID && !hh.loading && !hh.busy {
			hh.division, hh.lists, hh.open, hh.loaded = pk.OwnerDivisionID, nil, nil, false
		}
		if hh.division == pk.OwnerDivisionID && !hh.loaded && !hh.loading && hh.err == "" {
			a.runHariH(nil)
		}
		lists := prokerHariHLists(hh.lists, pk.Name)
		if !hh.loaded {
			muted(c, "Memuat…").FontSize(12)
		} else if len(lists) == 0 {
			muted(c, "Belum ada list untuk "+pk.Name+". List persiapan dan beres-beres pulang hanya dibaca divisi.").FontSize(12)
		}
		for _, l := range lists {
			l := l
			ui.Row(c.Key("hh-" + l.ID.String())).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					if note := noteByID(st.notes, l.NoteID); note != nil {
						if accentLink(c.Key("open"), l.Title).Clicked() {
							a.openProkerNote(*note)
						}
					} else {
						ui.Text(c, l.Title).FontSize(13).MaxLines(1)
					}
					muted(c, fmt.Sprintf("%d dari %d dicentang", l.Checked, l.Total)).FontSize(11)
				})
				if accentLink(c.Key("mode"), "Mode hari-H").Clicked() {
					a.openHariHMode(pk.OwnerDivisionID, l)
				}
			})
		}
		if accentLink(c.Key("hh-new"), "+ List hari-H").Clicked() {
			if !a.beginHariHNote(pk.OwnerDivisionID, pk.Name) {
				a.proker.notice = "List hari-H dibuat di Space " + pk.DivisionName + ", yang tidak kamu buka."
			}
		}
	})
}

// prokerHariHLists are a division's hari-H lists of one proker, by name as
// 114 links them.
func prokerHariHLists(lists []api.HariHList, proker string) []api.HariHList {
	out := []api.HariHList{}
	for _, l := range lists {
		if !l.Archived && strings.EqualFold(strings.TrimSpace(l.Proker), strings.TrimSpace(proker)) {
			out = append(out, l)
		}
	}
	return out
}

func (a *App) prokerTeamCard(c *ui.Context, pk api.Proker) {
	prokerCard(c, "pk-team", "users", "Tim", "", func() {
		person := func(key, name, role string) {
			ui.Row(c.Key(key)).FillWidth().MinWidth(0).Gap(10).AlignItems(ui.Center).Children(func() {
				avatar(c, name, 28)
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, name).FontSize(13).MaxLines(1)
					muted(c, role).FontSize(11)
				})
			})
		}
		if pk.Chair != nil {
			person("chair", pk.Chair.DisplayName, "Ketua proker · pengingat H+2")
		} else {
			person("chair", "Ketua belum ditentukan", "Kadiv bisa menunjuknya")
		}
		person("kadiv", firstNonEmpty(pk.CreatedBy.DisplayName, "Kadiv "+pk.DivisionName), "Kadiv "+pk.DivisionName+" · pengingat H+3")
		person("notulen", "Notulen", "Ditunjuk per rapat · pengingat H+1")
	})
}

func (a *App) prokerChainMeeting() *api.Meeting {
	st := &a.proker
	if st.chain == id.Nil {
		return nil
	}
	for i := range st.meetings {
		if st.meetings[i].ID == st.chain {
			return &st.meetings[i]
		}
	}
	return nil
}

// prokerChainView is "Urus notulen": the reminder chain of a meeting whose
// note is still its template, and who writes it now.
func (a *App) prokerChainView(c *ui.Context, pk api.Proker, m api.Meeting) {
	st := &a.proker
	t := c.Theme()
	now := time.Now()
	loc := meetingLoc(m)
	if backLink(c, "Proker "+pk.Name).Clicked() {
		st.chain = id.Nil
		return
	}
	muted(c, "Pengingat notulen · Proker "+pk.Name).FontSize(12)
	ui.Text(c, m.Title+" belum dinotulen").FontSize(22).Bold().MaxLines(3)
	muted(c, meetingWhen(m)+" · catatannya sudah dibuat otomatis, isinya masih template.").FontSize(13)
	ui.Column(c.Key("chain")).FillWidth().MaxWidth(640).MinWidth(0).Padding(18).Gap(0).Radius(11).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Text(c, "RANTAI PENGINGAT").FontSize(11).Bold().TextColor(t.TextMuted).Padding(0, 0, 10, 0)
		// The kadiv who made the proker (only the kadiv may).
		steps := prokerChain(m, &pk, pk.CreatedBy.DisplayName, now)
		for i, s := range steps {
			ui.Row(c.Key(i)).FillWidth().MinWidth(0).Gap(12).AlignItems(ui.Start).Padding(6, 0).Children(func() {
				dot := ui.Box(c).Size(26, 26).Radius(13).Border(2, t.Border).Shrink(0).Center()
				switch {
				case s.now:
					dot.Background(t.Accent).BorderColor(t.Accent).Children(func() {
						ui.Icon(c, spaceIcon("bell")).Size(13, 13).TextColor(t.AccentText)
					})
				case s.done:
					dot.BorderColor(t.Success).Children(func() {
						ui.Icon(c, spaceIcon("check")).Size(13, 13).TextColor(t.Success)
					})
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, s.title).Bold().FontSize(13)
					when := meetingDay(s.at.In(loc)) + " · " + meetingClock(s.at.In(loc))
					muted(c, when+" · "+s.who).FontSize(12)
				})
			})
		}
		muted(c, "Rantai berhenti sendiri begitu catatan terisi. Notulen boleh siapa saja yang ditunjuk; pengingat dikirim ke perangkat dan WhatsApp.").FontSize(12).Padding(10, 0, 0, 0)
	})
	ui.Row(c).Wrap().Gap(8).Children(func() {
		if note := noteByID(st.notes, m.NoteID); note != nil {
			if primarySpaceButton(c.Key("write"), "Saya tulis sekarang", "edit").Clicked() {
				st.chain = id.Nil
				a.openProkerNote(*note)
			}
		}
		if spaceButton(c.Key("back2"), "Kembali ke proker", "left", false).Clicked() {
			st.chain = id.Nil
		}
	})
	muted(c, "Atau teruskan pesan notulen ke AI-mu: \"masukkan ke catatan proker "+pk.Name+", bagian "+m.Title+"\".").FontSize(12)
}
