# Rencana — Anggota A dan Catatan rapat A (+ timer)

Status: **rencana, belum diimplementasi** (9 Nov 2026). Desain terpilih owner:

- Anggota → canvas `0b2425c385f0`, desain 1 (A · Desktop, winner) dan 2 (A · HP).
- Catatan rapat → canvas `8eef2f092aab`, desain 1 (A · Desktop, winner) dan 2 (A · HP), dengan **timer rapat opsional** (gaya timer agenda varian B).

Semua tanda {{Asumsi}} perlu dikonfirmasi owner sebelum tahap yang menyentuhnya. Data di canvas adalah dummy.

## 1. Yang dibangun

### Anggota A
- Tabel tetap (Nama, Role, Kelompok, Beban aktif, WhatsApp, aksi), dengan isi yang lebih mudah dibaca: avatar, badge role (Kadiv gelap, 45 aksen, Pendamping biru, Anggota netral, role kustom netral), beban sebagai bar 8 segmen (aktif abu, lewat tenggat merah) + teks "5 aktif · 1 lewat", WhatsApp sebagai status berwarna.
- Kepala halaman: kalimat kewenangan, **Izin arsip** (outline), **Undang anggota** (utama).
- Bilah alat: cari nama, chip filter Semua / Pengurus / Anggota / Belum tertaut / Ada yang lewat, urutkan (Beban, Nama).
- Aksi baris: **Ping**, **Ubah akses**, menu ⋯ (Lihat tugas, Keluarkan…). Baris kadiv sendiri: "Pemilik divisi", tanpa aksi.
- **Drawer Ubah akses** (desktop menimpa dari kanan, HP bottom sheet): Role dasar (kartu radio + penjelasan) → Wakil operasional (45) sakelar + penjelasan → Kelompok (chip, "tidak menambah kewenangan") → Role kustom (checkbox + kewenangannya, tautan Kelola role kustom) → **Ringkasan "Yang bisa dilakukan …"** (dihitung di klien) → kotak merah **Keluarkan dari divisi** → kaki "N perubahan belum disimpan · Batal · Simpan akses".
- **Dialog Keluarkan**: akibatnya, pilihan "Alihkan N tugas aktif ke …", Batal / Keluarkan anggota (merah).
- Panel bawah: Undangan tertunda (Kirim ulang / Cabut), Kewenangan role (ringkas).
- Keadaan kosong: hasil cari kosong (Hapus pencarian / Undang lewat email) dan divisi tanpa anggota.

