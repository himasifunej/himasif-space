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

// The AI history (#125, the owner's decision of 12 December 2026): the
// member says yes to their AI in the chat and the action runs at once.
// What it did is shown in Untukku for 6 hours ("Baru dilakukan Muse") and
// in each connection's Riwayat (Pengaturan › Integrasi), each row with
// Batalkan. A Ping cannot be taken back from the recipients' phones. The
// Riwayat also has the connection's switch "Selalu minta persetujuanku di
// Space", for a member who wants every draft approved here.

// AIActionsAPI reads the history, undoes an action and switches a
// connection. It is apart from IntegrationsAPI so a server or a test
// double without it still works: then nothing is shown.
type AIActionsAPI interface {
	AIActions(context.Context) ([]api.AIAction, error)
	AIConnectionActions(context.Context, id.ID) ([]api.AIAction, error)
	UndoAIAction(context.Context, id.ID) (api.AIActionUndo, error)
	UpdateAIConnection(context.Context, id.ID, api.AIConnectionUpdate) (api.AIConnection, error)
}

var _ AIActionsAPI = (*client.Client)(nil)

func (a *App) aiActionsService() (AIActionsAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(AIActionsAPI)
	return s, ok
}

// aiActionsEvery is how often Untukku reads the list again, which also
// drops what is older than 6 hours.
const aiActionsEvery = time.Minute

// aiActionsState is a list of actions: Untukku's active ones, or one
// connection's Riwayat.
type aiActionsState struct {
	loading bool
	fetched time.Time
	items   []api.AIAction
	err     string
	busy    id.ID
	msg     string
	bad     bool
}

// ensureAIActions reads Untukku's list now and then.
func (a *App) ensureAIActions(now time.Time) {
	st := &a.untuk.actions
	if st.loading || a.isAdmin() || (!st.fetched.IsZero() && now.Sub(st.fetched) < aiActionsEvery) {
		return
	}
	svc, ok := a.aiActionsService()
	if !ok {
		st.fetched = now
		return
	}
	gen := a.gen
	st.loading, st.fetched = true, now
	a.async(func() func() {
		items, err := svc.AIActions(context.Background())
		return func() {
			if gen != a.gen {
				return
			}
			st := &a.untuk.actions
			st.loading = false
			if err == nil {
				st.items = items
			}
		}
	})
}

// undoAIAction is Batalkan of act, in the list st; the row then says what
// came of it, or why it was refused.
func (a *App) undoAIAction(st *aiActionsState, act api.AIAction) {
	svc, ok := a.aiActionsService()
	if !ok || st.busy != id.Nil {
		return
	}
	st.busy, st.msg = act.ID, ""
	gen := a.gen
	a.async(func() func() {
		out, err := svc.UndoAIAction(context.Background(), act.ID)
		return func() {
			if gen != a.gen {
				return
			}
			st.busy = id.Nil
			if err != nil {
				st.msg, st.bad = a.failed(err), true
				return
			}
			st.msg, st.bad = out.Message, false
			for i, x := range st.items {
				if x.ID == act.ID {
					st.items[i] = out.Action
				}
			}
			// Untukku and the Riwayat show the same action.
			a.untuk.actions.fetched = time.Time{}
			a.integrations.history.fetched = time.Time{}
			a.tasks.loaded = false
		}
	})
}

// aiActionWhen is the time of an action: the hour today, else the date.
func aiActionWhen(t, now time.Time, loc *time.Location) string {
	t, now = t.In(loc), now.In(loc)
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15.04")
	}
	return t.Format("02/01 15.04")
}

// aiActionRow is one action: what, for whom, when, and Batalkan or what
// the row says instead.
func (a *App) aiActionRow(c *ui.Context, st *aiActionsState, act api.AIAction, now time.Time, loc *time.Location, withVia bool) {
	t := c.Theme()
	w, _ := viewSize(c)
	narrow := isMobile(c) || w < 600
	meta := aiActionWhen(act.CreatedAt, now, loc)
	if act.People != "" {
		meta = "untuk " + act.People + " · " + meta
	}
	if withVia {
		meta += " · lewat " + act.Via
	}
	switch act.ConfirmedIn {
	case "chat":
		meta += " · kamu bilang ya di chat"
	case "space":
		meta += " · kamu setujui di Space"
	}
	undo := func() {
		switch {
		case act.CanUndo && act.UndoneAt == nil:
			label := "Batalkan"
			if st.busy == act.ID {
				label = "Membatalkan…"
			}
			if onbSecondary(c, "Batalkan: "+act.Summary, label, true).Clicked() && st.busy == id.Nil {
				a.undoAIAction(st, act)
			}
		case act.State != "":
			ui.Text(c, act.State).FontSize(12).TextColor(t.TextMuted).MaxLines(2)
		}
	}
	ui.Column(c.Key("act-"+act.ID.String())).FillWidth().Gap(6).Padding(10, 12).Radius(10).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				title := ui.Text(c, act.Summary).FontSize(13).FontWeight(600).MaxLines(2)
				if act.UndoneAt != nil {
					title.TextColor(t.TextMuted)
				}
				muted(c, meta).FontSize(12).MaxLines(2)
				if act.UndoNote != "" {
					muted(c, act.UndoNote).FontSize(12).MaxLines(2)
				}
			})
			if !narrow {
				ui.Row(c).Shrink(0).MaxWidth(220).Children(undo)
			}
		})
		if narrow {
			ui.Row(c).FillWidth().Justify(ui.End).Children(undo)
		}
	})
}

