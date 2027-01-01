# AI full-access aman (BYOK)

## Status dan tujuan

Dokumen ini merencanakan akses MCP Space yang luas untuk AI eksternal, tetapi tetap aman: read luas dan write melalui draf yang hanya dijalankan setelah konfirmasi manusia. Tahap ini belum membuka seluruh domain sekaligus. Fondasi yang diimplementasikan adalah pengaturan notifikasi divisi dan pengaturan Ulang Tahun Kaderisasi.

Branch kerja: `feat/ai-full-access-safe`. Jangan deploy, merge, push ke `main`, atau mengubah instance produksi tanpa konfirmasi manusia.

## Arsitektur existing

- MCP utama: `internal/server/ai_mcp.go` (`/mcp`, Streamable HTTP).
- Registry tool: `internal/ai/registry.go` dan `internal/server/ai_registry.go`.
- Scope/OAuth: `internal/api/ai.go`, `internal/api/ai_scopes*.go`, `internal/server/ai_oauth*.go`.
- Draft, expiry, koneksi pemilik, dan settlement: `internal/server/ai_drafts.go`.
- Jalankan draf dan riwayat/undo: `internal/server/ai_actions.go`.
- Scope-fit role: `internal/server/ai_scope_fit.go`.

Aturan existing yang dipertahankan:

1. Koneksi MCP membutuhkan Bearer token dan scope eksplisit.
2. Scope hanya membatasi; role/capability pemilik tetap membatasi lagi.
3. `siapkan_*` tidak mengubah data. Ia menyimpan draft 24 jam dan meminta persetujuan manusia.
4. `jalankan_draf` memeriksa ulang scope, koneksi, status draft, expiry, dan hak domain saat dijalankan.
5. `ConfirmInSpace` menyembunyikan `jalankan_draf` dari daftar alat dan memakai halaman konfirmasi Space.
6. Setiap aksi yang berhasil masuk Riwayat AI; event audit menyimpan konteks koneksi/draf.

## Matriks kemampuan

| Area | Read | Write tahap ini | Confirmation | Scope |
|---|---|---|---|---|
| Pengingat pribadi | `daftar_pengingat` | `buat_pengingat`, `buat_pengingat_banyak`, `tandai_selesai`, `ubah_tenggat` | Existing: immediate personal writes | `reminders:read`, `reminders:write` |
| Tugas dan bukti | `daftar_tugasku`, `rekap_setoran`, `daftar_perlu_tinjauan`, `ringkasan_divisi` | `siapkan_tugas`, `siapkan_tugas_banyak`, `siapkan_tinjauan`, `siapkan_setor_bukti` | Chat yes atau Space | scope domain existing |
| Catatan/proker/list hari-H/refleksi | tool read existing | tool write/proposal existing | Draft/proposal sesuai tool | `notes:*`, `reflections:*` |
| Pengetahuan | `baca_pengetahuan` | `usulkan_pengetahuan` | Proposal; bukan publish langsung | `knowledge:read`, `knowledge:propose` |
| Bot/integrasi/status | inventarisasi berikutnya | Tidak ada di fondasi ini | N/A | `integrations:read` |
| Pengaturan notifikasi | `baca_pengaturan_notifikasi` | `siapkan_pengaturan_notifikasi` | Chat yes atau Space | `settings:notifications:read/write` |
| Ulang Tahun | `baca_pengaturan_ulang_tahun` | `siapkan_pengaturan_ulang_tahun` | Chat yes atau Space | `settings:birthday:read/write` |
| Template WhatsApp | `baca_template_wa` | `siapkan_template_wa` | Chat yes atau Space | `settings:whatsapp_templates:read/write` |
| Auth/OAuth/role/permission | Dilarang | Dilarang | Tidak dapat dibuka | tidak ada scope |
| Secrets/deploy/prod | Dilarang | Dilarang | Tidak dapat dibuka | tidak ada scope |
| Kirim WA/publish/test message | Status read saja nanti | Dilarang di tahap ini | Tidak dapat dibuka | tidak ada scope write |
| Delete/hapus data | Tidak | Dilarang di tahap ini | Tidak dapat dibuka | tidak ada scope |

