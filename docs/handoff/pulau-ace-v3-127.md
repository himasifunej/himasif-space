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
| Takik di Y 0, envelope 592×212, bahu cekung, sudut atas siku | `app/island_place.go`, `app/island_desktop.go` (`islandEnvelope`, `islandOffset`, `shape`), `app/island_notch_desktop.go`, `app/island_windows.go` (`islandSetRegion`, sejak #127b) |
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

## Perbaikan #127b: takik mulus dan tidak berkedip

Masukan owner setelah mencoba di Windows: bahu cekung terlihat patah, seperti potongan terpisah dengan celah di sambungannya, dan takik kadang berkedip. Branch `fix/127b-takik-mulus`.

**Kenapa bahu patah.** Badan takik adalah kotak MyGo dengan `Background` dan `Border(1, islandRing)` sendiri, sedangkan bahu adalah dua kotak lain yang masing-masing diisi `FillPath`. Akibatnya:
- cincin 1 DIP badan tergambar tepat di sambungan dengan bahu, sehingga sambungan terlihat sebagai garis;
- dua isian beranti-alias yang bertemu di satu tepi meninggalkan piksel setengah transparan di sana;
- region jendela (`SetWindowRgn`) tidak beranti-alias dan dipotong pas di tepi gambar, termasuk bagian cekung bahu, sehingga tepi lembut terpotong jadi bergerigi;
- saat mengintip (15 DIP terlihat), bahu 10 DIP ditambah sudut bawah 16 DIP lebih tinggi dari yang terlihat, sehingga kurvanya terlipat.

**Yang dipilih: satu path, bahu tetap ada.**
- `islandNotchBody` menggambar takik dan kedua bahunya sebagai satu path tertutup (`islandNotchOutline`), sekali `FillPath`, dengan cincin 1 DIP di dalam garis luarnya: tepi atas tidak dibatasi, dan cincin mengikuti bahu, sisi, dan bawah tanpa putus.
- Kotak pil di atasnya kini bening; tugasnya hanya memotong isi dan menerima klik.
- `islandNotchCut` membagi tinggi yang terlihat antara bahu dan sudut bawah bila keduanya tidak muat (mengintip, garis tipis), jadi kurvanya tidak pernah terlipat.
- Region jendela (`islandRegionPieces`) kini menjangkau `islandRgnMargin` (2 piksel) melewati gambar. Di luar gambar jendelanya bening, jadi setiap piksel tepi lembut tetap tampil dan bisa diklik, sementara desktop tetap mendapat sisanya.

Menghapus bahu tidak perlu. Begitu bentuknya satu path dan region tidak memotong gambar, tidak ada lagi tempat untuk sambungan.

**Kenapa berkedip.** `islandWindowShape` memanggil `SetWindowRgn(..., bRedraw=TRUE)` setiap kali bentuk berubah walau sepersekian piksel, yaitu di setiap frame animasi: membuka/menutup, mengintip ↔ takik, geser posisi, Ace capek. Tiap panggilan membuat Windows meng-invalidate dan menghapus seluruh jendela lalu menyusunnya ulang di luar render MyGo. Region baru juga bisa tampil sebelum atau sesudah gambar frame-nya, sehingga tepi terpotong sesaat. Perbaikannya:
- `SetWindowRgn` kini tanpa redraw (`bRedraw=FALSE`), karena MyGo menggambar frame berikutnya sendiri;
- selama bergerak, region berupa satu persegi yang menutupi bentuk sekarang, frame sebelumnya, dan tujuan, dibulatkan keluar ke grid 8 DIP (`islandRegionFor`). Saat diam, region kembali ke bentuk takik persis;
- region hanya dikirim ke Windows bila pikselnya berubah (`cut` membandingkan potongan piksel). Skala jendela dibaca tiap kali, jadi perubahan DPI ikut memotong ulang.

Hasilnya, satu morf diam → terbuka dalam 24 frame kini mengubah region 2 kali, padahal dulu 24 kali dengan redraw.

**Uji:**
- `TestIslandNotchCutNeverFolds`;
- `TestIslandNotchNoSeam`: baris di bawah tepi atas, dari kurva bahu kiri sampai kanan, semuanya warna takik, tanpa cincin atau desktop, di skala 1/1,25/1,5/2 untuk diam, terbuka, mengintip, garis, dan frame tengah morf;
- `TestIslandRegionCoversNotch`: setiap piksel yang tergambar ada di region, dan region tidak lebih dari 5 piksel dari gambar;
- `TestIslandRegionDuringMorph`.
- Gambar di `docs/screenshots/127b-takik-mulus/`: `takik-<state>-<skala>.png`, dan `region-…` dengan bagian region di luar gambar berwarna kuning. Dibuat dengan `SPACE_UI_CAPTURE_DIR=… go test -run TestIslandNotchPictures ./app`.

**Untuk owner (hanya bisa di Windows):**
- Bahu dan takik menyatu di 100/125/150/200%, juga saat membuka/menutup dan mengintip.
- Tidak ada kedipan saat hover membuka takik, saat mengintip, dan saat Ace capek.

## Perbaikan #127c: tepi bersih, tanpa garis dan kilatan hitam

Masukan owner setelah mencoba dev f394db4 di Windows: bahu sudah menyatu, tetapi ada garis hitam tipis di sekeliling pulau, terlihat juga saat diam (kartu Aksi cepat dan bahu, gaya Ikut tema gelap), dan ada kilatan atau artefak hitam saat membuka dan menutup. Branch `fix/127c-tepi-ace`.

**Penyebab.** Di Windows owner, bagian jendela pulau yang tidak digambar tampil **hitam**, bukan desktop. Asumsi #127b ("di luar gambar jendelanya bening") salah untuk mesin itu. Akibatnya:
- region #127b melebar 2 piksel di luar gambar, sehingga jalur 2 piksel itu tampil sebagai garis hitam di sekeliling pulau, juga di sepanjang bahu;
- piksel tepi beranti-alias (setengah transparan) bercampur dengan hitam, sehingga ada halo gelap;
- selama bergerak, region #127b berupa persegi berkisi 8 DIP di sekeliling bentuk, sehingga sudut persegi yang tidak tergambar menjadi kotak hitam yang berkedip saat membuka dan menutup.

Region tepat sebelum #127b menyembunyikan masalah ini karena hampir seluruh region tertutup gambar; yang tersisa hanya pinggiran tipis yang tidak terlihat di gaya Hitam. Sumber hitamnya belum bisa dipastikan tanpa Windows: bisa aksen `ACCENT_ENABLE_TRANSPARENTGRADIENT` di `islandClearBackdrop` dengan warna alfa 0 yang digambar DWM sebagai hitam, bisa juga isi jendela di luar swap chain. Karena itu perbaikannya tidak bergantung pada sumber tersebut.

**Perbaikan: region selalu di dalam piksel yang tergambar penuh.**
- `islandRegionPieces` kini memotong region `islandRgnInset` (1 piksel) **di dalam** garis luar: tepi kiri/atas dibulatkan ke atas lalu +1, tepi kanan/bawah dibulatkan ke bawah lalu −1, jari-jari sudut dikurangi 1 piksel, dan lingkaran cekung bahu ditambah 1 piksel. Setiap piksel di region adalah warna takik, opak penuh, dan pinggiran lembutnya ada di luar region. Hasilnya, tepi mengikuti piksel GDI dan bersih di wallpaper apa pun, apa pun isi jendela di luar gambar.
- Badan takik yang menggantung dipanjangkan ke atas jendela supaya pembulatan sudut bawahnya utuh, karena GDI memipihkan elips di persegi yang terlalu pendek.
- Selama bergerak, region adalah takik yang ada di dalam frame ini **dan** frame sebelumnya (`islandInner`: kotak irisan, sudut serapat yang lebih bulat, bahu sekecil yang lebih kecil). Windows boleh menampilkan region baru bersama gambar mana pun, dan tidak ada pikselnya yang kosong. Region berubah tiap frame, tetap tanpa redraw (`SetWindowRgn(..., 0)` sejak #127b) dan hanya bila pikselnya berubah.
- Cincin 1 DIP di takik dan di lingkaran aktivitas kedua dihapus. Region yang memotong 1 piksel di dalam tepi akan menyisakan cincin itu sebagai potongan garis.

**Batasan.** Gaya **Kaca** dan **Custom** dengan transparansi di bawah 100% punya isi setengah transparan. Di mesin yang menampilkan area kosong jendela sebagai hitam, keduanya akan terlihat lebih gelap dari yang diniatkan. Ini belum diuji di Windows.

**Uji:**
- `TestIslandRegionInsideNotch`: setiap piksel region adalah tinta takik yang opak penuh, dan yang tertinggal di luar region hanya pinggiran lembut, di skala 1/1,25/1,5/2 untuk diam, terbuka, mengintip, garis, frame tengah morf, dan pil Ace capek;
- `TestIslandRegionDuringMorph`: buka, tutup, intip, dan muncul, 12 frame, di skala 1 dan 1,5. Region tiap frame tertutup penuh oleh gambar frame itu dan frame sebelumnya;
- `TestIslandNotchNoSeam` (tanpa cincin) dan `TestIslandNotchCutNeverFolds`.
- Gambar di `docs/screenshots/127c-tepi-ace/`: `takik-<state>-<skala>-{terang,gelap}.png` dan `gerak-{buka,tutup}-NN-125-…` (frame morf). Gambar disusun seperti yang Windows tampilkan dengan region, di atas wallpaper terang dan gelap, dengan area kosong jendela dianggap hitam (kasus terburuk). Dibuat dengan `SPACE_UI_CAPTURE_DIR=… go test -run TestIslandNotchPictures ./app`.

**Untuk owner (hanya bisa di Windows):**
- Tidak ada garis atau halo gelap di sekeliling takik dan bahu (Ikut tema gelap dan terang, Hitam), di 100/125/150/200%, di wallpaper terang dan gelap.
- Tidak ada kilatan hitam saat membuka, menutup, dan mengintip.
- Tepi lengkung kini mengikuti piksel (tanpa anti-alias); apakah masih terasa rapi?
