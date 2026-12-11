package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// The AI's clock: Monday 2 November 2026, 10.00 WIB.
var aiNow = time.Date(2026, 11, 2, 3, 0, 0, 0, time.UTC)

func (o *org) aiToken(tok, name string, scopes ...string) api.AITokenCreated {
	o.t.Helper()
	var out api.AITokenCreated
	if c := o.call("POST", "/api/me/ai-connections", tok, api.AITokenRequest{Name: name, Scopes: scopes}, &out); c != 201 {
		o.t.Fatalf("create AI token = %d", c)
	}
	return out
}

// mcpCall sends one JSON-RPC message to /mcp with headers, answering the
// status and the decoded response.
func (o *org) mcpCall(token string, headers map[string]string, msg any) (int, mcpResponse, http.Header) {
	o.t.Helper()
	b, _ := json.Marshal(msg)
	req, _ := http.NewRequest("POST", o.url+"/mcp", strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		o.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var out mcpResponse
	if len(data) > 0 {
		json.Unmarshal(data, &out)
	}
	return resp.StatusCode, out, resp.Header
}

type toolResult struct {
	IsError           bool `json:"isError"`
	Content           []struct{ Text string }
	StructuredContent json.RawMessage
}

// tool calls an MCP tool and decodes its structured result into out.
func (o *org) tool(token, name string, args any, out any) toolResult {
	o.t.Helper()
	c, res, _ := o.mcpCall(token, map[string]string{"MCP-Protocol-Version": "2025-06-18"},
		map[string]any{"jsonrpc": "2.0", "id": 7, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
	if c != 200 || res.Error != nil {
		o.t.Fatalf("tools/call %s = %d %+v", name, c, res.Error)
	}
	b, _ := json.Marshal(res.Result)
	var tr toolResult
	json.Unmarshal(b, &tr)
	if out != nil && !tr.IsError {
		if err := json.Unmarshal(tr.StructuredContent, out); err != nil {
			o.t.Fatalf("%s result %s: %v", name, b, err)
		}
	}
	return tr
}

// ADR 0004: a member makes a personal token for their AI; it is shown once,
// kept as a hash, opens only the AI's API, and ends when revoked or when
// the password changes. The admin account cannot make one.
func TestAITokenLifecycle(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "ai-kadiv@himasif.test")
	aTok, _ := o.join(kTok, o.period.ID, "mediatek", "ai-galen@himasif.test", "Galen Uji")

	if c, _ := o.errCode("POST", "/api/me/ai-connections", o.admin, api.AITokenRequest{Name: "Muse", Scopes: []string{api.ScopeRemindersRead}}); c != 403 {
		t.Fatalf("admin token = %d", c)
	}
	for _, bad := range []api.AITokenRequest{{Name: "", Scopes: []string{api.ScopeRemindersRead}}, {Name: "Muse"}, {Name: "Muse", Scopes: []string{"admin"}},
		{Name: "Muse", Scopes: []string{api.ScopeTasksWrite}}, {Name: "Muse", Scopes: []string{api.ScopeTasksRead}, Days: 7}} {
		if c, _ := o.errCode("POST", "/api/me/ai-connections", aTok, bad); c != 400 {
			t.Fatalf("bad token request %+v = %d", bad, c)
		}
	}
	made := o.aiToken(aTok, "Muse", api.ScopeRemindersWrite, api.ScopeRemindersRead, api.ScopeRemindersRead)
	if !strings.HasPrefix(made.Token, aiTokenPrefix) || len(made.Token) < 40 || made.Connection.TokenHint != made.Token[len(made.Token)-4:] ||
		strings.Join(made.Connection.Scopes, " ") != "reminders:read reminders:write" || made.Connection.ExpiresAt == nil ||
		!made.Connection.ExpiresAt.Equal(aiNow.AddDate(0, 0, 90)) {
		t.Fatalf("token %+v", made.Connection)
	}
	// Only the hash is kept.
	var stored int
	if err := o.st.DB().QueryRow(context.Background(), `select count(*) from ai_connections where token_hash = $1::bytea`, []byte(made.Token)).Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("token stored in clear: %d %v", stored, err)
	}
	var list api.List[api.AIConnection]
	o.call("GET", "/api/me/ai-connections", aTok, nil, &list)
	if len(list.Items) != 1 || list.Items[0].ID != made.Connection.ID || list.Items[0].Name != "Muse" {
		t.Fatalf("list %+v", list)
	}
	// The token opens the AI's API, and nothing else.
	if c := o.call("GET", "/api/ai/v1/me", made.Token, nil, nil); c != 200 {
		t.Fatalf("ai me = %d", c)
	}
	for _, path := range []string{"/api/reminders", "/api/me", "/api/me/ai-connections"} {
		if c := o.call("GET", path, made.Token, nil, nil); c != 401 {
			t.Fatalf("AI token opened %s = %d", path, c)
		}
	}
	// A session token is not an AI token.
	if c := o.call("GET", "/api/ai/v1/me", aTok, nil, nil); c != 401 {
		t.Fatalf("session on AI API = %d", c)
	}
	// Another member cannot disconnect it.
	bTok, _ := o.join(kTok, o.period.ID, "mediatek", "ai-other@himasif.test", "Lain Uji")
	if c := o.call("DELETE", "/api/me/ai-connections/"+made.Connection.ID.String(), bTok, nil, nil); c != 404 {
		t.Fatalf("other revokes = %d", c)
	}
	if c := o.call("DELETE", "/api/me/ai-connections/"+made.Connection.ID.String(), aTok, nil, nil); c != 200 {
		t.Fatalf("revoke = %d", c)
	}
	c, _, h := o.mcpCall(made.Token, nil, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"})
	if c != 401 || !strings.Contains(h.Get("WWW-Authenticate"), `error_description="token_revoked"`) {
		t.Fatalf("revoked token on /mcp = %d %q", c, h.Get("WWW-Authenticate"))
	}
	// Each refusal says why, for the AI to tell its member.
	for _, x := range []struct{ token, reason string }{
		{made.Token, "token_revoked"}, {"", "token_missing"}, {aTok, "token_format"}, {aiTokenPrefix + "salah-salin", "token_unknown"},
	} {
		var er api.ErrorResponse
		if c := o.call("GET", "/api/ai/v1/me", x.token, nil, &er); c != 401 || aiReason(er) != x.reason || !strings.Contains(er.Error.Message, "Integrasi") && x.reason != "token_format" {
			t.Fatalf("%s = %d %+v", x.reason, c, er)
		}
	}
	// A new password ends every AI connection.
	again := o.aiToken(aTok, "Muse", api.ScopeRemindersRead)
	if c := o.call("POST", "/api/auth/password", aTok, api.PasswordChangeRequest{CurrentPassword: "kata-sandi-anggota", Password: "kata-sandi-baru-uji-1"}, nil); c != 204 {
		t.Fatalf("change password = %d", c)
	}
	var er api.ErrorResponse
	if c := o.call("GET", "/api/ai/v1/me", again.Token, nil, &er); c != 401 || aiReason(er) != "token_revoked" || !strings.Contains(er.Error.Message, "kata sandi") {
		t.Fatalf("token after password change = %d %+v", c, er)
	}
	if o.audits("ai.token_create") != 2 || o.audits("ai.revoke") != 1 {
		t.Fatalf("audits create=%d revoke=%d", o.audits("ai.token_create"), o.audits("ai.revoke"))
	}
}

func aiReason(er api.ErrorResponse) string {
	d, _ := er.Error.Data.(map[string]any)
	r, _ := d["reason"].(string)
	return r
}

type aiRem struct {
	Pengingat aiReminderOut `json:"pengingat"`
}

// Galen's uses (decision of 11 Dec 2026): a deadline today, a meeting
// tomorrow, an exam next week in "Tugas besar", something with no time, a
// schedule read from a photo; sent again without making twins; listed for
// the daily summary; done; moved. Every change is audited as made by Muse.
func TestAIMCPReminders(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "ai-kadiv@himasif.test")
	aTok, _ := o.join(kTok, o.period.ID, "mediatek", "ai-galen@himasif.test", "Galen Uji")
	tok := o.aiToken(aTok, "Muse", api.ScopeRemindersRead, api.ScopeRemindersWrite).Token

	// Transport: POST only, origin checked, headers matched to the body.
	if c := o.call("GET", "/mcp", tok, nil, nil); c != 405 {
		t.Fatalf("GET /mcp = %d", c)
	}
	if c, _, _ := o.mcpCall(tok, map[string]string{"Origin": "http://jahat.example"}, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}); c != 403 {
		t.Fatalf("plain http origin = %d", c)
	}
	if c, _, _ := o.mcpCall(tok, map[string]string{"Origin": "https://muse.example"}, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}); c != 200 {
		t.Fatalf("https origin of a web client = %d", c)
	}
	if c, res, _ := o.mcpCall(tok, map[string]string{"Mcp-Method": "tools/list"}, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}); c != 400 || res.Error == nil || res.Error.Code != -32020 {
		t.Fatalf("Mcp-Method mismatch = %d %+v", c, res.Error)
	}
	if c, res, _ := o.mcpCall(tok, map[string]string{"MCP-Protocol-Version": "2099-01-01"}, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}); c != 400 || res.Error == nil {
		t.Fatalf("unknown version = %d %+v", c, res.Error)
	}
	if c, _, _ := o.mcpCall(tok, nil, map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); c != 202 {
		t.Fatalf("notification = %d", c)
	}
	c, res, _ := o.mcpCall(tok, nil, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "muse", "version": "1"}}})
	init, _ := json.Marshal(res.Result)
	if c != 200 || !strings.Contains(string(init), `"protocolVersion":"2025-06-18"`) || !strings.Contains(string(init), "himasif-space") {
		t.Fatalf("initialize = %d %s", c, init)
	}
	_, res, _ = o.mcpCall(tok, nil, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	tools, _ := json.Marshal(res.Result)
	for _, name := range []string{"buat_pengingat", "buat_pengingat_banyak", "daftar_pengingat", "tandai_selesai", "ubah_tenggat"} {
		if !strings.Contains(string(tools), `"`+name+`"`) {
			t.Fatalf("tools/list misses %s: %s", name, tools)
		}
	}
	if strings.Contains(string(tools), "daftar_tugasku") {
		t.Fatal("tasks tool offered without tasks:read")
	}

	// "aku hari ini ada matkul X, deadline siang": today at 12.00 WIB.
	var deadline aiRem
	o.tool(tok, "buat_pengingat", map[string]any{"judul": "Kumpul tugas Matkul X", "waktu": "2026-11-02T12:00", "kunci": "wa-1"}, &deadline)
	if p := deadline.Pengingat; p.JenisWaktu != "jam" || p.Waktu != "2026-11-02T12:00:00+07:00" || p.WaktuTeks != "Sen 2 Nov 2026 12.00 WIB" || p.Duplikat || !strings.HasPrefix(p.ID, "P-") {
		t.Fatalf("deadline %+v", p)
	}
	// Sent again with the same key: the same reminder, not a second one.
	var again aiRem
	tr := o.tool(tok, "buat_pengingat", map[string]any{"judul": "Kumpul tugas Matkul X", "waktu": "2026-11-02T12:00", "kunci": "wa-1"}, &again)
	if again.Pengingat.ID != deadline.Pengingat.ID || !again.Pengingat.Duplikat || !strings.Contains(tr.Content[0].Text, "sudah ada") {
		t.Fatalf("resent %+v %q", again.Pengingat, tr.Content)
	}
	// The same key for something else is refused.
	if tr := o.tool(tok, "buat_pengingat", map[string]any{"judul": "Lain", "kunci": "wa-1"}, nil); !tr.IsError {
		t.Fatal("key reused for another reminder")
	}
	// Without a key, the same title, time and list within a day is a twin.
	var twin aiRem
	o.tool(tok, "buat_pengingat", map[string]any{"judul": " kumpul tugas matkul x ", "waktu": "2026-11-02T05:00:00Z"}, &twin)
	if twin.Pengingat.ID != deadline.Pengingat.ID || !twin.Pengingat.Duplikat {
		t.Fatalf("twin without key %+v", twin.Pengingat)
	}
	// "minggu depan ada UAS matkul X pukul 8, masukkan ke tugas besar".
	var exam aiRem
	o.tool(tok, "buat_pengingat", map[string]any{"judul": "UAS Matkul X", "waktu": "2026-11-09T08:00", "daftar": "Tugas besar", "catatan": "Ruang 3"}, &exam)
	if exam.Pengingat.Daftar != "Tugas besar" || exam.Pengingat.Catatan != "Ruang 3" {
		t.Fatalf("exam %+v", exam.Pengingat)
	}
	// "edit video wisuda": no time at all.
	var undated aiRem
	o.tool(tok, "buat_pengingat", map[string]any{"judul": "Edit video wisuda"}, &undated)
	if undated.Pengingat.JenisWaktu != "tanpa" || undated.Pengingat.Waktu != "" {
		t.Fatalf("undated %+v", undated.Pengingat)
	}
	// A wrong time is answered as a tool error the AI can relay.
	if tr := o.tool(tok, "buat_pengingat", map[string]any{"judul": "x", "waktu": "besok"}, nil); !tr.IsError || !strings.Contains(tr.Content[0].Text, "Format waktu") {
		t.Fatalf("bad time %+v", tr)
	}
	// A schedule from a photo: several at once, one of them wrong.
	var batch struct {
		Hasil []aiBatchItem `json:"hasil"`
	}
	o.tool(tok, "buat_pengingat_banyak", map[string]any{"pengingat": []map[string]any{
		{"judul": "Kuliah Basis Data", "waktu": "2026-11-03T07:00", "kunci": "img-1"},
		{"judul": "Kuliah Jarkom", "waktu": "2026-11-03T13:00", "kunci": "img-2"},
		{"judul": "Rabu ???", "waktu": "Rabu", "kunci": "img-3"},
	}}, &batch)
	if len(batch.Hasil) != 3 || !batch.Hasil[0].OK || !batch.Hasil[1].OK || batch.Hasil[2].OK || batch.Hasil[2].Galat == "" {
		t.Fatalf("batch %+v", batch)
	}
	tooMany := make([]map[string]any, 21)
	for i := range tooMany {
		tooMany[i] = map[string]any{"judul": "x"}
	}
	if tr := o.tool(tok, "buat_pengingat_banyak", map[string]any{"pengingat": tooMany}, nil); !tr.IsError {
		t.Fatal("21 reminders accepted")
	}

	// The daily summary: what is open from today, and the undated.
	var list struct {
		Pengingat []aiReminderOut `json:"pengingat"`
	}
	o.tool(tok, "daftar_pengingat", map[string]any{}, &list)
	titles := []string{}
	for _, p := range list.Pengingat {
		titles = append(titles, p.Judul)
	}
	if got := strings.Join(titles, "|"); got != "Kumpul tugas Matkul X|Kuliah Basis Data|Kuliah Jarkom|UAS Matkul X|Edit video wisuda" {
		t.Fatalf("akan_datang = %s", got)
	}
	// At 13.00 the 12.00 deadline is past: it leaves akan_datang for
	// terlambat while it is not done.
	o.srv.now = func() time.Time { return aiNow.Add(3 * time.Hour) }
	o.tool(tok, "daftar_pengingat", map[string]any{}, &list)
	if len(list.Pengingat) != 4 || list.Pengingat[0].Judul != "Kuliah Basis Data" {
		t.Fatalf("akan_datang at 13.00 %+v", list)
	}
	o.tool(tok, "daftar_pengingat", map[string]any{"rentang": "terlambat"}, &list)
	if len(list.Pengingat) != 1 || list.Pengingat[0].ID != deadline.Pengingat.ID || !list.Pengingat[0].Terlambat {
		t.Fatalf("terlambat %+v", list)
	}
	o.srv.now = func() time.Time { return aiNow }
	o.tool(tok, "daftar_pengingat", map[string]any{"daftar": "tugas besar"}, &list)
	if len(list.Pengingat) != 1 || list.Pengingat[0].ID != exam.Pengingat.ID {
		t.Fatalf("list filter %+v", list)
	}
	o.tool(tok, "daftar_pengingat", map[string]any{"rentang": "tanpa_waktu"}, &list)
	if len(list.Pengingat) != 1 || list.Pengingat[0].ID != undated.Pengingat.ID {
		t.Fatalf("tanpa_waktu %+v", list)
	}
	o.tool(tok, "daftar_pengingat", map[string]any{"rentang": "hari_ini"}, &list)
	if len(list.Pengingat) != 1 || list.Pengingat[0].ID != deadline.Pengingat.ID {
		t.Fatalf("hari_ini %+v", list)
	}

	// Done, and moved.
	var done aiRem
	o.tool(tok, "tandai_selesai", map[string]any{"id": undated.Pengingat.ID}, &done)
	if !done.Pengingat.Selesai {
		t.Fatalf("done %+v", done)
	}
	var moved aiRem
	o.tool(tok, "ubah_tenggat", map[string]any{"id": exam.Pengingat.ID, "waktu": "2026-11-10"}, &moved)
	if moved.Pengingat.JenisWaktu != "tanggal" || moved.Pengingat.Waktu != "2026-11-10" || moved.Pengingat.Daftar != "Tugas besar" {
		t.Fatalf("moved %+v", moved)
	}
	if tr := o.tool(tok, "tandai_selesai", map[string]any{"id": "T-0193"}, nil); !tr.IsError || !strings.Contains(tr.Content[0].Text, "ACC") {
		t.Fatalf("task done through reminder tool %+v", tr)
	}
	// Another member's reminder is as good as absent.
	bTok, _ := o.join(kTok, o.period.ID, "mediatek", "ai-other@himasif.test", "Lain Uji")
	var theirs api.Reminder
	o.call("POST", "/api/reminders", bTok, dateReq("Punya B", "2026-11-04"), &theirs)
	if tr := o.tool(tok, "tandai_selesai", map[string]any{"id": aiReminderID(theirs.ID)}, nil); !tr.IsError {
		t.Fatal("AI completed another member's reminder")
	}

	// Space shows the reminders, the undated ones only to clients that ask.
	var mine api.List[api.Reminder]
	o.call("GET", "/api/reminders", aTok, nil, &mine)
	for _, r := range mine.Items {
		if r.DueKind == api.DueNone {
			t.Fatalf("undated reminder sent to an old client %+v", r)
		}
	}
	var all api.List[api.Reminder]
	o.call("GET", "/api/reminders?undated=1", aTok, nil, &all)
	if len(all.Items) != len(mine.Items)+1 {
		t.Fatalf("undated=1 %d vs %d", len(all.Items), len(mine.Items))
	}
	// History says "lewat Muse".
	var hist api.List[api.ReminderAuditEntry]
	if c := o.call("GET", "/api/reminders/"+strings.TrimPrefix(exam.Pengingat.ID, "P-")+"/history", aTok, nil, &hist); c != 200 || len(hist.Items) != 2 || hist.Items[0].Via != "Muse" {
		t.Fatalf("history = %d %+v", c, hist)
	}
	var source, rid string
	if err := o.st.DB().QueryRow(context.Background(), `select source, request_id from audit_events where action = 'reminder.create' and source = 'ai' limit 1`).Scan(&source, &rid); err != nil || !strings.HasPrefix(rid, "ai:") {
		t.Fatalf("audit source=%q rid=%q %v", source, rid, err)
	}
	// The scheduler leaves reminders with no time alone.
	if err := o.srv.schedule(context.Background()); err != nil {
		t.Fatal(err)
	}

	// A read-only token cannot write.
	ro := o.aiToken(aTok, "Pembaca", api.ScopeRemindersRead).Token
	// The tool exists, the scope is missing: a result the AI can relay.
	if tr := o.tool(ro, "buat_pengingat", map[string]any{"judul": "x"}, nil); !tr.IsError || !strings.Contains(tr.Content[0].Text, "scope_missing") {
		t.Fatalf("write tool with read-only token %+v", tr)
	}
	_, res, _ = o.mcpCall(ro, nil, map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": map[string]any{"name": "hapus_semua", "arguments": map[string]any{}}})
	if res.Error == nil || res.Error.Code != -32602 {
		t.Fatalf("unknown tool %+v", res)
	}
	var denied api.ErrorResponse
	if c := o.call("POST", "/api/ai/v1/reminders", ro, map[string]any{"judul": "x"}, &denied); c != 403 || aiReason(denied) != "scope_missing" {
		t.Fatalf("REST write with read-only token = %d %+v", c, denied)
	}
}

// The REST twin of the tools, the member's tasks read-only, and the docs.
// None of /mcp, /api/ai, /.well-known, /oauth or /developers falls through
// to the web app (Muse got "Memuat Space…" HTML).
func TestAIRESTTasksAndRoutes(t *testing.T) {
	web := t.TempDir()
	os.WriteFile(filepath.Join(web, "index.html"), []byte("<!doctype html><title>Memuat Space…</title>"), 0o600)
	o := newOrgWeb(t, web)
	e := o.env
	o.srv.now = func() time.Time { return aiNow }
	to := &taskOrg{org: o, spaces: map[string]id.ID{}}
	to.kadiv, _ = o.kadiv("mediatek", "task-kadiv@himasif.test")
	var ma api.InvitationAcceptResponse
	to.member, ma = o.join(to.kadiv, o.period.ID, "mediatek", "task-member@himasif.test", "PJ Mediatek")
	to.memberID = ma.User.ID
	var spaces api.List[api.Space]
	o.call("GET", "/api/periods/"+o.period.ID.String()+"/spaces", o.admin, nil, &spaces)
	for _, sp := range spaces.Items {
		to.spaces[sp.Code] = sp.ID
	}
	task := to.create(false)
	tok := o.aiToken(to.member, "Muse", api.ScopeRemindersRead, api.ScopeRemindersWrite, api.ScopeTasksRead).Token

	var made aiRem
	req := map[string]any{"judul": "Presentasi Senin", "waktu": "2026-11-09T09:00", "lainnya": "diabaikan"}
	if c := o.call("POST", "/api/ai/v1/reminders", tok, req, &made); c != 201 || made.Pengingat.ID == "" {
		t.Fatalf("REST create = %d %+v", c, made)
	}
	var dup aiRem
	if c := o.call("POST", "/api/ai/v1/reminders", tok, req, &dup); c != 200 || !dup.Pengingat.Duplikat {
		t.Fatalf("REST resend = %d %+v", c, dup)
	}
	var tasks struct {
		Tugas []aiTaskOut `json:"tugas"`
	}
	if c := o.call("GET", "/api/ai/v1/tasks", tok, nil, &tasks); c != 200 || len(tasks.Tugas) != 1 {
		t.Fatalf("tasks = %d %+v", c, tasks)
	}
	if g := tasks.Tugas[0]; g.ID != "T-"+task.ID.String() || g.Nomor == "" || g.Tenggat != "2026-11-05" || g.HasilDiharapkan != "Tautan Drive desain final" ||
		g.Tautan != "http://space.test/t/"+task.ID.String() || g.Status != "belum mulai" {
		t.Fatalf("task %+v", g)
	}
	_, res, _ := o.mcpCall(tok, nil, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "daftar_tugasku", "arguments": map[string]any{}}})
	if b, _ := json.Marshal(res.Result); !strings.Contains(string(b), "Poster kegiatan") {
		t.Fatalf("daftar_tugasku %s", b)
	}

	for _, path := range []string{"/.well-known/oauth-authorization-server", "/.well-known/oauth-protected-resource/mcp",
		"/.well-known/openid-configuration", "/oauth/authorize", "/oauth/token", "/developers/apa", "/api/ai/v1/tidak-ada", "/mcp/x"} {
		resp, err := http.Get(e.url + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 404 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") || strings.Contains(string(body), "Memuat") {
			t.Fatalf("%s = %d %s %q", path, resp.StatusCode, resp.Header.Get("Content-Type"), body)
		}
	}
	for path, want := range map[string]string{"/developers": "http://space.test/mcp", "/llms.txt": "buat_pengingat_banyak", "/developers/openapi.json": `"url": "http://space.test/api/ai/v1"`} {
		resp, err := http.Get(e.url + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || !strings.Contains(string(body), want) || strings.Contains(string(body), "{{ORIGIN}}") {
			t.Fatalf("%s = %d, want %q", path, resp.StatusCode, want)
		}
	}
	var doc map[string]any
	resp, _ := http.Get(e.url + "/developers/openapi.json")
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil || doc["openapi"] != "3.1.0" {
		t.Fatalf("openapi %v %v", doc["openapi"], err)
	}
	resp.Body.Close()
}

