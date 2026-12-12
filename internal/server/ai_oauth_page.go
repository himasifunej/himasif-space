package server

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// The Izinkan page of OAuth (/oauth/authorize): a page of the server, no
// wasm, light on a phone, in the Sarang look of A+Ace: Ace's island says
// what is happening, the card shows the AI, what it may do in plain
// words, where the member goes back to, and Izinkan / Tolak.

//go:embed ai_oauth.html
var oauthPageHTML string

var oauthPage = template.Must(template.Must(template.New("oauth").Parse(oauthPageHTML)).Parse(spacePageTmpl))

// aiLogos are the logos of AIs the page knows, by a word of the client's
// name in lower case, as paths served by Space (ai_logos/, the marks of
// Pengaturan → Integrasi). An AI without one gets its initials.
var aiLogos = map[string]string{
	"muse":    "/oauth/logo/muse.svg",
	"claude":  "/oauth/logo/claude.svg",
	"gemini":  "/oauth/logo/gemini.svg",
	"chatgpt": "/oauth/logo/openai-blossom-black.svg",
	"openai":  "/oauth/logo/openai-blossom-black.svg",
}

//go:embed ai_logos/*.svg
var aiLogoFiles embed.FS

// oauthLogo serves the AI marks of the Izinkan page.
func oauthLogo(w http.ResponseWriter, r *http.Request) {
	b, err := aiLogoFiles.ReadFile("ai_logos/" + path.Base(r.PathValue("file")))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.Write(b)
}

// aiAgentOf is the AI of Pengaturan → Integrasi (api.AIAgents) a client's
// name says it is, so its connection shows that AI's mark.
func aiAgentOf(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "muse"):
		return api.AIAgentMuse
	case strings.Contains(n, "claude"):
		return api.AIAgentClaude
	case strings.Contains(n, "chatgpt"), strings.Contains(n, "openai"):
		return api.AIAgentChatGPT
	case strings.Contains(n, "gemini"):
		return api.AIAgentGemini
	}
	return api.AIAgentOther
}

// oauthUnknownAI is the error view's words for an AI Space cannot use;
// what exactly went wrong goes under Detail.
const oauthUnknownAI = "AI yang membuka halaman ini belum terdaftar di Space, jadi Space tidak memberinya izin apa pun. Tidak ada data yang dibagikan."

// oauthParams are the parameters of an authorization request, carried
// through the login and consent forms unchanged.
var oauthParams = []string{"client_id", "redirect_uri", "response_type", "scope", "state", "code_challenge", "code_challenge_method", "resource"}

// oauthScopeView is one row of the Izinkan list: ticked when it fits the
// member and the AI asked for it (or asked for nothing Space knows), and
// shown disabled with its reason when it does not fit their roles.
type oauthScopeView struct {
	Name, Label, Reason string
	Checked, Disabled   bool
	// Group is the scope's kind (read, prepare, write) and Noun what it
	// is about in a few words, for the summary above the list.
	Group, Noun string
}

// oauthGroupView is one kind of scope in the Izinkan list, and its line
// in the summary: what the AI may read, what it may prepare for the
// member to approve, what it may write on their behalf.
type oauthGroupView struct {
	Key, Title, Sub string
	Scopes          []oauthScopeView
	// On and Fit count the ticked scopes and those that fit the member.
	On, Fit int
	// Line is the group's summary of the ticked scopes, "" when none is.
	Line string
}

// oauthGroups are the kinds of scope in the order the page shows them,
// with the scopes of each and a few words for the summary. A scope not
// named here reads when it ends in ":read" and writes otherwise.
var oauthGroups = []struct {
	key, title, sub string
	nouns           [][2]string
}{
	{"read", "Membaca", "Hanya yang boleh kamu lihat sendiri.", [][2]string{
		{api.ScopeRemindersRead, "Pengingat"}, {api.ScopeTasksRead, "tugas"}, {"notes:read", "Catatan"},
		{"knowledge:read", "Pengetahuan HIMASIF"}, {"members:read", "nama anggota"}, {"reflections:read", "refleksi"}, {"monitor:read", "pemantauan BPH"}}},
	{"prepare", "Menyiapkan, kamu setujui dulu", "", [][2]string{
		{"tasks:evidence", "setoran bukti"}, {api.ScopeTasksWrite, "tugas baru"}, {"ping:send", "Ping"}, {"tasks:review", "ACC bukti"}, {"knowledge:propose", "usulan Pengetahuan"}}},
	{"write", "Menulis atas namamu", "", [][2]string{
		{api.ScopeRemindersWrite, "Pengingat"}, {"notes:write", "Catatan"}, {"reflections:write", "refleksimu"}}},
}

