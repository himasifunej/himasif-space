# List hari-H di Catatan (#121)

Keluhan owner: sidebar masih punya entri "List hari-H" dengan halaman sendiri (form "List divisi" dan "Buat list"), sisa UI minimum #114. Keputusan awal (note `de930f6dd163`, opsi B canvas `a1b40b292462`): **List hari-H adalah jenis catatan**, bukan halaman atau Space baru.

## Yang berubah

- **Sidebar dan menu HP:** entri "List hari-H" dihapus, begitu juga halaman form-nya (`harihView`, `harihListView`). Rute `/hari-h` tetap ada untuk tautan lama dan Ctrl K ("List hari-H di Catatan"), tetapi hanya mengarahkan ke tab Catatan di Space divisi pertama si anggota, dengan saringan jenis List hari-H.
- **Membuat list:**
  - Lewat **Buat catatan** dengan jenis List hari-H. Bagian "Template awal" dan pilihan siapa yang membaca disembunyikan, karena list selalu hanya untuk divisi. Yang muncul pilihan proker (proker divisi ini) dan "Salin dari acara sebelumnya".
  - Lewat **+ List hari-H** di kartu List hari-H halaman proker. Ini membuka lembar yang sama dengan jenis dan proker sudah terisi.
  - Dalam kedua cara, app memanggil `CreateHariH` dari 114. Server membuat list beserta catatannya (jenis `list_hari_h`, visibilitas divisi, tertaut ke proker menurut nama), lalu catatan itu dibuka.
- **Di dalam catatan berjenis List hari-H** (`harih_note.go`), di atas isi catatan:
  - Persiapan dan Beres-beres pulang, masing-masing dengan hitungan;
  - baris seperti checklist Catatan dengan kolom kecil Jumlah, Milik, PJ, dan Dicentang (nama · jam). Di HP, kolom itu jadi satu baris redup di bawah teks;
  - di tiap bagian, baris tambah (teks, boleh "x2", jumlah, milik, PJ) dan tombol hapus item;
  - "Salin dari acara sebelumnya" dan tombol **Mode hari-H**, yang membuka mode gelap layar penuh dari #116.

  Tulisan dan checklist biasa tetap diketik di editor di bawahnya.
- **Mode hari-H** tidak lagi terikat ke rute `/hari-h`. Mode tertutup bila halaman di bawahnya berganti; menutupnya kembali ke catatan atau halaman proker.
- **Callout lama:** catatan list buatan 114 diawali callout "item dan centangnya ada di halaman List hari-H divisi". Editor tidak menampilkannya, dan simpanan berikutnya menghapusnya. Catatan baru memakai callout yang menunjuk ke catatan itu sendiri.
- **Realtime:** list dimuat ulang saat periode berubah bila list tampil di catatan atau di mode hari-H.

## Kenapa tetap ada data khusus (harih_items)

Checklist Catatan disunting satu orang dengan kunci (NTE-06). List hari-H perlu hal yang tidak bisa dilakukan checklist itu:

- centang bersama secara live, dengan nama dan jam;
- milik barang dan PJ;
- antrean centang luring (`harih.check`);
- tool MCP (`buat_list_hari_h`, `centang_item`, …).

Akses tetap hanya untuk anggota divisi. Bukan anggota (BPH, admin, divisi lain) yang membuka catatannya melihat penjelasan, bukan item.

## Perubahan API (aditif)

`api.HariHList` mendapat `noteId` (dari `harih_lists.note_id`, sudah diisi 114). Ini satu-satunya cara catatan menemukan list-nya: judul catatan dan judul list bisa berubah sendiri-sendiri. Field ini opsional, jadi klien lama mengabaikannya. Tidak ada migrasi baru.

## Sisa UI minimum yang dicek

| Tempat | Status |
|---|---|
| Refleksi (PRIBADI, `/refleksi`) | Form isian (satu pertanyaan per langkah, kotak "Yang membaca jawabanmu") dan rekap (kartu per divisi) sudah UI B dari #116. Kontrol pengelola masih UI minimum 114: baris tombol per putaran (Rekap sudah/belum, Baca refleksi, Perpanjang 3 hari, Tutup sekarang) dan form "Buka putaran". Halaman tidak dihapus (perlu izin owner); note `de930f6dd163` menyebut pengisian lewat kartu di Untukku, belum dibuat. |
| Rekap refleksi | Sudah UI B (#116). Daftar "Baca refleksi" masih teks polos. |
| Pengetahuan HIMASIF (Pengaturan) | Usulan AI sudah UI B (#116: panel samping desktop, tumpukan kartu HP). Sunting Markdown dan Riwayat versi adalah desain #112, bukan UI sementara. |
| Jenis & akses catatan (panel catatan, lembar Catatan baru) | Masih kontrol netral #113 (`notes_meta.go` menyebutnya minimum sampai canvas dipilih). Berfungsi; belum digambar ulang oleh opsi B. |

## Tes

- `internal/appui/harih_note_test.go`:
  - list tampil di catatan, centang dengan nama dan jam, tambah "Lakban x3" dengan milik, Mode hari-H buka dan tutup, callout lama hilang;
  - bukan anggota tidak melihat item;
  - Buat catatan jenis List hari-H dengan proker dan salin;
  - `/hari-h` mengarah ke Catatan yang tersaring.
- `internal/server/harih_test.go`: `noteId` list sama dengan catatannya.
- Tangkapan layar: `docs/screenshots/121-harih-di-catatan/`.
