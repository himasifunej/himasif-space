package api

import "slices"

// Scopes of #114. reflections:write lets an AI fill in its member's own
// reflection; reflections:read lets it read the reflections its member may
// read (Kaderisasi, BPH, a kadiv for their division), to summarize themes.
// The hari-H tools use notes:read and notes:write, the scopes of the
// typed notes of #113: ScopeHariHRead and ScopeHariHWrite carry those values
// until #113's own constants land, when the integrator may merge them.
const (
	ScopeReflectionsRead  = "reflections:read"
	ScopeReflectionsWrite = "reflections:write"
	ScopeHariHRead        = "notes:read"
	ScopeHariHWrite       = "notes:write"
)

func init() {
	for _, s := range []string{ScopeReflectionsRead, ScopeReflectionsWrite, ScopeHariHRead, ScopeHariHWrite} {
		if !slices.Contains(AIScopesIssued, s) {
			AIScopesIssued = append(AIScopesIssued, s)
		}
	}
}
