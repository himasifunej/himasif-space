package appui

import (
	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/id"
)

// meetingProkerSection is the meeting form's Proker & notulen (1.1): the
// proker a meeting or eval belongs to (its note is then made with the
// template, Evaluasi when the title says eval) and who takes its notulen,
// who gets the H+1 reminder.
func (a *App) meetingProkerSection(c *ui.Context, d *meetingDraft) {
	if _, ok := a.prokerService(); !ok {
		return
	}
	st := &a.proker
	if st.period != a.periodID {
		*st = prokerUIState{}
	}
	if !st.loaded && !st.loading && st.err == "" {
		a.loadProkers()
	}
	if len(st.items) == 0 && d.proker == id.Nil {
		return
	}
	formSection(c, "Proker & notulen", "Rapat atau eval proker mendapat catatan sendiri, dan notulennya diingatkan H+1 bila catatan belum diisi.", func() {
		ui.Row(c.Key("mp-prokers")).FillWidth().Wrap().Gap(6).Children(func() {
			if spaceButton(c.Key("mp-none"), "Tanpa proker", "", d.proker == id.Nil).Clicked() {
				d.proker, d.prokerSet = id.Nil, true
			}
			for _, pk := range st.items {
				if spaceButton(c.Key("mp-"+pk.ID.String()), pk.Name, "folder", d.proker == pk.ID).Clicked() {
					d.proker, d.prokerSet = pk.ID, true
				}
			}
		})
		label := "Belum ditunjuk"
		for _, m := range a.meetings.members {
			if m.ID == d.notetaker {
				label = m.DisplayName
			}
		}
		fieldLabel(c, "Notulen", false)
		ui.MenuButton(c.Key("mp-notetaker"), label, func(m *ui.Menu) {
			if m.Item("Belum ditunjuk").Checked(d.notetaker == id.Nil).Chosen() {
				d.notetaker, d.notetakerSet = id.Nil, true
			}
			for _, p := range a.meetings.members {
				if m.Item(p.DisplayName).Checked(p.ID == d.notetaker).Chosen() {
					d.notetaker, d.notetakerSet = p.ID, true
				}
			}
		})
	})
}
