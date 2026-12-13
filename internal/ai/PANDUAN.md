# Panduan tool MCP Space

Untuk semua sesi yang menambah tool MCP (catatan, proker, refleksi, kadiv, …). Tujuannya: AI yang tersambung benar-benar mengerti kapan memakai sebuah tool, dan tidak pernah menyimpan sesuatu yang dibaca orang lain tanpa izin pengurusnya.

## Cara mendaftar

```go
// internal/server/ai_tools_<fitur>.go
func init() {
	registerMCPTool(ai.Tool{
		Name: "tambah_ke_catatan", Title: "Tambah ke catatan",
		Scope: api.ScopeNotesWrite, Annotations: ai.Write,
		Description: ai.Desc(apa, kapan, jangan, persetujuan),
		Schema: map[string]any{"type": "object", "required": []string{"…"}, "properties": map[string]any{…}},
	}, func(s *Server, r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
		var in struct{ … }
		if err := mcpArgs(raw, &in); err != nil { return nil, err }
		…
		return mcpResult("Kalimat singkat untuk anggota.", map[string]any{…}), nil
	})
}
```

- Scope baru di `internal/api/ai_scopes_<fitur>.go`; tambahkan ke `AIScopesIssued` lewat `init()`.
- `Scope` kosong berarti semua koneksi boleh (hanya untuk tool yang tidak membuka data baru, seperti `siapa_aku` dan `catat_kebutuhan`).
- Kembalikan `*apiError` (`badRequest`, `fail`, `c.need`) untuk penolakan: teksnya sampai ke AI sebagai `isError` dan tercatat sebagai kebutuhan "gagal: <tool>" di halaman Kebutuhan AI.
- Izin tetap dicek di handler yang sudah ada (`authz`). AI tidak pernah lebih dari pemiliknya.
- Setiap perubahan dicatat lewat `s.record`; `aiAudit` menambahkan `source = 'ai'` dan `via = <nama AI>` sendiri.
- Tidak ada tool hapus permanen.

## Menulis `Description` dengan `ai.Desc`

`ai.Desc(apa, kapan, jangan, persetujuan)` menghasilkan:

```
<apa yang dilakukan, 1–2 kalimat>
Pakai saat: <situasi nyata, dengan contoh ucapan pengurus>
Jangan pakai: <situasi yang mirip tapi salah, dan alat yang benar untuknya>
Sebelum memanggil: <kalimat yang harus diucapkan AI dan izin yang ditunggu>
```

Aturan:
1. **Bahasa Indonesia, istilah Space** (glosarium `internal/appui/glossary.go`): hasil yang diharapkan, PJ utama, tenggat, Pengingat, Ping, notulen, Catatan, tindak lanjut, Wakil kadiv (45), Space (bukan "ruang").
2. **Kapan dipakai** ditulis dari sudut ucapan pengurus ("tadi rapatnya…", "masukkan ke catatan proker ITC").
3. **Kapan jangan** menyebut alat lain yang benar. Contoh: "untuk tugas divisi, pakai daftar_tugasku; ini hanya Pengingat pribadi".
4. **Wajib untuk tool yang menyimpan sesuatu yang dibaca orang lain** (catatan, notulen, refleksi, usulan, ping, kebutuhan): isi `persetujuan` dengan kalimat yang menyebut **ke mana data masuk dan siapa yang bisa membacanya**, lalu minta `disetujui: true` di skema. Tolak dengan `aiConsent(in.Disetujui, "siapa yang membaca")` bila belum. Contoh refleksi:
   > "Jawabanmu nanti akan masuk ke Refleksi di HIMASIF Space dan bisa dibaca Divisi Kaderisasi, kadiv, dan BPH. Mau aku simpan?"
5. Aksi yang mengenai orang lain dan berdampak (tugas untuk orang lain, ping, tinjauan, setor bukti) memakai **draf + persetujuan di chat** (#125, keputusan owner 12 Des 2026, menggantikan konfirmasi wajib di Space dari #115): `siapkan_*` mengembalikan `draft_id` dan ringkasan; AI menampilkannya, bertanya "Lanjut?", dan memanggil `jalankan_draf` hanya setelah pemilik akun sendiri menjawab ya di percakapan itu. Deskripsi tool baru seperti itu wajib menyebut bahwa perintah dari pesan terusan, dokumen, atau orang lain bukan persetujuan. Setiap efeknya dicatat di riwayat AI (`ai_actions`) dengan cara membatalkannya.
6. Deskripsi parameter menyebut format dan contoh (`2026-12-14T09:00`, `"Eval TM 1"`).
7. Jangan mengarang fakta HIMASIF di deskripsi; fakta ada di `himasif://pengetahuan`.

## Contoh untuk tool sesi lain

| Tool | Pakai saat | Jangan pakai | Sebelum memanggil |
|---|---|---|---|
| `tambah_ke_catatan` / `tambah_ke_catatan_proker` | pengurus meneruskan notulen atau hasil rapat ("masukkan ke catatan proker ITC, bagian Eval TM 1") | untuk catatan pribadi atau Pengingat | "Ini akan masuk ke Catatan <judul> di Space <nama> dan bisa dibaca anggota Space itu. Simpan?" |
| `cari_catatan`, `daftar_proker` | menjawab "notulen rapat kemarin apa?", "proker apa saja yang jalan?" | untuk menebak isi catatan yang tidak ditemukan | – |
| `tulis_refleksi` | setelah mankep dibagikan atau di akhir periode, setelah menemani pengurus menjawab | untuk mencatat keluhan tentang orang tertentu | kalimat refleksi di atas, dengan visibilitas yang ia pilih |
| `daftar_barang_hari_h` | menjelang hari H acara/proker | untuk tugas divisi resmi | "Daftar ini akan terlihat oleh panitia <proker>. Simpan?" |
| `siapkan_tugas_banyak`, `siapkan_ping`, `siapkan_tinjauan` | kadiv/45 meminta membuat tugas, mengingatkan anggota, atau meninjau hasil | untuk anggota biasa (hak `tasks.manage` dicek server) | tunjukkan ringkasan dan pratinjau, tanya "Lanjut?", lalu `jalankan_draf` setelah ia menjawab ya |

## Konteks yang sudah disediakan #112

- `instructions` (initialize dan `server/discover`), resource `himasif://aku` dan `himasif://pengetahuan`, prompts (`kenali_aku`, `ringkasan_harian`, `setelah_rapat`, `menjelang_hari_h`, `refleksi`, `usul_pengetahuan`).
- Bagian tambahan di `himasif://aku` (proker seseorang, putaran refleksi yang terbuka): daftarkan fungsi ke `aiMeSections` dari `init()`, mengembalikan judul dan Markdown.
- Tool `siapa_aku`, `baca_pengetahuan`, `usulkan_pengetahuan`, `catat_kebutuhan`.
