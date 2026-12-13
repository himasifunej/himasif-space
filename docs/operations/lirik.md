# Lirik di pulau Ace: LRCLIB (#139)

Mode lirik pulau Ace (mic di musik, #137) mengambil lirik tersinkron dari **LRCLIB** (<https://lrclib.net>), basis data lirik gratis dan terbuka. Owner menyetujui sumber ini pada 13 Des 2026. Kode: `internal/lyrics` (klien, pembaca LRC, cache) dan `app/island_lyrics_desktop.go`.

## Yang dikirim, kapan

- **Hanya saat pengguna menekan mic**, dan selama kartu lirik terbuka (lagu berganti: lagu baru dicari). Strip musik tidak pernah meminta lirik; ia hanya menampilkan lirik yang sudah ditemukan.
- **Hanya lagunya**: `track_name`, `artist_name`, `album_name` (bila pemutar memberinya), dan `duration` (detik), dari SMTC Windows. Tidak ada akun, token, key, nama pengguna, atau data perangkat.
- `User-Agent: HIMASIF Space v<versi> (https://github.com/himasifunej/himasif-space)`: nama aplikasi, versi, dan halaman proyek, seperti yang diminta LRCLIB. Tidak ada data pribadi.
- `GET /api/get`. Bila tidak ketemu, satu `GET /api/search` (judul + artis), lalu dipilih hasil dengan durasi ±3 detik. Paling banyak dua permintaan per lagu, berurutan, satu per satu.
- Batas waktu 5 detik per permintaan. Pencarian berjalan di latar; kartu menulis "Mencari lirik…" dan pulau tidak pernah menunggu.
- 429/503: klien menunggu sesuai `Retry-After` (30 detik bila tidak ada) sebelum bertanya lagi. Galat jaringan: "Lirik belum bisa dimuat", dicoba lagi paling cepat 30 detik kemudian.

## Cache

`%LocalAppData%\himasif-space\lirik\` (Windows; `os.UserCacheDir`). Satu berkas JSON per lagu, namanya hash lagu (folder tidak menunjukkan judul). Lirik disimpan untuk seterusnya; "tidak ada" disimpan 3 hari. Paling banyak 400 lagu, yang tertua dibuang. Tidak pernah dikirim ke server Space.

## Pengaturan

Pengaturan › Notifikasi dan pulau Ace › **Ambil lirik** (`lyricsFetch` di `preferences.json`, bawaan menyala). Dimatikan: tidak ada yang dikirim; kartu menulis "Pengambilan lirik dimatikan di Pengaturan".

## Syarat LRCLIB (dicek 13 Des 2026, dari <https://lrclib.net/docs.md>)

- Tanpa API key; akses anonim terbuka "to all users and applications". Pendaftaran aplikasi opsional (batas lebih tinggi).
- Wajib mengenalkan klien lewat `User-Agent` (nama, versi, tautan). Dipenuhi.
- Batas kira-kira 90 permintaan/menit per IP untuk klien yang dikenali; wajib menghormati `Retry-After`. Space jauh di bawahnya (satu lagu = satu atau dua permintaan, hanya saat mic ditekan).
- Tidak ada syarat atribusi, larangan komersial, atau daftar penggunaan terlarang di dokumentasi. Space tetap menulis "Lirik dari LRCLIB" kecil di kartu lirik.
- **Lisensi data tidak dinyatakan.** Lirik adalah karya pencipta dan penerbitnya; LRCLIB menyediakan, Space hanya menampilkan untuk pengguna yang memintanya, menyimpan di perangkat itu saja, dan tidak menyebarkan atau menyimpan lirik di server atau repo.
- Ketersediaan tidak dijamin (layanan komunitas). Bila LRCLIB mati, kartu menulis "Lirik belum bisa dimuat" dan sisa pulau Ace tidak terpengaruh.

## Uji

Semua tes memakai server palsu (`httptest`), tidak ada yang memanggil lrclib.net: `internal/lyrics` (LRC, `Retry-After`, timeout, cache, satu permintaan per lagu, mati = tidak mengirim) dan `app` (`TestIslandLyricsFromLRCLIB`, `TestIslandLyricsMissingAndOff`, `TestLyricsSetting`).
