package server

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/store"
)

var briefVersion = regexp.MustCompile(`Versi brief: (b-[0-9a-f]{8})`)

// #131: every connection gets a brief, with no setup: a summary in the
// instructions of initialize and server/discover, the whole text in
// himasif://brief and baca_brief. It follows the member's role, the tools
// the connection can call, and the "Selalu minta persetujuanku di Space"
// switch, and its version changes with it.
func TestAIBrief(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "br-kadiv@himasif.test")
	mTok, _ := o.join(kTok, o.period.ID, "mediatek", "br-anggota@himasif.test", "Anggota Uji")
	bTok, bAcc := o.join(o.admin, o.period.ID, "bph", "br-bph@himasif.test", "Bendahara Uji")
	if c := o.call("POST", "/api/periods/"+o.period.ID.String()+"/monitors", o.admin, api.MonitorGrantRequest{UserID: bAcc.User.ID}, nil); c != 201 && c != 200 {
		t.Fatalf("grant monitor = %d", c)
	}
	base := []string{api.ScopeRemindersRead, api.ScopeRemindersWrite, api.ScopeTasksRead, api.ScopeKnowledgeRead}
	kMade := o.aiToken(kTok, "Muse", append(append([]string{}, base...), kadivScopes...)...)
	kAI := kMade.Token
	mAI := o.aiToken(mTok, "ChatGPT", append(append([]string{}, base...), api.ScopeTasksEvidence)...).Token
	bAI := o.aiToken(bTok, "Muse", append(append([]string{}, base...), api.ScopeMonitorRead, api.ScopePingSend)...).Token

	read := func(tok string) string {
		t.Helper()
		r, e := o.rpc(tok, "2025-06-18", "resources/read", map[string]any{"uri": resBrief})
		if e != nil {
			t.Fatalf("read brief %+v", e)
		}
		cs, _ := r["contents"].([]any)
		c0, _ := cs[0].(map[string]any)
		s, _ := c0["text"].(string)
		return s
	}
	initialize := func(tok string) string {
		t.Helper()
		ini, e := o.rpc(tok, "2025-06-18", "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "uji", "version": "1"}})
		if e != nil {
			t.Fatalf("initialize %+v", e)
		}
		s, _ := ini["instructions"].(string)
		return s
	}
	has := func(who, text string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(text, w) {
				t.Errorf("%s lacks %q:\n%s", who, w, text)
			}
		}
	}
	hasNot := func(who, text string, bad ...string) {
		t.Helper()
		for _, w := range bad {
			if strings.Contains(text, w) {
				t.Errorf("%s has %q:\n%s", who, w, text)
			}
		}
	}

	// Listed for every connection, the thinnest included.
	thin := o.aiToken(mTok, "Claude", api.ScopeRemindersRead).Token
	for _, tok := range []string{kAI, thin} {
		res, _ := o.rpc(tok, "2025-06-18", "resources/list", nil)
		if got := ctxNames(res["resources"], "uri"); len(got) == 0 || got[0] != resBrief {
			t.Fatalf("resources %v", got)
		}
	}
	has("thin brief", read(thin), "Pengingat pribadi yang terlambat", "Belum bisa dicek", "tasks:read")

	// Kadiv: the feature map, what to watch, rhythm, approval in the chat.
	kb := read(kAI)
	if os.Getenv("SPACE_PRINT_BRIEF") != "" {
		t.Logf("instructions (kadiv):\n%s\n\nbrief (kadiv):\n%s", initialize(kAI), kb)
	}
	has("kadiv brief", kb, "Mediatek, Kadiv", "pengelola divisi", "`siapkan_tugas`", "`rekap_setoran`", "`jalankan_draf`", "`baca_brief`",
		"Anggota di Space-nya yang belum setor", "Bukti yang menunggu tinjauannya", "Senin pagi: rekap_setoran",
		"jalankan_draf(draft_id)", "Ia tidak perlu membuka Space", "Usulkan setelan proaktif", "Bahasa Indonesia", "Versi brief: b-")
	hasNot("kadiv brief", kb, "ringkasan_divisi", "Selalu minta persetujuanku di Space\" untuk koneksi ini")
	// Every tool the connection may use appears in the map, so a new
	// feature's tool is there without editing the brief.
	c := &aiCaller{conn: o.aiConn(kMade.Connection.ID)}
	for _, tl := range mcpTools(c) {
		if !strings.Contains(kb, "`"+tl.Name+"`") && tl.Name != "ringkasan_divisi" {
			t.Errorf("brief misses tool %s", tl.Name)
		}
	}
	ki := initialize(kAI)
	v1 := briefVersion.FindStringSubmatch(kb)[1]
	has("kadiv instructions", ki, "himasif://brief", "versi "+v1, "anggota belum setor", "Persetujuan: di chat ini", "Mediatek Kadiv 2025/2026", "Medhum BUKAN divisi")
	if disc, _ := o.rpc(kAI, "2026-07-28", "server/discover", map[string]any{"_meta": map[string]any{}}); disc["instructions"] != ki {
		t.Fatalf("discover instructions differ:\n%v", disc["instructions"])
	}
	var tb struct {
		Versi string `json:"versi"`
		Teks  string `json:"teks"`
	}
	if tr := o.tool(kAI, "baca_brief", map[string]any{}, &tb); tr.IsError || tb.Versi != v1 || tb.Teks != kb {
		t.Fatalf("baca_brief = %+v %s", tr, tb.Versi)
	}
	var rest aiBrief
	if code := o.call("GET", "/api/ai/v1/brief", kAI, nil, &rest); code != 200 || rest.Versi != v1 {
		t.Fatalf("REST brief = %d %+v", code, rest)
	}

	// A draft in chat mode carries draft_id and no link in its text.
	var dr chatDraft
	o.join(kTok, o.period.ID, "mediatek", "br-galen@himasif.test", "Galen Uji")
	tr := o.tool(kAI, "siapkan_tugas", map[string]any{"judul": "Feed", "hasil": "1 feed", "pic": "Galen", "tenggat": "2026-11-10"}, &dr)
	if tr.IsError || dr.Draf.Konfirmasi != "chat" || !strings.Contains(tr.Content[0].Text, "jalankan_draf") || strings.Contains(tr.Content[0].Text, "Cadangan") || !strings.Contains(tr.Content[0].Text, "tidak perlu membuka Space") {
		t.Fatalf("chat draft text = %+v", tr)
	}

	// The switch on: the brief, the instructions, and the tools say Space.
	on := true
	if code := o.call("PATCH", "/api/me/ai-connections/"+kMade.Connection.ID.String(), kTok, api.AIConnectionUpdate{ConfirmInSpace: &on}, nil); code != 200 {
		t.Fatalf("switch = %d", code)
	}
	ks := read(kAI)
	has("kadiv brief, switch on", ks, "Selalu minta persetujuanku di Space\" untuk koneksi ini", "tautanKonfirmasi", "Jangan panggil jalankan_draf")
	hasNot("kadiv brief, switch on", ks, "Ia tidak perlu membuka Space", "`jalankan_draf`")
	if v2 := briefVersion.FindStringSubmatch(ks)[1]; v2 == v1 {
		t.Fatal("brief version did not change with the switch")
	}
	has("kadiv instructions, switch on", initialize(kAI), "ia memilih menyetujui di Space")
	_, res, _ := o.mcpCall(kAI, nil, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	list, _ := res.Result.(map[string]any)
	for _, it := range list["tools"].([]any) {
		m := it.(map[string]any)
		if m["name"] == "jalankan_draf" {
			t.Fatal("jalankan_draf listed with the switch on")
		}
		if m["name"] == "siapkan_tugas" && !strings.Contains(m["description"].(string), "Selalu minta persetujuanku di Space") {
			t.Fatalf("siapkan_tugas description: %v", m["description"])
		}
	}

	// Anggota: own tasks and evidence; no kadiv checks, none of the
	// kadiv tools.
	mb := read(mAI)
	has("anggota brief", mb, "Mediatek, Anggota", "sebagai anggota", "`daftar_tugasku`", "`siapkan_setor_bukti`", "Tugasnya yang tenggatnya 2 hari lagi")
	hasNot("anggota brief", mb, "Anggota di Space-nya yang belum setor", "siapkan_tugas`", "Senin pagi", "pengelola divisi")

	// BPH monitor: the division summary, Senin, Ping only to kadiv.
	bb := read(bAI)
	has("bph brief", bb, "BPH pemantau", "`ringkasan_divisi`", "Per divisi yang ia pantau", "Senin pagi: ringkasan_divisi", "hanya boleh mengirim Ping ke kadiv")
	has("bph instructions", initialize(bAI), "ringkasan divisi")
}

