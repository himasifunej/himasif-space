package api

import (
	"slices"
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
)

// Scopes of the kadiv package (Space 1.1, note §12): what an AI may prepare
// for others and read across a Space. Each still needs the member's own
// rights in Space (tasks.manage, results.review, ping.send, org.monitor),
// and every action that touches other people waits as an AI draft until
// the member says yes to their AI in the chat (#125), or in Space when
// they asked for that.
const (
	ScopeTasksEvidence = "tasks:evidence"
	ScopeTasksReview   = "tasks:review"
	ScopePingSend      = "ping:send"
	ScopeMembersRead   = "members:read"
	ScopeMonitorRead   = "monitor:read"
)

func init() {
	AIScopeLabel[ScopeTasksEvidence] = "Menyiapkan setoran bukti tugasmu (kamu menyetujuinya dulu di chat AI-mu)"
	AIScopeLabel[ScopeTasksReview] = "Menyiapkan ACC atau permintaan revisi bukti (kamu menyetujuinya dulu di chat AI-mu)"
	AIScopeLabel[ScopePingSend] = "Menyiapkan Ping ke anggota (kamu menyetujuinya dulu di chat AI-mu)"
	AIScopeLabel[ScopeMembersRead] = "Membaca nama anggota Space-mu, untuk mencocokkan PJ"
	AIScopeLabel[ScopeMonitorRead] = "Membaca ringkasan pemantauan BPH, bila kamu pemantau"
	AIScopeLabel[ScopeTasksWrite] = "Menyiapkan tugas baru untuk anggota, sejauh hakmu di Space (kamu menyetujuinya dulu di chat AI-mu)"
	for _, sc := range []string{ScopeTasksWrite, ScopeTasksEvidence, ScopeTasksReview, ScopePingSend, ScopeMembersRead, ScopeMonitorRead} {
		if !slices.Contains(AIScopesIssued, sc) {
			AIScopesIssued = append(AIScopesIssued, sc)
		}
	}
}

// AIDraft is something an AI prepared that waits for its member's Setuju
// or Tolak in Space (GET /api/me/ai-drafts, Untukku's "Menunggu
// konfirmasimu"). Lines is the preview, one line per item; Invalid lines
// are shown and are not carried out.
type AIDraft struct {
	ID        id.ID         `json:"id"`
	Kind      string        `json:"kind"`
	Via       string        `json:"via"`
	Summary   string        `json:"summary"`
	Lines     []AIDraftLine `json:"lines"`
	CreatedAt time.Time     `json:"createdAt"`
	ExpiresAt time.Time     `json:"expiresAt"`
	Status    string        `json:"status"`
}

// AIDraftLine is one line of a draft's preview.
type AIDraftLine struct {
	Text    string `json:"text"`
	Detail  string `json:"detail,omitempty"`
	Invalid string `json:"invalid,omitempty"`
}

// AIAction is one thing the member's AI did after they said yes (#125):
// a task made, a Ping sent, a review, evidence. GET /api/me/ai-actions
// (Untukku's "Baru dilakukan <AI>", the last 6 hours) and
// /api/me/ai-connections/{id}/actions (the connection's Riwayat).
type AIAction struct {
	ID        id.ID     `json:"id"`
	Kind      string    `json:"kind"`
	Via       string    `json:"via"`
	Summary   string    `json:"summary"`
	People    string    `json:"people,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	// ConfirmedIn is where the member said yes: "chat" or "space".
	ConfirmedIn string     `json:"confirmedIn,omitempty"`
	UndoneAt    *time.Time `json:"undoneAt,omitempty"`
	UndoNote    string     `json:"undoNote,omitempty"`
	// CanUndo: Batalkan is offered. A Ping cannot be taken back from the
	// recipients' phones; it can only when deliveries still wait.
	CanUndo bool `json:"canUndo"`
	// State is what the row says instead: "Terkirim · tidak bisa
	// dibatalkan" for a Ping, "Dibatalkan" once undone.
	State string `json:"state,omitempty"`
	// Active: made in the last 6 hours and not undone.
	Active bool `json:"active"`
}

// AIActionUndo is what came of Batalkan.
type AIActionUndo struct {
	Action  AIAction `json:"action"`
	Message string   `json:"message"`
}

// AIDraftDecision settles a draft: Action "setuju" or "tolak".
type AIDraftDecision struct {
	Action string `json:"action"`
}

// AIDraftOutcome is what came of a settled draft.
type AIDraftOutcome struct {
	Draft   AIDraft  `json:"draft"`
	Done    int      `json:"done"`
	Failed  int      `json:"failed"`
	Results []string `json:"results"`
}
