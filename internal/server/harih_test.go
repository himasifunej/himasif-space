package server

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

func (o *reflOrg) harihPath(slug string) string {
	return o.scope(o.period.ID, slug) + "/harih"
}

func (o *reflOrg) newList(tok, slug string, req api.HariHListRequest) api.HariHList {
	o.t.Helper()
	var l api.HariHList
	if c := o.call("POST", o.harihPath(slug), tok, req, &l); c != 201 {
		o.t.Fatalf("create list = %d", c)
	}
	return l
}

var harihItems = []api.HariHItemRequest{
	{Text: "Kabel roll", Quantity: 2, OwnerName: "Bagas"},
	{Section: "persiapan", Text: "Proyektor", PICName: "Mira"},
	{Section: "pulang", Text: "Sapu ruangan"},
}

// Only the division sees and changes its hari-H lists: not another
// division, not BPH, not the admin.
func TestHariHAccess(t *testing.T) {
	o := newReflOrg(t)
	ev := api.HariHListRequest{Title: "Hari-H ITC", Proker: "ITC", Items: harihItems}
	l := o.newList(o.med, "mediatek", ev)
	if l.Total != 3 || len(l.Items) != 3 || l.Items[0].Text != "Kabel roll" || l.Items[0].Quantity != 2 || l.Items[0].OwnerName != "Bagas" || l.Items[2].Section != api.HariHPulang {
		t.Fatalf("list %+v", l)
	}
	path := "/api/harih/" + l.ID.String()
	// The list is also a division note of kind list_hari_h (#113).
	var kind, vis string
	var nid id.ID
	if err := o.st.DB().QueryRow(context.Background(), `select n.id, n.kind, n.visibility from harih_lists h join notes n on n.id=h.note_id where h.id=$1`, l.ID).Scan(&nid, &kind, &vis); err != nil {
		t.Fatal(err)
	}
	if kind != api.NoteKindListHariH || vis != api.NoteVisibilityDivision {
		t.Fatalf("list note %q %q", kind, vis)
	}
	// The list names its note, so the note shows the list (#121).
	if l.NoteID == nil || *l.NoteID != nid {
		t.Fatalf("list noteId %v, want %v", l.NoteID, nid)
	}
	for _, tok := range []string{o.hum, o.bph, o.admin, o.kader} {
		if c, _ := o.errCode("GET", path, tok, nil); c != 404 {
			t.Fatalf("outsider reads = %d", c)
		}
		if c, _ := o.errCode("POST", "/api/harih-items/"+l.Items[0].ID.String()+"/check", tok, api.HariHCheck{Checked: true}); c != 404 {
			t.Fatalf("outsider checks = %d", c)
		}
		if c, _ := o.errCode("GET", o.harihPath("mediatek"), tok, nil); c != 404 {
			t.Fatalf("outsider lists = %d", c)
		}
	}
	var got api.HariHList
	if c := o.call("GET", path, o.medKadiv, nil, &got); c != 200 || len(got.Items) != 3 {
		t.Fatalf("kadiv reads = %d", c)
	}
	// A member of another division cannot be named owner by ID.
	if c, _ := o.errCode("POST", path+"/items", o.med, api.HariHItemsRequest{Items: []api.HariHItemRequest{{Text: "Tripod", OwnerID: &o.humID}}}); c != 400 {
		t.Fatalf("outsider as owner = %d", c)
	}
	if c := o.call("POST", path+"/items", o.med, api.HariHItemsRequest{Items: []api.HariHItemRequest{{Text: "Tripod", OwnerID: &o.medID}, {Text: "Lakban", Section: "pulang"}}}, &got); c != 201 || got.Total != 5 {
		t.Fatalf("add items = %d %+v", c, got)
	}

	// Copy from the earlier event: same items, unchecked.
	if c := o.call("POST", "/api/harih-items/"+l.Items[0].ID.String()+"/check", o.med, api.HariHCheck{Checked: true}, &got); c != 200 || got.Checked != 1 {
		t.Fatalf("check = %d", c)
	}
	cp := o.newList(o.medKadiv, "mediatek", api.HariHListRequest{Title: "Hari-H ITC 2", CopyFrom: &l.ID})
	if cp.Total != 5 || cp.Checked != 0 || cp.Proker != "ITC" || cp.CopiedFrom == nil || *cp.CopiedFrom != l.ID {
		t.Fatalf("copy %+v", cp)
	}
	if c, _ := o.errCode("POST", o.harihPath("humas"), o.hum, api.HariHListRequest{Title: "x", CopyFrom: &l.ID}); c != 400 {
		t.Fatalf("copy another division's list = %d", c)
	}
	var ls api.List[api.HariHList]
	if c := o.call("GET", o.harihPath("mediatek"), o.med, nil, &ls); c != 200 || len(ls.Items) != 2 || ls.Items[0].Items != nil {
		t.Fatalf("lists = %d %+v", c, ls)
	}
}

