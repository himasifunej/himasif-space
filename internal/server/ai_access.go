package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"maps"
	"net/http"
	"slices"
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

func (c *aiCaller) has(scope string) bool { return slices.Contains(c.conn.Scopes, scope) }

// need refuses a call the connection was not given scope for.
func (c *aiCaller) need(scope string) error {
	if c.has(scope) {
		return nil
	}
	return fail(http.StatusForbidden, api.CodeForbidden, "Token ini tidak diberi izin "+scope+". Buat token baru di Space: Pengaturan → Integrasi.")
}

// aiAudit marks an audit event as made by the AI of ctx, if any: source
// "ai", the connection in the request ID, and the AI's name in after.via,
// which the owner's history shows as "lewat Muse".
func aiAudit(ctx context.Context, e *store.AuditEvent) {
	c := aiCallerOf(ctx)
	if c == nil {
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
}

var errAIUnauthenticated = fail(http.StatusUnauthorized, api.CodeUnauthenticated,
	"Token AI tidak ada atau tidak berlaku lagi. Buat token di Space: Pengaturan → Integrasi.")

// aiPrincipal returns who an AI request acts for, from its token.
func (s *Server) aiPrincipal(r *http.Request) (*principal, *aiCaller, error) {
	token, ok := bearer(r)
	if !ok || !strings.HasPrefix(token, aiTokenPrefix) {
		return nil, nil, errAIUnauthenticated
	}
	now := s.now()
	if !s.aiAuthLimit.allow("ip:"+clientIP(r), now) {
		return nil, nil, errRateLimited
	}
	conn, u, err := s.store.AIConnectionByToken(r.Context(), auth.HashToken(token), now)
	if err != nil {
		if err == store.ErrNotFound {
			return nil, nil, errAIUnauthenticated
		}
		return nil, nil, err
	}
	// A token that works is not a guess: it does not count against the
	// address.
	s.aiAuthLimit.forgive("ip:"+clientIP(r), now)
	if u.Kind == api.AccountOrganizationAdmin {
		return nil, nil, errForbidden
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
		return errRateLimited
	}
	for range writes {
		if !s.aiWriteLimit.allow(key, now) || !s.aiDayLimit.allow(key, now) {
			return fail(http.StatusTooManyRequests, api.CodeRateLimited, "Batas perubahan lewat AI tercapai. Coba lagi nanti.")
		}
	}
	return nil
}

// aiHandle wraps a handler of an AI request: it finds the connection,
// puts it in the context for the audit, and answers failures as JSON with
// a Bearer challenge on 401.
func (s *Server) aiHandle(h func(http.ResponseWriter, *http.Request, *principal, *aiCaller) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, c, err := s.aiPrincipal(r)
		if err == nil {
			r = r.WithContext(context.WithValue(r.Context(), aiCallerKey{}, c))
			if err = s.aiLimit(c, 0); err == nil {
				err = h(w, r, p, c)
			}
		}
		if err != nil {
			if ae, ok := err.(*apiError); ok && ae.status == http.StatusUnauthorized {
				w.Header().Set("WWW-Authenticate", `Bearer realm="Space", error="invalid_token"`)
			}
			s.answerError(w, r, p, err)
		}
	})
}

func aiConnectionAPI(c store.AIConnection) api.AIConnection {
	return api.AIConnection{
		ID: c.ID, Kind: c.Kind, Name: c.Name, Scopes: c.Scopes, TokenHint: c.TokenHint,
		CreatedAt: c.CreatedAt.UTC(), LastUsedAt: utcPtr(c.LastUsedAt), ExpiresAt: utcPtr(c.ExpiresAt),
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
		TokenHint: token[len(token)-4:], CreatedAt: now, ExpiresAt: &expires,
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
			After: map[string]any{"name": name, "scopes": scopes, "expiresAt": expires, "tokenHint": conn.TokenHint}})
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
