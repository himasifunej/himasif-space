# Catatan rilis Space

Versi mengikuti aturan sebelum rilis publik:
- **Patch** naik di setiap pembaruan.
- **Minor** naik untuk pembaruan besar.
- **1.0.0** untuk rilis publik.

## Belum dirilis

- **Penyempurnaan UI Program Kerja, Ulang Tahun, Pengaturan & Ace** (#121): Kalender Ulang Tahun memakai grid 7 kolom (Sen–Min) dengan panel detail kanan (Opsi K1) lengkap dengan tombol **Siapkan ucapan** dan **Sudah diucapkan** (BPH pemantau tetap hanya baca); tab **Data** memakai tabel 5 kolom (Opsi D1) dengan tombol **Cek sekarang**, banner diff Google Sheets non-destruktif + **Sinkronkan sekarang**, dan filter chip angkatan/pengurus; **Tambah proker** menjadi dialog modal dengan pemilih Ketua inline yang bisa dicari tanpa menumpuk opsi visibilitas; semua switch pengaturan kini rata kanan plus toggle **Sinkron otomatis Google Sheets**; serta Ace (Dynamic Island desktop & Pulau Ace HP) dan lonceng notifikasi kini mengingatkan ucapan yang belum dikonfirmasi setelah membuka WhatsApp dan ringkasan ulang tahun hari ini.

- **MCP pengaturan aman**: AI bisa membaca dan menyiapkan draf perubahan pengaturan notifikasi, Ulang Tahun Kaderisasi, dan template bot WhatsApp lewat `baca_pengaturan_notifikasi`, `siapkan_pengaturan_notifikasi`, `baca_pengaturan_ulang_tahun`, `siapkan_pengaturan_ulang_tahun`, `baca_template_wa`, dan `siapkan_template_wa`. Semua perubahan lewat draf yang disetujui manusia; Undo memulihkan keadaan sebelumnya, dan izin Ulang Tahun/template WhatsApp dicek ulang di server. Halaman **Hubungkan AI**, brief AI (`Pengaturan notifikasi, template WhatsApp, dan Ulang Tahun`), dan docs pengembang (`/developers`, `/llms.txt`) kini menjelaskan keenam alat dan enam scope-nya.
- **Perbaikan cakupan AI `settings:birthday:*`** (#121): akun BPH pemantau tidak lagi ditawari `settings:birthday:read/write` (alasan: "Hanya untuk anggota Space Kaderisasi."); hanya anggota Space Kaderisasi yang mendapat `applies=true`.
- **Program Kerja berwajah baru (Varian A)**: bagian **Bawaan (Ulang Tahun)** tampil di atas, diikuti grid **Proker divisi sendiri** tanpa batas kuota 4 proker dan kartu `+ Tambah proker`, serta bagian **Proker divisi lain** yang terlipat dengan lencana `baca saja`.
- **Pengingat tugas WhatsApp kini informatif**: menyebut H-n/Hari H/Lewat N hari, judul tugas, tenggat dengan nama hari + tanggal + jam WIB (atau "tanpa jam" untuk tugas bertanggal saja), PJ utama, dan nama Space. Template bot menerima token `{judul}`, `{tenggat}`, `{sisa}`, `{pj}`, `{space}`, dan `{tautan}` selain token lama; template pengingat boleh memakai `{judul}` tanpa `{body}` dan template lama tetap kompatibel.
- **Kaderisasi** mendapat panel Ulang Tahun di Program Kerja dengan pratinjau ucapan, kalender, pengelolaan PJ, templat dan konfirmasi manual. BPH melihat daftar, kalender, dan kartu yang sama secara hanya baca tanpa nomor telepon atau isi surat. Pengiriman otomatis dan susulan perlu diaktifkan terpisah. Scheduler kini mengantrekan satu slot sekali meski server berjalan ganda, dan koneksi WhatsApp yang terputus sesaat tidak lagi membatalkan pengingat yang sudah mengantre. Lihat [panduan uji dan serah terima](docs/operations/birthday.md).
- **Bot WhatsApp tidak lagi putus tiap ~50 menit**: bridge WA naik ke Baileys 7.3.1 (memperbaiki ack stanza `<status>`/pesan yang belum diakui) dan hanya meminta pemindaian ulang QR untuk sungguhan keluar/diblokir/digantikan/perangkat tidak cocok (401/403/440/411); galat stream dicoba ulang dengan backoff. Jurnal bridge kini aktif di tingkat `warn` dengan redaksi rahasia.

## 1.2.0 — 2026-12-15 · Pasang Space dan penyelarasan panduan

- **Pemasang baru untuk Windows: Pasang Space** (#141): jendela gelap dengan Ace, progres sel Sarang, satu tombol, lalu Space terbuka sendiri. Bila Space sedang terbuka, pemasang bertanya dulu; bila gagal, ia menjelaskan sebabnya dan menawarkan Coba lagi. Mesinnya tetap NSIS dan pemasangan memakai folder Space yang sama. `/unduh/windows` memberikan Pasang Space untuk rilis yang memilikinya.
- **Docs, panduan, dan app selaras dengan perilaku 1.1.2** (#112-selaras): contoh BPH di Hubungkan AI kini hanya meminta ringkasan pemantauan (angka per divisi dan beban per orang), karena AI tidak membaca isi tugas divisi yang dipantau; docs BPH dan Hubungkan AI menjelaskan hal yang sama. Docs Pulau Ace ditulis ulang untuk pulau Ace 1.1 (diam, baris hover, kartu, tombol + Aksi cepat, lirik LRCLIB, Ambil lirik). Daftar perintah bot di docs, panduan, panel Bot WhatsApp, dan Perintah bot kini mengikuti bot: `!pending`, `!done`, dan `!summary` masuk; `!rekap` tidak lagi ditampilkan karena hanya menjawab dengan kebijakan SOP aktif; `!bantu` menawarkan bantuan, dan `!cek` memakai ID lengkap dari `!tugas`.
- **Perbaikan Pasang Space setelah uji Windows 200%**: jendela pemasang muncul di depan setelah SmartScreen dan progres tetap bergerak saat menunggu Space tertutup. Memasang atau mencopot Space tidak memicu pembaruan tertunda. Pencopotan juga membersihkan unduhan pembaruan.
- **Fokus dan status akhir Pasang Space**: pemasang meminta fokus papan ketik saat dibuka dan menyorot tombolnya di taskbar jika Windows menahan aktivasi. Tulisan Selesai muncul bersama angka 100% setelah NSIS selesai.

## 1.1.2 — 2026-12-13 · Installer bahasa Indonesia bergaya Sarang, token dev/stable terpisah, beacon /developers

- **Pesan installer berbahasa Indonesia**: dialog "Space is running. Close it to continue?" dan "Space is still running…" di installer dan uninstaller kini "Space sedang berjalan. Tutup Space untuk melanjutkan?" dan "Space masih berjalan. Keluar dari Space, lalu coba lagi." Adapter menolak template MyGo yang pesannya berubah.
- **Build dev tidak lagi mengeluarkan aplikasi stable**: token sesi desktop kini disimpan per server. Server stable (`space.himasif.id`) tetap memakai kunci lama, jadi token 1.1.0 tetap terbaca dan tidak perlu masuk lagi; build untuk server lain (spacedev, lokal) memakai kunci sendiri, sehingga 401 di sana tidak menghapus token stable.
- **Web Analytics Cloudflare di `/developers`**: CSP halaman pengembang kini juga mengizinkan beacon Cloudflare (domain sama dengan halaman depan), jadi konsolnya bersih. Halaman Masuk (juga `/app` sebelum masuk) tetap tanpa beacon.
- **Installer Windows berbahasa Indonesia dan bergaya Space** (#140, opsi A kanvas `f7630851126f`): installer kini dibuka dengan halaman **Selamat datang**, lalu Pilih lokasi, Memasang, dan **Space sudah terpasang** dengan centang **Buka Space**, semuanya dalam bahasa Indonesia, dengan gambar sisi dan kepala bergaya sarang Space yang tetap tajam di skala 100–200%. Uninstaller ikut berbahasa Indonesia ("Copot Space") dan menyebut bahwa akun, preferensi, dan draf tetap disimpan. Pemasangan tetap per pengguna tanpa admin, dan pembaruan otomatis tetap berjalan diam tanpa jendela. Tidak ada migrasi atau perubahan server.

## 1.1.1 — 2026-12-13 · Hotfix server: CSP dan Yang baru di halaman depan dan docs

- **Yang baru selalu terbaru**: bagian "Yang baru" di halaman depan dan halaman docs `/docs/baru` kini dibaca dari catatan rilis aplikasi (`internal/changelog/changelog.json`, dulu `internal/appui/changelog.json`) saat server dibangun, jadi ikut setiap rilis; "Nanti" dan "Segera" tetap ditulis tangan. "Segera" kini berisi installer Windows baru bergaya Sarang, bukan fitur 1.1 yang sudah rilis.
- **Web Analytics Cloudflare di halaman depan dan docs**: CSP kini mengizinkan beacon Cloudflare (`static.cloudflareinsights.com` untuk skrip, `cloudflareinsights.com` untuk kiriman), sehingga konsol tidak lagi berisi galat CSP. Aturan lain tetap; halaman Masuk dan Izinkan tidak berubah.

## 1.1.0 — 2026-12-13 · Hubungkan AI, catatan proker dan Refleksi, pulau Ace baru, halaman depan dan docs

- **Kewenangan role di Anggota**: nama peran "Pendamping" tidak lagi terpotong jadi dua baris di tabel Kewenangan role.
- **Lirik di pulau Ace** (#139): tekan mic di musik pulau Ace, Space mencari lirik tersinkron lagu itu di LRCLIB (lrclib.net) dan menampilkannya baris demi baris mengikuti lagu, dengan keterangan kecil "Lirik dari LRCLIB". Yang dikirim hanya judul, artis, album, dan durasi lagu, dan hanya saat mic ditekan; liriknya disimpan di perangkat ini. Bila tidak ada, kartu menulis "Lirik tidak tersedia untuk lagu ini"; pulau tidak pernah menunggu. Bisa dimatikan di Pengaturan › Notifikasi dan pulau Ace › **Ambil lirik**. Hanya aplikasi Windows. Tidak ada migrasi atau perubahan server.
- **Pulau Ace terbuka jadi ringkas, opsi D** (#137, kanvas `de3d2b867c70`): diam tetap sekecil sekarang dan mengikuti "Saat disembunyikan" (mata Ace mengintip, garis tipis, atau tidak disembunyikan). Kursor di atasnya tidak lagi membuka kartu: pulau memanjang satu baris berisi jam, mode (rapat berikutnya, kabar menunggu, Senyap) dan tombol **+** krem untuk **Aksi cepat**. Kartu hanya terbuka dengan klik, dan tertutup dengan klik di luar (atau 10 detik tanpa kursor). Ukuran terbuka turun dari 560×196 ke paling besar 440×148: kartu Hari ini 440×128, detail kabar 440×116, kartu musik 440×140, timer 380×72. Setiap kabar kini satu baris (380×38) dan dibuka dengan klik. Aksi cepat menjadi satu baris ikon (Tugas, Ping, Ingatkan, Untukku, Senyap) dari tombol + di strip hover atau di kepala kartu, bukan lagi halaman carousel. Musik tampil satu baris dengan mic karaoke; mic membuka kartu musik dengan lirik (520×148), dan mic yang sama mematikannya lagi. Sumber lirik belum ada, jadi kartunya menulis "Lirik belum tersedia untuk lagu ini" sampai owner memilih sumbernya. Di HP, ketuk Ace membuka kartu ringkas di atas bilah (Hari ini dan Aksi cepat; Semua kabar satu ketuk lagi), bukan lembar setinggi 86% layar, dan kabar baru muncul satu baris di atas bilah selama 7 detik. Jendela pulau mengecil dari 592×212 ke 552×164. Tidak ada migrasi atau perubahan server. Rincian: `docs/handoff/pulau-ace-d-137.md`.
- **Halaman depan dan docs berwajah baru** (#138, opsi D kanvas `463fe0064280` dengan footer F1 dan suntingan owner): halaman depan kini bergaya peta sarang, dengan navbar pil yang melayang dan Ace di dalamnya. Ace menyapa sesuai bagian yang sedang dibaca; di docs, Ace membuka pencarian. Aplikasinya digambar dengan HTML dan CSS memakai data contoh, bukan tangkapan layar, sehingga halaman lebih ringan dan tetap tajam. Judulnya "Semua dalam satu ruang bersama.", dan bagian Tentang HIMASIF menampilkan logo asli HIMASIF, BPH, dan kelima divisi dengan logo Space di tengah. Yang baru kini punya kartu **Nanti** (dalam rencana) dan **Segera** (hampir rilis). Footer baru menutup halaman depan dan docs. Docs punya daftar isi dengan penanda yang mengikuti bacaan, Ctrl K yang mendahulukan judul yang cocok, dan halaman lain dimuat di tempat dengan kerangka sambil menunggu, tanpa memuat ulang. Semua animasi berhenti bila perangkat meminta gerak dikurangi. Yang sudah masuk tetap langsung masuk ke aplikasi di `/`, dan `/app` tidak berubah. Tidak ada migrasi.
- **Hubungkan AI kini mudah ditemukan** (#135, opsi A kanvas `09c257a9009a` dengan sapaan Ace dari B dan Ctrl K dari C): sidebar punya entri **Hubungkan AI** dengan logo Claude, ChatGPT, Gemini, dan Muse di atas Panduan. Setelah ada AI terhubung, entri itu menjadi **AI terhubung · N**; jumlahnya langsung ikut berubah saat AI dihubungkan atau diputus, juga dari perangkat lain, dan entrinya membuka daftar AI dengan Hubungkan AI lain, Kelola, dan Pelajari. Di HP entri ini berupa baris di atas Menu. Dialog Hubungkan AI kini dibuka dengan langkah pertama **Minta AI-mu bekerja di Space**: contoh kalimat untuk anggota, kadiv & 45, dan BPH, empat jaminan (bertanya dulu di chat, tercatat di Riwayat dan bisa dibatalkan, tidak pernah menghapus, tidak lebih dari hakmu), dan catatan bahwa brief peranmu dikirim otomatis. Bagi yang belum menghubungkan AI, Ace menyapa sekali per perangkat; di web sapaannya berupa toast dengan tombol Lihat. Ctrl K menemukan Hubungkan AI lewat kata "ai", "claude", "gpt", "gemini", atau "muse". Pelajari membuka halaman docs `/docs/ai`. Akun admin bersama tidak melihat entri ini. Tidak ada migrasi atau perubahan server.
- **Halaman depan dan docs Space** (#136): yang belum masuk dan membuka Space di web kini disambut halaman depan yang menjelaskan Space, dengan gambar aplikasi sungguhan, "Pilih peranmu", Hubungkan AI, yang baru, pertanyaan umum, dan cara memasang di Windows, web, dan HP. Anggota yang sudah masuk tetap langsung masuk ke aplikasi di alamat yang sama, tanpa berkedip. Docs baru di `/docs`: 24 halaman (mulai, panduan per peran, fitur, Hubungkan AI, pertanyaan umum) dengan pencarian Ctrl K, terang dan gelap, di HP maupun laptop. Bookmark, PWA, tautan `/t/…` dan `/r/…`, tautan lama `/#/…`, `/masuk`, `/oauth/*`, `/developers` dan `/unduh/windows` tidak berubah. Halaman depan dan docs bisa diindeks mesin pencari (judul, deskripsi, gambar OG, sitemap, robots); aplikasi tidak. `SPACE_SITE_INDEX` baru (lihat `docs/operations/situs.md`). Tidak ada migrasi.
- **Gemini dikenali sebagai Gemini, dan Space tampil dengan logonya sendiri di AI** (#134): Gemini (Konektor kustom) mendaftar dengan nama "Google", sehingga halaman Izinkan menulis "Izinkan Google", huruf "GO" sebagai logo, dan "lewat Google". Kini Space mengenalinya dari alamat kembalinya (oauth-redirect.googleusercontent.com) dan menyebutnya Gemini, dengan bintang Gemini 2025 resmi, di halaman Izinkan, Pengaturan → Integrasi, pilihan Hubungkan AI (bukan lagi bintang ungu), Riwayat, dan catatan "lewat Gemini". Koneksi Gemini yang sudah ada ikut diganti namanya (migrasi 0053). Space kini punya favicon sendiri dan mengirim ikon kubus Space ke AI (MCP serverInfo dan metadata OAuth), jadi dialog "Simpan aplikasi kustom" Gemini tidak lagi menampilkan logo HIMASIF. Di halaman Izinkan, baris "Menyiapkan" kini mengikuti setelan "Selalu minta persetujuanku di Space": tanpa setelan itu, persetujuan diberikan di chat AI; setelan itu ikut terbawa saat AI yang sama disambungkan lagi.
- **Integrasi menampilkan AI yang tersambung di luar Space dengan sendirinya** (#133): AI yang kamu hubungkan langsung dari ChatGPT, Claude, atau AI lain (Izinkan OAuth), atau yang diputus dari AI-nya atau dari perangkat lain, kini langsung muncul atau hilang di Pengaturan › Integrasi tanpa perlu membuka Hubungkan AI. Daftarnya dimuat ulang lewat pembaruan langsung yang sama dengan data lain, saat halaman Integrasi dibuka lagi, dan saat jendela atau tab kembali ke depan. Ace mengabari di semua perangkatmu, "ChatGPT terhubung ke Space" atau "ChatGPT diputus dari Space" (di web sebagai toast). Untuk pengembang: migrasi `0054` memicu notifikasi saat koneksi AI dibuat atau diakhiri (bukan saat sekadar dipakai), dan aliran `/api/realtime` mengirim event baru `ai` hanya ke pemilik koneksi; klien lama mengabaikannya.
- **Tepi pulau Ace bersih** (#127c): garis gelap tipis di sekeliling pulau Ace dan bahunya hilang, begitu pula kilatan hitam saat takik membuka dan menutup. Tepinya kini bersih di wallpaper terang maupun gelap, di skala 100–200%.
- **Pengetahuan HIMASIF diperbarui, dan BPH diminta mengisi nama jargon kepengurusan** (#132): isi awal Pengetahuan ditulis ulang dari jawaban owner: Fasilkom UNEJ, pembina 2026, visi-misi, kontak (tanpa nomor CP lama; kontak pengembang IG @tiyoouw), nama jargon sebagai pengganti "kabinet", satu kadiv per divisi, bagian **Proker** 2025/2026 dengan kepanjangan dan divisinya, arti mankep, catatan bahwa aturan Medhum bisa berubah dengan SOP baru, siapa yang membaca Refleksi, dan bagian baru **Sumber dan kesegaran** (himasif.id diperbarui Mediatek tiap tahun; Pengetahuan yang dipakai bila berbeda). Halaman yang belum pernah disunting mendapat isi baru sekali sebagai versi berikutnya; halaman yang sudah disunting BPH/kadiv tidak ditimpa. Setiap periode kini punya **nama jargon** opsional: selama kosong, Untukku menanyakannya ke anggota BPH (bisa "Nanti saja", muncul lagi setelah 5 hari), dan BPH bisa mengubahnya kapan saja di Pengetahuan HIMASIF. Setelah diisi, Pengetahuan dan brief untuk AI menyebut "HIMASIF <jargon> 2026/2027". Migrasi `0052` (aditif); endpoint baru `PUT /api/periods/{id}/jargon`; `Period.jargon` dan `Knowledge.board` aditif.
- **AI yang tersambung kini tahu kapan harus proaktif, tanpa diatur** (#131): setiap koneksi AI (Muse, ChatGPT, Claude, …) menerima **brief untuk AI** sejak tersambung: ringkasannya ada di `instructions` MCP, isi lengkapnya di resource baru `himasif://brief` (juga alat `baca_brief` dan `GET /api/ai/v1/brief`). Brief dibuat Space dari peranmu (anggota, kadiv/45/pendamping, BPH pemantau), alat yang bisa dipakai koneksi itu, dan saklar "Selalu minta persetujuanku di Space": yang perlu dipantau (tenggat terdekat, Pengingat terlambat, rapat tanpa notulen, putaran refleksi, anggota yang belum setor, bukti menunggu tinjauan, ringkasan divisi), ritme cek yang disarankan, cara persetujuan, serta bahasa dan nada. Brief berversi dan ikut berubah sendiri saat fitur Space berubah; AI menawarkan setelan proaktif sekali dan memasangnya hanya setelah kamu setuju. Draf AI tidak lagi menyebut tautan Setuju di teksnya saat persetujuan di chat (cukup jawab ya di chat); bila saklar "Selalu minta persetujuanku di Space" menyala, alat `siapkan_*` mengatakannya dan `jalankan_draf` tidak ditawarkan. Tidak ada migrasi.
- **Takik pulau Ace mulus dan tidak berkedip** (#127b): bahu cekung di kiri-kanan takik kini menyatu dengan badannya sebagai satu bentuk, tanpa garis sambungan, di skala 100–200%, juga saat membuka dan menutup. Takik juga tidak lagi berkedip saat beranimasi, mengintip, atau saat Ace capek.
- **Halaman Masuk dan Izinkan AI berwajah Space** (#129, opsi A kanvas `790be34add11`): `/masuk`, halaman Izinkan AI, halaman galat sambungan AI, dan halaman "Mengirimmu kembali ke …" kini memakai logo Space (bukan logo HIMASIF), pola sarang dan pulau Ace seperti pintu masuk aplikasi (tanpa pita yang terpotong), warna serta huruf IBM Plex aplikasi, terang atau gelap mengikuti perangkat, dan tautan tidak lagi biru. Halaman Izinkan meringkas izin dalam tiga baris (Membaca, Menyiapkan yang kamu setujui dulu, Menulis atas namamu); daftar lengkap dengan sakelar per izin dan per kelompok ada di "Lihat semua izin", yang di HP terbuka sebagai lembar dari bawah. Menekan Masuk, Izinkan atau Tolak memutar tombol dan pulau Ace, dan bila luring, diblokir browser, atau Space belum menjawab, pesannya muncul di bawah layar. Halaman galat menyebut masalahnya dengan bahasa biasa, dengan detail untuk pengembang yang bisa disalin. Semua tetap berjalan tanpa JavaScript. Tidak ada migrasi.
- **ChatGPT bisa terhubung lewat Izinkan, dan tombol Izinkan/Tolak tidak lagi diam** (#128): Space kini menerima dokumen metadata klien ChatGPT (`https://chatgpt.com/oauth/client.json`), yang memilih `private_key_jwt` tetapi juga mendukung klien publik; sebelumnya ChatGPT berhenti di "AI ini belum dikenal Space". Bila dokumen sebuah AI tetap ditolak, halamannya kini menyebut alasannya. Di halaman Izinkan, menekan Izinkan atau Tolak sekarang membuka halaman "Mengirimmu kembali ke …" yang berpindah sendiri ke AI-mu (dengan tombol "Lanjut ke …" bila tidak). Dulu Chrome memblokir perpindahan itu diam-diam saat alamat kembali AI meneruskan ke alamat lain (Muse: agent.meta.ai ke muse.ai), sehingga tab hanya berputar. Tombol menampilkan "Mengizinkan…"/"Menolak…", dan halaman memberi pesan bila tidak ada izin dicentang, saat luring, bila browser memblokir, atau bila Space belum menjawab. Email "Masuk sebagai" tidak lagi berubah menjadi "[email protected]" di balik Cloudflare. Tidak ada migrasi.
- **Refleksi: alat pengelola dan form Buka putaran bergaya opsi B**: Rekap sudah/belum dan Baca refleksi kini tombol pil yang menyala saat terbuka; Perpanjang 3 hari dan Tutup sekarang (merah) berada di sisi kanan dengan tenggat saat ini. **Buka putaran** menjadi kartu form: pilih putaran (awal setelah mankep dibagikan, akhir menjelang tutup periode; yang sudah dibuka tampil nonaktif), tenggat lewat kolom tanggal dan jam yang sama dengan form lain (pemilih jam bawaan browser di web), dengan pilihan cepat 3, 7, dan 14 hari, serta ringkasan sebelum tombol; judul kartunya kini "Putaran baru". Di HP alat putaran bertumpuk selebar layar. Tenggat yang sudah lewat atau lebih dari 3 bulan diberi tahu sebelum dikirim. Aturan dan izin tidak berubah (pendamping kadiv tetap tidak membaca refleksi). Tidak ada migrasi atau perubahan server.
- **Pulau Ace v3 di Windows** (#127): pulau Ace kini menempel di tepi atas layar sebagai takik. Dibuka, isinya carousel tiga widget: **Musik** (dari Spotify, Chrome, dan pemutar lain yang dikenal Windows), **Aksi cepat** (Tugas baru, Kirim ping, Pengingat, Untukku, dan Senyapkan 1 jam), dan **Hari ini** (yang tersisa dan yang lewat tenggat di Untukku). Aksi Muse yang baru dilakukan muncul sebentar dengan tombol Batalkan. Sinkronisasi dan unggahan yang berjalan juga tampil di takik. Pengaturan › Notifikasi dan pulau Ace kini punya pilihan "Saat disembunyikan": mata Ace mengintip (bawaan), garis tipis, atau tidak disembunyikan (dengan jam). Di HP pulau Ace tetap berupa bilah bawah. Tidak ada lirik dan tidak ada migrasi. Rincian: `docs/handoff/pulau-ace-v3-127.md`.
- **Space memakai MyGo v0.11.1** (#126, dari v0.7.1): di aplikasi Windows menggambar lebih ringan, dan layar sentuh Windows bisa digulir dengan jari. Di web HP, geser dan lempar daftar kini ditangani MyGo sendiri, bukan lagi skrip halaman. Dialog, menu, toast dan baris kini pergi sedikit lebih cepat daripada datangnya. Kolom cari terbaca sebagai kotak pencarian oleh pembaca layar, dan tombol hapus diberi cincin fokus merah. Tampilan selain itu tidak berubah. Untuk pengembang: empat tambalan Space dihapus (`TOUCH_PAN` di `patch_web_index.py`, `HoldTouchPan`, arah lubang logo yang kini memakai `FillRule(EvenOdd)`, dan satu kurva untuk masuk/keluar). Wasm brotli bertambah 322 KB (+5%), dan index.html berkurang 3 KB. Tidak ada migrasi. Rincian: `docs/handoff/mygo-0-11-126.md`.
- Integrasi AI: aksi AI untuk orang lain (tugas, Ping, ACC/revisi, setor bukti) cukup disetujui di chat AI-mu. AI meringkas dan bertanya "Lanjut?", lalu menjalankannya setelah kamu bilang ya. Semuanya tercatat di kartu "Baru dilakukan Muse" di Untukku (6 jam) dan di Pengaturan › Integrasi › Riwayat, dan bisa dibatalkan dari sana. Ping yang sudah terkirim tidak bisa ditarik. Saklar baru per koneksi: "Selalu minta persetujuanku di Space". Batas per aksi: 30 tugas, 30 penerima Ping. "Sambungkan AI-mu" sekarang "Hubungkan AI" (#125)
- **Space web tidak minta masuk lagi tiap kali dibuka, dan pengelola kata sandi browser mengenali halaman masuk** (#124): sesi web sekarang disimpan di cookie server (HttpOnly, Secure, SameSite=Lax) selama 30 hari. Masa berlakunya diperpanjang selama Space dipakai, dan sesinya bisa dicabut dari server. Kamu tetap masuk di tab baru, setelah browser ditutup, dan di aplikasi PWA. Sebelumnya token disimpan di sessionStorage tab sehingga hilang begitu tab ditutup. Masuk di web kini lewat halaman `/masuk`, formulir HTML biasa, jadi Chrome dan pengelola kata sandi lain bisa menyimpan dan mengisi kata sandi. **Keluar** mengakhiri sesi di server dan menghapus cookie; saat luring, Keluar menunggu koneksi alih-alih tampak berhasil. Aplikasi desktop tidak berubah, karena tokennya memang tersimpan di Windows Credential Manager. Untuk pengembang: permintaan yang mengubah data lewat cookie wajib membawa header `X-Space-Request: 1` dan berasal dari origin yang sama; ada endpoint baru `POST /api/auth/web-session` dan halaman `GET/POST /masuk`. Tidak ada migrasi.
- **Hubungkan AI** menggantikan **Buat token** di Pengaturan › Integrasi (#123). Pilih AI-mu dulu (Muse, Claude, ChatGPT, Gemini, Lainnya, dengan logonya). Muse, Claude, ChatGPT, dan Gemini tersambung **lewat Izinkan, tanpa key**: Muse mendapat prompt OAuth siap salin, sedangkan Claude, ChatGPT, dan Gemini mendapat alamat server dan langkah connector. Setelah kamu menekan Izinkan di halaman Space, dialog berubah sendiri menjadi "Terhubung". Untuk Lainnya, atau lewat tautan "AI-ku tidak mendukung Izinkan", jalurnya memakai **API key** dengan urutan: pilih izin, salin prompt dulu, lalu salin key (hanya tampil sekali). Prompt tidak lagi menyebut User-Agent atau Cloudflare 1010. Panduan baru: "Menghubungkan AI-mu ke Space".
- Web: **hanya satu layar muat** (#123). Layar muat Sarang tetap tampil sambil Space menyambung dan memuat halaman pertama, lalu memudar ke isinya. Sebelumnya, setelah layar muat itu masih ada layar kerangka abu-abu kedua.
- **List hari-H kini jenis catatan, bukan halaman sendiri** (#121): entri sidebar dan halaman "List hari-H" dihapus. List dibuat lewat **Buat catatan** dengan jenis List hari-H (pilih proker, bisa salin dari acara sebelumnya) atau **+ List hari-H** di halaman proker. Di dalam catatannya, Persiapan dan Beres-beres pulang tampil seperti checklist Catatan dengan kolom jumlah, milik, PJ, dan siapa yang mencentang beserta jamnya; tombol **Mode hari-H** membuka mode layar penuh. Tulisan dan checklist biasa tetap bisa diketik di bawahnya. Tautan lama `/hari-h` membuka Catatan divisimu yang tersaring List hari-H. Untuk pengembang: respons list hari-H menyertakan `noteId` (aditif).
- Pemilih jam: dialog tanggal dan jam (Mulai rapat, Waktu pengingat, Jadwal dan tenggat tugas, Jadwal posting Medhum, jam selesai rapat) kini punya satu kolom jam saja, bukan lagi kotak teks, 24 tombol jam, tombol menit, dan slider. Ketik `1020` jadi `10.20`; panah ▲▼ dan tombol Atas/Bawah menggeser 5 menit. Di web, tombol jam membuka pemilih jam bawaan browser; di HP, kolom jamnya langsung membuka roda iOS atau jam Android. Kalender, Hari ini, Tanpa jam, dan Selesai tetap ada. (#122)
- **Pendamping kadiv menyunting Pengetahuan HIMASIF dan menerima Ping pemantau BPH** (#121): Pendamping kini bisa menyunting Pengetahuan HIMASIF dan memutuskan usulan AI seperti kadiv, dan BPH pemantau bisa mengirim Ping ke kadiv dan pendamping divisi. Membagikan catatan secara publik dan mengatur SOP tetap hanya kadiv.
- Integrasi AI: Muse kini tampil dengan logonya sendiri (goresan "M" biru) menggantikan monogram "MU", di halaman Izinkan OAuth, dialog Buat token, dan daftar Terhubung. Di tema gelap logonya digambar dengan biru yang lebih terang agar tetap terbaca. (#120)
- **Pendamping kadiv setara kadiv untuk operasional** (#120): Pendamping kini bisa membuat dan mengelola proker, menyetujui setoran sendiri seperti kadiv, dan ikut menerima pengingat notulen di langkah kadiv, selain tugas, tenggat, Ping, dan tinjauan yang sudah ada. Satu divisi boleh punya lebih dari satu Pendamping. Role, akses, undangan, 45, dan bot WhatsApp tetap hanya kadiv. Keterangan Pendamping di Ubah akses dan kartu Kewenangan role ikut diperbarui.
- **Izin AI langsung tercentang sesuai peranmu** (#119): di halaman Izinkan OAuth dan dialog Buat token, semua izin yang berlaku untuk peranmu langsung tercentang, ada tombol Pilih semua / Kosongkan, dan izin yang tidak berlaku tampil nonaktif dengan alasannya. Izin tugas, Ping, dan tinjauan mengikuti hak yang sama dengan di app (kadiv, 45, pendamping, dan peran kustom seperti Bendahara); membaca refleksi tetap untuk Kaderisasi, BPH, dan kadiv. Bila AI meminta izin lebih sedikit, hanya itu yang tercentang dan sisanya bisa ditambah.
- **AI yang tersambung lewat OAuth mendapat pilihan izin lengkap** (#117, #118): AI yang membuka `/mcp` dengan GET tanpa token (Muse) kini diarahkan ke halaman Izinkan, dan tantangan `WWW-Authenticate` menyebut semua izin yang tersedia, bukan hanya tiga. Di halaman Izinkan anggota tetap memilih izin mana yang diberikan.
- **Sambungkan ke AI** (#110): di **Pengaturan › Integrasi** anggota bisa membuat token pribadi untuk AI-nya (Muse, ChatGPT, Claude), memilih izin (baca/ubah Pengingat, baca tugasku) dan masa berlaku, lalu memutusnya kapan saja; token juga berhenti saat kata sandi diganti. AI itu bisa membuat Pengingat pribadi (satu atau sampai 20 sekaligus, mis. dari foto jadwal, tanpa dobel saat dikirim ulang), mendaftar yang akan datang untuk ringkasan harian, menandai selesai, mengganti waktunya, dan membaca tugas yang dipegang; perubahannya tercatat "lewat <nama AI>". Pengingat kini bisa masuk **daftar** (mis. "Tugas besar") dan bisa **tanpa waktu**. Untuk pengembang: server MCP di `/mcp`, REST di `/api/ai/v1`, dokumentasi di `/developers` (OpenAPI dan `llms.txt`); alamat OAuth yang belum ada menjawab 404 JSON, bukan halaman Space. Penolakan token AI kini menyebut alasannya (`token_revoked`, `token_expired`, `token_unknown`, `scope_missing`, …) dalam pesan yang bisa diteruskan AI ke anggota; token juga diterima lewat `X-API-Key` atau tertempel dengan "Bearer" ganda; `/developers` menjelaskan 403 Cloudflare error 1010 (User-Agent bawaan pustaka). Riwayat pengingat menyebut perubahan oleh AI, mis. "Pengingat dibuat lewat Muse".
- **AI yang tersambung kini mengerti HIMASIF dan Space** (#112): saat tersambung lewat MCP, AI menerima penjelasan singkat (apa itu HIMASIF dan Space, peran, aturan, kapan proaktif) dan bisa membaca **himasif://aku** (nama, peran, divisi, rapat yang baru selesai dan minggu ini, tenggat terdekat, Pengingat aktif) serta **Pengetahuan HIMASIF**. Ada prompt siap pakai (kenali aku, ringkasan hari ini, setelah rapat, menjelang hari H, refleksi, perbaiki pengetahuan). Sebelum menyimpan sesuatu yang dibaca orang lain, AI wajib menyebut siapa yang akan membacanya dan menunggu persetujuanmu.
- **Pengaturan › Pengetahuan HIMASIF**: halaman pengetahuan organisasi untuk semua pengurus. BPH dan kadiv menyuntingnya, setiap simpanan jadi versi baru di riwayat (bisa dipulihkan), dan usulan perbaikan dari AI menunggu **Terima** atau **Tolak** mereka. Isi awal diambil dari dokumen Space dan himasif.id; yang belum pasti ditandai "(perlu verifikasi)".
- **Pengaturan › Kebutuhan AI** (admin, BPH, kadiv): hal yang diminta anggota lewat AI tetapi belum bisa dilakukan Space, dan alat yang gagal dipanggil AI, dikelompokkan per pola dengan jumlah orang, tanpa nama; ringkasannya dikirim ke email admin tiap Senin 07.00 WIB.
- Untuk pengembang: `server/discover` (MCP 2026-07-28), `resources/*`, `prompts/*`, alat `siapa_aku`, `baca_pengetahuan`, `usulkan_pengetahuan`, `catat_kebutuhan`; izin baru `knowledge:read` dan `knowledge:propose` (token baru membawanya); REST `/api/ai/v1/aku`, `/pengetahuan`, `/pengetahuan/usulan`, `/kebutuhan`. Migrasi 0046.
- **Draf AI dan konfirmasi di Space** (#115): AI yang tersambung tidak lagi bisa langsung bertindak atas orang lain. Membuat tugas untuk anggota, Ping, ACC atau minta revisi, dan setor bukti kini disiapkan sebagai **draf** (berlaku 24 jam) dengan pratinjau; AI mendapat tautan `/k/…` yang dibuka pemilik akun di Space-nya sendiri (masuk dengan akun Space, bukan token AI) untuk menekan **Setuju** atau **Tolak**. Konfirmasi tidak pernah lewat chat. Draf yang menunggu juga tampil di **Untukku** sebagai "Menunggu konfirmasimu", dan aksinya tercatat sebagai aksi pemilik akun "dikonfirmasi dari draf Muse". Paket kadiv untuk AI: impor sampai 30 tugas dari screenshot spreadsheet (baris dengan PIC tidak ditemukan atau ambigu, tanggal salah atau board tanpa hak ditandai dan dilewati; anggota biasa tidak bisa mengimpor), Ping ke anggota, rekap setoran per orang, daftar bukti yang perlu ditinjau, ACC/revisi, setor bukti untuk tugas sendiri (tautan, catatan, atau satu foto lewat tautan unggah sekali pakai 30 menit, ≤ 5 MB), dan ringkasan progres untuk BPH pemantau. Izin token baru: `tasks:write`, `tasks:review`, `tasks:evidence`, `ping:send`, `members:read`, `monitor:read`.
- **Refleksi periode:** Divisi Kaderisasi atau BPH membuka putaran refleksi awal (setelah mankep dibagikan) dan akhir periode dengan tenggat dan pertanyaan tetap yang diatur Kaderisasi. Anggota mengisi di halaman Refleksi (tidak anonim; dibaca Kaderisasi, kadiv divisinya, dan BPH) dan bisa mengubahnya selama putaran terbuka; salinannya tersimpan sebagai catatan privat berjenis Refleksi. Pengingat dikirim saat putaran dibuka dan sehari sebelum tenggat ke yang belum mengisi; Kaderisasi dan BPH melihat rekap siapa sudah/belum.
- **List hari-H:** checklist acara per divisi dengan bagian Persiapan dan Beres-beres pulang (jumlah, milik siapa, PJ/pembawa, siapa dan kapan mencentang), tampil juga sebagai catatan berjenis List hari-H, dicentang bersama dari HP, bisa disalin dari acara sebelumnya; centang saat Luring masuk antrean dan dikirim saat Terhubung.
- **Integrasi AI:** tool `isi_refleksi`, `putaran_refleksi_aktif`, `baca_refleksi` (izin `reflections:write`/`reflections:read`) serta `buat_list_hari_h`, `tambah_item_list`, `centang_item`, `lihat_list` (izin `notes:read`/`notes:write`).
- Tab **Proker** di Space divisi: daftar proker periode, halaman proker (catatan utama, rapat/eval berurutan dengan status notulen, list hari-H, tim), "Buat proker" untuk kadiv, dan "Urus notulen" yang menampilkan rantai pengingat H+1/H+2/H+3. Form rapat bisa memilih proker dan notulen. Proker juga bisa dicari lewat Ctrl K.
- Catatan: chip jenis dengan jumlah (Semua, Pribadi, Proker, Rapat/Notulensi, List hari-H, Refleksi, Tanpa jenis) dan pilihan proker; **Sampah** di bawah daftar dengan Pulihkan; perubahan AI di Riwayat bisa dibatalkan dengan **Batalkan**, dan blok "oleh <AI>" menampilkan jamnya.
- Pengetahuan HIMASIF: usulan AI tampil di panel samping (desktop) atau sebagai tumpukan kartu satu per satu (HP), dengan beda baris yang ditambah/dihapus terhadap bagian yang ada sekarang, lalu Setujui atau Tolak.
- HP: lembar Ace menampilkan kabar "Notulen … belum diisi" dari rantai pengingat, dengan tombol Isi notulen yang membuka rapatnya.
- **Mode hari-H**: list hari-H tampil layar penuh dan gelap untuk hari acara, dengan tab Persiapan/Beres-beres pulang, centang bersama (siapa dan jam), urutan "Punyamu dulu", saringan PJ-ku, antrean saat Luring, tambah item cepat, dan "Salin list dari acara sebelumnya". Halaman proker menautkan list hari-H proker itu.
- Refleksi: satu pertanyaan per langkah di bawah kotak "Yang membaca jawabanmu" (Divisi Kaderisasi, kadiv divisimu, BPH); rekap menampilkan jumlah yang sudah mengisi dan kartu per divisi, dengan daftar sudah/belum.
- **Catatan berjenis dan proker** (#113): Catatan: jenis catatan (Pribadi, Proker, Rapat/Notulensi, List hari-H, Refleksi), visibilitas Pribadi / Hanya divisi ini / Semua pengurus, dan saringan per jenis dan per proker. "Publik lewat tautan" tetap ada. Proker: kadiv membuat proker (nama, divisi penyelenggara, ketua) dan catatan utamanya langsung dibuat. Rapat atau eval proker mendapat catatan sendiri; notulennya dipilih per rapat dan boleh siapa saja dari pengurus periode itu. Pengingat notulen: bila catatan rapat atau eval proker belum diisi, notulen diingatkan H+1, ketua proker H+2, dan kadiv H+3 (pukul 09.00), lewat perangkat dan WhatsApp. AI: alat MCP `buat_catatan`, `tambah_ke_catatan` (mis. "catatan proker ITC, bagian Eval TM 1"), `ubah_blok_catatan`, `hapus_catatan`, `cari_catatan`, `buat_proker` (kadiv) dan `daftar_proker`, dengan izin baru `notes:read` dan `notes:write`. Isi dari AI masuk sebagai blok baru bertanda "oleh <AI>", tidak menimpa tulisan orang, bisa dibatalkan dari riwayat, dan catatan yang dihapus masuk sampah dan bisa dipulihkan.
- Integrasi AI: sambungkan AI (Muse, ChatGPT, Claude) cukup dengan menekan **Izinkan** di Space, tanpa menyalin token (OAuth 2.1 sesuai spesifikasi MCP 2026-07-28: PKCE S256, DCR dan Client ID Metadata Document, refresh token dirotasi). Koneksinya tampil di Pengaturan → Integrasi dengan tombol Putuskan; token pribadi tetap bisa dipakai. (#111)
- **Buat token lewat dialog** (#110): di **Pengaturan › Integrasi** tombol **Buat token** membuka dialog empat langkah (lembar bawah di HP): pilih AI-mu (Muse, Claude, ChatGPT, Gemini, atau Lainnya, dengan logonya) dan izinnya, salin token (tombolnya berubah jadi "Tersalin"; token hanya tampil sekali), salin prompt yang tidak memuat token, lalu tunggu AI-nya tersambung. Tiap AI mendapat langkahnya sendiri: Muse prompt siap salin, Claude dan ChatGPT alamat server dan dua langkah connector, Lainnya alamat dan token. Bila dua menit belum ada kabar, Space menjelaskan 401, 403 dan Cloudflare 1010. Daftar **Terhubung** menunjukkan kapan AI terakhir memakai Space atau kapan ditolak dan sebabnya (mis. izin kurang), dengan tombol **Putuskan**.
- **Tampilan HP baru: pulau Ace** (#108, opsi B): di HP bilah bawah kini pulau hitam mengambang dengan Ace di tengah (Beranda, Untukku, Ace, Board, Menu). Ketuk Ace untuk kabar dan aksi cepat (Buat tugas, Kirim ping, Pengingat); lonceng tidak lagi tampil di HP, dan pesan singkat muncul dari atas pulau. Space di kiri atas berupa pil yang membuka lembar kartu Space per periode. Tab Space bergeser ke samping dan tab yang terbuka selalu terlihat. Board di HP memakai pemilih empat lajur dengan jumlah (Belum, Dikerjakan, Tinjauan, Selesai) dan chip Semua, Punyaku, Lewat tenggat, Filter. Konten (Medhum) di HP menampilkan satu bilah alur lima tahap; tahapnya jadi chip penyaring Daftar konten. Kabar Ace tidak lagi memotong jam dan "WhatsApp" di layar sempit.
- **Pengaturan › Tampilan dan tema › Tata letak**: **Otomatis** (bawaan: tampilan HP di bawah 768 px, kembali ke desktop mulai 800 px), **Selalu HP** (di layar lebar satu kolom 480 px di tengah), **Selalu desktop**; disimpan per perangkat.
- **Bisa dipasang sebagai aplikasi (PWA)**: web kini punya manifest, ikon layar utama, dan mode tanpa bilah browser; area aman (poni dan bilah home) dihormati saat terpasang. Kartu **Pasang Space** di Menu hanya tampil di browser.
- **Tabel Anggota rapi sejak bingkai pertama**: tombol "Lihat tugas" di tabel Anggota tidak lagi terpotong menjadi "Liha…" di 1440 px, dan tab Anggota langsung tampil sebagai tabel di layar lebar tanpa sekilas memakai tampilan kartu.
- **Pindah tab dan Space lebih mulus**: selagi data dimuat, Beranda, Board tugas, Anggota, Jobdesk dan Konten Medhum menampilkan kerangka (skeleton) sesuai bentuk halamannya, bukan halaman kosong. Kembali ke Space yang sudah dibuka langsung menampilkan tugas terakhirnya lalu diperbarui di belakang. Angka (jumlah anggota, kartu tahap Konten, hitungan Untukku) tidak lagi berkedip 0 sebelum dimuat. Pil "Tersinkron" kini diam di kanan header dengan lebar tetap. Di lebar 700–1100 px: filter role Panduan dan sub-tab Konten tetap satu baris dan bisa digeser, kartu tahap Konten ringkas, petunjuk "NIM ke email kampus" tidak lagi turun satu huruf per baris, dan tab Space yang aktif selalu terlihat.

## 1.0.7 — 2026-12-10 · Pintu masuk dan email Sarang, Ace di Windows, aksi baris rapi

- **Email bergaya Sarang**: undangan, verifikasi email, atur ulang kata sandi, verifikasi email pemulihan admin dan ringkasan mingguan BPH kini memakai desain B "Sarang": pita sarang lebah dengan pulau Ace yang membawa pesannya, kartu dengan rincian (divisi, sebagai, periode, berlaku sampai; waktu permintaan dan akun di atur ulang; angka dan tabel per divisi di ringkasan), tombol hitam seperti pulau, dan mode gelap. Setiap email punya bagian teks polos yang sama isinya. Gambarnya dilayani Space sendiri (`/mail/…`), tanpa font atau pelacak pihak ketiga. Tautan dan tokennya tidak berubah.
- **Ping di header muat di layar**: kotak Ping kini memakai popover bersama dan tidak lagi keluar dari tepi kiri layar; header memilih tata letaknya dari lebar sebenarnya (chip anggota dan Ping jadi ikon di 900–1100 px, dialog Ping di bawah 900 px, sheet dari bawah di HP). Sakelar WhatsApp, Pilih banyak dan Kirim tidak lagi bertabrakan, dan kolom cari nama berplaceholder Indonesia (bukan "Search").
- **Pengumuman tautan WhatsApp lebih jelas**: tombol di langkah "Anggota menautkan nomornya" kini **Salin pengumuman untuk grup divisi** dengan petunjuk "Tempel di grup divisi. Anggota menautkan lewat chat pribadi ke bot."; pesannya menyebut kode otomatis terkirim ke chat pribadi bot, bukan ke grup. Ace, checklist Siapkan divisi dan halaman Bot WhatsApp memakai kalimat yang sama.
- **Ace muncul di aplikasi Windows**: Ace tidak lagi bersembunyi saat desktop diklik atau saat Space baru menyala dari tray (desktop Windows dikira aplikasi layar penuh), dan tidak lagi diam di jam pertama setelah Windows baru dipasang atau diperbarui. Game layar penuh di monitor lain tidak lagi menyembunyikan Ace, dan pulau selalu ditaruh di dalam layar. Onboarding di desktop punya langkah **Aktifkan Ace di desktop** (nyalakan, Coba kabar, Coba lagi bila tidak muncul); Pengaturan › Perangkat ini punya **Ace tidak muncul? Coba lagi**. Log aplikasi desktop kini ditulis ke `%AppData%\himasif-space\device\space.log`.
- **Aksi baris rapi dan konsisten**: satu aturan untuk tombol di ujung baris di seluruh aplikasi: satu aksi jadi satu tombol di kolom kanan yang lebarnya tetap; lebih dari satu jadi aksi utama (mis. **Lihat**, **Ping**, **Kirim ulang**) plus menu **⋯** untuk sisanya (Ping kadiv, Ubah role & akses, Lihat tugas, Keluarkan…, Cabut undangan…), dengan sheet dari bawah di HP. Pemantauan › Ringkasan divisi kini tabel berkolom tetap (progres, beban berat, rapat terakhir, SOP sejajar di setiap baris; nama panjang dipotong dengan tooltip) dan jadi kartu di bawah 900 px. Ikut dirapikan: Rapat lintas divisi, Anggota (tabel, kartu HP, undangan tertunda), Organisasi › Kepengurusan (undangan) dan Pemantauan (izin, cabut lewat dialog konfirmasi), Belum dilihat di Ping, kartu Arsip, dan kolom status/waktu di Untukku.
- **Pintu masuk baru: Sarang**: layar sebelum Space terbuka kini memakai arah B pilihan pemilik (kanvas 50a3046c12de). Pola sarang lebah dari logo HIMASIF dan kubus Space di belakang, dan pulau Ace di tengah atas (di HP seperti Dynamic Island) yang menyapa, memuat, dan memberi tahu bila ada yang salah ("Kata sandinya belum cocok", "Istirahat sebentar, lalu coba lagi", "Akun ini sedang dinonaktifkan", "Sesimu berakhir, masuk lagi, ya"). Berlaku untuk layar pembuka web dan splash, Menyambungkan, Tidak ada koneksi, Masuk, Lupa kata sandi, Kata sandi baru, Buka tautan dari email, undangan (cek email, buat akun, email sudah punya akun, undangan tidak berlaku), verifikasi admin, tautan tidak berlaku lagi (kini dengan tombol **Minta tautan baru**), Belum ada Space, dan Keluar ("Kamu sudah keluar"). Kolom 44 px, Enter mengirim di setiap form, urutan fokus tetap; tanpa video dan blur, dan diam bila perangkat meminta gerak dikurangi. Alur dan aturan masuk tidak berubah.

## 1.0.6 — 2026-12-10 · Onboarding lebih jelas, jabatan BPH dan anggota di HP

Perbaikan dari demo onboarding 1.0.5: sambutan Ace selalu muncul, satu checklist kadiv, jabatan BPH tampil di mana-mana dan satu orang per jabatan, anggota di HP. Server, web dan aplikasi desktop berubah; tanpa migrasi, bridge WhatsApp tidak berubah.

- **Satu orang per jabatan BPH juga di Ubah akses**: Ketua Umum, Sekretaris atau Bendahara yang sudah dipegang anggota lain atau sedang diundang tidak bisa dicentang di Anggota › Ubah akses (menyebut siapa), dan server menolaknya (409), sama seperti form undangan.
- **Onboarding kadiv (hotfix A)**: kartu sambutan Ace kini selalu muncul saat pertama masuk (sebelumnya hilang bila daftar Space termuat setelah progres onboarding); kadiv punya satu checklist *Siapkan divisi* dengan bagian *Untuk akunmu* (notifikasi, profil, panduan serah terima, tur) menggantikan tiga kartu yang tumpang tindih; urutan langkahnya sama dengan Langkah penyiapan di Bot WhatsApp (bot, grup, pesan uji, WhatsApp-mu) dan banner langsung diperbarui setelah QR dipindai atau grup disimpan; **Tautkan** membuka tautan WhatsApp langsung di atas halaman dengan kode sudah dibuat; Tautkan WhatsApp langsung tercentang dan Ace bersorak "Divisi X siap" di banner dan checklist; tidak ada lagi "Grup Grup …"; di web Ace tidak lagi menyebut izin Windows.
- **Bot WhatsApp untuk anggota**: halaman Bot WhatsApp tidak lagi bilang "Bot belum terhubung" kepada anggota saat bot divisi sudah tersambung; statusnya kini dibaca dari status tautan anggota itu sendiri ("Bot divisi aktif").
- **Satu konfirmasi tautan WhatsApp**: kode tautan yang dikirim di chat pribadi kini dijawab satu pesan "Tertaut ✓" saja (bukan "Tertaut ✓" lalu "Terhubung ✓"); pesan uji pribadi hanya dikirim bila kodenya lewat grup. Begitu juga saat PINDAH.
- **Tur di HP**: langkah pertama tur di HP kini "Navigasi bawah" (bukan "Sidebar") dan menyebut Panduan ada di Lainnya; kartu tur pindah ke atas agar tidak menutupi navigasi bawah yang disorot.
- **Lainnya di HP**: kini berisi **Panduan**, **Ulangi tur** dan **Ulangi sambutan Ace** (dan Ubah profil), seperti menu profil di desktop.
- **Ulangi tur untuk admin dan Ulangi sambutan Ace**: akun admin organisasi kini punya Panduan di sidebar dan Ulangi tur (tur kadiv, atau tur peran yang dipilih di Panduan) untuk meninjau tur. Sambutan Ace bisa diulang dari menu profil, Lainnya dan Panduan.
- **Tautkan WhatsApp dari kartu Ace**: toast "Kode disalin." dan "WhatsApp tertaut." tidak lagi menutupi kartu Ace; tombol Salin berubah jadi "Disalin" dan kartu maju sendiri ke langkah berikutnya begitu WhatsApp tertaut.
- **Halaman undangan**: kini menyebut peran atau jabatan BPH yang diberikan ("Sebagai: Ketua Umum"), seperti emailnya; tombol utama (Kirim verifikasi email, Buat akun dan terima undangan, Terima undangan) tampil sebagai tombol utama dan ikon email tidak lagi berupa ikon grid.
- **Organisasi di HP**: tab Organisasi kini terlipat ke baris berikutnya sehingga Serah terima dan Pemantauan terlihat.
- **Jabatan BPH dan undangan admin (hotfix 1.0.6, temuan demo onboarding 1.0.5 #3, #4, #18–#20)**: jabatan BPH kini tampil di mana pun perannya tampil: sidebar ("Ketua Umum · BPH", "Sekretaris · BPH"), pemilih Space, kartu Ace ("Kamu Ketua Umum BPH!", chip jabatan, "Tur untuk Sekretaris") dan judul checklist Siapkan divisi; Kewenangan role menjelaskan Ketua Umum, Sekretaris dan Bendahara (bukan "."); jumlah dan avatar anggota di header BPH serta Beban kerja hanya memuat anggota BPH (bukan kadiv divisi lain), sama dengan tab Anggota. Di Organisasi › Kadiv, setelah Kirim undangan muncul konfirmasi dan toast, jabatan kembali ke Anggota, dan undangan tertunda tampil di Kepengurusan dengan **Kirim ulang** dan **Cabut**; jabatan yang sudah dipegang atau sedang diundang tidak bisa dipilih lagi, dan server menolak undangan Ketua Umum/Sekretaris/Bendahara kedua (409). Tab Organisasi membungkus di HP, dan teks kaki tidak lagi menyebut "email kampus" untuk email lain. Server, web dan desktop berubah; tanpa migrasi.

## 1.0.5 — 2026-12-09 · Batch 2 audit UI/UX: satu pola

Satu pola untuk seluruh aplikasi: satu dialog konfirmasi (termasuk Lepas tautan WhatsApp), satu toast, satu sheet buat/ubah, empty/error state dan error di bawah kolom; ditambah **Tarik kembali** hasil sebelum ditinjau, satu format tanggal dan jam 24 jam, pesan izin yang menyebut siapa yang bisa, dan satu glosarium istilah. Server, web dan aplikasi desktop berubah (endpoint baru `POST /api/tasks/{id}/evidence/{evidenceId}/withdraw`); tanpa migrasi, bridge WhatsApp tidak berubah.

- **Error validasi di bawah kolomnya**: Tugas baru yang disimpan kosong menandai semua kolom yang salah sekaligus (judul, hasil yang diharapkan, PJ, tenggat di Jadwal) dengan nama kolomnya, dan errornya hilang begitu kolom dibetulkan; error form tidak lagi bocor ke Board di belakang sheet. Form akun undangan juga menandai nama, kata sandi dan ulangan kata sandi sekaligus di bawah kolomnya, dengan petunjuk "Minimal 10 karakter." sejak awal. **Buat tugas** langsung membuka Tugas baru bila hanya satu Space yang bisa dibuatkan tugas, tanpa pemilih Space.
- **Satu sheet buat/ubah**: Pengingat baru / Ubah pengingat, konten Medhum, Role kustom, Ubah profil, Undang anggota dan Catatan baru kini terbuka di sheet yang sama dengan Tugas dan Rapat: di kanan halaman di desktop, layar penuh di HP, tombol utama selalu terlihat di kaki sheet, Ctrl+Enter menyimpan, dan Esc atau tombol tutup bertanya dulu bila ada isian yang belum disimpan. Undang anggota bukan lagi panel di atas tabel, dan Catatan baru bukan lagi popover yang tombolnya tersembunyi. Toast naik di atas kaki sheet agar tidak menutupi tombolnya.
- **Satu gaya toast, empty state dan error state**: toast kini muncul di bawah (kanan bawah di desktop, tengah bawah di HP) sehingga tidak menutupi kotak cari, tab atau tautan kembali, tampil 5 detik, dan menyebut apa yang terjadi ("Tugas dibuat: …", "Undangan dikirim ke …", "Catatan dibuat") tanpa "tersimpan di server"; panduan memakai ikon info, bukan centang. Daftar kosong memakai satu komponen (ikon, judul, penjelasan, satu aksi) dan tidak lagi tampil dua kali di Rapat dan Pengingat; gagal memuat (Pengingat, izin arsip) tampil sebagai error dengan tombol **Coba lagi**, bukan seperti daftar kosong.
- **Satu dialog konfirmasi untuk semua aksi**: Batalkan rapat, Batalkan tugas, Keluarkan anggota, Ganti 45, Tetapkan kadiv, Aktifkan periode, Cabut izin arsip, Ping ulang dan Lepas tautan WhatsApp kini bertanya lewat dialog yang sama di atas halaman: kiri selalu "Batal", kanan kata kerja dan objeknya ("Batalkan rapat", "Lepas tautan"); tidak ada lagi kartu konfirmasi yang disisipkan di atas halaman Organisasi, baris "Ya, kirim / Batal", atau tombol "Kembali" / "Batal keluarkan".
- **Satu glosarium untuk semua teks**: *Pengingat* untuk pengingat pribadi (bukan Reminder), *Ping* untuk mencolek anggota ("Ping: colek anggota di Space dan (opsional) WhatsApp"), *Wakil kadiv (45)* saat 45 pertama disebut (tur, checklist kadiv, Panduan, akses anggota), *tenggat* (Tenggat desain), *notulen*, *tindak lanjut*, *perintah bot*, *pulau Ace* (bukan Dynamic Island; "Coba Ace"), *Terhubung* / *Luring* / *Ada bentrok* di pil sinkron, *Space bersama*, *Broadcast masuk*. Tombol toast Windows: *Tandai dibaca* dan *Tunda 15 menit*. Nama menu Pengaturan sama dengan judul halamannya (Akun dan aplikasi, WhatsApp divisi, Sinkronisasi perangkat). Pesan bot "Terhubung ✓". Daftar ada di `internal/appui/glossary.go` dan dijaga tes.
- **Pesan izin menyebut siapa yang bisa dan ke siapa meminta**: satu helper (`authz.Denied`/`authz.Ask`) menulis kalimatnya dari aturan izin server, mis. "Hanya kadiv atau Wakil kadiv (45) divisi ini yang bisa menyambungkan bot. Minta izin ke kadiv divisimu." Organisasi dan Pemantauan yang tidak boleh dibuka kini menampilkan *Tidak punya akses* dengan judul halaman yang benar (bukan "Halaman tidak ditemukan"); admin di Pemantauan mendapat tombol **Atur izin pemantauan** ke Organisasi › Pemantauan. Tombol nonaktif memberi alasan saat diarahkan (Buat tugas untuk admin, Konten baru dan Simpan aturan jam di Medhum). Di HP, menu Lainnya tidak lagi menawarkan *Kirim ping* ke anggota biasa dan menulis "Siapa saja di divisimu" / "Tautkan WhatsApp-mu" untuk Anggota dan Bot WhatsApp; Bot WhatsApp yang belum tersambung tidak lagi menyuruh anggota "mulai dari langkah 1".
- **Satu format tanggal dan jam, input jam 24 jam**: semua tanggal dan jam lewat satu helper (`timeutil`: `Clock`, `ShortDate`, `LongDate`, `DateClock`, `Full`, `DayTitle`, `ClockRange`, `Relative`), WIB, bulan Indonesia, jam bertitik: "Rab, 9 Des · 07.00" di daftar dan kartu, "9 Des 2026 · 07.00 WIB" di detail, email dan WA; tanpa tanggal ISO (Organisasi, laporan SOP, tenggat tanpa jam) dan tanpa font monospace untuk tanggal (Jobdesk saya, Aktivitas WhatsApp, riwayat Pengingat). Jam diisi 24 jam di semua form ("16.30"; titik dua tetap dibaca): jam analog AM/PM di Jadwal tugas, Pengingat dan aturan jam Medhum diganti pilihan jam 00–23, menit per 15 dan geser menit. Header kalender "Sen Sel Rab Kam Jum Sab Min".
- **Tarik kembali hasil sebelum ditinjau**: selama kadiv belum meninjau, yang menyerahkan hasil (atau PJ tugas) bisa menekan **Tarik kembali** di kotak *Menunggu tinjauan kadiv* pada detail tugas. Setelah satu konfirmasi, tugas kembali ke *Dikerjakan*, berkasnya tetap di tugas dan bisa diserahkan lagi, dan notifikasi "perlu tinjauan" yang belum dibaca kadiv hilang. Hasil yang sudah ditinjau tidak bisa ditarik. Endpoint baru `POST /api/tasks/{id}/evidence/{evidenceId}/withdraw`; tanpa migrasi.

## 1.0.4 — 2026-12-09 · Onboarding dipandu Ace dan undangan dengan peran

Kadiv baru dipandu Ace menyiapkan divisinya (bot WhatsApp, grup, pesan uji, undang anggota), admin mengundang langsung sebagai Kadiv atau dengan jabatan BPH, dan Organisasi › Status divisi menunjukkan sejauh mana tiap divisi siap. Server, web dan aplikasi desktop berubah; migrasi aditif `0042` (peran di undangan) dan `0043` (pesan uji grup dan peringatan bot), bridge WhatsApp tidak berubah.

- **Undangan dengan peran: Kadiv dan jabatan BPH**: admin organisasi bisa mengundang seseorang langsung sebagai **Kadiv** divisi mana pun; saat diterima berlaku aturan Organisasi › Kadiv (ditolak bila masih ada 45 aktif, kadiv lama jadi Anggota). Di BPH undangan bisa membawa jabatan **Ketua Umum** (kadiv BPH + izin pemantauan, hanya admin), **Sekretaris** atau **Bendahara** (admin atau kadiv BPH). Jabatan adalah role kustom BPH bernama sama, dibuat otomatis saat pertama dibutuhkan; Kadiv lain tetap hanya mengundang Anggota. Email undangan menyebut perannya; Kirim ulang dan Cabut tidak mengubahnya. Undangan yang dibuat sebelum pembaruan ini tetap menjadikan Anggota. Migrasi aditif `0042` (kolom `invitations.role`, `invitations.jabatan`).
- **Form undangan memilih role, jabatan BPH tampil di tabel**: di tab Anggota (dan di Organisasi › Kadiv, bagian *Undang pengurus*) admin memilih **Anggota** atau **Kadiv**; di BPH pilihannya **Ketua Umum / Sekretaris / Bendahara / Anggota BPH** (kadiv BPH tanpa Ketua Umum). Bila divisi sudah punya kadiv, form memperingatkan bahwa kadiv lama jadi Anggota. *Undangan tertunda* menulis role tiap undangan, *Kirim ulang* tetap memakai role itu, dan **Cabut** kini memakai dialog konfirmasi yang sama dengan aksi permanen lain. Tabel anggota BPH menulis jabatan (mis. "Ketua Umum", bukan "Kadiv") tanpa chip ganda.
- **Organisasi › Status divisi**: tab baru khusus admin berisi satu baris per divisi periode ini: kadiv (dan jabatannya di BPH), *Kadiv siap* (langkah wajib Siapkan divisi selesai), bot WhatsApp (Terhubung / Belum / Perlu pindai ulang), grup, *Pesan uji* (kapan pesan uji terkirim ke grup divisi), WA anggota tertaut (x/y), undangan tertunda dan diterima, serta *Langkah berikut* ("Tetapkan kadiv" membuka tab Kadiv). Hanya status: tanpa QR, nomor, atau ID grup. Di ponsel tiap divisi jadi kartu singkat; ada filter *Perlu perhatian*.
- **"Siapa yang bisa melihat" untuk NIM dan nomor WhatsApp**: form undangan, tabel anggota dan kartu *WhatsApp-mu* kini menulis siapa yang melihat data itu: NIM untuk anggota divisinya, admin organisasi dan BPH pemegang izin pemantauan (di undangan tertunda: kadiv dan admin); nomor WhatsApp hanya untuk pemiliknya, disamarkan; orang lain hanya melihat Tertaut/Belum.
- **Pergantian periode membawa pengaturan divisi**: begitu admin menulis periode penerus di Serah terima (atau mengaktifkannya), pengaturan bot WhatsApp (tanpa sesi/nomor; kadiv memindai QR lagi), grup tiap Space, role kustom termasuk jabatan BPH (tanpa pemegangnya), template catatan, dan jadwal pengingat ikut ke periode baru; menjalankannya lagi tidak membuat salinan ganda. Server juga punya pesan uji ke grup divisi dan peringatan saat bot divisi terputus (migrasi 0043).
- **Siapkan divisi dipandu Ace**: kadiv di periode berjalan mendapat lima langkah (WhatsApp-nya, bot divisi lewat QR, grup, pesan uji, undang anggota) dengan urutan bebas, sebagai banner di atas halaman dan daftar di Untukku dan Beranda. Ace menunjuk langkah berikutnya, merayakan tiap langkah selesai, dan mengingatkan di luar jam tenang. Langkah QR memuat peringatan risiko nomor pribadi (satu nomor per divisi, maksimal 4 perangkat tertaut) dan, di HP, ajakan membuka di laptop. Bot yang terputus memunculkan peringatan dengan tombol Pindai ulang; admin melihat bannernya. Anggota baru melewati tiga langkah: profil, tautkan WhatsApp, tur.

## 1.0.3 — 2026-12-09 · Batch 1 audit UI/UX

Perbaikan batch 1 audit UI/UX 1.0.1 dan opsi canvas yang dipilih owner (detail tugas satu sheet, Untukku Lewat tenggat / Minggu ini / Nanti, Urungkan + dialog untuk aksi permanen, presensi di halaman rapat). Server (presensi), web dan aplikasi desktop berubah; tanpa migrasi, bridge WhatsApp tidak berubah.

- **Hapus di detail tugas bisa diurungkan**: butir checklist dan berkas tugas yang dihapus langsung hilang dengan "Urungkan" selama 8 detik; ikon hapusnya tempat sampah, 44 px di HP.
- **Satu detail tugas di mana pun**: Board tugas, Untukku, Jobdesk saya, tautan kartu dan notifikasi membuka detail yang sama, sebagai panel di kanan (board tetap terlihat di kiri) atau satu layar penuh di HP. Namanya seragam (*Hasil yang diminta*, *Bukti pengerjaan*, *Checklist*, *Komentar dan aktivitas*, PJ, Tenggat, Label) dengan satu urutan status Belum mulai, Dikerjakan, Perlu tinjauan, Selesai. Setelah *Serahkan hasil*, PJ melihat *Menunggu tinjauan kadiv*, bukan *Selesai*; kadiv menemukan tombol tinjauannya di bagian atas. Kadiv mengganti PJ dan label langsung di kolomnya; aksi yang jarang dipakai pindah ke menu ⋯. Formulir bukti menulis "1 tautan siap diserahkan" sebelum dikirim.
- **Untukku menghitung semua tugas terbukamu**: halaman kini dikelompokkan *Lewat tenggat*, *Minggu ini* (hari ini sampai Minggu) dan *Nanti*. Tugas yang tenggatnya minggu depan atau tanpa tenggat tidak lagi hilang dari Untukku, dan hitungan *Tugas* serta *tugas nanti* ikut menghitungnya; kelompok kosong cukup ditulis satu kalimat. Tautan di bawahnya bernama *Jobdesk saya*, sama dengan halaman yang dibukanya.
- **Aksi berbahaya: Urungkan untuk hapus, satu dialog untuk yang permanen**: menghapus lampiran catatan atau reminder langsung menghilangkannya dengan pesan "… dihapus · Urungkan" selama 8 detik; Urungkan mengembalikannya tanpa menyentuh server, dan penghapusan baru dikirim setelah waktunya habis (atau saat keluar akun/menutup aplikasi). Tombol hapus kini berikon tempat sampah, × tinggal untuk "tutup". Aksi permanen (Tutup periode, Keluarkan anggota, Hapus catatan, Hapus template, Hapus role, Buang perubahan, buang antrean perangkat, Keluarkan akun bot, Hapus command) memakai satu dialog: judul, akibatnya, **Batal** dan satu tombol merah berkata kerja aksinya, dengan kontras terbaca di kedua tema (sebelumnya "Keluarkan anggota" putih di merah 2,21:1). **Tutup periode** pindah dari samping Buat periode ke **Zona bahaya** di bawah Organisasi › Periode dan baru aktif setelah label periode (mis. 2025/2026) diketik. Pesan gagal di toast kini berikon peringatan merah, bukan centang hijau ("Pengingat belum dibuat: …").
- **Rapat: presensi langsung setelah "Mulai rapat"**: Hadir tidak lagi ditolak dengan "Hadir bisa dicatat setelah rapat dimulai" padahal rapat sudah dimulai dengan tombol. Server kini mencatat Hadir tanpa jam datang sejak rapat dimulai lewat **Mulai rapat** (timer bersama) atau jam terjadwalnya lewat, mana yang lebih dulu, dan menolak sebelum keduanya dengan petunjuk. Mulai rapat langsung membuka Kehadiran ("Presensi dibuka"); tiap peserta punya tombol Hadir / Izin / Tidak hadir (44 px di ponsel) dan baris pesannya sendiri ("Tersimpan · 16.07", "Belum tersimpan: …"), sehingga pesan tidak lagi muncul di atas daftar dan menggeser baris.

- **Catatan baru langsung bisa ditulis**: pembuat catatan baru otomatis memegang editor tanpa menekan "Ambil editor" (hanya bila belum ada yang memegangnya; server tetap menolak mengambil kunci yang masih dipakai orang lain). Mengeklik isi catatan tanpa editor kini menampilkan satu baris "Ambil editor untuk menulis" dengan tombolnya, atau "… sedang mencatat" dengan Ambil alih editor, bukan diam saja.
- **Pengaturan langsung ke divisimu**: Pengaturan kini terbuka di "Profil dan keamanan", bukan halaman WhatsApp yang buntu. Halaman di bawah "Divisi …" (Identitas space, Tautan dan bot WhatsApp, Pengingat dan ping, Command bot, Aktivitas WhatsApp) memakai Space yang sedang terbuka, atau yang terakhir dibuka, atau divisi yang kamu kelola, sehingga kadiv dengan satu divisi tidak lagi diminta "Pilih Space".
- **Organisasi › Periode memperingatkan tanggal yang jauh**: periode terpilih, formulir periode baru dan konfirmasi aktivasi kini menampilkan "Periksa tanggal periode" bila periode baru mulai lebih dari sebulan lagi atau sudah berakhir lebih dari sebulan lalu, mis. "Periode aktif baru mulai 1 Des 2027, setahun lagi. Pastikan tanggalnya benar." Hanya peringatan; menyimpan dan mengaktifkan tetap bisa.
- **Target sentuh 44 px di ponsel**: di tata letak ponsel semua tombol, tombol ikon, kontrol segmen (Untukku, Agenda, Rapat), tautan, tombol lonceng, tombol "?" dan titik sinkron, chip catatan, "⋯" kartu board (sebelumnya 26×22) dan "Tambah tugas di …" kini minimal 44×44 px; tombol blok catatan yang tersembunyi tidak lagi menangkap ketukan. Desktop tidak berubah. Tes menyapu halaman utama ponsel dan gagal bila ada elemen yang bisa ditekan di bawah 44 px.
- **Aktivitas WhatsApp di ponsel memakai WIB**: waktu pengiriman di kartu ponsel kini ditulis "9 Des 08.52" dalam WIB seperti halaman lain, bukan zona perangkat dengan bulan berbahasa Inggris ("09 Dec 01.52"). Tes baru menjaga agar tidak ada lagi `.Local()` atau format bulan Inggris di tampilan.
- **Teks samar terbaca**: teks sekunder dan teks "samar" (label seksi, jam, kode tugas, petunjuk 11 px) kini mencapai kontras minimal 4,5:1 di latar, kartu dan baris yang di-hover pada tema gelap, terang dan semua palet (sebelumnya 2,3–3,7:1; teks sekunder tema terang di baris hover 4,2:1).
## 1.0.2 — 2026-12-09 · Perbaikan cepat undangan

- **Terima undangan tidak lagi berakhir di "Halaman tidak ditemukan"**: web menyimpan rute `#/undangan` di alamat setelah membaca tautannya, sehingga anggota baru yang selesai membuat akun mendarat di halaman yang tidak ada. Sesudah masuk, Space kini membuka Untukku; tautan undangan, pemulihan dan serah terima admin yang dibuka saat sudah masuk juga tampil di atas Untukku. Tautan undangan yang masih tertunda tetap berlaku. Hanya web dan server; aplikasi desktop tidak terdampak.

## 1.0.1 — 2026-12-09 · Perbaikan hari pertama

Perbaikan dari masukan owner di hari pertama `space.himasif.id`. Server, web dan aplikasi desktop berubah; tanpa migrasi basis data, bridge WhatsApp tidak berubah.

- **Web: layar muat seperti aplikasi desktop**: sejak halaman terbuka, web langsung menampilkan Ace (pil hitam bermata) yang memanjang jadi garis progres unduhan Space dengan persentasenya, menggantikan spinner abu-abu, lalu berganti mulus ke aplikasi. Mengikuti tema terang/gelap yang tersimpan dan pengaturan gerak dikurangi. Kunjungan berikutnya memakai cache browser: berkas WASM dan `wasm_exec.js` disimpan permanen (nama/versi berubah tiap rilis), halaman divalidasi ulang dengan `ETag`, dan server bisa mengirim salinan brotli bila build menyertakannya.
- **Waktu selalu WIB**: semua waktu kini tampil dalam zona periode (WIB, Asia/Jakarta) dengan nama bulan Indonesia, apa pun zona perangkat atau peramban: undangan tertunda ("berlaku hingga 16 Des 08.52", sebelumnya "16 Dec 01:52" dalam UTC di web), chip Tersinkron, jam di Anggota, Ping, lonceng, WhatsApp, pemantauan, Mode darurat dan pemeriksa pembaruan. Email undangan menulis "16 Des 2026 08.52 WIB". Balasan bot `!cek`, `!tugas`, `!hari` dan `!jadwal` menulis Deadline dan jam rapat sebagai "16 Des 2026 · 08.52 WIB" (sebelumnya `2026-12-16T01:52:00Z` atau `2026-12-16 08:52`). Jam tenang Ace mengikuti WIB.
- **Lihat kata sandi**: setiap kolom kata sandi (masuk, terima undangan, pulihkan akun, ubah kata sandi) punya tombol mata **Tampilkan kata sandi**/**Sembunyikan kata sandi**, bisa dijangkau dengan Tab dan tidak mengirim formulir. Kata sandi kembali tersembunyi saat sesi berganti atau alur akun ditutup.
- **Logo divisi**: sidebar, Space saya, Identitas space, Untukku dan judul tugas/rapat kini memakai logo asli tiap divisi, bukan kotak huruf; BPH memakai logo HIMASIF. Identitas space BPH sebelumnya menampilkan ikon pengganti (kisi) yang bergeser, bukan logo. Medhum, Space bersama dan bukan divisi, memakai tanda netral.
- **Pengaturan: satu kolom per halaman**: kolom tengah di Notifikasi dan Dynamic Island (berisi "Notifikasi browser", "Aplikasi desktop") dihapus. Navigasi kiri memilih halaman, halaman menampilkan bagiannya langsung bertumpuk; halaman panjang (4 bagian atau lebih, mis. perangkat Windows) diawali deretan lompatan ke bagian. "Cari pengaturan…" dan Ctrl K tetap membuka halaman dan menggulir ke bagiannya.
- **Tampilan responsif (360–1440 px)**: kartu "Belum ada tugas" di board tidak lagi memotong gambar kanbannya (Belum mulai / Dikerjakan / Perlu tinjauan / Selesai): kolom gambarnya menyusut dan namanya turun baris, dan di bawah 1180 px gambar pindah ke atas teks. Di ponsel dan layar sempit: baris pengaturan yang kontrolnya di bawah label tidak lagi menyisakan ruang kosong ±150 px (Pengingat dan ping, Pusat darurat), Command bot menaruh daftar perintah di atas editor, Aktivitas WhatsApp tampil sebagai kartu per pengiriman, dan kepala Reminder pribadi bertumpuk. Tes baru menyapu halaman utama di 360, 390, 768, 1024 dan 1440 px.

## 1.0.0 — 2026-12-08 · Rilis stabil pertama untuk pengurus 2026/2027

Gabungan 1.0.0-rc.2 dengan F0-16, PER-06, perbaikan bot WA dan tes. Server, web dan bridge WhatsApp (0.3.1) berubah; migrasi aditif `0041` (nomor `0040` tetap dipesan untuk F1-11) diterapkan otomatis saat server mulai. Untuk instans stabil `space.himasif.id` dengan DB baru periode 2026/2027. Kanal pembaruan `stable` dan rilis GitHub diterbitkan setelah owner menyetujui cutover.

- **Server: seed periode 2026/2027 (F0-16)**: `space-server seed` pada DB kosong kini membuat periode **2026/2027** (1 Des 2026 – 30 Nov 2027, aktif) beserta divisi dan Space-nya, untuk instans stabil. DB yang sudah punya periode (instans uji, hasil restore) tidak pernah diberi periode baru oleh seed. Log `seeded` menyebut `period`.
- **Bot WhatsApp: tidak lagi macet "reconnecting"**: sejak ±3 Des WhatsApp menolak versi WA Web bawaan Baileys 7.0.0-rc14 dengan kode 405, dan bridge mencoba ulang selamanya tanpa alasan. Bridge kini menanyakan versi WA Web terbaru ke `web.whatsapp.com` saat mulai dan setelah 405 (bisa dipatok dengan `SPACE_WA_WEB_VERSION`), dan setiap putus menulis kode dan alasannya di Status layanan. Hanya bridge yang berubah.
- **Teruskan ke periode baru (PER-06)**: kadiv/45 periode baru bisa meneruskan tugas yang belum selesai dari periode lama (juga sesudah ditutup) lewat tombol **Teruskan ke periode baru** di detail tugas: pilih Space dan PJ baru, Deadline bisa diganti. Tugas lanjutan mendapat nomor baru dan menulis "Diteruskan dari #T… (periode …)"; tugas lama tetap dengan PJ-nya, menulis "Diteruskan ke #T…", dan Reminder-nya berhenti. Admin organisasi juga bisa meneruskan tugas siapa pun. Tugas lama dibekukan (hanya baca) sejak diteruskan, walau periodenya masih aktif, dan tidak lagi dihitung sebagai tugas aktif di `!tugas`, `!pending`, `!rekap`, pemantauan, ringkasan mingguan, maupun tugas aktif anggota. Satu tugas hanya bisa diteruskan sekali. Migrasi `0041` (aditif).
- **Dokumen**: register keputusan mencatat jalur domain `space.himasif.id` yang dijalankan (Cloudflare for SaaS di `tiyoouw.my.id`, sementara 404 sampai instans stabil hidup).
- **Pengembang**: tes formulir Reminder tidak lagi bergantung pada bulan saat dijalankan (CI kembali hijau sejak Desember); ukur ulang RAM UI menuju 1.0.0 di `docs/handoff/pilot-044-quicknav-wa-ram.md`.

## 1.0.0-rc.2 — 2026-11-27 · Perbaikan dari QA rc.1 dan ACC bersama Medhum (pre-release)

Sepuluh temuan QA 1.0.0-rc.1 di `space.tiyoouw.app` dan F1-28 (ACC bersama). Server dan web berubah dengan migrasi aditif `0039` (diterapkan otomatis saat server mulai; rc.1 tetap bisa jalan di atasnya bila perlu rollback). Bridge WhatsApp tidak berubah. Dipasang di instans uji `space.tiyoouw.app`; kanal pembaruan desktop belum diterbitkan.

- **Medhum: ACC bersama desain (F1-28)**: tugas desain Medhum bisa di-ACC atau dimintai perbaikan oleh PJ Humas konten itu, pengelola Humas (kadiv/45) atau pengelola Mediatek (kadiv/45); PIC tidak bisa meng-ACC karyanya sendiri, juga bila ia kadiv. Satu ACC cukup. Jejaknya (siapa, sisi Humas/Mediatek, kapan) tampil di konten dan bukti, tercatat di riwayat dan audit. Konten baru bisa ditandai diposting setelah desainnya di-ACC. Kabar dua sisi: PJ Humas ikut dikabari saat desain diserahkan dan saat lewat Deadline, PIC dikabari saat ACC, minta perbaikan dan saat konten diposting. Migrasi `0039` (kolom baru, aditif). Broadcast yang membuat konten sendiri menyusul di 1.0.1.
- **Medhum: pratinjau parser lengkap**: "Lihat hasil parser" kini menampilkan semua yang terbaca: tanggal posting, Deadline desain H-2, PJ beserta nama panggilan, warna, DADAKAN dan nomor baris.
- **Medhum: tab Anggota**: tabel menyebut divisi yang ditampilkan, tombol Undang anggota, Role kustom dan Izin arsip memakai nama divisinya, dan orang lain di Medhum dari divisi lain tampil di bawah tabel, jadi jumlahnya sama dengan "N anggota" di header.
- **Pengaturan**: grup Medhum bernama "Space Medhum (bersama)", bukan "Divisi Medhum"; di web, Tentang Space menulis "Aplikasi web" tanpa tombol Pembaruan aplikasi.
- **Tampilan HP dan desktop**: di HP, + Pengingat Untukku turun ke baris baru, judul tugas di Untukku tidak lagi terpotong ("[D…"), kartu ringkasan Medhum jadi dua kolom dan sub-tab Medhum membungkus; di desktop, bila tab Space tidak muat, Atur tab menjadi ikon dan ada tombol ke tab berikutnya, dan placeholder Ctrl K dipersingkat jadi "Cari apa saja".
- **Status koneksi**: satu permintaan yang gagal atau satu cek yang terlewat tidak langsung menampilkan "Offline"; aplikasi memeriksa server sekali lagi 3 detik kemudian dan baru menyatakan offline bila gagal lagi.
- **Server**: daftar notifikasi (`/api/deliveries`) memeriksa izin satu kali per tugas, rapat atau ping, bukan per notifikasi, sehingga jauh lebih cepat untuk akun dengan banyak Reminder.
- **Instans uji**: dua akun `[DUMMY]` untuk QA peran pengelola Mediatek (45) dan BPH (pemantauan), tanpa data pribadi; kata sandi hanya di berkas operasional host uji. Skrip uji Mediatek dan BPH menyebutnya. Periode uji 2025/2026 yang berakhir 30 Nov tetap berjalan selama statusnya aktif: server tidak memakai tanggal akhir untuk Reminder, ACC atau akses; hanya label "minggu ke-N" di Beranda yang hilang.
- **Operasi (F1-22)**: runbook cutover instans stabil `space.himasif.id` di host `tiyoouw-studio` (rute tunnel 404 → port stabil, TLS dan custom hostname, health dan login, admin pertama dan organisasi, rollback) dan rencana memindahkan nomor bot WA ke instans stabil. Hanya dokumen.

## 1.0.0-rc.1 — 2026-11-26 · Rilis uji pertama menuju 1.0.0 (pre-release)

Gabungan PR gelombang 1 (#25–#29). Server dan web berubah tanpa migrasi; bridge WhatsApp tidak berubah. Dipasang di instans uji `space.tiyoouw.app` dan kanal pembaruan rc.

- **Dokumen**: keputusan owner 25 Nov 2026 menuju 1.0.0 dicatat di register keputusan, PRD (versi 1.2), ADR 0003 (instans uji dan stabil, nomor bot bersama, "Tetap masuk", PWA) dan ADR 0002 (NIM untuk pemantau, bacaan admin); skrip uji pengguna Mediatek dan BPH.
- **Pengembang**: `make check` kini hijau di Windows: `.gitattributes` menjaga akhiran baris LF di setiap checkout, `make` memakai `PYTHON` (bawaan `python` di Windows) dan ikut menjalankan tes `scripts/ops`, dan tes yang khusus server Linux (mode 0700, symlink, `select()`) dilewati di Windows.
- **Evaluasi SOP disembunyikan** sampai ada divisi yang menyalakan kebijakan SOP (Litbang belum ikut pilot): menu di sidebar, Lainnya, Ctrl K dan tombol di aturan Medhum tidak tampil. Kadiv Humas dan Mediatek tetap bisa menyalakannya dari **Pengaturan → Evaluasi SOP**, tanpa pembaruan aplikasi.
- **Server lebih tahan serangan dan panic** (F0-03, F0-04): pembatas laju memakai alamat asli dari Cloudflare (`CF-Connecting-IP`, `X-Forwarded-For` kiriman klien diabaikan; atur dengan `SPACE_CLIENT_IP_HEADER`/`SPACE_TRUSTED_PROXIES`), limiter penuh mengusir kunci yang paling lama tak dipakai alih-alih mengunci login semua orang, login yang berhasil tidak lagi dihitung sebagai percobaan, hash kata sandi dibatasi 2 sekaligus (`SPACE_PASSWORD_HASH_CONCURRENCY`) dengan jawaban 429 bila antrean penuh, dan worker latar yang panic dicatat, ditandai gagal, lalu dimulai ulang dengan jeda tanpa mematikan server.
- **Medhum**: parser broadcast Humas membaca template asli ("WELCOME TO NOVEMBER", `pj humas`/`pj med` dalam satu baris, tanggal dalam kurung, warna, DADAKAN, `tanggal = DL`), menghitung deadline desain H-2 dari tanggal posting, dan menyebut nomor baris untuk baris yang tidak terbaca.

## 0.4.6-rc.9 — 2026-11-16 · Perbaikan bar progres musik di Ace Island (pre-release)

Hanya aplikasi desktop; tanpa migrasi dan tanpa perubahan server, jadi server tetap 0.4.6-rc.8.

- **Ace Island**: bar progres musik di Ace Island tidak lagi maju-mundur setelah Next/Prev. Island kini memakai jamnya sendiri, tidak lagi mengikuti waktu dari Windows yang sering tertinggal sesaat setelah lagu berganti.

## 0.4.6-rc.8 — 2026-11-16 · Pemantauan organisasi BPH, Rapat BPH, ringkasan mingguan (pre-release)

Server berubah, dengan migrasi aditif 0036–0038 (izin pemantauan, jenis rapat, ringkasan mingguan). Keputusan owner atas OPEN-15: PRD §4.4 (MON-01–08), ADR 0002.

- **Izin pemantauan** (`org.monitor`): admin memberi atau mencabut per akun BPH di Organisasi → Pemantauan, per periode; dicabut otomatis saat periode ditutup. Setiap pembukaan divisi dan tindakan pemantau tercatat di log yang dibaca admin; divisi tidak diberi tahu.
- **Pemantauan organisasi** (`/pemantauan`): progres, terlambat, menunggu tinjauan, beban berat, rapat terakhir dan rekap SOP per divisi, beban kerja per orang. **Lihat** membuka divisi dalam mode pemantauan: tugas, bukti, komentar dan notulensi terbaca; reminder pribadi dan draf tetap tertutup.
- **Rapat BPH dan Rapat pengurus** di Space BPH; rapat pengurus bisa mengundang kadiv semua divisi. Tab **Rapat lintas divisi** menampilkan semua rapat dengan notulensinya.
- **Ringkasan mingguan BPH**: Senin 07.00 WIB lewat pesan pribadi WhatsApp dan/atau email; atur atau matikan di Pengaturan → Ringkasan mingguan.
- Pemantau bisa **ping kadiv** (ke perangkat saja) dan **menyetujui bukti** di tempat kadiv dapat.
- **Tandai @**: baris di daftar "Tandai orang" (komentar tugas di Board tugas dan Untukku) dan daftar sebut di Catatan kini menyala saat ditunjuk mouse, dengan kursor tangan. Mouse dan panah ↑/↓ memakai sorotan yang sama, jadi hanya satu baris yang menyala.

## 0.4.6-rc.7 — 2026-11-13 · Formulir baru, tandai @ di board, cari pengaturan, darurat via Sheets (pre-release)

Tanpa migrasi dan tanpa perubahan server; server tetap 0.4.6-rc.6.

- **Tandai @ di board**: kotak komentar di detail tugas Board tugas ("Komentar dan aktivitas") kini memunculkan daftar anggota saat mengetik **@**, sama dengan Detail tugas di Untukku; @nama di linimasa disorot.
- **Formulir samping baru** (canvas 3c8b4b7134bc): Tugas baru, Ubah tugas, Rapat baru/Ubah rapat, dan Ubah akses anggota memakai satu lembar dari kanan dengan bagian berjudul, label di atas kolom, dan tombol simpan yang selalu terlihat. **Esc** atau klik di luar bertanya dulu bila ada isian yang belum disimpan; **Ctrl+Enter** menyimpan. Peserta rapat dipilih dari daftar centang dengan **Pilih semua**.
- **Pengaturan**: satu kotak **Cari pengaturan** di atas daftar tab mencari di semua halaman, bagian, dan tombol; judul "Pengaturan" tidak lagi muncul dua kali.
- **Tampilan dan tema**: baris **Skala tampilan** tidak lagi terjepit menjadi satu huruf per baris di jendela lebar; pilihan yang tidak muat pindah ke bawah labelnya.
- **Darurat via Google Sheets**: Pusat darurat, sheet diisi dari cache, dan kabar Ace saat server tidak tersedia.

## 0.4.6-rc.6 — 2026-11-12 · Untukku baru, tandai @, Kehadiranmu, Ace ikut capek, animasi pembuka (pre-release)

Untukku dan halaman detail (canvas 3747dbbac0d0):

- **Untukku**: judul Minggu N dengan tanggal, asal Space dengan tile, saringan dengan jumlah, **+ Pengingat**. Pengingat yang ditandai selesai tetap tampil tercoret dengan **Buka lagi**, dan toast **Urungkan**. Baris tugas dan rapat membuka halaman detailnya.
- **Pengingat pribadi** dalam satu kalimat: "Ingatkan aku untuk … pada [tanggal] pukul [jam] WIB", dengan pilihan cepat dan pratinjau Ace. Beberapa pengingat bisa dipilih lalu **Tandai selesai (N)**.
- **Detail tugas**: progres, deskripsi, bukti, dan komentar. Ketik **@** untuk menandai anggota divisi; yang ditandai mendapat kabar di lonceng dan Ace (tanpa WhatsApp). **Ingatkan aku** sebelum tenggat.
- **Rapat**: **Kehadiranmu**, yaitu Hadir, Datang terlambat, atau Tidak bisa hadir dengan alasan untuk penyelenggara. Kehadiran yang dicatat penyelenggara tidak berubah.
- **Jobdesk saya** dikelompokkan per progres, dengan saringan Space.

Ace ikut capek (canvas 4033a40b94aa, opsi B):

- Saat kabar belum dibaca menumpuk, Ace melewati tahap Segar, Ada kabar, Mulai berat, Ngantuk, lalu Cemberut. Setelah dibersihkan (di Ace, lonceng, atau detail), Ace kembali segar. Dengan "+N", Ace melebar agar angkanya tidak menempel ke mata.
- Pengaturan › Perangkat › Ace: **Ace ikut capek** (aktif bawaan), jarak antar tahap, dan mulai Cemberut. Dengan "kurangi gerakan", setiap tahap diam.

Animasi pembuka dan Kredit:

- **Animasi pembuka** (canvas 9b55464a544c, opsi C "Ace jadi garis progres"): Ace muncul, berkedip, memanjang jadi garis progres dengan mata di ujungnya, lalu menyusut ke bawah logo Space; 4,8 detik dengan kredit "by HIMASIF ASTRA 25/26". Tampil saat aplikasi dibuka, juga setelah pembaruan ("Memperbarui ke … · memulai ulang"). Aplikasi yang sudah siap tidak pernah ditahan melewati 4,8 detik; bila memuat lebih lama, Ace mengulang garis progres sampai siap. Dengan "kurangi gerakan" animasi diam dan hanya tampil selama memuat.
- **Kredit** (canvas dec9ac46ca25, opsi B), dari Pengaturan › Tentang › **Dibuat oleh**: logo Tiyoouw yang bergerak (intro saat dibuka, klik memutar ulang, hover memisah jadi mata yang mengikuti kursor dan berkedip), dari kit logo resmi; nama pembuat, tautan tiyoouw.com dan github.com/Tiyouw, dan daftar kontributor dari `contributors.json` yang ikut terpasang, jadi tampil tanpa koneksi.

Server 0.4.6-rc.6 menambah migrasi 0034 (tabel task_comment_mentions) dan 0035 (kolom rsvp, rsvp_note, rsvp_at di meeting_participants). Keduanya hanya menambah; server 0.4.6-rc.5 tetap berjalan di skema baru. Endpoint baru: GET /api/tasks/{id}/mention-candidates dan PUT /api/meetings/{id}/rsvp.

## 0.4.6-rc.5 — 2026-11-12 · Balasan GIF bot WhatsApp (server dan bridge; pre-release)

- **`!setgif namaperintah`** sambil membalas GIF, video atau gambar menyimpan GIF; `!namaperintah` lalu membalas dengan GIF itu (video `gifPlayback`, diputar berulang tanpa suara, caption tetap ikut). Hanya pengelola bot yang bisa menyimpan; cakupan grup sama seperti stiker.
- Bridge mengonversi media menjadi mp4 pendek: maksimal 10 detik, lebar 480 px, 4 MiB, gambar menjadi klip 3 detik. Server memeriksa ulang jenis (mp4), ukuran dan durasi sebelum menyimpan.
- Editor Command bot menampilkan jenis media sebagai **GIF** (juga Stiker, Gambar, Video), bukan nama teknisnya.
- Perbaikan: stiker dari **gambar diam** sebelumnya menghasilkan berkas kosong di FFmpeg 7; kini dikonversi dengan benar, dan keluaran kosong ditolak.
- Butuh `ffmpeg` dan `ffprobe` di host bridge; bridge dan server perlu di-deploy bersama.

Server dan bridge 0.4.6-rc.5; aplikasi Windows tetap 0.4.6-rc.4 sampai rilis klien berikutnya. tc-vps kini punya ffmpeg 6.1.1 (libx264, libwebp) untuk !setgif dan !setsticker.

## 0.4.6-rc.4 — 2026-11-12 · Pengaturan baru, lonceng Notifikasi, batal massal (pre-release)

Desain ulang Pengaturan dari canvas c66c26d3f3e1, pilihan owner. Notifikasi dan Dynamic Island, Tautan dan bot WhatsApp, dan Status layanan tidak berubah.

- **Akun**: baris Akunmu, Keamanan akun (formulir kata sandi terbuka di barisnya), Aplikasi ini; serah terima admin di bagiannya sendiri.
- **Tampilan**: baris tema, palet, aksen, kepadatan, dan warna board, dengan pratinjau sidebar dan board di samping.
- **Sinkronisasi**: status dan Sinkronkan sekarang dalam satu baris; setiap perubahan tertunda sebagai baris dengan Tinjau.
- **Identitas space**: jenis dan akses dalam kata-kata, logo divisi, dan tautan ke Anggota serta Bot WhatsApp.
- **Pengingat dan ping**: hari pengingat sebagai pilihan (H-3 sampai Hari H) dengan H- sendiri, jam kirim, ulangi lewat tenggat, dan satu kalimat contoh; ping dibuka dari barisnya.
- **Command bot**: daftar perintah, editor, dan pratinjau WhatsApp yang mengikuti ketikan; media balasan (stiker) dijelaskan.
- **Aktivitas WhatsApp**: tabel pengiriman dengan status dalam kata-kata dan saringan Bermasalah.
- **Tentang**: versi aplikasi dan server, lalu riwayat dengan versi terbaru terbuka.

Polesan rc.4 (masukan owner 0.4.6-rc.2/rc.3):

- **Pemeriksaan pembaruan lebih cepat**: begitu layar pertama tampil (sekitar 2–3 detik), bukan 20 detik setelah dibuka. Versi yang sudah diunduh dan diperiksa sebelumnya langsung tampil sebagai kartu "Siap dipasang" di kiri bawah. Tetap setiap 6 jam, dan tetap diam selama onboarding.
- **Tombol Ace Island terasa hidup**: "Buka Space", "Pengaturan island" dan tombol island lain berubah warna saat disorot, lebih dalam saat ditekan, dan bercincin saat dipilih dengan keyboard, dalam warna gaya island masing-masing (Ikut tema, Hitam, Kaca, Custom).
- **Palet Sakura** (merah muda) di Tampilan, untuk mode gelap (plum) dan terang (blush), dengan aksen baru **Merah muda**. Memilih Sakura ikut mengganti aksen bawaan menjadi merah muda; aksen yang sudah kamu pilih tetap. Kontras teks dan tombol memenuhi WCAG AA.
- **Logo Space di sidebar tetap di kiri**, sejajar dengan kolom ikon navigasi, baik sidebar terbuka maupun diciutkan (sebelumnya bergeser ke tengah saat sidebar dibuka). Nama "Space" dan "Ruang Kerja HIMASIF" dirapatkan di sebelahnya.
- **Halaman daftar memakai lebar layar**: Space saya, Untukku, Jobdesk saya, Arsip, Panduan, dan halaman Space melebar sampai 1440 px (sebelumnya berhenti di 1080–1280 px dan menyisakan ruang kosong di kanan). Di jendela lebar (mulai 1600 px), Space saya menambah kolom **Minggu ini**: jumlah rapat 7 hari, kabar baru, tugas lewat, dan rapat berikutnya dari semua Space (klik untuk membuka Space-nya).
- **Skala tampilan** di Tampilan: **Ikuti Windows** (bawaan), 100%, 125%, 150%, 175%, 200%, seperti Skala di pengaturan Layar Windows. Berlaku untuk seluruh jendela Space seketika dan diingat per perangkat; tetap sesuai saat jendela pindah ke monitor lain. Di web: Ikuti browser, dan skala di atas zoom browser. Bisa dicari lewat Ctrl K.
- **Kotak masuk Ace bisa dibuka dan dikosongkan**: saat Ace menunjukkan "+N", mengarahkan kursor atau mengklik Ace membuka kabar yang menunggu (bukan Hari ini), dengan ikon jenis, ‹ › untuk berpindah, **×** (Tandai dibaca) per kabar, dan **Tandai semua dibaca**. **Hari ini** tetap bisa dibuka dari situ, dan Hari ini menautkan kembali ke **Kabar · N**. Membuka kabar atau aksinya menandainya dibaca; +N turun dan hilang di 0, dan kabar yang sudah dibaca tidak kembali setelah Space dibuka ulang.

Lonceng Notifikasi dan gerak yang lebih tenang:

- **Lonceng Notifikasi** didesain ulang:
  - Panel punya tinggi maksimal dan area gulirnya sendiri; tidak ada baris yang tumpah ke halaman di belakangnya (100 %, 150 %, 200 %).
  - Tidak ada lagi entri ganda. Satu kejadian kini satu baris: salinan perangkat dan WhatsApp digabung, pembaruan tugas tidak lagi muncul sekali dari ping dan sekali dari notifikasi tugas, dan pengingat berulang untuk tugas yang sama (H-2, H-1, hari H, lewat tenggat) menjadi satu baris dengan jumlah (×3).
  - Tombol baris: **Buka**, **Tandai dibaca**, **Tunda 15 menit**, masing-masing dengan ikon. Keadaan diam, disorot, ditekan, dan nonaktif kini jelas berbeda; tombol nonaktif menjelaskan alasannya.
  - Kepala panel: jumlah belum dibaca dan **Tandai semua dibaca**. Lonceng menampilkan angka, bukan titik.
  - Dikelompokkan per hari; 10 baris dulu, lalu **Muat lagi**. Pengingat yang belum waktunya ada di bawah, di **Terjadwal**.
  - Status baca sama dengan kotak masuk Ace: yang dibaca di lonceng (atau dibuka dari Ace, atau dibaca di perangkat lain) keluar dari kotak masuk Ace juga.
- **Gerak**: popover, menu, dialog, dan toast muncul dengan pudar dan sedikit membesar (sekitar 220 ms) dan pergi lebih cepat; baris yang ditunda bergeser keluar. Tombol berpindah warna dengan halus. Saat sistem meminta gerak dikurangi, tidak ada yang bergerak.

Alasan pembatalan sekali ketuk dan batal massal:

- **Batalkan tugas**: pilih alasan sekali ketuk (Salah input / duplikat, Tidak jadi dikerjakan, Digabung ke tugas lain, Diganti rencana, Lainnya). Catatan boleh kosong, kecuali untuk Lainnya. Riwayat mencatat "alasan: catatan".
- Alasan terakhir sudah terpilih saat membatalkan tugas berikutnya, selama Space terbuka.
- **Batalkan banyak tugas sekaligus**: tombol **Pilih** di board (atau Ctrl/Shift+klik kartu) memunculkan kotak centang. Hanya tugas yang boleh kamu batalkan yang bisa dipilih. Bilah pilihan menampilkan jumlahnya dan **Batalkan (N)**, yang membuka dialog yang sama dengan chip alasan: satu alasan untuk semua.
  - Tugas dibatalkan satu per satu. Kalau ada yang gagal, ringkasannya tampil ("8 dibatalkan, 1 gagal: …") dan tugas yang gagal tetap terpilih untuk dicoba lagi. Esc keluar dari mode pilih.
- **Lonceng dan Ace satu status baca, dua arah**: × Tandai dibaca dan Tandai semua dibaca di kotak masuk Ace juga menandai notifikasinya dibaca di lonceng.

Server tidak berubah sejak 0.4.6-rc.2; tidak di-deploy ulang. Tidak termasuk: GIF di bot (menunggu deploy server, bridge, dan ffmpeg).

## 0.4.6-rc.3 — 2026-11-11 · Kartu pembaruan (pre-release)

- **Kartu pembaruan** di pojok kiri bawah jendela Space, seperti enowX. Sebelumnya versi baru diunduh diam-diam dan hanya tampak di Pengaturan › Status layanan.
  - "Space X tersedia" dengan satu baris catatan: **Perbarui**, **Lihat perubahan**, **Nanti**.
  - Progres unduhan di kartu yang sama; kartu bisa dikecilkan menjadi pil.
  - "Siap dipasang": **Mulai ulang sekarang** atau **Nanti (saat Space ditutup)**, yang memasang versi itu saat jendela ditutup.
  - Tidak mengambil fokus, menunggu selama kamu menulis, dan tidak muncul selama onboarding. Nanti menyembunyikannya sampai versi berikutnya atau Space dibuka lagi.
- **Kabar pembaruan di kotak masuk Ace** (ikon pembaruan), agar tidak terlewat saat Space tersembunyi di tray.
- Tes: Untukku tidak lagi gagal setelah pukul 22.30 WIB; board menyempit saat drawer Tugas baru terbuka.

Server tidak berubah sejak 0.4.6-rc.2; tidak di-deploy ulang.

## 0.4.6-rc.2 — 2026-11-11 · Untukku, Space saya baru, logo dan remah roti, kotak masuk Ace (pre-release)

- **Untukku** (canvas 26495b2dee24, opsi 1A dengan pita "Berikutnya" dari C) menggantikan "Jobdesk saya" dan "Reminder pribadi" di sidebar dan menjadi halaman pertama.
  - Satu linimasa per hari: Lewat tenggat, Hari ini, Besok, lalu sisa minggu. Isinya tugas yang PJ-nya kamu (bertenggat), rapat yang kamu ikuti atau selenggarakan, dan pengingatmu, dari semua Space.
  - Setiap baris bertanda Space dan punya satu aksi (Buka, atau Selesai untuk pengingat pribadi). Paling banyak 4 baris per hari, sisanya "+N lainnya".
  - Pita "Berikutnya" di atas menghitung mundur ke hal berikutnya.
  - Ada filter Semua/Tugas/Rapat/Pengingat dan keadaan kosong "Minggu ini lapang". "Semua tugasku" dan "Semua pengingat" tetap membuka halaman lamanya.
  - Di HP, tab bawah "Jobdesk" menjadi "Untukku".
- **Server**: `GET /api/periods/{periodId}/my-meetings` memberi rapat periode itu yang kamu ikuti atau selenggarakan, di semua Space yang masih bisa kamu baca. Bawaannya sehari lalu sampai 8 hari ke depan, paling lebar 31 hari. Tanpa migrasi.
- **Space saya** (2A) kini berupa tabel padat dengan kolom peranmu, rapat berikutnyamu di Space itu, kabar baru (notifikasi perangkat yang belum dilihat), dan tugasmu yang lewat tenggat. Ada pencarian dan pengganti periode, dan Space terakhir dibuka disorot.
- **Logo** di sidebar membuka Space saya (3A). Header Space kini punya remah roti "Space saya › <Space> › <tab>"; "Space saya" di situ juga kembali ke pemilih.
- **Kotak masuk Ace**: kabar yang tidak disentuh (Buka, Tunda, Tutup) tidak lagi hilang saat island melipat.
  - Kabar itu masuk ke kotak masuk perangkat, dan pil menampilkan "+N". Klik Ace untuk membuka yang terbaru.
  - Di detail ada ‹ "3 dari 8" ›, Tutup (lalu kabar berikutnya muncul), dan Tutup semua.
  - Kotak masuk disimpan di `island-inbox.json`, per akun, paling banyak 50 kabar selama 7 hari. Selama ada kabar yang belum dibuka, Ace tetap tampil walau "Selalu tampil" mati.
  - Jam tenang kini memasukkan kabar ke kotak masuk tanpa banner, toast, atau bel, alih-alih menahannya sampai pagi.
- **Ikon jenis kabar** di samping mata, di pil maupun di detail: lonceng untuk ping, kalender untuk rapat dan pengingat, centang untuk tugas dan tinjauan, obrolan untuk WhatsApp, jam untuk tenggat. Ping yang dikirim seseorang tetap berikon lonceng walau tentang tugas.
- **Kaca** lebih terang dan tembus pandang, dengan tepi terang dan kilau lembut di separuh atas. Tetap tanpa blur Windows:
  - akrilik dan blur Windows melukis seluruh persegi jendela di luar region (kotak ungu di 0.4.4);
  - `DwmEnableBlurBehindWindow` tidak lagi memburamkan sejak Windows 8;
  - backdrop Windows 11 hanya untuk bingkai jendela, bukan bentuk pil.
  - Mode uji `--island-spike=ace-kaca-blur` mencoba akrilik bersama region di PC Windows, untuk melihat apakah kotaknya muncul.
- CPU diam tidak berubah: ±0,7% satu inti untuk Ace diam, Kaca, maupun dengan "+8" (diukur di Linux).
- Server ikut berubah: `GET /api/periods/{periodId}/my-meetings`. Tanpa migrasi.

## 0.4.6-rc.1 — 2026-11-11 · Tautan kartu di WhatsApp, buka di aplikasi, bar unduh di web, Ace yang luwes (pre-release)

- **Tautan kartu di WhatsApp**: pesan bot tentang tugas atau rapat (tugas baru, hasil diserahkan, perubahan PJ/tenggat, tugas Medhum, rapat baru/berubah/batal, pengingat terjadwal, ping tentang tugas/rapat, dan balasan `!cek`) kini diakhiri "Buka di Space: <SPACE_PUBLIC_URL>/t/<id tugas>" atau "/r/<id rapat>".
  - Tautannya tanpa token login, karena pesan diteruskan di grup.
  - Server meneruskan `/t/…` dan `/r/…` ke halaman kartu di web (`#/tugas/<id>`, `#/rapat/<id>`). Yang belum masuk login dulu, lalu kembali ke kartunya.
  - Yang tidak berhak melihat mendapat "Kamu tidak punya akses ke tugas ini".
- **Dari web ke aplikasi**: aplikasi Windows menangani `space://tugas/<id>` dan `space://rapat/<id>`, membuka kartunya dan memfokuskan jendelanya.
  - Skema `space` didaftarkan oleh installer (urlSchemes di `app/mygo.json`; wrapper NSIS menolak template tanpa skema itu) dan oleh aplikasi setiap kali mulai, jadi instalasi yang diperbarui lewat updater juga mendapatkannya.
  - Halaman kartu di web punya "Buka di aplikasi Space". Setelah sekali berhasil, browser itu mengingatnya (localStorage) dan berikutnya mencoba sendiri; bila tidak ada jawaban dalam 2,5 detik, tetap di web. HP tidak pernah mencoba.
- **Bar unduh di web** (hanya browser Windows desktop): "Pakai Space untuk Windows — notifikasi, Ace Island, lebih cepat" dengan Unduh (`/unduh/windows`, installer stabil terbaru dari feed pembaruan yang ditandatangani, atau rc bila belum ada yang stabil), Nanti (14 hari), dan Jangan ingatkan lagi (tanda akun `webAppBannerOff`, berlaku di semua browser). Bar hilang setelah aplikasi pernah terbuka dari web.
- **Tanpa migrasi**: `related_kind`/`related_id` di `delivery_events` sudah ada dan kini diisi saat event dibuat. Tanda bar unduh memakai kunci baru di `user_onboarding.marks` (JSON).
- **Pembaruan**:
  - Build rc (versi berisi `-rc`) yang kanalnya belum pernah dipilih memakai kanal Uji coba (rc). Pilihan pengguna tetap menang.
  - Feed yang menjawab 404 berarti belum ada yang terbit (`update.ErrNoFeed`), bukan gagal. Di Stabil statusnya "Belum ada versi stabil baru"; klien rc tetap membaca `rc.json`.
  - Status tidak pernah "terbaru" bila pemeriksaan terakhir gagal ("pemeriksaan terakhir gagal, HH.MM"). Sebelumnya rc2 di Stabil menampilkan "terbaru, diperiksa 18.50" bersama galat `stable.json: HTTP 404`.
- **Gerak Ace**:
  - Memilih Kiri/Tengah/Kanan (dialog "Yang baru" + Ace dan Pengaturan) menggeser Ace dengan pegas ±400 ms dan sedikit melewati tujuan, tidak lagi melompat.
  - Saat bergeser atau ditarik, Ace bergoyang seperti jeli: memanjang searah gerak sesuai kecepatannya (paling banyak 16%, luasnya tetap), mata sedikit tertinggal, lalu memantul kecil saat berhenti.
  - Kurangi gerak: tanpa goyangan, geser singkat 160 ms.
  - Jendela island tetap berukuran sama; hanya bentuk dan region-nya yang mengikuti goyangan.
  - Setelah berhenti, frame kembali ke irama diam. Mode `--island-spike=ace-slide`/`ace-slide-still` mengukurnya.
- Server ikut berubah (tautan `/t/` `/r/`, `/unduh/windows`, tautan di pesan WhatsApp); tanpa migrasi.

## 0.4.5-rc4 — 2026-11-11 · Onboarding dipandu Ace (pre-release)

- **Onboarding dipandu Ace (opsi A)**:
  - Lima kartu langkah menggantikan dialog "Undangan diterima": Profil, Kenalan dengan Ace (posisi dan gaya), Kapan Ace muncul (selalu atau saat ada kabar, jam tenang, kabar percobaan), Supaya kabar sampai (izin notifikasi, WhatsApp opsional, Mulai bersama Windows, pembaruan otomatis), lalu Selesai dengan tur opsional.
  - Setiap langkah bisa dilewati, dan "Lewati semua" memakai pengaturan bawaan.
  - Ace bicara dari island yang asli, dengan ekspresi mata per langkah.
  - Di web tidak ada langkah Ace dan Windows.
- **Pengguna lama** melihat sekali per perangkat dialog "Yang baru" ditambah "Ace sekarang bisa diatur".
- **Jam tenang** (21–05, 22–06, atau 23–07) menahan notifikasi perangkat, tanpa bel, lalu mengirimnya sebagai satu kabar.
- **Pembaruan otomatis** (bawaan menyala) memasang pembaruan saat jendela tertutup ke tray. Kanal rc hanya tampil di build rc.
- Hanya klien yang berubah; server tetap rc3.

## 0.4.5-rc3 — 2026-11-11 · Masukan uji rc2, Kirim ping A + C, riwayat perubahan (pre-release)

- **Kirim ping (A + C)**:
  - Dialog satu layar, tanpa tab: cari nama (Enter mencentang), grup cepat (Semua, PJ tugas aktif, Belum baca ping terakhir), sakelar "Juga ke WhatsApp" yang diingat, dan tombol "Kirim ke N orang". Setelah terkirim, dialog berganti ringkasan; bila gagal, pilihan tetap tersimpan.
  - "Ingatkan <PJ>" di detail dan menu kartu tugas, serta "Ingatkan peserta" di detail rapat, sekali klik. Tombolnya menjadi "Diingatkan HH.MM" selama satu menit.
- **Ace island**:
  - Jendela island kini berukuran tetap. Bentuknya bergerak di dalam jendela, dan region Windows mengikuti bentuk itu. Sebelumnya jendela diubah ukuran dan dipusatkan ulang di setiap frame pegas, sehingga kadang tampil frame lama yang diregangkan dan kotak yang belum tergambar.
  - Blur konten dihapus, dan tinggi mata berubah halus saat kursor datang.
  - Island bisa ditarik di sepanjang tepi atas, dari pojok kiri sampai kanan. Posisinya disimpan (`islandAnchor`), dan Pengaturan › Perangkat punya tombol "Ke tengah".
  - Timer di island: "Buka rapat" membuka rapatnya di tab Rapat, atau catatannya untuk timer catatan.
- **Gaya island**: Ikut tema (bawaan, juga untuk pengguna lama), Hitam, Kaca (tembus pandang tanpa blur Windows, karena blur Windows mewarnai seluruh persegi jendela), dan Custom (warna dan transparansi, kontras teks otomatis). CPU diam per gaya ±0,1–0,3% satu core.
- **Antrean kabar**: Tutup, Buka dan Tunda hanya berlaku untuk kabar yang tampil, lalu kabar berikutnya muncul dengan detail tetap terbuka. Ada "Tutup semua". Kabar sejenis yang datang dalam 10 detik digabung ("8 rapat baru di Medhum"). Kabar rapat berlabel "Space · Rapat", dengan tanggal "5 Des 2026 · 08.00 WIB".
- **Rapat**: lebar daftar bisa ditarik dari 72 sampai 640 px. Di bawah 180 px, daftar menampilkan tanggal saja. Lebarnya disimpan di perangkat.
- **Tinjauan hasil**:
  - "Bukti sesuai" cukup sekali klik. Alasan hanya diminta untuk "Bukti tidak sesuai".
  - Kadiv dan admin boleh menyetujui hasil yang mereka serahkan sendiri. Persetujuan itu tercatat sebagai `task.evidence.self_approve` dengan alasan "Disetujui sendiri", di riwayat tugas dan audit. Peninjau lain melihat "Menunggu ditinjau oleh …", bukan tombol mati.
- **Serahkan hasil**:
  - Tautan divalidasi `https://` saat diketik.
  - Bila gagal, muncul toast merah dan error di dalam form.
  - Pilihan Tautan | Unggah berkas, boleh salah satu atau keduanya. Berkas bukti milik penyerahannya dan tampil di kartu tinjauan.
- **Migrasi 0033** (aditif): `task_attachments.evidence_id`, dan pemeriksaan "tautan atau catatan" di `task_evidence` dilepas karena server yang kini memeriksanya. Server 0.4.5-rc2 yang live tetap jalan dengan skema ini.
- **Riwayat perubahan**:
  - Catatan setiap versi ada di `internal/appui/changelog.json`. Isinya muncul di dialog "Yang baru di 0.4.x" (sekali setelah pembaruan, tidak pada instalasi baru) dan di Pengaturan › Tentang.
  - Catatan yang sama ditandatangani ke field `notes` manifest pembaruan (`publish_update.py`), tanpa field baru, supaya klien lama tetap bisa membaca feed.

## 0.4.5-rc2 — 2026-11-11 · Ace island A, Pengaturan A, Rapat A, pembaruan otomatis (pre-release)

- **Ace island A**:
  - **Ace = Dynamic Island** (arah A "Pil Mata", canvas dde22eb04942): pil hitam dengan dua mata kapsul. Saat diam, mata di tengah, berkedip tiap 3–6 detik, bernapas halus, sesekali melirik, dan mengikuti kursor dalam jarak 600 DIP. Ada kabar: mata bergeser ke kiri menjadi ikon aktivitas.
  - **Keadaan**: ping/notifikasi (360×56), timer rapat live (240×40, hijau; merah saat lewat waktu), media yang sedang diputar lewat SMTC Windows (300×40, gelombang biru), detail (hover 300 ms atau klik; 440×168), dan dua aktivitas sekaligus (gelembung 36 px di samping pil; klik untuk menukar).
  - **Timer rapat**: timer catatan yang terbuka (dengan agenda), atau timer bersama rapat yang sudah dimuat. Jeda/Lanjutkan dari island untuk yang berhak.
  - **Media**: judul, artis, aplikasi, progres; tombol sebelumnya, putar/jeda, berikutnya. Dibaca tiap 1,5 detik hanya selama island tampil. Butuh Windows 10 1809 atau lebih baru.
  - **Hemat**: tanpa loop 60 Hz saat diam. Napas 12 fps hanya selama 12 detik setelah ada interaksi (kursor dekat, hover, klik, kabar, aktivitas), lalu berhenti di ujung napas; kedip dan lirikan tetap. CPU idle di Linux turun dari ±1,87% menjadi ±0,84% satu core. Kurangi gerak mematikan napas, lirikan, anggukan, dan gelombang. Island berhenti menggambar dan berhenti membaca media saat tersembunyi, saat layar penuh, atau saat layar terkunci.
- **Rapat (desain A pilihan owner)**:
  - Daftar dikelompokkan Hari ini / Akan datang / Sudah lewat menurut zona rapat, di samping detail rapat terpilih. Rapat lewat yang belum dicatat kehadirannya ditandai.
  - Detail berisi status, Waktu/Tempat/Tautan/Pengingat, serta Mulai rapat (timer bersama), Buka notulen, Ubah, dan menu ⋯ (salin tautan, kirim ringkasan ke WhatsApp, batalkan dengan konfirmasi atau aktifkan kembali).
  - Sub-tab Ringkasan · Kehadiran · Notulen. Penyelenggara mencatat Hadir/Izin/Tidak hadir langsung di baris; Hadir terisi jam mulai dan bisa diubah bersama catatan.
  - Rapat tanpa jam selesai ditulis "Jam selesai belum diisi", bukan "— selesai".
  - Di HP: daftar, lalu halaman detail dengan tombol kembali dan bilah aksi bawah. Notifikasi rapat dan tautan dari catatan membuka tab Rapat.
- **Pengaturan › Perangkat (canvas A)**:
  - Bagian di kolom kiri, masing-masing dengan statusnya (misalnya "Selalu tampil"), dan kotak "Cari di Perangkat ini".
  - Baris label dengan saklar yang langsung tersimpan, menggantikan tombol "…: aktif". Ada pratinjau kecil island.
  - Volume bel memakai slider dengan tombol Putar.
  - Di layar sempit dan HP, pencarian pindah ke atas dan kontrol lebar turun ke bawah labelnya. Browser memakai susunan yang sama.
- **Maskot bintang dihapus**: Ace sekarang hanya Dynamic Island.
  - Jendela Ace (mengambang/tepi layar), menu tray "Tampilkan/Sembunyikan Ace", nama maskot, dan impor PNG/GIF hilang.
  - Saat pertama dibuka, preferensi lama ditulis ulang tanpa posisi, nama, dan maskot, lalu gambar maskot impor dihapus. Pengaturan island dan bel tetap.
  - Pilihan Gaya A/B/C dihapus: island A selalu pil hitam bermata, dan pratinjau mengikutinya.
- **Pembaruan otomatis desktop**:
  - Space desktop memeriksa versi baru saat dibuka dan setiap 6 jam tanpa data akun, lalu mengumumkan "Space X tersedia" di Ace Island atau toast. Tombolnya: Perbarui sekarang, Lihat perubahan, dan Nanti.
  - Installer diunduh di latar dengan progres dan diperiksa SHA-256-nya. Pemasangan berjalan diam-diam (NSIS /S), lalu Space terbuka lagi. Ada kanal Stabil (bawaan) dan Uji coba (rc).
  - Manifest di GitHub Releases (`update-feed`) ditandatangani ed25519. Aplikasi menolak manifest tanpa tanda tangan yang sah, manifest dari kanal lain, dan downgrade. Langkah rilis ada di `docs/operations/auto-update.md`, dengan `scripts/release/publish_update.py` dan `tools/updatesign`.
  - Server dan web tidak berubah.
  - Bagian **Pembaruan aplikasi** ada di Pengaturan › Perangkat ini (kanal Stabil/Uji coba) dan di Status layanan. Versi ini terbit di kanal **rc**.
- **Perbaikan tinjauan rc2**:
  - "Buat notulensi di Catatan" dari tab Notulen menautkan catatan ke rapat yang sedang dibuka, bukan ke rapat berikutnya.
  - Membatalkan atau mengaktifkan kembali rapat tidak lagi gagal karena ada peserta yang sudah keluar dari Space.
  - Dialog batal tetap pada rapatnya meski daftar berubah.
  - Rapat yang melewati tengah malam tetap di Hari ini sampai selesai.
  - Kontrol kehadiran hanya muncul bila server mengizinkan (`canManage`).
  - Jam datang bawaan memakai jam server.
  - Pemberitahuan pembaruan tidak lagi dikirim dua kali ke island, punya toast cadangan, dan tombolnya muat di island.
- **Server**: tidak ada migrasi baru sejak 0.4.3. Satu-satunya perubahan server adalah isian balasan perintah khusus WA. Rinciannya ada di laporan rilis rc2.
- **Known issues**:
  - Aplikasi layar penuh di monitor kedua juga menyembunyikan pil island.
  - Volume bel yang digeser lalu langsung ditinggalkan (<0,5 detik) bisa belum tersimpan.

## 0.4.5-rc — 2026-11-11 · Navigasi cepat, template WA, island v2, perbaikan pilot 0.4.4 (pre-release)

- **Navigasi cepat (Ctrl K)**: mencari semua halaman, tab Space, aksi, catatan, tugas, dan setiap seksi atau field pengaturan, dengan jejak seperti "Selalu tampil · Pengaturan › Perangkat › Dynamic Island". Ctrl K membuka dan menutup palet. Enter menjalankan hasil hanya saat daftar hasil tampil. "Izin arsip" hanya muncul untuk pengelola arsip.
- **Template dan perintah WhatsApp**:
  - Chip "Sisipkan:" berlabel, misalnya [Isi pesan] dan [Nama pengirim], tidak lagi memakai { }.
  - Pratinjau muncul sendiri dan ditutup manual.
  - Template lama berisi `{body}` dan lainnya dimuat sebagai kata, lalu disimpan kembali tanpa berubah.
  - Ada tombol "Buat perintah baru".
- **Perintah khusus WA (server)**: balasan dapat memuat nama pengirim, tanggal, jam, nama grup, nama bot, dan teks setelah perintah. Balasan tanpa `{` dikirim persis seperti dulu. Hasil isian dipotong pada 4096 karakter. Tidak ada migrasi.
- **Dynamic Island v2**:
  - Sudut bening, tanpa bayangan ungu.
  - Muncul kembali setelah layar penuh atau screenshot.
  - Pilihan **Selalu tampil** aktif bawaan, termasuk untuk pengguna yang memperbarui. Ace beristirahat sebagai pil di atas layar, lalu tampil lagi setelah login.
  - Layar penuh diperiksa setiap 0,5 detik.
- **RAM**: logo divisi disimpan seukuran tampilannya.
- **Perbaikan pilot 0.4.4**:
  - Baris tab tanpa scrollbar yang selalu tampil.
  - Tur meminta pengguna menekan tab, lalu menyorot halamannya.
  - Aksi baris Anggota muat di kolomnya, dan "Ubah role & akses" pindah ke menu ⋯.
  - Role kustom punya dialog sendiri, dengan contoh dan izin berikon.
  - Popover PJ dan tenggat di catatan tidak lagi hilang saat dituju.
- **Server**:
  - Klien 0.4.5 tetap jalan dengan server 0.4.3. Bedanya, balasan perintah khusus yang memakai [Nama pengirim], [Tanggal], dan seterusnya dikirim apa adanya, misalnya `{sender}`, sampai server 0.4.5 dipasang.
  - Deploy server bersama atau sebelum klien.
- **Known issues**:
  - Island: aplikasi layar penuh di monitor kedua juga menyembunyikan pil di monitor utama.
  - Pratinjau perintah khusus memakai contoh nilai dan tidak menyertakan pembungkus balasan bot.

## 0.4.4 — 2026-11-10 · Dynamic Island desktop

- Jendela Dynamic Island native Windows: banner dan detail, aksi Buka/Tunda 15 menit, antrean prioritas, dan penggantian berdasarkan tag.
- Pengaturan › Perangkat: aktif/mati, gaya A (Hitam), B (Aksen Space), C (Kaca; bawaan), penggantian toast Windows, dan pengurangan gerak.
- Toast Windows tetap dipakai saat island mati, antrean penuh, fullscreen, presentasi, Focus Assist, atau presenter tidak tersedia. Pilihan untuk menampilkan keduanya juga tersedia.
- Spring mass 1 / stiffness 170 / damping 19, crossfade konten, WorkArea atas tengah, tanpa mengambil fokus, dan sudut transparan yang meneruskan klik.
- Desktop saja; tidak mengubah server atau basis data. Belum dirilis/deploy. Hasil spike dan daftar uji owner: `docs/handoff/dynamic-island-044.md`.

## 0.4.3 — 2026-11-10 · Timer rapat bersama, ringkasan ke WhatsApp, panel Anggota

- **Timer rapat bersama (T2)**:
  - Timer catatan rapat kini disimpan di server pada rapat, jadi notulis di laptop dan kadiv di HP melihat timer yang sama.
  - Yang bisa mengatur (mulai, jeda, lanjut, agenda berikutnya, +5 mnt, hentikan): pengelola rapat dan penyunting catatan rapat itu. Yang lain hanya melihat, dengan keterangan "Diatur oleh …".
  - Bila dua orang menekan bersamaan, yang kedua mendapat pesan "Timer baru saja diubah oleh …" dan tampilannya dimuat ulang.
  - Catatan tanpa rapat tetap memakai timer di perangkat itu.
  - Migrasi 0032 hanya menambah kolom.
- **Kirim ringkasan rapat ke WhatsApp (C7)**:
  - Tab Rapat di catatan punya tombol "Kirim ringkasan ke WhatsApp", dengan pratinjau dan konfirmasi.
  - Isinya keputusan, action item (PJ + tenggat) dan tautan catatan. Tautan publik dipakai bila catatan dibagikan publik dari perangkat yang sama.
  - Pesan dikirim lewat bot divisi ke grup divisi.
- **Anggota (A4)**:
  - Setiap baris anggota punya menu ⋯ berisi Lihat tugas dan Keluarkan….
  - Di layar lebar, "Undangan tertunda" (kirim ulang, cabut, status bounce) tampil berdampingan dengan "Kewenangan role" yang ringkas.
- **Status layanan**: "Revisi sumber server" dan "Hash snapshot server" terisi, tidak lagi "unknown".

## 0.4.2 — 2026-11-10 · Catatan: tautan publik, tag, template

- **Bagikan catatan (C6)**: dua pilihan, **Hanya divisi ini** (bawaan) dan **Publik lewat tautan**.
  - Tautan publik bisa dibuka tanpa login dan hanya-baca.
  - Tokennya acak 32 byte, dan server hanya menyimpan hash-nya.
  - Tautan bisa dimatikan atau dibuat ulang; tautan lama langsung 404.
  - Halamannya tidak diindeks, tidak di-cache, dan tidak mengirim referer.
  - Hanya kadiv divisi atau penulis catatan yang boleh menyalakannya.
  - Isinya disaring di server: mention tampil sebagai nama saja; tidak ada nomor WA, NIM, email, ID, komentar, lampiran, atau tautan ke Space.
  - Autosave langsung terlihat oleh pembaca publik.
  - Menutup periode ikut menutup tautannya.
  - Setiap aksi tercatat di audit.
- **Tag catatan** di panel Rapat. Semua tag ditulis huruf kecil, paling banyak 10.
- **Template (C5)**: Notulen rapat divisi, Evaluasi, Rapat singkat, Kosong, dan Tabel Jadwal.
  - Notulen berisi Agenda (setiap butir 10 mnt untuk timer), Pembahasan, Keputusan, dan Action item.
  - Notulen bisa diisi otomatis dari rapat terjadwal berikutnya: judul, waktu dan tempat, agenda dari deskripsi rapat, dan rapat ikut tertaut ke catatan.
- **Migrasi 0031** (aditif): kolom `notes.tags`, tabel `note_public_links`, dan jenis template `evaluation`/`brief`.

## 0.4.1 — 2026-11-10 · Izin notifikasi dan tur yang pas per role

- **Langkah baru "Izinkan notifikasi"** di checklist "Langkah pertama". Langkah ini mengikuti izin di perangkat yang sedang dipakai:
  - Di web, mengikuti izin browser.
  - Di aplikasi desktop, mengikuti setelan notifikasi Windows.
  - Langkah tercentang sendiri bila notifikasi sudah diizinkan.
  - Bila diblokir, langkah ini menampilkan cara mengizinkannya lagi.
- **Notifikasi uji langsung** setiap kali izin baru diberikan: "Notifikasi aktif ✓".
- **Pesan uji di WhatsApp** setelah nomor pertama kali tertaut: "Tersambung ✓". Pesan ini dikirim sekali per akun, lewat chat pribadi.
- **Lapisan notifikasi bersama** (`appui.Notifier`): popup browser di web dan notifikasi Windows di desktop. "Dynamic island" untuk Space desktop bisa ditambahkan nanti sebagai presenter tambahan (`MultiNotifier`).
- **Perbaikan tur**: tur hanya menyorot tab yang terlihat oleh akun itu.
  - Anggota tidak punya tab Ping, jadi langkah WhatsApp menyorot tab Bot WhatsApp.
  - Langkah yang tabnya disembunyikan dilewati.
  - Keterangan "tidak tampil di layarmu" sudah dihapus.


Rangkuman 0.3.1 sampai 0.4.0.

### Onboarding dan Panduan (0.4.0)
- **Sambutan setelah bergabung lewat undangan.** Setelah itu muncul checklist **Langkah pertama** di Beranda dengan empat langkah: Tautkan WhatsApp, Lengkapi profil, Lihat tugasmu, Kenali tab. Setiap langkah tercentang sendiri dan checklist bisa disembunyikan. Progres disimpan per akun di server.
- **Tur sorotan 5 langkah sesuai role** (Anggota, 45, Kadiv). Tur bisa dilewati, tampil sekali, dan bisa diulang dari menu profil.
- **Halaman Panduan dan tombol ?.** Tombol ? membuka artikel untuk halaman yang sedang dibuka di panel samping.
  - Ada 12 artikel bahasa sederhana: board, catatan rapat, ping/bot WA, anggota dan role, 45, serah terima, pergantian periode.
  - Isinya bisa diganti di server tanpa rilis lewat `SPACE_GUIDES_DIR`.
- **Empty state yang membimbing** di board, catatan, dan anggota.
- **Kartu serah terima untuk kadiv baru.**
- **Dialog Profil** untuk mengubah nama tampilan.
- **Gerak halus 150–300 ms** di tur, checklist, panel, dan tombol. Pengaturan kurangi gerak dihormati.
- **Migrasi 0030** (`user_onboarding`). Akun yang sudah ada tidak mendapat onboarding, tetapi tetap bisa membuka Panduan dan mengulang tur.

### Akun, undangan, dan WhatsApp (0.3.7–0.3.9)
- **Undangan lewat NIM**: undangan dikirim ke `NIM@mail.unej.ac.id` lewat Amazon SES.
- **Halaman undangan yang tidak berlaku** sekarang menjelaskan sebabnya.
- **Tautkan WhatsApp** dari Space:
  - Kode dikirim ke bot divisi lewat tautan wa.me.
  - Ada status tertaut.
  - Nomor yang terikat ke akun lain bisa dipindah dengan **PINDAH**.
  - Balasan bot lebih bersih.

### Catatan rapat (0.3.2–0.3.7)
- **C1–C3**: blok terstruktur, autosave sebagai pengganti edit live, kunci editor yang bisa kedaluwarsa, dan interaksi blok.
- **Gaya C**: panel kanan bertab, bilah tipis, dan menu / ringkas.
- **G3**: mode Edit | Baca, serta urungkan/ulangi untuk seluruh dokumen.
- **Timer rapat lokal (T1)**: durasi agenda, pil yang menempel, jeda, +5 mnt, dan agenda berikutnya.
- **Mention (C4)**: `@` untuk anggota dan tugas.
- **Action item (C4)**: PJ, tenggat, dan **Jadikan tugas**, yang mengisi `taskId` dan menampilkan chip #T.

### Anggota (0.3.2–0.3.5)
- **Halaman Anggota baru (A1)**: tabel dengan role, beban kerja, dan status WhatsApp.
- **Drawer Ubah akses (A2)**.
- **Mengeluarkan anggota dengan aman (A3)**.

### Server dan operasi
- **Pilot pindah dari aws-vps ke tc-vps** (2026-11-09).
- **Build dilakukan di PC.** Deploy memakai `deploy.sh` dengan urutan `--dry-run`, `--stage`, lalu `--go`.
- **`make server` mencap versi server (0.3.1).**
