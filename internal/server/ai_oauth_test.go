package server

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
)

// browser is a member's browser on the Izinkan page: it keeps cookies and
// does not follow redirects, so the test sees where Space sends it.
type browser struct {
	t    *testing.T
	base string
	c    *http.Client
}

func newBrowser(t *testing.T, base string) *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: t, base: base, c: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (b *browser) do(method, path string, form url.Values, headers map[string]string) (int, string, http.Header) {
	b.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	if !strings.HasPrefix(path, "http") {
		path = b.base + path
	}
	req, _ := http.NewRequest(method, path, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data), resp.Header
}

// csrfOf (ai_kadiv_test.go) reads the CSRF token of a server page.

func pkcePair(seed string) (verifier, challenge string) {
	verifier = strings.Repeat(seed, 50)[:64]
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

// oauthPost sends a form to an OAuth endpoint and decodes its JSON.
func oauthPost(t *testing.T, base, path string, form url.Values) (int, map[string]any) {
	t.Helper()
	resp, err := http.PostForm(base+path, form)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func authorizeQuery(clientID, redirect, challenge, scope, state string) url.Values {
	q := url.Values{"client_id": {clientID}, "redirect_uri": {redirect}, "response_type": {"code"},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"}, "state": {state}, "resource": {"http://space.test/mcp"}}
	if scope != "" {
		q.Set("scope", scope)
	}
	return q
}

// allow walks the Izinkan page as a signed-in browser and returns the
// code Space sends back to the client.
func (b *browser) allow(q url.Values, grant ...string) url.Values {
	b.t.Helper()
	c, page, _ := b.do("GET", "/oauth/authorize?"+q.Encode(), nil, nil)
	if c != 200 || !strings.Contains(page, "mengakses Space-mu?") {
		b.t.Fatalf("consent page = %d\n%s", c, page)
	}
	form := url.Values{"csrf": {csrfOf(b.t, page)}, "action": {"allow"}}
	for k, v := range q {
		form[k] = v
	}
	form["grant"] = grant
	c, page, h := b.do("POST", "/oauth/authorize", form, nil)
	if c != 200 || h.Get("Location") != "" {
		b.t.Fatalf("allow = %d %q", c, h.Get("Location"))
	}
	u, _ := url.Parse(backLink(b.t, page, h))
	return u.Query()
}

// backLink reads where the "back" view sends the member. Izinkan and Tolak
// answer with this page, not a redirect: Chrome applies the page's
// form-action to every redirect after the post, and a redirect URI that
// redirects on (agent.meta.ai to muse.ai) was blocked without a word (#128).
func backLink(t *testing.T, page string, h http.Header) string {
	t.Helper()
	m := regexp.MustCompile(`<a class="btn pri" id="back" href="([^"]+)"`).FindStringSubmatch(page)
	if m == nil || !strings.Contains(page, "location.replace(a.href)") {
		t.Fatalf("no back link\n%s", page)
	}
	if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "form-action 'self';") {
		t.Fatalf("back CSP = %q", csp)
	}
	return html.UnescapeString(m[1])
}

// ADR 0004 (PR 2): an AI connects with OAuth: it registers (DCR), the
// member signs in on the Izinkan page and taps Izinkan, the AI trades the
// code (PKCE S256) for tokens bound to /mcp, refreshes them with rotation,
// and loses them when revoked from either side.
func TestOAuthFullFlow(t *testing.T) {
	o := newOrg(t)
	now := aiNow
	o.srv.now = func() time.Time { return now }
	kTok, _ := o.kadiv("mediatek", "oauth-kadiv@himasif.test")
	member, _ := o.join(kTok, o.period.ID, "mediatek", "oauth-galen@himasif.test", "Galen Uji")

	// Discovery.
	var prm map[string]any
	if c := o.call("GET", "/.well-known/oauth-protected-resource/mcp", "", nil, &prm); c != 200 || prm["resource"] != "http://space.test/mcp" ||
		prm["authorization_servers"].([]any)[0] != "http://space.test" {
		t.Fatalf("protected resource metadata = %d %v", c, prm)
	}
	var asm map[string]any
	if c := o.call("GET", "/.well-known/oauth-authorization-server", "", nil, &asm); c != 200 || asm["issuer"] != "http://space.test" ||
		asm["authorization_endpoint"] != "http://space.test/oauth/authorize" || asm["token_endpoint"] != "http://space.test/oauth/token" ||
		asm["registration_endpoint"] != "http://space.test/oauth/register" || asm["client_id_metadata_document_supported"] != true {
		t.Fatalf("authorization server metadata = %d %v", c, asm)
	}
	if b, _ := json.Marshal(asm); !strings.Contains(string(b), `"code_challenge_methods_supported":["S256"]`) ||
		!strings.Contains(string(b), `"token_endpoint_auth_methods_supported":["none"]`) || !strings.Contains(string(b), `"tasks:write"`) {
		t.Fatalf("authorization server metadata %s", b)
	}
	c, _, h := o.mcpCall("", nil, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	if c != 401 || !strings.Contains(h.Get("WWW-Authenticate"), `resource_metadata="http://space.test/.well-known/oauth-protected-resource/mcp"`) {
		t.Fatalf("/mcp without token = %d %q", c, h.Get("WWW-Authenticate"))
	}
	if !strings.Contains(h.Get("WWW-Authenticate"), `scope="`+strings.Join(api.AIScopesOAuth(), " ")+`"`) {
		t.Fatalf("/mcp challenge scope differs from the metadata: %q", h.Get("WWW-Authenticate"))
	}
	// A client that probes with GET (Meta's Muse, #117) gets the same
	// challenge, not a bare 405, or it never reaches discovery.
	for _, m := range []string{"GET", "DELETE"} {
		req, _ := http.NewRequest(m, o.url+"/mcp", nil)
		req.Header.Set("Accept", "text/event-stream")
		req.Header.Set("MCP-Protocol-Version", "2025-11-25")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 || !strings.Contains(resp.Header.Get("WWW-Authenticate"), `resource_metadata="http://space.test/.well-known/oauth-protected-resource/mcp"`) {
			t.Fatalf("%s /mcp without token = %d %q", m, resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
		}
	}

	// Dynamic Client Registration.
	reg := func(body string) (int, map[string]any) {
		resp, err := http.Post(o.url+"/oauth/register", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out := map[string]any{}
		json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	for _, bad := range []string{`{}`, `{"redirect_uris":["http://muse.example/cb"]}`, `{"redirect_uris":["https://muse.example/cb#x"]}`, `{"redirect_uris":["javascript:alert(1)"]}`, `nope`} {
		if c, out := reg(bad); c != 400 {
			t.Fatalf("register %s = %d %v", bad, c, out)
		}
	}
	c, client := reg(`{"client_name":"Muse","redirect_uris":["https://muse.example/oauth/cb"],"token_endpoint_auth_method":"client_secret_basic"}`)
	if c != 201 || !strings.HasPrefix(client["client_id"].(string), oauthClientPrefix) || client["token_endpoint_auth_method"] != "none" {
		t.Fatalf("register = %d %v", c, client)
	}
	clientID, redirect := client["client_id"].(string), "https://muse.example/oauth/cb"

	b := newBrowser(t, o.url)
	verifier, challenge := pkcePair("abc123")
	q := authorizeQuery(clientID, redirect, challenge, "reminders:read reminders:write tasks:read offline_access", "s-1")

	// Wrong client or redirect: an error page, never a redirect.
	for _, bad := range []url.Values{authorizeQuery("spc_cl_tidak-ada", redirect, challenge, "", "x"), authorizeQuery(clientID, "https://jahat.example/cb", challenge, "", "x")} {
		if c, page, h := b.do("GET", "/oauth/authorize?"+bad.Encode(), nil, nil); c != 400 || h.Get("Location") != "" || !strings.Contains(page, "Tidak bisa melanjutkan") {
			t.Fatalf("bad authorize = %d %q", c, h.Get("Location"))
		}
	}
	// No PKCE: back to the client with an error.
	noPKCE := authorizeQuery(clientID, redirect, "", "", "s-0")
	noPKCE.Del("code_challenge_method")
	if c, _, h := b.do("GET", "/oauth/authorize?"+noPKCE.Encode(), nil, nil); c != 303 || !strings.Contains(h.Get("Location"), "error=invalid_request") || !strings.Contains(h.Get("Location"), "state=s-0") {
		t.Fatalf("no PKCE = %d %q", c, h.Get("Location"))
	}

	// Not signed in: the login form; a wrong password stays there.
	c, page, _ := b.do("GET", "/oauth/authorize?"+q.Encode(), nil, nil)
	if c != 200 || !strings.Contains(page, "Masuk ke Space dulu") || !strings.Contains(page, "<b>Muse</b>") {
		t.Fatalf("login page = %d\n%s", c, page)
	}
	login := url.Values{"action": {"login"}, "email": {"oauth-galen@himasif.test"}, "password": {"salah"}}
	for k, v := range q {
		login[k] = v
	}
	if c, page, _ := b.do("POST", "/oauth/authorize", login, nil); c != 200 || !strings.Contains(page, wrongCredentials) {
		t.Fatalf("wrong password = %d", c)
	}
	login.Set("password", "kata-sandi-anggota")
	if c, _, h := b.do("POST", "/oauth/authorize", login, nil); c != 303 || !strings.HasPrefix(h.Get("Location"), "/oauth/authorize?") {
		t.Fatalf("login = %d %q", c, h.Get("Location"))
	}
	// The consent names the AI, the member, every scope in words, and
	// where the member goes back to. A form without the CSRF token fails.
	c, page, h = b.do("GET", "/oauth/authorize?"+q.Encode(), nil, nil)
	if c != 200 || !strings.Contains(page, "Izinkan Muse mengakses Space-mu?") || !strings.Contains(page, "Galen Uji") ||
		!strings.Contains(page, html.EscapeString(api.AIScopeText(api.ScopeRemindersWrite))) || !strings.Contains(page, "muse.example") ||
		strings.Contains(page, `name="grant" value="offline_access"`) || !strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
		!strings.Contains(h.Get("Content-Security-Policy"), "form-action 'self';") ||
		!strings.Contains(page, "<!--email_off-->oauth-galen@himasif.test<!--/email_off-->") ||
		!strings.Contains(page, `id="fail" role="alert"`) || !strings.Contains(page, "securitypolicyviolation") {
		t.Fatalf("consent = %d %q\n%s", c, h.Get("Content-Security-Policy"), page)
	}
	forged := url.Values{"action": {"allow"}, "grant": {"reminders:read"}, "csrf": {"palsu"}}
	for k, v := range q {
		forged[k] = v
	}
	if c, _, h := b.do("POST", "/oauth/authorize", forged, nil); c != 403 || h.Get("Location") != "" {
		t.Fatalf("forged allow = %d", c)
	}
	// The forged post signed the browser out; sign in again.
	b.do("POST", "/oauth/authorize", login, nil)

	// Tolak: back with access_denied.
	deny := url.Values{"action": {"deny"}, "csrf": {csrfOf(t, func() string { _, p, _ := b.do("GET", "/oauth/authorize?"+q.Encode(), nil, nil); return p }())}}
	for k, v := range q {
		deny[k] = v
	}
	if c, page, h := b.do("POST", "/oauth/authorize", deny, nil); c != 200 || !strings.Contains(page, "Kamu menolak memberi izin") {
		t.Fatalf("deny = %d %q", c, h.Get("Location"))
	} else if l := backLink(t, page, h); !strings.HasPrefix(l, redirect+"?") || !strings.Contains(l, "error=access_denied") || !strings.Contains(l, "iss=http%3A%2F%2Fspace.test") {
		t.Fatalf("deny back = %q", l)
	}

	// Izinkan, without tasks:read (unticked).
	back := b.allow(q, api.ScopeRemindersRead, api.ScopeRemindersWrite)
	if back.Get("state") != "s-1" || back.Get("iss") != "http://space.test" || back.Get("code") == "" {
		t.Fatalf("allow back %v", back)
	}
	code := back.Get("code")
	exchange := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect}, "client_id": {clientID},
		"code_verifier": {verifier}, "resource": {"http://space.test/mcp"}}
	bad := url.Values{}
	for k, v := range exchange {
		bad[k] = v
	}
	bad.Set("resource", "https://lain.example/mcp")
	if c, out := oauthPost(t, o.url, "/oauth/token", bad); c != 400 || out["error"] != "invalid_target" {
		t.Fatalf("wrong resource = %d %v", c, out)
	}
	c, tok := oauthPost(t, o.url, "/oauth/token", exchange)
	if c != 200 || tok["token_type"] != "Bearer" || tok["scope"] != "reminders:read reminders:write" ||
		!strings.HasPrefix(tok["access_token"].(string), oauthAccessPrefix) || !strings.HasPrefix(tok["refresh_token"].(string), oauthRefreshPrefix) {
		t.Fatalf("token = %d %v", c, tok)
	}
	access, refresh := tok["access_token"].(string), tok["refresh_token"].(string)

	// The access token works on /mcp with its scopes, as the member, and
	// nowhere else of the API.
	_, res, _ := o.mcpCall(access, map[string]string{"MCP-Protocol-Version": "2025-06-18"}, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "Muse", "version": "1"}}})
	if res.Error != nil {
		t.Fatalf("initialize %+v", res.Error)
	}
	_, res, _ = o.mcpCall(access, nil, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	if bs, _ := json.Marshal(res.Result); !strings.Contains(string(bs), "buat_pengingat") || strings.Contains(string(bs), "daftar_tugasku") {
		t.Fatalf("tools/list %s", bs)
	}
	var made aiRem
	if tr := o.tool(access, "buat_pengingat", map[string]any{"judul": "Rapat OAuth", "waktu": "2026-11-09T09:00"}, &made); tr.IsError {
		t.Fatalf("buat_pengingat %+v", tr)
	}
	var via string
	o.st.DB().QueryRow(t.Context(), `select after->>'via' from audit_events where action = 'reminder.create' and source = 'ai' order by occurred_at desc limit 1`).Scan(&via)
	if via != "Muse" {
		t.Fatalf("audit via %q", via)
	}
	if c := o.call("GET", "/api/ai/v1/me", access, nil, nil); c != 200 {
		t.Fatalf("REST with OAuth token = %d", c)
	}
	for _, path := range []string{"/api/me", "/api/reminders"} {
		if c := o.call("GET", path, access, nil, nil); c != 401 {
			t.Fatalf("%s with OAuth token = %d", path, c)
		}
	}
	if c := o.call("POST", "/mcp", refresh, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}, nil); c != 401 {
		t.Fatalf("refresh token as bearer = %d", c)
	}
	// The code is used once.
	if c, out := oauthPost(t, o.url, "/oauth/token", exchange); c != 400 || out["error"] != "invalid_grant" {
		t.Fatalf("code reused = %d %v", c, out)
	}
	if c, _, _ := o.mcpCall(access, nil, map[string]any{"jsonrpc": "2.0", "id": 3, "method": "ping"}); c != 401 {
		t.Fatalf("connection of a reused code still works: %d", c)
	}

	// A new connection: listed in Pengaturan → Integrasi, refreshed with
	// rotation; a refresh token used twice ends it.
	verifier, challenge = pkcePair("xyz789")
	q = authorizeQuery(clientID, redirect, challenge, "", "s-2")
	code = b.allow(q, api.ScopeRemindersRead, api.ScopeTasksRead).Get("code")
	exchange.Set("code", code)
	exchange.Set("code_verifier", "salah-"+verifier)
	if c, out := oauthPost(t, o.url, "/oauth/token", exchange); c != 400 || out["error"] != "invalid_grant" {
		t.Fatalf("wrong verifier = %d %v", c, out)
	}
	code = b.allow(q, api.ScopeRemindersRead, api.ScopeTasksRead).Get("code")
	exchange.Set("code", code)
	exchange.Set("code_verifier", verifier)
	c, tok = oauthPost(t, o.url, "/oauth/token", exchange)
	if c != 200 {
		t.Fatalf("token 2 = %d %v", c, tok)
	}
	access, refresh = tok["access_token"].(string), tok["refresh_token"].(string)
	var list api.List[api.AIConnection]
	o.call("GET", "/api/me/ai-connections", member, nil, &list)
	if len(list.Items) != 1 || list.Items[0].Kind != "oauth" || list.Items[0].Name != "Muse" || list.Items[0].Agent != api.AIAgentMuse || list.Items[0].ExpiresAt != nil ||
		strings.Join(list.Items[0].Scopes, " ") != "reminders:read tasks:read" {
		t.Fatalf("connections %+v", list.Items)
	}
	now = now.Add(2 * time.Hour)
	if c, _, h := o.mcpCall(access, nil, map[string]any{"jsonrpc": "2.0", "id": 4, "method": "ping"}); c != 401 || !strings.Contains(h.Get("WWW-Authenticate"), "token_expired") {
		t.Fatalf("expired access = %d %q", c, h.Get("WWW-Authenticate"))
	}
	c, tok = oauthPost(t, o.url, "/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {clientID}, "scope": {"tasks:read"}})
	if c != 200 || tok["scope"] != "tasks:read" || tok["refresh_token"] == refresh {
		t.Fatalf("refresh = %d %v", c, tok)
	}
	access2, refresh2 := tok["access_token"].(string), tok["refresh_token"].(string)
	if tr := o.tool(access2, "daftar_tugasku", map[string]any{}, nil); tr.IsError {
		t.Fatalf("daftar_tugasku after refresh %+v", tr)
	}
	if tr := o.tool(access2, "daftar_pengingat", map[string]any{}, nil); !tr.IsError {
		t.Fatal("narrowed refresh still reads reminders")
	}
	if c, out := oauthPost(t, o.url, "/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {clientID}}); c != 400 || out["error"] != "invalid_grant" {
		t.Fatalf("refresh reused = %d %v", c, out)
	}
	if c, _, h := o.mcpCall(access2, nil, map[string]any{"jsonrpc": "2.0", "id": 5, "method": "ping"}); c != 401 || !strings.Contains(h.Get("WWW-Authenticate"), "token_revoked") {
		t.Fatalf("after refresh reuse = %d", c)
	}
	if c, _ := oauthPost(t, o.url, "/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh2}, "client_id": {clientID}}); c != 400 {
		t.Fatalf("refresh of a revoked connection = %d", c)
	}

	// Putuskan in Space, and revocation by the AI.
	// The page session lasts 15 minutes: two hours later, sign in again.
	b.do("POST", "/oauth/authorize", login, nil)
	if _, lr, _ := o.login("oauth-galen@himasif.test", "kata-sandi-anggota"); lr.Token != "" {
		member = lr.Token
	}
	connect := func(seed string) (string, string) {
		v, ch := pkcePair(seed)
		cd := b.allow(authorizeQuery(clientID, redirect, ch, "", "s"), api.ScopeRemindersRead).Get("code")
		c, tk := oauthPost(t, o.url, "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {cd}, "client_id": {clientID}, "code_verifier": {v}})
		if c != 200 {
			t.Fatalf("connect = %d %v", c, tk)
		}
		return tk["access_token"].(string), tk["refresh_token"].(string)
	}
	access, _ = connect("putus1")
	o.call("GET", "/api/me/ai-connections", member, nil, &list)
	if len(list.Items) != 1 {
		t.Fatalf("connections %+v", list.Items)
	}
	if c := o.call("DELETE", "/api/me/ai-connections/"+list.Items[0].ID.String(), member, nil, nil); c != 200 {
		t.Fatalf("putuskan = %d", c)
	}
	if c, _, _ := o.mcpCall(access, nil, map[string]any{"jsonrpc": "2.0", "id": 6, "method": "ping"}); c != 401 {
		t.Fatalf("after Putuskan = %d", c)
	}
	access, refresh = connect("cabut22")
	if c, _ := oauthPost(t, o.url, "/oauth/revoke", url.Values{"token": {refresh}, "client_id": {clientID}}); c != 200 {
		t.Fatalf("revoke = %d", c)
	}
	if c, _, _ := o.mcpCall(access, nil, map[string]any{"jsonrpc": "2.0", "id": 7, "method": "ping"}); c != 401 {
		t.Fatalf("after revoke = %d", c)
	}
	if c, _ := oauthPost(t, o.url, "/oauth/revoke", url.Values{"token": {"spc_rt_tidak-ada"}}); c != 200 {
		t.Fatalf("revoke unknown = %d", c)
	}
	// Connecting the same AI again replaces its connection; a new password
	// ends OAuth connections as it does tokens.
	access, _ = connect("ganti33")
	access2, _ = connect("ganti44")
	if c, _, _ := o.mcpCall(access, nil, map[string]any{"jsonrpc": "2.0", "id": 8, "method": "ping"}); c != 401 {
		t.Fatalf("replaced connection = %d", c)
	}
	o.call("GET", "/api/me/ai-connections", member, nil, &list)
	if len(list.Items) != 1 {
		t.Fatalf("connections after reconnect %+v", list.Items)
	}
	// The admin account cannot allow an AI.
	ba := newBrowser(t, o.url)
	adminLogin := url.Values{"action": {"login"}, "email": {adminEmail}, "password": {adminPassword}}
	for k, v := range q {
		adminLogin[k] = v
	}
	ba.do("POST", "/oauth/authorize", adminLogin, nil)
	if c, page, _ := ba.do("GET", "/oauth/authorize?"+q.Encode(), nil, nil); c != 400 || !strings.Contains(page, "admin bersama") {
		t.Fatalf("admin consent = %d", c)
	}
	_ = access2
}

// A member already signed in to Space on the web is signed in to the
// Izinkan page by its script, with the app's session: same origin only.
func TestOAuthPageSessionFromApp(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "page-kadiv@himasif.test")
	b := newBrowser(t, o.url)
	if c, _, _ := b.do("POST", "/oauth/session", url.Values{}, map[string]string{"Authorization": "Bearer " + kTok}); c != 403 {
		t.Fatalf("no origin = %d", c)
	}
	if c, _, _ := b.do("POST", "/oauth/session", url.Values{}, map[string]string{"Authorization": "Bearer salah", "Origin": "http://space.test"}); c != 401 {
		t.Fatalf("bad session = %d", c)
	}
	c, _, h := b.do("POST", "/oauth/session", url.Values{}, map[string]string{"Authorization": "Bearer " + kTok, "Origin": "http://space.test"})
	if c != 204 || !strings.Contains(h.Get("Set-Cookie"), "space_page=") || !strings.Contains(h.Get("Set-Cookie"), "HttpOnly") {
		t.Fatalf("page session = %d %q", c, h.Get("Set-Cookie"))
	}
	resp, _ := http.Post(o.url+"/oauth/register", "application/json", strings.NewReader(`{"client_name":"Claude","redirect_uris":["http://127.0.0.1/callback"]}`))
	var cl map[string]any
	json.NewDecoder(resp.Body).Decode(&cl)
	resp.Body.Close()
	_, ch := pkcePair("sesi12")
	// A loopback redirect may use any port (RFC 8252).
	q := authorizeQuery(cl["client_id"].(string), "http://127.0.0.1:53682/callback", ch, "", "z")
	if back := b.allow(q, api.ScopeRemindersRead); back.Get("code") == "" {
		t.Fatalf("allow %v", back)
	}
}

// A client known by its Client ID Metadata Document: Space fetches the
// document, checks it names itself, and shows that the redirect is on the
// document's own host.
func TestOAuthClientMetadataDocument(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "cimd-kadiv@himasif.test")
	var ts *httptest.Server
	ts = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/client.json":
			json.NewEncoder(w).Encode(map[string]any{"client_id": ts.URL + "/client.json", "client_name": "Muse AI",
				"redirect_uris": []string{ts.URL + "/cb"}, "token_endpoint_auth_method": "none"})
		case "/chatgpt.json":
			// As https://chatgpt.com/oauth/client.json (12 Dec 2026): it
			// prefers private_key_jwt but supports none (#128).
			json.NewEncoder(w).Encode(map[string]any{"client_id": ts.URL + "/chatgpt.json", "client_name": "ChatGPT",
				"redirect_uris": []string{ts.URL + "/connector_platform_oauth_redirect"}, "token_endpoint_auth_method": "private_key_jwt",
				"token_endpoint_auth_methods_supported": []string{"none", "private_key_jwt"},
				"grant_types":                           []string{"authorization_code", "refresh_token", "urn:ietf:params:oauth:grant-type:jwt-bearer"},
				"response_types":                        []string{"code"}, "jwks_uri": ts.URL + "/jwks.json"})
		case "/jwt-only.json":
			json.NewEncoder(w).Encode(map[string]any{"client_id": ts.URL + "/jwt-only.json", "client_name": "Rahasia",
				"redirect_uris": []string{ts.URL + "/cb"}, "token_endpoint_auth_method": "private_key_jwt"})
		case "/liar.json":
			json.NewEncoder(w).Encode(map[string]any{"client_id": ts.URL + "/lain.json", "redirect_uris": []string{ts.URL + "/cb"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	saved := cimdClient
	cimdClient = ts.Client()
	defer func() { cimdClient = saved }()

	b := newBrowser(t, o.url)
	b.do("POST", "/oauth/session", url.Values{}, map[string]string{"Authorization": "Bearer " + kTok, "Origin": "http://space.test"})
	verifier, ch := pkcePair("cimd99")
	clientID := ts.URL + "/client.json"
	for _, bad := range []string{ts.URL + "/liar.json", ts.URL + "/tidak-ada.json"} {
		if c, _, _ := b.do("GET", "/oauth/authorize?"+authorizeQuery(bad, ts.URL+"/cb", ch, "", "s").Encode(), nil, nil); c != 400 {
			t.Fatalf("bad document %s = %d", bad, c)
		}
	}
	q := authorizeQuery(clientID, ts.URL+"/cb", ch, "", "s")
	_, page, _ := b.do("GET", "/oauth/authorize?"+q.Encode(), nil, nil)
	if !strings.Contains(page, "Izinkan Muse AI") || !strings.Contains(page, "alamat terverifikasi") || !strings.Contains(page, `<img src="/oauth/logo/muse.svg"`) || strings.Contains(page, ">MU<") {
		t.Fatalf("cimd consent\n%s", page)
	}
	code := b.allow(q, api.ScopeRemindersRead).Get("code")
	c, tok := oauthPost(t, o.url, "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {clientID}, "code_verifier": {verifier}})
	if c != 200 || tok["access_token"] == nil {
		t.Fatalf("cimd token = %d %v", c, tok)
	}

	// ChatGPT: a document that prefers private_key_jwt but supports none is
	// served as a public client, with every scope it asks for (#128).
	gpt := ts.URL + "/chatgpt.json"
	gptBack := ts.URL + "/connector_platform_oauth_redirect"
	gq := authorizeQuery(gpt, gptBack, ch, strings.Join(api.AIScopesOAuth(), " "), "g")
	gq.Set("ui_locales", "id-ID")
	if c, page, _ := b.do("GET", "/oauth/authorize?"+gq.Encode(), nil, nil); c != 200 || !strings.Contains(page, "Izinkan ChatGPT mengakses Space-mu?") ||
		!strings.Contains(page, `<img src="/oauth/logo/openai-blossom-black.svg"`) {
		t.Fatalf("chatgpt consent = %d\n%s", c, page)
	}
	back := b.allow(gq, api.ScopeRemindersRead, api.ScopeTasksRead)
	if back.Get("state") != "g" || back.Get("code") == "" {
		t.Fatalf("chatgpt back = %v", back)
	}
	// It may authenticate with an assertion and no client_id: the code is
	// still bound to it and its PKCE verifier.
	claims := base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"` + gpt + `","sub":"` + gpt + `","aud":"http://space.test/oauth/token"}`))
	c, tok = oauthPost(t, o.url, "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {back.Get("code")}, "code_verifier": {verifier},
		"redirect_uri": {gptBack}, "resource": {"http://space.test/mcp"},
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"}, "client_assertion": {"eyJhbGciOiJSUzI1NiJ9." + claims + ".c2ln"}})
	if c != 200 || tok["access_token"] == nil || tok["scope"] != "reminders:read tasks:read" {
		t.Fatalf("chatgpt token = %d %v", c, tok)
	}
	var agent string
	o.st.DB().QueryRow(t.Context(), `select agent from ai_connections where client_id = $1`, gpt).Scan(&agent)
	if agent != api.AIAgentChatGPT {
		t.Fatalf("chatgpt agent = %q", agent)
	}

	// A document that only authenticates with a key is refused, and the
	// page says why.
	jq := authorizeQuery(ts.URL+"/jwt-only.json", ts.URL+"/cb", ch, "", "j")
	if c, page, _ := b.do("GET", "/oauth/authorize?"+jq.Encode(), nil, nil); c != 400 || !strings.Contains(page, "hanya mau masuk dengan private_key_jwt") {
		t.Fatalf("jwt-only = %d\n%s", c, page)
	}
	if _, page, _ := b.do("GET", "/oauth/authorize?"+authorizeQuery(ts.URL+"/tidak-ada.json", ts.URL+"/cb", ch, "", "s").Encode(), nil, nil); !strings.Contains(page, "404") {
		t.Fatalf("missing document reason\n%s", page)
	}
}
