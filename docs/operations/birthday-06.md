# Akses ulang tahun Kaderisasi

`GET` dan `POST /api/periods/{periodId}/divisions/{divisionId}/birthdays` mengembalikan `BirthdayDashboard`. Server memakai divisi Kaderisasi yang ditetapkan organisasi seperti pada Refleksi. Saat pertama diakses, pengaturan awal dari `birthday.Defaults()` menonaktifkan pengiriman.

| Akses pada periode terbuka | Baca | Konfirmasi | Pengaturan | PJ dan data |
|---|---|---|---|---|
| Admin organisasi dan kadiv Kaderisasi | Ya | Ya | Ya | Ya |
| PJ aktif | Ya | Ya | Ya | Tidak |
| Anggota Kaderisasi lainnya | Ya | Ya | Tidak | Tidak |
| Anggota aktif BPH dari Program Kerja BPH, atau pemantau `org.monitor` dari Kader | Daftar, kalender, dan kartu ulang tahun tanpa nomor telepon, ID, nama pengonfirmasi, atau isi surat | Tidak | Tidak | Tidak |

Periode tertutup menolak perubahan. Hak pemantauan mengikuti masa berlaku izin organisasi.

- `managers` mengganti seluruh daftar `settings.managers` dengan ID pengguna anggota aktif yang unik. Kirim `[]` untuk melepas semua PJ.
- `settings` mempertahankan sumber dan daftar PJ. Jam memakai format `HH:MM` WIB. Kosongkan `followUp` untuk menonaktifkannya. Pesan grup wajib memuat `{daftar}` dan surat wajib memuat `{nama}`.
- `confirm` menerima `personId` dan `date` dalam format `YYYY-MM-DD` sesuai ulang tahun pada hari ini di WIB. Hanya penerima aktif di luar pengurus yang dapat dikonfirmasi. Pengulangan mempertahankan nama dan waktu konfirmasi pertama.
- `sync`, `promote`, `savePerson` dan `deletePerson` diteruskan ke `birthdayDataAction` dari tugas 12 dalam transaksi yang sama.

`lastSend` menunjukkan pembaruan status terakhir di `wa_outbox` untuk awalan `birthday:<periodId>:<divisionId>:` dengan status `accepted`, `delivered` atau `read`. Waktu tersebut dapat berubah saat tanda terima masuk. Nilai kosong berarti belum ada catatan yang memenuhi syarat.