// Two phones check at once: both succeed, the item is checked once, by one
// of them, and the count is right.
func TestHariHConcurrentChecks(t *testing.T) {
	o := newReflOrg(t)
	many := []api.HariHItemRequest{}
	for i := range 20 {
		many = append(many, api.HariHItemRequest{Text: "Barang " + string(rune('A'+i))})
	}
	l := o.newList(o.med, "mediatek", api.HariHListRequest{Title: "Hari-H Makrab", Items: many})
	var wg sync.WaitGroup
	codes := make(chan int, 64)
	for _, tok := range []string{o.med, o.medKadiv} {
		wg.Add(1)
		go func(tok string) {
			defer wg.Done()
			// The same first item, and every item, from both sessions.
			for _, it := range l.Items {
				codes <- o.call("POST", "/api/harih-items/"+it.ID.String()+"/check", tok, api.HariHCheck{Checked: true}, nil)
			}
		}(tok)
	}
	wg.Wait()
	close(codes)
	for c := range codes {
		if c != 200 {
			t.Fatalf("concurrent check = %d", c)
		}
	}
	var got api.HariHList
	o.call("GET", "/api/harih/"+l.ID.String(), o.med, nil, &got)
	if got.Checked != 20 {
		t.Fatalf("checked %d of 20", got.Checked)
	}
	for _, it := range got.Items {
		if it.CheckedBy == nil || it.CheckedAt == nil {
			t.Fatalf("item without checker %+v", it)
		}
	}
	// One audit per item: the second check of the same item changed nothing.
	if n := o.audits("harih.item.check"); n != 20 {
		t.Fatalf("%d check audits", n)
	}
	// Unchecking from the other phone.
	got = api.HariHList{}
	if c := o.call("POST", "/api/harih-items/"+l.Items[0].ID.String()+"/check", o.medKadiv, api.HariHCheck{Checked: false}, &got); c != 200 || got.Checked != 19 || got.Items[0].CheckedBy != nil {
		t.Fatalf("uncheck = %d %+v", c, got.Items[0])
	}
}

// A check queued offline is applied once, even when sent twice.
func TestHariHOfflineCheck(t *testing.T) {
	o := newReflOrg(t)
	l := o.newList(o.med, "mediatek", api.HariHListRequest{Title: "Hari-H", Items: harihItems})
	m := api.OfflineMutation{ID: id.New(), Kind: "harih.check", TargetID: l.Items[1].ID, Action: "check"}
	for range 2 {
		var res api.OfflineResult
		if c := o.call("POST", "/api/sync", o.med, m, &res); c != 200 || res.MutationID != m.ID {
			t.Fatalf("sync = %d %+v", c, res)
		}
	}
	var got api.HariHList
	o.call("GET", "/api/harih/"+l.ID.String(), o.med, nil, &got)
	if got.Checked != 1 || got.Items[1].CheckedAt == nil {
		t.Fatalf("offline check %+v", got)
	}
	if c, _ := o.errCode("POST", "/api/sync", o.hum, api.OfflineMutation{ID: id.New(), Kind: "harih.check", TargetID: l.Items[0].ID, Action: "check"}); c != 404 {
		t.Fatalf("outsider offline check = %d", c)
	}
	if c, _ := o.errCode("POST", "/api/sync", o.med, api.OfflineMutation{ID: id.New(), Kind: "harih.check", TargetID: l.Items[0].ID, Action: "hapus"}); c != 400 {
		t.Fatalf("unknown action = %d", c)
	}
}

// MCP: an AI makes a list, adds many items at once, checks one by name,
// and sees what is left.
func TestHariHMCPTools(t *testing.T) {
	o := newReflOrg(t)
	o.setNow(reflNow.Add(time.Minute))
	tok := o.aiToken(o.med, "Muse", api.ScopeNotesRead, api.ScopeNotesWrite).Token
	var made struct {
		List map[string]any `json:"list"`
	}
	res := o.tool(tok, "buat_list_hari_h", map[string]any{"judul": "Hari-H Workshop", "proker": "Workshop", "tanggal": "2026-11-20",
		"item": []map[string]any{{"teks": "Kabel roll", "jumlah": 2, "milik": "Bagas"}}}, &made)
	if res.IsError || made.List["divisi"] != "Mediatek" || !strings.Contains(res.Content[0].Text, "punya Bagas") {
		t.Fatalf("buat_list_hari_h %+v %+v", res, made)
	}
	res = o.tool(tok, "tambah_item_list", map[string]any{"list": "Workshop", "item": []map[string]any{
		{"teks": "Proyektor", "pic": "Mira"}, {"teks": "Spidol", "jumlah": 5}, {"bagian": "pulang", "teks": "Kembalikan kunci"}}}, nil)
	if res.IsError || !strings.Contains(res.Content[0].Text, "3 item ditambahkan") {
		t.Fatalf("tambah_item_list %+v", res)
	}
	if res := o.tool(tok, "centang_item", map[string]any{"list": "Hari-H Workshop", "teks": "proyektor"}, nil); res.IsError || !strings.Contains(res.Content[0].Text, "1 dari 4") {
		t.Fatalf("centang_item %+v", res)
	}
	var seen struct {
		List struct {
			Item []map[string]any `json:"item"`
		} `json:"list"`
	}
	res = o.tool(tok, "lihat_list", map[string]any{"list": "Workshop"}, &seen)
	if res.IsError || len(seen.List.Item) != 3 || strings.Contains(res.Content[0].Text, "Proyektor") || !strings.Contains(res.Content[0].Text, "Beres-beres pulang") {
		t.Fatalf("lihat_list %+v %+v", res, seen)
	}
	// Another division's AI does not see the list.
	htok := o.aiToken(o.hum, "Muse", api.ScopeNotesRead, api.ScopeNotesWrite).Token
	if res := o.tool(htok, "lihat_list", map[string]any{"list": "Workshop"}, nil); !res.IsError {
		t.Fatal("humas AI sees mediatek list")
	}
	var audits int
	o.st.DB().QueryRow(context.Background(), `select count(*) from audit_events where action like 'harih.%' and source='ai'`).Scan(&audits)
	if audits != 3 {
		t.Fatalf("%d AI audits", audits)
	}
}
