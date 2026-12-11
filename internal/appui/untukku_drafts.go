package appui

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
)

// AI drafts in Untukku (Space 1.1, note §12.1): what the member's AI
// prepared that touches other people (tasks, a Ping, an ACC or revision,
// evidence) waits here as "Menunggu konfirmasimu" until the member presses
// Setuju or Tolak, as on the confirmation page the AI sent them. The
// server carries it out as the member, checking their rights again.

// AIDraftsAPI lists and settles the account's AI drafts.
type AIDraftsAPI interface {
	AIDrafts(context.Context) ([]api.AIDraft, error)
	DecideAIDraft(context.Context, id.ID, string) (api.AIDraftOutcome, error)
}

const aiDraftsEvery = time.Minute

// aiDraftsState is Untukku's list of drafts.
type aiDraftsState struct {
	loading bool
	fetched time.Time
	items   []api.AIDraft
	busy    id.ID
	msg     string
	bad     bool
}

func (a *App) aiDraftsService() (AIDraftsAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(AIDraftsAPI)
	return s, ok
}

// ensureAIDrafts reads the drafts now and then. A server without drafts
// (before 1.1) answers an error, which only means none are shown.
func (a *App) ensureAIDrafts(now time.Time) {
	st := &a.untuk.drafts
	if st.loading || a.isAdmin() || (!st.fetched.IsZero() && now.Sub(st.fetched) < aiDraftsEvery) {
		return
	}
	svc, ok := a.aiDraftsService()
	if !ok {
		st.fetched = now
		return
	}
	gen := a.gen
	st.loading, st.fetched = true, now
	a.async(func() func() {
		items, err := svc.AIDrafts(context.Background())
		return func() {
			if gen != a.gen {
				return
			}
			st := &a.untuk.drafts
			st.loading = false
			if err == nil {
				st.items = items
			}
		}
	})
}

func (a *App) decideAIDraft(d api.AIDraft, action string) {
	st := &a.untuk.drafts
	svc, ok := a.aiDraftsService()
	if !ok || st.busy != id.Nil {
		return
	}
	st.busy, st.msg = d.ID, ""
	gen := a.gen
	a.async(func() func() {
		out, err := svc.DecideAIDraft(context.Background(), d.ID, action)
		return func() {
			if gen != a.gen {
				return
			}
			st := &a.untuk.drafts
			st.busy, st.fetched = id.Nil, time.Time{}
			if err != nil {
				st.msg, st.bad = a.failed(err), true
				return
			}
			st.bad = out.Failed > 0
			switch {
			case action == "tolak":
				st.msg = "Draf ditolak: " + d.Summary + ". Tidak ada yang berubah."
			case out.Failed > 0:
				st.msg = fmt.Sprintf("%s: %d berhasil, %d gagal.", d.Summary, out.Done, out.Failed)
			default:
				st.msg = "Disetujui: " + d.Summary + "."
			}
			for i, x := range st.items {
				if x.ID == d.ID {
					st.items = append(st.items[:i:i], st.items[i+1:]...)
					break
				}
			}
			// The tasks and pings made change Untukku too.
			a.tasks.loaded = false
		}
	})
}

// untukDrafts is the "Menunggu konfirmasimu" card, when there is any.
func (a *App) untukDrafts(c *ui.Context, now time.Time, loc *time.Location, phone bool) {
	a.ensureAIDrafts(now)
	st := &a.untuk.drafts
	if len(st.items) == 0 && st.msg == "" {
		return
	}
	t := c.Theme()
	ui.Column(c.Key("untuk-drafts")).FillWidth().Gap(10).Padding(phoneSize(phone, 12, 16)).Radius(12).Border(1, spaceMix(t.Accent, t.Surface, .6)).Background(spaceMix(t.Accent, t.Surface, .93)).Label("Menunggu konfirmasimu").Children(func() {
		ui.Row(c.Key("head")).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Menunggu konfirmasimu").FontSize(14).FontWeight(600).Grow(1)
			if n := len(st.items); n > 0 {
				ui.Text(c, fmt.Sprint(n)).Font(FontMono).FontSize(12).FontWeight(600).TextColor(t.Accent)
			}
		})
		if st.msg != "" {
			m := ui.Text(c, st.msg).FontSize(12)
			if st.bad {
				m.TextColor(t.Danger)
			}
		}
		if len(st.items) > 0 {
			muted(c, "Disiapkan AI-mu. Tidak ada yang terjadi sebelum kamu menekan Setuju; periksa dulu isinya.").FontSize(12)
		}
		for _, d := range st.items {
			d := d
			ui.Column(c.Key("draft-"+d.ID.String())).FillWidth().Gap(4).Padding(10, 12).Radius(10).Background(t.Surface).Border(1, t.Border).Children(func() {
				ui.Text(c, d.Summary).FontSize(13).FontWeight(600)
				muted(c, "Disiapkan "+d.Via+" · berlaku sampai "+d.ExpiresAt.In(loc).Format("02/01 15.04"))
				shown := 0
				for i, l := range d.Lines {
					if shown == 4 {
						muted(c, fmt.Sprintf("+%d baris lainnya", len(d.Lines)-i))
						break
					}
					shown++
					line := ui.Text(c, l.Text).FontSize(12).MaxLines(2)
					if l.Invalid != "" {
						line.TextColor(t.Danger)
						ui.Text(c, "Dilewati: "+l.Invalid).FontSize(11).TextColor(t.Danger).MaxLines(2)
					} else if l.Detail != "" {
						muted(c, l.Detail).FontSize(11).MaxLines(1)
					}
				}
				ui.Row(c.Key("acts")).Gap(8).Padding(4, 0, 0, 0).Children(func() {
					busy := st.busy == d.ID
					yes := "Setuju"
					if busy {
						yes = "Menjalankan…"
					}
					if onbPrimary(c, "Setuju: "+d.Summary, yes, true).Clicked() && !busy {
						a.decideAIDraft(d, "setuju")
					}
					if onbSecondary(c, "Tolak: "+d.Summary, "Tolak", true).Clicked() && !busy {
						a.decideAIDraft(d, "tolak")
					}
				})
			})
		}
	})
}