// #121: the settings tools have a group of their own in the brief (never
// "Lainnya"), the scope-group map keeps them under that heading, and the
// approval part names their drafts in both approval modes.
func TestAIBriefSettingsGroup(t *testing.T) {
	scopes := []string{
		api.ScopeNotificationSettingsRead, api.ScopeNotificationSettingsWrite,
		api.ScopeWATemplatesRead, api.ScopeWATemplatesWrite,
		api.ScopeBirthdaySettingsRead, api.ScopeBirthdaySettingsWrite,
	}
	for _, sc := range scopes {
		if aiBriefScopeGroups[sc] != aiBriefSettingsGroup {
			t.Errorf("scope group for %s = %q, want %q", sc, aiBriefScopeGroups[sc], aiBriefSettingsGroup)
		}
	}
	c := &aiCaller{conn: store.AIConnection{Name: "Muse", Scopes: scopes}}
	br := buildAIBrief("Uji", aiProfile{fit: map[string]bool{}}, c)
	group := "- " + aiBriefSettingsGroup + " (draf): `baca_pengaturan_notifikasi`, `siapkan_pengaturan_notifikasi`, `baca_template_wa`, `siapkan_template_wa`, `baca_pengaturan_ulang_tahun`, `siapkan_pengaturan_ulang_tahun`"
	if !strings.Contains(br.Teks, group) {
		t.Errorf("brief lacks the settings group %q:\n%s", group, br.Teks)
	}
	if strings.Contains(br.Teks, "- Lainnya") {
		t.Errorf("a settings tool fell into Lainnya:\n%s", br.Teks)
	}
	chat := "- Alat siapkan_* " + aiApprovalDrafts + " hanya membuat draf dan menjawab dengan draft_id"
	if !strings.Contains(br.Teks, chat) {
		t.Errorf("brief lacks the chat approval sentence %q:\n%s", chat, br.Teks)
	}
	c.conn.ConfirmInSpace = true
	br = buildAIBrief("Uji", aiProfile{fit: map[string]bool{}}, c)
	space := "- Ia menyalakan \"Selalu minta persetujuanku di Space\" untuk koneksi ini. Alat siapkan_* " + aiApprovalDrafts + " hanya membuat draf dan memberi tautanKonfirmasi"
	if !strings.Contains(br.Teks, space) {
		t.Errorf("brief lacks the Space approval sentence %q:\n%s", space, br.Teks)
	}
	if want := "(tugas, Ping, tinjauan, setor bukti, pengaturan notifikasi/template WA/Ulang Tahun)"; !strings.Contains(aiApprovalDrafts, want) {
		t.Errorf("aiApprovalDrafts = %q", aiApprovalDrafts)
	}
}

// aiConn reads a connection for unit checks.
func (o *org) aiConn(id interface{ String() string }) store.AIConnection {
	o.t.Helper()
	var c store.AIConnection
	if err := o.st.DB().QueryRow(context.Background(), `select scopes, confirm_in_space from ai_connections where id = $1`, id.String()).Scan(&c.Scopes, &c.ConfirmInSpace); err != nil {
		o.t.Fatal(err)
	}
	return c
}
