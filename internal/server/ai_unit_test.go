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

// Agents on servers send no Origin; a browser page of another site does.
func TestMCPOrigin(t *testing.T) {
	s := &Server{cfg: config.Config{PublicURL: "https://spacedev.himasif.id"}}
	for origin, ok := range map[string]bool{"": true, "https://spacedev.himasif.id": true, "https://SPACEDEV.himasif.id": true,
		"http://spacedev.himasif.id": false, "https://jahat.example": false, "null": false} {
		r := httptest.NewRequest("POST", "/mcp", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if s.mcpOriginOK(r) != ok {
			t.Fatalf("origin %q ok=%v", origin, !ok)
		}
	}
}
