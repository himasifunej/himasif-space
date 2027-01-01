package server

import (
	"encoding/json"
	"github.com/himasifunej/himasif-space/internal/id"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
)

// #119: the Izinkan page and Hubungkan AI tick every scope that fits the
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
	// disabled with its reason, and each group has its all-or-none switch.
	_, page, _ := b.do("GET", "/oauth/authorize?"+authorizeQuery(clientID, redirect, challenge, "", "s").Encode(), nil, nil)
	for _, sc := range []string{api.ScopeRemindersWrite, api.ScopeNotesWrite, api.ScopeReflectionsWrite, api.ScopeTasksEvidence} {
		if r := row(page, sc); !strings.Contains(r, "checked") || strings.Contains(r, "disabled") {
			t.Fatalf("%s row %q", sc, r)
		}
	}
	if r := row(page, api.ScopeReflectionsRead); strings.Contains(r, "checked") || !strings.Contains(r, "disabled") || !strings.Contains(page, fitNotReflector) {
		t.Fatalf("reflections:read row %q", r)
	}
	if !strings.Contains(page, `data-all="read"`) || !strings.Contains(page, "Lihat semua izin") {
		t.Fatal("no group switches")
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

// #120: the scopes follow the capabilities the app checks, not a list of
// roles: a pendamping (delegation, deadlines, Ping, review) and a custom
// role such as Bendahara (Kelola tugas, Tinjau hasil, no Ping) get what
// their capabilities give. Reading refleksi stays Kaderisasi, BPH and
// kadiv: a pendamping outside them does not get it.
func TestAIScopeFitFollowsCapabilities(t *testing.T) {
	o := newOrg(t)
	now := aiNow
	o.srv.now = func() time.Time { return now }
	kTok, _ := o.kadiv("mediatek", "cap-kadiv@himasif.test")
	pTok, pAcc := o.join(kTok, o.period.ID, "mediatek", "cap-pendamping@himasif.test", "Pendamping Uji")
	role := api.RoleCompanion
	if c := o.call("PATCH", o.scope(o.period.ID, "mediatek")+"/members/"+pAcc.User.ID.String(), kTok,
		api.UpdateMemberRequest{Role: &role, Groups: []string{}, CustomRoleIDs: []id.ID{}}, nil); c != 200 {
		t.Fatalf("make pendamping = %d", c)
	}
	bph := o.scope(o.period.ID, "bph")
	var bendahara api.CustomRole
	if c := o.call("POST", bph+"/roles", o.admin, api.RoleRequest{Name: "Bendahara", Capabilities: []string{api.CapTasksManage, api.CapResultsReview}}, &bendahara); c != 201 {
		t.Fatalf("Bendahara role = %d", c)
	}
	bTok, bAcc := o.join(o.admin, o.period.ID, "bph", "cap-bendahara@himasif.test", "Bendahara Uji")
	member := api.RoleMember
	if c := o.call("PATCH", bph+"/members/"+bAcc.User.ID.String(), o.admin,
		api.UpdateMemberRequest{Role: &member, Groups: []string{}, CustomRoleIDs: []id.ID{bendahara.ID}}, nil); c != 200 {
		t.Fatalf("give Bendahara = %d", c)
	}

	fit := func(tok string) map[string]api.AIScopeFit {
		t.Helper()
		var out api.List[api.AIScopeFit]
		if c := o.call("GET", "/api/me/ai-scopes", tok, nil, &out); c != 200 {
			t.Fatalf("ai-scopes = %d", c)
		}
		m := map[string]api.AIScopeFit{}
		for _, f := range out.Items {
			m[f.Scope] = f
		}
		return m
	}
	want := func(who string, m map[string]api.AIScopeFit, applies map[string]bool) {
		t.Helper()
		for sc, on := range applies {
			if m[sc].Applies != on || (!on && m[sc].Reason == "") {
				t.Errorf("%s %s = %+v, want applies %v", who, sc, m[sc], on)
			}
		}
	}
	want("pendamping", fit(pTok), map[string]bool{
		api.ScopeTasksWrite: true, api.ScopePingSend: true, api.ScopeTasksReview: true, api.ScopeReflectionsRead: false, api.ScopeMonitorRead: false})
	b := fit(bTok)
	want("Bendahara", b, map[string]bool{
		api.ScopeTasksWrite: true, api.ScopeTasksReview: true, api.ScopePingSend: false, api.ScopeReflectionsRead: true})
	if b[api.ScopePingSend].Reason != fitNoPing {
		t.Errorf("Bendahara ping reason %q", b[api.ScopePingSend].Reason)
	}
}

// #121: a BPH monitor opens the Kaderisasi Space read-mostly (monitor),
// not as its member, so settings:birthday:read/write must not be offered
// to them (#121, found on SpaceDev); a Kaderisasi member gets both.
func TestAIScopeFitBirthdayNeedsKaderisasiMember(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kaderKadiv, _ := o.kadiv("kader", "bdg-kadiv@himasif.test")
	kaderTok, _ := o.join(kaderKadiv, o.period.ID, "kader", "bdg-anggota@himasif.test", "Anggota Kader")
	bphTok, bphAcc := o.join(o.admin, o.period.ID, "bph", "bdg-bph@himasif.test", "Bima BPH")
	if c := o.call("POST", "/api/periods/"+o.period.ID.String()+"/monitors", o.admin, api.MonitorGrantRequest{UserID: bphAcc.User.ID}, nil); c != 201 && c != 200 {
		t.Fatalf("grant monitor = %d", c)
	}
	fit := func(tok string) map[string]api.AIScopeFit {
		t.Helper()
		var out api.List[api.AIScopeFit]
		if c := o.call("GET", "/api/me/ai-scopes", tok, nil, &out); c != 200 {
			t.Fatalf("ai-scopes = %d", c)
		}
		m := map[string]api.AIScopeFit{}
		for _, f := range out.Items {
			m[f.Scope] = f
		}
		return m
	}

	bph := fit(bphTok)
	if !bph[api.ScopeMonitorRead].Applies {
		t.Fatalf("BPH pemantau does not get monitor:read: %+v", bph[api.ScopeMonitorRead])
	}
	for _, sc := range []string{api.ScopeBirthdaySettingsRead, api.ScopeBirthdaySettingsWrite} {
		if f := bph[sc]; f.Applies || f.Reason != fitNotKader {
			t.Errorf("BPH pemantau %s = %+v, want applies false with %q", sc, f, fitNotKader)
		}
	}

	kader := fit(kaderTok)
	for _, sc := range []string{api.ScopeBirthdaySettingsRead, api.ScopeBirthdaySettingsWrite} {
		if f := kader[sc]; !f.Applies || f.Reason != "" {
			t.Errorf("anggota Kaderisasi %s = %+v, want applies true", sc, f)
		}
	}
}

// #121: the per-Space rule behind settings:birthday:read/write, without a
// database: only the member's own, open Kaderisasi Space counts.
func TestAIScopeFitBirthdayRuleByAccess(t *testing.T) {
	kader := api.Space{ID: id.New(), Kind: api.SpaceDivision, Access: api.AccessMember,
		Capabilities: []string{api.CapSpaceRead}, Divisions: []api.Division{{Slug: "kader", Name: "Kaderisasi"}}}
	why := func(v api.Space, monitor, reflections bool) map[string]string {
		return aiScopeWhy([]api.Space{v}, monitor, reflections)
	}
	for _, sc := range []string{api.ScopeBirthdaySettingsRead, api.ScopeBirthdaySettingsWrite} {
		if r, bad := why(kader, false, false)[sc]; bad {
			t.Errorf("member of Kaderisasi: %s refused: %q", sc, r)
		}
		// A BPH monitor opens it read-mostly, an archive grant read-only;
		// neither is a member.
		mon := kader
		mon.Access = api.AccessMonitor
		mon.Capabilities = []string{api.CapSpaceRead, api.CapTasksManage, api.CapWhatsAppManage, api.CapPingSend, api.CapResultsReview}
		if r := why(mon, true, true)[sc]; r != fitNotKader {
			t.Errorf("BPH monitor: %s reason = %q, want %q", sc, r, fitNotKader)
		}
		arch := kader
		arch.Access, arch.ReadOnly = api.AccessArchive, true
		if r := why(arch, false, false)[sc]; r != fitNotKader {
			t.Errorf("archive: %s reason = %q, want %q", sc, r, fitNotKader)
		}
		closed := kader
		closed.ReadOnly = true
		if r := why(closed, false, false)[sc]; r != fitNotKader {
			t.Errorf("closed period: %s reason = %q, want %q", sc, r, fitNotKader)
		}
		other := api.Space{ID: id.New(), Kind: api.SpaceDivision, Access: api.AccessMember,
			Capabilities: []string{api.CapSpaceRead, api.CapTasksManage}, Divisions: []api.Division{{Slug: "mediatek", Name: "Mediatek"}}}
		if r := why(other, false, false)[sc]; r != fitNotKader {
			t.Errorf("Mediatek member: %s reason = %q, want %q", sc, r, fitNotKader)
		}
	}
}
