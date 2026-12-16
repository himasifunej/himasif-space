# Situs publik: landing dan docs (#136, desain D #138)

Space melayani halaman publiknya sendiri di domain yang sama dengan aplikasi web. Tidak ada domain baru. Tampilannya opsi D kanvas `463fe0064280` dengan footer F1 dan suntingan owner (#138); rinciannya di [docs/handoff/landing-d-138.md](../handoff/landing-d-138.md).

## Yang dilayani server

| Alamat | Isi |
|---|---|
| `GET /` | Ada cookie sesi web yang sah (`__Host-space_session`/`space_session`, #124): **aplikasi web**, sama seperti sebelumnya (`X-Robots-Tag: noindex`). Tidak ada sesi: **landing**. `Vary: Cookie`, `Cache-Control: no-cache`. Cookie yang sudah dicabut dihapus. |
| `GET /?akun=lupa`, `/?akun=tautan` | Selalu aplikasi (tautan dari `/masuk` untuk lupa sandi dan tautan WhatsApp) |
| `GET /app` | Selalu aplikasi web, dengan atau tanpa sesi (noindex). Tujuan tautan lama `/#/…` dari landing |
| `GET /docs`, `/docs/{slug}` | Docs: indeks dan artikel. Slug yang tidak ada → 404 HTML noindex |
| `GET /situs/*` | CSS, JS, logo HIMASIF dan divisi (`img/logo-*.webp`), og.png. Dengan `?v=<hash>` di-cache setahun (immutable), tanpanya 1 jam |
| `GET /robots.txt` | Bila diindeks: `Allow` untuk `/$`, `/docs`, `/developers`, `/llms.txt`, aset situs, huruf, dan ikon Space (`/favicon.ico`, `/apple-touch-icon.png`, `/halaman/ikon/`); `Disallow: /` untuk sisanya, plus `Sitemap:`. Bila tidak: `Disallow: /` |
| `GET /sitemap.xml` | `/`, `/docs`, `/developers`, semua artikel docs. 404 bila tidak diindeks |
| Lainnya | Tidak berubah: `/masuk`, `/oauth/*`, `/mcp`, `/.well-known/*`, `/developers`, `/llms.txt`, `/unduh/windows`, `/halaman/*`, `/t/…`, `/r/…`, `/api/*`, file web app (`/space.*.wasm`, `/manifest.webmanifest`, `/icon.png`, …) |

Di landing, skrip kecil di `<head>` (`/situs/space.js`, sebelum halaman tergambar) memindahkan:
- tautan lama `/#/…` (email undangan, pemulihan, serah terima admin, `/t/` dan `/r/` yang belum masuk, ringkasan pemantauan) ke `/app#/…`, dengan query yang sama;
- PWA yang dibuka tanpa sesi (`display-mode: standalone`) ke `/masuk`.

Di docs, skrip yang sama memuat halaman docs lain lewat `fetch` (kerangka tampil sambil menunggu), menukar artikel, daftar isi, dan daftar samping, lalu `pushState`. Karena itu CSP halaman situs memuat `connect-src 'self'`. Tanpa JavaScript, semua tautan tetap tautan biasa.

## Pengindeksan mesin pencari

`SPACE_SITE_INDEX` (opsional):
- kosong: diindeks bila `SPACE_ENV=production`, tidak bila lainnya;
- `true`/`1` atau `false`/`0` memaksa.

Bila tidak diindeks, landing dan docs membawa `<meta name="robots" content="noindex">` dan `X-Robots-Tag: noindex`, `robots.txt` menolak semua, dan `sitemap.xml` 404. Aplikasi (`/` dengan sesi, `/app`, `?akun=`) **selalu** noindex.

**Instans uji (`space.tiyoouw.app`, spacedev) perlu `SPACE_SITE_INDEX=false`** di env-nya bila berjalan dengan `SPACE_ENV=production`, supaya mesin pencari hanya mengindeks instans stabil `space.himasif.id`. Origin di canonical, OG, dan sitemap diambil dari `SPACE_PUBLIC_URL`.

## Mengubah isi

- Landing: `internal/server/site/landing.tmpl`. Docs: satu file per artikel di `internal/server/site/docs/NN-slug.html`, dengan front matter (`title`, `summary`, `group`, `roles`, `keywords`) di antara dua baris `---`. Urutan dari angka `NN`, slug dari sisanya. Heading `<h2 id="…">` menjadi daftar "Di halaman ini" dan entri palet Ctrl K.
- Templat bersama ada di `base.tmpl` (head, navbar pil dengan Ace, footer F1, Ctrl K); ikon di `sprite.tmpl`. Ace mengambil kalimatnya dari `data-say` (kunci = id bagian).
- Aplikasi di halaman depan digambar dengan HTML dan CSS (data contoh di `landing.tmpl`), bukan tangkapan layar. Logo di `situs/img/logo-*.webp` dibuat dari `internal/appui/assets/*.png` (232 px, webp).
- "Yang baru" menampilkan daftar `Nanti`, bagian `Segera` bila ada fitur yang hampir rilis, lalu rilis dari `internal/changelog/changelog.json`. Versi di footer mengikuti rilis bernomor pertama.
- `TestSiteContent` memeriksa setiap tautan internal dan jangkar; `TestSiteLandingSignedOut` memeriksa isi suntingan owner, logo, dan ukuran halaman (≤ 96 KB).
- `TestSiteDemo` menjalankan aplikasi dengan data contoh (lihat `docs/handoff/landing-docs-136.md`) untuk uji Playwright.
