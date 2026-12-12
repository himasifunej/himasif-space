package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/auth"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// AI agents working for a member (ADR 0004). A member allows an AI (Muse on
// WhatsApp, ChatGPT, Claude) in Pengaturan → Integrasi; the AI then calls
// /mcp or /api/ai/v1 with that allowance's token. The AI acts as the member
// and never as more: the scopes of the allowance narrow what it may do,
// the member's rights (authz) narrow it further, and an AI token opens
// nothing else of the API. Every change it makes is audited as source
// "ai", with the AI's name.

// aiTokenPrefix starts every personal token, so a leaked one is easy to
// recognise (and to scan for).
const aiTokenPrefix = "spc_pat_"

// aiMaxConnections bounds the AI connections a member keeps in force.
const aiMaxConnections = 10

// aiCaller is the AI connection a request is made with.
type aiCaller struct {
	conn store.AIConnection
}

type aiCallerKey struct{}

func aiCallerOf(ctx context.Context) *aiCaller {
	c, _ := ctx.Value(aiCallerKey{}).(*aiCaller)
	return c
}

// has reports whether the connection was given scope; the empty scope (a
// tool every connection may call) always is.
func (c *aiCaller) has(scope string) bool {
	return scope == "" || slices.Contains(c.conn.Scopes, scope)
}

// need refuses a call the connection was not given scope for.
func (c *aiCaller) need(scope string) error {
	if c.has(scope) {
		return nil
	}
	return &apiError{status: http.StatusForbidden, code: api.CodeForbidden,
		message: "Koneksi ini tidak diberi izin " + scope + ". Minta izin lagi lewat OAuth dengan scope itu, atau hubungkan lagi di Space (Pengaturan → Integrasi → Hubungkan AI) dengan izin itu dicentang.",
		data:    map[string]any{"reason": "scope_missing", "needed": scope, "granted": c.conn.Scopes}}
}

// aiAudit marks an audit event as made by the AI of ctx, if any: source
// "ai", the connection in the request ID, and the AI's name in after.via,
// which the owner's history shows as "lewat Muse".
func aiAudit(ctx context.Context, e *store.AuditEvent) {
	c := aiCallerOf(ctx)
	if c == nil {
		aiDraftAudit(ctx, e)
		return
	}
	e.Source = "ai"
	e.RequestID = "ai:" + c.conn.ID.String() + ":" + e.RequestID
	after := map[string]any{}
	if m, ok := e.After.(map[string]any); ok {
		after = maps.Clone(m)
	} else if e.After != nil {
		after["value"] = e.After
	}
	after["via"] = c.conn.Name
	e.After = after
	// A draft run from the chat (jalankan_draf) also names the draft.
	aiDraftAudit(ctx, e)
}

// aiReject is a refused AI request: the status, a reason code an AI can
// act on, and a sentence it can pass on to its member, in Indonesian.
// Reasons: token_missing, token_format, token_unknown, token_revoked,
// token_expired, account_disabled, admin_account, scope_missing,
// origin_not_allowed, rate_limited.
func (s *Server) aiReject(status int, reason, message string, extra map[string]any) *apiError {
	code := api.CodeForbidden
	switch status {
	case http.StatusUnauthorized:
		code = api.CodeUnauthenticated
	case http.StatusTooManyRequests:
		code = api.CodeRateLimited
	}
	data := map[string]any{"reason": reason, "help": s.origin() + "/developers#mulai"}
	for k, v := range extra {
		data[k] = v
	}
	return &apiError{status: status, code: code, message: message, data: data}
}

const aiMakeToken = " Hubungkan lagi di Space: Pengaturan → Integrasi → Hubungkan AI, lewat Izinkan atau dengan API key yang ditempel di halaman sambungan AI (bukan di chat)."

// aiToken reads the token an AI sends. Agents and their connect pages
// vary: besides "Authorization: Bearer <token>", it takes the token without
// a scheme, a doubled "Bearer", surrounding quotes or spaces, and the
// X-API-Key header.
func aiToken(r *http.Request) (token string, sent bool) {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if h == "" {
		h = strings.TrimSpace(r.Header.Get("X-API-Key"))
	}
	if h == "" {
		return "", false
	}
	for {
		scheme, rest, ok := strings.Cut(h, " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") {
			break
		}
		h = strings.TrimSpace(rest)
	}
	return strings.Trim(h, "\"' \t<>"), true
}

