# ADR 0004: AI pihak ketiga bekerja atas nama anggota (MCP, REST, token pribadi)

Tanggal: 11 Desember 2026, WIB. Status: **diterima**. PR 1 diterapkan di #110; OAuth (PR 2) di #111. Menerapkan keputusan owner 11 Des 2026 di [Register keputusan](../decision-register.md#keputusan-owner-11-desember-2026--ai-pihak-ketiga-110). Tidak mengubah ADR sebelumnya. Bot WhatsApp Space tetap berbasis aturan, tanpa AI.

## Konteks

Anggota sudah memakai AI pribadi di luar Space. Galen, misalnya, memakai Muse di WhatsApp untuk tugas kuliah, jadwal dan catatan. Mereka ingin AI itu ikut mengisi dan membaca Space: Pengingat pribadi, dan tugas divisi yang mereka pegang. Sebelum ini API Space hanya menerima sesi aplikasi. Muse yang mencoba alamat metadata OAuth dan `/developers` di spacedev menerima HTML web app ("Memuat Space…"), karena semua alamat yang tidak dikenal jatuh ke web app.

Galen adalah anggota biasa. Membuat dan mengubah tugas tetap hak kadiv dan Wakil kadiv (45) (authz `tasks.manage`), sehingga kebutuhannya dipenuhi lewat Pengingat pribadi.

## Keputusan

