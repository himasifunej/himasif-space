package api

import "slices"

// Scopes of #114. reflections:write lets an AI fill in its member's own
// reflection; reflections:read lets it read the reflections its member may
// read (Kaderisasi, BPH, a kadiv for their division), to summarize themes.
// The hari-H tools use notes:read and notes:write (ai_scopes_notes.go).
const (
	ScopeReflectionsRead  = "reflections:read"
	ScopeReflectionsWrite = "reflections:write"
)

func init() {
	for _, s := range []string{ScopeReflectionsRead, ScopeReflectionsWrite} {
		if !slices.Contains(AIScopesIssued, s) {
			AIScopesIssued = append(AIScopesIssued, s)
		}
	}
	AIScopeLabel[ScopeReflectionsWrite] = "Mengisi refleksimu (tidak anonim: dibaca Divisi Kaderisasi, kadiv divisimu, dan BPH)"
	AIScopeLabel[ScopeReflectionsRead] = "Membaca refleksi yang boleh kamu baca (Kaderisasi, BPH, kadiv untuk divisinya)"
}
