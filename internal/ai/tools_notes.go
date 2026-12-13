package ai

import "github.com/himasifunej/himasif-space/internal/api"

// Tools of Catatan and proker (1.1, #113). internal/server registers each
// with its handler (ai_tools_notes.go). What the AI writes is added as new
// blocks marked "oleh <AI>": it never overwrites what people wrote, its
// changes have a history and an undo, and what it deletes goes to the
// trash. The member's own rights in Space apply, as for every tool.

func noteStr(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func noteObj(required []string, props map[string]any) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{"type": "object", "properties": props, "required": required}
}

var (
	noteRef   = noteStr("Catatan yang dituju: ID (N-…) dari cari_catatan, atau judulnya persis.")
	noteIsi   = map[string]any{"type": "string", "description": "Isi dalam teks biasa atau Markdown sederhana: # judul, - daftar, - [ ] checklist, 1. bernomor, > sorotan. Paling banyak 20.000 karakter.", "maxLength": 20000}
	noteKunci = map[string]any{"type": "string", "description": "Kunci idempotensi unik per permintaan; kiriman ulang dengan kunci sama tidak menulis dua kali.", "maxLength": 200}
	noteJenis = map[string]any{"type": "string", "enum": []string{"pribadi", "proker", "rapat", "list_hari_h", "refleksi"}, "description": "Jenis catatan."}
	noteVis   = map[string]any{"type": "string", "enum": []string{"pribadi", "divisi", "semua_pengurus"},
		"description": "Siapa yang dapat membaca: pribadi (hanya anggota ini), divisi (anggota Space itu; bawaan), semua_pengurus (semua pengurus periode ini)."}
	prokerRef = noteStr("Nama proker, mis. \"ITC\". Dari daftar_proker.")
)

