# UI Notes berjenis opsi B (#116)

Branch `feat/116-notes-ui-b`. Owner memilih opsi B "Proker sebagai pusat" dari canvas `a1b40b292462`, ditambah tiga bagian opsi C: kabar Ace untuk pengingat notulen di HP, urutan "Punyamu dulu" di mode hari-H, dan tumpukan kartu usulan AI di HP. Tidak ada migrasi dan tidak ada perubahan server. Satu tambahan aditif di `internal/api`: `TrashedNote`, bentuk JSON Sampah yang sudah dikirim server 113.

| Bagian | Berkas | Catatan |
|---|---|---|
| Tab Proker, halaman proker, rantai notulen | `proker_view.go`, `proker_logic.go` | Langkah H+n dihitung pada 09.00 zona rapat, sama seperti `scheduleNotulen` di server. Catatan dianggap terisi bila versinya > 1. Nama kadiv diambil dari pembuat proker. |
| Proker dan notulen di form rapat | `meetings_proker.go` | Mengirim `ProkerID`/`NotetakerID` hanya bila dipilih. |
| Chip jenis, Sampah, Batalkan AI | `notes_b.go` | Kontrak jenis catatan 113 (0047) dipakai apa adanya. |
| Pengetahuan: panel samping dan tumpukan kartu | `knowledge_b.go` | Beda baris (LCS) terhadap bagian yang ada sekarang. |
| Kabar Ace notulen (HP) | `ace_notulen.go` | Kabar pengingat `ping` dengan `related_kind=meeting` dan judul "Notulen belum diisi", dari 72 jam terakhir, satu per rapat. |
| Mode hari-H | `harih_mode.go` | Layar penuh gelap, digambar di atas shell (`harihModeRoot`). Data, centang, dan antrean Luring (`harih.check`) memakai milik 114. "Salin list dari acara sebelumnya" menambahkan item list lama (belum dicentang) ke list yang terbuka. Avatar menunjukkan siapa saja yang sudah mencentang; server belum punya data siapa yang sedang membuka list. Istilah "PJ" mengikuti glosarium; canvas memakai "PIC". |
| Refleksi dan rekap | `refleksi_b.go` | Satu pertanyaan per langkah. Rekap dikelompokkan per divisi dari `GET /api/reflection-rounds/{id}/recap`. Tidak ada tombol "Ingatkan" karena belum ada endpoint pengingat manual; pengingat otomatis 114 tetap jalan. |

Uji: unit test headless untuk semua logika baru. Playwright (Chromium bawaan) dijalankan di 1440 dan 390 terhadap server uji pribadi dengan akun `[DUMMY]`; tangkapan layar ada di `docs/screenshots/116-notes-ui-b/`.
