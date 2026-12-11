package appui

import (
	"context"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// refleksiFake answers the refleksi and hari-H calls of the two pages.
type refleksiFake struct {
	*fakeAPI
	ov       api.ReflectionOverview
	submits  []api.ReflectionSubmit
	lists    []api.HariHList
	detail   api.HariHList
	checks   map[id.ID]bool
	created  []api.HariHListRequest
	addItems [][]api.HariHItemRequest
	recap    api.ReflectionRecap
}

func (f *refleksiFake) Reflections(context.Context, id.ID) (api.ReflectionOverview, error) {
	return f.ov, nil
}
func (f *refleksiFake) OpenReflectionRound(_ context.Context, _ id.ID, r api.ReflectionRoundRequest) (api.ReflectionRound, error) {
	return api.ReflectionRound{Kind: r.Kind}, nil
}
func (f *refleksiFake) UpdateReflectionRound(context.Context, id.ID, api.ReflectionRoundUpdate) (api.ReflectionRound, error) {
	return api.ReflectionRound{}, nil
}
func (f *refleksiFake) SubmitReflection(_ context.Context, rid id.ID, r api.ReflectionSubmit) (api.Reflection, error) {
	f.submits = append(f.submits, r)
	f.ov.Rounds[0].Mine = &api.Reflection{RoundID: rid, Answers: r.Answers, Editable: true}
	return *f.ov.Rounds[0].Mine, nil
}
func (f *refleksiFake) ReflectionRecap(context.Context, id.ID) (api.ReflectionRecap, error) {
	if f.recap.Total > 0 {
		return f.recap, nil
	}
	return api.ReflectionRecap{Submitted: 1, Total: 2, People: []api.ReflectionRecapEntry{{Person: api.PersonRef{DisplayName: "Belum Isi"}, Divisions: []string{"Humas"}}}}, nil
}
func (f *refleksiFake) RoundReflections(context.Context, id.ID) ([]api.Reflection, error) {
	return []api.Reflection{{ID: id.New(), Author: api.PersonRef{DisplayName: "Mira Mediatek"}, Divisions: []string{"Mediatek"},
		Answers: []api.ReflectionAnswer{{QuestionID: "q1", Text: "Beban di dokumentasi."}}}}, nil
}
func (f *refleksiFake) HariHLists(context.Context, id.ID, id.ID) ([]api.HariHList, error) {
	return f.lists, nil
}
func (f *refleksiFake) CreateHariH(_ context.Context, _, _ id.ID, r api.HariHListRequest) (api.HariHList, error) {
	f.created = append(f.created, r)
	return f.detail, nil
}
func (f *refleksiFake) HariH(context.Context, id.ID) (api.HariHList, error) { return f.detail, nil }
func (f *refleksiFake) AddHariHItems(_ context.Context, _ id.ID, items []api.HariHItemRequest) (api.HariHList, error) {
	f.addItems = append(f.addItems, items)
	return f.detail, nil
}
func (f *refleksiFake) CheckHariHItem(_ context.Context, iid id.ID, on bool) (api.HariHList, error) {
	f.checks[iid] = on
	for i := range f.detail.Items {
		if f.detail.Items[i].ID == iid && on {
			now := time.Now()
			f.detail.Items[i].CheckedAt = &now
			f.detail.Items[i].CheckedBy = &api.PersonRef{DisplayName: "Ani Wulandari"}
		}
	}
	return f.detail, nil
}
func (f *refleksiFake) DeleteHariHItem(context.Context, id.ID) (api.HariHList, error) {
	return f.detail, nil
}

func (h *harness) drain() {
	h.t.Helper()
	for range 4 {
		h.settle()
	}
}

func TestRefleksiPage(t *testing.T) {
	h := newChromeHarness(t, nil)
	rid := id.New()
	f := &refleksiFake{fakeAPI: h.api, checks: map[id.ID]bool{}, ov: api.ReflectionOverview{
		CanRead: true, CanManage: true, Notice: api.ReflectionNotice,
		Rounds: []api.ReflectionRound{{ID: rid, Kind: "awal", Title: "Refleksi awal periode 2026/2027", Open: true,
			ClosesAt: time.Now().Add(72 * time.Hour), Submitted: 1, Expected: 2,
			Questions: []api.ReflectionQuestion{{ID: "q1", Text: "Apa yang kamu rasakan dengan mankep-mu?"}}}},
	}}
	h.app.api = f
	h.click("Refleksi")
	h.drain()
	h.want("Refleksi awal periode 2026/2027")
	h.want(api.ReflectionNotice)
	h.want("Apa yang kamu rasakan dengan mankep-mu?")
	h.want("Buka putaran")
	*h.app.refleksi.answer(rid, "q1", "") = "Khawatir bentrok kuliah."
	h.tt.Frame()
	h.click("Kirim refleksi")
	h.drain()
	if len(f.submits) != 1 || f.submits[0].Answers[0].Text != "Khawatir bentrok kuliah." {
		t.Fatalf("submits %+v", f.submits)
	}
	h.want("Simpan perubahan")
	h.click("Rekap sudah/belum")
	h.drain()
	h.want("dari 2 pengurus sudah mengisi")
	h.click("Baca refleksi")
	h.drain()
	h.want("Beban di dokumentasi.")
}

func TestHariHPage(t *testing.T) {
	h := newChromeHarness(t, nil)
	div := h.api.divisions[0]
	sp := testAuthorizedSpace(h.app, div)
	h.app.access.spaces[0].Access = api.AccessMember
	_ = sp
	item := api.HariHItem{ID: id.New(), Section: api.HariHPersiapan, Text: "Kabel roll", Quantity: 2, OwnerName: "Bagas"}
	list := api.HariHList{ID: id.New(), Title: "Hari-H Makrab", Proker: "Makrab", Total: 1}
	detail := list
	detail.Items = []api.HariHItem{item, {ID: id.New(), Section: api.HariHPulang, Text: "Sapu ruangan"}}
	f := &refleksiFake{fakeAPI: h.api, checks: map[id.ID]bool{}, lists: []api.HariHList{list}, detail: detail}
	h.app.api = f
	h.click("List hari-H")
	h.drain()
	h.want("Hari-H Makrab")
	h.click("Hari-H Makrab")
	h.drain()
	// The list opens in hari-H mode (#116); closing it shows the editor.
	h.want("Hari-H Makrab · hari ini")
	h.want("milik Bagas")
	h.click("Tutup mode hari-H")
	h.drain()
	h.want("Persiapan")
	h.want("Beres-beres pulang")
	h.want("punya Bagas")
	h.click("Kabel roll ×2")
	h.drain()
	if !f.checks[item.ID] {
		t.Fatalf("check not sent: %+v", f.checks)
	}
	h.want("✓ Ani Wulandari")
}
