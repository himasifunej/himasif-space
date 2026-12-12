# Situs publik: landing dan docs (#136)

Space melayani halaman publiknya sendiri di domain yang sama dengan aplikasi web. Tidak ada domain baru.

## Yang dilayani server

| Alamat | Isi |
|---|---|
| `GET /` | Ada cookie sesi web yang sah (`__Host-space_session`/`space_session`, #124): **aplikasi web**, sama seperti sebelumnya (`X-Robots-Tag: noindex`). Tidak ada sesi: **landing**. `Vary: Cookie`, `Cache-Control: no-cache`. Cookie yang sudah dicabut dihapus. |
| `GET /?akun=lupa`, `/?akun=tautan` | Selalu aplikasi (tautan dari `/masuk` untuk lupa sandi dan tautan WhatsApp) |
| `GET /app` | Selalu aplikasi web, dengan atau tanpa sesi (noindex). Tujuan tautan lama `/#/…` dari landing |
| `GET /docs`, `/docs/{slug}` | Docs: indeks dan artikel. Slug yang tidak ada → 404 HTML noindex |
| `GET /situs/*` | CSS, JS, gambar, og.png. Dengan `?v=<hash>` di-cache setahun (immutable), tanpanya 1 jam |
| `GET /robots.txt` | Bila diindeks: `Allow` untuk `/$`, `/docs`, `/developers`, `/llms.txt`, aset situs, huruf, dan ikon Space (`/favicon.ico`, `/apple-touch-icon.png`, `/halaman/ikon/`); `Disallow: /` untuk sisanya, plus `Sitemap:`. Bila tidak: `Disallow: /` |
| `GET /sitemap.xml` | `/`, `/docs`, `/developers`, semua artikel docs. 404 bila tidak diindeks |
| Lainnya | Tidak berubah: `/masuk`, `/oauth/*`, `/mcp`, `/.well-known/*`, `/developers`, `/llms.txt`, `/unduh/windows`, `/halaman/*`, `/t/…`, `/r/…`, `/api/*`, file web app (`/space.*.wasm`, `/manifest.webmanifest`, `/icon.png`, …) |

Di landing, skrip kecil di `<head>` (`/situs/space.js`, sebelum halaman tergambar) memindahkan:
- tautan lama `/#/…` (email undangan, pemulihan, serah terima admin, `/t/` dan `/r/` yang belum masuk, ringkasan pemantauan) ke `/app#/…`, dengan query yang sama;
- PWA yang dibuka tanpa sesi (`display-mode: standalone`) ke `/masuk`.

## Pengindeksan mesin pencari

`SPACE_SITE_INDEX` (opsional):
- kosong: diindeks bila `SPACE_ENV=production`, tidak bila lainnya;
- `true`/`1` atau `false`/`0` memaksa.

Bila tidak diindeks, landing dan docs membawa `<meta name="robots" content="noindex">` dan `X-Robots-Tag: noindex`, `robots.txt` menolak semua, dan `sitemap.xml` 404. Aplikasi (`/` dengan sesi, `/app`, `?akun=`) **selalu** noindex.

**Instans uji (`space.tiyoouw.app`, spacedev) perlu `SPACE_SITE_INDEX=false`** di env-nya bila berjalan dengan `SPACE_ENV=production`, supaya mesin pencari hanya mengindeks instans stabil `space.himasif.id`. Origin di canonical, OG, dan sitemap diambil dari `SPACE_PUBLIC_URL`.

## Mengubah isi

- Landing: `internal/server/site/landing.tmpl`. Docs: satu file per artikel di `internal/server/site/docs/NN-slug.html`, dengan front matter (`title`, `summary`, `group`, `roles`, `keywords`) di antara dua baris `---`. Urutan dari angka `NN`, slug dari sisanya. Heading `<h2 id="…">` menjadi daftar "Di halaman ini" dan entri palet Ctrl K.
- `TestSiteContent` memeriksa setiap tautan internal dan jangkar.
- Gambar aplikasi di `internal/server/site/situs/img/` diambil dari aplikasi sungguhan dengan data contoh: `TestSiteDemo` (lihat `docs/handoff/landing-docs-136.md`).
