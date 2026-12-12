# Space's icons, as the server serves them (#134)

- `space.svg`: copy, unchanged, of `internal/appui/assets/space.svg`, Space's
  cube (provenance in `internal/appui/assets/SOURCES.md`).
- `space-192.png`, `space-512.png`, `apple-touch-icon.png` (180 px), and the
  16, 32 and 48 px PNGs inside `favicon.ico`: `space.svg` rendered by
  Chromium (Playwright's bundled build) at that size with a transparent
  background, nothing redrawn, on 12 December 2026.

Served at `/favicon.ico`, `/apple-touch-icon.png` and `/halaman/ikon/<file>`,
and named in the MCP `serverInfo.icons` and the OAuth metadata `logo_uri`.
