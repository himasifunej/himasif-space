package server

import (
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"net/http"
	"path"

	"github.com/himasifunej/himasif-space/internal/appui/assets/fonts"
)

// spacePageTmpl is the look the server's own pages share (/masuk and the
// OAuth pages): the app's honeycomb, Ace's island, the Space mark, its
// colours and IBM Plex, with the script that shows a form being sent.
//
//go:embed space_page.tmpl
var spacePageTmpl string

// pageNonce is a fresh nonce for a page's Content-Security-Policy.
func pageNonce() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.RawStdEncoding.EncodeToString(b)
}

// pageFont serves the IBM Plex faces of the server's pages, the same
// WOFF2s the web app draws with.
func pageFont(w http.ResponseWriter, r *http.Request) {
	name := path.Base(r.PathValue("file"))
	b, err := fonts.WOFF2.ReadFile(name)
	if err != nil || path.Ext(name) != ".woff2" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "font/woff2")
	w.Header().Set("Cache-Control", "public, max-age=2592000, immutable")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	w.Write(b)
}