// untukAIActions is Untukku's "Baru dilakukan Muse", when there is any.
func (a *App) untukAIActions(c *ui.Context, now time.Time, loc *time.Location, phone bool) {
	a.ensureAIActions(now)
	st := &a.untuk.actions
	items := []api.AIAction{}
	for _, x := range st.items {
		if x.Active && now.Sub(x.CreatedAt) < 6*time.Hour {
			items = append(items, x)
		}
	}
	if len(items) == 0 && st.msg == "" {
		return
	}
	t := c.Theme()
	who := "AI-mu"
	for i, x := range items {
		if i == 0 {
			who = x.Via
		} else if x.Via != who {
			who = "AI-mu"
			break
		}
	}
	title := "Baru dilakukan " + who
	ui.Column(c.Key("untuk-ai-actions")).FillWidth().Gap(10).Padding(phoneSize(phone, 12, 16)).Radius(12).Border(1, t.Border).Background(t.SurfaceHover).Label(title).Children(func() {
		ui.Row(c.Key("head")).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, spaceIcon("spark")).Size(16, 16).TextColor(t.Accent)
			ui.Text(c, title).FontSize(14).FontWeight(600).Grow(1)
			if n := len(items); n > 0 {
				ui.Text(c, fmt.Sprint(n)).Font(FontMono).FontSize(12).FontWeight(600).TextColor(t.Accent)
			}
		})
		if st.msg != "" {
			m := ui.Text(c, st.msg).FontSize(12)
			if st.bad {
				m.TextColor(t.Danger)
			}
		}
		if len(items) > 0 {
			muted(c, "Kamu bilang ya di chat, jadi sudah dijalankan. Salah? Batalkan di sini. Hilang dari Untukku setelah 6 jam; tetap ada di Riwayat (Pengaturan › Integrasi).").FontSize(12)
		}
		for _, act := range items {
			a.aiActionRow(c, st, act, now, loc, who == "AI-mu")
		}
	})
}

// aiOpenHistory opens a connection's Riwayat.
func (a *App) aiOpenHistory(cid id.ID) {
	st := &a.integrations
	st.historyOf, st.historyOpen = cid, true
	st.history = aiActionsState{}
	a.loadAIHistory()
}

func (a *App) loadAIHistory() {
	st := &a.integrations
	svc, ok := a.aiActionsService()
	if !ok {
		st.history.err = "Riwayat belum tersedia di server ini."
		return
	}
	if st.history.loading {
		return
	}
	cid, gen := st.historyOf, a.gen
	st.history.loading, st.history.fetched = true, time.Now()
	a.async(func() func() {
		items, err := svc.AIConnectionActions(context.Background(), cid)
		return func() {
			if gen != a.gen || st.historyOf != cid {
				return
			}
			h := &a.integrations.history
			h.loading = false
			if err != nil {
				h.err = a.failed(err)
				return
			}
			h.items, h.err = items, ""
		}
	})
}

// aiSetConfirmInSpace switches "Selalu minta persetujuanku di Space".
func (a *App) aiSetConfirmInSpace(conn api.AIConnection, on bool) {
	st := &a.integrations
	svc, ok := a.aiActionsService()
	if !ok || st.switching {
		return
	}
	st.switching = true
	gen := a.gen
	a.async(func() func() {
		out, err := svc.UpdateAIConnection(context.Background(), conn.ID, api.AIConnectionUpdate{ConfirmInSpace: &on})
		return func() {
			if gen != a.gen {
				return
			}
			st := &a.integrations
			st.switching = false
			if err != nil {
				st.history.msg, st.history.bad = a.failed(err), true
				return
			}
			for i, x := range st.conns {
				if x.ID == out.ID {
					st.conns[i] = out
				}
			}
			if on {
				st.history.msg = conn.Name + " kini hanya memberi tautan; kamu menekan Setuju di Space."
			} else {
				st.history.msg = conn.Name + " kini menjalankan draf setelah kamu bilang ya di chat."
			}
			st.history.bad = false
		}
	})
}

