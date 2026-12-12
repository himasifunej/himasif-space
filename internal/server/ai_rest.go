package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/himasifunej/himasif-space/internal/api"
)

// /api/ai/v1: the same as the MCP tools, as plain JSON over HTTPS, for an
// AI (or a script of the member's) that calls REST. Documented in
// /developers/openapi.json.

// aiRead reads a JSON body, ignoring fields it does not know, as the MCP
// tools do: agents add some.
func aiRead(r *http.Request, v any) error {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return badRequest("Isi permintaan terlalu besar atau tidak dapat dibaca.")
	}
	if len(b) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, v); err != nil {
		return badRequest("Isi permintaan bukan JSON yang valid.")
	}
	return nil
}

func (s *Server) aiMe(w http.ResponseWriter, r *http.Request, p *principal, c *aiCaller) error {
	writeJSON(w, http.StatusOK, map[string]any{
		"nama": p.User.DisplayName, "koneksi": c.conn.Name, "izin": c.conn.Scopes,
		"berlakuSampai": utcPtr(c.conn.ExpiresAt), "zona": "Asia/Jakarta",
	})
	return nil
}

func (s *Server) aiRESTListReminders(w http.ResponseWriter, r *http.Request, p *principal, c *aiCaller) error {
	q := r.URL.Query()
	f := aiReminderFilter{Rentang: q.Get("rentang"), Sampai: q.Get("sampai"), Daftar: q.Get("daftar")}
	if b := q.Get("batas"); b != "" {
		f.Batas, _ = strconv.Atoi(b)
	}
	list, err := s.aiListReminders(r, p, c, f)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"pengingat": list})
	return nil
}

func (s *Server) aiRESTCreateReminder(w http.ResponseWriter, r *http.Request, p *principal, c *aiCaller) error {
	var in aiReminderIn
	if err := aiRead(r, &in); err != nil {
		return err
	}
	if in.Kunci == "" {
		in.Kunci = r.Header.Get("Idempotency-Key")
	}
	o, err := s.aiCreateReminder(r, p, c, in)
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if o.Duplikat {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{"pengingat": o})
	return nil
}

func (s *Server) aiRESTCreateReminders(w http.ResponseWriter, r *http.Request, p *principal, c *aiCaller) error {
	var in struct {
		Pengingat []aiReminderIn `json:"pengingat"`
	}
	if err := aiRead(r, &in); err != nil {
		return err
	}
	items, err := s.aiCreateReminders(r, p, c, in.Pengingat)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"hasil": items})
	return nil
}

func (s *Server) aiRESTCompleteReminder(w http.ResponseWriter, r *http.Request, p *principal, c *aiCaller) error {
	var in struct {
		Selesai *bool `json:"selesai"`
	}
	if err := aiRead(r, &in); err != nil {
		return err
	}
	o, err := s.aiCompleteReminder(r, p, c, r.PathValue("reminderId"), in.Selesai == nil || *in.Selesai)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"pengingat": o})
	return nil
}

func (s *Server) aiRESTRescheduleReminder(w http.ResponseWriter, r *http.Request, p *principal, c *aiCaller) error {
	var in struct {
		Waktu string `json:"waktu"`
		Zona  string `json:"zona"`
	}
	if err := aiRead(r, &in); err != nil {
		return err
	}
	o, err := s.aiRescheduleReminder(r, p, c, r.PathValue("reminderId"), in.Waktu, in.Zona)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"pengingat": o})
	return nil
}

func (s *Server) aiRESTListTasks(w http.ResponseWriter, r *http.Request, p *principal, c *aiCaller) error {
	q := r.URL.Query()
	f := aiTaskFilter{Status: q.Get("status"), Sebelum: q.Get("sebelum")}
	if b := q.Get("batas"); b != "" {
		f.Batas, _ = strconv.Atoi(b)
	}
	list, err := s.aiListTasks(r, p, c, f)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"tugas": list})
	return nil
}