func oauthScopeKind(scope string) (group, noun string) {
	for _, g := range oauthGroups {
		for _, n := range g.nouns {
			if n[0] == scope {
				return g.key, n[1]
			}
		}
	}
	if strings.HasSuffix(scope, ":read") {
		return "read", api.AIScopeText(scope)
	}
	return "write", api.AIScopeText(scope)
}

// oauthJoin says a list in Indonesian, at most three items and the count
// of the rest: "Pengingat, tugas, Catatan, dan 2 lainnya".
func oauthJoin(items []string) string {
	switch {
	case len(items) == 0:
		return ""
	case len(items) == 1:
		return items[0]
	case len(items) > 3:
		return strings.Join(items[:3], ", ") + ", dan " + strconv.Itoa(len(items)-3) + " lainnya"
	}
	return strings.Join(items[:len(items)-1], ", ") + " dan " + items[len(items)-1]
}

// Where a prepared action is approved (#125): in the chat with the AI,
// unless the member switched on "Selalu minta persetujuanku di Space" for
// this AI (oauthConfirmInSpace). The page's script says the same.
const (
	oauthPrepareChat  = "Baru dijalankan setelah kamu setujui di chat, dan bisa kamu batalkan di Space."
	oauthPrepareSpace = "Baru terkirim setelah kamu setujui di Space."
)

// oauthPrepareSub is the "prepare" group's words under its title.
func oauthPrepareSub(inSpace bool) string {
	if inSpace {
		return "Tidak ada yang terkirim sebelum kamu menyetujuinya di Space."
	}
	return "AI-mu menanyakannya dulu di chat; yang dijalankan tercatat di Space dan bisa dibatalkan."
}

// oauthGroupLine is a group's line in the summary for the ticked nouns;
// inSpace says where prepared actions are approved.
func oauthGroupLine(group string, nouns []string, client string, inSpace bool) string {
	if len(nouns) == 0 {
		return ""
	}
	switch group {
	case "read":
		return "Melihat " + oauthJoin(nouns) + "."
	case "prepare":
		if inSpace {
			return "Menyiapkan " + oauthJoin(nouns) + ". " + oauthPrepareSpace
		}
		return "Menyiapkan " + oauthJoin(nouns) + ". " + oauthPrepareChat
	}
	return "Mengubah " + oauthJoin(nouns) + " atas namamu, tercatat “lewat " + client + "”."
}

// oauthGroupViews sorts the Izinkan list into its groups and writes each
// group's summary line, as the page's script does again on every change.
func oauthGroupViews(scopes []oauthScopeView, client string, inSpace bool) ([]oauthGroupView, int, int) {
	out := []oauthGroupView{}
	on, fit := 0, 0
	for _, g := range oauthGroups {
		gv := oauthGroupView{Key: g.key, Title: g.title, Sub: g.sub}
		if g.key == "prepare" {
			gv.Sub = oauthPrepareSub(inSpace)
		}
		nouns := []string{}
		for _, sc := range scopes {
			if sc.Group != g.key {
				continue
			}
			gv.Scopes = append(gv.Scopes, sc)
			if !sc.Disabled {
				gv.Fit++
			}
			if sc.Checked && !sc.Disabled {
				gv.On++
			}
		}
		if len(gv.Scopes) == 0 {
			continue
		}
		// The group's own order (what members know first), not the order
		// scopes were added in.
		rank := func(sc oauthScopeView) int {
			for i, n := range g.nouns {
				if n[0] == sc.Name {
					return i
				}
			}
			return len(g.nouns)
		}
		slices.SortStableFunc(gv.Scopes, func(a, b oauthScopeView) int { return rank(a) - rank(b) })
		for _, sc := range gv.Scopes {
			if sc.Checked && !sc.Disabled && !slices.Contains(nouns, sc.Noun) {
				nouns = append(nouns, sc.Noun)
			}
		}
		gv.Line = oauthGroupLine(g.key, nouns, client, inSpace)
		on += gv.On
		fit += gv.Fit
		out = append(out, gv)
	}
	return out, on, fit
}

