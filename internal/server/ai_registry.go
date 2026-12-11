package server

import (
	"encoding/json"
	"net/http"

	"github.com/himasifunej/himasif-space/internal/ai"
)

// mcpToolFunc runs one registered MCP tool: raw is its arguments (read them
// with mcpArgs), the answer is built with mcpResult. An *apiError is
// answered to the AI as isError with its message; any other error is an
// internal error.
type mcpToolFunc func(s *Server, r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error)

var mcpHandlers = map[string]mcpToolFunc{}

// registerMCPTool adds a tool to /mcp: its description (internal/ai) and
// the handler that runs it. Call it from an init() in the feature's own
// file (ai_tools_konteks.go, ai_tools_notes.go, ai_tools_kadiv.go, …).
// t.Scope empty means every connection sees and may call the tool.
func registerMCPTool(t ai.Tool, call mcpToolFunc) {
	ai.Register(t)
	mcpHandlers[t.Name] = call
}

// mcpRegistered returns the registered tools as MCP lists them.
func mcpRegistered() []mcpTool {
	out := []mcpTool{}
	for _, t := range ai.Tools() {
		schema := t.Schema
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		ann := t.Annotations
		if ann == nil {
			ann = ai.Write
		}
		out = append(out, mcpTool{Name: t.Name, Title: t.Title, Description: t.Description, InputSchema: schema, Annotations: ann})
	}
	return out
}
