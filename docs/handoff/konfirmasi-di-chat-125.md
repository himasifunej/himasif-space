# Handoff #125: persetujuan aksi AI di chat, Riwayat dan Batalkan

Keputusan owner 12 Des 2026: CHT-01–CHT-08 di [decision register](../decision-register.md); teknis di [ADR 0004](../adr/0004-ai-pihak-ketiga.md#lanjutan-125-persetujuan-di-chat). Menggantikan konfirmasi wajib di Space dari #115.

## Yang berubah

- **Alur:** `siapkan_*` → `draft_id` + ringkasan → AI bertanya "Lanjut?" di chat → `jalankan_draf(draft_id)` (`internal/server/ai_actions.go`). `jalankan_draf` hanya muncul di `tools/list` bila koneksi punya salah satu scope draf. Ia memakai `aiSettleDraft` yang sama dengan Setuju di `/k/` (`ai_drafts.go`), jadi hak, ACC Medhum, periode tertutup, dan klaim-sekali tetap sama.
- **Riwayat:** `ai_actions` (migrasi 0051) diisi di `aiSettleDraft` per efek yang berhasil: tugas (versi tugas setelah dibuat), Ping (`delivery_events` id), tinjauan (versi + putusan), setoran (id bukti). Draf yang gagal semua tidak menulis baris.
- **Batalkan:** `POST /api/me/ai-actions/{id}/undo`, hanya sesi aplikasi pemilik. Tugas → `moveTask` ke Dibatalkan (Space tidak punya hapus tugas); setoran → `withdrawTaskEvidence`; tinjauan → handler baru `unreviewHandler` (bukti kembali `pending`, tugas ke Perlu tinjauan, mutasi `task.evidence.review_undo`); Ping → hanya penerima yang masih `queued` dengan `available_at` di masa depan. Penjaga: versi tugas harus sama dengan saat aksi AI, selain itu 409 dengan nama tugas dan AI-nya.
- **Saklar:** `ai_connections.confirm_in_space`; `PATCH /api/me/ai-connections/{id}`. Nyala → `jalankan_draf` 403 `confirm_in_space` + `tautanKonfirmasi` baru.
- **UI:** `internal/appui/ai_history.go` (kartu Untukku, dialog Riwayat dengan saklar), tombol Riwayat di baris koneksi, "Hubungkan AI" di sidebar dan Ctrl K. Tombol utama dialog punya label aksesibilitas "Hubungkan AI baru" agar berbeda dari judul halaman.
- **Batas:** 30 baris impor, 30 penerima Ping (`aiMaxPingRecipients`), 24 jam, 20 draf menunggu. Baris impor tanpa hasil ditandai saat siapkan (dulu baru gagal saat dijalankan).

## Tidak dibuat (dan kenapa)

- **"Tenggat dikembalikan":** tidak ada alat AI yang mengubah tenggat tugas, jadi belum ada aksi yang perlu dibatalkan. Bila nanti ada `siapkan_ubah_tenggat`, tambahkan `kind` baru dan simpan tenggat lama di `undo`.
- **Batalkan Ping:** notifikasi yang sudah sampai tidak bisa ditarik; baris menyebut "Terkirim · tidak bisa dibatalkan".

## Uji

- `internal/server/ai_chat_test.go`: siapkan → jalankan, draf orang lain/koneksi lain 404, jalankan dua kali, kedaluwarsa, hak dicek ulang, batas Ping, Batalkan per jenis dan penolakannya setelah diubah orang, 6 jam (jam palsu), saklar.
- `internal/appui/ai_history_test.go`: kartu Untukku (6 jam, Batalkan), Riwayat + saklar di 1440 dan 390.
- Sesi MCP nyata di server uji lokal: initialize → siapkan_tugas_banyak → jalankan_draf (lagi: ditolak) → siapkan_ping → jalankan_draf → `GET /api/me/ai-actions` (token AI: 401).
- Tangkapan layar Chromium bawaan Playwright: [screenshots/125-konfirmasi-di-chat](../screenshots/125-konfirmasi-di-chat).
