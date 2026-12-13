# Register keputusan Space

Tanggal: 27 Oktober 2026, WIB; diperbarui 25 November 2026 (keputusan menuju 1.0.0, lihat bagian terakhir). Dokumen pendamping [PRD](PRD.md). Tujuannya menjaga setiap cabang pembahasan Q1–Q74, terutama keputusan yang berubah selama diskusi.

Keputusan terakhir pengguna mengalahkan rekomendasi awal asisten. Baris yang menyebut rekomendasi ditolak/diganti tidak menjadi fitur aktif. Pengguna sudah mengonfirmasi rangkuman akhir dan meminta PRD lengkap sebelum implementasi.

## Penelusuran seluruh pertanyaan

| Pertanyaan | Keputusan terakhir / klarifikasi | Letak dalam PRD |
|---|---|---|
| Q1 | Masalah utama lupa tugas/deadline dan dokumentasi kurang jelas; reminder perangkat/WA dan delegasi; konteks Reo diminta lalu dibaca | §1, §10–12 |
| Q2 | Pilot Mediatek–Humas/Medhum karena pengguna kadiv Mediatek dan memahami alurnya | §2, §24 |
| Q3 | Desktop wajib bagi pengguna sasaran; awal Medhum, seluruh pengurus setelah fitur divisi siap; web akhirnya masuk tahap awal | §2, OPS-01, §24 |
| Q4 | Keberhasilan terutama mengurangi keterlambatan, termasuk rapat; ping membantu saat bekerja di laptop | §2.2, §12, §15 |
| Q5 | Reo AI agent lama; Space cukup bot. Tiap divisi dapat menghubungkan WA sendiri lewat Baileys | §10–11 |
| Q6 | Tugas minimal hasil yang diminta, satu PJ utama dan deadline; notes/notulensi ditambahkan | §7, §14 |
| Q7 | Rapat lengkap tetap scope, dikerjakan bertahap/per sesi; bukan ditunda seluruhnya | §15, §24 |
| Q8 | Integrasi AI ditolak untuk awal; future plan. Tidak membutuhkan AI gratis/berbayar | BOT-01, §25 |
| Q9 | Nomor khusus maupun pilihan divisi; nama dan style bot bisa dikustomisasi | BOT-02, BOT-05 |
| Q10 | Koneksi dan scheduler di server; bot Humas/Mediatek dapat terpisah; kapasitas perlu pengukuran, tanpa angka jaminan | BOT-03, NFR-01–03 |
| Q11 | Notes menjadi tugas lewat aksi dan pemeriksaan manusia, tanpa ekstraksi AI | NTE-03–05 |
| Q12 | Database aplikasi dan spreadsheet sinkron selama transisi; impor link/fetch berkala; tujuan app-only | §11 |
| Q13 | Command operasional serta custom command divisi, termasuk stiker dan `!damn` | §10.4 |
| Q14 | Rekomendasi satu bot bersama tidak dipakai: bot Humas di Humas+Medhum, bot Mediatek di Mediatek; Humas wajib follow-up H-4 | BOT-04, MED-07–08 |
| Q15 | Kustomisasi ringan nama pesan/bahasa/sapaan/template; command tersimpan mengirim stiker yang ditetapkan | BOT-05, CMD-01–02 |
| Q16 | Kepemilikan per bidang selama sinkronisasi; PJ desain wewenang kadiv Mediatek sesuai SOP | §9.1, §11.1 |
| Q17 | Follow-up H-4 otomatis disetujui mengikuti rekomendasi dan kesepakatan Humas/Litbang; catat waktu kirim | MED-07–08 |
| Q18 | Utamakan mengenali template broadcast Humas, menyelesaikan tahap konsep dan memberi notifikasi ke PJ desain; tidak wajib aksi/ID baru | WA-01–08 |
| Q19 | Temuan otomatis berbasis waktu konsep/desain, tetap perlu tinjauan; tidak diumumkan ke Medhum; mingguan per divisi dan quarter Litbang | §17 |
| Q20 | Auto-fetch Trello untuk konsep/caption selama transisi; hubungan ke spreadsheet | SYN-05, SYN-12 |
| Q21 | Arti broadcast: konfirmasi tahap penyerahan konsep, bukan selesai seluruh tanggung jawab Humas; tercakup dalam rangkuman akhir yang dikonfirmasi | §9.1, WA-03 |
| Q22 | Fokus siapa dan konsep yang ditambahkan; broadcast ulang mempertahankan waktu pertama, tidak mengulang semua notifikasi | WA-02–05 |
| Q23 | Klarifikasi terakhir: tanggal Humas selalu posting, deadline desain Mediatek H-2. Contoh pengurangan berantai sebelumnya sudah diganti Q27 | MED-01–05 |
| Q24 | Tidak wajib ID ketika kirim Drive. Boleh penyerahan sementara perlu tinjauan, satu tugas cocok atau antrean ambigu | WA-09–15 |
| Q25 | Bukti/aturan/tenggat/pihak terkait; keputusan dapat disahkan/dibatalkan dengan alasan; laporan pending/final dibedakan | EVA-01–10 |
| Q26 | Spreadsheet untuk kalender, Trello konsep/caption dan mapping kartu; future app-only tanpa Trello | SYN-01–12, §25 |
| Q27 | Tanggal Humas adalah posting; desain hanya bagi Mediatek. Posting 20 → desain 18, dihitung sekali | MED-01–05 |
| Q28 | Drive sementara dengan konfirmasi bot yang menyebut perlu tinjauan; hindari semua tugas selesai jika ambigu | WA-09–15 |
| Q29 | Web sederhana masuk awal; manfaatkan domain himasif.id | OPS-01, §24 |
| Q30 | Backup database terpisah dan diuji; spreadsheet salinan darurat, perubahan direkonsiliasi | OPS-02–05 |
| Q31 | Akses anggota/kadiv, ruang Medhum, Litbang evaluasi, BPH pemantauan; pekerjaan divisi tetap terpisah | §4, §6 |
| Q32 | Tidak perlu workflow revisi desain. Tinjauan berarti memastikan Drive/hasil cocok ke tugas, bukan approval mutu | TSK-06–08, WA-13, MED-09 |
| Q33 | Ping sekarang default/kustom, terkait tugas atau rapat; sudah lihat/snooze terpisah dari progres | REM-03–04 |
| Q34 | Fokus Windows+web; Go/MyGo desktop; Android berikutnya, bukan harus bersamaan | §2, ARC-01–04, §24 |
| Q35 | `app.himasif.id` sementara; nama brand dicari lebih lanjut | OPS-01, §19 |
| Q36 | Go backend, MyGo frontend web, Baileys Node terpisah; mobile akhirnya Flutter | ARC-01–03 |
| Q37 | Nama lintas periode dengan branding/logo tetap dan maskot default. SIFora bukan pilihan final | §19.2 |
| Q38 | Kriteria Android direvisi menjadi ringan/efisien, bukan cepat coding. Capacitor bukan keputusan final | ARC-03, ARC-08, §21 |
| Q39 | Satu konten bersama menghubungkan tugas Humas dan Mediatek, dengan tanggal/delegasi/PJ detail | §6, §9 |
| Q40 | Repository `himasif-space`, brand Space, maskot Ace; ruang per divisi | §1, §19.2 |
| Q41 | Tidak diwajibkan prototype pembanding; pilihan dari riset/dokumentasi/komunitas, uji implementasi tetap perlu | ARC-08, §21 |
| Q42 | Prioritas baterai idle, nyaman pada HP rendah, ukuran instalasi; mempertimbangkan lintas platform | §21, §20.1 |
| Q43 | Ruang bersama hanya pekerjaan terkait, anggota tetap akses seluruh Space divisinya, tugas sama juga tampil di jobdesk divisi dan pribadi | SPC-01–06 |
| Q44 | Flutter mobile disepakati, Android dulu; iOS kelak dengan lingkungan build macOS lokal/remote | ARC-03–04, §24 |
| Q45 | Anggota melihat jobdesk divisi dan memperbarui tugas sendiri; dapat mengajukan bantuan, kadiv meninjau | SPC-04, TSK-03 |
| Q46 | Reminder pribadi terpisah, privasi/berbagi ke kadiv dapat dipilih | §8 |
| Q47 | Akses otomatis Space divisi serta Medhum bagi seluruh Humas–Mediatek; onboarding/periode dikembangkan | ACC-05, §5 |
| Q48 | Kadiv mengundang, anggota mengaktifkan akun; anggota baru membuat akun saat menerima undangan | ACC-02–04 |
| Q49 | Satu akun lintas periode, jabatan/keanggotaan/akses terpisah per periode | ACC-01, §5 |
| Q50 | Satu akun admin organisasi diteruskan lewat kredensial; bukan admin pribadi banyak orang | ACC-12–13, PER-07 |
| Q51 | Reminder privat default; bisa toggle berbagi kapan saja; default baru tidak membuka reminder lama | PRI-01–05 |
| Q52 | Undangan diikat email; data email calon/pengurus tersedia; link boleh dibagikan WA | ACC-02–04 |
| Q53 | Pemilih periode; pengurus lama baca arsip, pengurus baru perlu izin kadiv; bukan akses otomatis semua arsip | PER-01, PER-03–05 |
| Q54 | Serah terima mencakup pengelolaan dan arsip; tugas tersisa ditutup/diteruskan eksplisit walaupun biasanya sudah selesai | PER-06–09 |
| Q55 | Share reminder ke orang yang dipilih, penerus/45 tidak mewarisi otomatis; kebutuhan pengganti sementara muncul | PRI-03–05, ACC-08–09 |
| Q56 | Role kustom dan subdivisi disepakati. Nama “Plt. Kadiv” ditolak; gunakan **45**, setara operasional kadiv tanpa pengaturan role/akses | ACC-06–11 |
| Q57 | Pendamping berhak operasional; 45 juga boleh mengelola/kustomisasi WA. Role/akses tetap kadiv asli | §4.2, BOT-06 |
| Q58 | 45 tanpa rentang waktu, sampai dicopot. Pilihan kewenangan tersedia, larangan role/akses selalu berlaku | ACC-08–10 |
| Q59 | Kadiv aktif memberi akses arsip divisi; Medhum sesuai ruang bersama, privasi tetap | PER-04–05 |
| Q60 | Maksimal satu pemegang 45 aktif per divisi; pendamping dapat lebih dari satu | ACC-08 |
| Q61 | Bawaan **H-2, H-1, H-0**, bukan hanya H-1/H-0; bisa diubah per tugas/divisi | §12.1 |
| Q62 | Tutup jendela ke tray, pilihan autostart, keluar eksplisit; toast kanan bawah dan bel ringan kustom | DSK-01–05, SND-01–04 |
| Q63 | Rapat lengkap: jadwal/peserta/lokasi/reminder/ping/notes/kehadiran, waktu datang dikonfirmasi penyelenggara | §15 |
| Q64 | Suara/volume pilihan penerima, bel bawaan, file sendiri; satu kejadian satu bel | SND-01–04 |
| Q65 | Overdue harian sampai penyerahan/tutup, dapat diatur; tidak otomatis pelanggaran final | §12, §17 |
| Q66 | Cache offline, progres/notes antre sinkronisasi, indikator tidak ada koneksi dan belum tersimpan cloud | OFF-01–10 |
| Q67 | Ace opsional, pindah posisi, mode tersembunyi/tepi layar dengan hover seperti Wispr Flow, reminder tetap lewat Windows | ACE-01–09 |
| Q68 | Konflik bidang berbeda bisa digabung; bidang sama simpan kedua perubahan dan minta penyelesaian | OFF-05–09 |
| Q69 | Rich notes, template rapat/jadwal/lainnya, simpan template; satu editor, pembaca/komentar, jadikan tugas tanpa AI | NTE-01–09 |
| Q70 | Ace default, pilih/impor gambar transparan atau animasi sederhana; editor penuh lanjutan | ACE-01, ACE-07 |
| Q71 | Bawaan pukul 06.00 WIB, dapat diubah per divisi/tugas; jam deadline berbeda | §12.1, REM-10–11 |
| Q72 | Rapat H-1, satu jam dan 15 menit sebelum; hanya slot relevan jika dibuat mendadak | §12.1, REM-06 |
| Q73 | Tugas organisasi ke perangkat PJ+WA ruang; pribadi hanya perangkat pemilik; grouping dan pilihan kanal ping | REM-02–04, PRI-06 |
| Q74 | Fondasi → pekerjaan → desktop → Medhum/bot → operasional → Flutter; web awal, backup dasar sejak data nyata | §24, implementation-plan.md |

