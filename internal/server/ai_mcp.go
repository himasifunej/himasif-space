package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/himasifunej/himasif-space/internal/ai"
	"github.com/himasifunej/himasif-space/internal/api"
)

// Space's MCP server (ADR 0004): POST /mcp, Streamable HTTP without
// sessions. Each POST carries one JSON-RPC message (or, from 2025-03-26
// clients, a batch) and is answered with application/json; there is no
// SSE stream, so GET and DELETE are 405. It needs a Bearer token of an AI
// connection on every request, initialize included.
//
// Protocol versions: the initialize handshake of 2025-03-26 to 2025-11-25,
// and the per-request headers of 2026-07-28 (MCP-Protocol-Version,
// Mcp-Method and Mcp-Name are checked against the body when sent).

var mcpVersions = []string{"2025-03-26", "2025-06-18", "2025-11-25", "2026-07-28"}

const mcpLatest = "2026-07-28"

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type mcpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

const mcpInstructions = `Himasif Space adalah aplikasi kerja HIMASIF. Server ini bekerja atas nama satu anggota, dengan izin yang ia berikan.

Pakai Pengingat pribadi untuk semua yang anggota minta diingat:
- tugas kuliah atau tugas besar dengan tenggat: buat_pengingat dengan waktu tenggatnya dan daftar "Tugas besar";
- acara yang punya waktu tetapi bukan tugas (presentasi, ketemuan, UAS): buat_pengingat dengan waktunya, tanpa daftar atau daftar yang ia sebut;
- hal tanpa jadwal yang tetap ada sampai selesai ("edit video wisuda"): buat_pengingat tanpa waktu.
Catatan referensi (tautan barang, nomor, ide) bukan pengingat: jangan simpan di Space.

waktu: 2026-12-14 (tanggal saja), 2026-12-14T09:00 (tanggal dan jam; zona bawaan Asia/Jakarta/WIB), atau kosong (tanpa waktu). Tanggal relatif ("besok", "Senin depan") hitung sendiri dari tanggal hari ini di WIB.
Jadwal dari gambar: baca sendiri, lalu kirim semuanya sekaligus dengan buat_pengingat_banyak (paling banyak 20).
Selalu isi kunci yang unik per pengingat (mis. hash isi pesan + urutan) supaya kiriman ulang tidak membuat duplikat.
Untuk ringkasan harian, panggil daftar_pengingat dengan rentang akan_datang (yang belum lewat dan yang tanpa waktu) dan terlambat (tenggat lewat, belum selesai), dan daftar_tugasku untuk tugas divisi.
Space memberi notifikasi di aplikasi Space pada waktunya (tanggal saja: pukul 06.00), tetapi tidak mengirim pesan WhatsApp pribadi: pesan pengingat H-1 atau hari-H tetap dari kamu.
Tugas divisi hanya dibaca di sini; tugas selesai setelah hasilnya di-ACC di Space. Tidak ada alat hapus.`

type mcpTool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations"`
}