// aiPrincipal returns who an AI request acts for, from its token.
func (s *Server) aiPrincipal(r *http.Request) (*principal, *aiCaller, error) {
	token, sent := aiToken(r)
	if !sent || token == "" {
		return nil, nil, s.aiReject(http.StatusUnauthorized, "token_missing",
			"Permintaan ini tidak membawa token. Kirim header Authorization: Bearer spc_pat_…."+aiMakeToken, nil)
	}
	if strings.HasPrefix(token, oauthRefreshPrefix) {
		return nil, nil, s.aiReject(http.StatusUnauthorized, "token_format",
			"Ini refresh token. Tukar dulu di "+s.origin()+"/oauth/token (grant_type=refresh_token), lalu kirim access token spc_at_….", nil)
	}
	oauth := strings.HasPrefix(token, oauthAccessPrefix)
	if (!oauth && !strings.HasPrefix(token, aiTokenPrefix)) || len(token) > 128 {
		return nil, nil, s.aiReject(http.StatusUnauthorized, "token_format",
			"Ini bukan token AI Space: sambungkan lewat OAuth (access token spc_at_…), atau pakai token pribadi spc_pat_… dari Pengaturan → Integrasi.", nil)
	}
	now := s.now()
	if !s.aiAuthLimit.allow("ip:"+clientIP(r), now) {
		return nil, nil, s.aiReject(http.StatusTooManyRequests, "rate_limited", "Terlalu banyak token yang salah dari alamat ini. Coba lagi 15 menit lagi.", nil)
	}
	var conn store.AIConnection
	var u store.User
	var err error
	if oauth {
		var scopes []string
		conn, scopes, u, err = s.store.AIConnectionByAccessToken(r.Context(), auth.HashToken(token), now)
		// An OAuth connection acts with the scopes of its token, which a
		// refresh may have narrowed.
		conn.Scopes = scopes
		if errors.Is(err, store.ErrAIExpired) {
			s.aiAuthLimit.forgive("ip:"+clientIP(r), now)
			return nil, nil, s.aiReject(http.StatusUnauthorized, "token_expired",
				"Access token ini sudah lewat satu jam. Minta yang baru dengan refresh token di "+s.origin()+"/oauth/token.", map[string]any{"connection": conn.Name})
		}
		if errors.Is(err, store.ErrAIRevoked) {
			s.aiAuthLimit.forgive("ip:"+clientIP(r), now)
			return nil, nil, s.aiReject(http.StatusUnauthorized, "token_revoked",
				"Koneksi ini sudah diputus ("+oauthRevokedWhy(conn.RevokedReason)+"). Minta izin lagi lewat OAuth.", map[string]any{"connection": conn.Name})
		}
		if err == nil && !s.aiAudienceOK(r, conn.Resource) {
			return nil, nil, s.aiReject(http.StatusUnauthorized, "wrong_audience",
				"Token ini dibuat untuk "+conn.Resource+", bukan untuk alamat ini. Minta izin dengan resource yang benar.", nil)
		}
	} else {
		conn, u, err = s.store.AIConnectionByToken(r.Context(), auth.HashToken(token), now)
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, nil, s.aiReject(http.StatusUnauthorized, "token_unknown",
			"Token ini tidak dikenal Space (mungkin salah salin, atau dari server Space lain)."+aiMakeToken, nil)
	case errors.Is(err, store.ErrAIRevoked):
		s.aiAuthLimit.forgive("ip:"+clientIP(r), now)
		why := "Token ini sudah diputus pemiliknya di Space."
		if conn.RevokedReason == "credentials" {
			why = "Token ini berhenti karena kata sandi akun diganti atau akun dipulihkan."
		}
		return nil, nil, s.aiReject(http.StatusUnauthorized, "token_revoked", why+aiMakeToken, map[string]any{"connection": conn.Name})
	case errors.Is(err, store.ErrAIExpired):
		s.aiAuthLimit.forgive("ip:"+clientIP(r), now)
		return nil, nil, s.aiReject(http.StatusUnauthorized, "token_expired", "Masa berlaku token ini sudah habis."+aiMakeToken, map[string]any{"connection": conn.Name})
	case errors.Is(err, store.ErrAIAccountDisabled):
		return nil, nil, s.aiReject(http.StatusForbidden, "account_disabled", "Akun Space pemilik token ini sedang dinonaktifkan.", nil)
	case err != nil:
		return nil, nil, err
	}
	// A token that works is not a guess: it does not count against the
	// address.
	s.aiAuthLimit.forgive("ip:"+clientIP(r), now)
	if u.Kind == api.AccountOrganizationAdmin {
		return nil, nil, s.aiReject(http.StatusForbidden, "admin_account", "Akun admin bersama tidak dapat dipakai AI. Hubungkan AI dari akun pribadimu.", nil)
	}
	// No monitor state: an AI never acts as a BPH monitor, as the bot does
	// not (monitor.go).
	return &principal{User: u}, &aiCaller{conn: conn}, nil
}