## Koreksi yang tidak boleh hilang saat implementasi

1. **Tanggal Humas = posting.** Penjelasan awal yang terkesan mengurangi 20→18→16 bukan aturan final.
2. **Kadiv Mediatek menetapkan PJ desain.** Ide awal Humas langsung menetapkan bukan kebijakan wewenang final.
3. **Perlu tinjauan hasil = pencocokan bukti.** Jangan membangun workflow revisi wajib dari usulan awal.
4. **Temuan SOP otomatis belum final.** Handoff Reo melarang auto-flag final karena false positive; keputusan baru membolehkan temuan awal dengan tinjauan dan audit.
5. **Bot awal tanpa AI.** Handoff agent bukan alasan menambahkan LLM/API AI.
6. **Bot Humas di Medhum.** Jangan menambahkan bot Mediatek di grup sama dan menggandakan reminder.
7. **45, bukan Plt.** Tanpa kedaluwarsa otomatis; boleh kelola WA, tidak boleh kelola role/akses.
8. **Satu admin organisasi.** Tidak mengganti pilihan pengguna menjadi akun admin per pengurus tanpa keputusan baru.
9. **Semua anggota melihat Space divisi.** Jobdesk saya bukan satu-satunya tempat kerja pengguna.
10. **Arsip perlu izin untuk pengurus baru.** Tidak membuka otomatis seluruh data periode sebelumnya.
11. **Berbagi reminder ke individu.** Jabatan baru tidak mewarisi akses pribadi secara otomatis.
12. ~~**Flutter sudah dipilih.**~~ **Dicabut 25 Nov 2026 (owner, no. 16):** tanpa Flutter. Mobile memakai PWA dari aplikasi web yang sama sambil menunggu MyGo mendukung mobile (ARC-03 direvisi). Lihat K-16.
13. **Windows+web awal.** Web tidak lagi seluruhnya future plan. Tahap mobile berikutnya adalah PWA, bukan Flutter (koreksi 12).
14. **Brand sudah dipilih.** Space/Ace/himasif-space menggantikan semua kandidat nama terdahulu.
15. **H-2/H-1/H-0 pukul 06.00 WIB.** Jangan membawa bawaan Reo H-1/H-0 atau usulan asisten yang belum dikoreksi.
16. **Overdue harian dan rekap divisi.** Window tujuh hari dan DM pemilik pada Reo bukan kebijakan baru Space.
17. **Tahapan tidak menghapus scope.** Rapat, notes dan template tetap ada; AI/CMS/fitur TBC tetap dicatat sebagai lanjutan.
18. **Ace = Dynamic Island (11 Nov 2026, owner).** Maskot bintang dan jendelanya (mengambang/tepi layar, impor PNG/GIF) dihapus; ACE-02–07 di PRD tidak berlaku lagi. Ace hidup sebagai pil bermata di Dynamic Island.
19. **Pemantauan BPH (16 Nov 2026, owner; menutup OPEN-15).** Izin `org.monitor` per akun dari admin untuk BPH (Ketum, Sekretaris, Bendahara; tanpa Waketum), per periode. Rancangan canvas yang menyebut "hanya-baca", "komentar dan lampiran tertutup" dan "isi notulen tidak dibuka" diganti keputusan di bawah. Rinciannya di PRD §4.4 (MON-01–08).

