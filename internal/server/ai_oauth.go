package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/auth"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// OAuth 2.1 for AI agents (ADR 0004, PR 2), as the MCP authorization
// specification (2026-07-28) asks of a server: Space is its own
// authorization server (issuer = the origin of Space) and /mcp its
// protected resource.
//
//   - Discovery: protected resource metadata (RFC 9728) at
//     /.well-known/oauth-protected-resource[/mcp], pointed at by the
//     WWW-Authenticate header of every 401 from /mcp, and authorization
//     server metadata (RFC 8414) at /.well-known/oauth-authorization-server.
//   - Clients: a Client ID Metadata Document (client_id is the https URL
//     of a JSON document, fetched with an SSRF fence and cached), or
//     Dynamic Client Registration (RFC 7591) at /oauth/register. Both are
//     public clients: token_endpoint_auth_method none, PKCE S256 required.
//   - /oauth/authorize is a page of the server: the member signs in (or is
//     signed in from the app's session) and taps Izinkan or Tolak.
//   - /oauth/token trades a code (one use, five minutes) for an access
//     token spc_at_… (an hour) and a refresh token spc_rt_… (60 days),
//     rotated on every use; a refresh token used twice ends the connection.
//   - Tokens are bound to a resource (RFC 8707): the canonical URI of /mcp
//     (or of /api/ai/v1), and refused anywhere else.
//   - /oauth/revoke (RFC 7009) ends a connection from the AI's side; the
//     member ends it with Putuskan in Pengaturan → Integrasi.
//
// A connection is an ai_connections row of kind "oauth", so everything a
// personal token has (scopes, audit "lewat <AI>", limits, revocation on a
// new password) holds for it too.

const (
	oauthAccessPrefix  = "spc_at_"
	oauthRefreshPrefix = "spc_rt_"
	oauthClientPrefix  = "spc_cl_"
	oauthCodeTTL       = 5 * time.Minute
	oauthAccessTTL     = time.Hour
	oauthRefreshTTL    = 60 * 24 * time.Hour
)

// oauthDefaultScopes are given when a client asks for none it knows.
var oauthDefaultScopes = []string{api.ScopeRemindersRead, api.ScopeRemindersWrite, api.ScopeTasksRead}

func (s *Server) mcpResource() string  { return s.origin() + "/mcp" }
func (s *Server) restResource() string { return s.origin() + "/api/ai/v1" }

// oauthResource reads the resource parameter: the canonical URI of /mcp or
// of the REST API. A client that names none, or the origin itself, means
// /mcp. ok is false for anything else (another server's URI).
func (s *Server) oauthResource(v string) (string, bool) {
	v = strings.TrimRight(strings.TrimSpace(v), "/")
	switch v {
	case "", s.origin(), s.mcpResource():
		return s.mcpResource(), true
	case s.restResource():
		return s.restResource(), true
	}
	return "", false
}

// oauthScopes reads a scope parameter into the scopes Space knows, in a
// stable order. Scopes it does not know (openid, offline_access, …) are
// left out; none known gives the default.
func oauthScopes(v string) []string {
	known := api.AIScopesOAuth()
	out := []string{}
	for _, sc := range strings.Fields(v) {
		if slices.Contains(known, sc) && !slices.Contains(out, sc) {
			out = append(out, sc)
		}
	}
	if len(out) == 0 {
		out = slices.Clone(oauthDefaultScopes)
	}
	slices.Sort(out)
	return out
}

// oauthAsked reports whether a scope parameter names any scope Space
// knows.
func oauthAsked(v string) bool {
	known := api.AIScopesOAuth()
	return slices.ContainsFunc(strings.Fields(v), func(sc string) bool { return slices.Contains(known, sc) })
}

func oauthCORS(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, MCP-Protocol-Version, Mcp-Method, Mcp-Name, Last-Event-ID")
	h.Set("Access-Control-Expose-Headers", "WWW-Authenticate, Retry-After")
	h.Set("Access-Control-Max-Age", "600")
}

// oauthPreflight answers a browser's CORS preflight of a public endpoint
// (a web-based MCP client, the MCP Inspector).
func oauthPreflight(w http.ResponseWriter, r *http.Request) {
	oauthCORS(w)
	w.WriteHeader(http.StatusNoContent)
}