Tool baru tidak menampilkan data telepon, identitas penyetuju, secret, token koneksi, atau data OAuth.

## Scope baru

- `settings:notifications:read`: membaca jadwal H-n, jam/menit lokal, dan interval overdue divisi.
- `settings:notifications:write`: menyiapkan draf perubahan jadwal; tidak menjalankan tanpa persetujuan.
- `settings:birthday:read`: membaca pengaturan Ulang Tahun yang aman untuk Kaderisasi.
- `settings:birthday:write`: menyiapkan draf pengaturan Ulang Tahun; tidak menjalankan tanpa persetujuan.
- `settings:whatsapp_templates:read`: membaca nama bot, sapaan, bahasa, dan templat pesan WhatsApp divisi (tanpa secret, kredensial, QR, sesi, atau grup).
- `settings:whatsapp_templates:write`: menyiapkan draf perubahan nama/sapaan/bahasa/templat bot WhatsApp divisi; tidak menghubungkan, memutus, atau mengirim pesan.

Scope baru ditambahkan ke `AIScopesIssued` sehingga personal token dan OAuth dapat memberikannya. Role-fit masih menentukan scope mana yang ditawarkan (`settings:whatsapp_templates:*` hanya untuk non-admin dengan `CapWhatsAppManage` di minimal satu Space aktif); setiap call tetap diperiksa ulang terhadap capability Space.

## Perbaikan authz, undo, dan domain WhatsApp (1.2.1)

- **Bug 1 — Ulang Tahun 403 permanen.** `mcpBacaPengaturanUlangTahun` dan `mcpSiapkanPengaturanUlangTahun` dulu membandingkan `view.ID` (Space ID) dengan `kader.ID` (Division ID), sehingga selalu 403. Kini `divisionID, err := aiDivisionTarget(view, sp)` dipanggil lebih dulu lalu dibandingkan `divisionID != kader.ID` (lihat `birthday_access.go`).
- **Bug 2 — Undo selalu 409.** Draf kini membawa `expected` dan `target` yang dipisah: saat dijalankan `expected = Before` dan `target = After`; saat Undo `expected = After` dan `target = Before`. `aiSettingsForwardPlan` / `aiSettingsUndoPlan` menghitungnya, dan `aiApplyNotificationPolicy` / `aiApplyBirthdaySettings` / `aiApplyWATemplate` menerima `expected`, `target` eksplisit. Saat Undo, `payload.Birthday` diisi objek `before` penuh (bukan hanya `Enabled`). `Before`/`After` di `undo` JSON diisi ulang dari state sebenarnya di dalam transaksi eksekusi.
- **Bug 3 — Authz bolong.** `mcpSiapkanPengaturanUlangTahun` memakai aturan `CanEdit` yang sama dengan `birthdayAccess` (admin, kadiv Kaderisasi, atau PJ di `cfg.Managers`; anggota biasa hanya boleh baca, BPH monitor tidak boleh ubah). Semua apply memeriksa ulang hak domain di dalam transaksi lewat `aiDivisionScope`: notifikasi butuh `CapTasksManage` dan periode tidak closed, Ulang Tahun butuh `CanEdit` dan periode tidak closed, template WhatsApp butuh `CapWhatsAppManage` dan periode tidak closed. `lockedAccount` saja tidak cukup.
- **Template WhatsApp.** `baca_template_wa` membaca `displayName`, `greeting`, `language`, `templates` saja (tanpa `accountJid`, status, error, QR, atau sesi). `siapkan_template_wa` membuat draf `settings.whatsapp_template` dengan validasi `validateWA` plus token `{judul}`, `{tenggat}`, `{sisa}`, `{pj}`, `{space}`, `{tautan}`, `{body}`, `{title}`, `{name}`, `{greeting}`; eksekusi hanya lewat `jalankan_draf`/konfirmasi manusia, tercatat di audit `whatsapp.templates.ai` (plus `whatsapp.*` event) dan bisa di-undo.

