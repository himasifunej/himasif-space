package server

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/config"
	"github.com/himasifunej/himasif-space/internal/store"
)

func TestOAuthRedirectRules(t *testing.T) {
	for v, want := range map[string]bool{
		"https://muse.example/cb":          true,
		"https://chatgpt.com/connector/cb": true,
		"http://localhost:3000/cb":         true,
		"http://127.0.0.1/callback":        true,
		"http://[::1]:8080/cb":             true,
		"com.example.app:/oauth":           true,
		"http://muse.example/cb":           false,
		"https://muse.example/cb#frag":     false,
		"https://user:pw@muse.example/cb":  false,
		"javascript:alert(1)":              false,
		"data:text/html,x":                 false,
		"myapp:/cb":                        false,
		"/relative":                        false,
		"https:///nohost":                  false,
		"http://localhost.evil.example/cb": false,
	} {
		if got := oauthRedirectOK(v); got != want {
			t.Errorf("oauthRedirectOK(%q) = %v", v, got)
		}
	}
	if !oauthRedirectMatches("http://127.0.0.1/callback", "http://127.0.0.1:53682/callback") ||
		oauthRedirectMatches("http://127.0.0.1/callback", "http://127.0.0.1:53682/lain") ||
		oauthRedirectMatches("https://muse.example/cb", "https://muse.example/cb/") ||
		oauthRedirectMatches("https://muse.example/cb", "https://muse.example:444/cb") {
		t.Fatal("redirect matching")
	}
}

// The metadata document fetcher never reaches the server's own network.
func TestCIMDPublicAddressesOnly(t *testing.T) {
	for a, want := range map[string]bool{
		"8.8.8.8": true, "2606:4700::1111": true,
		"127.0.0.1": false, "10.1.2.3": false, "192.168.1.1": false, "172.16.0.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "0.0.0.0": false, "::1": false, "fe80::1": false, "fc00::1": false, "::ffff:127.0.0.1": false,
	} {
		if got := publicAddr(netip.MustParseAddr(a)); got != want {
			t.Errorf("publicAddr(%s) = %v", a, got)
		}
	}
	for v, want := range map[string]bool{"https://muse.example/client.json": true, "https://muse.example": false, "https://muse.example/": false,
		"http://muse.example/c.json": false, "https://muse.example/c.json#x": false, "spc_cl_abc": false} {
		if isCIMD(v) != want {
			t.Errorf("isCIMD(%q)", v)
		}
	}
}

func TestPKCEAndScopes(t *testing.T) {
	// RFC 7636 appendix B.
	if !pkceOK("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk", "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM") ||
		pkceOK("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXX", "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM") || pkceOK("pendek", "x") {
		t.Fatal("pkce")
	}
	if got := strings.Join(oauthScopes("tasks:read openid reminders:read tasks:read"), " "); got != "reminders:read tasks:read" {
		t.Fatalf("scopes %q", got)
	}
	if got := strings.Join(oauthScopes("openid offline_access"), " "); got != "reminders:read reminders:write tasks:read" {
		t.Fatalf("default scopes %q", got)
	}
	if got := oauthScopes(api.ScopeTasksWrite); len(got) != 1 || got[0] != api.ScopeTasksWrite {
		t.Fatalf("tasks:write %v", got)
	}
	s := &Server{cfg: config.Config{PublicURL: "https://space.himasif.id"}}
	for v, want := range map[string]string{"": "https://space.himasif.id/mcp", "https://space.himasif.id": "https://space.himasif.id/mcp",
		"https://space.himasif.id/mcp/": "https://space.himasif.id/mcp", "https://space.himasif.id/api/ai/v1": "https://space.himasif.id/api/ai/v1"} {
		if got, ok := s.oauthResource(v); !ok || got != want {
			t.Errorf("resource %q = %q %v", v, got, ok)
		}
	}
	if _, ok := s.oauthResource("https://lain.example/mcp"); ok {
		t.Fatal("foreign resource accepted")
	}
}

func TestOAuthClientMarks(t *testing.T) {
	for name, want := range map[string]string{"Muse": api.AIAgentMuse, "Claude Desktop": api.AIAgentClaude, "ChatGPT": api.AIAgentChatGPT,
		"OpenAI Connector": api.AIAgentChatGPT, "Gemini": api.AIAgentGemini, "MCP Inspector": api.AIAgentOther} {
		if got := aiAgentOf(name); got != want {
			t.Errorf("aiAgentOf(%q) = %q", name, got)
		}
	}
	if monogram("Muse AI") != "MU" || monogram("—") != "AI" {
		t.Fatal("monogram")
	}
	for _, l := range aiLogos {
		if _, err := aiLogoFiles.ReadFile("ai_logos/" + strings.TrimPrefix(l, "/oauth/logo/")); err != nil {
			t.Fatalf("logo %s: %v", l, err)
		}
	}
	// Muse has its mark since #120, not the "MU" initials.
	v := (&Server{}).oauthBaseView(oauthRequest{client: store.OAuthClient{Name: "Muse"}, redirectURI: "https://muse.example/cb"})
	if v.LogoURL != "/oauth/logo/muse.svg" {
		t.Fatalf("Muse logo = %q", v.LogoURL)
	}
}

// The 401 challenge names every scope the protected resource metadata
// advertises, or a client that takes its scope from the header (MCP
// 2025-11-25, Meta's Muse) asks for three and loses notes, knowledge and
// drafts (#118).
func TestAIChallengeScopeMatchesMetadata(t *testing.T) {
	s := &Server{cfg: config.Config{PublicURL: "https://spacedev.himasif.id"}}
	want := `scope="` + strings.Join(api.AIScopesOAuth(), " ") + `"`
	for _, path := range []string{"/mcp", "/api/ai/v1/reminders"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		ch := s.aiChallenge(r, http.StatusUnauthorized, "token_missing", nil)
		if !strings.Contains(ch, want) || !strings.Contains(ch, "notes:write") || !strings.Contains(ch, "knowledge:read") {
			t.Fatalf("%s challenge = %q, want %s", path, ch, want)
		}
	}
}

// #128: ChatGPT's document says private_key_jwt and lists none; Space
// serves it as a public client. An assertion names its client only when
// iss and sub agree.
func TestCIMDPublicAndAssertion(t *testing.T) {
	for _, c := range []struct {
		method string
		sup    []string
		want   bool
	}{{"", nil, true}, {"none", nil, true}, {"private_key_jwt", []string{"none", "private_key_jwt"}, true},
		{"private_key_jwt", nil, false}, {"client_secret_basic", []string{"client_secret_post"}, false}} {
		if cimdPublicOK(c.method, c.sup) != c.want {
			t.Errorf("cimdPublicOK(%q, %v)", c.method, c.sup)
		}
	}
	jwt := func(claims string) url.Values {
		return url.Values{"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
			"client_assertion": {"eyJhbGciOiJSUzI1NiJ9." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + ".c2ln"}}
	}
	if got := assertionClient(jwt(`{"iss":"https://chatgpt.com/oauth/client.json","sub":"https://chatgpt.com/oauth/client.json"}`)); got != "https://chatgpt.com/oauth/client.json" {
		t.Errorf("assertion = %q", got)
	}
	for _, f := range []url.Values{jwt(`{"iss":"a","sub":"b"}`), jwt(`{"sub":"a"}`), {"client_assertion": {"x.y.z"}}, jwt(`nope`)} {
		if got := assertionClient(f); got != "" {
			t.Errorf("assertion %v = %q", f, got)
		}
	}
}
