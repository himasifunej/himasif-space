package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// Gemini registers as "Google" and comes back to
// oauth-redirect.googleusercontent.com (#134): Space calls it Gemini, with
// its own mark, and in what it records.
func TestOAuthKnownAI(t *testing.T) {
	for _, tc := range []struct {
		c    store.OAuthClient
		want string
	}{
		{store.OAuthClient{Name: "Google", RedirectURIs: []string{"https://oauth-redirect.googleusercontent.com/r/gemini"}}, "Gemini"},
		{store.OAuthClient{Name: "", RedirectURIs: []string{"https://OAUTH-REDIRECT.googleusercontent.com/cb"}}, "Gemini"},
		{store.OAuthClient{Name: "Google", ClientURI: "https://gemini.google.com/", RedirectURIs: []string{"https://lain.example/cb"}}, "Gemini"},
		{store.OAuthClient{Name: "Gemini CLI", RedirectURIs: []string{"https://oauth-redirect.googleusercontent.com/cb"}}, "Gemini CLI"},
		{store.OAuthClient{Name: "Google", RedirectURIs: []string{"https://google.example/cb"}}, "Google"},
		{store.OAuthClient{Name: "Muse", RedirectURIs: []string{"https://oauth-redirect.googleusercontent.com.evil.example/cb"}}, "Muse"},
	} {
		if got := oauthClientName(tc.c); got != tc.want {
			t.Errorf("oauthClientName(%+v) = %q, want %q", tc.c, got, tc.want)
		}
	}
	if aiAgentOf("Gemini") != api.AIAgentGemini || aiAgentOf("Gemini CLI") != api.AIAgentGemini {
		t.Fatal("Gemini is not the Gemini agent")
	}
}

func serveIcon(path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /halaman/ikon/{file}", spaceIcon)
	mux.HandleFunc("GET /favicon.ico", spaceIcon)
	mux.HandleFunc("GET /apple-touch-icon.png", spaceIcon)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	return w
}

// Every icon the server advertises is Space's cube (#134).
func TestSpaceIcons(t *testing.T) {
	for path, typ := range map[string]string{
		"/favicon.ico": "image/x-icon", "/apple-touch-icon.png": "image/png",
		"/halaman/ikon/space.svg": "image/svg+xml", "/halaman/ikon/space-512.png": "image/png", "/halaman/ikon/space-192.png": "image/png",
	} {
		w := serveIcon(path)
		if w.Code != 200 || w.Header().Get("Content-Type") != typ || w.Body.Len() < 200 {
			t.Errorf("%s = %d %q %d bytes", path, w.Code, w.Header().Get("Content-Type"), w.Body.Len())
		}
	}
	if w := serveIcon("/halaman/ikon/SOURCES.md"); w.Code != 404 {
		t.Errorf("SOURCES.md = %d", w.Code)
	}
	ico, _ := spaceIconFiles.ReadFile("space_icons/favicon.ico")
	if !bytes.HasPrefix(ico, []byte{0, 0, 1, 0, 3, 0}) {
		t.Errorf("favicon.ico is not an icon of 3 sizes: % x", ico[:6])
	}
	svg, _ := spaceIconFiles.ReadFile("space_icons/space.svg")
	cube, _ := os.ReadFile("../appui/assets/space.svg")
	if !bytes.Equal(svg, cube) {
		t.Error("space_icons/space.svg is not the app's cube")
	}
}

