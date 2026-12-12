package appui

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// actionsFake answers the AI history (#125).
type actionsFake struct {
	acts    []api.AIAction
	undone  []id.ID
	confirm map[id.ID]bool
	conns   func() []api.AIConnection
}

func (f *actionsFake) AIActions(context.Context) ([]api.AIAction, error) {
	out := []api.AIAction{}
	for _, a := range f.acts {
		if a.Active {
			out = append(out, a)
		}
	}
	return out, nil
}

func (f *actionsFake) AIConnectionActions(context.Context, id.ID) ([]api.AIAction, error) {
	return append([]api.AIAction(nil), f.acts...), nil
}

func (f *actionsFake) UndoAIAction(_ context.Context, aid id.ID) (api.AIActionUndo, error) {
	for i, a := range f.acts {
		if a.ID == aid {
			if !a.CanUndo {
				return api.AIActionUndo{}, fmt.Errorf("Ping sudah terkirim dan tidak bisa ditarik dari HP penerima.")
			}
			now := time.Now()
			a.UndoneAt, a.State, a.CanUndo, a.Active, a.UndoNote = &now, "Dibatalkan", false, false, "Tugas \"Feed A\" dibatalkan; PJ-nya diberi tahu."
			f.acts[i] = a
			f.undone = append(f.undone, aid)
			return api.AIActionUndo{Action: a, Message: a.UndoNote}, nil
		}
	}
	return api.AIActionUndo{}, fmt.Errorf("tidak ditemukan")
}

func (f *actionsFake) UpdateAIConnection(_ context.Context, cid id.ID, req api.AIConnectionUpdate) (api.AIConnection, error) {
	f.confirm[cid] = *req.ConfirmInSpace
	for _, c := range f.conns() {
		if c.ID == cid {
			c.ConfirmInSpace = *req.ConfirmInSpace
			return c, nil
		}
	}
	return api.AIConnection{}, fmt.Errorf("tidak ditemukan")
}

func historyActions(now time.Time) []api.AIAction {
	return []api.AIAction{
		{ID: id.New(), Kind: "task", Via: "Muse", Summary: `Tugas "Feed A" dibuat`, People: "Galen Uji", CreatedAt: now.Add(-20 * time.Minute), ConfirmedIn: "chat", CanUndo: true, Active: true},
		{ID: id.New(), Kind: "ping", Via: "Muse", Summary: "Ping ke Galen Uji, Sari Dewi", People: "Galen Uji, Sari Dewi", CreatedAt: now.Add(-time.Hour), ConfirmedIn: "chat", State: "Terkirim · tidak bisa dibatalkan", Active: true},
		// Older than 6 hours: only in the Riwayat.
		{ID: id.New(), Kind: "review", Via: "Muse", Summary: `ACC "Poster"`, People: "Sari Dewi", CreatedAt: now.Add(-7 * time.Hour), ConfirmedIn: "chat", CanUndo: true, Active: true},
	}
}

type untukActionsFake struct {
	*myMeetingsFake
	*actionsFake
}

// #125: Untukku shows what the AI did in the last 6 hours, "Baru
// dilakukan Muse", each with Batalkan; a Ping says it cannot be taken back.
func TestUntukkuAIActions(t *testing.T) {
	h, mf, now := untukFixture(t)
	af := &actionsFake{acts: historyActions(now), confirm: map[id.ID]bool{}, conns: func() []api.AIConnection { return nil }}
	h.app.api = &untukActionsFake{myMeetingsFake: mf, actionsFake: af}
	h.app.untuk.actions = aiActionsState{}
	h.tt.Advance(500 * time.Millisecond)
	h.tt.Frame()
	h.settle()
	h.tt.Frame()
	for _, want := range []string{"Baru dilakukan Muse", `Tugas "Feed A" dibuat`, "untuk Galen Uji", "kamu bilang ya di chat", "Terkirim · tidak bisa dibatalkan", "Hilang dari Untukku setelah 6 jam"} {
		h.want(want)
	}
	h.dontWant(`ACC "Poster"`)
	h.click(`Batalkan: Tugas "Feed A" dibuat`)
	h.settle()
	h.tt.Frame()
	if len(af.undone) != 1 || af.undone[0] != af.acts[0].ID {
		t.Fatalf("undone %+v", af.undone)
	}
	h.want(`Tugas "Feed A" dibatalkan; PJ-nya diberi tahu.`)
}

type integrationsActionsFake struct {
	*aiFake
	*actionsFake
}

// #125: Pengaturan › Integrasi › Riwayat lists all a connection did, with
// Batalkan, and its switch "Selalu minta persetujuanku di Space".
func TestIntegrationsHistory(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			h, f := integrationsHarness(t, size[0], size[1])
			muse := api.AIConnection{ID: id.New(), Kind: "oauth", Name: "Muse", Agent: api.AIAgentMuse, Scopes: []string{api.ScopeTasksWrite, api.ScopePingSend}, CreatedAt: time.Now().Add(-24 * time.Hour)}
			f.conns = []api.AIConnection{muse}
			af := &actionsFake{acts: historyActions(time.Now()), confirm: map[id.ID]bool{}, conns: func() []api.AIConnection { return f.conns }}
			h.app.api = &integrationsActionsFake{aiFake: f, actionsFake: af}
			h.app.integrations.loaded = false
			h.tt.Frame()
			h.settle()
			h.want("Hubungkan AI")
			h.dontWant("Sambungkan AI-mu")
			h.click("Riwayat")
			h.settle()
			h.tt.Frame()
			for _, want := range []string{"Riwayat Muse", "Selalu minta persetujuanku di Space", `Tugas "Feed A" dibuat`, `ACC "Poster"`, "Terkirim · tidak bisa dibatalkan"} {
				h.want(want)
			}
			h.click("Selalu minta persetujuanku di Space")
			h.settle()
			h.tt.Frame()
			if !af.confirm[muse.ID] {
				t.Fatalf("switch %+v", af.confirm)
			}
			h.want("Muse kini hanya memberi tautan; kamu menekan Setuju di Space.")
			h.click(`Batalkan: ACC "Poster"`)
			h.settle()
			h.tt.Frame()
			if len(af.undone) != 1 {
				t.Fatalf("undone %+v", af.undone)
			}
			h.click("Tutup Riwayat")
			h.dontWant("Riwayat Muse")
			h.want("persetujuan di Space")
		})
	}
}