## Keputusan owner 16 November 2026 — OPEN-15 (pemantauan BPH)

| # | Pertanyaan canvas | Keputusan | PRD |
|---|---|---|---|
| 1 | Ketum saja atau seluruh BPH? | Seluruh BPH, diberikan admin per akun; pengganti jabatan tidak mewarisi | MON-01 |
| 2 | Judul saja, atau deskripsi, bukti, komentar? | Lengkap: tugas dengan deskripsi, bukti/lampiran dan komentar. Catatan privat dan reminder pribadi selalu tertutup | MON-02 |
| 3 | Boleh membuka notulensi divisi lain? | Boleh | MON-03 |
| 4 | Divisi diberi tahu saat dibuka? | Tidak (privat); setiap akses tetap masuk log audit yang dilihat admin | MON-04 |
| 5 | Boleh bertindak? | Boleh: ping kadiv dan menyetujui/meninjau di tempat kadiv dapat; tercatat sebagai tindakan pemantau | MON-05 |
| 6 | Berlaku per periode? | Ya, dicabut otomatis saat periode ditutup | MON-06 |

Penerapan teknis: [ADR 0002](adr/0002-pemantauan-bph.md).

Tambahan 25 Nov 2026 (K-09): pemantau juga melihat **NIM** anggota semua divisi yang dipantaunya, dan akun admin organisasi bersama boleh **membaca** isi tugas dan rapat semua divisi. Keduanya sudah perilaku kode; keputusan ini mengesahkannya.

## Status keputusan vs rincian teknis

Seluruh pertanyaan terpetakan; jawaban yang berkembang dibaca bersama koreksi terakhir dan konfirmasi final pengguna. Parameter teknis yang belum dibahas tercatat sebagai `OPEN-01` sampai `OPEN-16` dalam PRD (OPEN-15 ditutup 16 Nov 2026), bukan disisipkan sebagai keputusan terselubung. Paragraf ini ditulis sebelum implementasi (27 Okt 2026); keadaan terbaru ada di bagian di bawah.

## Keputusan owner 25 November 2026 — menuju 1.0.0

Sumber: note enowX "Audit Space" (`5bda2328ea62`) bagian "Keputusan owner (25 Nov)", "putaran kedua" dan "nomor bot", serta rencana kerja (`8d4b128e8a55`). Nomor K-xx mengikuti nomor pertanyaan owner; huruf R menandai putaran kedua dan lanjutan. Baris berlabel **ikut rekomendasi** diputuskan owner dengan menerima rekomendasi yang ditulis di note. Kode yang belum mengikuti keputusan disebut di kolom "Item"; keputusan tidak berarti fiturnya sudah ada.

### Arah rilis

| # | Keputusan | Item | Acuan |
|---|---|---|---|
| K-01 | **Stabil** = rilis yang siap dipakai Mediatek, Humas dan BPH, berjalan penuh dan ramah pengguna awal, dengan alur Medhum jalan lintas divisi, sehingga anggotanya bisa diundang. Urutan uji: Mediatek dulu, baru Humas, alur Medhum, dan BPH | F1-24, F1-19, F1-26 | PRD §2.3 |
| R-01 | **Stabil = 1.0.0**, terbit sebelum pengurus baru mulai, **paling lambat Senin 7 Des 2026**. Nomor versi selama pengembangan bebas (mis. 0.4.6-rc.10, 1.0.0-rc.1). Jadwal: 1.0.0-rc.1 Rab 2 Des, 1.0.0 Sab 5 Des | F1-13 | PRD §2.3, §24.1 |
| K-01a | **Medhum bukan divisi** (koreksi owner). Medhum adalah alur bersama Mediatek + Humas: Humas merencanakan konten (broadcast) → tugas desain ke PIC Mediatek dengan Deadline → ACC bersama → posting. Space bersama `medhum` tetap model datanya | F1-28 | PRD §3, §9 |
| K-02 | **Pergantian periode tidak dijalankan di Space.** Periode 2025/2026 dipakai untuk uji pengguna; pergantian pengurus paling lambat 7 Des 2026 | F0-16 | PRD §5 |
| R-02 | **DB stabil mulai kosong** dengan periode 2026/2027; penguji diundang ulang. Data DB uji tidak dipindah | F1-22, F0-16 | PRD §18 OPS-11 |
| R-03 | **`tiyoouw.app` dipertahankan sebagai instans uji** (`space.tiyoouw.app`). Akun demo tetap di sana dan **tidak pernah** ada di instans stabil | F1-22, F0-01 | PRD §18 OPS-11, [ADR 0003](adr/0003-instans-dan-sesi-1-0.md) |
| K-03 | Akun demo pilot belum dirotasi. Risiko dicatat; penutupannya syarat sebelum DB stabil dibuka (tidak ada akun demo, data `[DUMMY]` atau kredensial yang pernah ter-commit di instans stabil) | F0-01, F1-22 | — |
| K-18 | **Domain stabil `space.himasif.id`**, sementara tetap di tc-vps; migrasi server tahun depan. Menggantikan `app.himasif.id` (Q35) | F1-21 | PRD OPS-01 |
| R-04 | **DNS himasif.id tetap di IDCloudHost** (akun owner), tidak dipindah ke Cloudflare. Owner menambah record manual lewat cPanel: `CNAME space`, `TXT _cf-custom-hostname.space`, `TXT _acme-challenge.space` (jalur Cloudflare for SaaS) | F1-21 | ADR 0003 |

### Medhum (putaran kedua)

| # | Keputusan | Item | Acuan |
|---|---|---|---|
| R-05 | **Deadline desain = tanggal posting − 2 hari.** Tanggal dalam broadcast Humas adalah tanggal posting. Sama dengan kode sekarang; menegaskan koreksi 1 dan MED-01–02 | — | PRD §9.2 |
| R-06 | **PIC Mediatek ditetapkan kadiv Mediatek di awal bulan**; broadcast mengikuti penetapan itu. `pj med` di broadcast dibaca untuk dicocokkan, bukan untuk menetapkan. Sama dengan kode sekarang; menegaskan koreksi 2 | F1-06, F1-28 | PRD §9.1, WA-16 |
| R-07 | **ACC desain bersama** (ikut rekomendasi): satu ACC cukup dari salah satu: PJ Humas konten itu, pengelola Humas (kadiv/45), atau pengelola Mediatek (kadiv/45, pemilik tugas). PIC desain tidak boleh meng-ACC karyanya sendiri. "Minta perbaikan" boleh dari orang yang sama dan wajib dengan catatan. Jejak: siapa, dari sisi mana, dan kapan; tampil di konten dan tercatat di riwayat tugas dan audit. Konten baru bisa ditandai diposting setelah ACC. **Mengubah koreksi 3** hanya untuk tugas desain Medhum: di sana tinjauan adalah ACC bersama; tugas lain tetap pencocokan bukti oleh pengelola | F1-28 | PRD §9.4 MED-10–14 |
| R-08 | **Reo tetap jalan.** Pindah penuh ke Space tidak mendesak (awalnya Reo adalah Hermes milik owner) | F2-16 | PRD §11.2 |

### Nomor bot (25 Nov, lanjutan; menggantikan rekomendasi sebelumnya untuk F1-19/F1-22)

