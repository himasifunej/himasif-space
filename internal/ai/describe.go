package ai

import "strings"

// Desc writes a tool description the same way for every tool, so an agent
// reads them alike: what it does, when to use it, when not to, and (if
// any) what the member must agree to first. Keep each part one or two
// short Indonesian sentences. Full guide: internal/ai/PANDUAN.md.
func Desc(apa, kapan, jangan, persetujuan string) string {
	parts := []string{strings.TrimSpace(apa)}
	if kapan = strings.TrimSpace(kapan); kapan != "" {
		parts = append(parts, "Pakai saat: "+kapan)
	}
	if jangan = strings.TrimSpace(jangan); jangan != "" {
		parts = append(parts, "Jangan pakai: "+jangan)
	}
	if persetujuan = strings.TrimSpace(persetujuan); persetujuan != "" {
		parts = append(parts, "Sebelum memanggil: "+persetujuan)
	}
	return strings.Join(parts, "\n")
}

// Annotation sets for Tool.Annotations (MCP tool annotations).
var (
	ReadOnly   = map[string]any{"readOnlyHint": true, "openWorldHint": false}
	Write      = map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": false}
	Idempotent = map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}
)
