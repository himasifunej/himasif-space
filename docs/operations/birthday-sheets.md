# Ulang tahun Kaderisasi dari Google Sheets

Untuk pilot, aktifkan Google Sheets API pada proyek Google Cloud organisasi.
Bagikan hanya spreadsheet tujuan kepada akun layanan organisasi sebagai **Pelihat**.
Spreadsheet tetap privat. Pembaca meminta scope `https://www.googleapis.com/auth/spreadsheets.readonly`
dan tidak memerlukan akses Drive.

Atur variabel berikut pada proses server, di luar repositori.

| Variabel | Nilai |
| --- | --- |
| `SPACE_GOOGLE_SERVICE_ACCOUNT` | Jalur berkas JSON akun layanan organisasi yang hanya dapat dibaca pengguna server. Variabel ini juga dipakai integrasi Google lain. |
| `SPACE_BIRTHDAY_SHEET_ID` | ID spreadsheet di antara `/d/` dan `/edit` pada URL. |
| `SPACE_BIRTHDAY_SHEET_TAB` | Nama tab persis seperti yang ditampilkan, tanpa tanda kutip tambahan. Jangan gunakan angka gid. |

Jangan menyimpan kunci, isi lembar, atau token di log. Sebelum mengganti akun
layanan bersama, periksa dampaknya pada integrasi lain. Pembaca tidak memakai
token Sheets umum. Batas waktu keseluruhan 30 detik dan batas respons data 8 MiB.

## Format sesuai Hermes

Baris pertama diabaikan. Baris kedua wajib memuat kelima judul berikut.
Urutan bebas, judul ganda memakai kemunculan pertama. Kolom A selalu menjadi angkatan.
Mulai baris ketiga, spasi di tepi nilai dibuang.

- `Nama` wajib terisi.
- `Tanggal (MM-DD)` harus tampil sebagai bulan dan hari dua digit, termasuk `02-29` bila perlu.
- `WA link` harus menampilkan `https://wa.me/62` diikuti 8–13 digit tanpa akhiran.
- `Validasi` harus `OK`.
- `Status jadwal` harus `ELIGIBLE` atau `PENGURUS`. Pengurus tetap dibaca dengan `Officer=true` agar dapat dikecualikan dari pengingat Kaderisasi.

Judul yang hilang menggagalkan pembacaan. Baris yang tidak sesuai dilewati.
Hasil bisa kosong jika hanya ada judul atau semua baris dilewati. Urutan dan
nomor ganda dipertahankan sesuai Hermes. Lapisan penyimpanan perlu menangani
keunikan nomor aktif sesuai migrasi 0055. Pembaca tidak mengubah jadwal atau data.

Uji luring dengan `GOMAXPROCS=2 go test -count=1 ./internal/birthday`.
Tes menggunakan kunci sementara dan transport HTTP tiruan.
