# Landing dan docs desain D (#138)

Branch `feat/138-landing-d` dari `dev` (`4dd6e23`). Desain: kanvas `463fe0064280`. Owner memilih opsi **D** (halaman B "Peta sarang", navbar pil dari A, Ace di navbar seperti C) dengan **footer F1**, lalu menyunting desain 7, 8, dan 9 lewat agen kanvas (versi 62). Yang dibangun mengikuti versi owner. Rute, cookie, dan `/app` tidak berubah dari #136 ([landing-docs-136.md](landing-docs-136.md)); operasional: [docs/operations/situs.md](../operations/situs.md).

## Suntingan owner yang diikuti

| Di kanvas | Di situs |
|---|---|
| Judul hero "Semua dalam satu ruang bersama." | `landing.tmpl` |
| Lede hero: "BPH dan kelima divisi HIMASIF" | `landing.tmpl` |
| Fakta "5 divisi, dan BPH juga punya Space sendiri" (bukan 6 divisi) | `landing.tmpl` |
| Ace di bagian HIMASIF: "Lima divisi dan BPH, satu Space." | `data-say` di `base.tmpl` |
| Lede HIMASIF: "Space dikembangkan oleh kepengurusan HIMASIF 2025/2026, Astra. Viva Viva Fortis!" | `landing.tmpl`, teks owner apa adanya |
| Gugus logo: logo Space di tengah, BPH memakai logo HIMASIF (alt "Logo BPH HIMASIF"), tag Medhum dihapus, jarak sel lebih lega (345×380, HP 294×324), keterangan awal "Space" | `landing.tmpl` (posisi dalam persen dari ukuran desktop) |
| Yang baru: "Segera" bertuliskan "Hampir rilis", dan kartu baru "Nanti · Dalam rencana" di depannya | `siteChanges` di `site.go` |
| Docs: klik di daftar samping menampilkan kerangka (shimmer) dan meredupkan daftar isi, dengan `aria-live` "Memuat …" / "… dimuat." dan `aria-busy` | Di kanvas tiruan 700 ms; di situs halaman diambil sungguhan (`fetch`), ditukar di tempat, `pushState`, tombol Kembali jalan |
| Footer F1 | `base.tmpl` |

**Catatan BPH:** instruksi tugas menyebut BPH tetap placeholder sampai owner mengirim logonya, tetapi versi owner di kanvas memakai logo HIMASIF untuk BPH, sama seperti aplikasi (`division_logo_test.go`). Yang diikuti versi owner. Bila owner mengirim logo BPH, ganti `img/logo-himasif.webp` pada sel `bph` di `landing.tmpl`.

## Keputusan port

- **Gelap saja**, seperti kanvas. Tombol tema dan varian terang #136 dihapus.
- **Tanpa tangkapan layar**: aplikasi (board, Untukku, notulen, bot WhatsApp, dialog Hubungkan AI, pulau Ace) digambar dengan HTML dan CSS dari pembangun kanvas, dengan data contoh. Desktop memakai jendela aplikasi, HP memakai bingkai HP (`only-d`/`only-m`, batas 760 px). Webp lama di `situs/img/` dihapus.
- **Logo asli** dari `internal/appui/assets/*.png`, diperkecil ke 232 px webp (`situs/img/logo-*.webp`, 8–12 KB). HIMASIF, Humas, Kaderisasi, Litbang, Mediatek, PSDM.
- **Ringan**: landing sekitar 83 KB HTML, CSS 58 KB, JS 22 KB sebelum gzip. Sarang F1 dan kerangka docs dibuat skrip, bukan markup. Tanpa font atau skrip pihak ketiga.
- **Gerak dikurangi**: `.rm` di `<html>` (dan `prefers-reduced-motion` di CSS) mematikan reveal, kemiringan hero, putaran sel besar, shimmer, kedip Ace, dan smooth scroll; penghitung langsung di angka akhir; dialog AI langsung di langkah 3.
- **Tanpa JS**: semua isi terlihat (reveal hanya bila `html.js`), tautan bagian berupa `/#bagian`, tautan docs tautan biasa.
- **CSP** bertambah `connect-src 'self'` untuk `fetch` docs.
- **Instagram @himasif** tampil sebagai teks tanpa tautan: alamatnya tidak bisa dipastikan dari repo mana pun (front-end-himasif mengambilnya dari pengaturan).
- Artikel `/docs/ai` (`50-ai.html`) disusun ulang mengikuti desain 9: kartu contoh perintah, dialog Hubungkan AI yang diputar, akordeon per AI, callout, dan alamat server MCP. Isinya sama dengan sebelumnya.
- Ctrl K: item untuk halaman yang dibuka ("Di halaman ini") lalu semua artikel; judul yang cocok tampil lebih dulu. Datanya JSON di `data-items` (`siteSearch` di `site.go`).

## Berkas

- `internal/server/site.go`: `siteDoc.File`, `siteView.Latest`/`Search`, `siteSearch`, `roleName`, `siteChanges` (Nanti, Segera), CSP.
- `internal/server/site/base.tmpl` (head, nav pil + Ace + lembar HP, footer F1, Ctrl K), `landing.tmpl`, `docs.tmpl`, `sprite.tmpl`.
- `internal/server/site/situs/space.css`, `space.js`, `img/logo-*.webp`.

Templat ini dihasilkan sekali dari pembangun kanvas lalu menjadi sumbernya; ubah langsung di sini.

## Uji

- `site_test.go`: isi suntingan owner, enam logo (200, `image/webp`, ≤ 16 KB), ukuran landing ≤ 96 KB, CSP `connect-src`, data Ctrl K `/docs/ai`, bagian yang ditukar skrip, ditambah uji #136 (tautan dan jangkar, `/app`, `?akun=`, robots, sitemap, dan dengan DB: sesi web → aplikasi di `/`).
- Playwright Chromium bawaan di 1440×900 dan 390×844 terhadap `TestSiteDemo` (38 cek, 0 galat konsol): judul, sapaan Ace, tanpa gulir menyamping, semua reveal tiba, sel F1 menyala, 6 logo termuat, menu peran → tab BPH, menu HP → Tentang HIMASIF, Ctrl K → `/docs/medhum`, daftar isi mengikuti bacaan, kerangka saat memuat lalu artikel ditukar tanpa memuat ulang, Kembali, Ace di docs membuka Ctrl K, 404; gerak dikurangi; `/#/tugas/…` tanpa sesi → `/app#/…`; masuk lewat `/masuk` → `/` adalah aplikasi; `/app` aplikasi.
- Tangkapan: `docs/screenshots/138-landing-d/`.
