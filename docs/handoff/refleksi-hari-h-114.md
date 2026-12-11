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

- **113 (catatan berjenis + proker):** konstanta `api.NoteKindRefleksi`/`api.NoteKindListHariH` ada di `internal/api/notes_proker.go` milik 113 (berkas sementara 114 dihapus agar tidak dideklarasikan dua kali). Kolom `note_id` di `reflections` dan `harih_lists` (FK `notes(id)`) siap diisi catatan `kind=refleksi` (visibility `private`) / `kind=list_hari_h`; belum diisi di branch ini. Label proker hari-H masih teks `harih_lists.proker`; setelah 113 masuk, integrator bisa menambah `proker_id` (migrasi baru) yang menunjuk `prokers`. Scope hari-H memakai nilai `notes:read`/`notes:write` (`api.ScopeHariHRead/Write`); satukan dengan konstanta scope 113 bila ada.
- **112:** registry tool (`internal/ai`, `registerMCPTool`) di-cherry-pick apa adanya (0a94071).

## Menunggu canvas UX Notes

UI saat ini minimum: halaman **Refleksi** (sidebar Pribadi, menu Lainnya di HP) dan **List hari-H** (sidebar Space, menu Lainnya). Yang menunggu canvas: tempat refleksi di Untukku/kartu Ace, editor pertanyaan untuk Kaderisasi, rekap per divisi yang lebih rapi, list hari-H di tab Space/proker, mengubah/menghapus item, memilih anggota sebagai milik/PIC.