func mcpString(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

var mcpReminderProps = map[string]any{
	"judul":   map[string]any{"type": "string", "description": "Judul pengingat, 1–200 karakter.", "minLength": 1, "maxLength": 200},
	"waktu":   mcpString("Kapan: 2026-12-14 (tanggal saja), 2026-12-14T09:00 (tanggal dan jam di zona), 2026-12-14T09:00:00+07:00, atau kosong untuk pengingat tanpa waktu."),
	"catatan": map[string]any{"type": "string", "description": "Catatan tambahan, paling panjang 4000 karakter.", "maxLength": 4000},
	"daftar":  map[string]any{"type": "string", "description": "Daftar tempat pengingat disimpan, mis. \"Tugas besar\". Kosong bila tidak ada.", "maxLength": 40},
	"zona":    mcpString("Zona waktu IANA; bawaan Asia/Jakarta."),
	"kunci":   map[string]any{"type": "string", "description": "Kunci idempotensi unik per pengingat; kiriman ulang dengan kunci sama tidak membuat duplikat.", "maxLength": 200},
}

func mcpTools(c *aiCaller) []mcpTool {
	ro := map[string]any{"readOnlyHint": true, "openWorldHint": false}
	rw := map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": false}
	idem := map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}
	all := []mcpTool{
		{Name: "buat_pengingat", Title: "Buat pengingat", Annotations: rw,
			Description: "Membuat satu Pengingat pribadi di Space milik anggota. Untuk tugas dengan tenggat, acara berwaktu, atau hal tanpa waktu yang tetap ada sampai selesai.",
			InputSchema: map[string]any{"type": "object", "properties": mcpReminderProps, "required": []string{"judul"}}},
		{Name: "buat_pengingat_banyak", Title: "Buat banyak pengingat", Annotations: rw,
			Description: "Membuat sampai 20 Pengingat pribadi sekaligus, mis. dari jadwal yang dibaca dari gambar. Tiap pengingat diproses sendiri; yang gagal tidak menghentikan yang lain.",
			InputSchema: map[string]any{"type": "object", "required": []string{"pengingat"}, "properties": map[string]any{
				"pengingat": map[string]any{"type": "array", "minItems": 1, "maxItems": aiMaxBatch,
					"items": map[string]any{"type": "object", "properties": mcpReminderProps, "required": []string{"judul"}}}}}},
		{Name: "daftar_pengingat", Title: "Daftar pengingat", Annotations: ro,
			Description: "Mendaftar Pengingat pribadi anggota. rentang akan_datang (bawaan) cocok untuk ringkasan harian: yang belum selesai dan belum lewat waktunya, plus yang tanpa waktu.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{
				"rentang": map[string]any{"type": "string", "enum": []string{"akan_datang", "hari_ini", "terlambat", "tanpa_waktu", "selesai", "semua"}},
				"sampai":  mcpString("Batas hari terakhir, 2026-12-21 (untuk akan_datang dan semua)."),
				"daftar":  mcpString("Hanya pengingat di daftar ini, mis. \"Tugas besar\"."),
				"batas":   map[string]any{"type": "integer", "minimum": 1, "maximum": 100}}}},
		{Name: "tandai_selesai", Title: "Tandai selesai", Annotations: idem,
			Description: "Menandai Pengingat pribadi selesai (atau belum selesai lagi dengan selesai=false). id dari daftar_pengingat, mis. P-0193….",
			InputSchema: map[string]any{"type": "object", "required": []string{"id"}, "properties": map[string]any{
				"id": mcpString("ID pengingat, P-…"), "selesai": map[string]any{"type": "boolean", "default": true}}}},
		{Name: "ubah_tenggat", Title: "Ubah waktu pengingat", Annotations: idem,
			Description: "Mengganti waktu Pengingat pribadi, atau mengosongkannya. Tenggat tugas divisi hanya diubah kadiv atau Wakil kadiv (45) di Space.",
			InputSchema: map[string]any{"type": "object", "required": []string{"id"}, "properties": map[string]any{
				"id": mcpString("ID pengingat, P-…"), "waktu": mcpReminderProps["waktu"], "zona": mcpReminderProps["zona"]}}},
		{Name: "daftar_tugasku", Title: "Tugasku di Space", Annotations: ro,
			Description: "Mendaftar tugas divisi yang dipegang anggota (PJ utama atau peserta) di periode yang berjalan. Hanya baca.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{
				"status":  map[string]any{"type": "string", "enum": []string{"aktif", "perlu_tinjauan", "selesai", "semua"}},
				"sebelum": mcpString("Hanya tugas bertenggat sebelum tanggal ini, 2026-12-21."),
				"batas":   map[string]any{"type": "integer", "minimum": 1, "maximum": 100}}}},
	}
	all = append(all, mcpRegistered()...)
	out := []mcpTool{}
	for _, t := range all {
		if c == nil || c.has(mcpToolScope(t.Name)) {
			out = append(out, t)
		}
	}
	return out
}

