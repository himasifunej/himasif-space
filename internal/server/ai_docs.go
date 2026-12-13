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

// developersCSP is /developers' policy: no script of its own, only
// Cloudflare Web Analytics' beacon, which the edge injects, from the same
// hosts as the landing's (siteCSP) and reporting to /cdn-cgi/rum on this
// origin (owner's decision, 13 Dec 2026).
const developersCSP = "default-src 'none'; style-src 'unsafe-inline'; " +
	"script-src https://static.cloudflareinsights.com; connect-src 'self' https://cloudflareinsights.com; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

func (s *Server) developersPage(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Security-Policy", developersCSP)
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