| # | Keputusan | Item | Acuan |
|---|---|---|---|
| R-09 | Bot Space **memakai nomor Reo** (Reo = Hermes milik owner). Selama Reo jalan, dua bridge (Hermes dan Space) tertaut ke nomor yang sama sebagai perangkat tertaut (multi-device) | F1-19, F1-22 | PRD BOT-12, ADR 0003 |
| R-10 | Untuk uji sudah ada **grup Test**; Reo/Hermes sudah dilarang merespons di grup itu | F1-19 | PRD BOT-12 |
| R-11 | Keduanya wajib memakai **allowlist grup**: Space hanya merespons di grup Test, lalu di grup yang dipindahkan; Reo tidak merespons di grup yang sudah dipindah ke Space. **Cutover per grup**, bukan sekaligus. Dua sistem tidak pernah melayani satu grup bersamaan (OPS-08) | F1-19, F2-16 | PRD BOT-12–13 |

### Operasi dan keamanan

| # | Keputusan | Item | Acuan |
|---|---|---|---|
| K-05 | Pemegang akses server, vault dan rilis sekarang hanya owner; diserahkan ke Rahardan atau kadiv Mediatek baru setelah live | F3-08, F0-12 | — |
| K-06 | **Alarm lewat email** ke owner, lalu Rahardan dan kadiv baru: API mati, backup gagal, disk hampir penuh, bot WA perlu dipasangkan ulang | F0-13 | PRD OPS-13 |
| K-07 | Repo GitHub boleh diberi aturan `main`, Dependabot dan secret scanning | F0-02 | — |
| K-09 | **Privasi:** pemantau BPH boleh melihat NIM semua divisi yang dipantaunya; akun admin organisasi bersama boleh membaca isi tugas dan rapat. Kode tidak berubah. Rekomendasi: baca oleh admin diaudit kelak (F2-09), karena akunnya dipakai bergantian | F0-08 | PRD MON-09, ACC-14; [ADR 0002](adr/0002-pemantauan-bph.md) |
| K-10 | **Retensi pesan WA masuk: 1 hari**, untuk mengejar Command yang terlewat saat server down. Bila tertinggal banyak, bot mengirim satu pesan maaf dan meminta kirim ulang | F1-11 (1.0.x) | PRD OPS-12 |
| R-12 | **RPO 24 jam** (backup harian 02.00 WIB, ditambah backup sebelum tiap deploy dan migrasi); **RTO 4 jam** sejak owner tahu, antara 07.00–22.00 WIB (di luar itu dimulai pagi berikutnya); **retensi 14 harian + 8 mingguan** di luar tc-vps. Sesi WA tidak termasuk RTO (pairing ulang butuh pemegang HP bot). Bila gladi melebihi 4 jam, langkahnya yang diperbaiki, bukan angkanya. Menutup OPEN-11 | F0-11 | PRD OPS-05 |
| K-08 | Izin pemantau saat diganti di tengah periode tetap berlaku sampai admin mencabut; karena BPH berganti bersama periode (izin dicabut otomatis), cukup jaring pengaman berprioritas rendah (ikut rekomendasi) | F0-05 | PRD MON-06 |

### Produk

| # | Keputusan | Item | Acuan |
|---|---|---|---|
| K-13 | **Istilah baku:** "Hasil yang diharapkan", "Reminder", "Deadline", "Command", "Ace (Dynamic Island)", "Notulensi" untuk hasil catatan rapat, "notulen" untuk orang yang mencatat. Penggantian di seluruh aplikasi menyusul (1.0.x); dokumen baru memakai istilah ini | F1-08 | PRD §3 (istilah baku) |
| K-14 | **BPH untuk 1.0.0:** kontrol sederhana dan rapat: Pemantauan organisasi, Rapat BPH dan Rapat pengurus, ringkasan mingguan, ping kadiv. Paket BPH lanjutan menjadi future upgrade | F1-26 | PRD §25 |
| K-15 | **Kebutuhan divisi** digali lewat lima form grill-me (Mediatek, Humas, gabungan Medhum, BPH, Litbang); jawaban tidak menahan 1.0.0. Paling banyak satu modul baru per rilis minor. **Space fokus Reminder dan tidak berperan terhadap CMS** | F2-12 | PRD §25 |
| K-16 | **Mobile tanpa Flutter.** PWA dari aplikasi web yang sama sambil menunggu MyGo mendukung mobile. Mencabut koreksi 12 dan merevisi ARC-03 | F1-20, F2-14 | PRD ARC-03, ADR 0003 |
| K-17 | **Litbang belum ikut pilot.** Arahnya deteksi otomatis tanpa manusia (kelak). SOP follow-up H-4 digantikan Reminder Space | F1-25, F2-15 | PRD §17 |
| R-13 | **Menu SOP disembunyikan sampai Litbang ikut, tetapi disiapkan:** menu Evaluasi SOP, follow-up H-4 dan rekap SOP tidak tampil dan tidak berjalan bila divisi tidak punya kebijakan SOP aktif; pengelola SOP tetap bisa menyalakannya tanpa rilis baru (siapa pengelolanya: lihat S-01) | F1-25 | PRD §17 EVA-11 |
| K-04 | **Template broadcast Humas** dari jawaban owner menjadi acuan parser: `N. <konsep>, pj humas @nama, pj med @nama (19 nov) <catatan>`, judul bulan dalam kurung siku, bagian `DADAKAN`, catatan `tanggal = DL` | F1-06 | PRD §10.2 WA-16 |
| K-11 | **"Tetap masuk di perangkat ini"** di web (ikut rekomendasi): pilihan di layar masuk, bawaan mati; token disimpan di `localStorage` hanya bila dicentang; keluar akun menghapusnya. Merevisi baris penyimpanan token web di ADR 0001 | F2-01, F0-06 | ADR 0003 |
| K-12 | **Nomor tugas di Command WA** (ikut rekomendasi): `!done T12` dan `#T12` diterima; UUID lama tetap diterima. Untuk 1.0.0 cukup `!done` dan `!cek`. Catatan "tidak dulu" di canvas A tahap 6 dicabut | F2-02 | PRD CMD-07 |
| K-19 | **Authenticode belum** (ikut rekomendasi). Peringatan SmartScreen saat pemasangan pertama diterima, asal panduan pasang jelas; ditinjau lagi sesudah 1.0.0 | F1-23 | PRD OPS-09 |
| K-20 | **Note lama ditandai arsip** dengan tautan ke `docs/`, bukan disinkronkan. Repo adalah sumber kebenaran (ikut rekomendasi) | F1-27 | — |

### Yang masih menunggu konfirmasi owner

Rekomendasinya tertulis di note rencana; sampai dijawab, perlakukan sebagai **belum diputuskan**:

- ~~Cloudflare for SaaS tersedia di akun Cloudflare owner?~~ **Fakta (dicek 26 Nov 2026):** tersedia di paket Free; zona `tiyoouw.app` sudah memakainya untuk newsletter. Jalur `space.himasif.id`: bagian "Jalur domain `space.himasif.id` (F1-21)" di bawah (disetujui, dijalankan).
- Instans mana yang menautkan nomor bot (R-09) dan apakah instans uji berjalan tanpa bridge setelah stabil dibuka (F1-22).
- Kesediaan meninjau ±3 PR per hari dan menjalankan uji 3–4 Des; bila tidak, pemangkasan sesuai urutan di note rencana.

Rekomendasi ACC bersama (R-07) dan "bot Space tidak masuk grup yang dilayani Reo" sudah tercakup oleh R-07 dan R-11.

## Keputusan owner 26 November 2026 — SOP disusun Litbang

Sumber: pesan GOA atas nama owner, 26 Nov 2026. Keputusannya berlaku sekarang. **Kodenya belum diubah**: usulan dan estimasinya ada di bawah, dan pekerjaannya menjadi F2-17 di note rencana (`8d4b128e8a55`).

