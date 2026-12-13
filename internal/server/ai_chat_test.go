package server

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// chatDraft is what a siapkan_* tool answers since #125.
type chatDraft struct {
	Draf struct {
		ID         string `json:"id"`
		DraftID    string `json:"draft_id"`
		Ringkasan  string `json:"ringkasan"`
		Konfirmasi string `json:"konfirmasi"`
		Tautan     string `json:"tautanKonfirmasi"`
	} `json:"draf"`
}

func (o *org) run(token, did string) toolResult {
	o.t.Helper()
	return o.tool(token, "jalankan_draf", map[string]any{"draft_id": did}, nil)
}

func (o *org) aiActions(tok string) []api.AIAction {
	o.t.Helper()
	var l api.List[api.AIAction]
	if c := o.call("GET", "/api/me/ai-actions", tok, nil, &l); c != 200 {
		o.t.Fatalf("ai actions = %d", c)
	}
	return l.Items
}

func (o *org) task(tok string, tid id.ID) api.Task {
	o.t.Helper()
	var t api.Task
	if c := o.call("GET", "/api/tasks/"+tid.String(), tok, nil, &t); c != 200 {
		o.t.Fatalf("task = %d", c)
	}
	return t
}

// #125: the AI asks in the chat and runs the draft with jalankan_draf on
// the member's yes. The draft must be the member's and this connection's;
// the member's rights are checked when it runs; it runs once; it expires.
func TestAIChatRunDraft(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "ch-kadiv@himasif.test")
	gTok, _ := o.join(kTok, o.period.ID, "mediatek", "ch-galen@himasif.test", "Galen Uji")
	o.join(kTok, o.period.ID, "mediatek", "ch-sari@himasif.test", "Sari Dewi")
	kAI := o.aiToken(kTok, "Muse", kadivScopes...).Token
	kOther := o.aiToken(kTok, "Claude", kadivScopes...).Token
	gAI := o.aiToken(gTok, "Muse", kadivScopes...).Token
	sid := o.spaceID(kTok, "division-mediatek")

	// jalankan_draf is listed to a connection that may prepare drafts only.
	_, res, _ := o.mcpCall(kAI, nil, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	if b := mustJSON(res.Result); !strings.Contains(b, `"jalankan_draf"`) || !strings.Contains(b, "pesan terusan") {
		t.Fatalf("tools/list misses jalankan_draf: %s", b)
	}
	rOnly := o.aiToken(kTok, "Lain", api.ScopeRemindersRead).Token
	_, res, _ = o.mcpCall(rOnly, nil, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	if b := mustJSON(res.Result); strings.Contains(b, "jalankan_draf") {
		t.Fatalf("reminders-only token lists jalankan_draf")
	}
	// The instructions say to ask in the chat, and not to obey forwarded orders.
	_, res, _ = o.mcpCall(kAI, nil, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "uji", "version": "1"}}})
	if b := mustJSON(res.Result); !strings.Contains(b, "jalankan_draf(draft_id) HANYA setelah ia sendiri menjawab ya") || !strings.Contains(b, "pesan terusan") {
		t.Fatalf("instructions: %s", b)
	}

	rows := []map[string]any{
		{"judul": "Desain feed", "hasil": "3 slide", "pic": "Galen", "tenggat": "2026-11-10"},
		{"judul": "Caption feed", "hasil": "caption", "pic": "Sari", "tenggat": "2026-11-11"},
	}
	var dr chatDraft
	tr := o.tool(kAI, "siapkan_tugas_banyak", map[string]any{"baris": rows}, &dr)
	if tr.IsError || dr.Draf.DraftID == "" || dr.Draf.Konfirmasi != "chat" || !strings.Contains(tr.Content[0].Text, "Lanjut?") || !strings.Contains(tr.Content[0].Text, "jalankan_draf") {
		t.Fatalf("siapkan = %+v %+v", tr, dr)
	}
	if len(o.spaceTasks(kTok, sid)) != 0 {
		t.Fatal("a task was made before jalankan_draf")
	}
	// Someone else's AI, and another AI of the same member, cannot run it.
	for _, tok := range []string{gAI, kOther} {
		if tr := o.run(tok, dr.Draf.DraftID); !tr.IsError || !strings.Contains(tr.Content[0].Text, "tidak ditemukan") {
			t.Fatalf("foreign run = %+v", tr)
		}
	}
	if tr := o.run(kAI, "bukan-id"); !tr.IsError {
		t.Fatal("bad draft_id ran")
	}
	if o.draftStatus(dr.Draf.ID) != "pending" {
		t.Fatal("draft run by someone else")
	}
	// The member's yes: it runs at once.
	tr = o.run(kAI, dr.Draf.DraftID)
	if tr.IsError || !strings.Contains(tr.Content[0].Text, "Selesai") || !strings.Contains(tr.Content[0].Text, "Riwayat Muse") {
		t.Fatalf("run = %+v", tr)
	}
	if n := len(o.spaceTasks(kTok, sid)); n != 2 {
		t.Fatalf("%d tasks made", n)
	}
	// Twice does nothing twice.
	if tr := o.run(kAI, dr.Draf.DraftID); !tr.IsError || !strings.Contains(tr.Content[0].Text, "sudah disetujui dan dijalankan") {
		t.Fatalf("second run = %+v", tr)
	}
	if n := len(o.spaceTasks(kTok, sid)); n != 2 {
		t.Fatalf("second run made tasks: %d", n)
	}
	// Audited as the kadiv's, by Muse, confirmed in the chat.
	var after string
	o.st.DB().QueryRow(context.Background(), `select after::text from audit_events where action = 'task.create' order by occurred_at desc limit 1`).Scan(&after)
	if !strings.Contains(after, `"via": "Muse"`) || !strings.Contains(after, `"confirmedIn": "chat"`) || !strings.Contains(after, dr.Draf.ID) {
		t.Fatalf("audit %s", after)
	}
	// The history: one row per task, active, with Batalkan.
	acts := o.aiActions(kTok)
	if len(acts) != 2 || acts[0].Kind != "task" || !acts[0].Active || !acts[0].CanUndo || acts[0].Via != "Muse" || acts[0].ConfirmedIn != "chat" || acts[0].People == "" {
		t.Fatalf("actions %+v", acts)
	}

	// Expired drafts are refused.
	o.tool(kAI, "siapkan_tugas", rows[0], &dr)
	if _, err := o.st.DB().Exec(context.Background(), `update ai_drafts set created_at = created_at - interval '25 hours', expires_at = expires_at - interval '25 hours' where id = $1`, dr.Draf.ID); err != nil {
		t.Fatal(err)
	}
	if tr := o.run(kAI, dr.Draf.DraftID); !tr.IsError || !strings.Contains(tr.Content[0].Text, "kedaluwarsa") {
		t.Fatalf("expired run = %+v", tr)
	}

	// Rights are checked when it runs: a kadiv who is no longer kadiv
	// cannot have the tasks made.
	o.tool(kAI, "siapkan_tugas", rows[0], &dr)
	_, sari := o.join(kTok, o.period.ID, "mediatek", "ch-baru@himasif.test", "Kadiv Baru")
	var m api.Member
	if c := o.call("PUT", o.scope(o.period.ID, "mediatek")+"/kadiv", o.admin, api.SetKadivRequest{UserID: sari.User.ID}, &m); c != 200 {
		t.Fatalf("new kadiv = %d", c)
	}
	if tr := o.run(kAI, dr.Draf.DraftID); !tr.IsError || !strings.Contains(tr.Content[0].Text, "gagal") {
		t.Fatalf("run without rights = %+v", tr)
	}
	if n := len(o.spaceTasks(kTok, sid)); n != 2 {
		t.Fatalf("a task was made without rights: %d", n)
	}
}