// aiLimit bounds what one connection asks: a request counts against the
// requests a minute (writes 0), a change against the changes a minute and
// a day.
func (s *Server) aiLimit(c *aiCaller, writes int) error {
	now, key := s.now(), c.conn.ID.String()
	if writes == 0 && !s.aiCallLimit.allow(key, now) {
		return s.aiReject(http.StatusTooManyRequests, "rate_limited", "Batas 60 permintaan per menit untuk token ini tercapai. Coba lagi sebentar lagi.", nil)
	}
	for range writes {
		if !s.aiWriteLimit.allow(key, now) || !s.aiDayLimit.allow(key, now) {
			return s.aiReject(http.StatusTooManyRequests, "rate_limited", "Batas perubahan lewat AI tercapai (30 per menit, 300 per hari). Coba lagi nanti.", nil)
		}
	}
	return nil
}

// aiHandle wraps a handler of an AI request: it finds the connection,
// puts it in the context for the audit, and answers failures as JSON with
// a reason code (and a Bearer challenge on 401). Every refusal is logged
// with its reason and the client, which is what a failed connection is
// debugged from (the token never is).
func (s *Server) aiHandle(h func(http.ResponseWriter, *http.Request, *principal, *aiCaller) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Bearer only, never cookies: any origin may read the answers, so
		// a web-based MCP client (an inspector) can connect.
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Expose-Headers", "WWW-Authenticate, Retry-After")
		p, c, err := s.aiPrincipal(r)
		if err == nil {
			r = r.WithContext(context.WithValue(r.Context(), aiCallerKey{}, c))
			if err = s.aiLimit(c, 0); err == nil {
				err = h(w, r, p, c)
			}
		}
		if err == nil {
			return
		}
		var ae *apiError
		if errors.As(err, &ae) {
			reason := ""
			if d, ok := ae.data.(map[string]any); ok {
				reason, _ = d["reason"].(string)
			}
			conn := ""
			if c != nil {
				conn = c.conn.ID.String()
				s.noteAIRefusal(r.Context(), c, ae)
			}
			s.log.Info("ai.refused", "request_id", requestID(r.Context()), "path", r.URL.Path, "status", ae.status,
				"reason", reason, "connection", conn, "user_agent", r.UserAgent(), "origin", r.Header.Get("Origin"),
				"auth_header", aiAuthShape(r))
			if ch := s.aiChallenge(r, ae.status, reason, ae.data); ch != "" {
				w.Header().Set("WWW-Authenticate", ch)
			}
		}
		s.answerError(w, r, p, err)
	})
}

// aiAuthShape describes how a request sent its token without the token:
// "bearer spc_pat_(51)", "x-api-key other(40)", "none".
func aiAuthShape(r *http.Request) string {
	h, name := r.Header.Get("Authorization"), "authorization"
	if h == "" {
		h, name = r.Header.Get("X-API-Key"), "x-api-key"
	}
	if h == "" {
		return "none"
	}
	scheme, rest, ok := strings.Cut(strings.TrimSpace(h), " ")
	if !ok {
		scheme, rest = "", scheme
	}
	kind := "other"
	if strings.HasPrefix(strings.TrimSpace(rest), aiTokenPrefix) {
		kind = aiTokenPrefix
	}
	return name + " " + strings.ToLower(scheme) + " " + kind + "(" + strconv.Itoa(len(strings.TrimSpace(rest))) + ")"
}