| # | Keputusan | Item | Acuan |
|---|---|---|---|
| S-01 | **SOP dibuat oleh Litbang**, bukan oleh Humas atau Mediatek | F2-17 | PRD §17 |
| S-02 | Di awal periode ada **rapat Medhum + Litbang** untuk menyepakati SOP. Setelah disepakati, **SOP tidak diganti lagi selama periode itu** | F2-17 | PRD §17 |
| S-03 | SOP Medhum 25/26 yang berlaku masih versi lama. Untuk periode 2026/2027 SOP disesuaikan dengan Space. Ringkasannya akan ditaruh GOA di note; PDF aslinya ada di PC owner | F2-15, F2-17 | — |
| S-04 | **(27 Nov 2026) Reminder H-4 dan H-12 jam berjalan tanpa menu SOP.** Kabar di aplikasi dan pesan pribadi, untuk konten Medhum: H-4 ke PJ konten dan PIC desain (follow-up SOP 7.14), H-12 jam ke PIC desain (desain final SOP 7.19). Hanya Reminder, bukan penilaian pelanggaran | SOP-M7 (gelombang 2) | SOP Medhum 25/26 7.14, 7.19; PRD §17 |

S-01 mengubah R-13: kalimat "admin tetap bisa mengaturnya" diganti. Litbang yang mengatur SOP; admin organisasi hanya membaca dan membuka kunci (usulan di bawah).

S-04 mengubah R-13 untuk kedua Reminder ini saja: R-13 tidak lagi mensyaratkan kebijakan SOP aktif untuk follow-up H-4. Menu Evaluasi SOP, temuan dan rekap SOP tetap tersembunyi sampai kebijakan aktif (R-13, S-01). Sejalan dengan K-17 ("follow-up H-4 digantikan Reminder Space"). Belum dibangun; dikerjakan di gelombang 2.

### Kode sekarang (dicek 26 Nov 2026)

- **Divisi Litbang sudah ada** (`internal/seed/seed.go`, slug `litbang`). Tidak ada peran khusus Litbang: anggotanya memakai peran biasa (kadiv, 45, anggota).
- **Kebijakan SOP** (`sop_policies`, migrasi `0012`) dibuat per periode × divisi, hanya untuk Humas dan Mediatek. Kebijakan dapat **diubah kapan saja**. Tiap simpan menaikkan `version`, mencabut persetujuan bot, menandai temuan untuk dicek ulang, dan tercatat di audit. Status "disepakati" atau "terkunci" belum ada.
- **Pengatur kebijakan:** hanya kadiv divisi itu sendiri (`loadSOPAccess` di `internal/server/sop_access.go`: `configure = peran Kadiv`). Kadiv Humas mengatur SOP Humas, kadiv Mediatek mengatur SOP Mediatek.
- **Akses Litbang** hanya lewat izin evaluator (`sop_evaluator_grants`) yang **diberikan kadiv Humas atau Mediatek**. Litbang bisa membaca, meninjau temuan, dan menyetujui "pemenuhan lewat bot". Litbang **tidak bisa** mengubah kebijakan.
- **Admin organisasi tidak punya akses SOP sama sekali**: `loadSOPAccess` keluar lebih awal untuk admin, jadi tidak bisa membaca maupun mengatur.

Jadi arah kewenangannya sekarang terbalik dari S-01: divisi yang dievaluasi menyusun SOP-nya sendiri dan memberi Litbang izin masuk.

### Usulan (menunggu owner), mengikuti usulan GOA

1. **Penyusun: pengelola Litbang** (kadiv dan 45 Litbang periode itu). Mereka mengatur kebijakan Humas dan Mediatek. Kadiv Humas dan Mediatek tetap **bisa membaca** kebijakan divisinya, tetapi tidak mengubahnya.
2. **Status per periode: Draf → Disepakati (terkunci).**
   - Selama Draf, pengelola Litbang bebas mengubah kebijakan.
   - Saat mengunci, wajib diisi dasar kesepakatan: tanggal rapat Medhum + Litbang dan catatan singkat. Kunci berlaku untuk **kedua kebijakan sekaligus** (Humas dan Mediatek), karena SOP Medhum adalah satu dokumen.
   - "Otomatisasi aktif" hanya bisa dinyalakan setelah terkunci. Ini sejalan dengan R-13: tidak ada perilaku SOP tanpa kebijakan aktif, dan kebijakan aktif selalu yang sudah disepakati.
3. **Perubahan setelah terkunci hanya lewat buka kunci oleh admin organisasi**, dengan alasan wajib. Buka kunci tercatat di audit dan di riwayat kebijakan (siapa, kapan, alasan). Kebijakan kembali ke Draf; otomatisasi berhenti sampai dikunci lagi. Ini pengecualian, bukan jalur biasa (S-02).
4. **Admin organisasi bisa melihat** kebijakan, status kunci, temuan dan rekap SOP semua divisi, tanpa bisa mengubah isi kebijakan. Dengan begitu `loadSOPAccess` tidak lagi memblokir admin sepenuhnya.
5. **Izin evaluator disederhanakan:** pengelola Litbang otomatis menjadi evaluator Humas dan Mediatek, sehingga tidak perlu izin dari divisi yang dievaluasi. Izin manual tetap ada untuk anggota Litbang non-pengelola dan untuk baca BPH; yang memberi izin adalah pengelola Litbang.

**Pertanyaan untuk owner** (rekomendasi di kurung):

- Perlukah kadiv Humas dan Mediatek ikut menekan "setuju" sebelum kunci berlaku? (Tidak untuk F2-17: cukup dasar kesepakatan dicatat Litbang; persetujuan dua sisi bisa ditambah kelak.)
- Bolehkah "Otomatisasi aktif" dimatikan atau dinyalakan lagi tanpa buka kunci, misalnya saat libur? (Boleh, oleh pengelola Litbang dengan alasan tercatat, karena isi SOP tidak berubah.)
- Apakah anggota Litbang biasa juga boleh menyusun draf? (Tidak; cukup kadiv dan 45.)

### Perkiraan perubahan (F2-17)

| Bagian | Berkas | Isi | Perkiraan |
|---|---|---|---|
| Skema | migrasi baru (nomor berikut setelah `0040`) | tabel `sop_period_agreements` (periode, status, dikunci oleh/kapan, dasar kesepakatan) dan riwayat buka kunci | 0,25 hari |
| Server | `internal/server/sop_access.go`, `sop_policy.go`, `server.go`, `internal/store/sop.go` | kewenangan baru, tolak simpan saat terkunci, endpoint kunci dan buka kunci, baca untuk admin, evaluator otomatis Litbang, audit | 0,75 hari |
| API | `internal/api/sop.go` | field tambahan (status, terkunci, `CanLock`, `CanUnlock`); hanya penambahan, aman untuk klien lama | kecil |
| UI | `internal/appui/sop_forms.go`, `sop_view.go`, `sop_menu.go`, `settings_nav.go` | penanda Draf/Terkunci, tombol kunci (Litbang) dan buka kunci (admin, dengan alasan), mode baca untuk kadiv Humas/Mediatek dan admin | 0,5 hari |
| Tes dan dokumen | tes DB server, tes `appui`, PRD §17, `docs/handoff/sop-workflows.md` | | 0,5 hari |

Total sekitar **2 hari kerja satu session, ukuran M**. Risiko: kebijakan pilot yang sudah ada di DB uji dibuat oleh kadiv Humas/Mediatek; migrasi menandainya Draf tanpa mengubah isinya. DB stabil mulai kosong (R-02), jadi tidak ada data lama di sana. Karena menu SOP tersembunyi (R-13) dan Litbang baru ikut periode depan (K-17), F2-17 **tidak menahan 1.0.0**: bisa di gelombang 2 bila ada session kosong, atau di 1.0.x.

## Jalur domain `space.himasif.id` (F1-21): disetujui, dijalankan

