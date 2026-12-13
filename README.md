<div align="center">

<img src="internal/appui/assets/space.svg" width="72" alt="Logo Space">

# Space — Ruang Kerja HIMASIF

**Semua dalam satu ruang bersama.**<br>
Tugas, rapat, notulen, dan Pengingat BPH dan kelima divisi HIMASIF ada di satu Space, dan Space yang mengingatkanmu: di laptop, di HP, dan di WhatsApp.

[**Pasang Space**](https://space.himasif.id) · [Unduh untuk Windows](https://space.himasif.id/unduh/windows) · [Buka di web](https://space.himasif.id/app) · [Dokumentasi](https://space.himasif.id/docs) · [Catatan rilis](CHANGELOG.md)

</div>

<p align="center">
  <img src="docs/readme/landing.webp" alt="Halaman depan Space: judul &quot;Semua dalam satu ruang bersama.&quot; di atas board tugas Mediatek, dengan Ace di navbar" width="900">
</p>

## Apa itu Space

Space adalah ruang kerja pengurus **HIMASIF**, Himpunan Mahasiswa Sistem Informasi, Fakultas Ilmu Komputer Universitas Jember. Selepas rapat, setiap tugas punya hasil yang diharapkan, satu PJ utama, dan tenggat. Space lalu mengingatkan pemiliknya di perangkat dan di grup WhatsApp, jadi tidak ada yang perlu membuka spreadsheet.

- Setiap **divisi** (dan BPH) punya **Space** sendiri per **periode**: board tugas, agenda, Catatan, proker, rapat, dan anggota.
- **Medhum** bukan divisi: alur konten bersama Mediatek dan Humas, sebagai Space bersama tanpa menyalin tugas.
- **Untukku** merangkum tugas, rapat, dan Pengingatmu dari semua Space dalam satu linimasa per hari.
- Maskotnya **Ace**, yang tinggal di **pulau Ace** di tepi atas layar Windows dan di bilah bawah HP.

Space dipakai pengurus HIMASIF dan berbahasa Indonesia. Kebutuhan lengkapnya ada di [PRD](docs/PRD.md).

## Yang baru di Space 1.1

<p align="center">
  <img src="docs/readme/app-hubungkan-ai.webp" alt="Dialog Hubungkan AI di aplikasi: contoh permintaan untuk kadiv dan 45, dan empat jaminan sebelum AI bekerja" width="900">
</p>

- **Hubungkan AI.** Muse, ChatGPT, Claude, dan Gemini tersambung ke Space lewat **MCP** dengan **OAuth**: pilih AI-mu, tekan **Izinkan**, tanpa menyalin key. AI bekerja atas namamu dan tidak pernah lebih dari hakmu, bertanya dulu di chat sebelum mengubah tugas atau mengirim Ping, tidak pernah menghapus apa pun, dan setiap perubahannya tercatat di Riwayat dan bisa dibatalkan. AI lain tetap bisa memakai token. [Panduan](https://space.himasif.id/docs/ai) · [Untuk pengembang](https://space.himasif.id/developers)
- **Brief untuk AI.** Begitu terhubung, Space mengirim brief sesuai peranmu (anggota, kadiv/45/pendamping, BPH): apa yang perlu dipantau, ritme cek, dan cara meminta persetujuan. Kamu tidak perlu menjelaskan apa itu Space.
- **Pengetahuan HIMASIF.** Satu halaman bersama tentang HIMASIF, periode, proker, Medhum, dan peran, dibaca pengurus dan AI yang tersambung. BPH, kadiv, dan pendamping kadiv menyuntingnya; AI hanya boleh mengusulkan.
- **Pulau Ace dengan lirik.** Di Windows, pulau Ace terbuka ringkas dengan Aksi cepat, Hari ini, dan musik yang sedang diputar. Tekan mic, dan Space menampilkan lirik tersinkron dari [LRCLIB](https://lrclib.net) baris demi baris.
- **Catatan berjenis dan proker.** Catatan pribadi, proker, rapat, dan **list hari-H** yang dicentang bersama dari beberapa HP, juga saat Luring. Setiap proker punya halaman sendiri dengan persiapan, notulen, dan tindak lanjutnya.
- **Tampilan HP.** Space web bisa dipasang sebagai aplikasi (PWA) di Android dan iPhone, dengan bilah bawah dan Ace di tengahnya.
- **Halaman depan dan docs baru** di [space.himasif.id](https://space.himasif.id), bergaya sarang, dengan Ace yang menyapa sesuai bagian yang dibaca.

<table>
  <tr>
    <td width="66%"><img src="docs/readme/landing-proker.webp" alt="Bagian proker di halaman depan: halaman proker HI-CUSSION dan list hari-H, data contoh"></td>
    <td width="34%" rowspan="2"><img src="docs/readme/hp-ace.webp" alt="Space di HP: board tugas Mediatek dan kartu Hari ini dari Ace di atas bilah bawah"></td>
  </tr>
  <tr>
    <td><img src="docs/readme/landing-ace.webp" alt="Bagian pulau Ace di halaman depan: pulau terbuka dengan tab Aksi cepat, Hari ini, dan Musik"></td>
  </tr>
</table>

## Fitur

**Kerja harian**
- **Untukku**: satu linimasa per hari (lewat tenggat, hari ini, besok, sisa minggu) dari semua Space.
- **Board tugas**: Belum mulai › Dikerjakan › Perlu tinjauan › Selesai, dengan PJ utama, pelaksana, tenggat, hasil yang diharapkan, lampiran, dan riwayat. Hasil diajukan sebagai tautan atau berkas, lalu ditinjau kadiv atau 45.
- **Pengingat** pribadi dan **Ping** ke anggota tentang tugas atau rapat.
- **Refleksi** periode, diatur Kaderisasi.

**Rapat dan Catatan**
- Rapat dengan agenda, kehadiran, timer, dan notulen; tindak lanjut langsung jadi tugas.
- Catatan berbasis blok dengan template, komentar, riwayat, dan pilihan siapa yang membaca.

**Organisasi**
- Peran Kadiv, Wakil kadiv (45), Pendamping kadiv, Anggota, dan peran kustom, plus BPH sebagai pemantau; **izin dijaga server**.
- Undangan lewat email, serah terima periode, dan arsip.
- **Medhum**: tenggat desain otomatis H-2 dari tanggal posting, dan satu ACC bersama Mediatek × Humas.

**WhatsApp**
- Bot tanpa AI per divisi dengan perintah bot (`!tugas`, `!hari`, `!cek`, …), pengingat terjadwal, dan tautan "Buka di Space" di setiap pesan.

**Windows**
- Tray, notifikasi, pulau Ace, penyimpanan Luring dengan antrean kirim, **Ctrl K** untuk mencari apa saja, dan pembaruan otomatis dengan manifest bertanda tangan ed25519.

<p align="center">
  <img src="docs/readme/app-board.webp" alt="Board tugas Space Mediatek di aplikasi web, akun dummy" width="440">
  <img src="docs/readme/app-pengetahuan.webp" alt="Pengaturan › Pengetahuan HIMASIF di aplikasi web" width="440">
</p>

## Unduh dan pasang

| | |
|---|---|
| **Windows (64-bit)** | [Unduh installer](https://space.himasif.id/unduh/windows) atau pilih versi di [GitHub Releases](https://github.com/himasifunej/himasif-space/releases). Terpasang per pengguna, tanpa hak admin. Installer belum bertanda tangan Authenticode, jadi bila SmartScreen bertanya, pilih **More info › Run anyway**. Setelah itu Space memperbarui dirinya sendiri. |
| **Web** | Buka <https://space.himasif.id> lalu masuk. Selalu versi terbaru, tanpa instalasi. |
| **HP (Android dan iPhone)** | Buka Space di browser HP, lalu **Pasang dari browser** (Tambahkan ke Layar Utama). [Caranya](https://space.himasif.id/docs/pasang) |

Akun dibuat lewat undangan email dari kadiv atau admin. Instans uji `space.tiyoouw.app` memakai data demo dan kanal rc.

## Dokumentasi

- **Untuk pengguna:** [space.himasif.id/docs](https://space.himasif.id/docs): mulai, pasang, masuk, panduan per peran (anggota, kadiv, 45, pendamping, BPH), Untukku, tugas, rapat, Catatan, Pengetahuan, Ping, perintah bot, Medhum, pulau Ace, dan [Hubungkan AI](https://space.himasif.id/docs/ai).
- **Untuk pengembang dan AI:** [/developers](https://space.himasif.id/developers) (REST dan MCP), [llms.txt](https://space.himasif.id/llms.txt).
- **Di repository:** [PRD](docs/PRD.md), [decision register](docs/decision-register.md), [ADR](docs/adr), [operasional](docs/operations) (rilis, pembaruan, backup, situs), [catatan serah terima](docs/handoff), [AGENTS.md](AGENTS.md) (peta kode).

## Mengembangkan

Space adalah monorepo Go: satu server API (`net/http`) dengan **PostgreSQL**, satu klien UI native **[MyGo](https://github.com/egoist/mygo)** yang dibangun sebagai aplikasi Windows (tanpa WebView) dan aplikasi web WebAssembly, serta bridge WhatsApp Node terpisah yang hanya mengurus transport.

```
app/ (MyGo)  ──┬─ Windows desktop
               └─ web (js/wasm), disajikan server
internal/client ──HTTPS/JSON──▶ cmd/space-server ──pgx──▶ PostgreSQL
                                      ▲
                     bridge/ (Node, Baileys) ◀──▶ WhatsApp
```

Prasyarat: Go 1.27+, PostgreSQL 16/17, Python 3; Node 22+ dan FFmpeg untuk `bridge/`.

```bash
git clone https://github.com/himasifunej/himasif-space.git && cd himasif-space
mkdir -p ~/.config/himasif-space
cp .env.example ~/.config/himasif-space/dev.env && chmod 600 ~/.config/himasif-space/dev.env   # isi nilainya

make seed     # migrasi + periode, divisi, akun admin
make web      # build aplikasi web ke app/build/web
make serve    # API + web + halaman depan di http://localhost:8787
make check    # gofmt, go vet (linux/windows/wasm), go test
make test-db  # termasuk tes server terhadap PostgreSQL
```

Aplikasi desktop: `go tool mygo dev ./app` (butuh layar) atau `make desktop-windows`. Secret tidak pernah masuk repository. Alur branch, commit, dan PR ada di [CONTRIBUTING.md](CONTRIBUTING.md); peta kode dan aturan untuk agen AI di [AGENTS.md](AGENTS.md).

## Tentang HIMASIF

<p align="center">
  <img src="docs/readme/landing-himasif.webp" alt="Bagian Tentang HIMASIF di halaman depan: logo HIMASIF, PSDM, Humas, Litbang, Mediatek, dan Kaderisasi mengelilingi logo Space" width="900">
</p>

<table>
  <tr>
    <td align="center" width="120"><img src="internal/appui/assets/himasif.png" width="88" alt="Logo HIMASIF"></td>
    <td>Space adalah proyek <b>HIMASIF ASTRA 2025/2026</b>, Himpunan Mahasiswa Sistem Informasi, Fakultas Ilmu Komputer Universitas Jember. Kontak: <a href="https://himasif.id">himasif.id</a> · Instagram <a href="https://instagram.com/himasif">@himasif</a>.</td>
  </tr>
</table>

## Kredit

<table>
  <tr>
    <td align="center" width="120">
      <a href="https://github.com/Tiyouw"><img src="https://github.com/Tiyouw.png?size=200" width="88" alt="Tiyoouw"></a>
    </td>
    <td>
      <b>Ahimsa Jenar Bramsaifstyo Kusuma</b> (Tiyoouw)<br>
      Pengembang utama · Mediatek HIMASIF 25/26<br>
      Merancang dan membangun Space: produk, server, aplikasi desktop/web, bot WhatsApp, dan rilis.<br>
      <a href="https://tiyoouw.com">tiyoouw.com</a> · <a href="https://github.com/Tiyouw">@Tiyouw</a>
    </td>
  </tr>
</table>

Terima kasih kepada pengurus Mediatek dan Humas yang menjadi pengguna pilot dan memberi masukan di setiap rilis uji coba.

Semua yang ikut membangun Space tercatat di [`contributors.json`](contributors.json), yang juga dibaca halaman **Kredit** di aplikasi. Sudah berkontribusi? Tambahkan dirimu lewat PR ([format](docs/contributors.md)).

<a href="https://github.com/himasifunej/himasif-space/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=himasifunej/himasif-space" alt="Kontributor himasif-space">
</a>

**Pihak ketiga** (rincian di [NOTICE](NOTICE) dan [`internal/appui/assets/SOURCES.md`](internal/appui/assets/SOURCES.md)):
- **Lirik** di pulau Ace diambil atas permintaan pengguna dari [LRCLIB](https://lrclib.net), basis data lirik terbuka, dan hanya disimpan di perangkat. Liriknya tetap karya penulis dan penerbitnya; Space tidak menyimpan atau mendistribusikannya. [docs/operations/lirik.md](docs/operations/lirik.md)
- **Logo AI** (Claude, ChatGPT, Gemini, Muse) hanya menandai AI mana yang tersambung dan tetap merek dagang pemiliknya (Anthropic, OpenAI, Google, Meta); tidak ada dukungan dari mereka yang tersirat.
- **Logo HIMASIF dan divisi** diambil dari profil [himasif.id](https://himasif.id), tanpa perubahan bentuk dan warna.
- Huruf **IBM Plex** (SIL Open Font License 1.1), ikon **Lucide** (ISC) dan **Tabler** (MIT).

## Lisensi

[MIT](LICENSE) © 2026 HIMASIF. Ingin ikut? Baca [CONTRIBUTING.md](CONTRIBUTING.md) dan [Kode Etik](CODE_OF_CONDUCT.md).

---

### English summary

**Space** is the workspace app of HIMASIF, the Information Systems student association at Universitas Jember. Each division (and the board, BPH) gets a *Space* per period with a task board, agenda, notes, work programmes (*proker*), meetings and members; each member sees their own tasks, meetings and reminders in one daily timeline (*Untukku*). Reminders reach them on Windows (tray, notifications and *Ace*'s island at the top of the screen), on the web and phone (installable PWA), and in their division's WhatsApp group through a rule-based bot.

New in **1.1**: connect your own AI (Muse, ChatGPT, Claude, Gemini) over **MCP with OAuth**, no API key, acting only within your role and asking before it changes anything; a role-based **AI brief** sent on connect; a shared **HIMASIF knowledge** page; synced **lyrics** from LRCLIB on Ace's island; typed notes, proker pages and event-day checklists; and a phone layout.

It is a Go monorepo: one HTTP API server with PostgreSQL, one native UI client (MyGo) built as a Windows desktop app and as a WebAssembly web app, and a separate Node WhatsApp bridge. Get it at **[space.himasif.id](https://space.himasif.id)** or from [GitHub Releases](https://github.com/himasifunej/himasif-space/releases); user docs at [space.himasif.id/docs](https://space.himasif.id/docs). Contributor docs are in Indonesian ([CONTRIBUTING.md](CONTRIBUTING.md)); AI agents and English readers start at [AGENTS.md](AGENTS.md). MIT licensed.
