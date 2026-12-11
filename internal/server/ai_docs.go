package server

import (
	_ "embed"
	"net/http"
	"strings"
)

// The public docs of Space's AI API: a page for people (/developers), the
// OpenAPI document for tools (/developers/openapi.json) and a short text
// for agents (/llms.txt). Only the origin changes between instances.

//go:embed ai_developers.html
var developersHTML string

//go:embed ai_llms.txt
var llmsText string

//go:embed ai_openapi.json
var openAPIJSON string

func (s *Server) origin() string { return strings.TrimRight(s.cfg.PublicURL, "/") }

func (s *Server) developersPage(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.Write([]byte(strings.ReplaceAll(developersHTML, "{{ORIGIN}}", s.origin())))
}

func (s *Server) openAPI(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Access-Control-Allow-Origin", "*")
	w.Write([]byte(strings.ReplaceAll(openAPIJSON, "{{ORIGIN}}", s.origin())))
}

func (s *Server) llmsTxt(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	w.Write([]byte(strings.ReplaceAll(llmsText, "{{ORIGIN}}", s.origin())))
}