**Status: dijalankan, 26 Nov 2026.** Domain aktif dan sertifikat terbit; sementara menjawab 404 sampai F1-22. Owner memilih **A** (zona SaaS `tiyoouw.my.id`). Karena instans stabil (F1-22) belum ada, owner memilih origin sementara yang menjawab **404**, supaya record cPanel dan sertifikat siap lebih dulu. Pengujian tetap di `space.tiyoouw.app`. Langkah 1 dan 6 di bawah menunggu F1-22.

| Langkah | Hasil 26 Nov 2026 |
|---|---|
| 2. Tunnel tc-vps | Berkas lokal `~/.config/himasif-space-pilot/cloudflared.yml` (cadangan `.bak-20261126-f1-21`): aturan `space.himasif.id` dan `origin-space.tiyoouw.my.id` → `http_status:404`, sebelum aturan penutup, dengan komentar TODO F1-22. `ingress validate` OK. **Tunnel belum di-restart** karena ada deploy rc ke instans uji; sampai restart berikutnya kedua host tetap 404 lewat aturan penutup, jadi perilakunya sama. Aturan `space.tiyoouw.app` → `8788` tidak berubah |
| 3. DNS `tiyoouw.my.id` | CNAME `origin-space` (berproksi) → tunnel tc-vps `56423224-….cfargotunnel.com`; `https://origin-space.tiyoouw.my.id/` menjawab 404 |
| 4. Fallback origin | `origin-space.tiyoouw.my.id`, status **active** |
| 5. Custom hostname | `space.himasif.id`, DV, validasi TXT, CA Google Trust Services, min TLS 1.2; status **pending** sampai owner memasang record |
| Record cPanel (owner) | Dipasang owner 26 Nov 2026: CNAME `space` → `origin-space.tiyoouw.my.id`, TXT `_cf-custom-hostname.space`, TXT `_acme-challenge.space`. Dicek `dig +tcp` ke 1.1.1.1, 8.8.8.8, `ns01`/`ns02.cloudhost.id`: ketiga nilai sama persis |
| Verifikasi 26 Nov 2026 | Custom hostname **active**, SSL **active**. `https://space.himasif.id/` menjawab 404 lewat Cloudflare dengan sertifikat sah (CN `space.himasif.id`, Google Trust Services WE1, berlaku sampai 24 Feb 2027, diperbarui otomatis oleh Cloudflare). Wildcard `*.himasif.id` tetap menjawab; `himasif.id` 200; `preview.himasif.id` (record sendiri) tidak berubah; `space.tiyoouw.app` 200 |
| Dicek sebelum dan sesudah | `space.tiyoouw.app/api/health` 200; `hermes.tiyoouw.my.id/health` 200; `news.tiyoouw.com` 404 di `/` (memang jawaban gateway newsletter); fallback `tiyoouw.app` tetap `origin-news.tiyoouw.app` aktif, `news.tiyoouw.com` tetap aktif. Zona `tiyoouw.app` tidak diubah |

Nilai TXT yang persis ada di note Rencana (F1-21) dan diberikan ke owner. Nilai validasi sertifikat berlaku 14 hari (CA Google, menurut dokumen Cloudflare); bila kedaluwarsa, worker mengambil nilai baru. `himasif.id` tidak punya record CAA.

**TODO F1-22:** arahkan kedua aturan tunnel ke port instans stabil (bukan `8788`, R-03), restart `himasif-space-pilot-tunnel`, lalu jalankan langkah 6.

### Usulan awal (riset 26 Nov 2026)

Riset hanya-baca 26 Nov 2026 lewat API Cloudflare (token vault `cloudflare-tiyo`), dokumen resmi Cloudflare, dan `dig +tcp`. **Tidak ada yang diubah di Cloudflare, DNS, atau tunnel.**

### Fakta