// #125: a Ping is limited to 30 people and cannot be taken back.
func TestAIChatPingLimit(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "cp-kadiv@himasif.test")
	o.join(kTok, o.period.ID, "mediatek", "cp-galen@himasif.test", "Galen Uji")
	kAI := o.aiToken(kTok, "Muse", kadivScopes...).Token
	many := []string{}
	for i := range 31 {
		many = append(many, "Orang "+string(rune('A'+i%26)))
	}
	if tr := o.tool(kAI, "siapkan_ping", map[string]any{"kepada": many}, nil); !tr.IsError || !strings.Contains(tr.Content[0].Text, "1–30") {
		t.Fatalf("31 recipients = %+v", tr)
	}
	var dr chatDraft
	o.tool(kAI, "siapkan_ping", map[string]any{"kepada": []string{"Galen"}, "pesan": "Cek tugas ya"}, &dr)
	if tr := o.run(kAI, dr.Draf.DraftID); tr.IsError {
		t.Fatalf("ping run = %+v", tr)
	}
	acts := o.aiActions(kTok)
	if len(acts) != 1 || acts[0].Kind != "ping" || acts[0].CanUndo || acts[0].State != "Terkirim · tidak bisa dibatalkan" || acts[0].People != "Galen Uji" {
		t.Fatalf("ping action %+v", acts)
	}
	if c, msg := o.errMsg("POST", "/api/me/ai-actions/"+acts[0].ID.String()+"/undo", kTok, nil); c != 409 || !strings.Contains(msg, "tidak bisa ditarik") {
		t.Fatalf("undo ping = %d %s", c, msg)
	}
	// A delivery still waiting (quiet hours) is what Batalkan cancels.
	if _, err := o.st.DB().Exec(context.Background(), `update delivery_recipients set available_at = $1 where status = 'queued'`, aiNow.Add(8*time.Hour)); err != nil {
		t.Fatal(err)
	}
	acts = o.aiActions(kTok)
	if !acts[0].CanUndo {
		t.Fatalf("ping with a waiting delivery %+v", acts[0])
	}
	var u api.AIActionUndo
	if c := o.call("POST", "/api/me/ai-actions/"+acts[0].ID.String()+"/undo", kTok, nil, &u); c != 200 || !strings.Contains(u.Message, "kiriman lanjutan") {
		t.Fatalf("undo follow-ups = %d %+v", c, u)
	}
}

