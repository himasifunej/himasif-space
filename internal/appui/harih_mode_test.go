package appui

import (
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

func TestHariHOrderMineFirst(t *testing.T) {
	me := id.New()
	other := id.New()
	items := []api.HariHItem{
		{ID: id.New(), Section: api.HariHPersiapan, Text: "Kamera", Position: 1, PIC: &api.PersonRef{ID: other, DisplayName: "Laras"}},
		{ID: id.New(), Section: api.HariHPersiapan, Text: "Tripod", Position: 2, PICName: "Nadia Putri"},
		{ID: id.New(), Section: api.HariHPulang, Text: "Sapu", Position: 3, PIC: &api.PersonRef{ID: me}},
		{ID: id.New(), Section: api.HariHPersiapan, Text: "Baterai", Position: 4, Owner: &api.PersonRef{ID: me}},
		{ID: id.New(), Section: api.HariHPersiapan, Text: "Banner", Position: 0},
	}
	text := func(list []api.HariHItem) []string {
		out := []string{}
		for _, it := range list {
			out = append(out, it.Text)
		}
		return out
	}
	eq := func(got []api.HariHItem, want ...string) {
		t.Helper()
		g := text(got)
		if len(g) != len(want) {
			t.Fatalf("got %v, want %v", g, want)
		}
		for i := range want {
			if g[i] != want[i] {
				t.Fatalf("got %v, want %v", g, want)
			}
		}
	}
	eq(harihOrder(items, api.HariHPersiapan, me, "nadia putri", true, false), "Tripod", "Baterai", "Banner", "Kamera")
	eq(harihOrder(items, api.HariHPersiapan, me, "nadia putri", false, false), "Banner", "Kamera", "Tripod", "Baterai")
	eq(harihOrder(items, api.HariHPersiapan, me, "nadia putri", true, true), "Tripod", "Baterai")
	eq(harihOrder(items, api.HariHPulang, me, "", true, false), "Sapu")
	if harihMine(items[4], id.Nil, "") {
		t.Fatal("an item without people is nobody's")
	}
}

func TestHariHCountsCheckersCopyQuick(t *testing.T) {
	a, b := api.PersonRef{ID: id.New(), DisplayName: "Bima"}, api.PersonRef{ID: id.New(), DisplayName: "Aruna"}
	t1 := time.Date(2026, 12, 12, 0, 12, 0, 0, time.UTC)
	t2 := t1.Add(8 * time.Minute)
	owner := api.PersonRef{ID: id.New(), DisplayName: "Laras"}
	items := []api.HariHItem{
		{Section: api.HariHPersiapan, Text: "Tripod", Quantity: 2, CheckedAt: &t2, CheckedBy: &a, Owner: &owner},
		{Section: api.HariHPersiapan, Text: "Kabel", PICName: "Bima", CheckedAt: &t1, CheckedBy: &b},
		{Section: api.HariHPersiapan, Text: "Proyektor", CheckedAt: &t2, CheckedBy: &b},
		{Section: api.HariHPulang, Text: "Sapu"},
	}
	if d, n := harihCount(items, api.HariHPersiapan); d != 3 || n != 3 {
		t.Fatalf("persiapan %d/%d", d, n)
	}
	if d, n := harihCount(items, api.HariHPulang); d != 0 || n != 1 {
		t.Fatalf("pulang %d/%d", d, n)
	}
	who := harihCheckers(items)
	if len(who) != 2 || who[0].DisplayName != "Aruna" || who[1].DisplayName != "Bima" {
		t.Fatalf("checkers %+v", who)
	}
	reqs := harihCopyItems(items)
	if len(reqs) != 4 || reqs[0].OwnerID == nil || *reqs[0].OwnerID != owner.ID || reqs[0].Quantity != 2 || reqs[1].PICName != "Bima" || reqs[3].Section != api.HariHPulang {
		t.Fatalf("copy %+v", reqs)
	}
	for in, want := range map[string]struct {
		text string
		n    int
	}{"Kabel roll x2": {"Kabel roll", 2}, "Baterai AA ×8": {"Baterai AA", 8}, "Proyektor": {"Proyektor", 0}, "Box 3x3": {"Box 3x3", 0}} {
		if s, n := harihParseQuick(in); s != want.text || n != want.n {
			t.Fatalf("%q: %q %d", in, s, n)
		}
	}
	lists := []api.HariHList{{Title: "A", Proker: "ITC (contoh)"}, {Title: "B", Proker: "itc (contoh) "}, {Title: "C", Proker: "Gathering"}, {Title: "D", Proker: "ITC (contoh)", Archived: true}}
	if got := prokerHariHLists(lists, "ITC (contoh)"); len(got) != 2 {
		t.Fatalf("proker lists %+v", got)
	}
}

func TestHariHModeFullScreen(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		h := newChromeHarness(t, nil)
		h.tt.SetSize(size[0], size[1])
		div := h.api.divisions[0]
		testAuthorizedSpace(h.app, div)
		h.app.access.spaces[0].Access = api.AccessMember
		mine := api.HariHItem{ID: id.New(), Section: api.HariHPersiapan, Text: "Baterai AA cadangan", Quantity: 8, Position: 2, PIC: &api.PersonRef{ID: h.app.user.ID, DisplayName: h.app.user.DisplayName}}
		other := api.HariHItem{ID: id.New(), Section: api.HariHPersiapan, Text: "Kabel HDMI", Position: 1, PICName: "Bima"}
		list := api.HariHList{ID: id.New(), Title: "Gathering (contoh)", Proker: "Gathering (contoh)", Total: 3}
		old := api.HariHList{ID: id.New(), Title: "Makrab lama", Total: 1}
		detail := list
		detail.Items = []api.HariHItem{other, mine, {ID: id.New(), Section: api.HariHPulang, Text: "Sapu ruangan"}}
		f := &refleksiFake{fakeAPI: h.api, checks: map[id.ID]bool{}, lists: []api.HariHList{list, old}, detail: detail}
		h.app.api = f
		h.app.openHariHMode(div.ID, list)
		h.drain()
		h.want("Gathering (contoh) · hari ini")
		h.want("Mode hari-H · Hanya Divisi " + div.Name)
		h.want("Punyamu dulu")
		h.want("Salin list dari acara sebelumnya")
		if h.tt.HasText("Untukku") {
			t.Fatalf("%v: the shell is still drawn under hari-H mode", size)
		}
		// Punyamu dulu: the member's item comes before the list's first.
		texts := h.tt.Texts()
		at := func(s string) int {
			for i, x := range texts {
				if x == s {
					return i
				}
			}
			return -1
		}
		if at("Baterai AA cadangan") < 0 || at("Baterai AA cadangan") > at("Kabel HDMI") {
			t.Fatalf("%v: own item not first: %v", size, texts)
		}
		h.click("Baterai AA cadangan")
		h.drain()
		if !f.checks[mine.ID] {
			t.Fatalf("%v: check not sent", size)
		}
		h.click("Beres-beres pulang")
		h.want("Sapu ruangan")
		h.click("Tutup mode hari-H")
		if h.app.harihMode.on {
			t.Fatalf("%v: mode still on", size)
		}
	}
}
