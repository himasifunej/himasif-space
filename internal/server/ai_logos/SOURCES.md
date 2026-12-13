# AI marks on the Izinkan page

Copies, unchanged, of `internal/appui/assets/ai/` (claude.svg,
openai-blossom-black.svg, muse.svg); their sources and licenses are in
`internal/appui/assets/SOURCES.md`, section "AI marks".

`gemini.svg` is Google's own SVG of Gemini's 2025 star, unchanged, from
<https://commons.wikimedia.org/wiki/File:Google_Gemini_icon_2025.svg>
(downloaded 12 December 2026, #134); the app draws `gemini.png`, the same
file rendered, since MyGo cannot draw its blur filters. The server serves
them at `/oauth/logo/<file>` for the OAuth Izinkan page, which has no wasm.
An AI without a mark gets its initials.
