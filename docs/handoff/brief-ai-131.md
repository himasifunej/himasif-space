# Brief untuk AI (#131)

Muse tersambung ke spacedev lewat OAuth tetapi tidak proaktif, dan masih bilang draf perlu "Setuju di Space (tautan 24 jam)". Muse sendiri meminta `instructions` saat initialize dan resource brief. Keputusan owner 12 Des 2026: **brief adalah bagian wajib integrasi**, tanpa halaman pengaturan dan tanpa bagian yang disunting organisasi; selalu dikirim, dibuat dari peran pengguna dan fitur Space yang ada, ikut berubah sendiri.

## Yang diterima AI

- `instructions` (initialize sampai 2025-11-25, `server/discover` 2026-07-28) = teks umum (`aiInstructions`) + ringkasan brief pengurus itu: peran, cek proaktif, ritme, cara persetujuan, versi brief. Dibuat per permintaan (`aiInstructionsFor`); bila brief gagal dibuat, teks umum + petunjuk membaca `himasif://brief`.
- Resource `himasif://brief` (pertama di `resources/list`, untuk setiap koneksi tanpa scope), alat `baca_brief` (tanpa scope, untuk klien yang tidak membaca resource), REST `GET /api/ai/v1/brief`, dan prompt `kenali_aku` yang menyematkannya.
- Versi: `b-` + 8 heksa SHA-256 dari teks brief. Berubah bila peran, izin, alat, atau saklar persetujuan berubah.

## Dari mana isinya (`internal/server/ai_brief.go`)

- Peran: `aiMemberRoles` (sama dengan `himasif://aku`) dan `aiScopeFit` (hak yang sama dengan app: Kelola tugas, Tinjau hasil, Kirim ping, pemantau BPH, pembaca refleksi).
- Peta fitur: `mcpTools(c)`, dikelompokkan oleh `aiBriefGroups`; alat yang tidak disebut kelompok mana pun masuk per scope atau "Lainnya", jadi alat baru muncul tanpa mengubah brief. Alat yang scope-nya tidak sesuai hak pengguna tidak ditampilkan. Scope yang sesuai peran tetapi belum diberikan disebut.
- Yang dipantau: `aiBriefChecks` per peran; yang alat/izinnya tidak ada disebut "Belum bisa dicek".
- Persetujuan: dari `ConfirmInSpace` koneksi.

## Fakta basi yang diperbaiki

- Jawaban `siapkan_*` dalam mode chat dulu diakhiri "Cadangan … tautan konfirmasi di Space (24 jam)". Itu yang membuat AI menyuruh pengguna Setuju di Space. Teksnya kini hanya `draft_id` + jalankan_draf; `tautanKonfirmasi` tetap ada di data (kompatibel) dan brief menyebutnya cadangan saja.
- Saklar "Selalu minta persetujuanku di Space" menyala: `jalankan_draf` tidak lagi ada di `tools/list` dan deskripsi `siapkan_*` mengatakannya. `jalankan_draf` tetap menolak dengan tautan baru bila dipanggil dari daftar alat yang tersimpan.
- Yang benar-benar dikembalikan server per alat: `siapkan_tugas`, `siapkan_tugas_banyak`, `siapkan_ping`, `siapkan_tinjauan`, `siapkan_setor_bukti` semuanya lewat `aiNewDraft`: `konfirmasi: "chat"` + `draft_id` (dan `tautanKonfirmasi` cadangan), atau `konfirmasi: "space"` + `tautanKonfirmasi` bila saklar menyala. `siapkan_setor_bukti` dengan `foto: true` juga memberi `tautanUnggah` (30 menit).

## Belum

- Muse dan ChatGPT perlu menyambung ulang (atau memanggil initialize lagi) untuk menerima instructions baru setelah deploy ke spacedev. Belum dicek: apakah ChatGPT meneruskan `instructions` MCP ke model; karena itu ada `baca_brief`.
- Kanvas `c408f81312eb` (opsi halaman pengaturan) dibuat sebelum keputusan owner; tidak dipakai.
