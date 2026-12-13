package appui

import (
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

func TestRefleksiByDivision(t *testing.T) {
	now := time.Now()
	p := func(name string, done bool, divs ...string) api.ReflectionRecapEntry {
		e := api.ReflectionRecapEntry{Person: api.PersonRef{ID: id.New(), DisplayName: name}, Divisions: divs}
		if done {
			e.SubmittedAt = &now
		}
		return e
	}
	rc := api.ReflectionRecap{Submitted: 3, Total: 5, People: []api.ReflectionRecapEntry{
		p("Andi", false, "Humas"), p("Tari", true, "Humas"), p("Sinta", true, "Mediatek"), p("Raka", true, "Mediatek", "Humas"), p("Lia", false),
	}}
	g := refleksiByDivision(rc)
	if len(g) != 3 {
		t.Fatalf("groups %+v", g)
	}
	// Divisions with someone missing first, then by name; Mediatek complete last.
	if g[0].Name != "Humas" || g[0].Submitted != 2 || g[0].All != 3 || len(g[0].Pending) != 1 {
		t.Fatalf("humas %+v", g[0])
	}
	if g[1].Name != "Tanpa divisi" || g[2].Name != "Mediatek" || g[2].Submitted != 2 || g[2].All != 2 {
		t.Fatalf("order %+v", g)
	}
}

func TestRefleksiStepperAndRecap(t *testing.T) {
	h := newChromeHarness(t, nil)
	rid := id.New()
	now := time.Now()
	f := &refleksiFake{fakeAPI: h.api, checks: map[id.ID]bool{}, ov: api.ReflectionOverview{
		CanRead: true, Notice: api.ReflectionNotice,
		Rounds: []api.ReflectionRound{{ID: rid, Kind: "awal", Title: "Refleksi awal periode", Open: true, ClosesAt: now.Add(72 * time.Hour),
			Questions: []api.ReflectionQuestion{{ID: "q1", Text: "Apa yang kamu rasakan?"}, {ID: "q2", Text: "Dukungan apa yang kamu butuhkan?"}}}},
	}}
	f.recap = api.ReflectionRecap{Submitted: 1, Total: 2, People: []api.ReflectionRecapEntry{
		{Person: api.PersonRef{ID: id.New(), DisplayName: "Tari (contoh)"}, Divisions: []string{"Humas"}, SubmittedAt: &now},
		{Person: api.PersonRef{ID: id.New(), DisplayName: "Andi (contoh)"}, Divisions: []string{"Humas"}},
	}}
	h.app.api = f
	h.click("Refleksi")
	h.drain()
	h.want("Yang membaca jawabanmu")
	h.want("Divisi Kaderisasi")
	h.want("Kadiv divisimu")
	h.want("Pertanyaan 1 dari 2")
	h.want("Apa yang kamu rasakan?")
	if h.tt.HasText("Dukungan apa yang kamu butuhkan?") || h.tt.HasText("Kirim refleksi") {
		t.Fatal("the form shows one question at a time")
	}
	h.click("Berikutnya")
	h.want("Pertanyaan 2 dari 2")
	h.want("Kirim refleksi")
	h.click("Kembali")
	h.want("Pertanyaan 1 dari 2")
	h.click("Rekap sudah/belum")
	h.drain()
	h.want("dari 2 pengurus sudah mengisi")
	h.want("1 belum")
	h.click("Humas")
	h.want("Humas · 1 dari 2")
	h.want("SUDAH")
	h.want("Andi (contoh)")
}
