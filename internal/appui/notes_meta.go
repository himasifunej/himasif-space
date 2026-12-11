package appui

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Catatan berjenis (1.1, #113): the note panel's minimum, neutral controls
// for a note's kind, who reads it and its proker. The full Notes design
// waits for the owner's choice of canvas; this keeps the feature usable on
// spacedev until then.

// NoteMetaAPI is the server's kinds, visibility and prokers (1.1).
// Without it the section stays hidden.
type NoteMetaAPI interface {
	SetNoteMeta(context.Context, id.ID, api.NoteMetaRequest) (api.Note, error)
	ListProkers(context.Context, id.ID) ([]api.Proker, error)
}

type noteMetaState struct {
	busy       bool
	err        string
	prokers    []api.Proker
	prokersFor id.ID
	loading    bool
	// kindFilter ("" all, "none" no kind) and prokerFilter narrow the
	// list of notes.
	kindFilter   string
	prokerFilter id.ID
	// newKind and newVisibility are the create sheet's choice.
	newKind       string
	newVisibility string
}

func (a *App) noteMetaService() (NoteMetaAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c, true
	}
	s, ok := a.api.(NoteMetaAPI)
	return s, ok
}

// noteKindOptions are the kinds a picker offers, "" (Tanpa jenis) first.
func noteKindOptions() []string { return append([]string{api.NoteKindNone}, api.NoteKinds...) }

// noteMetaSection is the panel's "Jenis & akses".
func (a *App) noteMetaSection(c *ui.Context) {
	n := a.notes.note
	if n == nil {
		return
	}
	svc, ok := a.noteMetaService()
	if !ok {
		return
	}
	st := &a.notes.meta
	if st.prokersFor != n.PeriodID && !st.loading {
		st.loading, st.prokersFor = true, n.PeriodID
		gen, pid := a.gen, n.PeriodID
		a.async(func() func() {
			list, err := svc.ListProkers(context.Background(), pid)
			return func() {
				if gen != a.gen {
					return
				}
				st.loading = false
				if err == nil {
					st.prokers = list
				}
			}
		})
	}
	t := c.Theme()
	manage := n.Permissions.Manage && !st.busy
	chip := func(key, text string, on, enabled bool) bool {
		b := ui.ButtonBase(c.Key(key)).Label(text).Height(26).Padding(0, 10).Radius(13).AlignItems(ui.Center).Border(1, t.Border).TextColor(t.TextMuted).Disabled(!enabled)
		if on {
			b.BorderColor(t.Accent).Background(spaceMix(t.Accent, t.Surface, .9)).TextColor(t.Accent)
		} else if enabled && b.Hovered() {
			b.Background(t.SurfaceHover).TextColor(t.Text)
		}
		b.FocusRing(b.FocusVisible()).Children(func() { ui.Text(c, text).FontSize(12) })
		return b.Clicked() && enabled && !on
	}
	vis := n.Visibility
	if vis == "" {
		vis = api.NoteVisibilityDivision
	}
	notePanelSection(c, "sec-meta", "Jenis & akses", func() {
		muted(c, "Jenis").FontSize(11)
		ui.Row(c.Key("kinds")).FillWidth().Wrap().Gap(6).Children(func() {
			for _, k := range noteKindOptions() {
				if chip("kind-"+k, api.NoteKindLabel(k), n.Kind == k, manage) {
					kind := k
					a.setNoteMeta(api.NoteMetaRequest{Kind: &kind})
				}
			}
		})
		muted(c, "Siapa yang membaca").FontSize(11)
		ui.Row(c.Key("visibility")).FillWidth().Wrap().Gap(6).Children(func() {
			for _, v := range api.NoteVisibilities {
				// Only the writer makes a note private or opens it.
				enabled := manage && (n.CreatedBy.ID == a.user.ID || (v != api.NoteVisibilityPrivate && vis != api.NoteVisibilityPrivate))
				if chip("vis-"+v, api.NoteVisibilityLabel(v), vis == v, enabled) {
					value := v
					a.setNoteMeta(api.NoteMetaRequest{Visibility: &value})
				}
			}
		})
		if n.PublicLink != nil {
			muted(c, "Juga publik lewat tautan.").FontSize(11)
		}
		muted(c, "Proker").FontSize(11)
		ui.Row(c.Key("prokers")).FillWidth().Wrap().Gap(6).Children(func() {
			if chip("proker-none", "Tanpa proker", n.Proker == nil, manage) {
				a.setNoteMeta(api.NoteMetaRequest{ClearProker: true})
			}
			for _, pk := range st.prokers {
				on := n.Proker != nil && n.Proker.ID == pk.ID
				if chip("proker-"+pk.ID.String(), pk.Name, on, manage) {
					pid := pk.ID
					a.setNoteMeta(api.NoteMetaRequest{ProkerID: &pid})
				}
			}
			if n.Proker != nil && !containsProker(st.prokers, n.Proker.ID) {
				chip("proker-cur", n.Proker.Name, true, false)
			}
		})
		if st.err != "" {
			ui.Text(c, st.err).FontSize(12).TextColor(t.Danger)
		}
	})
}

func containsProker(list []api.Proker, pid id.ID) bool {
	for _, pk := range list {
		if pk.ID == pid {
			return true
		}
	}
	return false
}

