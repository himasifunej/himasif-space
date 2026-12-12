# Pulau Ace v3, opsi B: takik widget (#127)

Cabang `feat/127-pulau-ace-v3`, dari `chore/126-mygo-0-11` (#126 belum digabung saat mulai), dengan `dev` digabung untuk Riwayat AI (#125). Desain: kanvas `6a2cfed869e9` "Space — Pulau Ace v3 (A/B/C)", desain 2. Riset dan to-do: note `8faf6dee04f8`.

## Keputusan owner (brief #127)

- **Windows desktop: opsi B (takik widget).** Pulau menempel di tepi atas layar. Saat dibuka, isinya carousel Musik, Aksi cepat, dan Hari ini. Kabar pendek (pengingat, rapat yang akan mulai, "Baru dilakukan Muse · Batalkan") dan aktivitas berjalan (timer rapat, sinkron, unggah) muncul di takik.
- **HP: opsi A**, bilah bawah yang sudah ada. Web dan PWA tidak punya pulau, jadi tidak berubah.
- **Mode sembunyi** di Pengaturan › Notifikasi dan pulau Ace › "Saat disembunyikan". Bawaannya gaya C, mata Ace mengintip. Pilihan lain: gaya B (garis tipis yang turun jadi takik saat kursor mendekat) dan "Tidak disembunyikan" (takik diam dengan jam).
- **Musik hanya di Windows**, lewat SMTC (`app/island_media_windows.go`). **Lirik mati**: tidak ada LRCLIB dan tidak ada pengambilan lirik.
- **Kartu Muse** memakai Riwayat AI dari #125.

## Yang dibangun

| Bagian | Berkas |
|---|---|
| Ukuran takik per scene, mode sembunyi, Reveal (kursor mendekat), carousel | `internal/island/notch.go` (+ `notch_test.go`) |
| Scene baru `SceneMuse`, `SceneSync`, `SceneUpload` | `internal/island/ace.go` |
| Data dari aplikasi: `IslandDay` (Hari ini), `IslandQuickActions`/`IslandQuickAct` (Aksi cepat), `IslandMuse`/`IslandMuseUndo`, `IslandActivity` | `internal/appui/island_v3.go` (+ `island_v3_test.go`) |
| Setelan `islandHide` ("" / `intip`, `garis`, `tidak`) dan baris "Saat disembunyikan" (tampil bila "Selalu tampil" menyala) | `app/device_desktop.go`, `app/device_settings_desktop.go` |
| Takik di Y 0, envelope 592×212, bahu cekung, sudut atas siku | `app/island_place.go`, `app/island_desktop.go` (`islandEnvelope`, `islandOffset`, `shape`), `app/island_notch_desktop.go`, `app/island_windows.go` (`islandWindowShape`) |
| Carousel, Aksi cepat, Hari ini, kartu Muse, aktivitas, jam, Senyapkan 1 jam | `app/island_v3_desktop.go` |
| Urutan aktivitas | `islandLive`: Muse, timer, sinkron/unggah, musik. Lingkaran kedua hanya untuk timer atau musik. Kabar tetap paling atas. |

Detail perilaku:
- **Menempel di tepi.** `islandPlace` menaruh jendela di puncak area kerja (dulu 6 DIP di bawahnya). Region jendela adalah takik dengan sudut atas siku plus dua bahu cekung `island.NotchShoulder` (10 DIP) di kiri-kanan, ditambah lingkaran aktivitas kedua (`islandNotchCut` menentukan potongannya). Saat Ace capek dan turun dari tepi, bentuknya kembali pil.
- **Mata mengintip.** Takik 96×32 digambar 17 DIP di atas jendela (`lift`, pegas). Mata setinggi 9 DIP berada di 15 DIP yang terlihat.
- **Garis tipis.** Takik 72×4 tanpa mata.
- **Reveal.** Kursor dalam `RevealReach` 24 DIP dari takik diam (atau di atas takik) membuatnya turun. Kursor pergi selama `RevealHold` 600 ms, takik naik lagi. Selama tersembunyi, posisi kursor dicek tiap 150 ms; di luar itu ritme frame tetap seperti dulu.
- **Tetap terlihat.** Kabar yang belum dibaca (+N) dan Ace yang diseret membuat takik tetap turun.
- **Carousel.** Ada panah ‹ ›, titik (bisa diklik), dan bisa berputar. Yang diingat adalah widget yang dipilih, bukan nomor urutnya, jadi musik yang berhenti tidak memindahkan pengguna ke widget lain. Carousel kembali ke awal setelah ditutup. "Hari ini" yang dipilih dari kotak masuk langsung membuka widget Hari ini, lengkap dengan "Kabar · N" untuk kembali ke kotak masuk.
- **Aksi cepat.** Berisi aksi lembar Ace di HP (Tugas baru, Kirim ping, Pengingat) plus Untukku. Menekannya menampilkan dan memfokuskan jendela Space lalu menjalankan aksinya di thread UI. "Senyapkan 1 jam" menahan kabar perangkat seperti jam tenang (`aceDevice.Quiet`), lalu berubah jadi "Senyap sampai HH.MM · Bunyikan".
- **Kartu Muse.** Tampil 10 detik (`island.MuseUndo`) dengan cincin hitung mundur dan tombol Batalkan, yang memanggil `IslandMuseUndo` di thread UI.

**Tidak dibuat (dan alasannya):**
- **Album art SMTC.** Butuh rantai WinRT `Thumbnail` → `OpenReadAsync` → baca stream → decode, yang tidak bisa diuji di host Linux ini. Kotak musik tetap memakai ikon not.
- **Tombol "Catat cepat" dan "Tanya Muse"** dari prototipe kanvas. Belum ada perilakunya di PRD, jadi Aksi cepat memakai aksi yang sudah ada di HP.
- **Tombol keyboard ‹ › di carousel.** Jendela pulau memakai `WS_EX_NOACTIVATE` agar fokus tetap di aplikasi yang dipakai, sehingga tidak pernah menerima keyboard. Navigasi lewat klik panah dan titik.
- **Kabar "Rapat mulai 10 menit lagi · Buka notulen".** Memakai kabar rapat yang sudah ada (`meeting`), tanpa tombol baru.

## Diuji

- `go vet` untuk linux, windows, dan js/wasm; `gofmt`.
- `go test -p 1 -count=1 ./...` dengan DB uji. Hasilnya dicatat di laporan #127.
- Uji baru:
  - `internal/island/notch_test.go`;
  - `internal/appui/island_v3_test.go`;
  - `app/island_v3_desktop_test.go`: urutan aktivitas, syarat sembunyi, Senyapkan 1 jam, carousel (Aksi cepat, ›, berputar, Musik, titik, musik berhenti), kartu Muse;
  - `app/island_hide_settings_test.go`;
  - `TestLoadDevicePreferencesIslandHide`;
  - `TestIslandNotchCut`.
- Uji bentuk lama disesuaikan dengan ukuran takik: `TestIslandEnvelopeHoldsEveryShape`, `TestIslandPlaceStaysOnTheMonitor` (kini Y 0), dan `TestIslandBadgeResizeStaysInTheWindow` (batas lompatan tepi kiri naik dari 60 ke 90 karena takik membuka dari 204 ke 560, dulu pil dari 148 ke 400).
- Gambar tiap state (headless, gaya Hitam) ada di `docs/screenshots/127-pulau-ace-v3/`, dibuat dengan `SPACE_UI_CAPTURE_DIR=… go test -run TestIslandV3Pictures ./app`. Di Linux perlu libpangocairo agar teks tergambar.

**Untuk owner (hanya bisa di Windows):**
- Takik di Y 0 tidak mengganggu bilah judul jendela yang dimaksimalkan: tombol tutup/maksimalkan dan seret bilah judul di bawah takik. Region jendela hanya selebar takik dan bahunya, jadi klik di luar itu tetap sampai ke jendela di bawahnya. Yang perlu dilihat: apakah takik diam (176×32) menutupi judul, dan apakah mengintip (15 DIP terlihat) masih terasa mengganggu.
- Gerak pegas mata mengintip ↔ takik, dan bahu cekung di DPI 100/125/150%.
- Aksi cepat membuka Space dan menjalankan aksinya; Batalkan Muse; musik dari Spotify/Chrome.
