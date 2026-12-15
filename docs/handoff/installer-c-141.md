# Installer C "Pasang Space" (#141)

Owner memilih desain C dari canvas `f7630851126f` untuk Space 1.2: installer buatan sendiri dengan MyGo, jendela gelap tanpa bingkai, Ace beranimasi, progres sel Sarang, satu klik tanpa Next, lalu Space langsung terbuka. Catatan ini merangkum apa yang dibangun, keputusan yang diambil, dan yang belum diuji.

## Bentuknya

- `tools/spacesetup`: programnya. Ini aplikasi MyGo kedua di repo (`mygo.json` sendiri, identifier `id.himasif.space.setup`, ikon salinan `app/resources/icon.png` yang dijaga sama oleh tes). Bagian Windows ada di `system_windows.go`: registry HKCU, cek proses, ekstrak, menjalankan NSIS, membuka Space. Di luar Windows, `system_other.go` hanya pura-pura memasang, untuk pratinjau `go tool mygo dev ./tools/spacesetup` (`SPACE_SETUP_PREVIEW=berjalan|gagal`).
- `internal/setup`: semua yang bisa dites tanpa Windows. Isinya baris perintah NSIS, folder, progres dari berkas, pesan kegagalan, alur (`Controller` dengan `System` palsu di tes), dan tampilan (`View`, dites headless dengan `ui.Tester`).
- `scripts/release/setup_payload.py`: menaruh installer NSIS dan `payload.json` di `tools/spacesetup/payload/` (di-ignore git), lalu membangun `Pasang-Space-<versi>.exe`.

## Keputusan

- **Mesin tetap NSIS** (installer A dari 1.1.2). Installer C menjalankannya dengan `"<nsis>" /S /D=<folder>`, `/D=` terakhir dan tanpa kutip, sama seperti helper pembaruan. Folder diambil dari `InstallLocation` di entri Aplikasi bila ada (Space yang pernah dipasang di folder lain diperbarui di tempatnya). Bila tidak ada, `%LOCALAPPDATA%\Programs\Space`.
- **Manifest dan feed tidak berubah.** Pembaruan otomatis tetap mengunduh dan menjalankan installer NSIS. Server menemukan installer C dari nama berkas di rilis yang sama (HEAD ke `Pasang-Space-<versi>.exe`). Karena itu tidak perlu field manifest baru, yang akan ditolak klien lama (`DisallowUnknownFields`).
- **Mode diam.** Argumen gaya NSIS (`/S`, `/D=…`, `/NCRC`) membuat installer C tidak menampilkan jendela dan meneruskan sisa baris perintah apa adanya (`GetCommandLine`, bukan `os.Args` yang sudah dipecah). Exit code NSIS diteruskan.
- **Space sedang berjalan.** Installer C mendeteksinya sendiri: ada proses yang programnya berada di folder Space. Lalu ia bertanya "Tutup Space dulu?" dengan pilihan **Batal** atau **Tutup Space dan pasang**. Yang menutup Space tetap `CloseApp` milik NSIS di bawah `/S`: minta tutup, tunggu 10 detik, lalu paksa. Bila tetap gagal, NSIS keluar dengan kode 2 dan jendela menampilkan "Space masih berjalan" dengan **Coba lagi**.
- **Progres.** Progres dibaca dari ukuran berkas yang ditulis NSIS ke folder Space dibanding `payload.json`; `Space.exe` hampir seluruhnya.
  - Berkas versi lama baru dihitung setelah berubah (NSIS memotongnya lalu menulis ulang), jadi pemasangan di atas versi lama tetap mulai dari 0.
  - Bar bergerak selama menunggu Space tertutup atau NSIS mulai menulis. Lonjakan ukuran berkas dihaluskan, dan bar tidak pernah mundur atau melewati 95% sampai NSIS keluar.
  - Urutan teksnya: "Menyiapkan pemasangan" atau "Menutup Space", lalu "Mengekstrak berkas", "Mendaftarkan tautan space://", "Membuat pintasan", dan "Selesai".
- **Jendela tidak bisa ditutup** selama NSIS berjalan (tombol ✕ nonaktif, Alt+F4 ditahan), supaya Space tidak terpasang setengah.
- **Sudut persegi** digambar sendiri. Windows 11 membulatkan jendela (`CornerRadius`), sedangkan Windows 10 tidak; radius yang digambar sendiri akan memperlihatkan sudut jendela di Windows 10 dan wine.
- **Posisi**: di tengah layar tempat kursor berada (yang baru saja mengklik installer), bukan selalu layar utama.
- **Jendela di depan**: di Windows, pemasang ditampilkan di atas jendela lain selama 800 ms saat pertama dibuka. Aktivasi memakai permintaan fokus standar Windows, termasuk setelah SmartScreen.
- **Gerak dikurangi**: Ace tidak berkedip dan sel langsung terisi tanpa transisi (`Preferences.ReduceMotion`, dari setelan efek animasi Windows).
- **Tidak dikerjakan**:
  - tautan "Ubah" lokasi dari canvas; satu klik dan folder bawaan ditetapkan owner;
  - entri Aplikasi yang menunjuk `spacesetup --copot`; pencopotan tetap `Uninstall.exe` NSIS gaya A, sesuai brief "Uninstall.exe tetap sama".