### Catatan rapat A
- Bilah dokumen: remah Rapat › judul, label Notulen, "Diedit baru saja", avatar yang sedang membuka, tombol privasi + Bagikan, ⋯.
- Dokumen satu kolom 720 px: judul besar, **properti rapat** (Tanggal, Tempat, Kehadiran hadir/izin, Tag, Timer), blok.
- Blok: handle **+** dan **⠇** di kiri blok (hover), menu **/** dengan grup *Notulen* (Action item, Keputusan, Kehadiran) di atas *Blok dasar* (Heading, Checklist, Toggle, Callout, dst.), **@** untuk anggota dan tugas (#T), **#tag**.
- Keputusan = blok callout hijau. Action item = checklist + @PJ + tenggat + **Jadikan tugas** (setelah dibuat menjadi chip `#T22`).
- Popover Bagikan: Hanya saya / Pengurus divisi / Semua anggota divisi, sakelar "Kirim ringkasan ke grup WA", Salin tautan.
- Catatan baru: pemilih template (Notulen rapat divisi, Evaluasi, Rapat singkat, Kosong) + info rapat terjadwal berikutnya.
- HP: properti dilipat jadi satu baris, bilah blok di atas keyboard (+, H2, checklist, keputusan, @, #, urungkan), grid blok di sheet.

### Timer rapat (opsional)
- Properti **Timer**: tombol "Mulai timer" (+ "opsional · 45 mnt untuk 3 agenda"). Saat jalan: waktu total, "dari 45:00 · Agenda 2", Jeda, Hentikan.
- Durasi per agenda: chip durasi di butir agenda (atau heading agenda). Saat jalan: agenda selesai "✓ 14:20", agenda sekarang "08:12 tersisa" + bar, berikutnya durasi rencana.
- **Pil menempel** di atas dokumen (desktop kanan, HP tengah): agenda sekarang + sisa waktu + total, Jeda, Sembunyikan (×). Tidak ikut fokus ketik, tidak menutupi teks (berada di alur dokumen, sticky).
- **Waktu agenda habis**: pil berubah kuning "Waktu agenda 2 habis +01:30" dengan **+5 mnt** dan **Agenda 3 →**; di HP bilah kuning di bawah properti. Tanpa suara/modal.
- Timer tidak wajib: tanpa durasi agenda, timer hanya menghitung total.

## 2. Kondisi kode sekarang (yang dibaca)

| Area | Berkas | Catatan |
|---|---|---|
| Anggota | `internal/appui/members_view.go` (457 baris), `members.go` (293) | Tabel kolom tetap (`memberColumns`), "Ubah role" membuka `memberRowEditor` inline; `memberEditor` (role dasar, kelompok khusus Mediatek, role kustom, Simpan akses); konfirmasi `remove-member`, `revoke-invite`, `delete-role`, `appoint45` (+ "Sesuaikan kewenangan 45"), `remove45`; `memberLoad` menghitung tugas belum selesai dari tugas Space yang sudah dimuat. |
| API anggota | `internal/api/access.go` | `Member` punya Role, Roles, Groups, CustomRoleIDs, Capabilities, WhatsAppLinked (*bool). **Tidak ada email** dan tidak ada tanggal bergabung. 45 hanya satu per divisi (`Remove45` tanpa user). |
| Catatan | `notes_document.go` (759), `notes_controller.go` (1303), `notes_view.go` (671) | Editor blok berbasis panel (pilih blok → `blockEditor`), paging blok 8/halaman, kunci editor tunggal (Acquire/Takeover/Release), versi + draf pemulihan, "Jadikan tugas/reminder" dari blok/butir (`OnExtract`, `NoteLinkTask`). |
| API catatan | `internal/api/notes.go`, `notes_validate.go` | Blok: heading, paragraph, bulleted/numbered list, checklist, table, divider. Span: text, bold, link. **Tipe tak dikenal ditolak** saat tulis. `Note.MeetingID`, `TemplateKind=meeting`. Tidak ada field privasi. Isi `jsonb` (`0005_notes.sql`). |
| Rapat | `internal/appui/meetings.go`, `internal/api/meetings.go` | `Meeting` punya Participants dengan `AttendanceStatus`/`AttendanceNote`, `RecordAttendance`, `NoteID`. Tidak ada agenda terstruktur. |
| Komponen | `task_detail.go` (modal), `tasks_view.go` (`cancelTaskDialog`), `chrome.go` (`pingDialog`), drawer Buat tugas | Pakai ulang pola drawer/modal/bottom sheet yang sudah ada (menu ⋯ kartu board, d4d9ba1, sudah punya bottom sheet HP). |

## 3. Data, API, migrasi

### Anggota — tanpa migrasi
- Semua aksi sudah punya endpoint: `UpdateMember` (role, groups, customRoleIds), `Appoint45`/`Remove45`, `RemoveMember`, undangan, role kustom.
- Ringkasan kewenangan: dihitung di klien dari role dasar + 45 + role kustom terpilih memakai tabel yang sama dengan `operationalRoleChoices` dan teks "Kewenangan role". {{Asumsi}} cukup untuk pratinjau; sumber kebenaran tetap `Capabilities` dari server setelah simpan.
- 45 di drawer: menyalakan sakelar saat sudah ada 45 lain → dialog "Ganti 45 dari X ke Y?" (Remove45 lalu Appoint45, atau satu endpoint bila server sudah mengizinkan). "Sesuaikan kewenangan 45" tetap ada sebagai tautan di bawah sakelar.
- Simpan akses = satu `UpdateMember` + (bila berubah) panggilan 45 terpisah; urutan dan pesan galat per langkah.
- Email di baris: **tidak** ditampilkan (API tidak mengirim email anggota). Baris kedua diganti kelompok/role kustom. {{Asumsi}} owner setuju; menambah email ke `Member` = perubahan API + privasi, di luar rencana ini.
- "Lewat tenggat" per anggota: dihitung dari tugas Space yang sudah dimuat (perluasan `memberLoad`), tanpa request baru.
- Dialog Keluarkan dengan "Alihkan N tugas ke …": **butuh keputusan**. Opsi a) klien memindah PJ tugas satu per satu lewat endpoint tugas yang ada lalu `RemoveMember`; opsi b) endpoint server atomik. Rekomendasi: tahap awal tampilkan jumlah tugas + tautan "Lihat tugas" dan wajibkan dialihkan dulu (tanpa pengalihan massal), pengalihan massal menyusul.

### Catatan — blok baru di dokumen (tanpa migrasi tabel)
Isi tetap `jsonb`; yang berubah validasi + tipe:

| Blok/atribut | Bentuk usulan | Catatan |
|---|---|---|
| `callout` | `{type:"callout", variant:"info"\|"decision", spans}` | Keputusan = `variant:"decision"`. |
| `toggle` | `{type:"toggle", text, children:[NoteBlock]}` | Kedalaman maks 1 {{Asumsi}}; masuk hitungan `NoteMaxBlocks`. |
| Action item | butir `checklist` dengan `assigneeId?`, `dueOn?`, `taskId?` | Tidak perlu tipe baru; `taskId` terisi setelah Jadikan tugas (juga tetap buat `NoteLink`). |
| Mention | `Span{mention:{kind:"user"\|"task", id}}` | Teks span tetap berisi nama (fallback untuk klien lama). |
| Tag | `Note.Tags []string` | Disimpan di kolom note, bukan di isi. |
| Durasi agenda | butir `numbered_list` dengan `minutes?` (atau heading dengan `minutes?`) | Dipakai timer. |

- `ValidateNoteContent` (server + klien) menerima tipe/field baru; klien lama yang menerima tipe tak dikenal harus menampilkan blok "tidak didukung" alih-alih membuang isi. **Risiko kompatibilitas**: kirim perubahan server lebih dulu, klien menyusul.
- **Migrasi kecil**: `0028_note_meta.sql` — `notes.tags text[] not null default '{}'`, `notes.visibility text not null default 'division' check (visibility in ('private','managers','division'))`. Hak baca server mengikuti `visibility` (private = pembuat + kadiv? {{Asumsi}}). Tanpa ini, popover Bagikan hanya bisa menampilkan "Semua anggota divisi" (sesuai perilaku sekarang).
- "Kirim ringkasan ke grup WA": memakai layanan bot yang ada (Tahap 7) — pesan teks berisi keputusan + action item + tautan. Endpoint baru `POST /notes/{id}/summary/whatsapp` {{Asumsi}}; boleh ditunda.
- Kehadiran di properti: **bukan** data catatan; baca/ubah `Meeting.Participants` lewat `RecordAttendance` bila `Note.MeetingID` ada. Catatan tanpa rapat tidak menampilkan baris Kehadiran.

### Timer — rekomendasi: **status di server, sederhana**
- Pilihan lokal saja: tiap perangkat punya timer sendiri, hilang saat pindah perangkat, peserta lain tidak melihat. Murah, tapi tidak cocok untuk rapat (notulis di laptop, kadiv di HP).
- Rekomendasi: simpan **status timer di `meetings`** (bukan di isi catatan, supaya tidak menaikkan versi/konflik kunci editor):
  `0029_meeting_timer.sql` — `timer_started_at timestamptz null`, `timer_paused_at timestamptz null`, `timer_paused_seconds int not null default 0`, `timer_agenda_index int not null default 0`, `timer_agenda_started_at timestamptz null`, `timer_extra_seconds int not null default 0`.
  Endpoint `POST /meetings/{id}/timer` dengan aksi `start|pause|resume|next|extend(+300)|stop`, ExpectedVersion seperti `MeetingRequest`. Waktu dihitung di klien dari stempel waktu server (tanpa tick ke server). Durasi agenda dibaca dari blok agenda catatan.
- Siapa yang boleh: yang boleh menyunting catatan atau mengelola rapat (`Meeting.CanManage`). Yang lain hanya melihat pil.
- "Sembunyikan" = preferensi lokal per perangkat (tidak mengubah timer).
- Catatan tanpa rapat: timer lokal saja (tanpa endpoint), dengan teks "Timer hanya di perangkat ini".

## 4. Tahap kecil (dikirim satu per satu)

Setiap tahap: branch sendiri dari tip terbaru, test lolos (kecuali 3 test NoteDocument lama), gofmt, laporan di `docs/handoff/`, tanpa deploy.

**Anggota**
1. **A1 — Tabel baca**: avatar, badge role, bar beban (+ lewat tenggat dari tugas termuat), status WA berwarna, kepala halaman (Izin arsip, Undang), cari + chip filter + urutkan, keadaan kosong. Tanpa perubahan alur edit. Berkas: `members_view.go`.
2. **A2 — Drawer Ubah akses (desktop) + sheet (HP)**: pindahkan `memberEditor` ke drawer; urutan bagian, kartu radio dengan penjelasan, kelompok, role kustom, ringkasan kewenangan, kaki dengan hitungan perubahan; 45 sebagai sakelar (dialog ganti 45). Hapus panel inline. Berkas: `members.go`, `members_view.go`, komponen drawer/sheet bersama.
3. **A3 — Keluarkan yang aman**: kotak merah di drawer + dialog dengan jumlah tugas aktif; blokir bila masih ada tugas (tautan Lihat tugas). Pengalihan massal = tahap terpisah setelah keputusan.
4. **A4 — Panel bawah**: Undangan tertunda + Kewenangan role ringkas; menu ⋯ baris.

**Catatan rapat**
5. **C1 — Server blok baru** (tanpa UI): tipe `callout`/`toggle`, field butir checklist (`assigneeId`, `dueOn`, `taskId`), span `mention`, `minutes` agenda; validasi + test di `internal/api/notes_validate*.go` dan server. Klien lama: render "blok tidak didukung".
6. **C2 — Tata letak dokumen**: bilah dokumen, judul besar, properti (Tanggal/Tempat dari rapat, Kehadiran dari `Meeting.Participants`), kolom 720 px, autosave "Diedit baru saja" dari alur draf/simpan yang ada.
7. **C3 — Interaksi blok**: handle + / ⠇ (sisip, seret = `moveBlock`), menu `/` (grup Notulen dulu), bilah blok HP. Ini perubahan terbesar pada `notes_document.go`; pertahankan kunci editor dan paging untuk dokumen panjang.
8. **C4 — Mention & action item**: `@` anggota/tugas, butir action item dengan PJ + tenggat, "Jadikan tugas" mengisi `taskId` + chip #T (memakai `OnExtract`/`NoteLinkTask` yang ada).
9. **C5 — Template & catatan baru**: pemilih template; template Notulen berisi Agenda (dengan menit), Pembahasan, Keputusan, Action item; isi otomatis dari rapat terjadwal.
10. **C6 — Privasi & tag** (migrasi 0028): popover Bagikan, hak baca server, tag.
11. **T1 — Timer lokal**: properti Timer, durasi agenda, pil sticky, jeda/sembunyikan, peringatan waktu habis (+5 mnt / agenda berikutnya). Semua di klien.
12. **T2 — Timer bersama** (migrasi 0029 + endpoint): status di server, sinkron lewat pembaruan rapat yang ada.
13. **C7 — Ringkasan ke WhatsApp** (opsional, setelah keputusan).

Urutan yang disarankan: A1 → A2 → A3 → C1 → C2 → T1 → C3 → C4 → A4 → C5 → C6 → T2 → C7. A1 dan C1 bisa paralel (berkas berbeda).

## 5. Test

- Anggota: test tabel (label role, teks beban + lewat, WA nil/true/false), filter/cari, drawer hanya untuk yang berhak (`memberCanEdit`, 45 tidak bisa atur akses), hitungan perubahan dan isi `UpdateMemberRequest`, ringkasan kewenangan per kombinasi role, dialog ganti 45, Keluarkan diblokir saat ada tugas aktif.
- Catatan: `ValidateNoteContent` untuk tiap tipe/field baru (batas ukuran, kedalaman toggle, mention id kosong), round-trip JSON, klien lama menampilkan blok tak dikenal tanpa kehilangan isi, `moveBlock`/sisip lewat handle, menu `/` memasukkan blok yang benar, Jadikan tugas mengisi `taskId` dan `NoteLink`, pembaca tanpa izin tugas hanya dapat reminder (keputusan 9 Nov tetap).
- Timer: fungsi murni `timerState(now, meetingTimer, agendaMinutes)` → agenda aktif, sisa, lewat (tabel kasus: jeda, lanjut, +5 mnt, agenda tanpa durasi, lewat tengah malam); sembunyikan tidak mengubah status; T2: endpoint aksi + konflik versi.
- Semua build/test lewat lock memori (`flock /tmp/space-build.lock … GOMAXPROCS=1 …`) seperti brief canvas A.

## 6. Risiko

- **Editor blok gaya Notion di MyGo**: handle hover, seret dan menu `/` di posisi kursor bergantung kemampuan MyGo v0.7.1 (fokus teks, posisi caret, drag). Mulai C3 dengan spike kecil; cadangan: + / ⠇ tampil di blok terpilih (bukan hover), seret diganti Naik/Turun.
- **Kompatibilitas blok**: klien lama menolak/membuang tipe baru. Kirim C1 server + fallback render lebih dulu, tunda pemakaian tipe baru sampai web/desktop diperbarui.
- **Kunci editor tunggal**: timer dan kehadiran tidak boleh menulis isi catatan (karena itu disimpan di rapat).
- **Ringkasan kewenangan di klien bisa beda dengan server**: tampilkan ulang dari `Capabilities` setelah simpan; teks penjelasan role satu sumber.
- **45 satu per divisi**: sakelar di drawer harus jelas soal mengganti 45 yang ada.
- **Email anggota tidak ada di API**: desain menampilkan email; diganti info lain kecuali owner minta perubahan API.
- **Privasi catatan** (C6) mengubah hak baca: perlu test akses dan cek arsip/izin arsip tidak membuka catatan "Hanya saya".
- RAM VPS 1,9 GB: tahap kecil, satu build sekaligus.
