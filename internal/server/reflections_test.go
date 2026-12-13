package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

type storeQuerier = store.Querier

func userOf(o *reflOrg, uid id.ID) store.User {
	o.t.Helper()
	u, err := o.st.UserByID(context.Background(), uid)
	if err != nil {
		o.t.Fatal(err)
	}
	return u
}

// toolNames is the tools/list answer as JSON, to search names in.
func toolNames(res mcpResponse) string {
	b, _ := json.Marshal(res.Result)
	return string(b)
}

// The refleksi clock: Monday 2 November 2026, 10.00 WIB, in the pilot
// period.
var reflNow = time.Date(2026, 11, 2, 3, 0, 0, 0, time.UTC)

type reflOrg struct {
	*org
	kader, kaderKadiv, bph, medKadiv, med, hum, humKadiv string
	medID, humID                                         id.ID
}

func newReflOrg(t *testing.T) *reflOrg {
	o := &reflOrg{org: newOrg(t)}
	// The clock moves days ahead; sessions made now must outlive it.
	o.srv.cfg.SessionTTL = 60 * 24 * time.Hour
	now := reflNow
	o.srv.now = func() time.Time { return now }
	o.kaderKadiv, _ = o.kadiv("kader", "kader-kadiv@himasif.test")
	o.kader, _ = o.join(o.kaderKadiv, o.period.ID, "kader", "kader@himasif.test", "Kirana Kader")
	o.bph, _ = o.join(o.admin, o.period.ID, "bph", "bph@himasif.test", "Bayu BPH")
	o.medKadiv, _ = o.kadiv("mediatek", "med-kadiv@himasif.test")
	var acc api.InvitationAcceptResponse
	o.med, acc = o.join(o.medKadiv, o.period.ID, "mediatek", "med@himasif.test", "Mira Mediatek")
	o.medID = acc.User.ID
	o.humKadiv, _ = o.kadiv("humas", "hum-kadiv@himasif.test")
	o.hum, acc = o.join(o.humKadiv, o.period.ID, "humas", "hum@himasif.test", "Hana Humas")
	o.humID = acc.User.ID
	return o
}

func (o *reflOrg) setNow(t time.Time) { o.srv.now = func() time.Time { return t } }

func (o *reflOrg) openRound(tok, kind string, closes time.Time) api.ReflectionRound {
	o.t.Helper()
	var rd api.ReflectionRound
	if c := o.call("POST", "/api/periods/"+o.period.ID.String()+"/reflection-rounds", tok, api.ReflectionRoundRequest{Kind: kind, ClosesAt: closes}, &rd); c != 201 {
		o.t.Fatalf("open round = %d", c)
	}
	return rd
}

func answer(text string) api.ReflectionSubmit {
	return api.ReflectionSubmit{Answers: []api.ReflectionAnswer{{QuestionID: "q1", Text: text}, {QuestionID: "q2", Text: ""}}}
}

