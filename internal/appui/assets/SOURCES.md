# Space identity and interface assets

These assets were copied without visual changes from the approved Space UI
prototype, revision 03.1, on 27 October 2026:
`prototypes/space-ui/frontend` in the local UI draft project.

- `space.svg`: Space's prototype brand mark, created for HIMASIF Space. Display
  using `ui.Image` to preserve the warm gold cube and dark rounded square.
- `mediatek.png`: the Mediatek division logo displayed by
  [HIMASIF's profile](https://himasif.id/app/profil), originally fetched from
  <https://v2.himasif.id/storage/25/5.-MEDIATEK.png>.
- `humas.png`: the Humas division logo displayed by the same profile, originally
  fetched from <https://v2.himasif.id/storage/24/4.-HUMAS.png>.
- `psdm.png`: PSDM division logo from <https://v2.himasif.id/storage/20/1.-PSDM.png>.
- `kaderisasi.png`: Kaderisasi division logo from
  <https://v2.himasif.id/storage/22/2.-KADERISASI.png>.
- `litbang.png`: Litbang division logo from
  <https://v2.himasif.id/storage/23/3.-LITBANG.png>.
- `himasif.png`: the HIMASIF organization logo that
  [HIMASIF's profile](https://himasif.id/app/profil) shows, fetched on
  9 December 2026 from <https://himasif.id/media/21/2.-Logo-HIMASIF-A.png>
  (2667 × 2667) and scaled to 320 × 320 with FFmpeg, keeping its alpha. BPH
  has no division emblem of its own and uses this logo, by the owner's
  decision of 9 December 2026.

Division assets are embedded for offline display; their artwork and colors are
preserved. Files are fetched from the profile above at full size and scaled down
by `ui.Image`. Lookups use the slugs written by `internal/seed` (`humas`,
`kader`, `litbang`, `mediatek`, `psdm`); `kaderisasi` is accepted as an alias.
`bph` maps to `himasif.png`. Unknown division slugs deliberately return no logo
(a neutral letter mark is drawn), and a shared space such as Medhum does not
inherit either division's identity (a neutral shared mark is drawn). Logos are
drawn with `ui.Image`, untinted, wherever a Space is marked: the sidebar, Space
saya, Identitas space, Untukku and task/meeting headers.

`../icons.go` contains the prototype's local interface SVG paths from `app.js`
and `refined.js`. Settings and WhatsApp use the refined paths approved after the
prototype's icon alignment review:

- Settings: [Lucide settings](https://github.com/lucide-icons/lucide/blob/main/icons/settings.svg),
  ISC license, copyright (c) 2026 Lucide Icons and Contributors.
- Eye-off (the password fields' "Sembunyikan kata sandi" button):
  [Lucide eye-off](https://github.com/lucide-icons/lucide/blob/main/icons/eye-off.svg),
  ISC license, copyright (c) 2026 Lucide Icons and Contributors, added on
  9 December 2026.
- WhatsApp: [Tabler brand-whatsapp](https://github.com/tabler/tabler-icons/blob/main/icons/outline/brand-whatsapp.svg),
  MIT license, copyright (c) 2020–2026 Paweł Kuna.

Other interface paths are retained from the local Space prototype. Icons use a
24 × 24 viewBox, round stroke caps/joins, and MyGo-supported paths, rectangles,
circles, ellipses, and transforms. They are parsed once and tinted by `ui.Icon`.

## Third-party icon licenses

Upstream license texts are included alongside the assets, fetched on
27 October 2026:

- [Lucide license](LICENSE-lucide.txt), from
  <https://raw.githubusercontent.com/lucide-icons/lucide/main/LICENSE>.
- [Tabler license](LICENSE-tabler.txt), from
  <https://raw.githubusercontent.com/tabler/tabler-icons/main/LICENSE>.

## Fonts

Canvas A sets the interface in IBM Plex Sans and numbers, dates and key badges
in IBM Plex Mono. `fonts/` holds unmodified files of the IBM Plex release,
fetched on 8 November 2026 from <https://github.com/IBM/plex>
(`packages/plex-sans` and `packages/plex-mono`, `fonts/complete/ttf` and
`fonts/complete/woff2`):

- `IBMPlexSans-Regular`, `-Medium`, `-SemiBold` (400, 500, 600) and
  `IBMPlexMono-Regular`, `-Medium` (400, 500), each as `.ttf` and `.woff2`.
- [`fonts/OFL.txt`](fonts/OFL.txt): the SIL Open Font License 1.1 they are
  released under (Reserved Font Name "Plex"); the sans and mono license
  files are identical.

The desktop app embeds only the TTFs and the web app only the WOFF2s
(`../fonts_desktop.go`, `../fonts_web.go`), about 300 KB in the WebAssembly.

## AI marks (`ai/`, Integrasi › Hubungkan AI)

Used only to name which AI a token is for; no endorsement by these companies
is implied. Files are kept exactly as downloaded on 11 December 2026.

- `claude.svg`: Claude mark from [Simple Icons](https://simpleicons.org/?q=claude)
  16.40.0 (slug `claude`, brand hex `#D97757`, source claude.ai). Simple Icons
  publishes its SVGs under CC0 1.0; the mark remains Anthropic's trademark.
  Drawn as an icon tinted with the brand hex.
- `gemini.png`: Google Gemini's 2025 four-point star, rendered unchanged at
  128 × 128 by Chromium (Playwright's bundled build) on 12 December 2026 from
  Google's own SVG, as kept on Wikimedia Commons:
  <https://commons.wikimedia.org/wiki/File:Google_Gemini_icon_2025.svg>
  ("Extracted from About Gemini (Inline SVG)", <https://gemini.google/about/>;
  Commons lists it as public domain, the mark remains Google's trademark). A
  PNG because the star's colors are blurred shapes (SVG filters), which
  MyGo's SVG renderer does not draw; the server serves the SVG itself
  (`internal/server/ai_logos/gemini.svg`). Replaces the purple Simple Icons
  sparkle of 11 December 2026 (#134).
- `openai-blossom-black.svg`, `openai-blossom-white.svg`: the OpenAI Blossom
  from OpenAI's official logo pack, <https://cdn.openai.com/brand/openai-logos.zip>,
  linked from <https://openai.com/brand> (files `OAI_OpenAI-Blossom_Black.svg`
  and `OAI_OpenAI-Blossom_White.svg`, unchanged). OpenAI's brand guidelines
  apply: the logo is used exactly as provided, black or white only, never
  recolored. Simple Icons no longer carries OpenAI marks, so the official pack
  is used. Shown for ChatGPT, white on dark themes and black on light ones.
- `muse.svg`: Muse (Meta AI) mark, traced on 12 December 2026 from
  `muse-source.png`, the 148 × 148 PNG the owner provided (kept unchanged as
  the source; not embedded). One stroke with round caps, its centreline fitted
  to the PNG (overlap 93 %, differences only on the 1 px edge), with the PNG's
  blue gradient `#004BD6` → `#0086F8` from top left to bottom right. The mark
  remains Meta's trademark. Drawn in its own colors on light themes and as an
  icon tinted `#4C94FF` on dark ones, where the gradient's dark end is too
  faint (2.5:1).
- Lainnya (any other MCP client): Space's own spark icon.

sha256 (first 16 hex): claude `2d6fda79eb18ddcc`, gemini `a6228d8846040401`,
blossom black `75c1e9fffa5e8c43`, blossom white `01d158767c4eec0e`, muse
`9ac4075cdd4c51b0`, muse-source.png `519718c1e8dd00e5`.