func oauthJSON(w http.ResponseWriter, status int, v any) {
	oauthCORS(w)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	writeJSON(w, status, v)
}

// oauthError answers an OAuth error (RFC 6749 §5.2) with a description an
// AI can pass on to its member.
func oauthError(w http.ResponseWriter, status int, code, description string) {
	oauthJSON(w, status, map[string]string{"error": code, "error_description": description})
}

// protectedResourceMetadata answers RFC 9728 for /mcp (and the REST API).
func (s *Server) protectedResourceMetadata(resource string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res := s.mcpResource()
		if resource == "rest" {
			res = s.restResource()
		}
		oauthCORS(w)
		w.Header().Set("Cache-Control", "public, max-age=300")
		writeJSON(w, http.StatusOK, map[string]any{
			"resource":                 res,
			"authorization_servers":    []string{s.origin()},
			"scopes_supported":         api.AIScopesOAuth(),
			"bearer_methods_supported": []string{"header"},
			"resource_name":            "Himasif Space",
			"resource_documentation":   s.origin() + "/developers#oauth",
			// Not in RFC 9728; some clients show it beside resource_name.
			"logo_uri": s.spaceLogoURI(),
		})
	}
}

// authorizationServerMetadata answers RFC 8414.
func (s *Server) authorizationServerMetadata(w http.ResponseWriter, r *http.Request) {
	o := s.origin()
	oauthCORS(w)
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         o,
		"authorization_endpoint":                         o + "/oauth/authorize",
		"token_endpoint":                                 o + "/oauth/token",
		"registration_endpoint":                          o + "/oauth/register",
		"revocation_endpoint":                            o + "/oauth/revoke",
		"scopes_supported":                               api.AIScopesOAuth(),
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"revocation_endpoint_auth_methods_supported":     []string{"none"},
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
		"service_documentation":                          o + "/developers#oauth",
		"ui_locales_supported":                           []string{"id"},
		// Not in RFC 8414; some clients show it in their connector dialog.
		"logo_uri": s.spaceLogoURI(),
	})
}

// --- Clients ---------------------------------------------------------------

// oauthRedirectOK reports whether a redirect URI may be registered: https,
// http on a loopback address (a desktop app), or a private-use scheme of
// a native app named like a domain (com.example.app:/cb, RFC 8252 §7.1).
// Never a fragment.
func oauthRedirectOK(v string) bool {
	u, err := url.Parse(v)
	if err != nil || u.Fragment != "" || strings.Contains(v, "#") || len(v) > 512 {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return u.Host != "" && u.User == nil
	case "http":
		return isLoopbackHost(u.Hostname()) && u.User == nil
	case "", "javascript", "data", "file", "vbscript", "blob", "about":
		return false
	}
	return strings.Contains(u.Scheme, ".")
}

func isLoopbackHost(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(h)
	return err == nil && a.IsLoopback()
}

// oauthRedirectMatches compares a redirect URI with a registered one:
// exactly, except that a loopback http URI may use any port (RFC 8252
// §7.3).
func oauthRedirectMatches(registered, got string) bool {
	if registered == got {
		return true
	}
	a, err1 := url.Parse(registered)
	b, err2 := url.Parse(got)
	if err1 != nil || err2 != nil || a.Scheme != "http" || b.Scheme != "http" || !isLoopbackHost(a.Hostname()) {
		return false
	}
	return a.Hostname() == b.Hostname() && a.Path == b.Path && a.RawQuery == b.RawQuery
}