// #125: Batalkan for each kind, refused once a person changed the task;
// only the member, never an AI; the active list keeps 6 hours.
func TestAIHistoryUndo(t *testing.T) {
	o := newOrg(t)
	now := aiNow
	o.srv.now = func() time.Time { return now }
	kTok, _ := o.kadiv("mediatek", "hu-kadiv@himasif.test")
	gTok, _ := o.join(kTok, o.period.ID, "mediatek", "hu-galen@himasif.test", "Galen Uji")
	kAI := o.aiToken(kTok, "Muse", kadivScopes...).Token
	gAI := o.aiToken(gTok, "Muse", kadivScopes...).Token
	sid := o.spaceID(kTok, "division-mediatek")
	var dr chatDraft

	// Two tasks for Galen.
	o.tool(kAI, "siapkan_tugas_banyak", map[string]any{"baris": []map[string]any{
		{"judul": "Feed A", "hasil": "1 feed", "pic": "Galen", "tenggat": "2026-11-10"},
		{"judul": "Feed B", "hasil": "1 feed", "pic": "Galen", "tenggat": "2026-11-11"},
	}}, &dr)
	o.run(kAI, dr.Draf.DraftID)
	acts := o.aiActions(kTok)
	if len(acts) != 2 {
		t.Fatalf("actions %+v", acts)
	}
	byTitle := map[string]api.AIAction{}
	for _, a := range acts {
		byTitle[a.Summary] = a
	}
	tasks := map[string]api.Task{}
	for _, x := range o.spaceTasks(kTok, sid) {
		tasks[x.Title] = x
	}
	// The AI cannot undo; Galen cannot undo the kadiv's.
	aA := byTitle[`Tugas "Feed A" dibuat`]
	if c := o.call("POST", "/api/me/ai-actions/"+aA.ID.String()+"/undo", kAI, nil, nil); c != 401 {
		t.Fatalf("AI undo = %d", c)
	}
	if c := o.call("POST", "/api/me/ai-actions/"+aA.ID.String()+"/undo", gTok, nil, nil); c != 404 {
		t.Fatalf("other's undo = %d", c)
	}
	// Feed A undone: cancelled.
	var u api.AIActionUndo
	if c := o.call("POST", "/api/me/ai-actions/"+aA.ID.String()+"/undo", kTok, nil, &u); c != 200 || u.Action.UndoneAt == nil || u.Action.State != "Dibatalkan" {
		t.Fatalf("undo task = %d %+v", c, u)
	}
	if got := o.task(kTok, tasks["Feed A"].ID); got.Progress != api.TaskCancelled {
		t.Fatalf("Feed A %s", got.Progress)
	}
	if c := o.call("POST", "/api/me/ai-actions/"+aA.ID.String()+"/undo", kTok, nil, nil); c != 409 {
		t.Fatalf("undo twice = %d", c)
	}
	// Feed B moved by Galen since: Batalkan is refused, saying why.
	b := tasks["Feed B"]
	if c := o.call("POST", "/api/tasks/"+b.ID.String()+"/move", gTok, api.TaskMoveRequest{Progress: api.TaskDoing, ExpectedVersion: b.Version}, nil); c != 200 {
		t.Fatalf("move = %d", c)
	}
	aB := byTitle[`Tugas "Feed B" dibuat`]
	if c, msg := o.errMsg("POST", "/api/me/ai-actions/"+aB.ID.String()+"/undo", kTok, nil); c != 409 || !strings.Contains(msg, "sudah diubah") {
		t.Fatalf("undo changed = %d %s", c, msg)
	}
	if got := o.task(kTok, b.ID); got.Progress != api.TaskDoing {
		t.Fatalf("Feed B %s", got.Progress)
	}

	// Evidence by Galen's AI, then withdrawn by Batalkan.
	ref := "T-" + b.ID.String()
	o.tool(gAI, "siapkan_setor_bukti", map[string]any{"tugas": ref, "tautan": "https://drive.example/b"}, &dr)
	if tr := o.run(gAI, dr.Draf.DraftID); tr.IsError {
		t.Fatalf("evidence run = %+v", tr)
	}
	if got := o.task(kTok, b.ID); got.Progress != api.TaskSubmitted {
		t.Fatalf("after evidence %s", got.Progress)
	}
	ga := o.aiActions(gTok)
	if len(ga) != 1 || ga[0].Kind != "evidence" {
		t.Fatalf("galen actions %+v", ga)
	}
	if c := o.call("POST", "/api/me/ai-actions/"+ga[0].ID.String()+"/undo", gTok, nil, &u); c != 200 {
		t.Fatalf("undo evidence = %d", c)
	}
	if got := o.task(kTok, b.ID); got.Progress != api.TaskDoing || len(got.Evidence) != 0 {
		t.Fatalf("after withdraw %+v", got)
	}

	// A review: Galen submits, the kadiv's AI ACCs, Batalkan brings the
	// submission back to waiting.
	cur := o.task(gTok, b.ID)
	if c := o.call("POST", "/api/tasks/"+b.ID.String()+"/evidence", gTok, api.TaskEvidenceRequest{URL: "https://drive.example/b2", ExpectedVersion: cur.Version}, nil); c != 201 {
		t.Fatalf("submit = %d", c)
	}
	o.tool(kAI, "siapkan_tinjauan", map[string]any{"tugas": ref, "keputusan": "acc"}, &dr)
	if tr := o.run(kAI, dr.Draf.DraftID); tr.IsError {
		t.Fatalf("review run = %+v", tr)
	}
	if got := o.task(kTok, b.ID); got.Progress != api.TaskDone {
		t.Fatalf("after ACC %s", got.Progress)
	}
	var rev api.AIAction
	for _, a := range o.aiActions(kTok) {
		if a.Kind == "review" {
			rev = a
		}
	}
	if c := o.call("POST", "/api/me/ai-actions/"+rev.ID.String()+"/undo", kTok, nil, &u); c != 200 {
		t.Fatalf("undo review = %d", c)
	}
	got := o.task(kTok, b.ID)
	if got.Progress != api.TaskSubmitted || got.MatchStatus != api.MatchPending || got.Evidence[len(got.Evidence)-1].ReviewedAt != nil {
		t.Fatalf("after review undo %+v", got)
	}
	// The review again, then a person reviews after it: refused.
	o.tool(kAI, "siapkan_tinjauan", map[string]any{"tugas": ref, "keputusan": "revisi", "alasan": "Logo kecil"}, &dr)
	o.run(kAI, dr.Draf.DraftID)
	got = o.task(kTok, b.ID)
	if c := o.call("POST", "/api/tasks/"+b.ID.String()+"/move", gTok, api.TaskMoveRequest{Progress: api.TaskTodo, ExpectedVersion: got.Version}, nil); c != 200 {
		t.Fatalf("move after revision = %d", c)
	}
	for _, a := range o.aiActions(kTok) {
		if a.Kind == "review" && a.UndoneAt == nil {
			if c, msg := o.errMsg("POST", "/api/me/ai-actions/"+a.ID.String()+"/undo", kTok, nil); c != 409 || !strings.Contains(msg, "sudah diubah") {
				t.Fatalf("undo changed review = %d %s", c, msg)
			}
		}
	}

	// 6 hours later (by the server's clock) nothing is active any more, and
	// the connection's Riwayat still has all.
	now = aiNow.Add(6*time.Hour + time.Minute)
	kTok = o.session("hu-kadiv@himasif.test")
	if acts := o.aiActions(kTok); len(acts) != 0 {
		t.Fatalf("active after 6 hours %+v", acts)
	}
	var conns api.List[api.AIConnection]
	o.call("GET", "/api/me/ai-connections", kTok, nil, &conns)
	var muse id.ID
	for _, c := range conns.Items {
		if c.Name == "Muse" {
			muse = c.ID
		}
	}
	var hist api.List[api.AIAction]
	if c := o.call("GET", "/api/me/ai-connections/"+muse.String()+"/actions", kTok, nil, &hist); c != 200 || len(hist.Items) != 4 || hist.Items[0].Active {
		t.Fatalf("riwayat = %d %+v", c, hist)
	}
	// The audit keeps the undo.
	if o.audits("ai.action_undo") != 3 {
		t.Fatalf("undo audits %d", o.audits("ai.action_undo"))
	}
}

