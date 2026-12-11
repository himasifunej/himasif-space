# Integrasi AI (MCP dan REST)

Keputusan dan rancangan: [ADR 0004](../adr/0004-ai-pihak-ketiga.md). Dokumentasi publik ada di `<instans>/developers`, `/developers/openapi.json` dan `/llms.txt`.

## Yang dilayani server

| Alamat | Isi |
|---|---|
| `POST /mcp` | Server MCP (JSON-RPC, tanpa sesi). `GET`/`DELETE` → 405 |
| `/api/ai/v1/*` | REST untuk AI |
| `/api/me/ai-connections` | Token milik anggota (dipakai Pengaturan → Integrasi, dengan sesi aplikasi) |
| `/developers`, `/developers/openapi.json`, `/llms.txt` | Dokumentasi publik; origin diambil dari `SPACE_PUBLIC_URL` |
| `/.well-known/*`, `/oauth/*`, `/developers/*` lain, `/mcp/*` | 404 JSON sampai OAuth (PR 2) dipasang; tidak pernah web app |

Jika proxy di depan Space (Cloudflare, nginx) punya aturan sendiri untuk `/.well-known/`, pastikan path itu tetap diteruskan ke Space.

## Darurat: token bocor

Anggota memutus sendiri di Pengaturan → Integrasi, atau mengganti kata sandi (semua koneksi AI ikut berhenti). Bila anggota tidak bisa, maintainer menjalankan di DB instans itu:

```sql
update ai_connections set revoked_at = now(), revoked_reason = 'maintainer'
where user_id = '<id akun>' and revoked_at is null;
```

Token yang berlaku tidak bisa dibaca dari DB karena hanya hash-nya yang disimpan.

## Memantau

- Perubahan oleh AI: `select occurred_at, action, after->>'via' from audit_events where source = 'ai' order by occurred_at desc limit 50;`
- Koneksi aktif per anggota: `select user_id, name, last_used_at, expires_at from ai_connections where revoked_at is null;`
- Batas laju disimpan di memori proses dan kembali kosong saat server dimulai ulang. Jawaban 429 berarti batas per koneksi (60 permintaan atau 30 perubahan per menit, 300 per hari) atau batas token salah per alamat.
- Kunci idempotensi (`ai_requests`) dibersihkan sendiri setelah 7 hari.
