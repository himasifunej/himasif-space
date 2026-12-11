package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

var kadivScopes = []string{api.ScopeTasksRead, api.ScopeTasksWrite, api.ScopeTasksReview, api.ScopePingSend, api.ScopeMembersRead, api.ScopeMonitorRead, api.ScopeTasksEvidence}

type draftResult struct {
	Draf struct {
		ID        string            `json:"id"`
		Ringkasan string            `json:"ringkasan"`
		Tautan    string            `json:"tautanKonfirmasi"`
		Pratinjau []api.AIDraftLine `json:"pratinjau"`
	} `json:"draf"`
	Valid        int    `json:"valid"`
	Dilewati     int    `json:"dilewati"`
	TautanUnggah string `json:"tautanUnggah"`
}

// page is a browser on the server's own pages: it keeps cookies.
type page struct {
	o *org
	c *http.Client
}

func (o *org) browser() *page {
	jar, _ := cookiejar.New(nil)
	return &page{o: o, c: &http.Client{Jar: jar}}
}

var csrfRE = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

func (b *page) get(path string) (int, string) {
	b.o.t.Helper()
	resp, err := b.c.Get(b.o.url + path)
	if err != nil {
		b.o.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func (b *page) post(path string, form url.Values) (int, string) {
	b.o.t.Helper()
	resp, err := b.c.PostForm(b.o.url+path, form)
	if err != nil {
		b.o.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func csrfOf(t *testing.T, html string) string {
	t.Helper()
	m := csrfRE.FindStringSubmatch(html)
	if m == nil {
		t.Fatalf("no csrf in %s", html)
	}
	return m[1]
}

// signIn signs the browser in on the page of path with the page's form.
func (b *page) signIn(path, email string) string {
	b.o.t.Helper()
	_, html := b.get(path)
	c, html := b.post(path, url.Values{"csrf": {csrfOf(b.o.t, html)}, "action": {"masuk"}, "email": {email}, "password": {"kata-sandi-anggota"}})
	// The page after signing in says what the draft is to this account:
	// its preview (200), not theirs (404), expired (410).
	if c >= 500 || strings.Contains(html, "Masuk untuk melihat draf") {
		b.o.t.Fatalf("sign in %s = %d %s", email, c, html)
	}
	return html
}

func linkPath(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(u.Path, "/k/") && !strings.HasPrefix(u.Path, "/unggah/") {
		t.Fatalf("link %q", link)
	}
	return u.Path
}

func (o *org) draftStatus(did string) string {
	var st string
	if err := o.st.DB().QueryRow(context.Background(), `select status from ai_drafts where id = $1`, did).Scan(&st); err != nil {
		o.t.Fatal(err)
	}
	return st
}

func (o *org) spaceTasks(tok string, sid id.ID) []api.Task {
	var l api.List[api.Task]
	if c := o.call("GET", "/api/spaces/"+sid.String()+"/tasks", tok, nil, &l); c != 200 {
		o.t.Fatalf("list tasks = %d", c)
	}
	return l.Items
}

// Note §12: the kadiv's AI prepares tasks from a spreadsheet screenshot as
// a draft; broken rows are marked and skipped; nothing is made until the
// kadiv confirms in their own Space session; a member's AI cannot import.
func TestAIKadivImportDraftConfirm(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "kd-kadiv@himasif.test")
	gTok, _ := o.join(kTok, o.period.ID, "mediatek", "kd-galen@himasif.test", "Galen Uji")
	o.join(kTok, o.period.ID, "mediatek", "kd-sari1@himasif.test", "Sari Dewi")
	o.join(kTok, o.period.ID, "mediatek", "kd-sari2@himasif.test", "Sari Lestari")
	kAI := o.aiToken(kTok, "Muse", kadivScopes...).Token
	gAI := o.aiToken(gTok, "Muse", kadivScopes...).Token
	sid := o.spaceID(kTok, "division-mediatek")

	// tools/list shows the kadiv tools only to a token with their scopes.
	_, res, _ := o.mcpCall(kAI, nil, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	b, _ := json.Marshal(res.Result)
	for _, name := range []string{"siapkan_tugas_banyak", "siapkan_ping", "rekap_setoran", "siapkan_tinjauan", "siapkan_setor_bukti", "ringkasan_divisi", "daftar_anggota"} {
		if !strings.Contains(string(b), `"`+name+`"`) {
			t.Fatalf("tools/list misses %s", name)
		}
	}
	rOnly := o.aiToken(kTok, "Lain", api.ScopeRemindersRead).Token
	_, res, _ = o.mcpCall(rOnly, nil, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	if b, _ := json.Marshal(res.Result); strings.Contains(string(b), "siapkan_") {
		t.Fatalf("reminders-only token lists kadiv tools: %s", b)
	}

	rows := []map[string]any{
		{"judul": "Desain feed Hari Ibu", "hasil": "3 slide", "pic": "Galen", "tenggat": "2026-11-10"},
		{"judul": "Edit reels", "pic": "Budi", "tenggat": "2026-11-11"},
		{"judul": "Poster", "pic": "Sari", "tenggat": "2026-11-12"},
		{"judul": "Caption", "pic": "Sari Dewi", "tenggat": "31-02-2026"},
		{"judul": "Arsip", "pic": "Sari Lestari", "tenggat": "2026-10-01"},
	}
	// A member's AI cannot import tasks, and no draft is kept.
	tr := o.tool(gAI, "siapkan_tugas_banyak", map[string]any{"baris": rows}, nil)
	if !tr.IsError || !strings.Contains(tr.Content[0].Text, "tidak berhak membuat tugas") {
		t.Fatalf("member import = %+v", tr)
	}
	var n int
	o.st.DB().QueryRow(context.Background(), `select count(*) from ai_drafts`).Scan(&n)
	if n != 0 {
		t.Fatalf("member import kept %d drafts", n)
	}
	// A board the kadiv does not have is named once, without a double full
	// stop and without the member's line about not making tasks.
	tr = o.tool(kAI, "siapkan_tugas_banyak", map[string]any{"baris": []map[string]any{{"judul": "X", "pic": "Galen", "tenggat": "2026-11-10", "board": "Tidak Ada"}}}, nil)
	if msg := tr.Content[0].Text; !tr.IsError || strings.Contains(msg, "..") || strings.Contains(msg, "Anggota tidak membuat tugas") || !strings.Contains(msg, "tidak ditemukan") {
		t.Fatalf("unknown board = %+v", tr)
	}
	// The member is told that members do not make tasks.
	if tr := o.tool(gAI, "siapkan_tugas_banyak", map[string]any{"baris": rows}, nil); !strings.Contains(tr.Content[0].Text, "Anggota tidak membuat tugas") || strings.Contains(tr.Content[0].Text, "..") {
		t.Fatalf("member refusal = %+v", tr)
	}
	// More than 30 rows are refused.
	many := []map[string]any{}
	for range 31 {
		many = append(many, rows[0])
	}
	if tr := o.tool(kAI, "siapkan_tugas_banyak", map[string]any{"baris": many}, nil); !tr.IsError {
		t.Fatal("31 rows accepted")
	}

	var dr draftResult
	if tr := o.tool(kAI, "siapkan_tugas_banyak", map[string]any{"baris": rows}, &dr); tr.IsError {
		t.Fatalf("import = %+v", tr)
	}
	if dr.Valid != 1 || dr.Dilewati != 4 || len(dr.Draf.Pratinjau) != 5 {
		t.Fatalf("import result %+v", dr)
	}
	want := []string{"", "tidak ditemukan", "ambigu", "tidak valid", "sudah lewat"}
	for i, w := range want {
		inv := dr.Draf.Pratinjau[i].Invalid
		if (w == "") != (inv == "") || !strings.Contains(inv, w) {
			t.Fatalf("row %d invalid %q, want %q", i, inv, w)
		}
	}
	if len(o.spaceTasks(kTok, sid)) != 0 {
		t.Fatal("a task was made before confirmation")
	}
	path := linkPath(t, dr.Draf.Tautan)

	// Not signed in: the page asks to sign in and shows nothing of the draft.
	anon := o.browser()
	if c, html := anon.get(path); c != 200 || !strings.Contains(html, "Masuk untuk melihat draf") || strings.Contains(html, "Desain feed") {
		t.Fatalf("anonymous page = %d", c)
	}
	// Someone else (Galen) sees that it is not theirs, and cannot decide it.
	other := o.browser()
	html := other.signIn(path, "kd-galen@himasif.test")
	if !strings.Contains(html, "bukan milik akunmu") || strings.Contains(html, "Desain feed") {
		t.Fatalf("other's page: %s", html)
	}
	if c, _ := other.post(path, url.Values{"csrf": {csrfOf(t, html+`name="csrf" value="x"`)}, "action": {"setuju"}}); c != 404 {
		t.Fatalf("other confirms = %d", c)
	}
	var g map[string]any
	_ = g
	if c := o.call("POST", "/api/me/ai-drafts/"+dr.Draf.ID+"/decide", gTok, api.AIDraftDecision{Action: "setuju"}, nil); c != 404 {
		t.Fatalf("other confirms by API = %d", c)
	}
	// An AI token cannot decide.
	if c := o.call("POST", "/api/me/ai-drafts/"+dr.Draf.ID+"/decide", kAI, api.AIDraftDecision{Action: "setuju"}, nil); c != 401 {
		t.Fatalf("AI token decides = %d", c)
	}
	if o.draftStatus(dr.Draf.ID) != "pending" {
		t.Fatal("draft decided by someone else")
	}

	// The kadiv: the preview with skipped rows marked; a form without CSRF
	// is refused; Setuju makes the one valid task.
	kb := o.browser()
	html = kb.signIn(path, "kd-kadiv@himasif.test")
	for _, s := range []string{"Galen Uji", "Desain feed Hari Ibu", "Dilewati", "ambigu", "Setuju, buat tugas", "Disiapkan Muse"} {
		if !strings.Contains(html, s) {
			t.Fatalf("preview misses %q", s)
		}
	}
	if c, _ := kb.post(path, url.Values{"action": {"setuju"}}); c != 403 {
		t.Fatalf("no csrf = %d", c)
	}
	c, done := kb.post(path, url.Values{"csrf": {csrfOf(t, html)}, "action": {"setuju"}})
	if c != 200 || !strings.Contains(done, "Tugas dibuat") {
		t.Fatalf("confirm = %d %s", c, done)
	}
	tasks := o.spaceTasks(kTok, sid)
	if len(tasks) != 1 || tasks[0].Title != "Desain feed Hari Ibu" || tasks[0].Assignee.DisplayName != "Galen Uji" || tasks[0].ExpectedOutput != "3 slide" ||
		tasks[0].DeadlineDate == nil || tasks[0].DeadlineDate.String() != "2026-11-10" {
		t.Fatalf("tasks %+v", tasks)
	}
	// Audited as the kadiv's own action, confirmed from Muse's draft.
	var after string
	o.st.DB().QueryRow(context.Background(), `select after::text from audit_events where action = 'task.create' order by occurred_at desc limit 1`).Scan(&after)
	if !strings.Contains(after, `"confirmedDraft": "`+dr.Draf.ID) || !strings.Contains(after, `"via": "Muse"`) {
		t.Fatalf("task.create audit %s", after)
	}
	// A second press does nothing more.
	if c, html := kb.post(path, url.Values{"csrf": {csrfOf(t, html)}, "action": {"setuju"}}); c == 200 && strings.Contains(html, "Tugas dibuat: \"Desain") && len(o.spaceTasks(kTok, sid)) != 1 {
		t.Fatalf("confirmed twice")
	}
	if len(o.spaceTasks(kTok, sid)) != 1 {
		t.Fatal("second confirmation made another task")
	}
	if _, html := kb.get(path); !strings.Contains(html, "sudah disetujui") {
		t.Fatalf("settled page: %s", html)
	}

	// Rekap: Galen has one task not submitted.
	var rk struct {
		Rekap []aiRecap `json:"rekap"`
	}
	o.tool(kAI, "rekap_setoran", map[string]any{"sampai": "2026-11-30"}, &rk)
	if len(rk.Rekap) != 1 || rk.Rekap[0].Nama != "Galen Uji" || rk.Rekap[0].BelumSetor != 1 {
		t.Fatalf("rekap %+v", rk)
	}
	// daftar_anggota gives names, no NIM or email.
	var am struct {
		Anggota []aiPerson `json:"anggota"`
	}
	tr = o.tool(kAI, "daftar_anggota", map[string]any{"board": "Mediatek"}, &am)
	if len(am.Anggota) != 4 || strings.Contains(tr.Content[0].Text, "@himasif.test") {
		t.Fatalf("anggota %+v", am)
	}
}

// A draft lasts 24 hours; after that it is neither listed nor confirmed.
// Ping and evidence drafts run Space's own handlers as the member; the
// review needs a reason for a revision; a photo comes through a one-time
// upload link.
func TestAIKadivPingEvidenceReview(t *testing.T) {
	o := newOrg(t)
	now := aiNow
	o.srv.now = func() time.Time { return now }
	o.srv.cfg.AttachmentDir = t.TempDir()
	if err := os.Chmod(o.srv.cfg.AttachmentDir, 0o700); err != nil {
		t.Fatal(err)
	}
	kTok, _ := o.kadiv("mediatek", "kp-kadiv@himasif.test")
	gTok, gAcc := o.join(kTok, o.period.ID, "mediatek", "kp-galen@himasif.test", "Galen Uji")
	kAI := o.aiToken(kTok, "Muse", kadivScopes...).Token
	gAI := o.aiToken(gTok, "Muse", kadivScopes...).Token
	sid := o.spaceID(kTok, "division-mediatek")

	// A member's AI cannot prepare a ping (no ping.send).
	if tr := o.tool(gAI, "siapkan_ping", map[string]any{"kepada": []string{"Kadiv"}}, nil); !tr.IsError {
		t.Fatal("member prepared a ping")
	}
	// Expiry.
	var dr draftResult
	if tr := o.tool(kAI, "siapkan_ping", map[string]any{"kepada": []string{"Galen"}, "pesan": "Cek tugas ya"}, &dr); tr.IsError {
		t.Fatalf("ping = %+v", tr)
	}
	var list api.List[api.AIDraft]
	o.call("GET", "/api/me/ai-drafts", kTok, nil, &list)
	if len(list.Items) != 1 || list.Items[0].Kind != "ping" || list.Items[0].Via != "Muse" {
		t.Fatalf("drafts %+v", list)
	}
	// 25 hours later (the draft is aged in the database: sessions of the
	// test last an hour).
	if _, err := o.st.DB().Exec(context.Background(), `update ai_drafts set created_at = created_at - interval '25 hours', expires_at = expires_at - interval '25 hours'`); err != nil {
		t.Fatal(err)
	}
	list = api.List[api.AIDraft]{}
	if c := o.call("GET", "/api/me/ai-drafts", kTok, nil, &list); c != 200 {
		t.Fatalf("list = %d", c)
	}
	if len(list.Items) != 0 {
		t.Fatalf("expired draft listed %+v", list)
	}
	if c := o.call("POST", "/api/me/ai-drafts/"+dr.Draf.ID+"/decide", kTok, api.AIDraftDecision{Action: "setuju"}, nil); c != 410 {
		t.Fatalf("expired confirm = %d", c)
	}
	kb := o.browser()
	if html := kb.signIn(linkPath(t, dr.Draf.Tautan), "kp-kadiv@himasif.test"); !strings.Contains(html, "kedaluwarsa") {
		t.Fatalf("expired page: %s", html)
	}

	// Ping confirmed from Untukku (the app's session).
	o.tool(kAI, "siapkan_ping", map[string]any{"kepada": []string{"Galen Uji"}, "pesan": "Cek tugas ya", "kanal": []string{"device"}}, &dr)
	var out api.AIDraftOutcome
	if c := o.call("POST", "/api/me/ai-drafts/"+dr.Draf.ID+"/decide", kTok, api.AIDraftDecision{Action: "setuju"}, &out); c != 200 || out.Done != 1 {
		t.Fatalf("ping confirm = %d %+v", c, out)
	}
	var pings api.List[api.PingRecord]
	o.call("GET", "/api/spaces/"+sid.String()+"/pings", kTok, nil, &pings)
	if len(pings.Items) != 1 || pings.Items[0].Message != "Cek tugas ya" {
		t.Fatalf("pings %+v", pings)
	}
	// Tolak runs nothing.
	o.tool(kAI, "siapkan_ping", map[string]any{"kepada": []string{"Galen Uji"}}, &dr)
	o.call("POST", "/api/me/ai-drafts/"+dr.Draf.ID+"/decide", kTok, api.AIDraftDecision{Action: "tolak"}, &out)
	o.call("GET", "/api/spaces/"+sid.String()+"/pings", kTok, nil, &pings)
	if out.Draft.Status != "rejected" || len(pings.Items) != 1 {
		t.Fatalf("rejected ping ran: %+v %d", out, len(pings.Items))
	}

	// A task for Galen.
	dl := mustDate(t, "2026-11-20")
	var task api.Task
	if c := o.call("POST", "/api/spaces/"+sid.String()+"/tasks", kTok, api.TaskWriteRequest{OwnerDivisionID: o.div["mediatek"].ID, SpaceIDs: []id.ID{sid},
		Title: "Feed wisuda", ExpectedOutput: "1 feed", AssigneeID: gAcc.User.ID, DeadlineDate: &dl}, &task); c != 201 {
		t.Fatalf("task = %d", c)
	}
	ref := "T-" + task.ID.String()
	// The kadiv's AI cannot submit evidence for a task the kadiv does not hold.
	if tr := o.tool(kAI, "siapkan_setor_bukti", map[string]any{"tugas": ref, "tautan": "https://drive.example/x"}, nil); !tr.IsError {
		t.Fatal("kadiv submitted evidence for Galen's task")
	}
	// Galen's AI: link + photo through the upload link.
	if tr := o.tool(gAI, "siapkan_setor_bukti", map[string]any{"tugas": ref, "tautan": "https://drive.example/feed", "foto": true}, &dr); tr.IsError || dr.TautanUnggah == "" {
		t.Fatalf("evidence = %+v %+v", tr, dr)
	}
	up := linkPath(t, dr.TautanUnggah)
	put := func(body []byte) int {
		req, _ := http.NewRequest("PUT", o.url+up+"?name=feed.png", bytes.NewReader(body))
		req.Header.Set("Content-Type", "image/png")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode >= 400 {
			t.Logf("upload answer %d: %s", resp.StatusCode, b)
		}
		return resp.StatusCode
	}
	if c := put([]byte("<html>not an image</html>")); c != 415 {
		t.Fatalf("non-image upload = %d", c)
	}
	png := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), bytes.Repeat([]byte{0}, 64)...)
	if c := put(png); c != 201 {
		t.Fatalf("upload = %d", c)
	}
	if c := put(png); c != 410 {
		t.Fatalf("second upload = %d", c)
	}
	if c := o.call("POST", "/api/me/ai-drafts/"+dr.Draf.ID+"/decide", gTok, api.AIDraftDecision{Action: "setuju"}, &out); c != 200 || out.Done != 1 {
		t.Fatalf("evidence confirm = %d %+v", c, out)
	}
	o.call("GET", "/api/tasks/"+task.ID.String(), kTok, nil, &task)
	if task.Progress != api.TaskSubmitted || len(task.Evidence) != 1 || task.Evidence[0].URL != "https://drive.example/feed" || len(task.Evidence[0].Files) != 1 {
		t.Fatalf("task after evidence %+v", task)
	}

	// Review: listed, revision needs a reason, then confirmed.
	var pr struct {
		Items []aiReviewItem `json:"perluTinjauan"`
	}
	o.tool(kAI, "daftar_perlu_tinjauan", map[string]any{}, &pr)
	if len(pr.Items) != 1 || pr.Items[0].Tugas != ref {
		t.Fatalf("perlu tinjauan %+v", pr)
	}
	if tr := o.tool(kAI, "siapkan_tinjauan", map[string]any{"tugas": ref, "keputusan": "revisi"}, nil); !tr.IsError {
		t.Fatal("revision without reason")
	}
	if tr := o.tool(gAI, "siapkan_tinjauan", map[string]any{"tugas": ref, "keputusan": "acc"}, nil); !tr.IsError {
		t.Fatal("member prepared a review")
	}
	o.tool(kAI, "siapkan_tinjauan", map[string]any{"tugas": ref, "keputusan": "revisi", "alasan": "Logo terlalu kecil"}, &dr)
	if c := o.call("POST", "/api/me/ai-drafts/"+dr.Draf.ID+"/decide", kTok, api.AIDraftDecision{Action: "setuju"}, &out); c != 200 || out.Done != 1 {
		t.Fatalf("review confirm = %d %+v", c, out)
	}
	o.call("GET", "/api/tasks/"+task.ID.String(), kTok, nil, &task)
	if task.Evidence[0].MatchStatus != api.MatchRejected || task.Evidence[0].ReviewReason != "Logo terlalu kecil" {
		t.Fatalf("review %+v", task.Evidence[0])
	}
	var rk struct {
		Rekap []aiRecap `json:"rekap"`
	}
	o.tool(kAI, "rekap_setoran", map[string]any{}, &rk)
	if len(rk.Rekap) != 1 || rk.Rekap[0].PerluRevisi != 1 {
		t.Fatalf("rekap %+v", rk)
	}

	// ringkasan_divisi only for a monitor.
	if tr := o.tool(kAI, "ringkasan_divisi", map[string]any{}, nil); !tr.IsError {
		t.Fatal("non-monitor read the BPH summary")
	}
	bTok, bAcc := o.join(o.admin, o.period.ID, "bph", "kp-bph@himasif.test", "Bendahara Uji")
	if c := o.call("POST", "/api/periods/"+o.period.ID.String()+"/monitors", o.admin, api.MonitorGrantRequest{UserID: bAcc.User.ID}, nil); c != 201 && c != 200 {
		t.Fatalf("grant monitor = %d", c)
	}
	bAI := o.aiToken(bTok, "Muse", api.ScopeMonitorRead).Token
	var sum struct {
		Space []map[string]any `json:"space"`
	}
	if tr := o.tool(bAI, "ringkasan_divisi", map[string]any{}, &sum); tr.IsError || len(sum.Space) == 0 || !strings.Contains(tr.Content[0].Text, "Mediatek") {
		t.Fatalf("ringkasan = %+v %+v", tr, sum)
	}
}

func mustDate(t *testing.T, s string) timeutil.Date {
	t.Helper()
	d, err := timeutil.ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
