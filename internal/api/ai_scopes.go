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