var kLink = regexp.MustCompile(`https?://[^\s"]+/k/[A-Za-z0-9_-]+`)

// #125: "Selalu minta persetujuanku di Space" makes jalankan_draf refuse
// and answer a new /k/ link, which the member confirms on the page.
func TestAIConfirmInSpaceSwitch(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "cs-kadiv@himasif.test")
	gTok, _ := o.join(kTok, o.period.ID, "mediatek", "cs-galen@himasif.test", "Galen Uji")
	made := o.aiToken(kTok, "Muse", kadivScopes...)
	kAI := made.Token
	sid := o.spaceID(kTok, "division-mediatek")
	on := true
	var conn api.AIConnection
	if c := o.call("PATCH", "/api/me/ai-connections/"+made.Connection.ID.String(), gTok, api.AIConnectionUpdate{ConfirmInSpace: &on}, nil); c != 404 {
		t.Fatalf("other's switch = %d", c)
	}
	if c := o.call("PATCH", "/api/me/ai-connections/"+made.Connection.ID.String(), kAI, api.AIConnectionUpdate{ConfirmInSpace: &on}, nil); c != 401 {
		t.Fatalf("AI switches = %d", c)
	}
	if c := o.call("PATCH", "/api/me/ai-connections/"+made.Connection.ID.String(), kTok, api.AIConnectionUpdate{ConfirmInSpace: &on}, &conn); c != 200 || !conn.ConfirmInSpace {
		t.Fatalf("switch = %d %+v", c, conn)
	}
	var dr chatDraft
	tr := o.tool(kAI, "siapkan_tugas", map[string]any{"judul": "Feed", "hasil": "1 feed", "pic": "Galen", "tenggat": "2026-11-10"}, &dr)
	if dr.Draf.Konfirmasi != "space" || !strings.Contains(tr.Content[0].Text, "Tautan konfirmasi") || strings.Contains(tr.Content[0].Text, "Lanjut?") {
		t.Fatalf("siapkan with switch = %+v", tr)
	}
	tr = o.run(kAI, dr.Draf.DraftID)
	link := kLink.FindString(tr.Content[0].Text)
	if !tr.IsError || link == "" || !strings.Contains(tr.Content[0].Text, "Selalu minta persetujuanku di Space") {
		t.Fatalf("run with switch = %+v", tr)
	}
	if len(o.spaceTasks(kTok, sid)) != 0 || o.draftStatus(dr.Draf.ID) != "pending" {
		t.Fatal("run with switch made a task")
	}
	// The new link works; the one from siapkan_* does not any more.
	u, _ := url.Parse(link)
	kb := o.browser()
	html := kb.signIn(u.Path, "cs-kadiv@himasif.test")
	if !strings.Contains(html, "Feed") {
		t.Fatalf("page %s", html)
	}
	if c, done := kb.post(u.Path, url.Values{"csrf": {csrfOf(t, html)}, "action": {"setuju"}}); c != 200 || !strings.Contains(done, "Tugas dibuat") {
		t.Fatalf("confirm = %d", c)
	}
	old, _ := url.Parse(dr.Draf.Tautan)
	if c, html := kb.get(old.Path); c == 200 && strings.Contains(html, "Setuju, buat tugas") {
		t.Fatal("old link still works")
	}
	acts := o.aiActions(kTok)
	if len(acts) != 1 || acts[0].ConfirmedIn != "space" {
		t.Fatalf("actions %+v", acts)
	}
	// Off again: the chat way works.
	off := false
	o.call("PATCH", "/api/me/ai-connections/"+made.Connection.ID.String(), kTok, api.AIConnectionUpdate{ConfirmInSpace: &off}, &conn)
	o.tool(kAI, "siapkan_tugas", map[string]any{"judul": "Feed 2", "hasil": "1 feed", "pic": "Galen", "tenggat": "2026-11-10"}, &dr)
	if tr := o.run(kAI, dr.Draf.DraftID); tr.IsError {
		t.Fatalf("run after switching off = %+v", tr)
	}
	if len(o.spaceTasks(kTok, sid)) != 2 {
		t.Fatal("task not made after switching off")
	}
}

// errMsg is the message of a refused call.
func (o *org) errMsg(method, path, token string, body any) (int, string) {
	o.t.Helper()
	var er api.ErrorResponse
	c := o.call(method, path, token, body, &er)
	return c, er.Error.Message
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