// aiHistoryDialog is a connection's Riwayat with its switch.
func (a *App) aiHistoryDialog(c *ui.Context) {
	st := &a.integrations
	conn, ok := a.aiConnection(st.historyOf)
	if !ok {
		st.historyOpen = false
		return
	}
	t := c.Theme()
	w, h := viewSize(c)
	phone := isMobile(c) || w < 600
	now := c.Now()
	loc := homeLoc()
	hs := &st.history
	// Read when opened, and again after a Batalkan.
	if hs.fetched.IsZero() && !hs.loading && hs.err == "" {
		a.loadAIHistory()
	}
	open := true
	ui.DialogBase(c.Key("ai-history"), &open, func(backdrop, panel ui.Element) {
		dialogMotion(backdrop, panel)
		backdrop.Background(ui.RGBA(0, 0, 0, .45))
		if phone {
			backdrop.Justify(ui.End)
			panel.Width(w).MaxHeight(h-56).Radius(18, 18, 0, 0)
		} else {
			backdrop.Justify(ui.Start).Padding(min(float32(110), h/7), 0, 0, 0)
			panel.Width(min(float32(620), w-48)).MaxHeight(h - 150).Radius(16)
		}
		panel.Column().Background(t.Surface).Border(1, t.Border).Label("Riwayat " + conn.Name).Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Padding(14, 18, 12, 20).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
				aiAgentMark(c, conn.Agent, conn.Name, 28)
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, "Riwayat "+conn.Name).FontSize(14).FontWeight(600).MaxLines(1)
					ui.Text(c, "Yang dilakukan "+conn.Name+" atas namamu").FontSize(12).TextColor(t.TextMuted).MaxLines(1)
				})
				if spaceIconButton(c, "Tutup Riwayat", "close").Clicked() {
					st.historyOpen = false
				}
			})
			ui.Scroll(c.Key("ai-history-scroll")).Grow(1).MinHeight(0).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(16, 20, 18, 20).Gap(12).Children(func() {
					on := conn.ConfirmInSpace
					b := ui.ButtonBase(c.Key("confirm-in-space")).Label("Selalu minta persetujuanku di Space").Row().FillWidth().AlignItems(ui.Start).Gap(12).Padding(12).Radius(10).Border(1, t.Border)
					if b.Hovered() {
						b.Background(t.SurfaceHover)
					}
					b.FocusRing(b.FocusVisible())
					b.Disabled(st.switching || a.conn != connOnline).Children(func() {
						box := ui.Row(c).Size(20, 20).Shrink(0).Radius(5).Center().Border(1.5, t.Border)
						if on {
							box.Background(t.Accent).Border(1.5, t.Accent)
						}
						box.Children(func() {
							if on {
								ui.Icon(c, spaceIcon("check")).Size(14, 14).TextColor(t.AccentText)
							}
						})
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, "Selalu minta persetujuanku di Space").FontSize(14)
							note := "Mati: " + conn.Name + " menanyakannya di chat, lalu langsung menjalankannya setelah kamu bilang ya. Nyala: " + conn.Name + " hanya memberi tautan, dan kamu menekan Setuju di Space."
							ui.Text(c, note).FontSize(12).TextColor(t.TextMuted)
						})
					})
					if b.Clicked() {
						a.aiSetConfirmInSpace(conn, !on)
					}
					if hs.msg != "" {
						m := ui.Text(c, hs.msg).FontSize(12)
						if hs.bad {
							m.TextColor(t.Danger)
						}
					}
					switch {
					case hs.err != "":
						ui.Text(c, hs.err).FontSize(13).TextColor(t.Danger)
					case hs.loading && len(hs.items) == 0:
						muted(c, "Memuat…")
					case len(hs.items) == 0:
						muted(c, "Belum ada yang dilakukan "+conn.Name+" atas namamu. Tugas, Ping, ACC, dan setoran bukti yang ia jalankan muncul di sini.")
					default:
						muted(c, "Batalkan mengembalikan aksi selama belum diubah orang sesudahnya. Ping yang sudah terkirim tidak bisa ditarik dari HP penerima.").FontSize(12)
						for _, act := range hs.items {
							a.aiActionRow(c, hs, act, now, loc, false)
						}
					}
				})
			})
		})
	})
	if !open {
		st.historyOpen = false
	}
}
