package api

// Scopes of Catatan for an AI (1.1, #113). notes:read reads and searches
// the notes and prokers the member may read; notes:write makes notes, adds
// blocks marked "oleh <AI>", changes the AI's own blocks, moves notes to
// the trash and makes prokers (kadiv only). The member's rights narrow it
// further, as for every scope.
const (
	ScopeNotesRead  = "notes:read"
	ScopeNotesWrite = "notes:write"
)

func init() {
	AIScopesIssued = append(AIScopesIssued, ScopeNotesRead, ScopeNotesWrite)
}
