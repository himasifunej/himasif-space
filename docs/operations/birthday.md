# Ulang Tahun Kaderisasi

## Batas uji
Modul bisa diuji dari Program Kerja di Space Kaderisasi. Tanpa SPACE_BIRTHDAY_SEND=1, server tidak mengantrekan atau meneruskan pengingat ulang tahun, walaupun jadwal tersimpan. Periksa penanda mode uji di Ringkasan. Jangan aktifkan pengiriman saat Reo masih mengirim. Pengurus tidak perlu membagikan kredensial bot kepada PJ.

## Menyiapkan periode
1. Admin menyiapkan akses baca sesuai [panduan Sheets](birthday-sheets.md). Pastikan hanya tab yang disetujui Kaderisasi yang dipakai. Buka Data, sinkronkan, lalu cocokkan jumlah dan kalender. Baris yang gagal validasi tidak masuk. Nomor ganda membatalkan sinkronisasi. Pengurus tetap ditandai agar tidak masuk daftar ucapan Kaderisasi.
2. Kadiv menetapkan satu atau beberapa PJ. Lihat [izin](birthday-06.md) dan [panduan layar](birthday-08.md). Aktifkan pemantauan BPH hanya untuk akun berizin. PJ mengatur pesan dan jam, sedangkan admin atau kadiv mengelola daftar dan peralihan sumber.
3. [Periksa templat](birthday-09.md). Contoh memakai nama fiktif. Ucapan personal memerlukan tindakan pengurus. Membuka WhatsApp tidak otomatis menandai ucapan. Tekan **Sudah diucapkan** lalu **Ya, catat ucapan** pada hari ulang tahun setelah mengirim. Pengingat susulan hanya untuk hari ini dan hanya jika belum dikonfirmasi.
4. Selama tujuh hari operasional, bandingkan jumlah H-0 dan H-1 dari kalender dengan pesan Reo. Catat perbedaan tanpa menyalin nomor. Periksa koneksi grup dan riwayat. Simulasi otomatis di pengujian kode tidak menggantikan pengamatan ini.

## Integrasi dan pengalihan
- Rilis terpisah sesuai persetujuan. Pasang endpoint privat Laravel dan rute Nuxt terlebih dahulu. Di server Space sediakan HIMASIF_BIRTHDAY_API_KEY dan HIMASIF_BIRTHDAY_TOKEN dari pengelola rahasia organisasi. Status tautan berlaku 72 jam. Jangan catat tujuan WA, header, atau tautan dalam log.
- Migrasi Space 0055 menambahkan tabel baru. Sebelum mengaktifkan, cadangkan PostgreSQL dan uji pemulihan. Hubungkan WhatsApp milik divisi di menu Bot WhatsApp, pasangkan QR dari Perangkat tertaut di HP, pastikan grup tujuan benar. Kirim uji ke grup uji hanya dengan izin eksplisit. Jangan pernah mengaktifkan dua pengirim untuk grup yang sama.
- Pada waktu alih yang disetujui, hentikan cron Reo khusus ulang tahun dan watchdog terkait. Pastikan pengingat hari itu tidak terkirim dua kali. Aktifkan jadwal Space dan SPACE_BIRTHDAY_SEND=1 pada server yang benar. Jika memakai Sheets, scheduler menyegarkan data sebelum pengiriman pertama hari itu. Kegagalan sinkronisasi atau tautan membatalkan upaya, bukan mengirim nomor mentah. Periksa kegagalan di log server dan riwayat antrean.
- Setelah uji disetujui, sinkronkan ulang, periksa data, cadangkan, lalu pilih **Beralih ke Space**. Setelah itu pembaruan hanya di Space. Jangan mengubah spreadsheet lama sebagai cara memperbarui Space. Peralihan tidak memiliki tombol batal. Pulihkan dari cadangan dengan admin bila benar-benar diperlukan.
- Jika ada gangguan, nonaktifkan pengiriman di server, periksa antrean dan status pesan sebelum menghidupkan kembali Reo. Simpan data 0055 saat membatalkan rilis aplikasi. Jangan menghapus arsip konfirmasi.

## Pemeriksaan scheduler
Scheduler berjalan setiap 30 detik selama `SPACE_BIRTHDAY_SEND=1`, mode server mengizinkan outbound, dan sumber tautan privat tersedia. Syarat yang diperiksa berurutan:

1. Target hanya lahir dari baris `birthday_settings` yang `enabled`, periode aktif, milik divisi Kaderisasi, dengan `wa_connections` untuk periode dan divisi yang sama yang `enabled` dan `status='connected'`, serta `wa_groups` pada Space divisi tersebut di periode yang sama. Tidak ada target tanpa group yang cocok.
2. Slot harian memakai kunci stabil `birthday:<periode>:<divisi>:<tanggal>:daily`; susulan memakai akhiran `:followup`. Kunci yang sama dipakai sebagai `event_key` unik di `wa_outbox`, jadi perubahan jam atau grup tidak membuat identitas kiriman kedua dan dua instance server tidak bisa sama-sama mengantrekan slot yang sama.
3. Tidak ada kiriman dobel: sebelum mengantrekan, scheduler memeriksa `wa_outbox.event_key` di bawah session lock per slot, lalu memakai `on conflict(event_key) do nothing`. Pengiriman ulang hanya untuk status yang belum pasti melalui jurnal bridge, bukan pesan baru.
4. Sebelum meneruskan, antrean memeriksa ulang target, divisi, grup, pengaturan, dan isi daftar lewat sidik jari (`birthdayStillDue`). Pemutusan koneksi sesaat tidak membatalkan antrean; bridge membalas `503 attempted:false` dan antrean dicoba lagi. Perubahan grup, periode tertutup, atau perubahan daftar/konfirmasi membatalkan kiriman lama.
5. Pesan dan susulan: surat harus memuat `{nama}`, pesan grup harus memuat `{daftar}`, jam harus berformat `JJ:MM`, dan susulan harus setelah jam utama. Tanpa susulan atau tanpa daftar yang cocok, susulan tidak dikirim. Bila tautan privat gagal dibuat, tidak ada pesan sebagian yang dikirim.

## Serah terima
Minta pengurus periode berikut memeriksa data, wewenang, templat, dan nomor grup sebelum aktivasi. Pindahkan pengelolaan domain, cadangan, akun layanan, repositori dan bot ke organisasi. Uji pemulihan di VPS organisasi sebelum alih DNS. Jangan mencabut akses pemilik lama sebelum pengurus bisa memulihkan dan mengoperasikan layanan sendiri.
