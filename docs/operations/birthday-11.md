# QA ulang tahun Kaderisasi — kontrak klien

Jalankan dari akar repositori dengan Go 1.27 di PowerShell.

```powershell
$env:GOMAXPROCS = '2'
go test -count=1 -run '^TestBirthday' -v ./internal/client
```

Semua tes harus lulus, termasuk tujuh subtes aksi. Transport HTTP di memori memakai data sintetis dan tanggal tetap. Tes tidak membuka koneksi, menjalankan penjadwal, membaca Sheets, atau mengirim WhatsApp.

| Tes | Kriteria lulus |
| --- | --- |
| `TestBirthdayDefaults` | Pengiriman nonaktif, sumber `sheets`, pukul 07.10 WIB, opsi besok dan daftar kosong aktif, tanpa tindak lanjut atau pengelola awal. Templat memuat `{nama}` dan `{daftar}`. |
| `TestBirthdayMonitor` | GET tanpa isi memakai periode dan divisi yang benar. Tanggal 29 Februari tetap utuh. Kolom baru diabaikan, izin yang absen tetap mati, dan serialisasi ulang data yang sudah disunting tidak menambahkan `phone`, `confirmedBy`, atau `confirmedAt` kosong. |
| `TestBirthdayActions` | POST memeriksa nama dan nilai kolom JSON untuk `settings`, `managers`, `confirm`, `sync`, `promote`, `savePerson`, dan `deletePerson`. Nilai `false` serta `followUp` kosong harus terkirim. Klien membaca kembali pengaturan, izin, tanggal, konfirmasi, dan waktu sinkronisasi serta pengiriman. |
| `TestBirthdayErrors` | Klien meneruskan 404 dari server lama tanpa endpoint dan 403 saat aksi ditolak, termasuk pesan penolakan. |

Pada aksi tanpa sasaran orang, tes menerima `personId` yang absen atau UUID nol. Tipe UUID berupa larik berukuran tetap sehingga `omitempty` masih dapat menghasilkan UUID nol. Aksi konfirmasi dan penghapusan harus membawa ID yang diminta.

## Verifikasi integrasi oleh koordinator

Gunakan DB uji terisolasi, dua periode, dua divisi, anggota sintetis, jam tetap, serta pengganti Sheets dan WhatsApp. Biarkan jadwal asli tetap utuh.

1. Periksa JSON mentah GET dan POST untuk pemantau. Pastikan server menghilangkan `phone` sebelum respons dikirim dan menolak aksi tanpa izin tanpa mengubah data. Tes klien hanya memeriksa respons yang sudah disunting.
2. Sesuai migrasi 0055, coba nomor aktif yang sama dua kali dalam satu pasangan periode dan divisi. Pastikan duplikat ditolak, sedangkan pasangan berbeda dan nomor dari baris nonaktif tidak terhalang indeks unik.
3. Ulangi konfirmasi orang yang sama pada tanggal yang sama. Periksa hanya satu baris tersimpan dan konfirmasi tahun berikutnya tetap terpisah. Pastikan referensi orang lintas periode atau divisi ditolak.
4. Periksa perpindahan tanggal pada tengah malam WIB dan pengecualian pengurus dari daftar Kaderisasi. Pastikan pengaturan awal tidak menghasilkan pengiriman. Gunakan transport palsu sepanjang pengujian.
