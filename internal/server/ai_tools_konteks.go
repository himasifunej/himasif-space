package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/himasifunej/himasif-space/internal/ai"
	"github.com/himasifunej/himasif-space/internal/api"
)

// The tools of #112: who the member is and the knowledge page, for
// clients that read no MCP resources; proposing a change to the knowledge
// page; and recording a need Space cannot meet yet.

func init() {
	registerMCPTool(ai.Tool{Name: "siapa_aku", Title: "Siapa aku di Space", Annotations: ai.ReadOnly,
		Description: ai.Desc(
			"Menjelaskan pengurus yang kamu bantu: nama, peran dan divisi per periode, rapat yang baru selesai dan 7 hari ke depan (ada notulen atau belum), tugas dengan tenggat terdekat, dan Pengingat aktif. Isinya sama dengan resource himasif://aku.",
			"di awal percakapan, sebelum ringkasan harian, atau saat kamu perlu tahu peran dan jadwalnya untuk bersikap proaktif.",
			"untuk mencari data pengurus lain; alat ini hanya tentang dia sendiri.", ""),
		Schema: map[string]any{"type": "object", "properties": map[string]any{}}},
		func(s *Server, r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
			me, err := s.aiAboutMe(r, p, c)
			if err != nil {
				return nil, err
			}
			b, _ := json.Marshal(me)
			var data map[string]any
			json.Unmarshal(b, &data)
			return map[string]any{"content": []map[string]any{{"type": "text", "text": me.markdown()}}, "structuredContent": data, "isError": false}, nil
		})

	registerMCPTool(ai.Tool{Name: "baca_pengetahuan", Title: "Baca Pengetahuan HIMASIF", Scope: api.ScopeKnowledgeRead, Annotations: ai.ReadOnly,
		Description: ai.Desc(
			"Membaca Pengetahuan HIMASIF: apa itu HIMASIF dan Space, divisi, peran, Medhum, aturan kerja, istilah, dan cara AI bekerja di Space. Isinya sama dengan resource himasif://pengetahuan. Bisa dibatasi ke satu bagian.",
			"sebelum menjawab pertanyaan tentang HIMASIF, divisi, peran atau aturan Space; dan sebelum mengusulkan perubahan.",
			"untuk data pribadi atau jadwal pengurus (pakai siapa_aku). Jangan mengarang fakta yang tidak ada di sini.", ""),
		Schema: map[string]any{"type": "object", "properties": map[string]any{
			"bagian": mcpString("Judul bagian (## …), mis. \"Medhum\". Kosong: seluruh halaman.")}}},
		func(s *Server, r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
			var in struct {
				Bagian string `json:"bagian"`
			}
			if err := mcpArgs(raw, &in); err != nil {
				return nil, err
			}
			k, err := s.aiKnowledge(r)
			if err != nil {
				return nil, err
			}
			sections := knowledgeSections(k.Body)
			if b := strings.TrimSpace(in.Bagian); b != "" {
				text, ok := knowledgeSection(k.Body, b)
				if !ok {
					return nil, badRequest("Bagian \"" + b + "\" tidak ada. Bagian yang ada: " + strings.Join(sections, ", ") + ".")
				}
				return mcpResult("## "+b+"\n\n"+text, map[string]any{"versi": k.Version, "bagian": b, "isi": text}), nil
			}
			return map[string]any{"content": []map[string]any{{"type": "text", "text": knowledgeForAI(k)}},
				"structuredContent": map[string]any{"versi": k.Version, "bagian": sections}, "isError": false}, nil
		})

	registerMCPTool(ai.Tool{Name: "usulkan_pengetahuan", Title: "Usulkan perubahan Pengetahuan", Scope: api.ScopeKnowledgePropose, Annotations: ai.Write,
		Description: ai.Desc(
			"Mengusulkan isi baru untuk satu bagian Pengetahuan HIMASIF (mengganti bagian yang ada, atau menambah bagian baru). Tidak mengubah halaman: usulan menunggu BPH, kadiv, atau pendamping kadiv menerima atau menolaknya di Space.",
			"pengurus menyebut fakta HIMASIF atau aturan Space yang keliru, usang, atau belum tercatat, dan ingin halaman diperbaiki.",
			"untuk catatan pribadi, notulen rapat, atau hal yang belum pasti; jangan menebak atau mengarang fakta.",
			"baca bagian itu dulu (baca_pengetahuan), tunjukkan isi barunya, lalu katakan \"Usulan ini akan dibaca BPH dan para kadiv atas namamu, dan baru berlaku kalau mereka setuju. Kirim?\" Isi disetujui=true hanya setelah ia setuju."),
		Schema: map[string]any{"type": "object", "required": []string{"bagian", "isi", "disetujui"}, "properties": map[string]any{
			"bagian":    map[string]any{"type": "string", "description": "Judul bagian (## …) yang diganti, atau judul bagian baru.", "maxLength": 120},
			"isi":       map[string]any{"type": "string", "description": "Teks LENGKAP bagian itu setelah diubah (Markdown, tanpa judul ##; pakai ### untuk subjudul).", "maxLength": 8000},
			"alasan":    map[string]any{"type": "string", "description": "Kenapa diubah dan sumbernya, mis. \"Ketua Umum 2026/2027 diumumkan di grup pengurus\".", "maxLength": 1000},
			"disetujui": map[string]any{"type": "boolean", "description": "true hanya bila pengurus sudah setuju usulan dikirim atas namanya."}}}},
		func(s *Server, r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
			var in aiProposeIn
			if err := mcpArgs(raw, &in); err != nil {
				return nil, err
			}
			out, err := s.aiPropose(r, p, c, in)
			if err != nil {
				return nil, err
			}
			msg := "Usulan untuk bagian \"" + out.Bagian + "\" terkirim dan menunggu keputusan BPH, kadiv, atau pendamping kadiv di Space."
			if !out.Mengganti {
				msg += " Bagian ini baru; bila diterima, ditambahkan di akhir halaman."
			}
			return mcpResult(msg, map[string]any{"usulan": out}), nil
		})

	registerMCPTool(ai.Tool{Name: "catat_kebutuhan", Title: "Catat kebutuhan", Annotations: ai.Write,
		Description: ai.Desc(
			"Mencatat sesuatu yang diminta pengurus tetapi belum bisa dilakukan Space, sebagai ringkasan singkat. Owner dan admin membacanya dalam ringkasan mingguan, dikelompokkan per pola, tanpa nama.",
			"pengurus meminta hal yang tidak ada alatnya (mis. \"kirim pengumuman ke grup\", \"unggah foto bukti\"), setelah kamu menjelaskan bahwa Space belum bisa.",
			"untuk menyimpan isi chat, data pribadi, atau keluhan tentang orang; dan untuk hal yang sebenarnya bisa dikerjakan alat lain.",
			"tanyakan \"Boleh aku catat kebutuhan ini untuk pengembang Space? Yang dicatat hanya ringkasannya, tanpa namamu.\" Isi disetujui=true hanya setelah ia setuju."),
		Schema: map[string]any{"type": "object", "required": []string{"ringkasan", "disetujui"}, "properties": map[string]any{
			"ringkasan": map[string]any{"type": "string", "description": "Apa yang ia butuhkan, dengan kata-katamu sendiri, 1–2 kalimat. Bukan kutipan chat.", "maxLength": 500},
			"pola":      map[string]any{"type": "string", "description": "2–6 kata kunci untuk mengelompokkan, mis. \"unggah foto bukti\", \"kirim pengumuman grup\".", "maxLength": 80},
			"disetujui": map[string]any{"type": "boolean", "description": "true hanya bila pengurus sudah setuju kebutuhan ini dicatat."}}}},
		func(s *Server, r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
			var in aiNeedIn
			if err := mcpArgs(raw, &in); err != nil {
				return nil, err
			}
			pattern, err := s.aiNeed(r, p, c, in)
			if err != nil {
				return nil, err
			}
			return mcpResult("Kebutuhan dicatat (pola \""+pattern+"\"). Terima kasih; owner membacanya di ringkasan mingguan.", map[string]any{"dicatat": true, "pola": pattern}), nil
		})
}
