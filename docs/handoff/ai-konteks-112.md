# #112 — Konteks HIMASIF untuk AI, Pengetahuan, dan penangkap kebutuhan

Tanggal: 11–12 Desember 2026. Branch `feat/112-ai-konteks`. Migrasi **0046**. Menambah ADR 0004 tanpa mengubah keputusannya.

## Tujuan

Begitu AI agent (Muse, Claude, ChatGPT, …) tersambung lewat MCP, ia mengerti Space dan HIMASIF serta bersikap proaktif, tetapi tidak pernah menyimpan sesuatu yang dibaca orang lain tanpa persetujuan pengurusnya.

## Yang dibangun

| Bagian | Di mana |
|---|---|
| `instructions` (ringkas: HIMASIF, divisi, peran, aturan, kapan proaktif, wajib minta izin, batasan) | `aiInstructions`, `internal/server/ai_konteks.go`; dikirim di `initialize` dan di **`server/discover`** (MCP 2026-07-28 tidak punya `initialize`) |
| Resource `himasif://aku` dan `himasif://pengetahuan` (text/markdown), `resources/list`, `resources/read`, `resources/templates/list` | `ai_konteks.go` |
| Prompts: `kenali_aku`, `ringkasan_harian`, `setelah_rapat`, `menjelang_hari_h`, `refleksi`, `usul_pengetahuan` | `ai_konteks.go` |
| Tools `siapa_aku`, `baca_pengetahuan`, `usulkan_pengetahuan`, `catat_kebutuhan` | `ai_tools_konteks.go` |
| Registry tool bersama + panduan deskripsi | `internal/ai/` (`registry.go`, `describe.go`, `PANDUAN.md`), `internal/server/ai_registry.go` |
| Pengetahuan HIMASIF: versi, usulan, keputusan | `internal/server/knowledge.go`, isi awal `knowledge_seed.md` |
| Kebutuhan: catatan AI, log alat tidak dikenal/gagal, digest mingguan | `internal/server/ai_needs.go` |
| UI: Pengaturan › HIMASIF › **Pengetahuan HIMASIF** dan **Kebutuhan AI** | `internal/appui/knowledge_view.go` |

Semua hasil MCP kini membawa `resultType: "complete"`; daftar dan resource membawa `ttlMs` dan `cacheScope: "private"` (wajib di 2026-07-28, diabaikan klien lama).

## Aturan

- **Pengetahuan** dibaca semua yang masuk (termasuk admin). Disunting **BPH** (anggota divisi `bph`) dan **kadiv**, di periode yang belum ditutup. Admin tidak menyunting. Setiap simpanan menjadi versi baru (`knowledge_versions`); tidak ada yang dihapus. Simpan dari versi lama ditolak 409.
- **AI tidak menulis Pengetahuan.** `usulkan_pengetahuan` menyimpan usulan untuk satu bagian `## …`, lalu BPH atau kadiv menerima atau menolaknya. Saat diterima, usulan diterapkan ke halaman *saat itu* (mengganti bagian bernama sama, atau menambah bagian baru di akhir). Paling banyak 10 usulan menunggu per orang.
- **Persetujuan pengurus.** `usulkan_pengetahuan` dan `catat_kebutuhan` menolak tanpa `disetujui: true`, dan deskripsinya memuat kalimat yang harus diucapkan AI (siapa yang membaca). Ini tidak bisa dibuktikan server; yang bisa dicek hanya bahwa AI menyatakan sudah bertanya.
- **Kebutuhan** menyimpan ringkasan buatan AI (≤ 500 karakter), pola (≤ 80), AI dan pemilik (untuk menghitung orang). Halaman dan email hanya menampilkan pola, jumlah orang dan kali, serta contoh ringkasan, **tanpa nama**. Dibaca admin, BPH dan kadiv. Alat tidak dikenal dan alat yang menolak/gagal dicatat otomatis, sekali per 10 menit per koneksi dan pola.
- **Digest**: Senin mulai 07.00 WIB, email ke akun admin organisasi, sekali per minggu (`ai_need_digest_runs`). Minggu tanpa kebutuhan tidak mengirim apa-apa. Belum ada notifikasi di aplikasi.
- **Scope** `knowledge:read` dan `knowledge:propose` (`internal/api/ai_scopes_konteks.go`). Token baru dari Pengaturan › Integrasi selalu membawa keduanya. Token lama tetap mendapat instructions dan `himasif://aku`, tetapi tidak membaca Pengetahuan sampai dibuat ulang.
- `himasif://aku` mengikuti izin: tugas dan rapat butuh `tasks:read`, Pengingat butuh `reminders:read`. Yang tidak terbaca disebut, supaya AI tidak menebak.

## Batasan yang perlu diketahui owner

- **Space tidak bisa mengirim pesan duluan ke AI.** MCP di Space tanpa sesi dan tanpa stream. Proaktif hanya terjadi saat pengurus sedang mengobrol dengan AI-nya, atau bila AI-nya punya jadwal sendiri (misalnya ringkasan pagi Muse). Ini tertulis di instructions dan di Pengetahuan.
- Klien yang tidak membaca `instructions`, resources atau prompts tetap bisa memakai `siapa_aku` dan `baca_pengetahuan`.
- Isi awal Pengetahuan hanya dari repo (PRD, AGENTS, seed, jabatan) dan himasif.id (beranda, `/app/profil`, `/app/program`, dibaca 11 Des 2026). Bagian "Perlu diverifikasi owner" mendaftar yang belum pasti.

## Untuk sesi lain

Daftarkan tool di berkas sendiri lewat `registerMCPTool` (lihat `internal/ai/PANDUAN.md`). Bagian tambahan di `himasif://aku` (proker, refleksi) didaftarkan ke `aiMeSections`.
