# Promosi Hubungkan AI (#135)

Cabang `feat/135-promosi-ai`, dari `origin/dev`. Desain: kanvas `09c257a9009a` "Space — promosi Hubungkan AI".

## Keputusan owner

- **Opsi A.** Entri **Hubungkan AI** di sidebar, dengan logo keempat AI, di atas Panduan. Setelah ada AI terhubung, entri itu menjadi **AI terhubung · N** dengan daftar di sampingnya. Di HP entri ini berupa baris di atas Menu.
- **Sapaan Ace sekali, dari opsi B.** Hanya untuk akun yang belum menghubungkan AI, dan hanya sekali.
- **Ctrl K, dari opsi C.** Hubungkan AI ditemukan lewat kata "ai", "claude", "gpt", "gemini", atau "muse".
- **Langkah pembuka baru di dialog Hubungkan AI.** Isinya contoh kalimat per peran, empat jaminan, dan catatan bahwa brief dikirim otomatis.
- **Logo:** Muse memakai logo asli dari dev (#120); Gemini memakai yang digambar `aiAgentMark`, jadi aset #134 ikut berlaku begitu digabung.
- **Pelajari membuka `/docs/ai`** dari situs docs #136, di server anggota itu sendiri (`aiDocsPage`, dilengkapi alamat server agar aplikasi Windows membukanya di browser). Diisi saat digabung ke dev bersama #136. Bila konstanta dikosongkan, Pelajari kembali membuka artikel Panduan `hubungkan-ai`.
- **Jumlah N harus segar.** Event realtime `ai` dari #133 menandai daftar basi (`aiHeard`), lalu `tickIntegrations` memuatnya ulang di halaman mana pun, sehingga N langsung berubah (`TestAIPromoCountFollowsRealtime`). Daftar juga tetap dimuat ulang saat halaman dibuka dan secara berkala, untuk server lama atau aliran yang terputus.

## Yang dibangun

| Bagian | Berkas |
|---|---|
| Entri sidebar, daftar AI terhubung, baris Menu HP, langkah pembuka, sapaan Ace, penyegaran jumlah | `internal/appui/ai_promo.go` (+ `ai_promo_test.go`) |
| Dialog digambar di akar shell, jadi bisa dibuka dari halaman mana pun | `chrome.go` (`aiFlowRoot` di kedua shell), `integrations_view.go` (tidak lagi digambar di halaman Integrasi) |
| Langkah `aiStepIntro` (Ace, judul, kaki dialog) | `integrations_view.go`, `ai_promo.go` |
| Aksi Ctrl K "Hubungkan AI" | `quicknav.go` |
| Preferensi perangkat `aiGreeted` (ID akun, dipisah koma) | `preferences.go` |
| Kosongkan daftar AI saat ganti akun | `chrome.go` (`resetWorkspace`) |

Detail perilaku:
- **Siapa yang melihat.** Semua akun orang, kecuali akun admin bersama (`aiPromoAvailable`). Server tetap menolak admin, jadi ini hanya soal tampilan.
- **Jumlah N.** Daftar dimuat sekali saat masuk. Daftar dimuat ulang saat halaman lain dibuka bila umurnya sudah 2 menit (`aiPromoRefresh`), atau tiap 10 menit bila halaman tetap sama (`aiPromoIdleRefresh`). Pemeriksaan itu menumpang tick chrome 15 detik. Selama dialog Hubungkan AI terbuka, promosi tidak memuat ulang karena dialog punya poll sendiri. Bila keduanya berjalan bersamaan, "Cek lagi" bisa nonaktif di tengah muatan. Setelah #133 digabung, event `ai` dan `Refocused` memperbarui `a.integrations.conns`, dan entri membacanya langsung. Nama field #133 sengaja tidak dipakai di sini.
- **Pembuka.** Sidebar, Menu, Ace, dan Ctrl K membuka dialog di `aiStepIntro`. Tombol "Hubungkan AI baru" di Pengaturan → Integrasi tetap langsung ke pilih AI. Tab peran default mengikuti peran akun: BPH pemantau → BPH; kadiv, 45, atau pendamping → Kadiv & 45; lainnya → Anggota. Tiap tab berisi tiga contoh. Baris brief harus tetap terlihat tanpa menggulir pada 1440×900.
- **Sapaan.** Muncul 20 detik setelah shell terbuka, hanya bila daftar sudah dimuat, belum ada AI terhubung, dialog tidak terbuka, dan onboarding tidak sedang meminta perhatian. Kondisi terakhir dicek `aiOnboardingBusy`: tur, sambutan, atau dialog profil sedang terbuka, atau progres onboarding belum dimuat. Akun yang sudah selesai onboarding tetap disapa. Jangan pakai `onboardingActive()` di sini, karena nilainya true untuk setiap anggota yang punya Space divisi. Di desktop dengan pulau, sapaan memakai `Ace.Say` selama 12 detik lalu `Hush`. Di web atau bila pulau mati, sapaan berupa toast dengan tombol **Lihat** yang membuka pembuka. Akun dicatat di preferensi `aiGreeted` sebelum sapaan tampil, jadi sapaan muncul sekali per akun per perangkat.

## Belum

- `aiDocsPage` sudah diisi `/docs/ai` saat digabung dengan #136; `TestAIPromoLearn` memeriksa Pelajari membuka `<server>/docs/ai`.
- Penyegaran saat jendela atau tab kembali fokus datang dari #133 (`Refocused`), bukan dari cabang ini.

## Uji

- `go test -p 1 ./internal/appui`: semua `TestAIPromo*` dan `TestIntegrations*` lulus. Yang gagal hanya dua tes yang memang gagal di dev tanpa libpango (`TestUndoDeleteNoteAttachment`, `TestNoteTitleWrapsInsteadOfCut`).
- Screenshot di `docs/screenshots/135-promosi-ai/`, diambil dengan Chromium Playwright pada 1440×900 dan 390×844, tema terang dan gelap, di server uji lokal dengan data dummy. Akun yang dipakai: Rani (anggota Mediatek, belum ada AI) dan Bima (kadiv Mediatek, Claude, ChatGPT, dan Muse).