// mcpToolScope is the scope a tool needs.
func mcpToolScope(name string) string {
	if t, ok := ai.Lookup(name); ok {
		return t.Scope
	}
	switch name {
	case "daftar_pengingat":
		return api.ScopeRemindersRead
	case "daftar_tugasku":
		return api.ScopeTasksRead
	}
	return api.ScopeRemindersWrite
}

// mcpOriginOK validates the Origin of a request to /mcp. AI servers send
// none; a web-based client (an inspector, an AI's own web app) sends its
// https origin. Every request needs the member's Bearer token, which a
// browser never adds by itself, so a page of another site cannot act for
// the member and a foreign https origin is accepted (and logged). Refused:
// "null" (sandboxed pages, files) and plain http other than localhost,
// what DNS rebinding comes from.
func (s *Server) mcpOriginOK(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if pub, err := url.Parse(s.cfg.PublicURL); err == nil && strings.EqualFold(u.Scheme, pub.Scheme) && strings.EqualFold(u.Host, pub.Host) {
		return true
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return true
	case "http":
		h := strings.ToLower(u.Hostname())
		return h == "localhost" || h == "127.0.0.1" || h == "::1"
	}
	return false
}

func (s *Server) mcpNotAllowed(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Allow", "POST")
	writeError(w, http.StatusMethodNotAllowed, api.CodeBadRequest, "MCP Space hanya menerima POST (Streamable HTTP tanpa stream GET).")
}

func mcpFail(w http.ResponseWriter, status, code int, message string, data any) {
	writeJSON(w, status, mcpResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &mcpError{Code: code, Message: message, Data: data}})
}

// mcp answers POST /mcp.
func (s *Server) mcp(w http.ResponseWriter, r *http.Request, p *principal, c *aiCaller) error {
	if !s.mcpOriginOK(r) {
		return s.aiReject(http.StatusForbidden, "origin_not_allowed", "Origin permintaan ini tidak diterima (hanya https). Panggil /mcp dari server AI-mu, bukan dari halaman file atau http.", map[string]any{"origin": r.Header.Get("Origin")})
	}
	if v := r.Header.Get("MCP-Protocol-Version"); v != "" && !slices.Contains(mcpVersions, v) {
		mcpFail(w, http.StatusBadRequest, -32602, "Unsupported protocol version", map[string]any{"supported": mcpVersions, "requested": v})
		return nil
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return badRequest("Isi permintaan tidak dapat dibaca.")
	}
	body = bytes.TrimSpace(body)
	batch := len(body) > 0 && body[0] == '['
	var msgs []mcpRequest
	if batch {
		err = json.Unmarshal(body, &msgs)
	} else {
		var m mcpRequest
		err = json.Unmarshal(body, &m)
		msgs = []mcpRequest{m}
	}
	if err != nil || len(msgs) == 0 {
		mcpFail(w, http.StatusBadRequest, -32700, "Parse error", nil)
		return nil
	}
	if !batch {
		m := msgs[0]
		if h := r.Header.Get("Mcp-Method"); h != "" && h != m.Method {
			mcpFail(w, http.StatusBadRequest, -32020, "Header mismatch: Mcp-Method", nil)
			return nil
		}
		if h := r.Header.Get("Mcp-Name"); h != "" && m.Method == "tools/call" {
			var call struct {
				Name string `json:"name"`
			}
			json.Unmarshal(m.Params, &call)
			if h != call.Name {
				mcpFail(w, http.StatusBadRequest, -32020, "Header mismatch: Mcp-Name", nil)
				return nil
			}
		}
	}
	var out []mcpResponse
	for _, m := range msgs {
		if res, ok := s.mcpOne(r, p, c, m); ok {
			out = append(out, res)
		}
	}
	if len(out) == 0 {
		// Only notifications or responses: accepted, nothing to answer.
		w.WriteHeader(http.StatusAccepted)
		return nil
	}
	if batch {
		writeJSON(w, http.StatusOK, out)
	} else {
		writeJSON(w, http.StatusOK, out[0])
	}
	return nil
}