// Buat token, alur A: a token remembers which AI it is for, and the list
// says when Space last refused that AI and why (a missing scope), so the
// member sees "Ditolak: izin kurang" without asking the AI.
func TestAIConnectionAgentAndRefusal(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "ai-ref-kadiv@himasif.test")
	aTok, _ := o.join(kTok, o.period.ID, "mediatek", "ai-ref@himasif.test", "Galen Uji")

	if c, _ := o.errCode("POST", "/api/me/ai-connections", aTok, api.AITokenRequest{Name: "Muse", Scopes: []string{api.ScopeRemindersRead}, Agent: "copilot"}); c != 400 {
		t.Fatalf("unknown agent = %d", c)
	}
	var made api.AITokenCreated
	if c := o.call("POST", "/api/me/ai-connections", aTok, api.AITokenRequest{Name: "Muse", Scopes: []string{api.ScopeRemindersRead}, Agent: api.AIAgentMuse}, &made); c != 201 {
		t.Fatalf("create = %d", c)
	}
	if made.Connection.Agent != api.AIAgentMuse || made.Connection.LastRefusedAt != nil {
		t.Fatalf("made %+v", made.Connection)
	}
	// A tool it was not given scope for: refused, and noted.
	if tr := o.tool(made.Token, "buat_pengingat", map[string]any{"judul": "x"}, nil); !tr.IsError {
		t.Fatal("write without scope ran")
	}
	var list api.List[api.AIConnection]
	o.call("GET", "/api/me/ai-connections", aTok, nil, &list)
	if len(list.Items) != 1 {
		t.Fatalf("list %+v", list)
	}
	got := list.Items[0]
	if got.Agent != api.AIAgentMuse || got.LastRefusedAt == nil || !got.LastRefusedAt.Equal(aiNow) ||
		got.LastRefusal != "scope_missing" || got.LastRefusalDetail != api.ScopeRemindersWrite || got.LastUsedAt == nil {
		t.Fatalf("refusal not noted: %+v", got)
	}
	// The REST twin notes it too, and a token made without an agent (an
	// older client) is still listed, with none.
	plain := o.aiToken(aTok, "Skrip", api.ScopeRemindersRead)
	var denied api.ErrorResponse
	if c := o.call("POST", "/api/ai/v1/reminders", plain.Token, map[string]any{"judul": "x"}, &denied); c != 403 {
		t.Fatalf("rest write = %d", c)
	}
	o.call("GET", "/api/me/ai-connections", aTok, nil, &list)
	for _, c := range list.Items {
		if c.Name == "Skrip" && (c.Agent != "" || c.LastRefusal != "scope_missing") {
			t.Fatalf("plain %+v", c)
		}
	}
}