func (a *App) setNoteMeta(req api.NoteMetaRequest) {
	svc, ok := a.noteMetaService()
	n := a.notes.note
	if !ok || n == nil || a.notes.meta.busy {
		return
	}
	gen, nid := a.gen, n.ID
	a.notes.meta.busy, a.notes.meta.err = true, ""
	a.async(func() func() {
		saved, err := svc.SetNoteMeta(context.Background(), nid, req)
		return func() {
			if gen != a.gen {
				return
			}
			a.notes.meta.busy = false
			if err != nil {
				a.notes.meta.err = a.failed(err)
				return
			}
			if a.notes.note != nil && a.notes.note.ID == nid {
				a.notes.note.Kind, a.notes.note.Visibility, a.notes.note.Proker = saved.Kind, saved.Visibility, saved.Proker
				a.replaceNote(*a.notes.note)
			}
		}
	})
}

// noteBlockSource is the small "oleh Muse" over a block an AI wrote.
func noteBlockSource(c *ui.Context, b api.NoteBlock) {
	if b.Source == nil || b.Source.Kind != api.BlockSourceAI {
		return
	}
	t := c.Theme()
	ui.Row(c.Key("ai-source")).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(t.Accent)
		ui.Text(c, "oleh "+firstNonEmpty(b.Source.Name, "AI")).FontSize(11).TextColor(t.TextMuted)
	})
}

// noteListFilters is the list's row of kind and proker filters, shown once
// a note of the list has a kind or a proker.
func (a *App) noteListFilters(c *ui.Context) {
	kinds := map[string]bool{}
	prokers := []api.ProkerRef{}
	for _, n := range a.notes.items {
		if n.Kind != "" {
			kinds[n.Kind] = true
		}
		if n.Proker != nil && !containsRef(prokers, n.Proker.ID) {
			prokers = append(prokers, *n.Proker)
		}
	}
	st := &a.notes.meta
	if len(kinds) == 0 && len(prokers) == 0 && st.kindFilter == "" && st.prokerFilter == id.Nil {
		return
	}
	t := c.Theme()
	chip := func(key, text string, on bool) bool {
		b := ui.ButtonBase(c.Key(key)).Label("Saring: "+text).Height(24).Padding(0, 9).Radius(12).AlignItems(ui.Center).Border(1, t.Border).TextColor(t.TextMuted)
		if on {
			b.BorderColor(t.Accent).Background(spaceMix(t.Accent, t.Surface, .9)).TextColor(t.Accent)
		} else if b.Hovered() {
			b.Background(t.SurfaceHover)
		}
		b.FocusRing(b.FocusVisible()).Children(func() { ui.Text(c, text).FontSize(11) })
		return b.Clicked()
	}
	ui.Row(c.Key("note-filters")).FillWidth().Wrap().Gap(6).Children(func() {
		if chip("f-all", "Semua jenis", st.kindFilter == "") {
			st.kindFilter = ""
		}
		for _, k := range api.NoteKinds {
			if kinds[k] && chip("f-"+k, api.NoteKindLabel(k), st.kindFilter == k) {
				st.kindFilter = k
			}
		}
		for _, pk := range prokers {
			on := st.prokerFilter == pk.ID
			if chip("fp-"+pk.ID.String(), "Proker "+pk.Name, on) {
				if on {
					st.prokerFilter = id.Nil
				} else {
					st.prokerFilter = pk.ID
				}
			}
		}
	})
}

// noteListShown reports whether the list's filters keep a note.
func (a *App) noteListShown(n api.Note) bool {
	st := &a.notes.meta
	if st.kindFilter != "" && n.Kind != st.kindFilter {
		return false
	}
	return st.prokerFilter == id.Nil || n.Proker != nil && n.Proker.ID == st.prokerFilter
}

func containsRef(list []api.ProkerRef, pid id.ID) bool {
	for _, r := range list {
		if r.ID == pid {
			return true
		}
	}
	return false
}

// noteCreateMeta is the create sheet's kind and visibility.
func (a *App) noteCreateMeta(c *ui.Context) {
	if _, ok := a.noteMetaService(); !ok {
		return
	}
	st := &a.notes.meta
	t := c.Theme()
	chip := func(key, text string, on bool) bool {
		b := ui.ButtonBase(c.Key(key)).Label(text).Height(28).Padding(0, 11).Radius(14).AlignItems(ui.Center).Border(1, t.Border).TextColor(t.TextMuted).Disabled(a.notes.busy)
		if on {
			b.BorderColor(t.Accent).Background(spaceMix(t.Accent, t.Surface, .9)).TextColor(t.Accent)
		} else if b.Hovered() {
			b.Background(t.SurfaceHover)
		}
		b.FocusRing(b.FocusVisible()).Children(func() { ui.Text(c, text).FontSize(12) })
		return b.Clicked()
	}
	vis := st.newVisibility
	if vis == "" {
		vis = api.NoteVisibilityDivision
		if st.newKind == api.NoteKindPribadi {
			vis = api.NoteVisibilityPrivate
		}
	}
	formSection(c, "Jenis & akses", "Jenis membantu menyaring catatan. Pribadi hanya terbaca olehmu.", func() {
		ui.Row(c.Key("new-kinds")).FillWidth().Wrap().Gap(6).Children(func() {
			for _, k := range noteKindOptions() {
				if chip("new-kind-"+k, api.NoteKindLabel(k), st.newKind == k) {
					st.newKind = k
				}
			}
		})
		ui.Row(c.Key("new-vis")).FillWidth().Wrap().Gap(6).Children(func() {
			for _, v := range api.NoteVisibilities {
				if chip("new-vis-"+v, api.NoteVisibilityLabel(v), vis == v) {
					st.newVisibility = v
				}
			}
		})
	})
}
