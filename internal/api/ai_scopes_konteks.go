package api

// Scopes of Pengetahuan HIMASIF (#112). knowledge:read lets an AI read the
// organization's knowledge page; knowledge:propose lets it propose a change
// to one section, which a BPH member or a kadiv accepts or rejects in
// Space. An AI never writes the page itself.
const (
	ScopeKnowledgeRead    = "knowledge:read"
	ScopeKnowledgePropose = "knowledge:propose"
)

func init() {
	AIScopesIssued = append(AIScopesIssued, ScopeKnowledgeRead, ScopeKnowledgePropose)
	AIScopeLabel[ScopeKnowledgeRead] = "Membaca Pengetahuan HIMASIF"
	AIScopeLabel[ScopeKnowledgePropose] = "Mengusulkan perbaikan Pengetahuan HIMASIF (BPH, kadiv, atau pendamping kadiv yang memutuskan)"
}
