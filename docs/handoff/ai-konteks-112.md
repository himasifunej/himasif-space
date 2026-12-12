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
- Isi awal Pengetahuan diperbarui di #132 dari catatan owner "Pengetahuan HIMASIF — draf update (12 Des)": himasif.id, dokumen Fasilkom (sejarah fakultas, SK ormawa 2024), dan jawaban owner. Fakta yang belum dipastikan owner dibuang, bukan ditandai.

## Isi awal dan pembaruannya (#132)

- `ensureKnowledge` menulis `knowledge_seed.md` sebagai versi 1 bila tabel masih kosong (instans baru, atau live saat migrasi `0046` pertama kali jalan).
- Bila versi **terbaru** masih berasal dari Space (`source = 'seed'`) dan isinya berbeda dari `knowledge_seed.md` yang tertanam, Space menulis isi baru sebagai versi berikutnya ("Isi awal diperbarui Space"), sekali: setelah itu versi terbaru sama dengan seed. Terjadi saat halaman pertama kali dibaca setelah deploy.
- Bila BPH, kadiv, pendamping, atau usulan AI yang diterima sudah menyimpan versi (`source` `app` atau `proposal`), halaman **tidak pernah** ditimpa. Teks seed baru bisa dilihat di repo dan ditempel manual bila mau.
- Versi lama tetap di riwayat, jadi pembaruan otomatis bisa dibatalkan dengan memulihkan versi sebelumnya.

## Nama jargon periode (#132)

- HIMASIF tidak memakai "kabinet": tiap periode punya **nama jargon** hasil voting rapat besar pertama, jadi kepengurusannya "HIMASIF <jargon> <periode>". Kolom `periods.jargon` (migrasi `0052`, kosong = belum diisi), `PUT /api/periods/{id}/jargon`, hanya anggota BPH periode itu yang belum ditutup (admin tidak).
- Selama kosong, Untukku menampilkan kartu "Nama jargon kepengurusan" untuk anggota BPH. "Nanti saja" menyimpan tanda onboarding `jargonLater` dengan waktu tekan terakhir; kartu muncul lagi setelah 5 hari. BPH juga bisa mengubahnya kapan saja di Pengaturan › Pengetahuan HIMASIF.
- Setelah diisi, `GET /api/knowledge` membawa `board` ("HIMASIF <jargon> <periode>" periode aktif), halaman Pengetahuan menampilkannya di atas isi, dan `himasif://pengetahuan` serta brief untuk AI menyebut "Kepengurusan yang berjalan".

## Untuk sesi lain

Daftarkan tool di berkas sendiri lewat `registerMCPTool` (lihat `internal/ai/PANDUAN.md`). Bagian tambahan di `himasif://aku` (proker, refleksi) didaftarkan ke `aiMeSections`.