- **Zona di akun Cloudflare owner, semuanya paket Free.** `tiyoouw.app` aktif. `tiyoouw.my.id` aktif dan dipakai Hermes (`hermes.tiyoouw.my.id`), beberapa app di tc-vps, dan Vercel. Fitur custom hostname di zona itu terbaca, tetapi fallback origin belum diisi dan belum ada custom hostname.
- **`tiyoouw.app`:** fallback origin `origin-news.tiyoouw.app` (aktif, ke tunnel `homeserver-girli`) dan satu custom hostname `news.tiyoouw.com` (aktif, tanpa custom origin). `space.tiyoouw.app` (instans uji) lewat tunnel tc-vps `himasif-space-feedback01-pilot` ke `127.0.0.1:8788`. Konfigurasi tunnel itu **lokal** (berkas di tc-vps), bukan diatur dari dasbor.
- **Kuota Cloudflare for SaaS di paket Free:** 100 custom hostname gratis, lalu $0,10 per hostname. Sumber: [developers.cloudflare.com/cloudflare-for-platforms/cloudflare-for-saas/plans/](https://developers.cloudflare.com/cloudflare-for-platforms/cloudflare-for-saas/plans/).
- **Custom origin per hostname (`custom_origin_server`) tersedia di Free**, menurut tabel paket yang sama. Yang khusus Enterprise hanya *SNI rewrite*, dan itu tidak kita butuhkan. Akibatnya, keterangan sebelumnya di register dan ADR 0003 ("fallback origin hanya satu, jadi tidak bisa") terlalu sempit: zona `tiyoouw.app` pun bisa melayani Space dengan custom origin, tanpa menyentuh fallback newsletter.
- **CNAME biasa tanpa SaaS tidak jalan.** Domain di luar Cloudflare yang CNAME ke host berproksi Cloudflare akan mendapat Error 1001; solusi resmi Cloudflare adalah Cloudflare for SaaS ([error 1001](https://developers.cloudflare.com/support/troubleshooting/http-status-codes/cloudflare-1xxx-errors/error-1001/)).
- **`himasif.id`** memakai DNS IDCloudHost (`ns01/ns02.cloudhost.id`). Saat ini `space.himasif.id` sudah menjawab A `162.0.227.145` dan `104.192.1.244` lewat **record wildcard** `*.himasif.id` (nama acak seperti `_cf-custom-hostname.space` juga menjawab IP yang sama). Record eksplisit untuk `space` akan menimpa wildcard itu untuk nama `space` saja.

### Pilihan

| | A. Zona SaaS khusus Space di `tiyoouw.my.id` (usulan GOA) | B. Custom origin di `tiyoouw.app` | C. Tanpa Cloudflare: A record ke tc-vps |
|---|---|---|---|
| Cara | aktifkan custom hostname di `tiyoouw.my.id`, fallback origin `origin-space.tiyoouw.my.id` → tunnel tc-vps | tambah `space.himasif.id` di `tiyoouw.app` dengan custom origin `origin-space.tiyoouw.app` → tunnel tc-vps | `space A 43.157.226.23`, TLS Let's Encrypt di tc-vps |
| Bisa di Free | ya | ya | ya |
| Newsletter dan instans uji | tidak tersentuh sama sekali | fallback tidak berubah, tetapi zona uji jadi ikut melayani stabil | tidak tersentuh |
| Bila salah atur | jatuh ke fallback milik Space sendiri | bila custom origin hilang, jatuh ke fallback newsletter (tunnel homeserver menjawab 404) | situs mati |
| Record di cPanel | CNAME + 2 TXT | CNAME + 2 TXT | 1 A |
| Saat pindah server (Fase 3) | cPanel tidak disentuh, cukup tunnel | cPanel tidak disentuh | owner mengubah A di cPanel lagi |
| Lainnya | | | port 443 tc-vps dibuka langsung, tanpa perlindungan Cloudflare |

**Rekomendasi: A.** Stabil terpisah dari zona uji dan newsletter, salah atur gagal secara tertutup, dan bila server pindah tahun depan record di cPanel tidak perlu diubah lagi. B tetap sah dan teruji tersedia, jadi menjadi cadangan bila owner tidak mau memakai `tiyoouw.my.id`. C tidak disarankan.

### Langkah bila A disetujui

**Worker** (butuh izin owner; token `cloudflare-tiyo` harus bisa menulis di `tiyoouw.my.id`, dan hak tulisnya belum dicek):

1. Pastikan instans stabil (F1-22) sudah berjalan di tc-vps, dengan port yang berbeda dari instans uji `8788`.
2. Tunnel tc-vps (`himasif-space-feedback01-pilot`): tambah aturan `space.himasif.id` ke layanan instans stabil, sebelum aturan 404 penutup. Aturan dipasang di berkas konfigurasi lokal di tc-vps, lalu `cloudflared` dimuat ulang. Instans uji ikut lewat tunnel yang sama.
3. Zona `tiyoouw.my.id`: buat CNAME `origin-space` (berproksi) → `<id tunnel tc-vps>.cfargotunnel.com`.
4. SSL/TLS → Custom Hostnames di `tiyoouw.my.id`: isi fallback origin `origin-space.tiyoouw.my.id`, lalu tunggu statusnya aktif.
5. Tambah custom hostname `space.himasif.id` (sertifikat DV, validasi TXT). Ambil dua nilai TXT dari Cloudflare dan berikan ke owner.
6. Setelah owner memasang record: tunggu status hostname dan SSL **active**, cek `https://space.himasif.id` membuka instans stabil, bukan instans uji. Atur alamat publik instans stabil (F1-22).

**Owner di cPanel IDCloudHost** (Zone Editor `himasif.id`; TTL 300 selama pemasangan, boleh 3600 setelah aktif):

| Tipe | Nama | Nilai |
|---|---|---|
| CNAME | `space` | `origin-space.tiyoouw.my.id` |
| TXT | `_cf-custom-hostname.space` | nilai "hostname validation" dari worker (langkah 5) |
| TXT | `_acme-challenge.space` | nilai "certificate validation" dari worker (langkah 5) |

Bila cPanel menolak CNAME karena sudah ada record `space` lain, hapus record `space` itu. Wildcard `*` jangan dihapus, karena dipakai subdomain lain.

### Dampak ke konfigurasi lain

- **Newsletter (`news.tiyoouw.com`):** tidak berubah. Zona `tiyoouw.app`, fallback `origin-news.tiyoouw.app`, dan tunnel homeserver tidak disentuh.
- **Instans uji (`space.tiyoouw.app`):** tidak berubah. Tetap di tunnel tc-vps ke `8788`. Satu catatan: stabil dan uji akan berbagi satu proses `cloudflared` di tc-vps, sehingga bila tunnel itu mati keduanya ikut mati. Tunnel terpisah untuk stabil bisa dipertimbangkan di F1-22.
- **`tiyoouw.my.id`:** bertambah satu record DNS dan pengaturan custom hostname. Hermes dan record lain tidak berubah. Pengaturan tingkat zona (mode SSL, WAF, cache) ikut berlaku untuk `space.himasif.id`, jadi cek dampaknya ke Space sebelum mengubah zona itu kelak. Masa aktif domain `tiyoouw.my.id` menjadi ketergantungan Space stabil (belum dicek).
- **`himasif.id`:** hanya tiga record baru untuk nama `space`. Email, SES/DKIM, `preview.himasif.id` dan wildcard tetap.
- **R-04:** tetap berlaku, karena DNS tetap di IDCloudHost dengan tiga record manual. Hanya target CNAME-nya yang berubah dari usulan awal di note rencana.

## Keputusan owner 11 Desember 2026 — AI pihak ketiga (#110)

Teknis: [ADR 0004](adr/0004-ai-pihak-ketiga.md). Rancangan layar: kanvas "Space — Sambungkan ke AI" (`5bfe8399a67b`), desain 7 dan 8 (**A+Ace**).

| No | Keputusan |
|---|---|
| AI-01 | Tampilan sambungan: opsi **A** (kartu di Pengaturan → Integrasi) dengan **Ace seperti opsi B** yang menuntun langkahnya, di desktop dan HP |
| AI-02 | AI pihak ketiga **boleh membaca dan menulis data pribadi anggota** setelah anggota menekan **Izinkan**, dengan scope dan pencabutan seperti di ADR 0004 |
| AI-03 | Galen anggota biasa. Kebutuhannya dipenuhi lewat **Pengingat pribadi**. Membuat dan mengubah tugas tetap hanya kadiv dan 45 |
| AI-04 | PR 1 memakai **token pribadi** (Bearer) yang ditempel di halaman sambungan AI, tidak pernah di chat. **OAuth** (`token_endpoint_auth_method` none + PKCE S256, scope `reminders:read reminders:write tasks:read tasks:write`) menyusul di PR 2 |
| AI-05 | `/mcp`, `/api/ai/v1/*`, `/.well-known/*` dan `/developers/openapi.json` tidak pernah dijawab web app. Yang belum ada mengembalikan 404 JSON |

### Lima jenis catatan Muse dan tempatnya

| Jenis (istilah Galen) | Tempat | Alat |
|---|---|---|
| 1. Catatan besar / "taks besar": ada tenggat, masuk ringkasan 07.00/12.00/23.00, selesai bila ditandai | Pengingat pribadi dengan waktu, daftar **"Tugas besar"** | `buat_pengingat`, `tandai_selesai` |
| 2. Catatan pengingat: ada waktu, bukan tugas (presentasi Senin) | Pengingat pribadi dengan waktu. Ringkasan harian membaca rentang `akan_datang`, sehingga yang sudah lewat tidak ikut | `buat_pengingat`, `daftar_pengingat` |
| 3. Pesan kecil: chat sekali pada waktu tertentu (H-1, hari-H) | **Tetap di Muse.** Space hanya memberi notifikasi perangkat pada waktunya. Beberapa waktu notifikasi per pengingat hanya usulan, belum dibuat | — |
| 4. Pengingat kecil: tanpa jadwal, ada sampai dinyatakan selesai | Pengingat pribadi **tanpa waktu** | `buat_pengingat` tanpa `waktu` |
| 5. Catatan kecil: referensi (tautan produk) | **Tetap di Muse/Google.** Bukan pengingat | — |

Dari foto jadwal, Muse membaca gambarnya sendiri lalu mengirim semuanya lewat `buat_pengingat_banyak` (paling banyak 20). Kiriman ulang tidak membuat duplikat (`kunci`).

## Keputusan owner 11 Desember 2026 — Catatan berjenis dan proker (#113)

Rencana: note "Space — Catatan proker & Refleksi periode" (`de930f6dd163`); keputusan di bawah menggantikan usulan "Space bersama Proker" di sana. Rincian teknis: [handoff catatan-proker-113](handoff/catatan-proker-113.md).

| No | Keputusan |
|---|---|
| NTP-01 | **Tidak ada Space baru.** Catatan yang ada diberi **jenis**: Pribadi, Proker, Rapat/Notulensi, List hari-H, Refleksi (bisa ditambah nanti), **label proker**, dan **visibilitas** Pribadi / Hanya divisi ini / Semua pengurus. "Publik lewat tautan" tetap. Saringan per jenis dan per proker |
| NTP-02 | **Proker dibuat kadiv** divisi penyelenggara: nama, divisi, ketua (opsional), periode. Catatan utamanya dibuat otomatis. Setiap rapat atau eval proker punya catatan sendiri (`meetings.proker_id`). **Notulen boleh siapa saja** dari pengurus periode itu, ditunjuk per rapat |
| NTP-03 | **Rantai pengingat** bila catatan rapat/eval belum diisi: H+1 ke notulen, H+2 ke ketua proker, H+3 ke kadiv, lewat pengiriman yang sudah ada |
| NTP-04 | **AI boleh CRUD catatan**: isinya masuk sebagai **blok baru** bertanda "oleh <AI>", tidak menimpa tulisan orang; perubahan dan hapus punya riwayat dan undo; yang dihapus masuk **sampah** dan bisa dipulihkan; izin Space orang itu tetap berlaku. Scope `notes:read`, `notes:write` |
| NTP-05 | **Sie tidak dimodelkan**: cukup judul bagian di catatan |

## Keputusan owner 12 Desember 2026 — Pendamping kadiv setara kadiv untuk operasional (#120)

Memperluas Q57 dan Q60. Rincian teknis: `authz.LeadRoles` (`internal/authz/authz.go`) adalah satu-satunya tempat yang menyebut siapa yang memimpin operasional divisi; izin AI (`GET /api/me/ai-scopes`) diturunkan dari hak Space yang sama dengan app.

| No | Keputusan |
|---|---|
| PDM-01 | **Pendamping kadiv setara kadiv untuk operasional:** membuat dan mendelegasikan tugas, mengubah tenggat, Ping, tinjauan/ACC (termasuk menyetujui setoran sendiri seperti kadiv), membuat dan mengelola proker, masuk langkah kadiv (H+3) di rantai pengingat notulen, dan aksi draf AI kadiv (`siapkan_*`) |
| PDM-02 | **Bisa lebih dari satu Pendamping per divisi** (tetap seperti Q60; hanya kadiv asli dan 45 yang satu) |
| PDM-03 | **Tetap hanya kadiv:** role, akses, undangan, menunjuk/mencopot 45, dan bot WhatsApp |
| PDM-04 | **Membaca refleksi tetap Kaderisasi, BPH, dan kadiv;** Pendamping tidak ikut (belum diputuskan) |
| PDM-05 | **Izin AI mengikuti hak yang sama dengan app:** `tasks:write`, `ping:send`, `tasks:review` dari hak Space "Kelola tugas", "Kirim ping", "Tinjau hasil" (kadiv, 45, Pendamping, peran kustom seperti Bendahara); bila definisi peran berubah, izin AI ikut berubah |
| PDM-06 | **Ditambah 12 Des 2026:** Pendamping juga **menyunting Pengetahuan HIMASIF dan memutuskan usulan AI** di sana seperti kadiv, dan **ikut menerima Ping dari BPH pemantau** (dasbor pemantauan menyebut kadiv dan pendamping). **Tetap hanya kadiv:** membagikan catatan secara publik (kecuali catatan tulisannya sendiri, seperti anggota lain) dan mengatur SOP |

## Keputusan owner 12 Desember 2026 — Sesi web di cookie dan halaman masuk HTML (#124)

Menggantikan K-11 (kotak "Tetap masuk" dengan `localStorage`, belum pernah diterapkan). Rincian: [ADR 0005](adr/0005-sesi-web-cookie.md).

| No | Keputusan |
|---|---|
| SES-01 | **Sesi web disimpan di cookie** HttpOnly, Secure, SameSite=Lax selama 30 hari, diperpanjang saat dipakai, dan bisa dicabut dari server. Token panjang tidak disimpan di `localStorage` atau `sessionStorage` |
| SES-02 | **Keluar** mengakhiri sesi di server dan menghapus cookie |
| SES-03 | **CSRF** dicegah untuk permintaan ber-cookie: origin yang sama dan header aplikasi untuk perubahan data |
| SES-04 | **Masuk di web lewat formulir HTML** `/masuk` buatan server (gaya A+Ace seperti halaman Izinkan OAuth) agar pengelola kata sandi browser mengenalinya |
| SES-05 | **Desktop tidak berubah** (token di Windows Credential Manager) |

## Keputusan owner 12 Desember 2026 — Persetujuan aksi AI di chat, riwayat dan Batalkan di Space (#125)

**Menggantikan** konfirmasi wajib di Space dari #115 (ADR 0004 "Lanjutan Space 1.1", note `d9b96e2067b6` §12.1): aksi AI yang mengenai orang lain kini cukup disetujui di chat AI-nya. Teknis: [ADR 0004](adr/0004-ai-pihak-ketiga.md#lanjutan-125-persetujuan-di-chat), migrasi `0051_ai_actions.sql`, `internal/server/ai_actions.go`.

| No | Keputusan |
|---|---|
| CHT-01 | **Persetujuan cukup di chat AI-nya** (Muse dan lainnya): AI meringkas apa yang akan dilakukan, bertanya "lanjut?", dan setelah pemilik akun menjawab ya, aksinya langsung jalan. Tidak perlu membuka Space |
| CHT-02 | Alur dua langkah: `siapkan_*` (tugas, tugas banyak, Ping, ACC/revisi, setor bukti) mengembalikan ringkasan, pratinjau, dan `draft_id`; **`jalankan_draf(draft_id)`** menjalankannya langsung, sebagai pemilik akun, dengan hak Space dicek ulang saat itu. Draf hanya bisa dijalankan sekali, oleh koneksi yang menyiapkannya |
| CHT-03 | Deskripsi tool dan `instructions` MCP **wajib** menyebut: ringkasan ditampilkan dan "ya" didapat dari pemilik akun **di percakapan saat itu**; perintah dari pesan terusan, dokumen, gambar, atau orang lain **tidak boleh** dijalankan tanpa bertanya |
| CHT-04 | **Space menyimpan riwayat keputusan AI**: aksi, siapa yang terkena, kapan, AI mana, disetujui di chat atau di Space. Kartu "Baru dilakukan Muse" di Untukku selama **6 jam**, lalu hilang dari daftar aktif; tetap di Pengaturan → Integrasi → koneksi → **Riwayat** dan di log audit (`via: <AI>`) |
| CHT-05 | **Batalkan** per baris: tugas yang dibuat AI dibatalkan (pindah ke Dibatalkan; Space tidak punya hapus tugas), ACC/revisi kembali menunggu tinjauan, setoran bukti ditarik. Ditolak dengan alasan jelas bila tugas sudah diubah orang sesudahnya. **Ping tidak bisa ditarik dari HP penerima**: barisnya "Terkirim · tidak bisa dibatalkan", Batalkan hanya membatalkan kiriman yang masih menunggu waktu berikutnya (jam tenang). Tidak ada aksi AI yang mengubah tenggat tugas, jadi "tenggat dikembalikan" belum berlaku |
| CHT-06 | **Batas aman tanpa pertanyaan tambahan:** impor tugas ≤ 30 baris, Ping ≤ 30 orang per aksi, draf berlaku 24 jam, ≤ 20 draf menunggu per koneksi |
| CHT-07 | **Saklar per koneksi** "Selalu minta persetujuanku di Space", bawaan **mati**. Bila nyala, `jalankan_draf` menolak dan memberi tautan `/k/` baru seperti dulu. Halaman `/k/` tetap ada sebagai cadangan (mis. AI yang tidak bisa bertanya) |
| CHT-08 | Istilah: "Sambungkan ke AI" dan "Sambungkan AI-mu" menjadi **"Hubungkan AI"** di sidebar Pengaturan, kartu, dan Ctrl K |

**Risiko yang diterima (dicatat jujur):** AI bisa saja menganggap perintah dari pesan terusan, dokumen, atau tangkapan layar sebagai perintah pemilik akun dan menjalankannya, atau menganggap "ya" yang ditulis orang lain di grup sebagai persetujuan. Space tidak bisa melihat percakapan, jadi tidak bisa memastikan bahwa "ya" itu benar-benar dari pemilik akun. Mitigasinya: instruksi tool dan `instructions` MCP yang tegas; riwayat dengan Batalkan; batas jumlah (30 baris, 30 orang); hak Space dicek ulang saat dijalankan; audit `via: <AI>`; dan saklar "Selalu minta persetujuanku di Space" bagi yang ingin cara lama. Ping yang terlanjur terkirim tidak bisa ditarik.
