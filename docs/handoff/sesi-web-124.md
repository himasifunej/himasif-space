# Sesi web bertahan dan halaman masuk HTML (#124)

Branch `fix/124-sesi-web`. Keputusan: [ADR 0005](../adr/0005-sesi-web-cookie.md), register SES-01–05.

## Penyebab

- **Harus masuk lagi tiap dibuka:** web menyimpan token di `sessionStorage` tab (`app/platform_web.go`, kunci `space.session-token`). Isinya hilang begitu tab ditutup dan tidak ada di tab atau jendela baru, setelah browser dibuka ulang, atau di PWA. Reload di tab yang sama masih selamat, jadi keluhan terasa "acak". TTL server 720 jam tidak terlibat.
- **Chrome tidak menawarkan simpan kata sandi:** layar masuk digambar di canvas MyGo, tidak ada `<form>` atau `<input>` DOM.
- **Desktop:** token di credential store OS (`app/platform_desktop.go`, `mygo.Secrets` / Windows Credential Manager), bertahan antarpeluncuran. Tidak diubah.

## Yang berubah

| Tempat | Isi |
|---|---|
| `internal/server/web_session.go` | Cookie sesi, cek CSRF (`cookieRequestAllowed`), perpanjangan (`refreshWebSession`), `POST /api/auth/web-session`, `adoptWebSession` untuk halaman OAuth/draf |
| `internal/server/login_page.go`, `login_page.html` | Halaman `/masuk` (GET/POST), CSRF double submit, `safeNext` |
| `internal/server/auth.go` | `principal` menerima cookie bila tak ada bearer (hanya sesi `web`, dengan cek CSRF); `startSession` dipakai login API dan `/masuk`; logout menghapus cookie; login API web dari origin sama memasang cookie |
| `internal/store/sessions.go` | `ExtendSession` |
| `internal/client` | `CookieSession`, header `X-Space-Request` di semua permintaan, kunci cache offline `web-cookie-session` yang dilupakan saat Keluar, `WebSession` |
| `internal/appui/web_signin.go` | Mode cookie (`App.SignInPage`): Start tanpa token, tukar token lama, redirect ke `/masuk?next=…`, Keluar → `/masuk?info=keluar`, Keluar luring ditolak, `OpenAccountAction` |
| `app/` | Web: `signInPage = "/masuk"`, TokenStore tidak menyimpan token, `?akun=lupa\|tautan` dibaca saat mulai. Desktop: `signInPage = ""` |

## Uji

- Server (`internal/server/web_session_test.go`, DB 55492): formulir dan atributnya, cookie (HttpOnly, SameSite=Lax, Path, Max-Age, `__Host-` + Secure di https), CSRF (cross-site, origin asing, tanpa header, same-site), pencabutan setelah Keluar, hanya sesi web, tukar token, perpanjangan, `safeNext`, `Referrer-Policy`.
- Appui (`internal/appui/web_signin_test.go`): redirect ke `/masuk` dengan `next`, mulai dengan cookie, tukar token lama, Keluar daring/luring, alur lupa sandi, desktop tetap formulir sendiri.
- Klien (`internal/client/cookie_session_test.go`).
- Playwright Chromium bawaan di 390 dan 1440 (server uji 8797): `/` → `/masuk`; atribut formulir benar; sandi salah tetap di formulir; masuk → app; reload tetap masuk; konteks baru dengan storage state yang sama tetap masuk; Keluar → `/masuk?info=keluar`, reload tetap di `/masuk`; storage state lama (cookie sudah dicabut) → `/masuk`. `sessionStorage` kosong, tidak ada token di `localStorage`. Tangkapan layar: `docs/screenshots/124-sesi-web/`.

## Catatan

- Belum: atur kata sandi atau buat akun (undangan, pemulihan) sebagai formulir HTML dengan `new-password`. Saat ini masih di app (canvas); `/masuk` menautkannya.
- Di instans https nama cookie memakai prefiks `__Host-`, jadi `SPACE_PUBLIC_URL` harus sama persis dengan origin yang dibuka pengguna; kalau tidak, cek origin menolak POST.
- Perlu uji owner di spacedev setelah deploy: Chrome menawarkan simpan kata sandi di `/masuk`, tab baru dan PWA tetap masuk.
