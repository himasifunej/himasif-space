package ai

import "github.com/himasifunej/himasif-space/internal/api"

// List hari-H (#114): a division's checklist for a proker or event. Only
// the division's members see it. Registered with handlers in
// internal/server/ai_tools_harih.go.

var listProp = str("List: id dari lihat_list atau buat_list_hari_h, atau judulnya.")

var itemSchema = map[string]any{"type": "object", "required": []string{"teks"}, "properties": map[string]any{
	"bagian": map[string]any{"type": "string", "enum": []string{api.HariHPersiapan, api.HariHPulang}, "description": "persiapan (bawaan) atau pulang (beres-beres pulang)."},
	"teks":   map[string]any{"type": "string", "description": "Nama barang atau tugas, mis. \"kabel roll\".", "maxLength": 200},
	"jumlah": map[string]any{"type": "integer", "minimum": 1, "maximum": 10000},
	"milik":  map[string]any{"type": "string", "description": "Milik siapa barangnya, mis. \"Bagas\" atau \"sekret\".", "maxLength": 80},
	"pic":    map[string]any{"type": "string", "description": "PIC atau pembawa, nama anggota.", "maxLength": 80},
}}

var BuatListHariH = Tool{
	Name: "buat_list_hari_h", Title: "Buat list hari-H", Scope: api.ScopeHariHWrite, Annotations: Write,
	Description: Desc(
		"Membuat list hari-H divisi untuk satu proker atau acara, dengan bagian Persiapan dan Beres-beres pulang. Bisa menyalin item dari list acara sebelumnya. Seluruh anggota divisi melihat dan bisa mencentangnya.",
		"anggota menyiapkan acara divisi dan ingin daftar barang atau tugas hari-H.",
		"untuk daftar pribadi (pakai pengingat), atau untuk divisi yang bukan divisinya.",
		""),
	Schema: map[string]any{"type": "object", "required": []string{"judul"}, "properties": map[string]any{
		"judul":      map[string]any{"type": "string", "maxLength": 120},
		"proker":     map[string]any{"type": "string", "description": "Nama proker atau acara, mis. \"ITC\".", "maxLength": 80},
		"tanggal":    str("Tanggal acara, 2026-12-20."),
		"divisi":     str("Slug atau nama divisi; wajib bila anggota di lebih dari satu divisi."),
		"salin_dari": str("id atau judul list sebelumnya yang itemnya disalin (belum dicentang)."),
		"item":       map[string]any{"type": "array", "maxItems": 100, "items": itemSchema},
	}},
}

var TambahItemList = Tool{
	Name: "tambah_item_list", Title: "Tambah item list hari-H", Scope: api.ScopeHariHWrite, Annotations: Write,
	Description: Desc(
		"Menambah satu atau banyak item ke list hari-H divisi (paling banyak 100 sekaligus), mis. dari foto daftar barang atau catatan rapat.",
		"anggota memberi daftar barang atau tugas untuk acara divisi.",
		"untuk mencentang item (pakai centang_item).",
		""),
	Schema: map[string]any{"type": "object", "required": []string{"list", "item"}, "properties": map[string]any{
		"list": listProp,
		"item": map[string]any{"type": "array", "minItems": 1, "maxItems": 100, "items": itemSchema},
	}},
}

var CentangItem = Tool{
	Name: "centang_item", Title: "Centang item list hari-H", Scope: api.ScopeHariHWrite, Annotations: Idempotent,
	Description: Desc(
		"Mencentang (atau membatalkan centang) item list hari-H atas nama anggota. Tercatat siapa dan kapan; anggota divisi lain melihatnya langsung.",
		"anggota bilang barang sudah dibawa, sudah siap, atau sudah dibereskan.",
		"bila item yang dimaksud tidak jelas: tanya dulu, jangan menebak.",
		""),
	Schema: map[string]any{"type": "object", "properties": map[string]any{
		"item":    str("id item dari lihat_list."),
		"list":    listProp,
		"teks":    str("Nama item, bila id tidak ada; harus cocok dengan tepat satu item di list."),
		"centang": map[string]any{"type": "boolean", "default": true, "description": "false untuk membatalkan centang."},
	}},
}

var LihatList = Tool{
	Name: "lihat_list", Title: "Lihat list hari-H", Scope: api.ScopeHariHRead, Annotations: ReadOnly,
	Description: Desc(
		"Tanpa list: mendaftar list hari-H divisi anggota. Dengan list: item yang belum dicentang (semua=true untuk semua item), per bagian, dengan milik siapa dan PIC.",
		"menjelang atau saat hari-H, untuk mengingatkan apa yang belum siap atau belum dibereskan.",
		"",
		""),
	Schema: map[string]any{"type": "object", "properties": map[string]any{
		"list":  listProp,
		"semua": map[string]any{"type": "boolean", "default": false},
	}},
}