## Ukuran

`Pasang-Space-1.1.2.exe` uji (payload 1.1.2): **19,3 MB** (20.270.080 byte). Program MyGo ±11,5 MB; installer NSIS 7,8 MB sudah LZMA, jadi tidak bisa dikompres lagi. UPX tidak dipakai karena memicu antivirus. `setup_payload.py` memasang batas `-max-size 26`. Font IBM Plex (5 berkas TTF, ±950 KB) ikut lewat `fonts.TTF`; binary server tidak bertambah (dicek: ukuran sama sebelum dan sesudah).

## Risiko

- **SmartScreen**: exe belum bertanda tangan Authenticode dan belum punya reputasi, jadi unduhan pertama dari browser memunculkan "Windows melindungi PC Anda". Ini sama seperti installer A sekarang. `/docs/pasang` menjelaskan **Info selengkapnya › Tetap jalankan**. Pembaruan otomatis tidak terkena (unduhan updater tanpa Mark-of-the-Web).
- **Antivirus**: exe tanpa tanda tangan yang menulis exe lain ke `%TEMP%` lalu menjalankannya mirip pola *dropper*. Peluang salah deteksi (heuristik Defender atau AV lain) lebih besar daripada installer NSIS biasa. Mitigasinya: tanda tangan Authenticode sebelum rilis publik, kirim sampel ke Microsoft bila terdeteksi, dan sediakan NSIS sebagai cadangan (masih di rilis yang sama).
- **Dua artefak per rilis** harus sinkron. `publish_update.py` menolak installer C yang tidak membawa installer NSIS yang sama byte demi byte; server jatuh ke NSIS bila installer C tidak ada.
- **NSIS di `/S` mengabaikan sebagian galat tulis berkas**: perilaku bawaan NSIS. Exit code bisa 0 walau berkas lama tertinggal, sama seperti pembaruan otomatis sekarang.

## Diuji

- Tes Go:
  - `internal/setup`: argumen, folder, progres (pertama kali, di atas versi lama, tidak mundur), alur dengan `System` palsu (pasang, perbarui di folder tercatat, Space berjalan, gagal lalu Coba lagi, payload rusak), dan tampilan headless di skala 1/1,5/2 serta dengan gerak dikurangi;
  - `internal/server` untuk `/unduh/windows`, yang memilih installer C atau jatuh ke NSIS;
  - `tools/spacesetup` untuk ikon dan versi yang sama dengan app.
- Tes Python `test_setup_payload.py`: isi `payload.json`, nama yang sama di build, publish, dan server, serta cek byte di publish.
- **wine 10 + Xvfb** (render CPU, wine tidak punya DirectComposition):
  - jendela tampil;
  - klik **Pasang Space** → progres → 100% "Siap! Membuka Space…" → jendela tertutup dan Space terbuka; entri Aplikasi 1.1.2 tercatat;
  - di atas versi yang sama: "Pasang ulang", "Space 1.1.2 ada di …";
  - Space berjalan terdeteksi dan dialog "Tutup Space dulu?" muncul;
  - NSIS palsu yang keluar dengan kode 2 menampilkan "Space masih berjalan" dengan **Coba lagi**, yang memasang ulang;
  - `/S` tanpa jendela dengan exit 0 memasang di folder bawaan;
  - `/S /D=C:\FolderUji\SpaceSaya` memasang dan mencatat folder itu;
  - DPI 150% dan 200% tajam dan di tengah.

## Belum diuji (owner, di Windows asli)

- [ ] Unduh installer dev dari tautan uji, lalu jalankan. Catat SmartScreen dan apakah Defender diam.
- [ ] Pasang pertama di akun bersih: progres terlihat naik (bukan lompat), Space terbuka, entri Aplikasi, Start, dan tautan `space://` jalan.
- [ ] Pasang di atas 1.1.2 yang sedang berjalan: dialog "Tutup Space dulu?", Space tertutup lalu terbuka lagi, draf catatan aman.
- [ ] Windows 11: sudut membulat dan bayangan jendela; Windows 10 bila ada.
- [ ] Dua monitor dengan skala berbeda: jendela muncul di layar tempat kursor, tajam di keduanya saat digeser.
- [ ] Setelan "Efek animasi" mati: Ace diam, sel langsung terisi.
- [ ] Copot lewat Pengaturan › Aplikasi tetap bersih (Run, StartupApproved, AUMID).
- [ ] Pembaruan otomatis dari versi yang dipasang installer C ke versi berikutnya tetap jalan (NSIS `/S`).
