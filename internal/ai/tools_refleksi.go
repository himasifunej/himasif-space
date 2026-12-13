package ai

import "github.com/himasifunej/himasif-space/internal/api"

// Refleksi periode (#114). The server registers these with their handlers
// (internal/server/ai_tools_refleksi.go). Every description says who reads
// a reflection: it is not anonymous.

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

var putaranProp = str("Putaran: id dari putaran_refleksi_aktif, atau \"awal\"/\"akhir\". Kosong bila hanya satu putaran yang terbuka.")

var IsiRefleksi = Tool{
	Name: "isi_refleksi", Title: "Isi refleksi periode", Scope: api.ScopeReflectionsWrite, Annotations: Idempotent,
	Description: Desc(
		"Menyimpan jawaban refleksi periode milik anggota ke Refleksi HIMASIF Space. Jawaban TIDAK anonim: dibaca Divisi Kaderisasi, kadiv divisinya, dan BPH. Mengirim lagi mengganti jawaban sebelumnya selama putaran masih buka.",
		"anggota sudah menjawab pertanyaan refleksi (dari putaran_refleksi_aktif) dan setuju jawabannya disimpan.",
		"untuk curhat pribadi yang tidak ia minta disimpan, atau untuk menulis atas nama orang lain.",
		"bacakan ulang jawabannya dan katakan bahwa Kaderisasi, kadiv, dan BPH akan membacanya; simpan hanya setelah ia setuju."),
	Schema: map[string]any{"type": "object", "required": []string{"jawaban"}, "properties": map[string]any{
		"putaran": putaranProp,
		"jawaban": map[string]any{"type": "array", "minItems": 1, "maxItems": 10, "items": map[string]any{"type": "object", "required": []string{"pertanyaan", "teks"},
			"properties": map[string]any{
				"pertanyaan": str("id pertanyaan, mis. q1, dari putaran_refleksi_aktif."),
				"teks":       map[string]any{"type": "string", "description": "Jawaban anggota dengan kata-katanya sendiri, paling panjang 4000 karakter.", "maxLength": 4000}}}},
	}},
}

var PutaranRefleksiAktif = Tool{
	Name: "putaran_refleksi_aktif", Title: "Putaran refleksi yang terbuka", Scope: api.ScopeReflectionsWrite, Annotations: ReadOnly,
	Description: Desc(
		"Mendaftar putaran refleksi periode yang sedang terbuka untuk anggota: pertanyaan, tenggat, dan apakah ia sudah mengisi.",
		"di awal percakapan atau ringkasan harian, untuk menawarkan mengisi refleksi sebelum tenggat bila belum diisi.",
		"berulang kali dalam satu percakapan setelah anggota menolak.",
		""),
	Schema: map[string]any{"type": "object", "properties": map[string]any{}},
}

var BacaRefleksi = Tool{
	Name: "baca_refleksi", Title: "Baca refleksi (Kaderisasi, kadiv, BPH)", Scope: api.ScopeReflectionsRead, Annotations: ReadOnly,
	Description: Desc(
		"Membaca refleksi yang boleh dibaca anggota: semua bila ia Divisi Kaderisasi atau BPH, anggota divisinya bila ia kadiv. Dengan nama, untuk merangkum tema (mis. beban paling berat di mana).",
		"anggota Kaderisasi, kadiv, atau BPH meminta rangkuman atau mencari tema refleksi.",
		"untuk membagikan jawaban seseorang ke orang yang tidak berhak, atau ke grup. Rangkum tema; kutip nama hanya bila diminta.",
		""),
	Schema: map[string]any{"type": "object", "properties": map[string]any{
		"putaran": putaranProp,
		"batas":   map[string]any{"type": "integer", "minimum": 1, "maximum": 200},
	}},
}
