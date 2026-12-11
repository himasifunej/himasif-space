# Refleksi periode dan list hari-H (#114)

Branch `feat/114-refleksi-hari-h`, migrasi `0048_refleksi_hari_h.sql`. Keputusan owner 11 Des 2026 (note "Space — Catatan proker & Refleksi periode", tab b; keputusan owner menggantikan usulan anonim/visibilitas di note itu).

## Refleksi periode

| Hal | Bentuk |
|---|---|
| Putaran | `reflection_rounds`: satu `awal` dan satu `akhir` per periode, `opens_at`/`closes_at`, pertanyaan tetap (1–10) disalin dari pengaturan saat dibuka |
| Siapa membuka/mengubah putaran | Anggota Divisi Kaderisasi atau BPH (periode itu) |
| Pertanyaan bawaan | `reflection_settings.questions_awal/akhir`, diatur Kaderisasi/BPH (`PUT /api/reflection-settings`); kosong = `api.DefaultReflectionQuestions` |
| Divisi Kaderisasi | Slug `kader` (seed) atau `kaderisasi`; bila beda, admin mengatur `kaderisasiDivisionId` di `PUT /api/reflection-settings` |
| Isi | `reflections`, satu per anggota per putaran, **tidak anonim**; diubah pengisinya selama putaran terbuka; `via` = nama AI bila lewat MCP |
| Siapa membaca | Divisi Kaderisasi dan BPH: semua. Kadiv: anggota divisinya (asumsi: "kadiv-nya" = kadiv divisi pengisi). Admin dan `org.monitor`: tidak |
| Rekap | `GET /api/reflection-rounds/{id}/recap`: sudah/belum per orang, yang belum di atas |
| Pengingat | Scheduler: saat dibuka (semua anggota periode yang belum mengisi) dan 24 jam sebelum tenggat (yang belum). Kanal perangkat saja; `delivery_events.source_kind='reflection'`, kunci `reflection:<id>:<versi>:<tahap>`. Pengingat hilang begitu anggota mengisi (`deliveryVisible`) |
| Audit | `reflection.submit/update` mencatat jumlah jawaban, **bukan isinya** |

Kalimat pemberitahuan (`api.ReflectionNotice`) tampil di form dan di setiap jawaban `isi_refleksi`. Sesi 112 menulis panduan proaktif AI dengan kalimat yang sama.

## List hari-H

| Hal | Bentuk |
|---|---|
| Data | `harih_lists` (divisi, periode, judul, proker, tanggal, rapat opsional, `copied_from`) dan `harih_items` (bagian `persiapan`/`pulang`, teks, jumlah, milik siapa (anggota atau nama), PIC/pembawa, siapa dan kapan dicentang) |
| Akses | Hanya anggota divisi itu di periode itu. Bukan admin, bukan BPH/pemantau, bukan divisi lain (404) |
| Centang bersama | `POST /api/harih-items/{id}/check` idempoten: dua HP mencentang bersamaan sama-sama 200, pencentang pertama yang tercatat. Realtime lewat trigger `space_changes` |
| Offline | Jenis antrean `harih.check` (`Action` `check`/`uncheck`) di `/api/sync`, dengan tanda terima offline yang ada. UI web/desktop mengantre saat Luring |
| Salin | `copyFrom` menyalin item (belum dicentang); orang dari periode lain disalin sebagai nama |

## Kontrak dengan sesi lain

- **113 (catatan berjenis + proker):** sudah disatukan setelah rebase ke dev 4f92764. Konstanta `api.NoteKindRefleksi`/`api.NoteKindListHariH` dari `internal/api/notes_proker.go` (berkas sementara 114 dihapus). Setiap list hari-H membuat catatan `kind=list_hari_h` (visibility `division`, `proker_id` diisi bila nama proker cocok dengan proker periode) di Space divisi, `harih_lists.note_id` menunjuknya. Setiap refleksi menjadi catatan `kind=refleksi` (visibility `private`, hanya penulis) di Space divisi pertama penulis, ditulis ulang saat jawaban diubah; `reflections.note_id` menunjuknya. Tabel 114 tetap sumber data dan aturan baca (Kaderisasi, kadiv, BPH membaca lewat halaman/alat Refleksi, bukan lewat catatan privat). Hari-H memakai scope `notes:read`/`notes:write` milik 113 (`api.ScopeNotesRead/Write`); label scope refleksi lewat `api.AIScopeLabel`. Kode: `internal/server/kind_notes_114.go`.
- **112:** registry tool (`internal/ai`, `registerMCPTool`) di-cherry-pick apa adanya (0a94071).

## Menunggu canvas UX Notes

UI saat ini minimum: halaman **Refleksi** (sidebar Pribadi, menu Lainnya di HP) dan **List hari-H** (sidebar Space, menu Lainnya). Yang menunggu canvas: tempat refleksi di Untukku/kartu Ace, editor pertanyaan untuk Kaderisasi, rekap per divisi yang lebih rapi, list hari-H di tab Space/proker, mengubah/menghapus item, memilih anggota sebagai milik/PIC.

## Uji e2e (Playwright, Chromium bawaan, 11 Des 2026)

Server uji `bin/space-server-test` di port 8794 dengan DB sekali pakai dan akun `[DUMMY]`: anggota Mediatek mengisi refleksi dari HP (390) dan jawabannya tersimpan; kadiv Kaderisasi (1440) melihat rekap 1 dari 4; anggota lain mencentang item list hari-H dari HP dan centangnya (siapa, kapan) terlihat di sesi anggota lain. Catatan berjenis `refleksi` (private) dan `list_hari_h` (division) terbentuk. Tangkapan layar: `docs/screenshots/114-refleksi-hari-h/`.
