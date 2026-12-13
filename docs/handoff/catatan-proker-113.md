# Catatan berjenis dan proker (#113, Space 1.1)

Keputusan owner 11 Des 2026: [register NTP-01–05](../decision-register.md#keputusan-owner-11-desember-2026--catatan-berjenis-dan-proker-113). Migrasi `0047_notes_kind_proker.sql`.

## Model

| Tabel/kolom | Isi |
|---|---|
| `notes.kind` | `''` (tanpa jenis; semua catatan sebelum 1.1, kecuali catatan rapat yang diisi `rapat` oleh migrasi), `pribadi`, `proker`, `rapat`, `list_hari_h`, `refleksi` (`api.NoteKind*`) |
| `notes.visibility` | `private` (hanya penulis), `division` (bawaan, "Hanya divisi ini"), `pengurus` (semua pengurus aktif periode itu, hanya baca) |
| `notes.proker_id`, `notes.deleted_by` | proker catatan; siapa yang memindahkan ke sampah (`deleted_at` sudah ada sejak 0006) |
| `prokers` | `period_id`, `owner_division_id`, `name` (unik per periode, tanpa huruf besar/kecil), `chair_id`, `note_id` (catatan utama) |
| `meetings.proker_id`, `meetings.notetaker_id` | rapat/eval milik proker, dan notulennya |

Blok catatan mendapat dua field opsional: `id` (untuk alat yang mengubah satu blok) dan `source` (`{kind:"ai", name, connectionId, at}`). Klien sebelum 1.1 membuang field ini saat menyimpan; server mengembalikannya untuk blok yang isinya tidak berubah (`keepBlockMeta`). Blok AI yang diubah orang menjadi milik orang itu.

## Izin (server, `noteAccess`)

- `private`: hanya `created_by`, admin bersama juga tidak.
- `division`: seperti sebelumnya (`notes.read`/`notes.manage` di Space).
- `pengurus`: pengurus aktif periode itu yang bukan anggota Space membaca saja.
- Notulen rapat catatan itu dan ketua proker catatan itu boleh menulis, juga dari divisi lain, selama pengurus aktif.
- Proker: buat/ubah hanya kadiv divisi penyelenggara (`isKadiv`). Daftar proker: semua pengurus periode.

## API

| Endpoint | Guna |
|---|---|
| `GET /api/periods/{p}/notes?kind=&proker=&q=` | catatan periode yang boleh dibaca, lintas Space; `kind=none` untuk tanpa jenis |
| `PUT /api/notes/{n}/meta` | ubah jenis, visibilitas, proker (`clearProker`); hanya penulis yang menjadikan Pribadi atau membukanya |
| `GET /api/periods/{p}/notes/trash`, `POST /api/notes/{n}/restore` | sampah |
| `POST /api/notes/{n}/events/{e}/undo` | batalkan perubahan AI (`note.ai.append`, `note.ai.create`, `note.ai.edit`); sekali per event |
| `GET/POST /api/periods/{p}/prokers`, `GET/PATCH /api/prokers/{id}` | proker |
| `POST /api/notes` dan rapat | `NoteCreateRequest.kind/visibility/prokerId`; `MeetingRequest.prokerId/notetakerId` (nil = tetap, ID nol = hapus; klien lama tidak mengubahnya). Rapat dengan proker tanpa catatan mendapat catatan `rapat` (template Evaluasi bila judulnya memuat "eval") |

## Rantai notulen

`scheduleNotulen` ikut tik penjadwal. Rapat yang punya proker atau notulen, sudah selesai (`ends_at`) dan catatannya belum ada atau masih versi 1: H+1 notulen (atau penyelenggara), H+2 ketua proker (atau penyelenggara), H+3 kadiv divisi penyelenggara, masing-masing pukul 09.00 zona rapat, hanya pada harinya (tidak disusulkan). Dikirim sebagai `delivery_events` jenis `ping` dengan `related_kind=meeting`, kunci `notulen:<rapat>:<langkah>`, pesan `notulen` (perangkat + WhatsApp). Notulen dan ketua dari divisi lain tetap melihatnya (`deliveryVisible`). {{Assumption}} jam 09.00.

## AI (MCP)

Alat di `internal/ai/tools_notes.go`, handler di `internal/server/ai_tools_notes.go` (registry #112). AI tidak menulis saat orang lain memegang kunci editor (`note_locked`); nama proker/bagian/catatan yang ambigu ditolak dengan pilihannya. `tambah_ke_catatan` dengan `proker` + `bagian`: judul rapat/eval proker itu → catatan rapatnya; selain itu → heading di catatan utama (dibuat bila belum ada).

## Kontrak untuk #114 (refleksi, list hari-H)

- Konstanta: `api.NoteKindRefleksi = "refleksi"`, `api.NoteKindListHariH = "list_hari_h"`.
- Buat catatan berjenis lewat `store.NoteRow{Note: api.Note{Kind: ..., Visibility: ..., Proker: &api.ProkerRef{ID: ...}}}` + `s.store.InsertNote`, atau `POST /api/spaces/{s}/notes` dengan `kind`/`visibility`/`prokerId`. Tautkan dari tabel #114 ke `notes.id`.
- Cari: `store.PeriodNoteIDs(ctx, q, period, store.NoteFilter{Kind: api.NoteKindRefleksi})` lalu `s.visibleNotes` untuk izin.
- Refleksi yang sensitif: pakai `visibility = private` agar hanya penulisnya yang membaca.

## Menunggu pilihan canvas

UI di build ini minimum dan netral: pilihan jenis dan siapa yang membaca di "Catatan baru", bagian "Jenis & akses" di panel catatan (jenis, siapa yang membaca, proker), saringan jenis/proker di daftar, label "oleh <AI>" di atas blok AI. Belum ada: halaman proker dan form buat proker di aplikasi (lewat API/AI saja), daftar lintas Space (`/periods/{p}/notes`) di aplikasi, layar sampah dan tombol "Batalkan" di riwayat, pilih proker/notulen di form rapat.