// oauthRegister answers Dynamic Client Registration (RFC 7591). Every
// client is public: whatever auth method it asks for, it is registered
// with "none" and told so.
func (s *Server) oauthRegister(w http.ResponseWriter, r *http.Request) {
	if !s.oauthRegLimit.allow("ip:"+clientIP(r), s.now()) {
		w.Header().Set("Retry-After", "3600")
		oauthError(w, http.StatusTooManyRequests, "rate_limited", "Terlalu banyak pendaftaran klien dari alamat ini (10 per jam).")
		return
	}
	var in struct {
		RedirectURIs []string `json:"redirect_uris"`
		ClientName   string   `json:"client_name"`
		ClientURI    string   `json:"client_uri"`
		LogoURI      string   `json:"logo_uri"`
		GrantTypes   []string `json:"grant_types"`
		Scope        string   `json:"scope"`
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil || json.Unmarshal(body, &in) != nil {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "Isi pendaftaran harus JSON.")
		return
	}
	if len(in.RedirectURIs) == 0 || len(in.RedirectURIs) > 10 {
		oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "redirect_uris wajib diisi (1–10 alamat).")
		return
	}
	for _, u := range in.RedirectURIs {
		if !oauthRedirectOK(u) {
			oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "Redirect URI harus https, http localhost, atau skema aplikasi (com.contoh.app:/…), tanpa fragmen: "+u)
			return
		}
	}
	for _, g := range in.GrantTypes {
		if g != "authorization_code" && g != "refresh_token" {
			oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "grant_types hanya authorization_code dan refresh_token.")
			return
		}
	}
	name := oauthClip(strings.TrimSpace(in.ClientName), 200)
	b := make([]byte, 18)
	rand.Read(b)
	now := s.now().UTC()
	c := store.OAuthClient{
		ClientID: oauthClientPrefix + base64.RawURLEncoding.EncodeToString(b), Kind: "dcr", Name: name,
		RedirectURIs: in.RedirectURIs, LogoURI: httpsOnly(in.LogoURI), ClientURI: httpsOnly(in.ClientURI),
		Metadata: body, CreatedAt: now, FetchedAt: now,
	}
	if err := s.store.SaveOAuthClient(r.Context(), c); err != nil {
		s.internal(w, r, err)
		return
	}
	s.log.Info("oauth.register", "request_id", requestID(r.Context()), "client_id", c.ClientID, "client_name", name, "user_agent", r.UserAgent())
	out := map[string]any{
		"client_id": c.ClientID, "client_id_issued_at": now.Unix(), "client_name": name,
		"redirect_uris": c.RedirectURIs, "grant_types": []string{"authorization_code", "refresh_token"},
		"response_types": []string{"code"}, "token_endpoint_auth_method": "none",
		"scope": strings.Join(api.AIScopesOAuth(), " "),
	}
	if c.LogoURI != "" {
		out["logo_uri"] = c.LogoURI
	}
	if c.ClientURI != "" {
		out["client_uri"] = c.ClientURI
	}
	oauthJSON(w, http.StatusCreated, out)
}

// oauthClip cuts v to n runes, as is: no ellipsis, since a client name
// is stored and compared, not only shown.
func oauthClip(v string, n int) string {
	r := []rune(v)
	if len(r) > n {
		return string(r[:n])
	}
	return v
}

func httpsOnly(v string) string {
	u, err := url.Parse(strings.TrimSpace(v))
	if err != nil || u.Scheme != "https" || u.Host == "" || len(v) > 512 {
		return ""
	}
	return u.String()
}

// isCIMD reports whether a client_id is the URL of a Client ID Metadata
// Document: https, a path, no fragment, no credentials.
func isCIMD(clientID string) bool {
	u, err := url.Parse(clientID)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Fragment == "" &&
		u.Path != "" && u.Path != "/" && len(clientID) <= 512
}

var errClientUnknown = errors.New("oauth client unknown")

// oauthClient finds a client: registered, or by its metadata document,
// which is fetched again after a day (the cached one is kept when that
// fails).
func (s *Server) oauthClient(ctx context.Context, clientID string) (store.OAuthClient, error) {
	c, err := s.store.OAuthClient(ctx, clientID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return c, err
	}
	found := err == nil
	if !isCIMD(clientID) {
		if !found {
			return c, errClientUnknown
		}
		return c, nil
	}
	if found && s.now().Sub(c.FetchedAt) < 24*time.Hour {
		return c, nil
	}
	fresh, ferr := s.fetchClientMetadata(ctx, clientID)
	if ferr != nil {
		s.log.Info("oauth.cimd_failed", "client_id", clientID, "err", ferr)
		if found {
			return c, nil
		}
		return c, ferr
	}
	if found {
		fresh.CreatedAt = c.CreatedAt
	}
	return fresh, s.store.SaveOAuthClient(ctx, fresh)
}

