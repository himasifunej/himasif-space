# Space WhatsApp bridge

Layanan internal terpisah dari server Go, memakai upstream resmi `@whiskeysockets/baileys` yang dipin ke `7.3.1`.

Node 22+ dan FFmpeg diperlukan. `bridge/.env.example` menjelaskan bearer internal, kunci AES-256 dan direktori state. File env dan state harus berada di luar git. Proses membaca environment yang sudah dimuat supervisor/container; tidak otomatis membuka `.env` dari direktori kerja.

- Satu koneksi menggunakan namespace state sendiri. Auth/signal keys, pesan media, registry dan jurnal terenkripsi AES-GCM dengan file atomik berizin terbatas.
- Token bridge minimal 32 karakter; listener bawaan localhost. QR tidak dicetak ke log atau disimpan ke database aplikasi.
- Grup tujuan memakai allowlist dari Go. DM dan grup yang tidak dikonfigurasi tidak diproses sebagai command.
- Jurnal job ditulis sebelum mengirim; message ID stabil. Hasil yang belum pasti disimpan `unknown` dan diperiksa melalui endpoint job, bukan dikirim ulang dengan identitas baru.
- `accepted` berarti kanal menerima tindakan, bukan konfirmasi dibaca. Receipt memperbarui `delivered`/`read` bila SDK menyediakannya.
- Event inbound memiliki sequence persisten dan harus diakui backend setelah commit. Antrean penuh menghentikan koneksi sementara, bukan mereset pairing.
- Reconnect memakai jeda bertambah; hanya logout, akses ditolak, sesi digantikan, atau perangkat tidak cocok (401/403/440/411) dan QR kedaluwarsa sebelum pairing yang membutuhkan tindakan pengelola. Galat stream (mis. 500 "Stream Errored (ack)") dicoba ulang dengan backoff tanpa mematikan koneksi. Tidak ada restart beruntun untuk mencoba mengatasi pesan hilang.
- Jurnal memakai pino tingkat `warn` dengan redaksi `creds`, `keys`, `qr`, `msg`, `message`, `auth`, dan `headers.authorization`.
- Stiker memakai media grup yang tersimpan/quoted, input maksimal 16 MiB, durasi enam detik, kanvas transparan 512×512 dan keluaran maksimal 1 MiB. Tidak menjalankan shell dari pesan.
- GIF (`POST /connections/:id/gif`, body `groupJid` dan `messageId`) memakai media grup yang tersimpan/quoted: GIF WhatsApp, video, gambar atau stiker. Hasilnya mp4 H.264 tanpa suara, lebar maksimal 480 px, 15 fps, maksimal 10 detik (gambar menjadi klip diam 3 detik) dan 4 MiB; durasinya diukur dengan `ffprobe` dan dikembalikan sebagai `durationMs`. Server Go memeriksa jenis, ukuran dan durasi lagi sebelum menyimpan command.
- `POST /connections/:id/send` dengan `mediaType: "gif"` mengirim aset mp4 itu sebagai video `gifPlayback` (diputar berulang tanpa suara) beserta caption; aset selain `video/mp4` ditolak sebelum dijurnal.
- FFmpeg **dan** `ffprobe` harus ada di `PATH` unit bridge. Tanpanya stiker maupun GIF gagal dikonversi dan command tidak disimpan.

Start setelah dependensi disiapkan: `npm start`. Layanan belum dijalankan oleh agen pada tahap implementasi ini.

Rujukan: [upstream releases](https://github.com/WhiskeySockets/Baileys/releases), [upstream source](https://github.com/WhiskeySockets/Baileys). Integrasi Go menyimpan wewenang/periode/identitas dan seluruh keputusan bisnis; bridge menangani transport, sesi, receipt dan konversi media.
