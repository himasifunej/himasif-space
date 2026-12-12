package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
)

// #119: the Izinkan page and Buat token tick every scope that fits the
// member's roles, show the rest disabled with a reason, follow a
// narrower scope the AI asked for, and let the member add scopes that fit
// but never one that does not.
func TestAIScopeFitByRole(t *testing.T) {
	o := newOrg(t)
	now := aiNow
	o.srv.now = func() time.Time { return now }
	kTok, _ := o.kadiv("mediatek", "fit-kadiv@himasif.test")
	mTok, _ := o.join(kTok, o.period.ID, "mediatek", "fit-anggota@himasif.test", "Anggota Fit")

	fit := func(tok string) map[string]api.AIScopeFit {
		t.Helper()
		var out api.List[api.AIScopeFit]
		if c := o.call("GET", "/api/me/ai-scopes", tok, nil, &out); c != 200 || len(out.Items) != len(api.AIScopesOAuth()) {
			t.Fatalf("ai-scopes = %d %+v", c, out)
		}
		m := map[string]api.AIScopeFit{}
		for _, f := range out.Items {
			m[f.Scope] = f
		}
		return m
	}
	anggota, kadiv := fit(mTok), fit(kTok)
	for _, sc := range []string{api.ScopeTasksWrite, api.ScopePingSend, api.ScopeReflectionsRead, api.ScopeMonitorRead} {
		if f := anggota[sc]; f.Applies || f.Reason == "" {
			t.Fatalf("anggota %s = %+v", sc, f)
		}
	}
	for _, sc := range []string{api.ScopeRemindersRead, api.ScopeTasksRead, api.ScopeTasksEvidence, api.ScopeNotesWrite, api.ScopeReflectionsWrite, api.ScopeKnowledgePropose} {
		if !anggota[sc].Applies {
			t.Fatalf("anggota %s does not fit", sc)
		}
	}
	for _, sc := range []string{api.ScopeTasksWrite, api.ScopePingSend, api.ScopeTasksReview, api.ScopeReflectionsRead} {
		if !kadiv[sc].Applies {
			t.Fatalf("kadiv %s = %+v", sc, kadiv[sc])
		}
	}
	if kadiv[api.ScopeMonitorRead].Applies {
		t.Fatal("a kadiv who is not a BPH monitor gets monitor:read")
	}
	if c := o.call("GET", "/api/me/ai-scopes", "", nil, nil); c != http.StatusUnauthorized {
		t.Fatalf("ai-scopes without a session = %d", c)
	}

	// The Izinkan page, as the anggota.
	resp, err := http.Post(o.url+"/oauth/register", "application/json", strings.NewReader(`{"client_name":"Muse","redirect_uris":["https://muse.example/oauth/cb"]}`))
	if err != nil {
		t.Fatal(err)
	}
	cl := map[string]any{}
	json.NewDecoder(resp.Body).Decode(&cl)
	resp.Body.Close()
	clientID, redirect := cl["client_id"].(string), "https://muse.example/oauth/cb"
	b := newBrowser(t, o.url)
	verifier, challenge := pkcePair("fit119")
	login := url.Values{"action": {"login"}, "email": {"fit-anggota@himasif.test"}, "password": {"kata-sandi-anggota"}}
	for k, v := range authorizeQuery(clientID, redirect, challenge, "", "s") {
		login[k] = v
	}
	if c, _, _ := b.do("POST", "/oauth/authorize", login, nil); c != 303 {
		t.Fatalf("login = %d", c)
	}
	row := func(page, sc string) string {
		i := strings.Index(page, `name="grant" value="`+sc+`"`)
		if i < 0 {
			t.Fatalf("no row for %s", sc)
		}
		return page[i : i+strings.Index(page[i:], ">")]
	}

	// No scope asked: everything that fits is ticked, what does not is
	// disabled with its reason, and Pilih semua is on the page.
	_, page, _ := b.do("GET", "/oauth/authorize?"+authorizeQuery(clientID, redirect, challenge, "", "s").Encode(), nil, nil)
	for _, sc := range []string{api.ScopeRemindersWrite, api.ScopeNotesWrite, api.ScopeReflectionsWrite, api.ScopeTasksEvidence} {
		if r := row(page, sc); !strings.Contains(r, "checked") || strings.Contains(r, "disabled") {
			t.Fatalf("%s row %q", sc, r)
		}
	}
	if r := row(page, api.ScopeReflectionsRead); strings.Contains(r, "checked") || !strings.Contains(r, "disabled") || !strings.Contains(page, fitNotReflector) {
		t.Fatalf("reflections:read row %q", r)
	}
	if !strings.Contains(page, `id="pilih"`) || !strings.Contains(page, "Pilih semua") {
		t.Fatal("no Pilih semua")
	}

	// A narrower ask: only that is ticked, the rest can be added.
	q := authorizeQuery(clientID, redirect, challenge, "reminders:read", "s-2")
	_, page, _ = b.do("GET", "/oauth/authorize?"+q.Encode(), nil, nil)
	if r := row(page, api.ScopeRemindersRead); !strings.Contains(r, "checked") {
		t.Fatalf("asked scope row %q", r)
	}
	if r := row(page, api.ScopeNotesRead); strings.Contains(r, "checked") || strings.Contains(r, "disabled") {
		t.Fatalf("unasked scope row %q", r)
	}
	if !strings.Contains(page, "Muse meminta 1 izin") {
		t.Fatal("no hint about the narrower ask")
	}
	// The member adds notes:read; a forged reflections:read is dropped.
	back := b.allow(q, api.ScopeRemindersRead, api.ScopeNotesRead, api.ScopeReflectionsRead)
	c, tok := oauthPost(t, o.url, "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {back.Get("code")}, "redirect_uri": {redirect},
		"client_id": {clientID}, "code_verifier": {verifier}, "resource": {"http://space.test/mcp"}})
	if c != 200 || tok["scope"] != "notes:read reminders:read" {
		t.Fatalf("token = %d %v", c, tok)
	}
	if !slices.Contains(api.AIScopesOAuth(), api.ScopeNotesRead) {
		t.Fatal("notes:read is not an OAuth scope")
	}
}
