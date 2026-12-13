package server

import (
	"net/http/httptest"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/config"
)

// waktu as an AI writes it: a date, a WIB time, a time with an offset, or
// nothing; anything else is refused with the formats it takes.
func TestAIDue(t *testing.T) {
	for _, c := range []struct{ in, kind, want string }{
		{"", api.DueNone, ""},
		{"2026-12-14", api.DueDate, "2026-12-14"},
		{"2026-12-14T09:00", api.DueInstant, "2026-12-14T02:00:00Z"},
		{"2026-12-14 09:00", api.DueInstant, "2026-12-14T02:00:00Z"},
		{"2026-12-14T09:00:00+08:00", api.DueInstant, "2026-12-14T01:00:00Z"},
	} {
		var req api.ReminderRequest
		if err := aiDue(c.in, "", &req); err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		got := ""
		switch {
		case req.DueOn != nil:
			got = req.DueOn.String()
		case req.DueAt != nil:
			got = req.DueAt.UTC().Format("2006-01-02T15:04:05Z")
		}
		if req.DueKind != c.kind || got != c.want || req.TimeZone != "Asia/Jakarta" {
			t.Fatalf("%q = %s %s %s", c.in, req.DueKind, got, req.TimeZone)
		}
	}
	for _, bad := range []string{"besok", "14/12/2026", "2026-13-01"} {
		var req api.ReminderRequest
		if err := aiDue(bad, "", &req); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	var req api.ReminderRequest
	if err := aiDue("2026-12-14T09:00", "Mars/Olympus", &req); err == nil {
		t.Fatal("unknown zone accepted")
	}
}

// Agents on servers send no Origin; web-based clients send their https
// origin, accepted since every request needs the member's Bearer token.
// Refused: "null" and plain http other than localhost (DNS rebinding).
func TestMCPOrigin(t *testing.T) {
	s := &Server{cfg: config.Config{PublicURL: "https://spacedev.himasif.id"}}
	for origin, ok := range map[string]bool{"": true, "https://spacedev.himasif.id": true, "https://SPACEDEV.himasif.id": true,
		"https://muse.example": true, "http://localhost:6274": true, "http://127.0.0.1:3000": true,
		"http://jahat.example": false, "null": false, "file://": false, "nonsense": false} {
		r := httptest.NewRequest("POST", "/mcp", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if s.mcpOriginOK(r) != ok {
			t.Fatalf("origin %q ok=%v", origin, !ok)
		}
	}
}

// Connect pages paste tokens in many shapes; the token is read from all.
func TestAIToken(t *testing.T) {
	tok := "spc_pat_abcDEF123"
	for _, h := range []struct{ name, value string }{
		{"Authorization", "Bearer " + tok}, {"Authorization", "bearer  " + tok + " "}, {"Authorization", "Bearer Bearer " + tok},
		{"Authorization", tok}, {"Authorization", `Bearer "` + tok + `"`}, {"X-API-Key", tok}, {"X-API-Key", "Bearer " + tok},
	} {
		r := httptest.NewRequest("POST", "/mcp", nil)
		r.Header.Set(h.name, h.value)
		if got, sent := aiToken(r); got != tok || !sent {
			t.Fatalf("%s: %q = %q %v", h.name, h.value, got, sent)
		}
	}
	if _, sent := aiToken(httptest.NewRequest("POST", "/mcp", nil)); sent {
		t.Fatal("no header read as sent")
	}
	r := httptest.NewRequest("POST", "/mcp", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	if got := aiAuthShape(r); got != "authorization bearer spc_pat_(17)" {
		t.Fatalf("shape %q", got)
	}
}