// aiRoutes adds the AI's routes. Every path under /mcp, /api/ai/,
// /.well-known/, /oauth/ and /developers/ is answered here, as JSON when it
// does not exist: none falls through to the web app, which would answer an
// agent with the HTML of "Memuat Space…".
func (s *Server) aiRoutes(mux *http.ServeMux) {
	mux.Handle("POST /mcp", s.aiHandle(s.mcp))
	// Any other method is authenticated first: a client without a token
	// gets the 401 and its Bearer challenge (resource_metadata), which is
	// how it finds OAuth. Meta's Muse probes with GET /mcp and gave up on a
	// bare 405 (#117); with a token, GET still answers 405.
	mux.Handle("/mcp", s.aiHandle(func(w http.ResponseWriter, r *http.Request, _ *principal, _ *aiCaller) error {
		s.mcpNotAllowed(w, r)
		return nil
	}))
	mux.HandleFunc("/mcp/", s.aiNotFound)

	v1 := "/api/ai/v1"
	mux.Handle("GET "+v1+"/me", s.aiHandle(s.aiMe))
	mux.Handle("GET "+v1+"/reminders", s.aiHandle(s.aiRESTListReminders))
	mux.Handle("POST "+v1+"/reminders", s.aiHandle(s.aiRESTCreateReminder))
	mux.Handle("POST "+v1+"/reminders/batch", s.aiHandle(s.aiRESTCreateReminders))
	mux.Handle("POST "+v1+"/reminders/{reminderId}/complete", s.aiHandle(s.aiRESTCompleteReminder))
	mux.Handle("PATCH "+v1+"/reminders/{reminderId}/due", s.aiHandle(s.aiRESTRescheduleReminder))
	mux.Handle("GET "+v1+"/tasks", s.aiHandle(s.aiRESTListTasks))

	mux.Handle("GET /api/me/ai-connections", s.handle(s.listAIConnections))
	mux.Handle("GET /api/me/ai-scopes", s.handle(s.listAIScopeFit))
	mux.Handle("POST /api/me/ai-connections", s.handle(s.createAIToken))
	mux.Handle("DELETE /api/me/ai-connections/{connectionId}", s.handle(s.revokeAIConnection))

	mux.HandleFunc("GET /developers", s.developersPage)
	mux.HandleFunc("GET /developers/{$}", s.developersPage)
	mux.HandleFunc("GET /developers/openapi.json", s.openAPI)
	mux.HandleFunc("GET /llms.txt", s.llmsTxt)
	mux.HandleFunc("/developers/", s.aiNotFound)
	// OAuth (ai_oauth.go): metadata, authorize (the Izinkan page), token,
	// register and revoke. Anything else under these answers 404 JSON,
	// never the web app.
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", s.protectedResourceMetadata("mcp"))
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", s.protectedResourceMetadata("mcp"))
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/api/ai/v1", s.protectedResourceMetadata("rest"))
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", s.authorizationServerMetadata)
	mux.HandleFunc("GET /oauth/authorize", s.oauthAuthorize)
	mux.HandleFunc("POST /oauth/authorize", s.oauthAuthorize)
	mux.HandleFunc("POST /oauth/token", s.oauthToken)
	mux.HandleFunc("POST /oauth/register", s.oauthRegister)
	mux.HandleFunc("POST /oauth/revoke", s.oauthRevoke)
	mux.HandleFunc("GET /oauth/logo/{file}", oauthLogo)
	for _, p := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp",
		"/.well-known/oauth-authorization-server", "/oauth/token", "/oauth/register", "/oauth/revoke", "/mcp"} {
		mux.HandleFunc("OPTIONS "+p, oauthPreflight)
	}
	mux.HandleFunc("/.well-known/", s.aiNotFound)
	mux.HandleFunc("/oauth/", s.aiNotFound)
	// Server pages (Izinkan, AI drafts) sign in with the app's session.
	mux.HandleFunc("POST /oauth/session", s.pageSessionFromApp)
}

func (s *Server) aiNotFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeError(w, http.StatusNotFound, api.CodeNotFound, "Tidak ditemukan. Dokumentasi API AI Space: "+s.cfg.PublicURL+"/developers")
}
