# Audit bot WA Kaderisasi — pengingat Ulang Tahun

Status: audit selesai, hardening kecil ditambahkan, unit test lulus tanpa PostgreSQL. Menunggu `SPACE_TEST_DATABASE_URL` untuk menguji ulang uji integrasi `internal/server/birthday_*_test.go`.

## Yang sudah benar

- `birthdayTargets` (`internal/server/birthday_scheduler.go`) hanya memilih `birthday_settings` milik divisi Kaderisasi, periode aktif, `wa_connections` untuk periode dan divisi yang sama, `enabled`, `status='connected'`, dan `wa_groups` pada Space divisi di periode yang sama.
- `sendingAllowed()` membaca `SPACE_BIRTHDAY_SEND=1` di scheduler dan di pemeriksaan ulang pengiriman. Tanpa itu tidak ada antrean atau penerusan.
- Anti-dobel memakai `wa_outbox.event_key` unik dari slot stabil per periode/divisi/tanggal (`:daily`/`:followup`), bukan timer lokal.
- Pemeriksaan sebelum kirim membandingkan sidik jari (`birthdayStillDue`) dari target, grup, pengaturan, dan daftar orang yang belum dikonfirmasi. Perubahan apa pun membatalkan antrean lama.
- Template dan susulan sudah aman: validator menolak jam bukan `JJ:MM`, susulan tidak setelah jam utama, `{daftar}` wajib di pesan grup, `{nama}` wajib di surat. Susulan hanya untuk orang hari ini yang belum dikonfirmasi dan tidak dikirim bila daftar kosong atau susulan kosong. Tautan gagal tidak menghasilkan pesan sebagian.

## Celah yang ditutup

1. **Dua instance bisa sama-sama memesan tautan privat** untuk slot yang sama karena pemeriksaan `event_key` dan pemanggilan `ShortLink` berjalan di luar kunci. Hanya satu baris `wa_outbox` yang tersimpan, tetapi tautan lain yatim. Kini keputusan antre per slot dibungkus `store.WithSessionLock("birthday-queue:"+key)`, sehingga satu instance mengantre dulu dan instance lain melihat baris yang sudah ada.
2. **Koneksi terputus sesaat membatalkan antrean.** Pemeriksaan sebelum kirim memakai query yang sama dengan antre, yang mewajibkan `status='connected'`. Jika koneksi sempat berubah antara antre dan kirim, pengingat dibatalkan permanen padahal bridge bisa mencoba lagi. Kini antre tetap mewajibkan `connected` (`birthdayTargetsConnected`), sedangkan pemeriksaan kirim memakai target tanpa syarat koneksi sehingga bridge membalas `503 attempted:false` dan antrean dicoba ulang dengan backoff. Grup berubah, periode tertutup, atau koneksi nonaktif tetap membatalkan.

## Berkas

- `internal/server/birthday_scheduler.go` — query target dipisah (`birthdayTargets` / `birthdayTargetsConnected`), `queueBirthdayReminder` diekstrak, session lock per slot.
- `internal/server/birthday_scheduler_test.go` — unit test murni: batas `slot()`, identitas slot stabil per hari, dan sensitivitas sidik jari.
- `internal/server/birthday_access_test.go` — tambahan kasus jam tidak ber-wire dan susulan sama dengan jam utama.
- `docs/operations/birthday.md` — bagian "Pemeriksaan scheduler".

## Batas

- Tidak ada PostgreSQL/Docker di mesin ini; uji DB (`TestBirthdayPeopleTransition`, `TestBirthdayHTTPJourney`) perlu dijalankan ulang di CI atau mesin dengan `SPACE_TEST_DATABASE_URL`.
- WhatsApp tidak diaktifkan, tidak ada deploy, tidak menyentuh produksi atau Reo.
- `birthdayStillDue` menghitung ulang slot pada saat pemeriksaan. Antrean harian yang baru dicoba ulang setelah lewat batas susulan atau tengah malam dianggap basi dan dibatalkan, sesuai perilaku sengaja agar tidak mengirim pengingat kemarin.
