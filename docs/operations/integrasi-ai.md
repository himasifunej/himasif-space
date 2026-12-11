# Integrasi AI (MCP dan REST)

Keputusan dan rancangan: [ADR 0004](../adr/0004-ai-pihak-ketiga.md). Dokumentasi publik ada di `<instans>/developers`, `/developers/openapi.json` dan `/llms.txt`.

## Yang dilayani server

| Alamat | Isi |
|---|---|
| `POST /mcp` | Server MCP (JSON-RPC, tanpa sesi). `GET`/`DELETE` → 405 |
| `/api/ai/v1/*` | REST untuk AI |
| `/api/me/ai-connections` | Token milik anggota (dipakai Pengaturan → Integrasi, dengan sesi aplikasi) |
| `/developers`, `/developers/openapi.json`, `/llms.txt` | Dokumentasi publik; origin diambil dari `SPACE_PUBLIC_URL` |
| `/.well-known/oauth-protected-resource[/mcp]`, `/.well-known/oauth-authorization-server` | Metadata OAuth (RFC 9728, RFC 8414), publik |
| `/oauth/authorize` | Halaman Izinkan (html/template, tanpa wasm); masuk lewat form atau sesi aplikasi web |
| `/oauth/token`, `/oauth/register`, `/oauth/revoke` | Token (kode dan refresh), DCR, pencabutan |
| `POST /oauth/session` | Halaman server menukar sesi aplikasi web (Bearer, Origin Space) dengan cookie halaman 15 menit |
| `/.well-known/*` lain, `/oauth/*` lain, `/developers/*` lain, `/mcp/*` | 404 JSON; tidak pernah web app |

Jika proxy di depan Space (Cloudflare, nginx) punya aturan sendiri untuk `/.well-known/`, pastikan path itu tetap diteruskan ke Space. Server AI memanggil `/oauth/token`, `/oauth/register` dan `/.well-known/*` dari servernya sendiri (sering dengan User-Agent bawaan Python), jadi aturan *Skip* Browser Integrity Check untuk `/mcp` perlu mencakup path itu juga (lihat di bawah). `/oauth/authorize` dibuka di browser anggota dan tidak perlu dilewatkan.

## OAuth

- Tabel (migrasi `0050_oauth.sql`): `oauth_clients` (DCR dan cache Client ID Metadata Document), `oauth_codes` (hash, 5 menit, sekali pakai), `oauth_tokens` (hash access 1 jam dan refresh 60 hari). Koneksi OAuth adalah baris `ai_connections` dengan `kind = 'oauth'`, `client_id` dan `resource`.
- Kode dan token kedaluwarsa dihapus setiap kali token diterbitkan (tanpa worker baru).
- Cookie halaman (`__Host-space_page` di https) ditandatangani kunci acak per proses: restart server hanya membuat anggota masuk lagi di halaman Izinkan.
- `revoked_reason` koneksi OAuth: `member` (Putuskan), `credentials` (kata sandi), `replaced` (AI yang sama diizinkan lagi), `refresh_reuse` / `code_reuse` (token atau kode dipakai dua kali: kemungkinan bocor), `client` (AI mencabut sendiri lewat `/oauth/revoke`).
- Log: `oauth.register`, `oauth.allowed`, `oauth.denied`, `oauth.refused` (dengan `error` dan alasan, tanpa token), `oauth.cimd_failed`.
- Klien terdaftar: `select client_id, kind, client_name, redirect_uris, created_at from oauth_clients order by created_at desc;`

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
3. Usulan aturan (butuh izin owner, belum dipasang): WAF custom rule di zona `tiyoouw.my.id` (bukan `himasif.id`: DNS itu di IDCloudHost, custom hostname Space ada di zona `tiyoouw.my.id`), aksi **Skip** hanya untuk *Browser Integrity Check*, ekspresi
   `(http.host in {"spacedev.himasif.id" "space.himasif.id"} and (http.request.uri.path eq "/mcp" or starts_with(http.request.uri.path, "/api/ai/v1/") or http.request.uri.path in {"/oauth/token" "/oauth/register" "/oauth/revoke"} or starts_with(http.request.uri.path, "/.well-known/oauth-")))`.
   Security Level, DDoS dan managed rules tetap berlaku; kedua path itu selalu meminta Bearer. Untuk sementara cukup `"spacedev.himasif.id"`; `space.himasif.id` ditambah saat 1.1.0 rilis.
   Status 11 Des 2026: owner menyetujui ("gas pasang"), tetapi aturan **belum terpasang**. Token `cloudflare-tiyo` hanya bisa mendaftar ruleset zona; membaca atau mengubah entrypoint `http_request_firewall_custom` dijawab 403 "request is not authorized", sehingga butuh token dengan izin *Zone WAF: Edit* (atau dipasang owner di dasbor). Ruleset zona saat dicek: managed sanitize, response firewall, ddos_l7, managed free ruleset, dynamic redirect; belum ada custom rule. Uji dari luar saat itu: User-Agent `python-requests`, `python-httpx`, `aiohttp` dan kosong sudah sampai ke Space (401 JSON); hanya `Python-urllib/3.12` yang kena 1010, di `/mcp` dan juga `/api/health`. Sejak OAuth (#111) ekspresinya mencakup path yang dipanggil server AI: `/oauth/token`, `/oauth/register`, `/oauth/revoke` dan `/.well-known/oauth-*`; `/oauth/authorize` dibuka di browser anggota dan tidak perlu.
4. Di aplikasi, **Pengaturan › Integrasi › Terhubung** menunjukkan per koneksi kapan terakhir dipakai, atau "Ditolak …: izin kurang (…)" / "terlalu banyak permintaan" bila penolakan terakhir lebih baru dari pemakaian terakhir (kolom `last_refused_*` di `ai_connections`, migrasi 0045, ditulis paling sering semenit sekali per alasan). Penolakan sebelum token dikenali (401) tidak tercatat di koneksi; dialog Buat token menjelaskan 401, 403 dan 1010 bila dua menit belum ada permintaan.

## Memantau

- Perubahan oleh AI: `select occurred_at, action, after->>'via' from audit_events where source = 'ai' order by occurred_at desc limit 50;`
- Koneksi aktif per anggota: `select user_id, name, agent, last_used_at, last_refused_at, last_refused_reason, expires_at from ai_connections where revoked_at is null;`
- Batas laju disimpan di memori proses dan kembali kosong saat server dimulai ulang. Jawaban 429 berarti batas per koneksi (60 permintaan atau 30 perubahan per menit, 300 per hari) atau batas token salah per alamat.
- Kunci idempotensi (`ai_requests`) dibersihkan sendiri setelah 7 hari.
