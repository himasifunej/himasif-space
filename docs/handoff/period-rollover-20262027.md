# Uji pergantian periode 2025/2026 → 2026/2027 (hari H ~6 Des 2026)

Diuji 9 Nov 2026 **hanya di Postgres 16 lokal** (Windows, `E:\himasif-cache\pg`), bukan pilot/production.
Skenario otomatis: `internal/server/period_rollover_test.go` (`TestPeriodRollover20262027`, `TestPeriodsMarkMembership`).

## Yang terjadi (terbukti oleh test)
| Langkah | Hasil |
|---|---|
| Buat periode 2026/2027 (status persiapan) | Struktur divisi + Space (termasuk Medhum) dibuat. Anggota, role dan tugas **tidak** disalin (PER-02). Pengurus lama tidak melihat periode baru. |
| Aktifkan 2026/2027 | **Dua periode aktif sekaligus** sampai yang lama ditutup (PER-09). Periode lama tetap bisa ditulis selama tumpang tindih. `/api/periods` mengurutkan yang baru lebih dulu. |
| Undang pengurus baru | Akun lama diundang ke periode baru tetap memakai akun yang sama (ACC-01) dan bisa diangkat jadi kadiv. Nomor tugas di Space baru mulai dari #1. Jobdesk periode baru tidak memuat tugas periode lama. |
| Serah terima + tutup 2025/2026 | Checklist serah terima tersimpan. Setelah ditutup, 3 reminder tugas lama yang masih antre dibatalkan scheduler (PER-08). Penutupan **final**: aktifkan ulang ditolak 409. |
| Tugas tersisa | Tetap `todo` dengan PJ lama, hanya-baca, tidak muncul di board baru. Pengelola periode baru bisa **meneruskannya** dengan PJ baru (PER-06, lihat bagian di bawah); tanpa itu tidak ada yang berpindah sendiri. |
| Akses lama | Kadiv lama dan anggota yang keluar tetap membaca Space lama (hanya-baca, PER-03) dan tidak melihat periode baru. |
| Akses baru | Anggota baru tidak melihat arsip sampai kadiv baru memberi akses arsip; akses hanya untuk Space yang diberikan (PER-04). |
| Worker | Scheduler, SOP, konektor, antrean WA dan perintah WA masuk semuanya berhenti untuk periode tertutup (cek kode: `p.status<>'closed'`). |

## Bug yang ditemukan dan sudah diperbaiki di branch ini
**Pengurus lama mendarat di periode kosong.** `defaultPeriod` di aplikasi memilih periode aktif pertama untuk semua akun. Begitu admin mengaktifkan 2026/2027, pengurus 2025/2026 yang membuka atau memuat ulang aplikasi masuk ke periode tanpa Space (Beranda dan Jobdesk kosong). Ini terjadi selama tumpang tindih dan juga sesudah penutupan.

Perbaikannya:
- `GET /api/periods` menandai `member: true` pada periode tempat akun punya keanggotaan aktif.
- Aplikasi memilih periode miliknya dengan urutan aktif, lalu persiapan, lalu ditutup; kalau tidak ada, kembali ke perilaku lama.
- Perubahannya aditif: server lama tidak mengirim penanda itu dan aplikasi berperilaku seperti dulu. Tidak ada migrasi.

## Risiko / tidak terbawa ke periode baru (harus disiapkan ulang)
- **Bot WhatsApp per periode**: `wa_connections`, grup, perintah kustom, template dan `wa_identities` terikat ke periode. Sesi bot (nomor, kredensial Baileys) **tidak pernah** dibawa: di periode baru kadiv memindai QR lagi (namespace sesi baru), dan **setiap anggota menautkan nomornya lagi** (status WA di halaman Anggota akan kosong). Koneksi lama tetap `enabled` dan sesinya tetap memakai satu slot perangkat tertaut; matikan sebelum kadiv baru memindai, supaya satu grup tidak dilayani dua bot.
- Kebijakan SOP + evaluator, konektor Drive/Medhum, perintah kustom bot (dan medianya) tidak disalin.

## Dibawa otomatis ke periode penerus (1.0.4)
Sejak 1.0.4 server menyalin **pengaturan divisi** dari periode lama ke periode penerus (`store.CarryOverPeriod`). Pemicunya:
- admin menyimpan **Serah terima** periode lama dengan *periode penerus* terisi (langsung disalin, jadi kadiv baru sudah melihatnya selagi periode baru masih disiapkan);
- periode penerus itu **diaktifkan** (disalin lagi; tidak ada yang ganda);
- atau admin memanggil `POST /api/periods/{periodeBaru}/carry-over` dengan `{"fromPeriodId": "<periodeLama>"}`.