type oauthView struct {
	View, Island, Title, Message string
	// ConfirmInSpace is the member's "Selalu minta persetujuanku di
	// Space" for this AI (#125), which the "prepare" line follows; the
	// Prepare words are that line's endings, for the page's script.
	ConfirmInSpace             bool
	PrepareChat, PrepareSpace  string
	ClientName, ClientHost     string
	RedirectHost               string
	Verified                   bool
	LogoURL, Monogram          string
	UserName, UserEmail, Email string
	Scopes                     []oauthScopeView
	Groups                     []oauthGroupView
	Asked, On, Fit             int
	Params                     map[string]string
	CSRF, Nonce                string
	// BackURL is where the "back" view sends the member: the redirect URI
	// with the code or error, registered by the client and checked, so it
	// may be any scheme the client registered (com.example.app:/cb too).
	BackURL template.URL
	Denied  bool
	// EmailOff and EmailOn keep Cloudflare's Email Address Obfuscation
	// off the member's email: html/template drops comments of the
	// template itself, so they are passed in as values.
	EmailOff, EmailOn template.HTML
	// Detail is what went wrong in a developer's words, under "Detail
	// untuk pengembang" of the error view, with the request's ID and time.
	Detail, RequestID, When string
	// Mood is how Ace's island looks: "" calm, "bad", "ok".
	Mood     string
	Initials string
}

// oauthRequest is a checked authorization request.
type oauthRequest struct {
	client      store.OAuthClient
	redirectURI string
	state       string
	challenge   string
	resource    string
	scopes      []string
	// asked is whether the AI named scopes Space knows; when it did not,
	// every scope that fits the member is ticked.
	asked  bool
	params map[string]string
}

