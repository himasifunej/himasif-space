# Ulang Tahun di Space Kaderisasi

Buka Space Kaderisasi pada periode yang dipilih, lalu **Program Kerja → Ulang Tahun**. Jika tab tersembunyi, buka **Atur tab** atau cari **Ulang Tahun** dengan Ctrl K. Kartu menampilkan jumlah hari ini dan besok. Pilih kartu untuk membuka panel di kanan pada desktop atau di bawah pada ponsel. **Tutup** mengembalikan daftar proker. Space divisi lain dan Space bersama tetap menggunakan tab Proker biasa.

- **Ringkasan** memakai tanggal WIB dari server. Periksa sumber, sinkronisasi dan pengiriman terakhir. Pilih **Siapkan ucapan** untuk membaca surat lengkap, menyalin teks atau membuka WhatsApp. Setelah mengirim secara pribadi, pilih **Sudah diucapkan** pada orang yang tepat hari ini, lalu **Ya, catat ucapan**. Membuka pratinjau, membuka WhatsApp atau membatalkan dialog tidak mencatat konfirmasi. Gunakan **Muat ulang** untuk melihat perubahan dari petugas lain atau setelah berganti hari.
- **Kalender** menyajikan daftar per bulan menurut tanggal, tanpa tahun lahir. Pengurus yang ditandai dikecualikan dari kalender dan ringkasan.
- **Kelola program** membuka Data dan tab pengelolaan sesuai izin.
- **PJ** tersedia jika server memberi izin mengelola. Pilih satu atau beberapa anggota aktif, lalu **Simpan PJ**. Klik kembali nama terpilih untuk mencabut penunjukan sebelum menyimpan.
- **Data** menampilkan sumber dan pencarian nama atau angkatan. Selama Google Sheets menjadi sumber, pengelola dapat menyinkronkan data. Hanya setelah verifikasi dan persetujuan migrasi, pilih **Beralih ke Space** dan konfirmasi. Setelah itu penyunting dapat menambah, mengubah atau menghapus data di Space. Gunakan format bulan-tanggal MM-DD dan nomor WhatsApp berupa angka dengan kode negara.
- **Pengaturan** memakai komponen pengaturan dan pengenalan modul dari bagian 09. Server menentukan izin setiap tindakan.

Anggota BPH aktif juga dapat membuka tampilan Ulang Tahun yang sama lewat **BPH → Program Kerja → Ulang Tahun**. Pemantau BPH berizin membuka Kaderisasi lewat **Pemantauan**. Tampilan pemantauan memuat daftar, kalender, dan kartu ulang tahun dengan nama serta status konfirmasi, tetapi tanpa nomor telepon, nama pengonfirmasi, isi surat, tab pengelolaan, atau tombol perubahan. Admin organisasi membuka Space Kaderisasi dengan izin yang diberikan server. Data layar dibersihkan saat berganti Space atau akun.

## Uji lokal

Jalankan `GOMAXPROCS=2 go test ./internal/appui -run 'TestBirthday|TestGlossary|TestProker|TestSpaceTab' -count=1`. Tes menggunakan data sintetis dan API tiruan. Tidak perlu menghubungkan WhatsApp, mengubah jadwal, atau mengakses Sheets asli.
