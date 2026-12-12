# AI marks on the Izinkan page

Copies, unchanged, of `internal/appui/assets/ai/` (claude.svg, gemini.svg,
openai-blossom-black.svg, muse.svg); their sources and licenses are in
`internal/appui/assets/SOURCES.md`, section "AI marks". The server serves
them at `/oauth/logo/<file>` for the OAuth Izinkan page, which has no wasm.
An AI without a mark gets its initials.
