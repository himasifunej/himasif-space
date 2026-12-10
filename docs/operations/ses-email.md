# Email undangan lewat Amazon SES

Status 10 Nov 2026:
- **Email aktif di pilot (0.3.7)** dengan `SPACE_MAIL_DRIVER=smtp`, atas izin owner lewat GOA.
- Satu undangan uji ke alamat owner diterima SES (201) lalu dicabut. Jadi SES tidak menolak alamat yang belum diverifikasi, yang menandakan akun sudah keluar dari sandbox atau alamat itu terverifikasi. Lewat API (10 Nov 2026): akun sudah production, kuota 50.000 email/24 jam, 14 email/detik.
- **Bounce dan komplain lewat SNS tersambung sejak 10 Nov 2026**: topik `space-ses-events` (ap-southeast-2), langganan HTTPS ke `https://space.tiyoouw.app/api/mail/ses-events` terkonfirmasi otomatis oleh API, identitas `himasif.id` mengirim Bounce dan Complaint (dengan headers) ke topik itu. Uji dengan `bounce@simulator.amazonses.com` diterima API (200, tanda tangan SNS valid). Forwarding email dan DKIM tidak diubah.
- Catatan teknis: `creds use` menyamarkan stdout-nya, jadi `ses-env.sh --stage` mengirim nilai lewat ssh dari dalam proses itu (`ses-stage-inner.sh`) dan memverifikasinya dengan hash di server. Berkas `ses.env.pending` dihapus setelah aktivasi.

## Yang dilakukan server
- **Driver** (`SPACE_MAIL_DRIVER`):
  - `disabled` menolak mengirim, sehingga undangan gagal dengan pesan "Email tidak dapat dikirim saat ini";
  - `log` hanya mencatat penerima dan subjek;
  - `smtp` benar-benar mengirim. Mematikan email cukup dengan mengganti nilai ini lalu restart API.
- **Format**: setiap email dikirim sebagai multipart/alternative: teks polos dan HTML desain B "Sarang" dari canvas email (`internal/mail/template.go`; tabel dan gaya sebaris, tombol VML untuk Outlook Windows, mode gelap lewat `prefers-color-scheme` dan `[data-ogsc]`, preheader). Gambar (mata Ace, pita sarang lebah terang/gelap, logo HIMASIF) disematkan di binary dan dilayani server sendiri di `SPACE_PUBLIC_URL/mail/…`, jadi tidak ada pihak ketiga dan tidak ada pelacak. Bila gambar diblokir, warna latar cadangan tetap tampil. Contoh setiap email ada di `internal/server/testdata/mail/` (golden test; perbarui dengan `go test ./internal/server -run TestMailGolden -update`).
- **Batas kirim**:
  - `SPACE_MAIL_PER_MINUTE` (bawaan 20) membatasi semua alamat sekaligus. Kelebihannya ditolak dengan 429 "Terlalu banyak email…", tanpa antre.
  - Per alamat tetap berlaku 5 email per 15 menit.
- **Penolakan langsung**: balasan SMTP 5xx (misalnya di sandbox SES "Email address is not verified") menjadi 422 "Server email menolak alamat …; periksa NIM-nya". Undangan tidak dibuat.
- **Bounce dan komplain**:
  - SES mengirim laporannya ke topik SNS, lalu SNS mem-POST ke `/api/mail/ses-events`.
  - Server hanya menerima pesan yang ditandatangani SNS untuk topik `SPACE_SES_SNS_TOPIC_ARN`, dan mengonfirmasi langganan sendiri.
  - Undangan yang tertunda untuk alamat itu ditandai **"Tidak terkirim · alasan"** di kartu Undangan tertunda, dan tercatat di audit `invitation.bounce`.
  - Kirim ulang menghapus tanda itu. Bounce sementara (transient) diabaikan.

## Pemetaan kredensial vault `ses-smtp`
Nilainya tidak pernah dicetak, disalin manual, atau di-commit.

| Vault | Env API |
|---|---|
| `SES_SMTP_HOST` | `SPACE_SMTP_HOST` (endpoint SMTP SES ap-southeast-2) |
| `SES_SMTP_PORT` | `SPACE_SMTP_PORT` (587) |
| `SES_SMTP_USER` | `SPACE_SMTP_USERNAME` |
| `SES_SMTP_PASS` | `SPACE_SMTP_PASSWORD` |
| `SES_FROM` | `SPACE_MAIL_FROM` (wajib `@himasif.id`; server menolak start bila bukan) |
| — | `SPACE_SMTP_TLS=starttls`, `SPACE_MAIL_PER_MINUTE=20` |

## Langkah aktivasi di pilot (tc-vps), **setelah izin**
Skripnya ada di `E:\himasif-cache\deploy\ses-env.sh` dan dijalankan dari PC.

1. **Cek akun SES** di konsol AWS ap-southeast-2: sudah keluar dari sandbox? Sudah (dicek 10 Nov 2026 lewat `aws sesv2 get-account`). Selama masih di sandbox, hanya alamat terverifikasi yang bisa menerima email, dan alamat lain ditolak dengan 422 di atas.
2. **`ses-env.sh --stage`**: menulis `~/.config/himasif-space-pilot/ses.env.pending` (0600) dari vault, tanpa mencetak nilai dan tanpa menyentuh `server.env` atau layanan.
3. **Bounce (opsional tetapi disarankan)**:
   - Buat topik SNS `space-ses-events` di ap-southeast-2.
   - Tambahkan langganan HTTPS ke `https://space.tiyoouw.app/api/mail/ses-events` (alamat `SPACE_PUBLIC_URL`; `db.tiyoouw.app` juga diarahkan ke API yang sama tetapi bukan alamat resminya).
   - Di SES, identitas `himasif.id` → Notifications, arahkan Bounce dan Complaint ke topik itu.
   - Isi ARN-nya sebagai `SPACE_SES_SNS_TOPIC_ARN` di berkas pending. Langganan terkonfirmasi otomatis setelah API memakai ARN tersebut.
4. **`ses-env.sh --activate`**:
   - membuat cadangan `server.env.before-ses`;
   - mengganti `SPACE_MAIL_DRIVER=disabled` menjadi `smtp`;
   - menambahkan isi berkas pending;
   - restart API dan memeriksa health. Bila health gagal, `server.env` dikembalikan.
5. **Uji kirim**: `space-server -env-file … mail-test -to <alamat tim>` sekali. Lalu undang 2–3 NIM tim lebih dulu, karena email kampus bisa memfilter pengirim baru.
6. **Mematikan lagi**: `ses-env.sh --disable` mengembalikan `SPACE_MAIL_DRIVER=disabled` dan me-restart API. Kredensial tetap ada di `server.env` tetapi tidak dipakai.
