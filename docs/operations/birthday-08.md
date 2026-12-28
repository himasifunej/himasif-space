# Ulang Tahun di Space Kaderisasi

Buka Space Kaderisasi pada periode yang dipilih, lalu **Program Kerja → Ulang Tahun**. Jika tab tersembunyi, buka **Atur tab** atau cari **Ulang Tahun** dengan Ctrl K. **Semua proker** kembali ke daftar semula. Space divisi lain dan Space bersama tetap menggunakan tab Proker biasa.

- **Ringkasan** memakai tanggal WIB dari server. Periksa sumber, sinkronisasi dan pengiriman terakhir. Setelah mengucapkan secara pribadi, tekan **Sudah diucapkan** pada orang yang tepat hari ini. Tombol ini hanya mencatat konfirmasi. Gunakan **Muat ulang** untuk melihat perubahan dari petugas lain atau setelah berganti hari.
- **Kalender** menyajikan daftar per bulan menurut tanggal, tanpa tahun lahir. Pengurus yang ditandai dikecualikan dari kalender dan ringkasan.
- **PJ** tersedia jika server memberi izin mengelola. Pilih satu atau beberapa anggota aktif, lalu **Simpan PJ**. Klik kembali nama terpilih untuk mencabut penunjukan sebelum menyimpan.
- **Data** menampilkan sumber dan pencarian nama atau angkatan. Selama Google Sheets menjadi sumber, pengelola dapat menyinkronkan data. Hanya setelah verifikasi dan persetujuan migrasi, pilih **Beralih ke Space** dan konfirmasi. Setelah itu penyunting dapat menambah, mengubah atau menghapus data di Space. Gunakan format bulan-tanggal MM-DD dan nomor WhatsApp berupa angka dengan kode negara.
- **Pengaturan** memakai komponen pengaturan dan pengenalan modul dari bagian 09. Server menentukan izin setiap tindakan.

Pemantau BPH berizin membuka Kaderisasi lewat **Pemantauan**. Tampilan pemantauan hanya memuat rekap tanpa identitas, nomor, isi surat atau tombol perubahan. Admin organisasi membuka Space Kaderisasi dengan izin yang diberikan server. Data layar dibersihkan saat berganti Space atau akun.

## Uji lokal

Jalankan `GOMAXPROCS=2 go test ./internal/appui -run 'TestBirthday|TestGlossary|TestProker|TestSpaceTab' -count=1`. Tes menggunakan data sintetis dan API tiruan. Tidak perlu menghubungkan WhatsApp, mengubah jadwal, atau mengakses Sheets asli.
