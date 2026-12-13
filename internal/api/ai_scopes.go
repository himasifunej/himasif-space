package api

import "slices"

// AIScopeLabel says in plain Indonesian what a scope lets an AI do, for
// the Izinkan screen and the list of connected AIs. Each area adds its own
// scopes' labels from an init function in its own file:
//
//	func init() { AIScopeLabel[ScopeNotesRead] = "Membaca Catatan" }
//
// A scope with no label is shown as itself.
var AIScopeLabel = map[string]string{
	ScopeRemindersRead:  "Membaca Pengingat pribadimu",
	ScopeRemindersWrite: "Membuat Pengingat pribadi, menandainya selesai dan menggeser waktunya (tanpa menghapus)",
	ScopeTasksRead:      "Membaca tugas divisi yang kamu pegang",
	ScopeTasksWrite:     "Membuat dan mengubah tugas, hanya sejauh hakmu di Space",
}

// AIScopeText is the label of a scope, or the scope itself.
func AIScopeText(scope string) string {
	if l := AIScopeLabel[scope]; l != "" {
		return l
	}
	return scope
}

// AIScopesOAuth are the scopes an AI may ask for with OAuth: every scope
// a personal token may carry (AIScopesIssued, which other areas extend),
// and tasks:write. Read at call time, so scopes added in init functions
// are included.
func AIScopesOAuth() []string {
	out := slices.Clone(AIScopesIssued)
	if !slices.Contains(out, ScopeTasksWrite) {
		out = append(out, ScopeTasksWrite)
	}
	return out
}

// AIScopeFit is one scope as it fits the member's roles in their active
// period (GET /api/me/ai-scopes), for the Izinkan page and Hubungkan AI.
// A scope that does not apply (reading refleksi for a plain anggota,
// task drafts for someone who is not kadiv or 45) has Applies false and a
// short Reason; the server enforces rights on every call regardless.
type AIScopeFit struct {
	Scope   string `json:"scope"`
	Label   string `json:"label"`
	Applies bool   `json:"applies"`
	Reason  string `json:"reason,omitempty"`
}

// AIScopeOrder is the order scopes are offered in: personal first, then
// division work, then what only some roles have. Scopes not listed come
// after, sorted.
var AIScopeOrder = []string{
	ScopeRemindersRead, ScopeRemindersWrite, ScopeKnowledgeRead, ScopeKnowledgePropose,
	ScopeTasksRead, ScopeTasksEvidence, ScopeNotesRead, ScopeNotesWrite, ScopeReflectionsWrite,
	ScopeMembersRead, ScopeTasksWrite, ScopeTasksReview, ScopePingSend, ScopeReflectionsRead, ScopeMonitorRead,
}

// AIScopesOrdered is AIScopesOAuth in AIScopeOrder.
func AIScopesOrdered() []string {
	all := AIScopesOAuth()
	out := []string{}
	for _, sc := range AIScopeOrder {
		if slices.Contains(all, sc) {
			out = append(out, sc)
		}
	}
	rest := []string{}
	for _, sc := range all {
		if !slices.Contains(out, sc) {
			rest = append(rest, sc)
		}
	}
	slices.Sort(rest)
	return append(out, rest...)
}
