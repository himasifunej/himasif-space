package api

import (
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
)

// Knowledge is Pengetahuan HIMASIF (GET /api/knowledge): what Space and
// HIMASIF are, as Markdown, which every signed-in person reads and AIs
// read through MCP. BPH members and kadiv edit it; each save is a version.
type Knowledge struct {
	Version   int       `json:"version"`
	Body      string    `json:"body"`
	Summary   string    `json:"summary,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
	// UpdatedBy is who saved this version; empty for Space's starting text.
	UpdatedBy string `json:"updatedBy,omitempty"`
	// CanEdit says whether the caller may save and decide proposals.
	CanEdit bool `json:"canEdit"`
	// Pending is the number of AI proposals waiting for a decision.
	Pending int `json:"pending"`
	// Board names the running board, "HIMASIF <jargon> <period>", when
	// BPH filled the nama jargon of the active period (#132); empty
	// otherwise and from older servers.
	Board string `json:"board,omitempty"`
}

// KnowledgeVersion is one saved version in the history.
type KnowledgeVersion struct {
	Version   int       `json:"version"`
	Summary   string    `json:"summary,omitempty"`
	Source    string    `json:"source"` // seed, app or proposal
	Author    string    `json:"author,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	Body      string    `json:"body,omitempty"` // only when one version is asked for
}

// KnowledgeSave saves a new version (PUT /api/knowledge). BaseVersion is
// the version the editor started from: a save over a newer one is refused
// (409), so nobody overwrites another's change unknowingly.
type KnowledgeSave struct {
	BaseVersion int    `json:"baseVersion"`
	Body        string `json:"body"`
	Summary     string `json:"summary,omitempty"`
}

// KnowledgeProposal is an AI's proposed change to one section.
type KnowledgeProposal struct {
	ID          id.ID      `json:"id"`
	Section     string     `json:"section"`
	Body        string     `json:"body"`
	Reason      string     `json:"reason,omitempty"`
	Status      string     `json:"status"` // pending, accepted, rejected
	BaseVersion int        `json:"baseVersion"`
	ProposedBy  string     `json:"proposedBy"`
	Via         string     `json:"via,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	DecidedBy   string     `json:"decidedBy,omitempty"`
	DecidedAt   *time.Time `json:"decidedAt,omitempty"`
	Note        string     `json:"note,omitempty"`
	// Replaces says whether Section exists on the page now (the proposal
	// replaces it) or is new (it is added at the end).
	Replaces bool `json:"replaces"`
}

// KnowledgeDecision accepts or rejects a proposal
// (POST /api/knowledge/proposals/{id}/accept or /reject).
type KnowledgeDecision struct {
	Note string `json:"note,omitempty"`
}

// AINeedGroup is one pattern of what members asked their AI that Space
// cannot do yet, or of tools AIs called that failed (GET /api/ai-needs).
type AINeedGroup struct {
	Pattern  string    `json:"pattern"`
	Kind     string    `json:"kind"` // request, unknown_tool, tool_failed
	Count    int       `json:"count"`
	People   int       `json:"people"`
	LastAt   time.Time `json:"lastAt"`
	Examples []string  `json:"examples"`
}

// AINeeds is the needs of a span of days, most-asked first.
type AINeeds struct {
	From   time.Time     `json:"from"`
	To     time.Time     `json:"to"`
	Groups []AINeedGroup `json:"groups"`
}