// Note tools, in the order tools/list shows them.
var (
	ToolCariCatatan = Tool{Name: "cari_catatan", Title: "Cari catatan", Scope: api.ScopeNotesRead, Annotations: ReadOnly,
		Description: Desc("Mencari Catatan di Space yang boleh dibaca anggota (periode berjalan), menurut kata, jenis atau proker. Dengan id, membaca satu catatan lengkap: tiap blok dengan ID-nya dan tanda \"oleh <AI>\" bila ditulis AI.",
			"anggota bertanya isi notulen, keputusan rapat, atau sebelum ubah_blok_catatan (untuk ID blok).",
			"untuk Pengingat atau tugas; pakai daftar_pengingat atau daftar_tugasku.", ""),
		Schema: noteObj(nil, map[string]any{
			"kata":   noteStr("Kata yang dicari di judul dan isi."),
			"jenis":  noteJenis,
			"proker": prokerRef,
			"id":     noteStr("ID catatan (N-…) untuk membaca isinya lengkap."),
			"batas":  map[string]any{"type": "integer", "minimum": 1, "maximum": 50},
		})}

	ToolDaftarProker = Tool{Name: "daftar_proker", Title: "Daftar proker", Scope: api.ScopeNotesRead, Annotations: ReadOnly,
		Description: Desc("Mendaftar proker periode berjalan: nama, divisi penyelenggara, ketua, catatan utama, jumlah rapat/eval.",
			"sebelum menulis ke catatan proker, untuk nama proker yang tepat.", "", ""),
		Schema: noteObj(nil, map[string]any{})}

	ToolBuatCatatan = Tool{Name: "buat_catatan", Title: "Buat catatan", Scope: api.ScopeNotesWrite, Annotations: Write,
		Description: Desc("Membuat satu Catatan baru di Space anggota. Isinya ditandai \"oleh <AI>\".",
			"anggota meminta catatan baru (catatan pribadi, list hari-H, catatan proker yang belum ada).",
			"untuk menambah ke catatan yang sudah ada (pakai tambah_ke_catatan) atau untuk pengingat.",
			"sebutkan siapa yang akan bisa membaca (visibilitas): bawaan divisi, atau pribadi untuk jenis pribadi."),
		Schema: noteObj([]string{"judul"}, map[string]any{
			"judul":       map[string]any{"type": "string", "minLength": 1, "maxLength": 200, "description": "Judul catatan."},
			"isi":         noteIsi,
			"jenis":       noteJenis,
			"visibilitas": noteVis,
			"space":       noteStr("Nama atau kode Space, mis. \"Mediatek\". Kosong: Space divisi anggota."),
			"proker":      prokerRef,
			"kunci":       noteKunci,
		})}

	ToolTambahKeCatatan = Tool{Name: "tambah_ke_catatan", Title: "Tambah ke catatan", Scope: api.ScopeNotesWrite, Annotations: Write,
		Description: Desc("Menambahkan isi sebagai blok baru bertanda \"oleh <AI>\" ke catatan yang ada, tanpa menimpa yang sudah ditulis. Dengan proker dan bagian: bagian = judul rapat/eval proker itu (mis. \"Eval TM 1\") atau judul bagian di catatan utama proker (mis. \"Keputusan penting\"; dibuat bila belum ada).",
			"notulen meneruskan hasil rapat: \"masukkan ke catatan proker ITC, bagian Eval TM 1\".",
			"untuk mengganti tulisan orang; AI hanya menambah.",
			"pastikan nama proker dan bagian sudah benar; bila ditolak karena ambigu, tanyakan pilihannya ke anggota."),
		Schema: noteObj([]string{"isi"}, map[string]any{
			"catatan": noteRef,
			"proker":  prokerRef,
			"bagian":  noteStr("Judul rapat/eval proker, atau judul bagian (heading) di catatan."),
			"isi":     noteIsi,
			"kunci":   noteKunci,
		})}

	ToolUbahBlokCatatan = Tool{Name: "ubah_blok_catatan", Title: "Ubah blok catatan", Scope: api.ScopeNotesWrite, Annotations: Idempotent,
		Description: Desc("Mengganti isi satu blok yang sebelumnya ditulis AI (blok bertanda \"oleh <AI>\"). Blok tulisan orang tidak bisa diubah. Perubahan tercatat di riwayat dan bisa dibatalkan di Space.",
			"anggota minta membetulkan isi yang tadi ditambahkan AI.", "untuk blok tulisan orang; tambahkan blok baru saja.", ""),
		Schema: noteObj([]string{"catatan", "blok", "isi"}, map[string]any{
			"catatan": noteRef,
			"blok":    noteStr("ID blok (b-…) dari cari_catatan dengan id."),
			"isi":     noteIsi,
		})}

	ToolHapusCatatan = Tool{Name: "hapus_catatan", Title: "Hapus catatan (ke sampah)", Scope: api.ScopeNotesWrite,
		Annotations: map[string]any{"readOnlyHint": false, "destructiveHint": true, "idempotentHint": true, "openWorldHint": false},
		Description: Desc("Memindahkan satu catatan ke sampah. Catatan bisa dipulihkan dari sampah di Space; tidak ada yang hilang permanen.",
			"anggota jelas meminta catatan itu dihapus.", "untuk menghapus sebagian isi.",
			"konfirmasi judul catatan ke anggota; catatan divisi juga hilang dari pandangan anggota lain sampai dipulihkan."),
		Schema: noteObj([]string{"catatan"}, map[string]any{"catatan": noteRef})}

	ToolBuatProker = Tool{Name: "buat_proker", Title: "Buat proker", Scope: api.ScopeNotesWrite, Annotations: Write,
		Description: Desc("Membuat proker baru beserta catatan utamanya (bagian: Ringkasan proker, Rapat inti, Rapat divisi, Evaluasi, Keputusan penting, Tindak lanjut). Hanya kadiv divisi penyelenggara.",
			"kadiv meminta proker dibuat.", "bila anggota bukan kadiv; Space akan menolak.",
			"sebutkan bahwa catatan utama bawaannya terbaca semua pengurus, kecuali visibilitas lain dipilih."),
		Schema: noteObj([]string{"nama"}, map[string]any{
			"nama":        map[string]any{"type": "string", "minLength": 1, "maxLength": 120, "description": "Nama proker, mis. \"ITC 2026\"."},
			"ketua":       noteStr("Nama ketua proker (pengurus periode ini). Kosong bila belum ada."),
			"divisi":      noteStr("Nama divisi penyelenggara bila anggota kadiv di lebih dari satu divisi."),
			"visibilitas": noteVis,
		})}
)

// NoteTools are the tools of Catatan, for registration.
var NoteTools = []Tool{ToolCariCatatan, ToolDaftarProker, ToolBuatCatatan, ToolTambahKeCatatan, ToolUbahBlokCatatan, ToolHapusCatatan, ToolBuatProker}