Yang disalin, per divisi yang ada di kedua periode:
- **Bot WhatsApp**: nama, bahasa, sapaan dan template pesan, sebagai koneksi baru yang **mati dan terputus** (tanpa nomor, sesi, atau kredensial). Kadiv baru memindai QR di *Siapkan divisi*.
- **Pemetaan grup** tiap Space (dicocokkan lewat kode Space). Nomor bot baru tetap harus dimasukkan ke grupnya; *Kirim pesan uji* membuktikan bot sampai ke grup. Status pesan uji tidak dibawa.
- **Role kustom** (termasuk jabatan BPH seperti Ketua Umum/Sekretaris/Bendahara) dengan izinnya, **tanpa** pemegangnya.
- **Template catatan** tiap Space dan **jadwal pengingat** divisi.

Idempoten: yang sudah ada di periode baru (koneksi bot divisi, grup sebuah Space, role atau template bernama sama, jadwal pengingat) dibiarkan. Orang, tugas, tautan WA anggota, perintah kustom dan medianya tidak disalin. Dicatat di log audit sebagai `period.carry_over`. Tes: `TestPeriodCarryOver`.
- Urutan tab Space per akun (0025) dikunci per `spaceId`, jadi kembali ke bawaan di Space baru.
- Penutupan tidak memeriksa apakah serah terima sudah diisi, dan tidak bisa dibatalkan. Salah tutup berarti restore DB.
- Tanggal: 2025/2026 berakhir 30 Nov, tetapi pergantian ~6 Des. Tidak ada penutupan otomatis, jadi aman, tetapi tanggal periode baru sebaiknya mulai 1 Des.

## Checklist hari H (admin, berurutan)
1. H-1: backup `pg_dump -Fc` + tar lampiran, cek `pg_restore -l`. Deploy rilis yang memuat perbaikan `member` sebelum hari H.
2. Buat 2026/2027 (1 Des 2026 – 30 Nov 2027, Asia/Jakarta, semua divisi). Jangan aktifkan dulu. Isi **Serah terima** 2025/2026 dengan periode penerus 2026/2027 (boleh sebagian dulu): pengaturan divisi langsung disalin (lihat di atas).
3. Undang kadiv baru per divisi lalu angkat jadi kadiv. Kadiv baru mengundang anggotanya.
4. Matikan bot 2025/2026 per divisi. Kadiv baru mengikuti *Siapkan divisi* (Ace memandu): tautkan WhatsApp sendiri, pindai QR bot, pastikan grup, kirim pesan uji; lalu periksa role kustom dan jadwal pengingat yang terbawa, SOP + evaluator, konektor.
5. Aktifkan 2026/2027.
6. Inventaris tugas `todo`/`doing` 2025/2026 per divisi (`GET /api/periods/{id}/remaining-tasks` menandai yang sudah diteruskan). Kadiv/45 baru meneruskan yang masih perlu lewat **Teruskan ke periode baru** di detail tugas lama; sisanya cukup dicatat di serah terima.
7. Isi serah terima 2025/2026: pengurus baru, admin, bot, rencana arsip, pekerjaan tersisa.
8. Kadiv baru memberi akses arsip yang diperlukan.
9. Matikan koneksi bot WA 2025/2026, lalu **tutup 2025/2026** (final).
10. Serah terima akun admin organisasi (ganti kredensial/pemulihan, akhiri sesi lama).
11. Cek: login sebagai satu pengurus lama, satu pengurus lanjut dan satu anggota baru, lalu pastikan periode yang terbuka dan Space yang terlihat sudah benar.

## Teruskan tugas ke periode baru (PER-06, dibuat Des 2026)
Uji: `internal/server/task_forward_test.go` (`TestTaskForwardToNewPeriod`), UI `internal/appui/task_forward_test.go`.

