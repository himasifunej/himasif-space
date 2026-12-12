// Package fonts holds the IBM Plex faces of Space (SIL OFL 1.1, OFL.txt),
// as WOFF2 for the server's own pages (/masuk, the OAuth pages), which
// draw with the same letters as the app.
package fonts

import "embed"

// WOFF2 are the faces, by file name (IBMPlexSans-Regular.woff2, …).
//
//go:embed *.woff2
var WOFF2 embed.FS
