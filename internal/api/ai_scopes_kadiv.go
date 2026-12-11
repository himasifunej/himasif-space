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
// the member confirms it in Space.
const (
	ScopeTasksEvidence = "tasks:evidence"
	ScopeTasksReview   = "tasks:review"
	ScopePingSend      = "ping:send"
	ScopeMembersRead   = "members:read"
	ScopeMonitorRead   = "monitor:read"
)

func init() {
	AIScopeLabel[ScopeTasksEvidence] = "Menyiapkan setoran bukti tugasmu (kamu menyetujuinya dulu di Space)"
	AIScopeLabel[ScopeTasksReview] = "Menyiapkan ACC atau permintaan revisi bukti (kamu menyetujuinya dulu di Space)"
	AIScopeLabel[ScopePingSend] = "Menyiapkan Ping ke anggota (kamu menyetujuinya dulu di Space)"
	AIScopeLabel[ScopeMembersRead] = "Membaca nama anggota Space-mu, untuk mencocokkan PJ"
	AIScopeLabel[ScopeMonitorRead] = "Membaca ringkasan pemantauan BPH, bila kamu pemantau"
	AIScopeLabel[ScopeTasksWrite] = "Menyiapkan tugas baru untuk anggota, sejauh hakmu di Space (kamu menyetujuinya dulu di Space)"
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
