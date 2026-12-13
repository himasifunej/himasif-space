// Package ai describes the tools Space's MCP server offers to AI agents
// (ADR 0004). It holds only what a tool is (name, description, scope,
// input schema); running one stays in internal/server, which registers a
// handler under the same name. Each feature registers its tools from an
// init() in a file of its own (tools_konteks.go, tools_notes.go, …), so
// features do not edit one shared list.
package ai

import (
	"fmt"
	"sync"
)

// Tool is one MCP tool. Description says, in Indonesian, what it does, when
// to use it and when not to (see Desc). Scope is the scope a connection
// needs to see and call it; empty means every connection may.
type Tool struct {
	Name        string
	Title       string
	Description string
	Scope       string
	Schema      map[string]any
	Annotations map[string]any
}

var (
	mu    sync.RWMutex
	tools []Tool
	index = map[string]int{}
)

// Register adds a tool. A second tool with the same name is a programming
// error and panics at start.
func Register(t Tool) {
	mu.Lock()
	defer mu.Unlock()
	if t.Name == "" {
		panic("ai: tool without a name")
	}
	if _, dup := index[t.Name]; dup {
		panic(fmt.Sprintf("ai: tool %q registered twice", t.Name))
	}
	index[t.Name] = len(tools)
	tools = append(tools, t)
}

// Tools returns the registered tools, in registration order.
func Tools() []Tool {
	mu.RLock()
	defer mu.RUnlock()
	return append([]Tool(nil), tools...)
}

// Lookup returns the tool named name.
func Lookup(name string) (Tool, bool) {
	mu.RLock()
	defer mu.RUnlock()
	i, ok := index[name]
	if !ok {
		return Tool{}, false
	}
	return tools[i], true
}