| Area | Keputusan |
|---|---|
| Izin | AI pihak ketiga **boleh membaca dan menulis data pribadi anggota** (Pengingat pribadi, dan daftar tugas yang ia pegang) **setelah anggota menekan Izinkan**. Di PR 1, langkah itu adalah membuat token di Pengaturan → Integrasi. AI bekerja sebagai anggota, tidak pernah lebih: scope menyempitkan, hak anggota (authz) menyempitkan lagi |
| Scope | `reminders:read`, `reminders:write`, `tasks:read`, dan `tasks:write` (dicadangkan untuk kadiv/45, belum diterbitkan) |
| Cabut | Anggota memutus kapan saja (Pengaturan → Integrasi). Semua koneksi AI ikut berhenti saat kata sandi diganti atau dipulihkan dan saat akun dinonaktifkan. Token berlaku 30, 90 (bawaan) atau 365 hari. Paling banyak 10 koneksi per anggota. Akun admin bersama tidak bisa membuat token |
| Token pribadi | Format `spc_pat_<32 byte acak base64url>`. Hanya SHA-256-nya yang disimpan (`ai_connections`), seperti sesi. Token tampil sekali dan ditempel di halaman sambungan AI, **bukan di chat**. Token AI hanya membuka `/mcp` dan `/api/ai/v1/*`; token sesi tidak membuka keduanya |
| Antarmuka | MCP di `POST /mcp`: Streamable HTTP tanpa sesi dan tanpa SSE, versi 2025-03-26 sampai 2026-07-28, `Mcp-Method`/`Mcp-Name` dicocokkan. Origin divalidasi: kosong, origin Space sendiri, `https` apa pun, dan `http` localhost diterima, karena setiap permintaan wajib membawa Bearer yang tidak pernah ditambahkan browser sendiri; `null` dan `http` lain ditolak (DNS rebinding). Setiap penolakan membawa `error.data.reason` dan tercatat di log server sebagai `ai.refused`, tanpa token. REST di `/api/ai/v1`. Dokumentasi publik di `/developers`, `/developers/openapi.json` (OpenAPI 3.1) dan `/llms.txt` |
| Tidak jatuh ke web app | `/mcp`, `/api/ai/*`, `/.well-known/*`, `/oauth/*` dan `/developers/*` dijawab server. Yang belum ada mengembalikan 404 JSON |
| Alat | `buat_pengingat`, `buat_pengingat_banyak` (≤ 20), `daftar_pengingat`, `tandai_selesai`, `ubah_tenggat`, `daftar_tugasku` (baca saja). Tidak ada alat hapus. Tugas selesai lewat ACC di Space, bukan lewat AI |
| Pengingat | Dua tambahan kecil pada model: **daftar** opsional (`reminders.list`, ≤ 40 karakter, mis. "Tugas besar") dan **tanpa waktu** (`due_kind = 'none'`, tanpa notifikasi). `GET /api/reminders` menyembunyikan pengingat tanpa waktu kecuali dengan `?undated=1`, agar klien lama tidak menerima jenis yang belum dikenalnya |
| Kiriman ulang | `kunci` (atau header `Idempotency-Key`) per koneksi disimpan 7 hari di `ai_requests`. Tanpa kunci, pengingat terbuka dengan judul, waktu dan daftar yang sama dari 24 jam terakhir dijawab sebagai `duplikat` |
| Batas | Per koneksi: 60 permintaan/menit, 30 perubahan/menit, 300 perubahan/hari. Token salah dibatasi per alamat (30 per 15 menit) |
| Audit | Perubahan oleh AI dicatat dengan `source = 'ai'`, `request_id = ai:<koneksi>:<permintaan>`, dan `after.via = <nama AI>`. Riwayat pengingat menampilkan "lewat Muse" |
| OAuth (PR 2, #111) | Authorization server Space sendiri (spesifikasi otorisasi MCP 2026-07-28): `/oauth/authorize` (halaman Izinkan server, gaya A+Ace), `/oauth/token`, `/oauth/register` (DCR) **dan** Client ID Metadata Document (`client_id` = URL https, diambil dengan pagar SSRF); `token_endpoint_auth_method` **none** (klien publik) dengan PKCE **S256** wajib; parameter `resource` (RFC 8707) = `<origin>/mcp`, token ditolak di luar `/mcp` dan `/api/ai/v1`; metadata RFC 8414 dan RFC 9728 di `/.well-known/`, 401 `/mcp` menunjuk ke sana lewat `WWW-Authenticate`; kode 5 menit sekali pakai; access 1 jam; refresh 60 hari **dirotasi**, dipakai ulang = koneksi diputus; `/oauth/revoke` (RFC 7009). Anggota masuk di halaman itu (form, atau sesi aplikasi web yang sudah ada), bisa menghapus centang izin, lalu menekan Izinkan. Menyambungkan AI yang sama lagi mengganti koneksi lamanya. Scope yang ditambah area lain (`api.AIScopesIssued` + `api.AIScopeLabel`) otomatis ikut di metadata dan halaman Izinkan |

## Alasan

**Pengingat pribadi, bukan tugas.** Lima jenis catatan Galen (tugas besar, acara berwaktu, pesan pengingat H-1, hal tanpa jadwal, catatan referensi) sebagian besar sudah tertampung Pengingat pribadi. Yang kurang hanya daftar dan "tanpa waktu". Dua kolom kecil itu jauh lebih murah daripada membuka pembuatan tugas bagi anggota, yang bertentangan dengan peran kadiv/45. Pesan H-1 dan hari-H tetap dikirim AI-nya sendiri, karena Space tidak mengirim WhatsApp pribadi untuk Pengingat. Catatan referensi tetap di luar Space.

**Token dulu, OAuth menyusul.** Muse bisa langsung tersambung lewat API key, dan token pribadi memakai pola sesi yang sudah ada (hash, cabut, audit). OAuth butuh layar izin, pendaftaran klien dan rotasi refresh, jadi dipisah agar PR 1 tetap kecil.

**MCP tanpa sesi.** Satu POST, satu jawaban JSON. Tanpa stream dan tanpa status di server, sehingga RAM tidak bertambah per koneksi. Versi lama (initialize) dan baru (header per permintaan) sama-sama dilayani.

## Konsekuensi

- Migrasi `0044_ai_access.sql`: tabel `ai_connections` dan `ai_requests`, kolom `reminders.list`, `due_kind 'none'`, dan sumber audit `'ai'`.
- Klien desktop lama tidak menerima pengingat tanpa waktu. Klien baru yang ingin menampilkannya meminta `?undated=1`; tampilannya di Untukku menyusul.
- Penjadwal notifikasi melewati pengingat tanpa waktu.
- Pemantauan BPH tidak pernah berlaku lewat AI: principal AI tidak membawa status pemantau, sama seperti bot.
- Halaman `/developers` dan `/llms.txt` publik dan tidak berisi data anggota.
- Migrasi `0050_oauth.sql`: `oauth_clients`, `oauth_codes`, `oauth_tokens`, dan kolom `client_id`, `resource` di `ai_connections`. Koneksi OAuth tampil di Pengaturan → Integrasi ("lewat OAuth") dengan Putuskan yang sama.
- Halaman server (Izinkan, nanti konfirmasi draf AI) memakai cookie halaman 15 menit yang ditandatangani kunci per proses, bukan sesi aplikasi: aplikasi menyimpan sesinya di penyimpanan browser yang tidak dikirim ke server.

## Lanjutan Space 1.1: draf AI dan paket kadiv (#115)

Tanggal: 11 Desember 2026, WIB. Menerapkan note "Space — integrasi agen AI (MCP)" §12.1–12.4. Keputusan di atas tetap berlaku; bagian ini menambah.

| Area | Keputusan |
|---|---|
| Draf | Aksi AI yang **mengenai orang lain** (tugas untuk anggota, Ping, ACC/revisi, setor bukti yang memberi tahu peninjau) tidak dijalankan langsung. Alat `siapkan_*` menyimpan draf di `ai_drafts` (migrasi `0049_ai_drafts.sql`): jenis, payload, pratinjau, `status`, berlaku **24 jam**, paling banyak 20 menunggu per koneksi |
| Konfirmasi | Tautan `/k/<token>` (token acak; hanya SHA-256 yang disimpan). Halaman server (html/template, gaya Sarang, CSP dengan nonce) memakai sesi halaman (`ai_page_session.go`): token sesi aplikasi di tab yang sama, atau email + kata sandi di halaman. Form Setuju/Tolak dengan CSRF. Hanya pemilik draf yang melihat isinya; akun lain menerima "bukan milik akunmu". Juga `GET /api/me/ai-drafts` dan `POST /api/me/ai-drafts/{id}/decide` dengan sesi aplikasi untuk kartu "Menunggu konfirmasimu" di Untukku. Token AI tidak membuka keduanya. **Tidak ada konfirmasi lewat chat** |
| Eksekusi | Saat Setuju, server memanggil handler API yang sudah ada (`createTask`, `sendPing`, `reviewTaskEvidence`, `submitTaskEvidence`) sebagai pemilik akun, jadi hak, aturan ACC Medhum dan periode tertutup dicek ulang saat itu. Draf diklaim lebih dulu dalam transaksi sehingga tekan dua kali tidak menjalankan dua kali. Audit aksi akhirnya: aksi pemilik akun dengan `after.via` = nama AI dan `after.confirmedDraft` |
| Foto bukti | Tautan unggah `/unggah/<token>` sekali pakai, 30 menit, satu gambar ≤ 5 MB (jenis dari isi berkas), lewat `uploadTaskAttachment` yang sudah ada. Foto baru menjadi bukti setelah draf setorannya disetujui |
| Pemantauan | `ringkasan_divisi` dengan scope `monitor:read` memakai `/monitor` sebagai pemilik akun, hanya bila ia memegang `org.monitor`. Pengecualian sempit dari "principal AI tanpa status pemantau": baca saja, tercatat seperti pembacaan dashboard |
| Scope | Diterbitkan juga untuk token pribadi: `tasks:write`, `tasks:review`, `tasks:evidence`, `ping:send`, `members:read`, `monitor:read`. Aman karena semua yang menulis untuk orang lain melewati draf dan konfirmasi manusia {{Perlu keputusan owner: note §12.5 butir 5}} |

## Lanjutan #125: persetujuan di chat

Tanggal: 12 Desember 2026, WIB. Keputusan owner CHT-01–CHT-08 di [decision register](../decision-register.md). **Menggantikan** baris "Konfirmasi" bagian #115 di atas: konfirmasi di Space tidak lagi wajib. Baris lain bagian itu tetap berlaku.

| Area | Keputusan |
|---|---|
| Persetujuan | AI menampilkan ringkasan draf dan bertanya di chat; pada "ya" pemilik akun ia memanggil alat **`jalankan_draf(draft_id)`**. Server memeriksa: draf milik pemilik token dan koneksi yang sama (lainnya 404 "tidak ditemukan"), scope jenis drafnya, belum diputuskan, belum kedaluwarsa. Lalu `aiSettleDraft` menjalankannya persis seperti Setuju di `/k/`: handler API yang ada, sebagai pemilik akun, hak dicek ulang, draf diklaim lebih dulu dalam transaksi. Audit: `via` nama AI, `confirmedDraft`, `confirmedIn: "chat"`; `ai_drafts.confirmed_in` mencatat `chat` atau `space` |
| Riwayat | Tabel `ai_actions` (migrasi `0051_ai_actions.sql`): satu baris per efek (tiap tugas, Ping, tinjauan, setoran) dengan orang yang terkena, versi tugas sesaat setelah aksi, dan data pembatalannya. `GET /api/me/ai-actions` (Untukku, 6 jam terakhir dan belum dibatalkan), `GET /api/me/ai-connections/{id}/actions` (Riwayat, 100 terakhir) |
| Batalkan | `POST /api/me/ai-actions/{id}/undo`, hanya sesi aplikasi pemilik akun (token AI 401). Ditolak 409 bila versi tugas sudah berubah sejak aksi AI. Tugas: `moveTask` ke Dibatalkan dengan alasan "Dibatalkan dari Riwayat AI"; setoran: `withdrawTaskEvidence`; tinjauan: bukti kembali `pending` dan tugas ke Perlu tinjauan (`task.evidence.review_undo`), PJ diberi tahu; Ping: hanya `delivery_recipients` yang masih `queued` dengan `available_at` di masa depan yang dibatalkan. Audit `ai.action_undo` |
| Saklar | `ai_connections.confirm_in_space` (bawaan false), `PATCH /api/me/ai-connections/{id}` `{confirmInSpace}`. Bila nyala, `siapkan_*` menjawab `konfirmasi: "space"` dan `jalankan_draf` menolak (`confirm_in_space`, 403) sambil memberi tautan `/k/` baru (token diganti; tautan lama tidak berlaku) |
| Batas | 30 baris impor, 30 penerima Ping, draf 24 jam, 20 draf menunggu per koneksi. Baris impor tanpa hasil yang diharapkan ditandai sejak `siapkan_*` |

Konsekuensi dan risiko: Space tidak bisa memastikan bahwa "ya" di chat datang dari pemilik akun, atau bahwa perintahnya bukan dari pesan terusan. Risiko ini diterima owner dan dimitigasi dengan instruksi tool, riwayat + Batalkan, batas jumlah, cek hak saat dijalankan, dan saklar per koneksi. Ping yang sudah terkirim tidak bisa ditarik.