// mcpOne answers one message; ok is false for a notification.
func (s *Server) mcpOne(r *http.Request, p *principal, c *aiCaller, m mcpRequest) (mcpResponse, bool) {
	if len(m.ID) == 0 || string(m.ID) == "null" {
		return mcpResponse{}, false
	}
	res := mcpResponse{JSONRPC: "2.0", ID: m.ID}
	if m.JSONRPC != "2.0" || m.Method == "" {
		res.Error = &mcpError{Code: -32600, Message: "Invalid Request"}
		return res, true
	}
	switch m.Method {
	case "initialize":
		var in struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(m.Params, &in)
		version := mcpLatest
		if slices.Contains(mcpVersions, in.ProtocolVersion) {
			version = in.ProtocolVersion
		}
		res.Result = map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "himasif-space", "title": "Himasif Space", "version": Version},
			"instructions":    mcpInstructions,
		}
	case "ping":
		res.Result = map[string]any{}
	case "tools/list":
		res.Result = map[string]any{"tools": mcpTools(c)}
	case "tools/call":
		var call struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(m.Params, &call); err != nil || call.Name == "" {
			res.Error = &mcpError{Code: -32602, Message: "Invalid params: name"}
			return res, true
		}
		if !slices.ContainsFunc(mcpTools(nil), func(t mcpTool) bool { return t.Name == call.Name }) {
			res.Error = &mcpError{Code: -32602, Message: "Unknown tool: " + call.Name}
			return res, true
		}
		if need := mcpToolScope(call.Name); !c.has(need) {
			s.noteAIRefusal(r.Context(), c, c.need(need))
			res.Result = map[string]any{"isError": true, "content": []map[string]any{{"type": "text",
				"text": "Token ini tidak diberi izin " + need + " (scope_missing). Minta pemiliknya membuat token baru di Space (Pengaturan → Integrasi) dengan izin itu dicentang."}}}
			return res, true
		}
		result, err := s.mcpCall(r, p, c, call.Name, call.Arguments)
		if err != nil {
			var ae *apiError
			if !errors.As(err, &ae) {
				s.log.Error("mcp tool", "request_id", requestID(r.Context()), "tool", call.Name, "err", err)
				res.Error = &mcpError{Code: -32603, Message: "Internal error"}
				return res, true
			}
			s.noteAIRefusal(r.Context(), c, ae)
			res.Result = map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": ae.message}}}
			return res, true
		}
		res.Result = result
	default:
		res.Error = &mcpError{Code: -32601, Message: "Method not found: " + m.Method}
	}
	return res, true
}

// mcpArgs reads a tool's arguments, ignoring fields it does not know: an
// AI may add some.
func mcpArgs(raw json.RawMessage, v any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return badRequest("Argumen alat tidak valid: " + err.Error())
	}
	return nil
}

// mcpResult is a tool's answer: a short sentence and the data, as text for
// every client and as structuredContent for those that read it.
func mcpResult(summary string, data map[string]any) map[string]any {
	b, _ := json.MarshalIndent(data, "", "  ")
	return map[string]any{
		"content":           []map[string]any{{"type": "text", "text": summary + "\n" + string(b)}},
		"structuredContent": data,
		"isError":           false,
	}
}

func reminderLine(o aiReminderOut) string {
	s := "\"" + o.Judul + "\" (" + o.WaktuTeks
	if o.Daftar != "" {
		s += ", daftar " + o.Daftar
	}
	return s + ")"
}

