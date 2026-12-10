# Tampilan HP (#108): opsi desain

Tahap desain saja, belum ada kode aplikasi. Kanvas enowX `32706e367026` ("Space — tampilan HP (A/B/C)"):

| Desain | Isi |
|---|---|
| 1 Ikhtisar | Masalah di jendela 700–750 px, tiga opsi dengan pratinjau langsung, perbandingan, rekomendasi, pengaturan Tampilan, area aman dan PWA |
| 2 A · HP | Tab bawah: 5 tab + lembar Lainnya, chip yang digeser, lajur board digeser, Ace di pulau atas |
| 3 B · HP | Pulau Ace (rekomendasi): bilah bawah hitam mengambang dengan Ace di tengah (kabar + aksi cepat), tab bergaris Space yang digeser, segmen lajur board, bilah alur Konten |
| 4 C · HP | Tumpukan: 4 tab (Untukku, Space, Kotak masuk, Saya), hub Space lalu halaman bertumpuk, segmen + tombol lainnya untuk sub-tab Konten |

Tiap prototipe 390 × 844 (HP) di bawah bilah presentasi: sakelar A/B/C (layar yang dibuka ikut terbawa), pilihan layar, mode PWA atau Browser, dan garis area aman. Layar: memuat (kerangka), Beranda, pindah Space, Lainnya/Menu/Saya, Untukku, Board (+ detail tugas), Konten (Medhum), Agenda, Anggota (+ aksi baris sebagai lembar bawah, + undang), Ping, notifikasi, Pengaturan, Tampilan, Panduan. Semua data contoh (mis. `nadia.putri@contoh.himasif.id`).

Sumber pembuat kanvas (di luar repo): `~/design/space-mobile` (`build.py`, `overview.py`, `data.py`, `base.css`, `proto.js`).

## Usulan yang perlu keputusan pemilik

- **Rekomendasi B**, dengan chip filter dari A dan statistik lima angka dari C sebagai cadangan.
- **Pengaturan › Tampilan dan tema › Tampilan**: Otomatis (HP di layar sempit, bawaan) / Selalu HP / Selalu desktop, disimpan per perangkat.
- **Batas**: HP di bawah 768 px, kembali ke desktop mulai 800 px (jeda 32 px supaya tidak berkedip saat jendela diseret), dihitung setelah Skala tampilan. Tablet 800–1024 tetap. Sekarang `mobileMaxWidth = 720` (`internal/appui/responsive.go`), sehingga jendela 720–750 px masih memakai tata letak tablet dengan tab atas.
- **Selalu HP di layar lebar**: satu kolom 480 px di tengah.
- **Notifikasi** pindah dari lonceng ke Ace (B).

## Area aman dan PWA (untuk tahap kode)

- `viewport-fit=cover`; inset `env(safe-area-inset-*)` dibaca shell web lewat elemen uji dan diteruskan ke UI MyGo (kanvas tidak membaca CSS).
- Standalone: `theme-color` #151411, iOS `black-translucent`, kartu "Pasang Space" hanya di browser; `100dvh`; lembar bawah naik di atas papan ketik (`visualViewport`).
- Manifest web dan meta viewport dibuat oleh build web MyGo dan tidak ada di repo; isinya sekarang belum dicek.

Penjelasan sebab tiap keluhan pemilik dibaca dari kode, belum diuji ulang di jendela nyata.
