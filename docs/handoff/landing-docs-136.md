# Landing dan docs di domain yang sama (#136)

Branch `feat/136-landing-docs`. Desain: kanvas `2abe0beb9f14`. Owner memilih opsi A (Sarang), ditambah "Pilih peranmu" dari B dan palet docs Ctrl K dari C. Isi `/docs/ai` mengikuti alur Hubungkan AI dari #135: pilih AI → Izinkan (OAuth), tanpa key; API key hanya untuk "Lainnya". Operasional: [docs/operations/situs.md](../operations/situs.md).

## Rute

| Permintaan | Hasil |
|---|---|
| `/` + cookie sesi web sah | aplikasi web (sama seperti sebelumnya), noindex |
| `/` tanpa sesi, atau sesi dicabut/kedaluwarsa | landing; cookie basi dihapus |
| `/` + sesi desktop yang ditempel sebagai cookie | landing (cookie hanya menerima sesi `web`, #124) |
| `/?akun=lupa`, `/?akun=tautan` | aplikasi |
| `/#/…` tanpa sesi | landing → JS di `<head>` → `/app#/…` (query ikut) |
| PWA standalone tanpa sesi | landing → JS → `/masuk` |
| `/app` | aplikasi, selalu, noindex |
| `/docs`, `/docs/{slug}` | docs |
| `/situs/*`, `/robots.txt`, `/sitemap.xml` | aset situs dan berkas SEO |
| `/masuk`, `/oauth/*`, `/mcp`, `/.well-known/*`, `/developers`, `/llms.txt`, `/unduh/windows`, `/halaman/*`, `/t/…`, `/r/…`, `/api/*`, berkas web app | tidak berubah |

`/t/…` dan `/r/…` tetap mengarah ke `/#/tugas/…` dan `/#/rapat/…`. Bila sudah masuk, `/` memberi aplikasi, yang membuka fragmennya. Bila belum, landing meneruskan ke `/app#/…`. Di sana aplikasi mengirim ke `/masuk?next=/#/…`, lalu kembali ke `/` yang kini membawa cookie.

## Kenapa tanpa cookie petunjuk

Sejak #124, sesi web berupa cookie HttpOnly (`__Host-space_session` di https), SameSite=Lax, 30 hari, dan diperpanjang selama dipakai. Server sendiri bisa membacanya di `GET /`, lalu memeriksanya ke DB (`signedInWeb`, satu query yang sama dengan setiap panggilan API). Karena itu tidak perlu cookie petunjuk yang bisa dibaca JS:
- anggota yang sudah masuk tidak pernah melihat landing berkedip, karena keputusannya diambil sebelum byte pertama;
- cookie petunjuk akan bisa basi, misalnya setelah Keluar di perangkat lain atau sesi dicabut, dan membutuhkan aturan sinkron tambahan.

SameSite=Lax tetap mengirim cookie pada navigasi tingkat atas dari situs lain, misalnya tautan dari WhatsApp atau email, jadi bookmark dan tautan luar juga langsung membuka aplikasi.

## Kenapa ada `/app`

Aplikasi merutekan lewat fragmen (`/#/…`), dan fragmen tidak pernah sampai ke server. Server tidak bisa membedakan `/` biasa dari `/#/undangan?…` atau `/#/pemulihan?…`, padahal dua tautan email itu justru dibuka oleh orang yang **belum** masuk. `/app` adalah pintu tetap ke aplikasi tanpa memandang sesi. Landing hanya meneruskan ke sana bila ada fragmen `#/`. Bookmark `/`, `start_url` PWA (`./`), dan tautan yang sudah ada tidak perlu diubah dan tidak ada redirect server. `index.html` web app memakai jalur aset relatif, jadi `/app` (tanpa garis miring akhir) memuat berkas yang sama.

Tidak ada yang dipindah ke `/app` secara permanen. Aplikasi tetap tinggal di `/`.

## Berkas

- `internal/server/site.go`: rute, render, aset berversi, robots, sitemap, daftar rilis (`siteChanges`). (Peran kini ada di `landing.tmpl`, lihat #138.)
- `internal/server/site/*.tmpl`: `base` (head, nav, footer), `landing`, `docs`, `sprite` (ikon lucide).
- `internal/server/site/docs/*.html`: 24 artikel. Isinya dari `internal/guides/content`, CHANGELOG, Pengetahuan seed, dan `internal/appui/ai_agents.go`.
- `internal/server/site/situs/`: `space.css`, `space.js` (tema, siklus pesan Ace, palet, penerus `#/`), `og.png`, `img/*.webp`. Favicon memakai ikon Space bersama dari #134 (`/favicon.ico`, `/halaman/ikon/space.svg`, `/apple-touch-icon.png`).
- `internal/config`: `SiteIndex` (`SPACE_SITE_INDEX`).
- `internal/server/server.go`: `siteRoutes` dipasang setelah rute lain; `webApp` menandai halaman aplikasi noindex.

Tanpa framework dan tanpa build step. JS sekitar 4 KB tanpa minifikasi, CSP `script-src 'self'`, tanpa font atau skrip pihak ketiga (huruf Plex dari `/halaman/font`).

## Gambar aplikasi

Sejak #138 ([landing-d-138.md](landing-d-138.md)) halaman depan tidak lagi memakai tangkapan layar: aplikasinya digambar dengan HTML dan CSS. `TestSiteDemo` tetap dipakai untuk uji Playwright dengan aplikasi sungguhan.

Gambar di landing adalah tangkapan aplikasi web sungguhan dengan data contoh, bukan mockup. Cara membuatnya ulang:

```bash
make web
SPACE_TEST_DATABASE_URL=… SPACE_SITE_DEMO_ADDR=127.0.0.1:8799 SPACE_SITE_DEMO_WEB=$PWD/app/build/web \
  SPACE_SITE_DEMO_NOW=2026-12-14T08:30:00+07:00 SPACE_SITE_DEMO_OUT=/tmp/demo.txt \
  go test ./internal/server -run 'TestSiteDemo$' -v -timeout 45m
```

`TestSiteDemo` membuat organisasi contoh (Nadia, kadiv Mediatek; Raka, Salsa, Dimas), tujuh tugas, dua rapat, satu notulen dengan tindak lanjut, Pengingat, dan satu klien OAuth Muse. Ia mencetak akun masuk dan alamat Izinkan, lalu melayani selama `SPACE_SITE_DEMO_FOR` (bawaan 5 menit). Ambil tangkapan dengan jam browser yang ditetapkan ke `SPACE_SITE_DEMO_NOW` (Playwright `clock.setFixedTime`), simpan sebagai webp di `situs/img/` (`-l` terang, `-d` gelap), dan sesuaikan `width`/`height` di `landing.tmpl`. DB uji yang dibuat demo dihapus saat tes selesai. Bila proses dihentikan paksa, DB itu tertinggal dan perlu dihapus sendiri. Gambar pulau Ace disusun dari `docs/screenshots/127-pulau-ace-v3/`.

## Uji

- `site_test.go`: tautan dan jangkar internal, header landing, aplikasi di `?akun=` dan `/app`, catch-all lama, `/t/`, isi `space.js`, docs dan 404, robots dan sitemap (diindeks dan tidak), `SPACE_SITE_INDEX`, dan dengan DB: cookie web → aplikasi, sesi desktop → landing, setelah Keluar → landing dan cookie dihapus.
- Playwright Chromium bawaan di 390 (gelap) dan 1440 (terang): landing belum masuk, docs, `/docs/ai`, palet Ctrl K, dan setelah `/masuk` → `/` tetap aplikasi (`/#/untukku`). `/#/tugas/…` tanpa sesi → `/app#/tugas/…`. Tangkapan: `docs/screenshots/136-landing-docs/`.

## Belum

- Instans uji perlu `SPACE_SITE_INDEX=false` (lihat operasional) sebelum branch ini di-deploy ke sana.
- Entri "Hubungkan AI" di sidebar aplikasi (#135) belum ada di dev, jadi docs menyebut Pengaturan › Integrasi › Hubungkan AI. Perbarui `50-ai.html` bila #135 masuk.
