# ADR 0005 — Sesi web di cookie server dan halaman masuk HTML

Tanggal: 12 Desember 2026, WIB. Status: **diterima** (brief owner #124). **Menggantikan** baris "Sesi web" di [ADR 0003](0003-instans-dan-sesi-1-0.md) (K-11, kotak "Tetap masuk" dengan `localStorage`, yang belum pernah diterapkan) dan paragraf "Token bearer, bukan cookie" di [ADR 0001](0001-fondasi-teknis.md) **khusus untuk web**. Desktop tidak berubah.

## Konteks

Owner melaporkan dua hal di Space web: setiap kali dibuka harus masuk lagi, dan pengelola kata sandi Chrome tidak mengenali layar masuk.

1. Web menyimpan token bearer di `sessionStorage` tab. Browser menghapusnya begitu tab ditutup, dan isinya tidak ada di tab atau jendela baru, setelah browser dibuka ulang, atau di PWA. TTL sesi di server (`SPACE_SESSION_TTL`, bawaan 720 jam) tidak berperan. Uji Playwright sebelum perbaikan: token ada di `sessionStorage` `space.session-token`, tidak ada cookie, dan reload di tab yang sama selamat.
2. Layar masuk digambar MyGo di canvas, bukan formulir DOM, jadi pengelola kata sandi tidak bisa melihatnya.

## Keputusan

| Area | Keputusan |
|---|---|
| Penyimpanan sesi web | Cookie `__Host-space_session` (`space_session` di http lokal). HttpOnly, Secure di https, SameSite=Lax, Path=/, tanpa Domain. Isinya token sesi biasa; server tetap hanya menyimpan SHA-256-nya di `sessions`, jadi pencabutan berjalan seperti sebelumnya (Keluar, ganti kata sandi, akun dinonaktifkan) |
| Masa berlaku | Mengikuti `SPACE_SESSION_TTL` (30 hari). Diperpanjang saat dipakai paling sering sekali sehari (atau tiap seperempat TTL bila TTL lebih pendek): `expires_at` di DB dan cookie diperbarui bersamaan |
| Jenis sesi | Cookie hanya menerima sesi berjenis `web`; token desktop yang dimasukkan ke cookie ditolak |
| CSRF | Permintaan ber-cookie harus dari origin yang sama (`Origin` bila ada dan `Sec-Fetch-Site` ∈ {same-origin, none, kosong}). Permintaan yang mengubah data juga wajib membawa `X-Space-Request: 1`, header yang tidak bisa dikirim formulir situs lain tanpa preflight CORS. Permintaan ber-bearer (desktop, alat, AI) tidak berubah |
| Halaman masuk | `GET/POST /masuk`: halaman server tanpa wasm, bergaya A+Ace seperti halaman Izinkan OAuth. Berisi `<form method="post">`, `autocomplete="username"` dan `current-password`. CSRF formulir pra-login memakai double submit (cookie acak `__Host-space_masuk`, SameSite=Strict, plus MAC di field `csrf`) ditambah cek origin. Batas percobaan sama dengan login API (`pageLogin`). Sukses → cookie sesi, lalu redirect 303 ke `next` (hanya path origin ini) |
| Referrer | Halaman masuk memakai `Referrer-Policy: same-origin`. Dengan `no-referrer`, Chrome mengirim `Origin: null` pada POST formulir sehingga cek origin menolaknya (ditemukan saat uji Playwright) |
| Aplikasi web | Tidak lagi menyimpan token. Saat mulai: token lama di `sessionStorage` (build sebelum #124) ditukar sekali lewat `POST /api/auth/web-session`, lalu dihapus. `GET /api/me` mengandalkan cookie; bila 401, browser dibawa ke `/masuk?next=…`. Keluar memanggil `POST /api/auth/logout` (mencabut sesi dan menghapus cookie) lalu ke `/masuk?info=keluar`. Saat luring, Keluar menolak dengan pesan alih-alih tampak berhasil, karena cookie HttpOnly hanya bisa diakhiri server |
| Login API web | `POST /api/auth/login` dengan `client: "web"` dan `Origin` sama juga memasang cookie (build web lama dan alur akun di dalam app) |
| Halaman server lain | Halaman Izinkan OAuth dan konfirmasi draf AI langsung mengenali anggota yang masuk lewat cookie web (`adoptWebSession`). Skrip lama yang mencari token di storage tetap ada untuk tab lama |
| Desktop | Tidak berubah: token bearer di credential store OS (Windows Credential Manager, `mygo.Secrets`), sudah bertahan antarpeluncuran |

## Akibat

- Tidak ada migrasi; tabel `sessions` dipakai apa adanya (`ExtendSession` baru di store).
- `internal/api` tetap kompatibel: endpoint dan header baru bersifat aditif; klien desktop lama tidak terpengaruh.
- Alur atur kata sandi dan buat akun (undangan, pemulihan) masih digambar di app (canvas), belum formulir HTML dengan `new-password`. Tautan "Lupa kata sandi?" dan "Buka tautan dari email" di `/masuk` membuka alur itu di app (`/?akun=lupa`, `/?akun=tautan`).
- Proxy di depan server harus meneruskan `/masuk` dan header `Origin`/`Sec-Fetch-Site` apa adanya (perilaku bawaan Caddy/Nginx).