// Owner's decision (11 Dec 2026): a reflection is not anonymous and is read
// by Divisi Kaderisasi, BPH and the kadiv of the filler's division; the
// filler reads and changes their own while the round is open; nobody else.
func TestReflectionReaders(t *testing.T) {
	o := newReflOrg(t)
	rounds := "/api/periods/" + o.period.ID.String() + "/reflection-rounds"
	closes := reflNow.Add(7 * 24 * time.Hour)

	// Opening a round: Kaderisasi or BPH only.
	for _, tok := range []string{o.med, o.medKadiv, o.admin} {
		if c, _ := o.errCode("POST", rounds, tok, api.ReflectionRoundRequest{Kind: "awal", ClosesAt: closes}); c != 403 {
			t.Fatalf("non-manager opens a round = %d", c)
		}
	}
	rd := o.openRound(o.kader, "awal", closes)
	if !rd.Open || len(rd.Questions) != 3 || rd.Questions[0].ID != "q1" || !strings.Contains(rd.Title, "awal") {
		t.Fatalf("round %+v", rd)
	}
	if c, _ := o.errCode("POST", rounds, o.bph, api.ReflectionRoundRequest{Kind: "awal", ClosesAt: closes}); c != 409 {
		t.Fatalf("second awal = %d", c)
	}
	if c, _ := o.errCode("POST", rounds, o.bph, api.ReflectionRoundRequest{Kind: "akhir", ClosesAt: reflNow.Add(-time.Hour)}); c != 400 {
		t.Fatalf("deadline in the past = %d", c)
	}

	mine := "/api/reflection-rounds/" + rd.ID.String() + "/mine"
	var f api.Reflection
	if c := o.call("PUT", mine, o.med, answer("Khawatir bentrok dengan kuliah."), &f); c != 201 || len(f.Answers) != 1 || !f.Editable || f.Author.ID != o.medID {
		t.Fatalf("submit = %d %+v", c, f)
	}
	if c := o.call("PUT", mine, o.med, answer("Khawatir bentrok dengan UAS."), &f); c != 200 || f.Answers[0].Text != "Khawatir bentrok dengan UAS." {
		t.Fatalf("change own = %d %+v", c, f)
	}
	if c := o.call("PUT", mine, o.hum, answer("Semangat."), nil); c != 201 {
		t.Fatalf("humas submit = %d", c)
	}
	// Each reflection is also its writer's private note of kind refleksi
	// (#113), rewritten on change, one per round.
	var kind, vis, owner string
	var notes int
	if err := o.st.DB().QueryRow(context.Background(), `select count(*), min(n.kind), min(n.visibility), min(n.created_by::text)
		from reflections f join notes n on n.id=f.note_id where f.user_id=$1`, o.medID).Scan(&notes, &kind, &vis, &owner); err != nil {
		t.Fatal(err)
	}
	if notes != 1 || kind != api.NoteKindRefleksi || vis != api.NoteVisibilityPrivate || owner != o.medID.String() {
		t.Fatalf("reflection note: %d %q %q %q", notes, kind, vis, owner)
	}
	if c, _ := o.errCode("PUT", mine, o.med, api.ReflectionSubmit{Answers: []api.ReflectionAnswer{{QuestionID: "q9", Text: "x"}}}); c != 400 {
		t.Fatalf("unknown question = %d", c)
	}
	if c, _ := o.errCode("PUT", mine, o.admin, answer("x")); c != 404 {
		t.Fatalf("admin submits = %d", c)
	}

	// The filler sees their own in the overview; the notice says who reads it.
	var ov api.ReflectionOverview
	if c := o.call("GET", "/api/periods/"+o.period.ID.String()+"/reflections", o.med, nil, &ov); c != 200 || ov.CanRead || ov.CanManage ||
		len(ov.Rounds) != 1 || ov.Rounds[0].Mine == nil || ov.Rounds[0].Expected != 0 || ov.Notice != api.ReflectionNotice || ov.Kaderisasi == nil || ov.Kaderisasi.Slug != "kader" {
		t.Fatalf("member overview = %d %+v", c, ov)
	}

	list := "/api/reflection-rounds/" + rd.ID.String() + "/reflections"
	read := func(tok string) []string {
		t.Helper()
		var l api.List[api.Reflection]
		if c := o.call("GET", list, tok, nil, &l); c != 200 {
			t.Fatalf("read = %d", c)
		}
		names := []string{}
		for _, f := range l.Items {
			names = append(names, f.Author.DisplayName)
		}
		return names
	}
	for _, tok := range []string{o.kader, o.kaderKadiv, o.bph} {
		if got := read(tok); len(got) != 2 {
			t.Fatalf("kaderisasi/bph read %v", got)
		}
	}
	if got := read(o.medKadiv); len(got) != 1 || got[0] != "Mira Mediatek" {
		t.Fatalf("mediatek kadiv reads %v", got)
	}
	if got := read(o.humKadiv); len(got) != 1 || got[0] != "Hana Humas" {
		t.Fatalf("humas kadiv reads %v", got)
	}
	if c, _ := o.errCode("GET", list, o.med, nil); c != 403 {
		t.Fatalf("member reads others = %d", c)
	}
	if c, _ := o.errCode("GET", list, o.admin, nil); c != 404 {
		t.Fatalf("admin reads = %d", c)
	}

	// Recap: Kaderisasi sees everyone, a kadiv their division.
	var rc api.ReflectionRecap
	if c := o.call("GET", "/api/reflection-rounds/"+rd.ID.String()+"/recap", o.kader, nil, &rc); c != 200 || rc.Submitted != 2 || rc.Total != 7 {
		t.Fatalf("kader recap = %d %d/%d", c, rc.Submitted, rc.Total)
	}
	if rc.People[0].SubmittedAt != nil {
		t.Fatalf("recap lists those who have not filled first: %+v", rc.People[0])
	}
	if c := o.call("GET", "/api/reflection-rounds/"+rd.ID.String()+"/recap", o.medKadiv, nil, &rc); c != 200 || rc.Total != 2 || rc.Submitted != 1 {
		t.Fatalf("kadiv recap = %d %+v", c, rc)
	}

	// Closed: no more changes, still readable.
	o.setNow(closes.Add(time.Minute))
	if c, _ := o.errCode("PUT", mine, o.med, answer("terlambat")); c != 409 {
		t.Fatalf("change after close = %d", c)
	}
	if got := read(o.bph); len(got) != 2 {
		t.Fatalf("read after close %v", got)
	}

	// The admin moves Kaderisasi to Humas: Humas now reads all, Kader not.
	hid := o.div["humas"].ID
	if c, _ := o.errCode("PUT", "/api/reflection-settings", o.kader, api.ReflectionSettingsUpdate{KaderisasiDivisionID: &hid}); c != 403 {
		t.Fatalf("non-admin sets kaderisasi = %d", c)
	}
	var st api.ReflectionSettings
	if c := o.call("PUT", "/api/reflection-settings", o.admin, api.ReflectionSettingsUpdate{KaderisasiDivisionID: &hid}, &st); c != 200 || st.Kaderisasi == nil || st.Kaderisasi.ID != hid {
		t.Fatalf("set kaderisasi = %d %+v", c, st)
	}
	if got := read(o.hum); len(got) != 2 {
		t.Fatalf("new kaderisasi reads %v", got)
	}
	if c, _ := o.errCode("GET", list, o.kader, nil); c != 403 {
		t.Fatalf("old kaderisasi reads = %d", c)
	}
	if o.audits("reflection.submit") != 2 || o.audits("reflection.update") != 1 {
		t.Fatal("reflection audit")
	}
}

