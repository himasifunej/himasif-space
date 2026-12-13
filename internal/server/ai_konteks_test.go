package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
)

// rpc sends one JSON-RPC request to /mcp and returns the result as a map
// (nil when the answer is an error).
func (o *org) rpc(token, version, method string, params any) (map[string]any, *mcpError) {
	o.t.Helper()
	h := map[string]string{"MCP-Protocol-Version": version}
	msg := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method}
	if params != nil {
		msg["params"] = params
	}
	c, res, _ := o.mcpCall(token, h, msg)
	if c != 200 {
		o.t.Fatalf("%s = HTTP %d", method, c)
	}
	if res.Error != nil {
		return nil, res.Error
	}
	b, _ := json.Marshal(res.Result)
	var out map[string]any
	json.Unmarshal(b, &out)
	return out, nil
}

func ctxNames(list any, key string) []string {
	out := []string{}
	items, _ := list.([]any)
	for _, it := range items {
		m, _ := it.(map[string]any)
		s, _ := m[key].(string)
		out = append(out, s)
	}
	return out
}

func ctxHas(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// #112: an AI that connects learns what Space and HIMASIF are (instructions
// on initialize and server/discover), who its member is (himasif://aku),
// the knowledge page (himasif://pengetahuan), and ready-made prompts.
func TestMCPContext(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "ctx-kadiv@himasif.test")
	mTok, _ := o.join(kTok, o.period.ID, "mediatek", "ctx-anggota@himasif.test", "Anggota Uji")
	full := o.aiToken(kTok, "Muse", api.ScopeRemindersRead, api.ScopeRemindersWrite, api.ScopeTasksRead, api.ScopeKnowledgeRead, api.ScopeKnowledgePropose).Token
	thin := o.aiToken(mTok, "Claude", api.ScopeRemindersRead).Token

	// initialize (up to 2025-11-25) carries the instructions and offers
	// tools, resources and prompts.
	ini, e := o.rpc(full, "2025-06-18", "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "uji", "version": "1"}})
	if e != nil {
		t.Fatalf("initialize %+v", e)
	}
	instr, _ := ini["instructions"].(string)
	for _, want := range []string{"HIMASIF", "himasif://aku", "himasif://pengetahuan", "Medhum BUKAN divisi", "Mau aku simpan?", "tidak bisa mengirim pesan duluan", "catat_kebutuhan"} {
		if !strings.Contains(instr, want) {
			t.Errorf("instructions lack %q", want)
		}
	}
	caps, _ := ini["capabilities"].(map[string]any)
	for _, k := range []string{"tools", "resources", "prompts"} {
		if _, ok := caps[k]; !ok {
			t.Errorf("capabilities lack %s: %v", k, caps)
		}
	}
	if ini["resultType"] != "complete" || ini["protocolVersion"] != "2025-06-18" {
		t.Errorf("initialize result %v", ini)
	}
	// 2026-07-28 has no initialize: server/discover gives the same.
	disc, e := o.rpc(full, "2026-07-28", "server/discover", map[string]any{"_meta": map[string]any{}})
	if e != nil || disc["instructions"] != instr || disc["cacheScope"] != "private" || disc["ttlMs"] == nil || disc["resultType"] != "complete" {
		t.Fatalf("discover %v %+v", disc, e)
	}
	if v, _ := disc["supportedVersions"].([]any); len(v) == 0 {
		t.Fatalf("discover versions %v", disc)
	}
	if len(instr) > 4500 {
		t.Errorf("instructions are %d characters; keep them short", len(instr))
	}

	// Resources follow the scopes.
	res, _ := o.rpc(full, "2026-07-28", "resources/list", nil)
	if got := ctxNames(res["resources"], "uri"); !ctxHas(got, resMe) || !ctxHas(got, resKnowledge) || res["resultType"] != "complete" {
		t.Fatalf("resources %v", res)
	}
	res, _ = o.rpc(thin, "2025-06-18", "resources/list", nil)
	if got := ctxNames(res["resources"], "uri"); !ctxHas(got, resMe) || ctxHas(got, resKnowledge) {
		t.Fatalf("thin resources %v", got)
	}
	if _, e := o.rpc(thin, "2025-06-18", "resources/read", map[string]any{"uri": resKnowledge}); e == nil || e.Code != -32602 {
		t.Fatalf("knowledge without scope %+v", e)
	}
	if _, e := o.rpc(full, "2025-06-18", "resources/read", map[string]any{"uri": "himasif://lain"}); e == nil || e.Code != -32602 {
		t.Fatalf("unknown resource %+v", e)
	}
	tmpl, _ := o.rpc(full, "2025-06-18", "resources/templates/list", nil)
	if l, ok := tmpl["resourceTemplates"].([]any); !ok || len(l) != 0 {
		t.Fatalf("templates %v", tmpl)
	}

	// himasif://aku: who, role, reminders; what a scope hides is said.
	o.tool(full, "buat_pengingat", map[string]any{"judul": "Kumpulkan proposal ITC", "waktu": "2026-11-04"}, nil)
	read := func(tok, uri string) string {
		t.Helper()
		r, e := o.rpc(tok, "2025-06-18", "resources/read", map[string]any{"uri": uri})
		if e != nil {
			t.Fatalf("read %s %+v", uri, e)
		}
		cs, _ := r["contents"].([]any)
		c0, _ := cs[0].(map[string]any)
		if c0["uri"] != uri || c0["mimeType"] != "text/markdown" {
			t.Fatalf("contents %v", c0)
		}
		s, _ := c0["text"].(string)
		return s
	}
	me := read(full, resMe)
	for _, want := range []string{"Kadiv mediatek", "Mediatek, Kadiv", "2025/2026 (berjalan)", "Kumpulkan proposal ITC", "Muse"} {
		if !strings.Contains(me, want) {
			t.Errorf("aku lacks %q:\n%s", want, me)
		}
	}
	thinMe := read(thin, resMe)
	if !strings.Contains(thinMe, "Anggota Uji") || !strings.Contains(thinMe, "Mediatek, Anggota") || !strings.Contains(thinMe, "tidak diberi izin tasks:read") {
		t.Errorf("thin aku:\n%s", thinMe)
	}
	know := read(full, resKnowledge)
	if !strings.Contains(know, "Medhum bukan divisi") || !strings.Contains(know, "Versi 1") || !strings.Contains(know, "Fakultas Ilmu Komputer") {
		t.Errorf("knowledge:\n%.400s", know)
	}

	// Prompts: a list, one with the resources embedded, unknown refused.
	pl, _ := o.rpc(full, "2025-06-18", "prompts/list", nil)
	got := ctxNames(pl["prompts"], "name")
	for _, want := range []string{"kenali_aku", "ringkasan_harian", "setelah_rapat", "menjelang_hari_h", "refleksi", "usul_pengetahuan"} {
		if !ctxHas(got, want) {
			t.Errorf("prompts lack %s: %v", want, got)
		}
	}
	pg, e := o.rpc(full, "2025-06-18", "prompts/get", map[string]any{"name": "kenali_aku"})
	if e != nil {
		t.Fatalf("prompts/get %+v", e)
	}
	msgs, _ := pg["messages"].([]any)
	if len(msgs) != 4 { // brief, aku, pengetahuan, the prompt
		t.Fatalf("kenali_aku messages %v", pg)
	}
	first, _ := msgs[0].(map[string]any)["content"].(map[string]any)
	if first["type"] != "resource" {
		t.Fatalf("first message %v", first)
	}
	pg, _ = o.rpc(full, "2025-06-18", "prompts/get", map[string]any{"name": "refleksi", "arguments": map[string]any{"putaran": "akhir"}})
	b, _ := json.Marshal(pg)
	if !strings.Contains(string(b), "Beban terberatmu") || !strings.Contains(string(b), "Mau aku simpan?") {
		t.Fatalf("refleksi %s", b)
	}
	if _, e := o.rpc(full, "2025-06-18", "prompts/get", map[string]any{"name": "tidak_ada"}); e == nil || e.Code != -32602 {
		t.Fatalf("unknown prompt %+v", e)
	}

	// Tools: siapa_aku and catat_kebutuhan for every connection; knowledge
	// tools with their scopes. Every description says when (not) to use it.
	tl, _ := o.rpc(thin, "2025-06-18", "tools/list", nil)
	got = ctxNames(tl["tools"], "name")
	if !ctxHas(got, "siapa_aku") || !ctxHas(got, "catat_kebutuhan") || ctxHas(got, "baca_pengetahuan") || ctxHas(got, "usulkan_pengetahuan") || tl["resultType"] != "complete" {
		t.Fatalf("thin tools %v", got)
	}
	tl, _ = o.rpc(full, "2025-06-18", "tools/list", nil)
	for _, it := range tl["tools"].([]any) {
		m := it.(map[string]any)
		d, _ := m["description"].(string)
		switch m["name"] {
		case "siapa_aku", "baca_pengetahuan", "usulkan_pengetahuan", "catat_kebutuhan":
			if !strings.Contains(d, "Pakai saat:") || !strings.Contains(d, "Jangan pakai:") {
				t.Errorf("%s description %q", m["name"], d)
			}
		}
	}
	var who map[string]any
	if r := o.tool(thin, "siapa_aku", nil, &who); r.IsError || who["nama"] != "Anggota Uji" {
		t.Fatalf("siapa_aku %+v %v", r, who)
	}
	var sec map[string]any
	if r := o.tool(full, "baca_pengetahuan", map[string]any{"bagian": "medhum"}, &sec); r.IsError || !strings.Contains(sec["isi"].(string), "tanggal posting") {
		t.Fatalf("baca_pengetahuan %+v", r)
	}
	if r := o.tool(full, "baca_pengetahuan", map[string]any{"bagian": "Tidak ada"}, nil); !r.IsError || !strings.Contains(r.Content[0].Text, "Medhum") {
		t.Fatalf("missing section %+v", r)
	}
}

// #112: an AI proposes, BPH or a kadiv decides; the page keeps every
// version; a member cannot edit.
func TestKnowledgeProposals(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("humas", "kn-kadiv@himasif.test")
	mTok, _ := o.join(kTok, o.period.ID, "humas", "kn-anggota@himasif.test", "Anggota Humas")
	bTok, _ := o.kadiv("bph", "kn-ketum@himasif.test")
	bMember, _ := o.join(bTok, o.period.ID, "bph", "kn-sekre@himasif.test", "Sekretaris Uji")
	ai := o.aiToken(mTok, "Muse", api.ScopeKnowledgeRead, api.ScopeKnowledgePropose).Token
	reader := o.aiToken(mTok, "Gemini", api.ScopeKnowledgeRead).Token

	var k api.Knowledge
	o.call("GET", "/api/knowledge", mTok, nil, &k)
	if k.Version != 1 || k.CanEdit || !strings.Contains(k.Body, "# Pengetahuan HIMASIF") {
		t.Fatalf("member knowledge %+v", k.Version)
	}
	o.call("GET", "/api/knowledge", o.admin, nil, &k)
	if k.CanEdit {
		t.Fatal("admin may edit")
	}
	for _, tok := range []string{kTok, bMember} {
		var kk api.Knowledge
		if o.call("GET", "/api/knowledge", tok, nil, &kk); !kk.CanEdit {
			t.Fatalf("editor %s cannot edit", tok[:6])
		}
	}

	// Without the member's agreement, nothing is proposed.
	if r := o.tool(ai, "usulkan_pengetahuan", map[string]any{"bagian": "Medhum", "isi": "x"}, nil); !r.IsError || !strings.Contains(r.Content[0].Text, "disetujui=true") {
		t.Fatalf("no consent %+v", r)
	}
	if r := o.tool(reader, "usulkan_pengetahuan", map[string]any{"bagian": "Medhum", "isi": "x", "disetujui": true}, nil); !r.IsError {
		t.Fatalf("propose without scope %+v", r)
	}
	var made struct{ Usulan aiProposeOut }
	if r := o.tool(ai, "usulkan_pengetahuan", map[string]any{"bagian": "Kontak sekretariat", "isi": "Sekretariat di gedung uji.\n## Bukan judul", "alasan": "data dummy", "disetujui": true}, &made); r.IsError || made.Usulan.Mengganti {
		t.Fatalf("propose new %+v %+v", r, made)
	}
	var repl struct{ Usulan aiProposeOut }
	o.tool(ai, "usulkan_pengetahuan", map[string]any{"bagian": "Istilah", "isi": "Istilah uji yang menggantikan.", "disetujui": true}, &repl)
	if !repl.Usulan.Mengganti {
		t.Fatalf("replace %+v", repl)
	}
	if o.audits("knowledge.propose") != 2 {
		t.Fatal("proposal not audited")
	}
	var via string
	o.st.DB().QueryRow(context.Background(), `select source || ':' || (after->>'via') from audit_events where action = 'knowledge.propose' limit 1`).Scan(&via)
	if via != "ai:Muse" {
		t.Fatalf("audit via %q", via)
	}

	var props api.List[api.KnowledgeProposal]
	o.call("GET", "/api/knowledge/proposals", kTok, nil, &props)
	if len(props.Items) != 2 || props.Items[0].ProposedBy != "Anggota Humas" || props.Items[0].Via != "Muse" {
		t.Fatalf("proposals %+v", props.Items)
	}
	if c, _ := o.errCode("POST", "/api/knowledge/proposals/"+made.Usulan.ID+"/accept", mTok, api.KnowledgeDecision{}); c != 403 {
		t.Fatalf("member accept = %d", c)
	}
	if c, _ := o.errCode("POST", "/api/knowledge/proposals/"+made.Usulan.ID+"/accept", o.admin, api.KnowledgeDecision{}); c != 403 {
		t.Fatalf("admin accept = %d", c)
	}
	var dec api.KnowledgeProposal
	if c := o.call("POST", "/api/knowledge/proposals/"+made.Usulan.ID+"/accept", bMember, api.KnowledgeDecision{Note: "ok"}, &dec); c != 200 || dec.Status != "accepted" || dec.DecidedBy != "Sekretaris Uji" {
		t.Fatalf("accept = %d %+v", c, dec)
	}
	if c, _ := o.errCode("POST", "/api/knowledge/proposals/"+made.Usulan.ID+"/reject", kTok, api.KnowledgeDecision{}); c != 409 {
		t.Fatalf("decide twice = %d", c)
	}
	if c := o.call("POST", "/api/knowledge/proposals/"+repl.Usulan.ID+"/reject", kTok, api.KnowledgeDecision{Note: "belum pasti"}, &dec); c != 200 || dec.Status != "rejected" {
		t.Fatalf("reject = %d", c)
	}
	o.call("GET", "/api/knowledge", mTok, nil, &k)
	if k.Version != 2 || !strings.HasSuffix(strings.TrimSpace(k.Body), "## Kontak sekretariat\n\nSekretariat di gedung uji.\n### Bukan judul") || k.Pending != 0 {
		t.Fatalf("after accept v%d:\n%s", k.Version, k.Body[max(0, len(k.Body)-200):])
	}
	if !strings.Contains(k.Body, "**Hasil yang diharapkan**") {
		t.Fatal("rejected proposal applied")
	}

	// Editing: members are refused, a stale base is a conflict, every save
	// is a version kept in the history.
	save := api.KnowledgeSave{BaseVersion: 2, Body: k.Body + "\nBaris tambahan uji.", Summary: "uji"}
	if c, _ := o.errCode("PUT", "/api/knowledge", mTok, save); c != 403 {
		t.Fatalf("member save = %d", c)
	}
	var saved api.Knowledge
	if c := o.call("PUT", "/api/knowledge", kTok, save, &saved); c != 200 || saved.Version != 3 || saved.UpdatedBy != "Kadiv humas" {
		t.Fatalf("save = %d %+v", c, saved.Version)
	}
	if c, code := o.errCode("PUT", "/api/knowledge", bTok, save); c != 409 || code != api.CodeConflict {
		t.Fatalf("stale save = %d %s", c, code)
	}
	var vs api.List[api.KnowledgeVersion]
	o.call("GET", "/api/knowledge/versions", mTok, nil, &vs)
	if len(vs.Items) != 3 || vs.Items[0].Version != 3 || vs.Items[1].Source != "proposal" || vs.Items[2].Source != "seed" || vs.Items[2].Author != "" {
		t.Fatalf("versions %+v", vs.Items)
	}
	var v1 api.KnowledgeVersion
	if o.call("GET", "/api/knowledge/versions/1", mTok, nil, &v1); v1.Body != knowledgeSeed {
		t.Fatal("version 1 is not the seed")
	}
	if c := o.call("GET", "/api/knowledge/versions/9", mTok, nil, nil); c != 404 {
		t.Fatalf("missing version = %d", c)
	}
}

// #112: needs an AI records (with agreement), and tools it called that
// Space lacks or that failed, grouped for the owner, and mailed weekly.
func TestAINeeds(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("psdm", "need-kadiv@himasif.test")
	aTok, _ := o.join(kTok, o.period.ID, "psdm", "need-a@himasif.test", "Anggota A")
	bTok, _ := o.join(kTok, o.period.ID, "psdm", "need-b@himasif.test", "Anggota B")
	aAI := o.aiToken(aTok, "Muse", api.ScopeRemindersRead).Token
	bAI := o.aiToken(bTok, "Claude", api.ScopeRemindersRead).Token

	if r := o.tool(aAI, "catat_kebutuhan", map[string]any{"ringkasan": "Ingin unggah foto bukti dari chat."}, nil); !r.IsError {
		t.Fatal("need without consent recorded")
	}
	for _, tok := range []string{aAI, bAI} {
		if r := o.tool(tok, "catat_kebutuhan", map[string]any{"ringkasan": "Ingin unggah foto bukti tugas dari chat.", "pola": "Unggah foto bukti!", "disetujui": true}, nil); r.IsError {
			t.Fatalf("need %+v", r)
		}
	}
	o.tool(aAI, "catat_kebutuhan", map[string]any{"ringkasan": "Ingin unggah foto bukti lagi.", "pola": "unggah foto bukti", "disetujui": true}, nil)
	// Space notes an unknown tool by itself, once per ten minutes.
	for range 2 {
		c, res, _ := o.mcpCall(aAI, map[string]string{"MCP-Protocol-Version": "2025-06-18"},
			map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": map[string]any{"name": "kirim_pengumuman", "arguments": map[string]any{}}})
		if c != 200 || res.Error == nil {
			t.Fatalf("unknown tool %d %+v", c, res)
		}
	}
	// And a refused call (missing scope).
	o.tool(aAI, "buat_pengingat", map[string]any{"judul": "x"}, nil)

	var needs api.AINeeds
	if c, _ := o.errCode("GET", "/api/ai-needs", aTok, nil); c != 403 {
		t.Fatalf("member reads needs = %d", c)
	}
	if c := o.call("GET", "/api/ai-needs?days=7", o.admin, nil, &needs); c != 200 {
		t.Fatalf("needs = %d", c)
	}
	byPattern := map[string]api.AINeedGroup{}
	for _, g := range needs.Groups {
		byPattern[g.Pattern] = g
	}
	if g := byPattern["unggah foto bukti"]; g.Count != 3 || g.People != 2 || g.Kind != "request" || len(g.Examples) != 3 || needs.Groups[0].Pattern != "unggah foto bukti" {
		t.Fatalf("grouped %+v", needs.Groups)
	}
	if g := byPattern["alat tidak dikenal: kirim_pengumuman"]; g.Count != 1 || g.Kind != "unknown_tool" {
		t.Fatalf("unknown tool %+v", needs.Groups)
	}
	if g := byPattern["gagal: buat_pengingat"]; g.Count != 1 || !strings.Contains(g.Examples[0], "reminders:write") {
		t.Fatalf("failed tool %+v", needs.Groups)
	}
	if c := o.call("GET", "/api/ai-needs", kTok, nil, &needs); c != 200 {
		t.Fatalf("kadiv needs = %d", c)
	}
	var raw string
	o.st.DB().QueryRow(context.Background(), `select string_agg(summary, ' ') from ai_needs`).Scan(&raw)
	if strings.Contains(raw, "Anggota A") {
		t.Fatal("a need keeps a name")
	}

	// The weekly digest: Monday 9 November 07.30 WIB, once, to the admin.
	monday := time.Date(2026, 11, 9, 0, 30, 0, 0, time.UTC)
	o.srv.now = func() time.Time { return monday }
	if err := o.srv.runAINeedDigests(context.Background()); err != nil {
		t.Fatal(err)
	}
	m := o.mail.last(t, adminEmail)
	if !strings.Contains(m.Subject, "Kebutuhan AI") || !strings.Contains(m.Text, "unggah foto bukti") {
		t.Fatalf("digest mail %q\n%s", m.Subject, m.Text)
	}
	if err := o.srv.runAINeedDigests(context.Background()); err != nil {
		t.Fatal(err)
	}
	var runs int
	o.st.DB().QueryRow(context.Background(), `select count(*) from ai_need_digest_runs where email_sent_at is not null`).Scan(&runs)
	if runs != 1 {
		t.Fatalf("digest runs %d", runs)
	}
}

func TestKnowledgeApply(t *testing.T) {
	body := "# J\n\nAwal.\n\n## A\n\nisi a\n\n### sub\n\nx\n\n## B\n\nisi b\n"
	got := knowledgeApply(body, "a", "baru")
	if got != "# J\n\nAwal.\n\n## A\n\nbaru\n\n## B\n\nisi b\n" {
		t.Fatalf("replace:\n%q", got)
	}
	got = knowledgeApply(body, "C", "isi c")
	if !strings.HasSuffix(got, "## B\n\nisi b\n\n## C\n\nisi c\n") {
		t.Fatalf("add:\n%q", got)
	}
	if s, ok := knowledgeSection(body, " b "); !ok || s != "isi b" {
		t.Fatalf("section %q %v", s, ok)
	}
	if strings.Join(knowledgeSections(body), "|") != "A|B" {
		t.Fatal(knowledgeSections(body))
	}
	if needPattern("  Unggah   FOTO bukti!! ") != "unggah foto bukti" {
		t.Fatal(needPattern("  Unggah   FOTO bukti!! "))
	}
}