- **Endpoint:** `POST /api/tasks/{taskId}/forward` dengan `TaskForwardRequest{targetSpaceId, ownerDivisionId?, assigneeId, deadlineDate?|deadlineAt?, reason?}` → 201 tugas baru. `GET /api/periods/{periodId}/remaining-tasks` mendaftar tugas belum selesai/dibatalkan yang boleh dibaca pemanggil, dengan `forwardedTo` bila sudah diteruskan.
- **Siapa:** yang punya `tasks.manage` pada divisi pemilik di periode tujuan (kadiv, 45, Pendamping, role kustom dengan izin itu) **dan** bisa membaca tugas asal (anggota Space lama, atau lewat izin arsip). Admin organisasi juga boleh, untuk tugas siapa pun, karena admin yang menjalankan pergantian periode (keputusan owner 8 Des 2026), walau di luar itu admin tidak mengelola tugas (`authz.AdminCaps`). PJ baru tetap harus anggota aktif divisi pemilik. Aplikasi menampilkan tombol hanya bila `permissions.forward` dari server bernilai benar.
- **Hasil:** tugas baru di Space tujuan dengan nomor dan UUIDv7 baru; judul, hasil yang diharapkan, deskripsi dan label disalin; Deadline disalin kecuali diganti di form; jadwal posting dan mulai tidak disalin; progres mulai `todo`. Tugas baru mencatat asal (`forwarded_from_task_id` + `forwarded_from_period_id`, migrasi `0041`, FK ke tugas asal pada periodenya).
- **Tugas asal tidak diubah**: PJ, progres, versi tetap; ia hanya tampil "Diteruskan ke #Tn (periode X)" (dari tautan tugas baru), dan tugas baru "Diteruskan dari #Tm (periode Y)". Riwayat `task.forward` di tugas asal dan `task.forwarded_in` di tugas baru, keduanya juga di audit.
- **Sekali saja:** indeks unik pada asal; percobaan kedua 409.
- **Kapan:** saat periode lama aktif, saat periode baru masih persiapan (tumpang tindih), dan sesudah periode lama ditutup. Periode tertutup tetap hanya-baca untuk hal lain; penerusan tidak menulis baris tugas lama, hanya riwayat/audit.
- **Tugas asal dibekukan:** sesudah diteruskan, tugas asal hanya bisa dibaca, juga selama periode lamanya masih aktif (keputusan owner 8 Des 2026). Server memberi `permissions` kosong dan menolak setiap tulisan (ubah, pindah/batalkan, komentar, bukti, lampiran, checklist, bantuan, peninjauan) dengan 409 "sudah diteruskan … hanya dapat dibaca". Pekerjaan berlanjut di tugas barunya.
- **Tidak dihitung aktif:** tugas asal yang sudah diteruskan tidak masuk hitungan tugas aktif di periode lama (keputusan owner 9 Des 2026): `!tugas`/`!hari`/`!pending`, `!rekap`, angka pemantauan (berjalan, terlambat, menunggu tinjauan, beban), ringkasan mingguan, tugas aktif anggota (cek sebelum mengeluarkan anggota), daftar darurat, dan pencocokan bukti Medhum. Kondisinya satu di `store.TaskNotForwarded`; di aplikasi `taskCountsActive`. `remaining-tasks` tetap menampilkannya, dengan `forwardedTo`, untuk serah terima.
- **Ditolak:** 403 tanpa izin (misalnya kadiv lama yang tidak mengelola tugas di periode baru, atau anggota baru tanpa arsip), 400 Space tujuan di periode yang sama atau lebih lama, atau PJ bukan anggota aktif divisi pemilik; 409 tugas selesai/dibatalkan/sudah diteruskan, atau periode tujuan ditutup.
- **Reminder (PER-08):** scheduler dan pengecekan antrean WA melewati tugas yang sudah diteruskan, jadi Reminder lama yang masih antre dibatalkan pada putaran berikut dan hanya tugas baru yang dijadwalkan. PJ baru menerima kabar "Tugas baru".

Pilihan sederhana yang diambil (bila PRD kurang rinci):
- "Lebih baru" = tanggal mulai periode tujuan lebih akhir dari periode asal; periode tujuan boleh persiapan atau aktif.
- Tujuan hanya Space divisi di aplikasi; API menerima Space bersama dengan `ownerDivisionId`.
- Tugas yang sedang `submitted` (menunggu ACC) boleh diteruskan; bukti, komentar, checklist dan lampiran tidak ikut (tetap di tugas lama untuk dibaca).
- Tugas asal yang diteruskan pada periode yang masih aktif tetap bisa diubah atau dibatalkan oleh pengelola lamanya; Reminder-nya tetap tidak jalan.

## Usulan lanjutan (belum dibuat)
- Halaman serah terima menampilkan daftar `remaining-tasks` (sudah ada di API) dengan tombol teruskan per baris.
- Penutupan periode menolak bila serah terima kosong, dan menampilkan ringkasan tugas tersisa di dialog konfirmasi.
- Menutup periode ikut mematikan koneksi WA-nya.