func (s *Server) mcpCall(r *http.Request, p *principal, c *aiCaller, name string, raw json.RawMessage) (map[string]any, error) {
	switch name {
	case "buat_pengingat":
		var in aiReminderIn
		if err := mcpArgs(raw, &in); err != nil {
			return nil, err
		}
		o, err := s.aiCreateReminder(r, p, c, in)
		if err != nil {
			return nil, err
		}
		msg := "Pengingat dibuat di Space: " + reminderLine(o) + "."
		if o.Duplikat {
			msg = "Pengingat ini sudah ada di Space, tidak dibuat dua kali: " + reminderLine(o) + "."
		}
		return mcpResult(msg, map[string]any{"pengingat": o}), nil
	case "buat_pengingat_banyak":
		var in struct {
			Pengingat []aiReminderIn `json:"pengingat"`
		}
		if err := mcpArgs(raw, &in); err != nil {
			return nil, err
		}
		items, err := s.aiCreateReminders(r, p, c, in.Pengingat)
		if err != nil {
			return nil, err
		}
		made, dup, failed := 0, 0, 0
		for _, it := range items {
			switch {
			case !it.OK:
				failed++
			case it.Pengingat.Duplikat:
				dup++
			default:
				made++
			}
		}
		msg := fmt.Sprintf("%d pengingat dibuat, %d sudah ada, %d gagal.", made, dup, failed)
		return mcpResult(msg, map[string]any{"hasil": items}), nil
	case "daftar_pengingat":
		var f aiReminderFilter
		if err := mcpArgs(raw, &f); err != nil {
			return nil, err
		}
		list, err := s.aiListReminders(r, p, c, f)
		if err != nil {
			return nil, err
		}
		lines := []string{}
		for _, o := range list {
			lines = append(lines, "- "+reminderLine(o))
		}
		msg := fmt.Sprintf("%d pengingat.", len(list))
		if len(lines) > 0 {
			msg += "\n" + strings.Join(lines, "\n")
		}
		return mcpResult(msg, map[string]any{"pengingat": list}), nil
	case "tandai_selesai":
		var in struct {
			ID      string `json:"id"`
			Selesai *bool  `json:"selesai"`
		}
		if err := mcpArgs(raw, &in); err != nil {
			return nil, err
		}
		if strings.HasPrefix(strings.TrimSpace(in.ID), "T-") {
			return nil, badRequest("Tugas divisi selesai setelah hasilnya dikirim dan di-ACC di Space; alat ini hanya untuk Pengingat (P-…).")
		}
		done := in.Selesai == nil || *in.Selesai
		o, err := s.aiCompleteReminder(r, p, c, in.ID, done)
		if err != nil {
			return nil, err
		}
		msg := "Ditandai selesai: " + reminderLine(o) + "."
		if !done {
			msg = "Dibuka lagi: " + reminderLine(o) + "."
		}
		return mcpResult(msg, map[string]any{"pengingat": o}), nil
	case "ubah_tenggat":
		var in struct {
			ID    string `json:"id"`
			Waktu string `json:"waktu"`
			Zona  string `json:"zona"`
		}
		if err := mcpArgs(raw, &in); err != nil {
			return nil, err
		}
		if strings.HasPrefix(strings.TrimSpace(in.ID), "T-") {
			return nil, badRequest("Tenggat tugas divisi hanya diubah kadiv atau Wakil kadiv (45) di Space.")
		}
		o, err := s.aiRescheduleReminder(r, p, c, in.ID, in.Waktu, in.Zona)
		if err != nil {
			return nil, err
		}
		return mcpResult("Waktu diubah: "+reminderLine(o)+".", map[string]any{"pengingat": o}), nil
	case "daftar_tugasku":
		var f aiTaskFilter
		if err := mcpArgs(raw, &f); err != nil {
			return nil, err
		}
		list, err := s.aiListTasks(r, p, c, f)
		if err != nil {
			return nil, err
		}
		lines := []string{}
		for _, t := range list {
			lines = append(lines, "- "+t.Nomor+" "+t.Judul+" ("+t.Status+", tenggat "+t.TenggatTeks+")")
		}
		msg := fmt.Sprintf("%d tugas.", len(list))
		if len(lines) > 0 {
			msg += "\n" + strings.Join(lines, "\n")
		}
		return mcpResult(msg, map[string]any{"tugas": list}), nil
	}
	if h, ok := mcpHandlers[name]; ok {
		return h(s, r, p, c, raw)
	}
	return nil, badRequest("Alat tidak dikenal.")
}