// The OAuth flow of Gemini end to end, against the database: the Izinkan
// page names Gemini with its mark, the connection is Gemini's, and
// "Selalu minta persetujuanku di Space" decides what the page says of
// prepared actions and stays when Gemini connects again.
func TestOAuthGemini(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "gemini-kadiv@himasif.test")
	b := newBrowser(t, o.url)
	if c, _, _ := b.do("POST", "/oauth/session", url.Values{}, map[string]string{"Authorization": "Bearer " + kTok, "Origin": "http://space.test"}); c != 204 {
		t.Fatalf("page session = %d", c)
	}
	for _, path := range []string{"/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-authorization-server"} {
		resp, err := http.Get(o.url + path)
		if err != nil {
			t.Fatal(err)
		}
		var meta map[string]any
		json.NewDecoder(resp.Body).Decode(&meta)
		resp.Body.Close()
		if meta["logo_uri"] != "http://space.test/halaman/ikon/space-512.png" {
			t.Errorf("%s logo_uri = %v", path, meta["logo_uri"])
		}
	}
	info := o.srv.spaceServerInfo()
	if info["title"] != "Himasif Space" || !strings.Contains(fmt.Sprint(info["icons"]), "http://space.test/halaman/ikon/space.svg") {
		t.Errorf("serverInfo = %v", info)
	}
	const redirect = "https://oauth-redirect.googleusercontent.com/r/gemini"
	connect := func(seed string) (page string, conn api.AIConnection) {
		t.Helper()
		resp, err := http.Post(o.url+"/oauth/register", "application/json", strings.NewReader(`{"client_name":"Google","redirect_uris":["`+redirect+`"]}`))
		if err != nil {
			t.Fatal(err)
		}
		var cl map[string]any
		json.NewDecoder(resp.Body).Decode(&cl)
		resp.Body.Close()
		clientID := cl["client_id"].(string)
		verifier, challenge := pkcePair(seed)
		q := authorizeQuery(clientID, redirect, challenge, "", "g")
		_, page, _ = b.do("GET", "/oauth/authorize?"+q.Encode(), nil, nil)
		code := b.allow(q, api.ScopeRemindersRead, api.ScopeTasksWrite).Get("code")
		c, tok := oauthPost(t, o.url, "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect},
			"client_id": {clientID}, "code_verifier": {verifier}, "resource": {"http://space.test/mcp"}})
		if c != 200 {
			t.Fatalf("token = %d %v", c, tok)
		}
		var list api.List[api.AIConnection]
		o.call("GET", "/api/me/ai-connections", kTok, nil, &list)
		for _, l := range list.Items {
			if l.Kind == "oauth" && l.ID.String() > conn.ID.String() {
				conn = l
			}
		}
		return page, conn
	}

	page, conn := connect("gemini-1")
	for _, want := range []string{"Izinkan Gemini mengakses Space-mu?", `src="/oauth/logo/gemini.svg"`, "lewat Gemini", oauthPrepareChat, "oauth-redirect.googleusercontent.com"} {
		if !strings.Contains(page, want) {
			t.Errorf("consent page lacks %q", want)
		}
	}
	for _, bad := range []string{"Izinkan Google", ">GO<", oauthPrepareSpace} {
		if strings.Contains(page, bad) {
			t.Errorf("consent page has %q", bad)
		}
	}
	if conn.Name != "Gemini" || conn.Agent != api.AIAgentGemini || conn.ConfirmInSpace {
		t.Fatalf("connection = %+v", conn)
	}

	on := true
	if c := o.call("PATCH", "/api/me/ai-connections/"+conn.ID.String(), kTok, api.AIConnectionUpdate{ConfirmInSpace: &on}, nil); c != 200 {
		t.Fatalf("confirm in space = %d", c)
	}
	// Gemini registers anew each time: the switch is found by the AI.
	page, again := connect("gemini-2")
	if !strings.Contains(page, oauthPrepareSpace) || strings.Contains(page, oauthPrepareChat) {
		t.Errorf("consent page with the switch on does not say Space")
	}
	if again.ID == conn.ID || again.Agent != api.AIAgentGemini || !again.ConfirmInSpace {
		t.Fatalf("connected again = %+v", again)
	}
}

// Migration 0053 renames the Gemini connections made before #134.
func TestGeminiMigration(t *testing.T) {
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "gemini-mig@himasif.test")
	_ = kTok
	ctx := t.Context()
	var uid id.ID
	if err := o.st.DB().QueryRow(ctx, `select id from users where email = 'gemini-mig@himasif.test'`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	for _, c := range []store.OAuthClient{
		{ClientID: "spc_gem", Kind: "dcr", Name: "Google", RedirectURIs: []string{"https://oauth-redirect.googleusercontent.com/r/x"}, CreatedAt: aiNow, FetchedAt: aiNow},
		{ClientID: "spc_other", Kind: "dcr", Name: "Google", RedirectURIs: []string{"https://google.example/cb"}, CreatedAt: aiNow, FetchedAt: aiNow},
	} {
		if err := o.st.SaveOAuthClient(ctx, c); err != nil {
			t.Fatal(err)
		}
		cid := c.ClientID
		if err := o.st.CreateAIConnection(ctx, o.st.DB(), store.AIConnection{ID: id.New(), UserID: uid, Kind: "oauth", Name: "Google",
			Scopes: []string{api.ScopeRemindersRead}, CreatedAt: aiNow, ClientID: &cid, Agent: api.AIAgentOther}, nil); err != nil {
			t.Fatal(err)
		}
	}
	sql, err := os.ReadFile("../store/migrations/0053_gemini_connections.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.st.DB().Exec(ctx, string(sql)); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	rows, _ := o.st.DB().Query(ctx, `select client_id, name || '/' || agent from ai_connections where user_id = $1 and client_id is not null`, uid)
	for rows.Next() {
		var k, v string
		rows.Scan(&k, &v)
		got[k] = v
	}
	rows.Close()
	if got["spc_gem"] != "Gemini/gemini" || got["spc_other"] != "Google/other" {
		t.Fatalf("after 0053: %v", got)
	}
}