func aiConnectionAPI(c store.AIConnection) api.AIConnection {
	return api.AIConnection{
		ID: c.ID, Kind: c.Kind, Name: c.Name, Scopes: c.Scopes, TokenHint: c.TokenHint,
		CreatedAt: c.CreatedAt.UTC(), LastUsedAt: utcPtr(c.LastUsedAt), ExpiresAt: utcPtr(c.ExpiresAt),
		Agent: c.Agent, LastRefusedAt: utcPtr(c.LastRefusedAt), LastRefusal: c.LastRefusedReason, LastRefusalDetail: c.LastRefusedDetail,
		ConfirmInSpace: c.ConfirmInSpace,
	}
}

// listAIConnections lists the AIs the caller allowed that are in force.
func (s *Server) listAIConnections(w http.ResponseWriter, r *http.Request, p *principal) error {
	if err := s.person(p); err != nil {
		return err
	}
	conns, err := s.store.AIConnections(r.Context(), s.store.DB(), p.User.ID, s.now())
	if err != nil {
		return err
	}
	out := []api.AIConnection{}
	for _, c := range conns {
		out = append(out, aiConnectionAPI(c))
	}
	writeJSON(w, http.StatusOK, api.List[api.AIConnection]{Items: out})
	return nil
}

// createAIToken makes a personal token for the caller's AI. The token is
// answered this once; only its hash is kept. Only a signed-in member may
// make one, never an AI with a token.
func (s *Server) createAIToken(w http.ResponseWriter, r *http.Request, p *principal) error {
	if err := s.person(p); err != nil {
		return err
	}
	var req api.AITokenRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name, err := text(req.Name, "nama token", 1, 60)
	if err != nil {
		return err
	}
	scopes := []string{}
	for _, sc := range req.Scopes {
		if !slices.Contains(api.AIScopesIssued, sc) {
			return badRequest("Izin token tidak dikenal: " + sc)
		}
		if !slices.Contains(scopes, sc) {
			scopes = append(scopes, sc)
		}
	}
	if len(scopes) == 0 {
		return badRequest("Pilih paling tidak satu izin untuk token.")
	}
	slices.Sort(scopes)
	if req.Agent != "" && !slices.Contains(api.AIAgents, req.Agent) {
		return badRequest("AI tidak dikenal: " + req.Agent)
	}
	days := req.Days
	if days == 0 {
		days = 90
	}
	if days != 30 && days != 90 && days != 365 {
		return badRequest("Masa berlaku token 30, 90 atau 365 hari.")
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	token := aiTokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	now := s.now().UTC()
	expires := now.AddDate(0, 0, days)
	conn := store.AIConnection{
		ID: id.New(), UserID: p.User.ID, Kind: "token", Name: name, Scopes: scopes,
		TokenHint: token[len(token)-4:], CreatedAt: now, ExpiresAt: &expires, Agent: req.Agent,
	}
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		if _, err := s.lockedAccount(r, q, p); err != nil {
			return err
		}
		n, err := s.store.CountAIConnections(r.Context(), q, p.User.ID, now)
		if err != nil {
			return err
		}
		if n >= aiMaxConnections {
			return conflict("Sudah ada 10 AI atau token yang terhubung. Putuskan yang tidak dipakai dulu.")
		}
		if err := s.store.CreateAIConnection(r.Context(), q, conn, auth.HashToken(token)); err != nil {
			return err
		}
		return s.record(r, q, p, store.AuditEvent{Action: "ai.token_create", TargetType: "ai_connection", TargetID: &conn.ID,
			After: map[string]any{"name": name, "scopes": scopes, "expiresAt": expires, "tokenHint": conn.TokenHint, "agent": req.Agent}})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, api.AITokenCreated{Token: token, Connection: aiConnectionAPI(conn)})
	return nil
}