// cimdClient fetches metadata documents: only public addresses (checked
// on the address actually dialled, so DNS cannot point it inward), no
// redirects, five seconds. Tests replace it.
var cimdClient = &http.Client{
	Timeout: 5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
	Transport: &http.Transport{
		Proxy: nil,
		DialContext: (&net.Dialer{Timeout: 5 * time.Second, Control: func(network, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			a, err := netip.ParseAddr(host)
			if err != nil || !publicAddr(a) {
				return errors.New("alamat bukan publik")
			}
			return nil
		}}).DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
		MaxIdleConns:          2,
		IdleConnTimeout:       30 * time.Second,
	},
}

// publicAddr reports whether an address is on the public internet.
func publicAddr(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsMulticast() || a.IsUnspecified() || a.IsInterfaceLocalMulticast() {
		return false
	}
	for _, p := range []string{"100.64.0.0/10", "0.0.0.0/8", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4", "64:ff9b::/96", "2001:db8::/32"} {
		if netip.MustParsePrefix(p).Contains(a) {
			return false
		}
	}
	return true
}

// fetchClientMetadata fetches and checks a Client ID Metadata Document.
func (s *Server) fetchClientMetadata(ctx context.Context, clientID string) (store.OAuthClient, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, clientID, nil)
	if err != nil {
		return store.OAuthClient{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "HimasifSpace-OAuth/1")
	resp, err := cimdClient.Do(req)
	if err != nil {
		s.log.Info("oauth.cimd_fetch", "client_id", clientID, "err", err)
		return store.OAuthClient{}, errors.New("alamatnya tidak bisa dihubungi dari server Space (bukan alamat publik, atau tidak menjawab dalam 5 detik)")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return store.OAuthClient{}, errors.New("alamatnya menjawab " + resp.Status + ", bukan 200")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10+1))
	if err != nil {
		return store.OAuthClient{}, err
	}
	if len(body) > 64<<10 {
		return store.OAuthClient{}, errors.New("dokumennya lebih dari 64 KB")
	}
	var doc struct {
		ClientID     string   `json:"client_id"`
		ClientName   string   `json:"client_name"`
		ClientURI    string   `json:"client_uri"`
		LogoURI      string   `json:"logo_uri"`
		RedirectURIs []string `json:"redirect_uris"`
		AuthMethod   string   `json:"token_endpoint_auth_method"`
		AuthMethods  []string `json:"token_endpoint_auth_methods_supported"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return store.OAuthClient{}, errors.New("isinya bukan JSON")
	}
	if doc.ClientID != clientID {
		return store.OAuthClient{}, errors.New("client_id di dalam dokumen berbeda dengan alamatnya")
	}
	if !cimdPublicOK(doc.AuthMethod, doc.AuthMethods) {
		return store.OAuthClient{}, errors.New("AI ini hanya mau masuk dengan " + doc.AuthMethod + ", sedangkan Space hanya menerima klien publik (token_endpoint_auth_method none)")
	}
	if len(doc.RedirectURIs) == 0 || len(doc.RedirectURIs) > 10 {
		return store.OAuthClient{}, errors.New("redirect_uris di dokumen kosong atau lebih dari 10")
	}
	for _, u := range doc.RedirectURIs {
		if !oauthRedirectOK(u) {
			return store.OAuthClient{}, errors.New("redirect URI di dokumen tidak diizinkan: " + oauthClip(u, 120))
		}
	}
	now := s.now().UTC()
	return store.OAuthClient{ClientID: clientID, Kind: "cimd", Name: oauthClip(strings.TrimSpace(doc.ClientName), 200),
		RedirectURIs: doc.RedirectURIs, LogoURI: httpsOnly(doc.LogoURI), ClientURI: httpsOnly(doc.ClientURI),
		Metadata: body, CreatedAt: now, FetchedAt: now}, nil
}

// cimdPublicOK reports whether a client of a metadata document may be
// served as a public client. Space's metadata offers only "none" at the
// token endpoint, and a client picks a method both sides support, so a
// document that prefers another method (ChatGPT's says private_key_jwt)
// but lists "none" among the methods it supports is fine: it will send
// no client authentication, and PKCE binds the code to it (#128).
func cimdPublicOK(method string, supported []string) bool {
	return method == "" || method == "none" || slices.Contains(supported, "none")
}

// oauthClientName is what the member sees: the client's name, or the
// host it sends the member back to. An AI that registers under its
// company's name is called by its own (oauthKnownAI).
func oauthClientName(c store.OAuthClient) string {
	if n := oauthKnownAI(c); n != "" {
		return n
	}
	if c.Name != "" {
		return c.Name
	}
	if u, err := url.Parse(c.ClientID); err == nil && isCIMD(c.ClientID) {
		return u.Hostname()
	}
	if len(c.RedirectURIs) > 0 {
		if u, err := url.Parse(c.RedirectURIs[0]); err == nil && u.Hostname() != "" {
			return u.Hostname()
		}
	}
	return "AI tanpa nama"
}

// geminiRedirectHost is where Gemini's custom connectors come back to:
// Gemini registers with Dynamic Client Registration as client_name
// "Google" and a redirect URI on this host (#134).
const geminiRedirectHost = "oauth-redirect.googleusercontent.com"

// oauthKnownAI is the name of an AI Space knows by more than its client
// name, "" for the others: Gemini by its redirect host or its client_uri
// on gemini.google.com, unless its name already says Gemini (a "Gemini
// CLI" stays one).
func oauthKnownAI(c store.OAuthClient) string {
	if strings.Contains(strings.ToLower(c.Name), "gemini") {
		return ""
	}
	gemini := false
	for _, ru := range c.RedirectURIs {
		if u, err := url.Parse(ru); err == nil && strings.EqualFold(u.Hostname(), geminiRedirectHost) {
			gemini = true
		}
	}
	if u, err := url.Parse(c.ClientURI); err == nil && strings.EqualFold(u.Hostname(), "gemini.google.com") {
		gemini = true
	}
	if gemini {
		return "Gemini"
	}
	return ""
}

// --- Tokens ------------------------------------------------------------------

func newSecret(prefix string) (string, []byte) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	t := prefix + base64.RawURLEncoding.EncodeToString(b)
	return t, auth.HashToken(t)
}

// pkceOK checks a code verifier against an S256 challenge (RFC 7636).
func pkceOK(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	for _, c := range verifier {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune("-._~", c)) {
			return false
		}
	}
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:]) == challenge
}

type oauthTokens struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

// issueTokens makes an access and a refresh token for a connection.
func (s *Server) issueTokens(ctx context.Context, q store.Querier, cid id.ID, scopes []string, now time.Time) (oauthTokens, error) {
	at, ah := newSecret(oauthAccessPrefix)
	rt, rh := newSecret(oauthRefreshPrefix)
	if err := s.store.CreateOAuthToken(ctx, q, ah, store.OAuthToken{ConnectionID: cid, Kind: "access", Scopes: scopes, CreatedAt: now, ExpiresAt: now.Add(oauthAccessTTL)}); err != nil {
		return oauthTokens{}, err
	}
	if err := s.store.CreateOAuthToken(ctx, q, rh, store.OAuthToken{ConnectionID: cid, Kind: "refresh", Scopes: scopes, CreatedAt: now, ExpiresAt: now.Add(oauthRefreshTTL)}); err != nil {
		return oauthTokens{}, err
	}
	return oauthTokens{AccessToken: at, TokenType: "Bearer", ExpiresIn: int(oauthAccessTTL / time.Second), RefreshToken: rt, Scope: strings.Join(scopes, " ")}, s.store.SweepOAuth(ctx, q, now)
}

// oauthForm reads a token or revocation request: a form as RFC 6749 asks,
// or JSON, which some clients send. client_id may also come in Basic auth
// (with an empty secret).
func oauthForm(r *http.Request) url.Values {
	v := url.Values{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var m map[string]any
		if json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&m) == nil {
			for k, x := range m {
				if s, ok := x.(string); ok {
					v.Set(k, s)
				}
			}
		}
	} else {
		r.Body = http.MaxBytesReader(nil, r.Body, 16<<10)
		if r.ParseForm() == nil {
			v = r.PostForm
		}
	}
	if user, _, ok := r.BasicAuth(); ok && v.Get("client_id") == "" {
		if u, err := url.QueryUnescape(user); err == nil {
			v.Set("client_id", u)
		}
	}
	return v
}

// oauthToken answers the token endpoint.
func (s *Server) oauthToken(w http.ResponseWriter, r *http.Request) {
	if !s.oauthTokenLimit.allow("ip:"+clientIP(r), s.now()) {
		w.Header().Set("Retry-After", "60")
		oauthError(w, http.StatusTooManyRequests, "rate_limited", "Terlalu banyak permintaan token dari alamat ini. Coba lagi sebentar lagi.")
		return
	}
	f := oauthForm(r)
	switch f.Get("grant_type") {
	case "authorization_code":
		s.oauthCodeGrant(w, r, f)
	case "refresh_token":
		s.oauthRefreshGrant(w, r, f)
	case "":
		oauthError(w, http.StatusBadRequest, "invalid_request", "grant_type wajib diisi.")
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type", "Hanya authorization_code dan refresh_token.")
	}
}

// grantFail is a token request refused after a change that must be kept
// (a connection revoked for a reused code or refresh token).
type grantFail struct{ code, description string }

// assertionClient is the client a client assertion (private_key_jwt,
// RFC 7523) names, read without checking its signature: Space treats every
// client as public, so the assertion proves nothing more than a client_id
// would, and the code stays bound to the client and its PKCE verifier. It
// lets a client that authenticates anyway, without sending client_id, in.
func assertionClient(f url.Values) string {
	if f.Get("client_assertion_type") != "urn:ietf:params:oauth:client-assertion-type:jwt-bearer" {
		return ""
	}
	parts := strings.Split(f.Get("client_assertion"), ".")
	if len(parts) != 3 {
		return ""
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return ""
	}
	var c struct{ Iss, Sub string }
	if json.Unmarshal(b, &c) != nil || c.Sub == "" || c.Sub != c.Iss {
		return ""
	}
	return c.Sub
}

func (s *Server) oauthCodeGrant(w http.ResponseWriter, r *http.Request, f url.Values) {
	code, verifier, clientID := f.Get("code"), f.Get("code_verifier"), f.Get("client_id")
	if clientID == "" {
		clientID = assertionClient(f)
	}
	if code == "" || verifier == "" || clientID == "" {
		oauthError(w, http.StatusBadRequest, "invalid_request", "code, code_verifier dan client_id wajib diisi.")
		return
	}
	var resource string
	if v := f.Get("resource"); v != "" {
		res, ok := s.oauthResource(v)
		if !ok {
			oauthError(w, http.StatusBadRequest, "invalid_target", "resource harus "+s.mcpResource()+".")
			return
		}
		resource = res
	}
	client, err := s.store.OAuthClient(r.Context(), clientID)
	if err != nil {
		oauthError(w, http.StatusUnauthorized, "invalid_client", "client_id tidak dikenal Space.")
		return
	}
	now := s.now().UTC()
	hash := auth.HashToken(code)
	var out oauthTokens
	var fail *grantFail
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		c, err := s.store.OAuthCodeForUpdate(r.Context(), q, hash)
		if errors.Is(err, store.ErrNotFound) {
			fail = &grantFail{"invalid_grant", "Kode otorisasi tidak dikenal."}
			return nil
		}
		if err != nil {
			return err
		}
		if c.UsedAt != nil {
			// A code used twice: whoever used it first may not be the AI.
			if c.ConnectionID != nil {
				if _, err := s.store.RevokeAIConnectionByID(r.Context(), q, *c.ConnectionID, "code_reuse", now); err != nil {
					return err
				}
			}
			fail = &grantFail{"invalid_grant", "Kode otorisasi sudah dipakai; koneksi yang dibuat dengannya diputus. Minta izin lagi."}
			return nil
		}
		refuse := func(desc string) error {
			fail = &grantFail{"invalid_grant", desc}
			return s.store.UseOAuthCode(r.Context(), q, hash, nil, now)
		}
		switch {
		case !now.Before(c.ExpiresAt):
			return refuse("Kode otorisasi kedaluwarsa (5 menit). Minta izin lagi.")
		case c.ClientID != clientID:
			return refuse("Kode otorisasi ini untuk klien lain.")
		case f.Get("redirect_uri") != "" && f.Get("redirect_uri") != c.RedirectURI:
			return refuse("redirect_uri berbeda dengan saat meminta izin.")
		case resource != "" && resource != c.Resource:
			return refuse("resource berbeda dengan saat meminta izin.")
		case !pkceOK(verifier, c.CodeChallenge):
			return refuse("code_verifier tidak cocok (PKCE S256).")
		}
		u, err := s.store.UserForUpdate(r.Context(), q, c.UserID)
		if err != nil {
			return err
		}
		if u.DisabledAt != nil {
			return refuse("Akun Space ini dinonaktifkan.")
		}
		// "Selalu minta persetujuanku di Space" stays with the AI, as the
		// Izinkan page said, when it is connected again (#134): read before
		// the connection it replaces is revoked.
		agent := aiAgentOf(oauthClientName(client))
		inSpace, err := s.store.AIConfirmInSpaceFor(r.Context(), q, u.ID, client.ClientID, agent, now)
		if err != nil {
			return err
		}
		// Connecting the same AI again replaces the connection it had.
		old, err := s.store.ActiveOAuthConnections(r.Context(), q, u.ID, clientID, now)
		if err != nil {
			return err
		}
		for _, o := range old {
			if _, err := s.store.RevokeAIConnectionByID(r.Context(), q, o.ID, "replaced", now); err != nil {
				return err
			}
		}
		n, err := s.store.CountAIConnections(r.Context(), q, u.ID, now)
		if err != nil {
			return err
		}
		if n >= aiMaxConnections {
			fail = &grantFail{"access_denied", "Sudah ada 10 AI atau token yang terhubung ke akun ini. Putuskan yang tidak dipakai di Space (Pengaturan → Integrasi)."}
			return s.store.UseOAuthCode(r.Context(), q, hash, nil, now)
		}
		cid := client.ClientID
		conn := store.AIConnection{ID: id.New(), UserID: u.ID, Kind: "oauth", Name: oauthClip(oauthClientName(client), 60),
			Scopes: c.Scopes, CreatedAt: now, ClientID: &cid, Resource: c.Resource, Agent: agent, ConfirmInSpace: inSpace}
		if err := s.store.CreateAIConnection(r.Context(), q, conn, nil); err != nil {
			return err
		}
		if err := s.store.UseOAuthCode(r.Context(), q, hash, &conn.ID, now); err != nil {
			return err
		}
		uid := u.ID
		if err := s.store.Audit(r.Context(), q, store.AuditEvent{ActorUserID: &uid, ActorKind: u.Kind, Action: "ai.oauth_connect", Source: "api",
			TargetType: "ai_connection", TargetID: &conn.ID, RequestID: requestID(r.Context()), OccurredAt: now,
			After: map[string]any{"name": conn.Name, "clientId": cid, "scopes": c.Scopes, "resource": c.Resource, "replaced": len(old)}}); err != nil {
			return err
		}
		out, err = s.issueTokens(r.Context(), q, conn.ID, c.Scopes, now)
		return err
	})
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if fail != nil {
		s.log.Info("oauth.refused", "request_id", requestID(r.Context()), "grant", "authorization_code", "client_id", clientID, "error", fail.description)
		oauthError(w, http.StatusBadRequest, fail.code, fail.description)
		return
	}
	oauthJSON(w, http.StatusOK, out)
}

func (s *Server) oauthRefreshGrant(w http.ResponseWriter, r *http.Request, f url.Values) {
	rt := f.Get("refresh_token")
	if !strings.HasPrefix(rt, oauthRefreshPrefix) {
		oauthError(w, http.StatusBadRequest, "invalid_grant", "refresh_token tidak dikenal.")
		return
	}
	now := s.now().UTC()
	hash := auth.HashToken(rt)
	var out oauthTokens
	var fail *grantFail
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		t, c, err := s.store.OAuthTokenForUpdate(r.Context(), q, hash)
		if errors.Is(err, store.ErrNotFound) || (err == nil && t.Kind != "refresh") {
			fail = &grantFail{"invalid_grant", "refresh_token tidak dikenal."}
			return nil
		}
		if err != nil {
			return err
		}
		cid := f.Get("client_id")
		switch {
		case c.RevokedAt != nil:
			fail = &grantFail{"invalid_grant", "Koneksi ini sudah diputus di Space. Minta izin lagi."}
			return nil
		case cid != "" && (c.ClientID == nil || *c.ClientID != cid):
			fail = &grantFail{"invalid_grant", "refresh_token ini milik klien lain."}
			return nil
		case t.UsedAt != nil:
			// Rotated already: a copy is in someone else's hands.
			fail = &grantFail{"invalid_grant", "refresh_token ini sudah pernah dipakai; demi keamanan koneksinya diputus. Minta izin lagi."}
			_, err := s.store.RevokeAIConnectionByID(r.Context(), q, c.ID, "refresh_reuse", now)
			return err
		case !now.Before(t.ExpiresAt):
			fail = &grantFail{"invalid_grant", "refresh_token kedaluwarsa. Minta izin lagi."}
			return nil
		}
		scopes := t.Scopes
		if v := f.Get("scope"); v != "" {
			scopes = []string{}
			for _, sc := range strings.Fields(v) {
				if !slices.Contains(t.Scopes, sc) {
					fail = &grantFail{"invalid_scope", "Scope " + sc + " tidak termasuk izin koneksi ini."}
					return nil
				}
				if !slices.Contains(scopes, sc) {
					scopes = append(scopes, sc)
				}
			}
			slices.Sort(scopes)
		}
		u, err := s.store.UserForUpdate(r.Context(), q, c.UserID)
		if err != nil {
			return err
		}
		if u.DisabledAt != nil {
			fail = &grantFail{"invalid_grant", "Akun Space ini dinonaktifkan."}
			return nil
		}
		if err := s.store.UseOAuthToken(r.Context(), q, hash, now); err != nil {
			return err
		}
		out, err = s.issueTokens(r.Context(), q, c.ID, scopes, now)
		return err
	})
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if fail != nil {
		s.log.Info("oauth.refused", "request_id", requestID(r.Context()), "grant", "refresh_token", "error", fail.description)
		oauthError(w, http.StatusBadRequest, fail.code, fail.description)
		return
	}
	oauthJSON(w, http.StatusOK, out)
}

// oauthRevoke answers RFC 7009: an access or refresh token ends its whole
// connection. Unknown tokens are answered the same, as the RFC asks.
func (s *Server) oauthRevoke(w http.ResponseWriter, r *http.Request) {
	f := oauthForm(r)
	tok := f.Get("token")
	if tok == "" {
		oauthError(w, http.StatusBadRequest, "invalid_request", "token wajib diisi.")
		return
	}
	if strings.HasPrefix(tok, oauthAccessPrefix) || strings.HasPrefix(tok, oauthRefreshPrefix) {
		now := s.now().UTC()
		err := s.store.Tx(r.Context(), func(q store.Querier) error {
			_, c, err := s.store.OAuthTokenForUpdate(r.Context(), q, auth.HashToken(tok))
			if errors.Is(err, store.ErrNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			if cid := f.Get("client_id"); cid != "" && (c.ClientID == nil || *c.ClientID != cid) {
				return nil
			}
			done, err := s.store.RevokeAIConnectionByID(r.Context(), q, c.ID, "client", now)
			if err != nil || !done {
				return err
			}
			uid := c.UserID
			return s.store.Audit(r.Context(), q, store.AuditEvent{ActorUserID: &uid, ActorKind: api.AccountPerson, Action: "ai.revoke", Source: "ai",
				TargetType: "ai_connection", TargetID: &c.ID, RequestID: "ai:" + c.ID.String() + ":" + requestID(r.Context()), OccurredAt: now,
				After: map[string]any{"name": c.Name, "via": c.Name, "by": "client"}})
		})
		if err != nil {
			s.internal(w, r, err)
			return
		}
	}
	oauthCORS(w)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}
