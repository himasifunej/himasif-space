package appui

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Nama jargon (#132): HIMASIF names each board after the jargon voted at
// its first big meeting ("HIMASIF Astra Viva Viva Fortis"), not a
// "kabinet". While the period's jargon is empty, Untukku asks BPH to fill
// it, in the same card as Siapkan divisi; "Nanti saja" hides it for
// jargonLaterFor. Pengetahuan HIMASIF lets BPH change it any time.

// PeriodJargonAPI fills the nama jargon of a period; *client.Client
// implements it.
type PeriodJargonAPI interface {
	SetPeriodJargon(ctx context.Context, periodID id.ID, jargon string) (api.Period, error)
}

// jargonLaterFor is how long "Nanti saja" hides the prompt.
const jargonLaterFor = 5 * 24 * time.Hour

// jargonState is the jargon editor, on Untukku and on Pengetahuan.
type jargonState struct {
	draft  string
	period id.ID
	busy   bool
	msg    string
	bad    bool
	// later hides the prompt for this session as soon as "Nanti saja" is
	// pressed, before the server has the mark.
	later bool
}

// periodBPH reports whether the account is a member of BPH in the period
// shown, as its Spaces say. The server checks again.
func (a *App) periodBPH() bool {
	if a.isAdmin() {
		return false
	}
	for _, sp := range a.access.spaces {
		if sp.Access == api.AccessMember && sp.PeriodID == a.periodID && isBPHSpace(&sp) {
			return true
		}
	}
	return false
}

// jargonEditable reports whether the account may fill the shown period's
// jargon: BPH, in a period that is not closed.
func (a *App) jargonEditable() bool {
	p := a.period()
	return p != nil && p.Status != api.PeriodClosed && a.periodBPH()
}

// jargonPromptDue tells whether Untukku asks for the jargon now.
func (a *App) jargonPromptDue(now time.Time) bool {
	if !a.jargonEditable() || a.period().Jargon != "" || a.untuk.jargon.later {
		return false
	}
	if !a.onb.loaded || a.onb.user != a.user.ID {
		return false
	}
	if at, ok := a.onb.data.Marks[api.OnboardJargonLater]; ok && now.Sub(at) < jargonLaterFor {
		return false
	}
	return true
}

// jargonLater is "Nanti saja": hidden now, back after jargonLaterFor.
func (a *App) jargonLater() {
	a.untuk.jargon.later = true
	if a.onb.data.Marks == nil {
		a.onb.data.Marks = map[string]time.Time{}
	}
	a.onb.data.Marks[api.OnboardJargonLater] = time.Now()
	svc, ok := a.onboardingService()
	if !ok {
		return
	}
	// A server without the mark (older than #132) answers an error: the
	// prompt then stays hidden for this session only.
	a.async(func() func() {
		_, _ = svc.MarkOnboarding(context.Background(), api.OnboardingMark{Key: api.OnboardJargonLater})
		return func() {}
	})
}

// saveJargon sends the jargon of the shown period.
func (a *App) saveJargon(jargon string) {
	st := &a.untuk.jargon
	p := a.period()
	svc, ok := a.api.(PeriodJargonAPI)
	if p == nil || !ok || st.busy {
		return
	}
	pid, gen := p.ID, a.gen
	st.busy, st.msg, st.bad = true, "", false
	a.async(func() func() {
		out, err := svc.SetPeriodJargon(context.Background(), pid, jargon)
		return func() {
			if gen != a.gen {
				return
			}
			st := &a.untuk.jargon
			st.busy = false
			if err != nil {
				st.msg, st.bad = a.failed(err), true
				return
			}
			for i := range a.periods {
				if a.periods[i].ID == pid {
					a.periods[i].Jargon = out.Jargon
				}
			}
			st.draft, st.period = out.Jargon, pid
			if out.Jargon == "" {
				st.msg = "Nama jargon dikosongkan."
			} else {
				st.msg = "Tersimpan: " + api.PeriodName(out) + "."
			}
			// Pengetahuan shows the board's name; read it again.
			a.knowledge.loaded = false
		}
	})
}

// jargonDraft keeps the editor's text on the shown period's jargon until
// it is typed in.
func (a *App) jargonDraft() *jargonState {
	st := &a.untuk.jargon
	if p := a.period(); p != nil && st.period != p.ID {
		st.period, st.draft, st.msg, st.bad = p.ID, p.Jargon, "", false
	}
	return st
}

// jargonEditor is the field, the name it makes, and Simpan. later adds
// "Nanti saja" (the Untukku prompt).
func (a *App) jargonEditor(c *ui.Context, phone, later bool) {
	st := a.jargonDraft()
	p := a.period()
	if p == nil {
		return
	}
	t := c.Theme()
	blocked := st.busy || a.conn != connOnline
	ui.TextInput(c.Key("jargon-input"), &st.draft).Label("Nama jargon").Placeholder("mis. Astra Viva Viva Fortis").FillWidth().Disabled(blocked)
	preview := api.PeriodName(api.Period{Label: p.Label, Jargon: normalSpaces(st.draft)})
	muted(c, "Akan tertulis: "+preview).FontSize(12)
	if st.msg != "" {
		m := ui.Text(c, st.msg).FontSize(12)
		if st.bad {
			m.TextColor(t.Danger)
		}
	}
	ui.Row(c.Key("jargon-acts")).Wrap().Gap(8).Padding(4, 0, 0, 0).Children(func() {
		text := "Simpan"
		if st.busy {
			text = "Menyimpan…"
		}
		same := normalSpaces(st.draft) == p.Jargon
		if onbPrimary(c, "Simpan nama jargon", text, true).Disabled(blocked || same).Clicked() && !blocked && !same {
			a.saveJargon(normalSpaces(st.draft))
		}
		if later && onbSecondary(c, "Nanti saja: tanyakan lagi beberapa hari lagi", "Nanti saja", true).Clicked() {
			a.jargonLater()
		}
	})
}

// untukJargon is the prompt for BPH while the period's jargon is empty,
// framed as the Siapkan divisi card.
func (a *App) untukJargon(c *ui.Context, now time.Time, phone bool) {
	if !a.jargonPromptDue(now) {
		return
	}
	t := c.Theme()
	p := a.period()
	card := ui.Column(c.Key("jargon-prompt")).Transition(onbEnter).FillWidth().MinWidth(0).Padding(16, 20).Gap(4).Radius(12).Background(t.Surface).Border(1, t.Border).Label("Nama jargon kepengurusan")
	if phone {
		card.Padding(14, 16)
	}
	card.Children(func() {
		ui.Column(c).FillWidth().MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, "BPH "+p.Label).FontSize(11).TextColor(faint(t))
			ui.Text(c, "Nama jargon kepengurusan").FontSize(15).Bold()
		})
		muted(c, "Sudah diputuskan lewat voting di rapat besar pertama? Isi jargonnya kapan saja, mis. \"Astra Viva Viva Fortis\" untuk 2025/2026. Namanya tampil di Pengetahuan HIMASIF dan dibaca AI yang tersambung.").FontSize(12)
		ui.Column(c).FillWidth().MinWidth(0).Gap(6).Padding(8, 0, 0, 0).Children(func() {
			a.jargonEditor(c, phone, true)
		})
	})
}

// normalSpaces trims s and folds its runs of spaces, as the server does.
func normalSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