// renderOAuth answers a view of the page. Its forms post only to Space
// itself (form-action 'self'): Izinkan and Tolak are answered with the
// "back" view, not a redirect, because Chrome applies form-action to every
// redirect after a form post, and an AI's redirect URI often redirects on
// (agent.meta.ai sends to muse.ai), which the browser then blocked without
// a word (#128).
func (s *Server) renderOAuth(w http.ResponseWriter, r *http.Request, status int, v oauthView) {
	v.Nonce = pageNonce()
	// The island has Ace's eyes: it needs no "Ace:" before its words.
	s.islandWords(&v)
	switch {
	case v.View == "error" || v.Message != "":
		v.Mood = "bad"
	case v.View == "back" && !v.Denied:
		v.Mood = "ok"
	}
	if v.View == "consent" {
		v.Groups, v.On, v.Fit = oauthGroupViews(v.Scopes, v.ClientName, v.ConfirmInSpace)
		v.PrepareChat, v.PrepareSpace = oauthPrepareChat, oauthPrepareSpace
		v.Initials = initials(v.UserName)
	}
	if v.View == "error" {
		v.RequestID = requestID(r.Context())
		v.When = timeutil.Format(s.now(), timeutil.Zone("Asia/Jakarta"), "2 Jan 2006, 15.04 MST")
	}
	v.EmailOff, v.EmailOn = "<!--email_off-->", "<!--/email_off-->"
	if v.CSRF == "" {
		v.CSRF = s.pageCSRF(r)
	}
	var buf bytes.Buffer
	if err := oauthPage.Execute(&buf, v); err != nil {
		s.internal(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self' https: data:; style-src 'unsafe-inline'; font-src 'self'; script-src 'nonce-"+v.Nonce+
		"'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

// islandWords drops the "Ace: " of the island's words: the island has
// Ace's eyes.
func (s *Server) islandWords(v *oauthView) {
	if rest, ok := strings.CutPrefix(v.Island, "Ace: "); ok && rest != "" {
		r := []rune(rest)
		v.Island = string(unicode.ToUpper(r[0])) + string(r[1:])
	}
}

// oauthErrorPage answers a request that cannot go back to its client (an
// unknown client, a redirect URI it did not register): on the page, never
// by redirecting to an address that is not trusted.
// detail, when given, says it in a developer's words, folded away.
func (s *Server) oauthErrorPage(w http.ResponseWriter, r *http.Request, title, message string, detail ...string) {
	s.log.Info("oauth.refused", "request_id", requestID(r.Context()), "path", r.URL.Path, "reason", title, "client_id", r.Form.Get("client_id"))
	s.renderOAuth(w, r, http.StatusBadRequest, oauthView{View: "error", Island: "Ace: sambungan ini belum bisa dilanjutkan.", Title: title, Message: message, Detail: strings.Join(detail, " ")})
}

// oauthBack sends the member back to the client with params (code or
// error), the state and the issuer (RFC 9207). A GET is redirected; a form
// post gets the "back" view, which goes on by itself and shows a link (see
// renderOAuth). name is the AI the view names.
func (s *Server) oauthBack(w http.ResponseWriter, r *http.Request, redirectURI, state string, params url.Values, name string) {
	u, _ := url.Parse(redirectURI)
	q := u.Query()
	for k, v := range params {
		q[k] = v
	}
	if state != "" {
		q.Set("state", state)
	}
	q.Set("iss", s.origin())
	u.RawQuery = q.Encode()
	if r.Method != http.MethodPost {
		http.Redirect(w, r, u.String(), http.StatusSeeOther)
		return
	}
	host := u.Host
	if host == "" {
		host = u.Scheme + ":"
	}
	if name == "" {
		name = host
	}
	denied := params.Get("code") == ""
	v := oauthView{View: "back", ClientName: name, RedirectHost: host, BackURL: template.URL(u.String()), Denied: denied}
	if denied {
		v.Island, v.Title = "Ace: izin tidak diberikan.", "Kembali ke "+name
	} else {
		v.Island, v.Title = "Ace: "+name+" sudah diizinkan.", "Mengirimmu kembali ke "+name+"…"
	}
	s.renderOAuth(w, r, http.StatusOK, v)
}

// checkOAuthRequest checks an authorization request. When the client or
// its redirect URI is wrong it answers the error page itself (ok false,
// nothing to redirect to); other errors go back to the client.
func (s *Server) checkOAuthRequest(w http.ResponseWriter, r *http.Request) (oauthRequest, bool) {
	f := r.Form
	req := oauthRequest{params: map[string]string{}}
	for _, k := range oauthParams {
		if v := f.Get(k); v != "" {
			req.params[k] = v
		}
	}
	clientID := f.Get("client_id")
	if clientID == "" {
		s.oauthErrorPage(w, r, "client_id tidak ada", "Tautan izin ini tidak lengkap: AI-nya tidak menyebut dirinya (client_id).")
		return req, false
	}
	client, err := s.oauthClient(r.Context(), clientID)
	if err != nil {
		if errors.Is(err, errClientUnknown) {
			s.oauthErrorPage(w, r, "AI ini belum dikenal Space", oauthUnknownAI, "Space tidak mengenal client_id ini. AI perlu mendaftar dulu (Dynamic Client Registration) atau memakai Client ID Metadata Document.")
			return req, false
		}
		if isCIMD(clientID) {
			s.oauthErrorPage(w, r, "AI ini belum dikenal Space", oauthUnknownAI, "Dokumen metadata AI ini ("+oauthClip(clientID, 120)+") tidak bisa dipakai: "+err.Error()+".")
			return req, false
		}
		s.internal(w, r, err)
		return req, false
	}
	req.client = client
	ru := f.Get("redirect_uri")
	if ru == "" && len(client.RedirectURIs) == 1 {
		ru = client.RedirectURIs[0]
	}
	if ru == "" || !slices.ContainsFunc(client.RedirectURIs, func(reg string) bool { return oauthRedirectMatches(reg, ru) }) {
		s.oauthErrorPage(w, r, "Alamat kembali tidak cocok", "Alamat kembali yang diminta AI ini tidak terdaftar untuknya, jadi Space tidak mengirimmu ke sana. Tidak ada izin yang diberikan.", "redirect_uri "+oauthClip(ru, 160)+" tidak terdaftar untuk client_id ini.")
		return req, false
	}
	req.redirectURI = ru
	req.state = f.Get("state")
	back := func(code, desc string) (oauthRequest, bool) {
		s.log.Info("oauth.refused", "request_id", requestID(r.Context()), "path", r.URL.Path, "client_id", clientID, "error", code, "description", desc)
		s.oauthBack(w, r, ru, req.state, url.Values{"error": {code}, "error_description": {desc}}, oauthClientName(client))
		return req, false
	}
	if f.Get("response_type") != "code" {
		return back("unsupported_response_type", "Hanya response_type=code.")
	}
	req.challenge = f.Get("code_challenge")
	if req.challenge == "" || f.Get("code_challenge_method") != "S256" || len(req.challenge) < 43 || len(req.challenge) > 128 {
		return back("invalid_request", "PKCE wajib: code_challenge dengan code_challenge_method=S256.")
	}
	res, ok := s.oauthResource(f.Get("resource"))
	if !ok {
		return back("invalid_target", "resource harus "+s.mcpResource()+".")
	}
	req.resource = res
	req.scopes = oauthScopes(f.Get("scope"))
	req.asked = oauthAsked(f.Get("scope"))
	return req, true
}

// initials are a member's for their avatar: "RP" for "Raka Pratama".
func initials(name string) string {
	out := []rune{}
	for _, w := range strings.Fields(name) {
		for _, c := range w {
			if unicode.IsLetter(c) || unicode.IsDigit(c) {
				out = append(out, unicode.ToUpper(c))
				break
			}
		}
		if len(out) == 2 {
			break
		}
	}
	if len(out) < 2 {
		return monogram(name)
	}
	return string(out)
}

// monogram is the initials an AI without a mark gets: "MC" for "MCP Inspector".
func monogram(name string) string {
	out := []rune{}
	for _, c := range name {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			out = append(out, unicode.ToUpper(c))
			if len(out) == 2 {
				break
			}
		}
	}
	if len(out) == 0 {
		return "AI"
	}
	return string(out)
}

func (s *Server) oauthBaseView(req oauthRequest) oauthView {
	name := oauthClientName(req.client)
	v := oauthView{ClientName: name, Monogram: monogram(name), Params: req.params}
	if u, err := url.Parse(req.redirectURI); err == nil {
		v.RedirectHost = u.Host
		if v.RedirectHost == "" {
			v.RedirectHost = u.Scheme + ":"
		}
	}
	if req.client.Kind == "cimd" {
		if u, err := url.Parse(req.client.ClientID); err == nil {
			v.ClientHost = u.Hostname()
			// A redirect on the host of the metadata document is vouched
			// for by that host.
			ru, _ := url.Parse(req.redirectURI)
			v.Verified = ru != nil && strings.EqualFold(ru.Hostname(), v.ClientHost)
			v.LogoURL = req.client.LogoURI
		}
	}
	for _, word := range strings.FieldsFunc(strings.ToLower(name), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) }) {
		if l := aiLogos[word]; l != "" {
			v.LogoURL = l
			break
		}
	}
	return v
}

