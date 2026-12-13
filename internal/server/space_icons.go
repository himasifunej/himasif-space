package server

import (
	"embed"
	"net/http"
	"path"
)

// Space's own mark, the cube of internal/appui/assets/space.svg, as every
// icon the server advertises (#134): /favicon.ico, the pages' icon, the
// MCP serverInfo icons and the OAuth metadata's logo_uri. An AI's
// "add a connector" dialog takes its picture from one of these; before
// #134 /favicon.ico fell through to the web app's index.html and Gemini
// showed the HIMASIF logo of the parent domain instead. The PNGs and the
// ICO are the SVG rendered unchanged (space_icons/SOURCES.md).

//go:embed space_icons/*.svg space_icons/*.png space_icons/*.ico
var spaceIconFiles embed.FS

var spaceIconTypes = map[string]string{".svg": "image/svg+xml", ".png": "image/png", ".ico": "image/x-icon"}

// spaceIcon serves /favicon.ico, /apple-touch-icon.png and
// /halaman/ikon/{file}.
func spaceIcon(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	if name == "" {
		name = path.Base(r.URL.Path)
	}
	name = path.Base(name)
	typ := spaceIconTypes[path.Ext(name)]
	b, err := spaceIconFiles.ReadFile("space_icons/" + name)
	if err != nil || typ == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	// AIs fetch the icon from their own servers or show it in their page.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	w.Write(b)
}

// spaceServerInfo is the MCP serverInfo (Implementation) of /mcp: the
// name members see in their AI and Space's cube as its icons.
func (s *Server) spaceServerInfo() map[string]any {
	o := s.origin()
	return map[string]any{
		"name": "himasif-space", "title": "Himasif Space", "version": Version, "websiteUrl": o,
		"icons": []map[string]any{
			{"src": o + "/halaman/ikon/space.svg", "mimeType": "image/svg+xml", "sizes": []string{"any"}},
			{"src": o + "/halaman/ikon/space-512.png", "mimeType": "image/png", "sizes": []string{"512x512"}},
			{"src": o + "/halaman/ikon/space-192.png", "mimeType": "image/png", "sizes": []string{"192x192"}},
		},
	}
}

// spaceLogoURI is the logo_uri of the OAuth metadata.
func (s *Server) spaceLogoURI() string { return s.origin() + "/halaman/ikon/space-512.png" }