// Kaderisasi sets the questions; a new round starts with them; changing a
// round's deadline is a manager's.
func TestReflectionQuestionsAndDeadline(t *testing.T) {
	o := newReflOrg(t)
	qs := []api.ReflectionQuestion{{Text: "Beban terberat di mana?"}, {Text: "Apa yang harusnya berbeda?"}}
	if c, _ := o.errCode("PUT", "/api/reflection-settings", o.med, api.ReflectionSettingsUpdate{QuestionsAkhir: &qs}); c != 403 {
		t.Fatalf("member sets questions = %d", c)
	}
	var st api.ReflectionSettings
	if c := o.call("PUT", "/api/reflection-settings", o.kader, api.ReflectionSettingsUpdate{QuestionsAkhir: &qs}, &st); c != 200 || len(st.QuestionsAkhir) != 2 || st.QuestionsAkhir[1].ID != "q2" {
		t.Fatalf("questions = %d %+v", c, st)
	}
	rd := o.openRound(o.bph, "akhir", reflNow.Add(48*time.Hour))
	if len(rd.Questions) != 2 || rd.Questions[0].Text != "Beban terberat di mana?" {
		t.Fatalf("round questions %+v", rd.Questions)
	}
	later := reflNow.Add(96 * time.Hour)
	path := "/api/reflection-rounds/" + rd.ID.String()
	if c, _ := o.errCode("PATCH", path, o.medKadiv, api.ReflectionRoundUpdate{ClosesAt: &later}); c != 403 {
		t.Fatalf("kadiv moves deadline = %d", c)
	}
	if c := o.call("PATCH", path, o.kader, api.ReflectionRoundUpdate{ClosesAt: &later}, &rd); c != 200 || !rd.ClosesAt.Equal(later) {
		t.Fatalf("move deadline = %d %+v", c, rd)
	}
	o.setNow(reflNow.Add(time.Hour))
	if c := o.call("PATCH", path, o.kader, api.ReflectionRoundUpdate{CloseNow: true}, &rd); c != 200 || rd.Open {
		t.Fatalf("close now = %d %+v", c, rd)
	}
}