## Konfirmasi dan eksekusi

1. AI memanggil `baca_*` untuk membaca kondisi sekarang.
2. AI memanggil `siapkan_*`. Server memvalidasi payload dengan validator domain existing, membaca before state, dan membuat draft `settings.notification`, `settings.birthday`, atau `settings.whatsapp_template`.
3. Draft menyimpan ringkasan, diff, before state, after state, periode, divisi, dan koneksi pemilik.
4. AI menampilkan diff lalu bertanya: “Lanjut?”.
5. AI hanya memanggil `jalankan_draf` setelah pemilik menjawab ya dalam percakapan yang sama.
6. Bila `ConfirmInSpace` aktif, `jalankan_draf` tidak ditawarkan; AI mengirim tautan `/k/<token>` dan manusia menekan Setuju di Space.
7. Settlement memakai request konteks asli sehingga `lockedAccount` dan audit tetap berjalan seperti handler biasa.

## Stale state dan transaksi

- Notification policy: settlement mengunci baris policy dan membandingkan current state dengan `expected` (before saat eksekusi, after saat undo). Bila berbeda, settlement gagal dengan conflict dan AI harus membuat draft baru.
- Birthday settings: settlement mengunci baris `birthday_settings`, lalu membandingkan field mutable dengan `expected` sebelum apply. Source dan managers tidak ditimpa oleh tool ini.
- Template WhatsApp: settlement mengunci baris `wa_connections`, membandingkan nama/sapaan/bahasa/templat dengan `expected`, lalu menaikkan `version` tanpa menyentuh sesi.
- Tidak ada partial update. Validasi domain, pemeriksaan hak domain, dan audit berada dalam transaction yang sama.

## Audit dan undo

- Event audit baru: `notifications.policy.ai`, `birthday.settings.ai`, dan `whatsapp.templates.ai` (plus event WhatsApp `whatsapp.*`).
- Riwayat AI menyimpan kind `settings.notification`, `settings.birthday`, dan `settings.whatsapp_template` dengan `Before`/`After` di `AIAction.Undo`.
- Undo hanya melalui endpoint manusia existing. Ia memulihkan before state dengan validator/transaction yang sama, bukan menghapus baris.
- Undo memeriksa keadaan sekarang masih sama dengan `After` (bukan membandingkannya dengan `Before` yang sudah usang), lalu menulis `Before` penuh — termasuk seluruh `BirthdaySettings` saat domainnya Ulang Tahun.

## Yang sengaja tidak diimplementasikan

- Hapus data, reset, delete, destructive migration, atau penghapusan template/note/task.
- Ubah role, permission, membership, auth, OAuth, token, secrets, atau konfigurasi server.
- Deploy, update feed, publish release, ubah instance prod/stable.
- Kirim WA/test message/publish/kirim ulang outbox.
- Sinkronisasi Sheets, promote source, save/delete orang, konfirmasi ulang tahun, atau kirim birthday.
- Integrasi/bot connect/disconnect.

## Tahap berikutnya

1. Template WhatsApp sudah punya `baca_template_wa` dan `siapkan_template_wa`; lanjutkan dengan status integrasi/bot (read-only) dan validasi token di sisi render bot.
2. Luapkan read tools domain lain secara granular: proker, rapat, catatan, list hari-H, refleksi, pengetahuan, dan integrasi status. Jangan menyatukan semuanya menjadi satu scope luas.
3. Tambah integration test MCP/DB untuk scope missing, role fit, prepare tanpa mutasi, confirmation chat/Space, stale draft, execute, audit, dan undo.
4. Tambah `ConfirmInSpace`/`jalankan_draf` regression test untuk kind settings baru.
5. Review ulang brief MCP agar alat baru muncul otomatis atau dikelompokkan dengan benar.
6. Review dokumentasi developer (`ai_developers.html`, `ai_llms.txt`, OpenAPI) setelah nama/behavior final stabil.