// revokeAIConnection disconnects one of the caller's AIs at once.
func (s *Server) revokeAIConnection(w http.ResponseWriter, r *http.Request, p *principal) error {
	if err := s.person(p); err != nil {
		return err
	}
	cid, err := pathID(r, "connectionId")
	if err != nil {
		return err
	}
	var out store.AIConnection
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		c, err := s.store.RevokeAIConnection(r.Context(), q, cid, p.User.ID, "member", s.now())
		if err != nil {
			return notFound(err, errNotFound)
		}
		out = c
		return s.record(r, q, p, store.AuditEvent{Action: "ai.revoke", TargetType: "ai_connection", TargetID: &c.ID,
			After: map[string]any{"name": c.Name}})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, aiConnectionAPI(out))
	return nil
}

// aiLimits are the AI's limits, made with the server.
func aiLimits() (calls, writes, day, auth *limiter) {
	return newLimiter(60, time.Minute), newLimiter(30, time.Minute), newLimiter(300, 24*time.Hour), newLimiter(30, 15*time.Minute)
}

// aiRefusalsShown are the refusals of a known token the member's list
// shows: what the member can fix (a scope) or wait out (the limit).
var aiRefusalsShown = []string{"scope_missing", "rate_limited"}

// noteAIRefusal records err against c's connection when it is a refusal
// its member should see in Pengaturan → Integrasi. A failure to record is
// logged, never answered: the AI gets the refusal either way.
func (s *Server) noteAIRefusal(ctx context.Context, c *aiCaller, err error) {
	var ae *apiError
	if c == nil || !errors.As(err, &ae) {
		return
	}
	d, _ := ae.data.(map[string]any)
	reason, _ := d["reason"].(string)
	if !slices.Contains(aiRefusalsShown, reason) {
		return
	}
	detail, _ := d["needed"].(string)
	if e := s.store.NoteAIRefusal(context.WithoutCancel(ctx), c.conn.ID, reason, detail, s.now()); e != nil {
		s.log.Error("ai.refusal note", "connection", c.conn.ID.String(), "err", e)
	}
}

// aiAudienceOK reports whether an OAuth token's resource is the one asked
// for: a token for /mcp serves /mcp and the equivalent REST API, a token
// for the REST API only the REST API. A token is never good for another
// server (RFC 8707; the MCP authorization spec forbids passing one on).
func (s *Server) aiAudienceOK(r *http.Request, resource string) bool {
	if strings.HasPrefix(r.URL.Path, "/api/ai/") {
		return resource == s.restResource() || resource == s.mcpResource()
	}
	return resource == s.mcpResource()
}

// aiChallenge is the WWW-Authenticate header of a refused AI request
// (RFC 6750, RFC 9728): it points at the protected resource metadata, so
// an MCP client finds the authorization server and asks the member, and
// names the scope a step-up needs.
func (s *Server) aiChallenge(r *http.Request, status int, reason string, data any) string {
	meta := s.origin() + "/.well-known/oauth-protected-resource/mcp"
	if strings.HasPrefix(r.URL.Path, "/api/ai/") {
		meta = s.origin() + "/.well-known/oauth-protected-resource/api/ai/v1"
	}
	switch {
	case status == http.StatusUnauthorized:
		// The scope names everything the metadata advertises: MCP clients
		// (2025-11-25) ask for the challenge's scope first, and the Izinkan
		// page still lets the member untick what the AI should not get.
		ch := `Bearer realm="Space", resource_metadata="` + meta + `", scope="` + strings.Join(api.AIScopesOAuth(), " ") + `"`
		if reason != "token_missing" {
			ch += `, error="invalid_token", error_description="` + reason + `"`
		}
		return ch
	case status == http.StatusForbidden && reason == "scope_missing":
		needed := ""
		if d, ok := data.(map[string]any); ok {
			needed, _ = d["needed"].(string)
		}
		return `Bearer realm="Space", error="insufficient_scope", scope="` + needed + `", resource_metadata="` + meta + `"`
	}
	return ""
}

// oauthRevokedWhy says in a few words why a connection ended.
func oauthRevokedWhy(reason string) string {
	switch reason {
	case "member":
		return "pemiliknya menekan Putuskan di Space"
	case "credentials":
		return "kata sandi akun diganti atau akun dipulihkan"
	case "replaced":
		return "AI yang sama diizinkan lagi; pakai token yang baru"
	case "refresh_reuse", "code_reuse":
		return "token yang sama dipakai dua kali"
	case "client":
		return "AI-nya sendiri mencabut token"
	}
	return "dicabut"
}