// Reminders, on a fake clock: everyone hears when a round opens; the day
// before the deadline only those who have not filled.
func TestReflectionReminders(t *testing.T) {
	o := newReflOrg(t)
	ctx := context.Background()
	closes := reflNow.Add(5 * 24 * time.Hour)
	rd := o.openRound(o.kader, "awal", closes)
	recipients := func(stage string) map[id.ID]bool {
		t.Helper()
		rows, err := o.st.DB().Query(ctx, `select d.recipient_id from delivery_recipients d join delivery_events e on e.id=d.event_id
			where e.source_kind='reflection' and e.source_id=$1 and e.event_key like '%:'||$2 and d.channel='device'`, rd.ID, stage)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[id.ID]bool{}
		for rows.Next() {
			var u id.ID
			rows.Scan(&u)
			out[u] = true
		}
		return out
	}
	o.setNow(reflNow.Add(time.Minute))
	if err := o.srv.schedule(ctx); err != nil {
		t.Fatal(err)
	}
	opened := recipients("open")
	if !opened[o.medID] || !opened[o.humID] || len(opened) != 7 {
		t.Fatalf("open reminder to %d members", len(opened))
	}
	if len(recipients("h-1")) != 0 {
		t.Fatal("h-1 sent early")
	}
	if c := o.call("PUT", "/api/reflection-rounds/"+rd.ID.String()+"/mine", o.med, answer("sudah"), nil); c != 201 {
		t.Fatalf("submit = %d", c)
	}
	o.setNow(closes.Add(-24*time.Hour + time.Minute))
	if err := o.srv.schedule(ctx); err != nil {
		t.Fatal(err)
	}
	h1 := recipients("h-1")
	if h1[o.medID] || !h1[o.humID] {
		t.Fatalf("h-1 reminder: mediatek %v humas %v", h1[o.medID], h1[o.humID])
	}
	// Scheduling again sends nothing twice.
	if err := o.srv.schedule(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	o.st.DB().QueryRow(ctx, `select count(*) from delivery_events where source_kind='reflection'`).Scan(&n)
	if n != 2 {
		t.Fatalf("%d reflection events", n)
	}
	// The reminder shows to one who has not filled, not to one who has.
	d := api.Delivery{SourceKind: "reflection", SourceID: rd.ID}
	if err := o.st.Tx(ctx, func(q storeQuerier) error {
		if !o.srv.deliveryVisible(ctx, q, &principal{User: userOf(o, o.humID)}, d) || o.srv.deliveryVisible(ctx, q, &principal{User: userOf(o, o.medID)}, d) {
			t.Fatal("reflection delivery visibility")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// MCP: isi_refleksi always says who reads the answer; putaran_refleksi_aktif
// lists open rounds; baca_refleksi only for readers.
func TestReflectionMCPTools(t *testing.T) {
	o := newReflOrg(t)
	rd := o.openRound(o.kader, "awal", reflNow.Add(72*time.Hour))
	tok := o.aiToken(o.med, "Muse", api.ScopeReflectionsWrite, api.ScopeReflectionsRead).Token

	var open struct {
		Putaran []map[string]any `json:"putaran"`
	}
	res := o.tool(tok, "putaran_refleksi_aktif", map[string]any{}, &open)
	if res.IsError || len(open.Putaran) != 1 || open.Putaran[0]["sudahDiisi"] != false || !strings.Contains(res.Content[0].Text, api.ReflectionNotice) {
		t.Fatalf("putaran_refleksi_aktif %+v %+v", res, open)
	}
	if want := "5 Nov 2026 · 10.00 WIB"; open.Putaran[0]["tenggatTeks"] != want || !strings.Contains(res.Content[0].Text, want) {
		t.Fatalf("tenggat %v, want %q: %s", open.Putaran[0]["tenggatTeks"], want, res.Content[0].Text)
	}
	var out struct {
		Pemberitahuan string   `json:"pemberitahuan"`
		Anonim        bool     `json:"anonim"`
		Baru          bool     `json:"baru"`
		Pembaca       []string `json:"pembaca"`
	}
	res = o.tool(tok, "isi_refleksi", map[string]any{"jawaban": []map[string]any{{"pertanyaan": "q1", "teks": "Agak khawatir soal mankep."}}}, &out)
	if res.IsError || !strings.HasPrefix(res.Content[0].Text, api.ReflectionNotice) || out.Pemberitahuan != api.ReflectionNotice || out.Anonim || !out.Baru || len(out.Pembaca) != 3 {
		t.Fatalf("isi_refleksi %+v %+v", res, out)
	}
	for _, want := range []string{"Kaderisasi", "kadiv", "BPH", "tidak anonim"} {
		if !strings.Contains(res.Content[0].Text, want) {
			t.Fatalf("notice misses %q: %s", want, res.Content[0].Text)
		}
	}
	var via string
	o.st.DB().QueryRow(context.Background(), `select via from reflections where round_id=$1`, rd.ID).Scan(&via)
	if via != "Muse" {
		t.Fatalf("via = %q", via)
	}
	// A member's AI cannot read others' reflections.
	if res := o.tool(tok, "baca_refleksi", map[string]any{}, nil); !res.IsError || !strings.Contains(res.Content[0].Text, "Kaderisasi") {
		t.Fatalf("member baca_refleksi %+v", res)
	}
	// Without reflections:read the tool is not even listed.
	w := o.aiToken(o.hum, "Muse", api.ScopeReflectionsWrite).Token
	_, lst, _ := o.mcpCall(w, nil, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	if s := toolNames(lst); !strings.Contains(s, "isi_refleksi") || strings.Contains(s, "baca_refleksi") || strings.Contains(s, "lihat_list") {
		t.Fatalf("tools for reflections:write = %s", s)
	}
	ktok := o.aiToken(o.kader, "Claude", api.ScopeReflectionsRead).Token
	var read struct {
		Refleksi []map[string]any `json:"refleksi"`
	}
	if res := o.tool(ktok, "baca_refleksi", map[string]any{"putaran": "awal"}, &read); res.IsError || len(read.Refleksi) != 1 || read.Refleksi[0]["nama"] != "Mira Mediatek" {
		t.Fatalf("kader baca_refleksi %+v %+v", res, read)
	}
	// After the deadline the AI is told the round is closed.
	o.setNow(reflNow.Add(73 * time.Hour))
	if res := o.tool(tok, "isi_refleksi", map[string]any{"jawaban": []map[string]any{{"pertanyaan": "q1", "teks": "x"}}}, nil); !res.IsError {
		t.Fatal("isi_refleksi after close")
	}
}

// A round's deadline in MCP messages uses Indonesian month names, as the UI
// does: "13 Des", never "13 Dec" (E2E finding on spacedev db4c0fc).
func TestReflWhenIndonesian(t *testing.T) {
	at := time.Date(2026, 12, 13, 16, 0, 0, 0, time.UTC)
	if got, want := reflWhen(at, "Asia/Jakarta"), "13 Des 2026 · 23.00 WIB"; got != want {
		t.Fatalf("reflWhen = %q, want %q", got, want)
	}
	if got := reflWhen(at, ""); got != "13 Des 2026 · 23.00 WIB" {
		t.Fatalf("reflWhen without zone = %q", got)
	}
}
