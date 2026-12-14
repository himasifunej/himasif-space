package fonts

import "embed"

// TTF are the faces for native UI drawn outside the app, which embeds its
// own: Space's installer (internal/setup). A program that does not read it
// does not carry it.
//
//go:embed IBMPlexSans-Regular.ttf IBMPlexSans-Medium.ttf IBMPlexSans-SemiBold.ttf IBMPlexMono-Regular.ttf IBMPlexMono-Medium.ttf
var TTF embed.FS
