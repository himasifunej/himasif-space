# Integrasi AI (MCP dan REST)

Keputusan dan rancangan: [ADR 0004](../adr/0004-ai-pihak-ketiga.md). Dokumentasi publik ada di `<instans>/developers`, `/developers/openapi.json` dan `/llms.txt`.

## Yang dilayani server

| Alamat | Isi |
|---|---|
| `POST /mcp` | Server MCP (JSON-RPC, tanpa sesi). `GET`/`DELETE` → 405 |
| `/api/ai/v1/*` | REST untuk AI |
| `/api/me/ai-connections` | Token milik anggota (dipakai Pengaturan → Integrasi, dengan sesi aplikasi). `PATCH …/{id}` `{confirmInSpace}`: saklar "Selalu minta persetujuanku di Space" (#125) |
| `/api/me/ai-actions`, `/api/me/ai-connections/{id}/actions`, `POST /api/me/ai-actions/{id}/undo` | Riwayat aksi AI (Untukku 6 jam; Riwayat per koneksi) dan Batalkan, hanya sesi aplikasi (#125) |
| `/developers`, `/developers/openapi.json`, `/llms.txt` | Dokumentasi publik; origin diambil dari `SPACE_PUBLIC_URL` |
| `/.well-known/oauth-protected-resource[/mcp]`, `/.well-known/oauth-authorization-server` | Metadata OAuth (RFC 9728, RFC 8414), publik |
| `/oauth/authorize` | Halaman Izinkan (html/template, tanpa wasm); masuk lewat form atau sesi aplikasi web |
| `GET /api/me/ai-scopes` | Izin AI dan kecocokannya dengan peran anggota di periode aktif (#119): dipakai halaman Izinkan dan dialog Hubungkan AI (jalur API key) untuk mencentang default dan menonaktifkan izin yang tidak berlaku (`tasks:write`, `ping:send` dan `tasks:review` mengikuti hak Space yang sama dengan app, yaitu "Kelola tugas", "Kirim ping" dan "Tinjau hasil" dari peran bawaan (kadiv, 45, pendamping) maupun peran kustom seperti Bendahara; `tasks:review` juga untuk anggota Space bersama karena ACC Medhum oleh PJ Humas; `reflections:read` Kaderisasi/BPH/kadiv; `monitor:read` BPH pemantau). Hak tetap diperiksa server di setiap panggilan. |
| `/oauth/token`, `/oauth/register`, `/oauth/revoke` | Token (kode dan refresh), DCR, pencabutan |
| `POST /oauth/session` | Halaman server menukar sesi aplikasi web (Bearer, Origin Space) dengan cookie halaman 15 menit |
| `/.well-known/*` lain, `/oauth/*` lain, `/developers/*` lain, `/mcp/*` | 404 JSON; tidak pernah web app |

Jika proxy di depan Space (Cloudflare, nginx) punya aturan sendiri untuk `/.well-known/`, pastikan path itu tetap diteruskan ke Space. Server AI memanggil `/oauth/token`, `/oauth/register` dan `/.well-known/*` dari servernya sendiri (sering dengan User-Agent bawaan Python), jadi aturan *Skip* Browser Integrity Check untuk `/mcp` perlu mencakup path itu juga (lihat di bawah). `/oauth/authorize` dibuka di browser anggota dan tidak perlu dilewatkan.

## Dialog Hubungkan AI (#123)

Di aplikasi: **Pengaturan › Integrasi › Hubungkan AI** (dulu "Buat token"). Langkah 1 memilih AI (Muse, Claude, ChatGPT, Gemini, Lainnya), lalu satu dari dua jalur:

- **Izinkan (OAuth), bawaan untuk Muse, Claude, ChatGPT, Gemini:** tanpa key. Muse mendapat prompt OAuth (note `d9b96e2067b6` §10b tanpa langkah uji, tanpa User-Agent/1010); Claude, ChatGPT dan Gemini mendapat alamat `/mcp` dan langkah connector. Sejak langkah kirim, dialog memuat ulang daftar koneksi (5 detik, lalu 15 detik setelah 2 menit, berhenti setelah 15 menit) dan menganggap koneksi yang belum ada saat dialog dibuka sebagai hasil Izinkan, lalu menampilkan "Terhubung". Tidak ada endpoint baru.
- **API key, untuk Lainnya atau tautan "AI-ku tidak mendukung Izinkan":** pilih izin → salin prompt dulu (AI diberi tahu key ditempel di halaman connect-nya, bukan di chat) → "Sudah kukirim" baru membuat key (`POST /api/me/ai-connections`) → salin key (hanya tampil sekali) → menunggu permintaan pertama. Lainnya punya tautan balik "AI-ku mendukung Izinkan (OAuth)".

## Promosi Hubungkan AI (#135)

Anggota menemukan Hubungkan AI tanpa membuka Pengaturan. Ini opsi A kanvas `09c257a9009a`, ditambah sapaan Ace dari opsi B dan pencarian Ctrl K dari opsi C:

- Sidebar: entri **Hubungkan AI** dengan logo keempat AI, di atas Panduan. Setelah ada AI terhubung, entri menjadi **AI terhubung · N** dan membuka daftar dengan Hubungkan AI lain, Kelola (Pengaturan → Integrasi), dan Pelajari. Di HP entri ini berupa baris di atas Menu. Akun admin bersama tidak melihatnya.
- Jumlah N dibaca dari `GET /api/me/ai-connections`: sekali saat masuk, lalu lagi saat halaman lain dibuka bila daftar sudah lebih dari 2 menit, dan tiap 10 menit bila satu halaman terus terbuka. Event realtime `ai` (#133) memperbaruinya lebih cepat bila server mengirimnya.
- Dialog yang dibuka dari sidebar, Menu, Ace, atau Ctrl K mulai dengan langkah **Minta AI-mu bekerja di Space**: contoh per peran, empat jaminan, dan catatan bahwa brief peran dikirim otomatis. Tombol di Pengaturan → Integrasi tetap langsung ke pilih AI.
- Ace menyapa sekali per akun per perangkat (disimpan di preferensi perangkat `aiGreeted`), 20 detik setelah Space dibuka, hanya bila belum ada AI terhubung dan onboarding atau tur tidak berjalan. Tanpa pulau (web, pulau mati) sapaannya berupa toast dengan tombol Lihat.
- **Pelajari** membuka `/docs/ai` di server anggota itu (`aiDocsPage` di `internal/appui/ai_promo.go`). Bila konstanta itu dikosongkan, Pelajari membuka artikel Panduan `hubungkan-ai`.

## Persetujuan di chat, Riwayat, Batalkan (#125)

Aksi AI yang mengenai orang lain berjalan lewat `siapkan_*` → ringkasan dan `draft_id` → AI bertanya "Lanjut?" di chat → `jalankan_draf`. Tiap efeknya menjadi baris `ai_actions` (migrasi 0051) dan tampil di Untukku 6 jam, lalu di Pengaturan › Integrasi › koneksi › Riwayat. Audit: aksi pemilik akun dengan `via`, `confirmedDraft`, `confirmedIn` (`chat`/`space`); pembatalan `ai.action_undo`.

Bila anggota melapor AI-nya menjalankan sesuatu yang tidak ia minta:
1. Minta ia membuka Riwayat koneksi itu dan menekan **Batalkan** pada barisnya (tugas → Dibatalkan, ACC/revisi → menunggu tinjauan, setoran → ditarik). Ping yang sudah terkirim tidak bisa ditarik; beri tahu penerimanya.
2. Bila Batalkan ditolak karena tugas sudah diubah orang, perbaiki tugasnya secara manual di board.
3. Sarankan ia menyalakan **Selalu minta persetujuanku di Space** untuk koneksi itu, atau memutusnya.
4. Cek log audit (`via: <AI>`) untuk melihat apa saja yang dijalankan koneksi itu.

## OAuth

- Tabel (migrasi `0050_oauth.sql`): `oauth_clients` (DCR dan cache Client ID Metadata Document), `oauth_codes` (hash, 5 menit, sekali pakai), `oauth_tokens` (hash access 1 jam dan refresh 60 hari). Koneksi OAuth adalah baris `ai_connections` dengan `kind = 'oauth'`, `client_id` dan `resource`.
- Kode dan token kedaluwarsa dihapus setiap kali token diterbitkan (tanpa worker baru).
- Cookie halaman (`__Host-space_page` di https) ditandatangani kunci acak per proses: restart server hanya membuat anggota masuk lagi di halaman Izinkan.
- `revoked_reason` koneksi OAuth: `member` (Putuskan), `credentials` (kata sandi), `replaced` (AI yang sama diizinkan lagi), `refresh_reuse` / `code_reuse` (token atau kode dipakai dua kali: kemungkinan bocor), `client` (AI mencabut sendiri lewat `/oauth/revoke`).
- Log: `oauth.register`, `oauth.allowed`, `oauth.denied`, `oauth.refused` (dengan `error` dan alasan, tanpa token), `oauth.cimd_failed`.
- Klien terdaftar: `select client_id, kind, client_name, redirect_uris, created_at from oauth_clients order by created_at desc;`
- Client ID Metadata Document (CIMD): dokumen diambil dari alamat publik saja (dicek pada alamat yang benar-benar didial), tanpa mengikuti redirect, 5 detik, maksimal 64 KB, disimpan sehari. Space hanya punya klien publik (`token_endpoint_auth_methods_supported: ["none"]`), jadi dokumen yang memilih metode lain tetap diterima **asal** `none` ada di `token_endpoint_auth_methods_supported`-nya. Dokumen ChatGPT (`https://chatgpt.com/oauth/client.json`) memilih `private_key_jwt` dan mendukung `none`; sebelum #128 dokumen itu ditolak dan anggota melihat "AI ini belum dikenal Space". Bila klien tetap mengirim `client_assertion` tanpa `client_id`, `client_id` dibaca dari `sub` assertion (tanpa cek tanda tangan; kode tetap terikat ke klien dan PKCE). Halaman galat kini menyebut alasan dokumen ditolak; log `oauth.cimd_failed` dan `oauth.cimd_fetch` memberi rinciannya.
- Izinkan dan Tolak (#128): form halaman Izinkan hanya dikirim ke Space sendiri (`form-action 'self'`), lalu Space menjawab dengan halaman "Mengirimmu kembali ke …" yang berpindah sendiri ke redirect URI dan punya tombol "Lanjut ke …". Dulu Space menjawab 303 langsung ke redirect URI, dan Chrome menerapkan `form-action` ke setiap redirect sesudah form dikirim: `agent.meta.ai` meneruskan ke `muse.ai`, yang tidak ada di CSP, sehingga Chrome memblokirnya diam-diam (tab hanya berputar). Halaman juga menampilkan pesan bila tidak ada izin yang dicentang, saat luring, bila browser memblokir, atau bila Space belum menjawab 15 detik. Email "Masuk sebagai" dibungkus `<!--email_off-->` agar tidak diubah Email Address Obfuscation Cloudflare.
- Tampilan (#129): `/masuk` dan semua halaman `/oauth/authorize` (masuk, Izinkan, galat, "Mengirimmu kembali") memakai `internal/server/space_page.tmpl` bersama: logo Space, ubin sarang aplikasi sebagai CSS mask, pulau Ace, palet `design.go`, IBM Plex dari `GET /halaman/font/{file}` (WOFF2 yang sama dengan web app, `internal/appui/assets/fonts`; CSP kedua halaman kini `font-src 'self'`, dan `/masuk` mendapat `script-src` ber-nonce). Izin dikelompokkan Membaca / Menyiapkan / Menulis (`oauthGroups` di `ai_oauth_page.go`; scope baru tanpa kelompok masuk Membaca bila berakhiran `:read`, selain itu Menulis). "Lihat semua izin" adalah `<details>` biasa, jadi tanpa JavaScript daftar tetap terbuka di tempat dan setiap sakelar tetap checkbox `name="grant"`; dengan JavaScript, di layar ≤ 560 px ia menjadi lembar dari bawah.
- Gemini dan ikon Space (#134): Gemini (gemini.google.com → Konektor → Kustom) mendaftar lewat DCR dengan `client_name` "Google" dan redirect di `oauth-redirect.googleusercontent.com`. `oauthKnownAI` (`ai_oauth.go`) mengenalinya dari host redirect itu atau `client_uri` di gemini.google.com, kecuali namanya sudah memuat "Gemini", lalu `oauthClientName` menyebutnya "Gemini": halaman Izinkan, nama dan agen koneksi (`gemini`), dan `via` audit. Migrasi 0053 mengganti nama koneksi Gemini yang dibuat sebelumnya; entri audit lama tetap "lewat Google". Logo Gemini adalah SVG resmi bintang 2025 (Wikimedia Commons `Google_Gemini_icon_2025.svg`) di `ai_logos/gemini.svg`; aplikasi memakai `assets/ai/gemini.png`, render file yang sama, karena renderer SVG MyGo tidak menggambar filter blur-nya. Ikon yang diiklankan server semuanya kubus Space (`space_icons/`): `GET /favicon.ico` (sebelumnya jatuh ke `index.html`, sehingga Gemini memakai favicon himasif.id), `/apple-touch-icon.png`, `/halaman/ikon/{file}`, `serverInfo.icons` + `websiteUrl` di `initialize` MCP, dan `logo_uri` (tidak baku) di metadata OAuth. Nama tetap "Himasif Space". Sumber ikon dialog "Simpan aplikasi kustom" Gemini tidak terdokumentasi (belum diverifikasi); semua sumber yang mungkin kini kubus Space.
- Baris "Menyiapkan" halaman Izinkan mengikuti "Selalu minta persetujuanku di Space" (#125, #134): setelan itu per koneksi, jadi halaman membacanya dari koneksi aktif AI yang sama (client_id sama, atau agen yang sama karena Gemini mendaftar ulang tiap kali, `AIConfirmInSpaceFor`). Mati: "Baru dijalankan setelah kamu setujui di chat, dan bisa kamu batalkan di Space."; hidup: "Baru terkirim setelah kamu setujui di Space.". Koneksi baru dari Izinkan mewarisi setelan itu dengan aturan yang sama.

## Darurat: token bocor

Anggota memutus sendiri di Pengaturan → Integrasi, atau mengganti kata sandi (semua koneksi AI ikut berhenti). Bila anggota tidak bisa, maintainer menjalankan di DB instans itu:

```sql
update ai_connections set revoked_at = now(), revoked_reason = 'maintainer'
where user_id = '<id akun>' and revoked_at is null;
```

Token yang berlaku tidak bisa dibaca dari DB karena hanya hash-nya yang disimpan.

## Koneksi AI gagal

1. Cari baris `msg=ai.refused` di log API. Isinya `reason` (token_revoked, token_unknown, scope_missing, …), `user_agent`, `origin` dan bentuk header token (`auth_header`, tanpa tokennya). Baris `msg=request path=/mcp` memberi statusnya.
2. Kasus 11 Des 2026: Muse menerima 403 **Cloudflare error 1010** (Browser Integrity Check menolak User-Agent bawaan Python); log Space tidak punya baris `/mcp` di menit itu. Muse lolos setelah memakai User-Agent lain, dengan token yang sama.
   Bila AI melaporkan 403 tetapi log **tidak** punya baris `/mcp` di menit itu, penolakan terjadi di Cloudflare, sebelum Space. Space dan spacedev memakai custom hostname di zona `tiyoouw.my.id`, yang memakai Browser Integrity Check dan Security Level medium. Cek di dasbor zona itu: Security → Events, filter host. Token `cloudflare-tiyo` di vault tidak punya izin analytics, jadi ini dibaca owner di dasbor.
3. Aturan Cloudflare (terpasang 12 Des 2026, disetujui owner): WAF custom rule di zona `tiyoouw.my.id` (bukan `himasif.id`: DNS itu di IDCloudHost, custom hostname Space ada di zona `tiyoouw.my.id`), ruleset `b335626ae2594fb981c2e4b1872243f3`, rule `b93fae1be6f94a559740880e446e9824`, aksi **Skip** hanya untuk *Browser Integrity Check* (`products: ["bic"]`), logging aktif. Ekspresi:
   `(http.host eq "spacedev.himasif.id" and (http.request.uri.path eq "/mcp" or starts_with(http.request.uri.path, "/api/ai/v1/") or starts_with(http.request.uri.path, "/oauth/") or starts_with(http.request.uri.path, "/.well-known/oauth-")))`.
   Security Level, DDoS dan managed rules tetap berlaku; `/mcp` dan `/api/ai/v1` selalu meminta Bearer. Sebelum dipasang, zona belum punya custom rule (hanya Normalization, Managed Response Firewall, DDoS L7, Managed Free Ruleset, dynamic redirect). Credential: `cloudflare-tiyo` di vault (izin Zone WAF: Edit).
   Uji dari luar setelah dipasang: `Python-urllib/3.12` → `/mcp` 401 JSON (sebelumnya 1010), `/api/ai/v1/reminders` 401, `/.well-known/oauth-protected-resource` 200, `/oauth/token` 400 JSON dari Space; `Python-urllib` → `/api/health` tetap 1010 (BIC berlaku di path lain); UA browser → `/api/health` 200.
   Sejak 13 Des 2026 (disetujui owner, persiapan rilis 1.1.0) rule yang sama juga mencakup prod: ekspresinya kini diawali `http.host in {"spacedev.himasif.id" "space.himasif.id"}`, path dan aksi tidak berubah (rule versi 2). Uji setelahnya: `Python-urllib/3.12` → `space.himasif.id/mcp`, `/oauth/token` dan `/.well-known/oauth-protected-resource` sampai ke Space (prod 1.0.7 menjawab 405/404 karena belum punya MCP; setelah 1.1.0 `/mcp` menjawab 401 JSON), sedangkan `/api/health` dan `/` tetap 1010. `python-requests` dan `python-httpx` memang tidak kena BIC. Membatalkan: hapus rule itu dari ruleset, atau kembalikan host ke `http.host eq "spacedev.himasif.id"`.
4. Di aplikasi, **Pengaturan › Integrasi › Terhubung** menunjukkan per koneksi kapan terakhir dipakai, atau "Ditolak …: izin kurang (…)" / "terlalu banyak permintaan" bila penolakan terakhir lebih baru dari pemakaian terakhir (kolom `last_refused_*` di `ai_connections`, migrasi 0045, ditulis paling sering semenit sekali per alasan). Penolakan sebelum token dikenali (401) tidak tercatat di koneksi; dialog Hubungkan AI menjelaskan 401 dan key yang belum ditempel bila dua menit belum ada permintaan (jalur API key), atau cara meminta tautan Izinkan lagi (jalur Izinkan).

## Memantau

- Perubahan oleh AI: `select occurred_at, action, after->>'via' from audit_events where source = 'ai' order by occurred_at desc limit 50;`
- Koneksi aktif per anggota: `select user_id, name, agent, last_used_at, last_refused_at, last_refused_reason, expires_at from ai_connections where revoked_at is null;`
- Batas laju disimpan di memori proses dan kembali kosong saat server dimulai ulang. Jawaban 429 berarti batas per koneksi (60 permintaan atau 30 perubahan per menit, 300 per hari) atau batas token salah per alamat.
- Kunci idempotensi (`ai_requests`) dibersihkan sendiri setelah 7 hari.
