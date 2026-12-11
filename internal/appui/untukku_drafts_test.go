package appui

import (
	"context"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

type draftsFake struct {
	*myMeetingsFake
	drafts  []api.AIDraft
	decided map[id.ID]string
}

func (f *draftsFake) AIDrafts(context.Context) ([]api.AIDraft, error) { return f.drafts, nil }

func (f *draftsFake) DecideAIDraft(_ context.Context, did id.ID, action string) (api.AIDraftOutcome, error) {
	f.decided[did] = action
	for i, d := range f.drafts {
		if d.ID == did {
			f.drafts = append(f.drafts[:i:i], f.drafts[i+1:]...)
			return api.AIDraftOutcome{Draft: d, Done: 1}, nil
		}
	}
	return api.AIDraftOutcome{}, nil
}

// Note §12.1: drafts an AI prepared wait in Untukku as "Menunggu
// konfirmasimu", with their preview (skipped rows marked), and are settled
// there with Setuju or Tolak.
func TestUntukkuAIDrafts(t *testing.T) {
	h, mf, now := untukFixture(t)
	tasks := api.AIDraft{ID: id.New(), Kind: "tasks", Via: "Muse", Summary: "2 tugas baru (1 baris dilewati)", ExpiresAt: now.Add(20 * time.Hour), Status: "pending",
		Lines: []api.AIDraftLine{{Text: "1. Desain feed", Detail: "PJ Galen Uji"}, {Text: "2. Poster", Invalid: "PIC \"Sari\" ambigu"}, {Text: "3. Caption", Detail: "PJ Sari Dewi"}}}
	ping := api.AIDraft{ID: id.New(), Kind: "ping", Via: "Muse", Summary: "Ping ke Galen Uji", ExpiresAt: now.Add(3 * time.Hour), Status: "pending", Lines: []api.AIDraftLine{{Text: "Galen Uji"}}}
	f := &draftsFake{myMeetingsFake: mf, drafts: []api.AIDraft{tasks, ping}, decided: map[id.ID]string{}}
	h.app.api = f
	h.app.untuk.drafts = aiDraftsState{}
	h.tt.Advance(500 * time.Millisecond)
	h.tt.Frame()
	h.settle()
	h.tt.Frame()
	for _, want := range []string{"Menunggu konfirmasimu", "2 tugas baru (1 baris dilewati)", "Disiapkan Muse", "1. Desain feed", "Dilewati: PIC \"Sari\" ambigu", "Ping ke Galen Uji"} {
		h.want(want)
	}
	h.click("Setuju: 2 tugas baru (1 baris dilewati)")
	h.settle()
	h.tt.Frame()
	if f.decided[tasks.ID] != "setuju" {
		t.Fatalf("decided %+v", f.decided)
	}
	h.want("Disetujui: 2 tugas baru (1 baris dilewati).")
	h.click("Tolak: Ping ke Galen Uji")
	h.settle()
	h.tt.Frame()
	if f.decided[ping.ID] != "tolak" {
		t.Fatalf("decided %+v", f.decided)
	}
	h.dontWant("1. Desain feed")
}
