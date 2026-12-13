package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
)

// #132: BPH fills the period's nama jargon; Pengetahuan and the AI brief
// name the board after it.
func TestPeriodJargon(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	if o.period.Status != api.PeriodActive {
		if c := o.call("POST", "/api/periods/"+o.period.ID.String()+"/activate", o.admin, nil, nil); c != 200 {
			t.Fatalf("activate = %d", c)
		}
	}
	bTok, _ := o.kadiv("bph", "jg-ketum@himasif.test")
	sekre, _ := o.join(bTok, o.period.ID, "bph", "jg-sekre@himasif.test", "Sekretaris Uji")
	kTok, _ := o.kadiv("humas", "jg-kadiv@himasif.test")
	path := "/api/periods/" + o.period.ID.String() + "/jargon"

	var k api.Knowledge
	if o.call("GET", "/api/knowledge", kTok, nil, &k); k.Board != "" {
		t.Fatalf("board before jargon = %q", k.Board)
	}
	for _, tok := range []string{kTok, o.admin} {
		if c, _ := o.errCode("PUT", path, tok, api.PeriodJargonUpdate{Jargon: "Bukan BPH"}); c != 403 {
			t.Fatalf("non-BPH jargon = %d", c)
		}
	}
	if c, _ := o.errCode("PUT", path, bTok, api.PeriodJargonUpdate{Jargon: strings.Repeat("a", 81)}); c != 400 {
		t.Fatalf("long jargon = %d", c)
	}
	var p api.Period
	if c := o.call("PUT", path, sekre, api.PeriodJargonUpdate{Jargon: "  Astra   Viva Viva Fortis "}, &p); c != 200 || p.Jargon != "Astra Viva Viva Fortis" {
		t.Fatalf("set jargon = %d %+v", c, p)
	}
	var ps api.List[api.Period]
	o.call("GET", "/api/periods", kTok, nil, &ps)
	if ps.Items[0].Jargon != "Astra Viva Viva Fortis" {
		t.Fatalf("periods %+v", ps.Items)
	}
	want := "HIMASIF Astra Viva Viva Fortis " + o.period.Label
	if o.call("GET", "/api/knowledge", kTok, nil, &k); k.Board != want {
		t.Fatalf("board = %q", k.Board)
	}
	ai := o.aiToken(kTok, "Muse", api.ScopeKnowledgeRead, api.ScopeRemindersRead).Token
	for _, uri := range []string{resKnowledge, resBrief} {
		r, e := o.rpc(ai, "2025-06-18", "resources/read", map[string]any{"uri": uri})
		if e != nil {
			t.Fatalf("read %s %+v", uri, e)
		}
		cs, _ := r["contents"].([]any)
		c0, _ := cs[0].(map[string]any)
		if s, _ := c0["text"].(string); !strings.Contains(s, "Kepengurusan yang berjalan: "+want) {
			t.Fatalf("%s without the board:\n%.600s", uri, s)
		}
	}

	// Cleared, then refused once the period is closed.
	var cleared api.Period
	if c := o.call("PUT", path, bTok, api.PeriodJargonUpdate{}, &cleared); c != 200 || cleared.Jargon != "" || cleared.ID != o.period.ID {
		t.Fatalf("clear = %d %+v", c, cleared)
	}
	if c := o.call("POST", "/api/periods/"+o.period.ID.String()+"/close", o.admin, nil, nil); c != 200 {
		t.Fatalf("close = %d", c)
	}
	if c, code := o.errCode("PUT", path, bTok, api.PeriodJargonUpdate{Jargon: "Terlambat"}); c != 409 || code != api.CodePeriodClosed {
		t.Fatalf("closed jargon = %d %s", c, code)
	}
}

// "Nanti saja" keeps the time of its latest press, unlike other marks.
func TestJargonLaterMark(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	bTok, uid := o.kadiv("bph", "jl-ketum@himasif.test")
	// An earlier press, a week ago, and the welcome seen then.
	week := aiNow.Add(-7 * 24 * time.Hour)
	for _, key := range []string{api.OnboardJargonLater, api.OnboardWelcome} {
		if err := o.st.SetOnboardingMark(context.Background(), o.st.DB(), uid, key, false, week); err != nil {
			t.Fatal(err)
		}
	}
	var out api.Onboarding
	for _, key := range []string{api.OnboardJargonLater, api.OnboardWelcome} {
		if c := o.call("POST", "/api/me/onboarding", bTok, api.OnboardingMark{Key: key}, &out); c != 200 {
			t.Fatalf("mark %s = %d", key, c)
		}
	}
	if !out.Marks[api.OnboardJargonLater].Equal(aiNow) || !out.Marks[api.OnboardWelcome].Equal(week) {
		t.Fatalf("marks %v", out.Marks)
	}
}

// A new knowledge_seed.md reaches a page nobody edited, once; a page BPH
// or a kadiv saved keeps its text.
func TestKnowledgeSeedUpgrade(t *testing.T) {
	ctx := context.Background()
	for _, edited := range []bool{false, true} {
		o := newOrg(t)
		o.srv.now = func() time.Time { return aiNow }
		kTok, _ := o.kadiv("humas", "su-kadiv@himasif.test")
		db := o.st.DB()
		if _, err := db.Exec(ctx, `insert into knowledge_versions (version, body, summary, source, created_at)
			values (1, '# Pengetahuan HIMASIF lama', 'Isi awal dari Space', 'seed', $1)`, aiNow); err != nil {
			t.Fatal(err)
		}
		if edited {
			// Saving through the API would read the page, which upgrades
			// it first; the edit made before this release is written as
			// the database would hold it.
			if _, err := db.Exec(ctx, `insert into knowledge_versions (version, body, summary, source, created_by, created_at)
				select 2, 'Disunting BPH', 'uji', 'app', u.id, $1 from users u where u.email = 'su-kadiv@himasif.test'`, aiNow); err != nil {
				t.Fatal(err)
			}
		}
		var k api.Knowledge
		o.call("GET", "/api/knowledge", kTok, nil, &k)
		o.call("GET", "/api/knowledge", kTok, nil, &k)
		var vs api.List[api.KnowledgeVersion]
		o.call("GET", "/api/knowledge/versions", kTok, nil, &vs)
		switch {
		case edited && (k.Version != 2 || k.Body != "Disunting BPH" || len(vs.Items) != 2):
			t.Fatalf("edited page changed: v%d %q", k.Version, k.Body)
		case !edited && (k.Version != 2 || k.Body != knowledgeSeed || len(vs.Items) != 2 || vs.Items[0].Source != "seed" || vs.Items[0].Summary != "Isi awal diperbarui Space"):
			t.Fatalf("seed not upgraded once: v%d %d versions %+v", k.Version, len(vs.Items), vs.Items)
		}
	}
}
