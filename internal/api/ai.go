package api

import (
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
)

// Scopes an AI working for a member may be given (ADR 0004). They narrow
// what it may do; the member's own rights narrow it further, so an AI is
// never more than the member who allowed it. tasks:write is reserved for
// creating and changing tasks, which a later release opens to kadiv and 45.
const (
	ScopeRemindersRead  = "reminders:read"
	ScopeRemindersWrite = "reminders:write"
	ScopeTasksRead      = "tasks:read"
	ScopeTasksWrite     = "tasks:write"
)

// AIScopesIssued are the scopes a personal token may carry today.
var AIScopesIssued = []string{ScopeRemindersRead, ScopeRemindersWrite, ScopeTasksRead}

// AIConnection is an AI a member allowed to work for them, as they see it
// in Pengaturan → Integrasi. Kind is "token" (a personal token) or "oauth".
type AIConnection struct {
	ID         id.ID      `json:"id"`
	Kind       string     `json:"kind"`
	Name       string     `json:"name"`
	Scopes     []string   `json:"scopes"`
	TokenHint  string     `json:"tokenHint,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
}

// AITokenRequest makes a personal token (POST /api/me/ai-connections).
// Name says where it is used ("Muse"); Days is 30, 90 (the default) or 365.
type AITokenRequest struct {
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
	Days   int      `json:"days,omitempty"`
}

// AITokenCreated is a new personal token. Token is shown this once: the
// server keeps only its hash.
type AITokenCreated struct {
	Token      string       `json:"token"`
	Connection AIConnection `json:"connection"`
}
