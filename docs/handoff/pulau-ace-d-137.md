# Pulau Ace opsi D: terbuka compact (#137)

Desain: kanvas `de3d2b867c70` "Pulau Ace — terbuka compact", opsi D (gabungan), versi terakhir yang disetujui owner pada 13 Des 2026. Basis: `origin/dev` 4dd6e23 (MyGo v0.11.1). Tidak ada migrasi dan tidak ada perubahan server.

## Aturan

| Keadaan | Desktop (DIP) | HP |
|---|---|---|
| Diam | sesuai "Saat disembunyikan": mengintip 96×32 (17 di atas tepi), garis 72×4, atau tidak disembunyikan 176×32 | Ace di bilah bawah |
| Hover | strip 340×36: mata · jam · mode · **+**. Tidak pernah membuka kartu | tidak ada hover |
| Klik | kartu Hari ini 440×128 (Musik 440×140 bila lagu diputar) | ketuk Ace: kartu ±366×176 di atas bilah (Hari ini, Aksi cepat, Semua kabar) |
| Kabar | satu baris 380×38 (Muse 420×38) | satu baris 44 tinggi di atas bilah, 7 detik |
| Klik kabar | detail 440×116 | ketuk: detail dengan Buka/Tutup |
| Aksi cepat | dari **+** (strip hover atau kepala kartu): baris C 400×80 | di kartu ketuk Ace |
| Musik | strip 440×38: lirik/judul · gelombang · mic | — (web tidak bisa membaca lagu) |
| Mic | kartu + lirik 520×148; mic lagi kembali ke kartu musik, X ke strip | — |
| Timer dibuka | 380×72 | — |

Batas A: 440×148. Hanya lirik yang lebih lebar (520), karena satu baris lirik 15 px butuh ±280 di samping sampul dan kontrol.

Tutup: klik di luar (dibaca dari `GetAsyncKeyState` saat kartu terbuka, tanpa hook global), X, atau 10 detik tanpa kursor (`island.OpenAway`). Detail kabar yang ditutup dengan klik di luar masuk kotak masuk Ace, sama seperti kabar yang habis waktunya.

## Kode

- `internal/island/notch.go`: `NotchGeometry` (tertutup, satu baris), `HoverGeometry`, `Open`/`OpenGeometry`, `OpenAway`; carousel tinggal Musik dan Hari ini.
- `internal/island/ace.go`, `state.go`: `Expander` dan `Machine` hanya membuka dengan klik; `Outside` untuk klik di luar.
- `app/island_desktop.go`: envelope 552×164 (dulu 592×212), strip hover (`stripFor`), `openOf`, klik di luar, banner satu baris, detail/timer/musik ringkas, mic dan **+** krem. Tombol di dalam pulau menandai `islandChildHit`, jadi kliknya tidak dihitung sebagai klik pulau.
- `app/island_d_desktop.go`: strip hover, kartu lirik, sumber lirik.
- `app/island_v3_desktop.go`: carousel, Aksi cepat (baris C), Hari ini dan Muse ringkas.
- `internal/appui/ace_phone_d.go`: kartu Ace dan baris kabar di HP.
- Perbaikan #127b/#127c (satu bentuk takik dan region di dalam gambar) tidak diubah; ukuran baru memakai jalur gambar dan region yang sama.

## Lirik

Belum ada sumber lirik di Space. `islandLyricsSource` kosong (`islandNoLyrics`), jadi kartu lirik menulis "Lirik belum tersedia untuk lagu ini" dan strip musik menampilkan judul · artis. Pilihan sumber (berkas `.lrc` milik pengguna, atau LRCLIB dengan persetujuan pengguna) menunggu keputusan owner; tidak ada layanan luar yang dipanggil. Spike `--island-spike=ace-media-lyrics-open` memakai baris contoh milik spike sendiri.

## Uji

- `go test ./internal/island ./app ./internal/appui`: tes ukuran (`TestOpenGeometryKeepsToTheCap`, `TestNotchGeometryIsTheCanvas`), aturan hover/klik (`TestExpanderOpensOnClickOnly`, `TestIslandStripOnHover`, `TestIslandOpensOnClickAsTheCanvas`, `TestOutsideClosesOpenedDetails`), lirik (`TestIslandLyricsCard`, `TestIslandLyricAt`), Aksi cepat (`TestIslandActionsRow`), HP (`TestAceHoldsNotificationsOnPhone`, `TestAceNoticeLineOnPhone`).
- Windows asli: exe dari branch ini, mode spike `ace`, `ace-garis`, `ace-tidak`, `ace-strip-tidak`, `ace-tidak-open`, `ace-actions-tidak`, `ace-ping`, `ace-ping-open`, `ace-media`, `ace-media-open`, `ace-media-lyrics-open`, `ace-timer-open`, `ace-inbox`, difoto dari layar (200%).

## Checklist owner

- [ ] Arahkan kursor ke pulau di tiap pilihan "Saat disembunyikan": strip satu baris muncul, kartu tidak terbuka sendiri.
- [ ] Klik membuka kartu; klik di aplikasi lain menutupnya, dan fokus serta ketikan tetap di aplikasi itu.
- [ ] Tombol **+** di strip dan di kepala kartu membuka Aksi cepat; Tugas/Ping/Ingatkan/Untukku membuka Space di tempatnya; Senyap menahan kabar 1 jam.
- [ ] Putar lagu di Spotify atau Chrome: strip musik dengan mic; mic membuka kartu lirik, mic lagi kembali, X ke strip.
- [ ] Kabar masuk: satu baris; klik membuka detail; Buka/Tunda/Tutup bekerja.
- [ ] Tepi takik tetap bersih tanpa garis atau kilatan hitam di 100/150/200%.
- [ ] HP (web): ketuk Ace membuka kartu ringkas; Semua kabar membuka lembar kabar; kabar baru muncul satu baris di atas bilah.
- [ ] Putuskan sumber lirik.