// oauthScopeViews is the Izinkan list for u: every scope an AI may get,
// ticked by default when it fits u's roles and the AI asked for it.
func oauthScopeViews(fit []api.AIScopeFit, req oauthRequest) ([]oauthScopeView, int) {
	out := []oauthScopeView{}
	for _, f := range fit {
		on := f.Applies && (!req.asked || slices.Contains(req.scopes, f.Scope))
		g, noun := oauthScopeKind(f.Scope)
		out = append(out, oauthScopeView{Name: f.Scope, Label: f.Label, Reason: f.Reason, Checked: on, Disabled: !f.Applies, Group: g, Noun: noun})
	}
	asked := 0
	if req.asked {
		asked = len(req.scopes)
	}
	return out, asked
}

// oauthAuthorize answers GET and POST /oauth/authorize.
func (s *Server) oauthAuthorize(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := r.ParseForm(); err != nil {
		s.oauthErrorPage(w, r, "Permintaan tidak bisa dibaca", "Isi permintaan izin ini rusak atau terlalu besar.")
		return
	}
	req, ok := s.checkOAuthRequest(w, r)
	if !ok {
		return
	}
	v := s.oauthBaseView(req)
	action := ""
	if r.Method == http.MethodPost {
		action = r.PostForm.Get("action")
		// A login form needs no CSRF token: it proves who is there by
		// itself. Every other action does.
		if action != "login" && !s.checkPageCSRF(r) {
			v.View, v.Island, v.Message = "login", "Ace: halaman ini sudah lama terbuka. Masuk lagi, ya.", "Halaman kedaluwarsa. Masuk lagi untuk melanjutkan."
			v.CSRF = pageMAC("csrf", "")
			s.clearPageSession(w)
			s.renderOAuth(w, r, http.StatusForbidden, v)
			return
		}
	}
	again := func() {
		q := url.Values{}
		for k, x := range req.params {
			q.Set(k, x)
		}
		http.Redirect(w, r, "/oauth/authorize?"+q.Encode(), http.StatusSeeOther)
	}
	switch action {
	case "login":
		u, msg := s.pageLogin(r, r.PostForm.Get("email"), r.PostForm.Get("password"))
		if msg != "" {
			v.View, v.Island, v.Message, v.Email = "login", "Ace: masuk dulu, lalu izinkan "+v.ClientName+".", msg, r.PostForm.Get("email")
			s.renderOAuth(w, r, http.StatusOK, v)
			return
		}
		s.setPageSession(w, u)
		again()
		return
	case "logout":
		s.clearPageSession(w)
		again()
		return
	}
	u, signed := s.pageUser(r)
	if !signed && s.adoptWebSession(w, r) {
		return
	}
	if !signed {
		v.View, v.Island = "login", "Ace: masuk dulu, lalu izinkan "+v.ClientName+"."
		s.renderOAuth(w, r, http.StatusOK, v)
		return
	}
	if u.Kind == api.AccountOrganizationAdmin {
		s.clearPageSession(w)
		s.oauthErrorPage(w, r, "Akun admin bersama tidak bisa dipakai AI", "Hubungkan AI dari akun pribadimu sendiri. Buka tautan ini lagi, lalu masuk dengan akun pribadi.")
		return
	}
	switch action {
	case "deny":
		s.log.Info("oauth.denied", "request_id", requestID(r.Context()), "client_id", req.client.ClientID, "user_id", u.ID)
		s.oauthBack(w, r, req.redirectURI, req.state, url.Values{"error": {"access_denied"}, "error_description": {"Anggota menolak memberi izin."}}, v.ClientName)
		return
	}
	fit := s.aiScopeFit(r.Context(), u)
	v.Scopes, v.Asked = oauthScopeViews(fit, req)
	inSpace, err := s.store.AIConfirmInSpaceFor(r.Context(), s.store.DB(), u.ID, req.client.ClientID, aiAgentOf(v.ClientName), s.now())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	v.ConfirmInSpace = inSpace
	switch action {
	case "allow":
		// The member may add scopes the AI did not ask for, but never one
		// that does not fit their roles.
		fits := aiScopesFitting(fit)
		granted := []string{}
		for _, sc := range r.PostForm["grant"] {
			if slices.Contains(fits, sc) && !slices.Contains(granted, sc) {
				granted = append(granted, sc)
			}
		}
		if len(granted) == 0 {
			v.View, v.Island, v.UserName, v.UserEmail = "consent", "Ace: pilih paling tidak satu izin.", u.DisplayName, u.Email
			v.Message = "Centang paling tidak satu izin, atau tekan Tolak."
			s.renderOAuth(w, r, http.StatusOK, v)
			return
		}
		slices.Sort(granted)
		code, hash := newSecret("")
		now := s.now().UTC()
		if err := s.store.CreateOAuthCode(r.Context(), hash, store.OAuthCode{ClientID: req.client.ClientID, UserID: u.ID, Scopes: granted,
			RedirectURI: req.redirectURI, Resource: req.resource, CodeChallenge: req.challenge, CreatedAt: now, ExpiresAt: now.Add(oauthCodeTTL)}); err != nil {
			s.internal(w, r, err)
			return
		}
		s.log.Info("oauth.allowed", "request_id", requestID(r.Context()), "client_id", req.client.ClientID, "user_id", u.ID, "scopes", strings.Join(granted, " "))
		s.oauthBack(w, r, req.redirectURI, req.state, url.Values{"code": {code}}, v.ClientName)
		return
	}
	v.View, v.Island, v.UserName, v.UserEmail = "consent", "Ace: "+v.ClientName+" minta izin bekerja untukmu.", u.DisplayName, u.Email
	s.renderOAuth(w, r, http.StatusOK, v)
}
