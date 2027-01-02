package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/ai"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/authz"
	bday "github.com/himasifunej/himasif-space/internal/birthday"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

type aiSettingsDraft struct {
	Domain          string                  `json:"domain"`
	SpaceID         id.ID                   `json:"spaceId"`
	PeriodID        id.ID                   `json:"periodId"`
	DivisionID      id.ID                   `json:"divisionId"`
	DivisionName    string                  `json:"divisionName"`
	SpaceName       string                  `json:"spaceName"`
	Before          map[string]any          `json:"before"`
	After           map[string]any          `json:"after"`
	Notification    *api.NotificationPolicy `json:"notification,omitempty"`
	BirthdayEnabled *bool                   `json:"birthdayEnabled,omitempty"`
	Birthday        *api.BirthdaySettings   `json:"birthday,omitempty"`
	WAConnectionID  id.ID                   `json:"waConnectionId,omitempty"`
	WA              *aiWASettings           `json:"whatsapp,omitempty"`
}

// aiWASettings is the part of a WhatsApp bot connection an AI may read and
// prepare: name, greeting, language and message templates. Never secrets,
// credentials, QR, session or group mapping.
type aiWASettings struct {
	DisplayName string            `json:"displayName"`
	Greeting    string            `json:"greeting"`
	Language    string            `json:"language"`
	Templates   map[string]string `json:"templates"`
}

func init() {
	registerMCPTool(ai.Tool{Name: "baca_pengaturan_notifikasi", Title: "Baca pengaturan notifikasi", Scope: api.ScopeNotificationSettingsRead, Annotations: ai.ReadOnly,
		Description: ai.Desc("Membaca jadwal Pengingat tugas satu Space: hari sebelum tenggat, jam lokal, interval overdue, dan status jadwal khusus per tugas yang terlihat. Hanya baca; tidak mengirim notifikasi atau WhatsApp.",
			"memeriksa jadwal notifikasi divisi sebelum menyiapkan perubahan atau menjelaskan cara kerja pengingat.", "untuk mengubah jadwal, auth, secret, status bot, atau mengirim pesan.", ""),
		Schema: map[string]any{"type": "object", "properties": map[string]any{"board": mcpString("Space (board) tujuan. Kosong: satu-satunya Space divisi.")}}}, mcpBacaPengaturanNotifikasi)

	registerMCPTool(ai.Tool{Name: "siapkan_pengaturan_notifikasi", Title: "Siapkan pengaturan notifikasi", Scope: api.ScopeNotificationSettingsWrite, Annotations: ai.Write,
		Description: ai.Desc("Menyiapkan draf perubahan jadwal Pengingat tugas divisi (hari sebelum tenggat, jam/menit lokal, interval overdue). "+aiDraftHow,
			"pengurus ingin mengubah jadwal Pengingat tugas setelah memeriksa jadwal sekarang.", "untuk menghapus data, auth, role, secret, deploy, atau mengirim WhatsApp.", aiDraftBefore),
		Schema: map[string]any{"type": "object", "required": []string{"hari_sebelum", "jam", "overdue_hari"}, "properties": map[string]any{
			"board":        mcpString("Space (board) tujuan. Kosong: satu-satunya Space divisi."),
			"hari_sebelum": map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": 0, "maximum": 365}, "description": "Hari pengingat sebelum tenggat, misalnya [2,1,0]."},
			"jam":          map[string]any{"type": "integer", "minimum": 0, "maximum": 23, "description": "Jam lokal 0-23."},
			"menit":        map[string]any{"type": "integer", "minimum": 0, "maximum": 59, "description": "Menit 0-59; bawaan 0."},
			"overdue_hari": map[string]any{"type": "integer", "minimum": 1, "maximum": 30, "description": "Interval overdue harian 1-30 hari."},
		}}}, mcpSiapkanPengaturanNotifikasi)

	registerMCPTool(ai.Tool{Name: "baca_pengaturan_ulang_tahun", Title: "Baca pengaturan ulang tahun", Scope: api.ScopeBirthdaySettingsRead, Annotations: ai.ReadOnly,
		Description: ai.Desc("Membaca pengaturan Ulang Tahun Kaderisasi yang boleh dibaca: aktif, jam, susulan, sertakan besok, kabari saat kosong, sinkron otomatis Sheets (autoSync), sumber data, dan templat aman. Data telepon, identitas penyetuju, dan secret tidak diberikan.",
			"memeriksa jadwal dan templat Ulang Tahun sebelum menyiapkan perubahan.", "untuk mengubah daftar orang, mengirim pesan, atau mengaktifkan pengirim otomatis tanpa persetujuan.", ""),
		Schema: map[string]any{"type": "object", "properties": map[string]any{"board": mcpString("Space (board) Kaderisasi. Kosong: satu-satunya Space divisi.")}}}, mcpBacaPengaturanUlangTahun)

	registerMCPTool(ai.Tool{Name: "siapkan_pengaturan_ulang_tahun", Title: "Siapkan pengaturan ulang tahun", Scope: api.ScopeBirthdaySettingsWrite, Annotations: ai.Write,
		Description: ai.Desc("Menyiapkan draf perubahan Ulang Tahun Kaderisasi: aktif, jam utama, susulan, sertakan besok, kabari saat kosong, sinkron otomatis Sheets (auto_sync, opsional), templat surat, dan templat pesan grup. Hanya admin, kadiv Kaderisasi, atau PJ Ulang Tahun terdaftar yang boleh menyiapkan. Sumber data, daftar orang, dan pengiriman tidak diubah. "+aiDraftHow,
			"pengurus Kaderisasi ingin mengubah pengaturan Ulang Tahun setelah memeriksa kondisi sekarang.", "untuk sinkronisasi Sheets, pengalihan sumber, penghapusan orang, auth, secret, deploy, atau mengirim WhatsApp.", aiDraftBefore),
		Schema: map[string]any{"type": "object", "required": []string{"aktif", "jam", "jam_susulan", "sertakan_besok", "kabar_saat_kosong", "templat_surat", "templat_grup"}, "properties": map[string]any{
			"board":             mcpString("Space (board) Kaderisasi. Kosong: satu-satunya Space divisi."),
			"aktif":             map[string]any{"type": "boolean", "description": "Aktifkan atau nonaktifkan pengingat Ulang Tahun."},
			"jam":               mcpString("Jam utama WIB, format JJ:MM."),
			"jam_susulan":       mcpString("Jam susulan WIB, format JJ:MM; kosong untuk mematikan susulan."),
			"sertakan_besok":    map[string]any{"type": "boolean", "description": "Sertakan yang berulang tahun besok."},
			"kabar_saat_kosong": map[string]any{"type": "boolean", "description": "Kabar meski tidak ada yang berulang tahun."},
			"auto_sync":         map[string]any{"type": "boolean", "description": "Aktifkan sinkron otomatis harian dari Google Sheets (opsional; hanya berlaku bila sumber masih sheets, kosong untuk mempertahankan nilai sekarang)."},
			"templat_surat":     map[string]any{"type": "string", "maxLength": 3800, "description": "Templat surat; harus memuat {nama}."},
			"templat_grup":      map[string]any{"type": "string", "maxLength": 1500, "description": "Templat pesan grup; harus memuat {daftar}."},
		}}}, mcpSiapkanPengaturanUlangTahun)

	registerMCPTool(ai.Tool{Name: "baca_template_wa", Title: "Baca template WhatsApp", Scope: api.ScopeWATemplatesRead, Annotations: ai.ReadOnly,
		Description: ai.Desc("Membaca nama bot, sapaan, bahasa, dan templat pesan bot WhatsApp satu Space divisi. Hanya baca; tanpa nomor, sesi, QR, grup, atau secret. Tidak mengirim WhatsApp.",
			"memeriksa templat bot WhatsApp divisi sebelum menyiapkan perubahan atau menjelaskan isi pesannya.",
			"untuk mengubah pengaturan bot, menyambungkan atau memutus bot, mengirim pesan, atau membaca rahasia.", ""),
		Schema: map[string]any{"type": "object", "properties": map[string]any{"board": mcpString("Space (board) divisi tujuan. Kosong: satu-satunya Space divisi.")}}}, mcpBacaTemplateWA)

	registerMCPTool(ai.Tool{Name: "siapkan_template_wa", Title: "Siapkan template WhatsApp", Scope: api.ScopeWATemplatesWrite, Annotations: ai.Write,
		Description: ai.Desc("Menyiapkan draf perubahan nama bot, sapaan, bahasa, atau templat pesan bot WhatsApp divisi. Templat boleh memakai {body} (wajib, kecuali reminder boleh {judul}), {judul}, {tenggat}, {sisa}, {pj}, {space}, {tautan}, {title}, {name}, {greeting}. "+aiDraftHow+
			" Bot tidak disambungkan, diputus, atau dikirimi pesan.",
			"pengurus ingin mengubah nama, sapaan, bahasa, atau templat pesan bot WhatsApp setelah membaca templatnya.", "untuk menyambungkan, memutus bot, kirim pesan, tes pesan, QR, hapus data, auth, secret, deploy.", aiDraftBefore),
		Schema: map[string]any{"type": "object", "properties": map[string]any{
			"board":        mcpString("Space (board) divisi tujuan. Kosong: satu-satunya Space divisi."),
			"display_name": map[string]any{"type": "string", "maxLength": 100, "description": "Nama bot 1-100 karakter. Kosongkan bila tidak diubah."},
			"greeting":     map[string]any{"type": "string", "maxLength": 500, "description": "Sapaan bot 0-500 karakter. Kosongkan bila tidak diubah."},
			"language":     map[string]any{"type": "string", "enum": []string{"id", "en"}, "description": "Bahasa bot: id atau en. Kosongkan bila tidak diubah."},
			"templates": map[string]any{"type": "object", "description": "Templat pesan per jenis: reminder, ping, reply, weekly, followup. Hanya yang dikirim yang diganti; kosongkan bila tidak diubah.",
				"additionalProperties": map[string]any{"type": "string", "maxLength": 8000}},
		}}}, mcpSiapkanTemplateWA)
}

func mcpBacaPengaturanNotifikasi(s *Server, r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Board string `json:"board"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	_, view, sp, err := s.aiSpace(r.Context(), human(p), in.Board)
	if err != nil {
		return nil, err
	}
	divisionID, err := aiDivisionTarget(view, sp)
	if err != nil || !slices.Contains(view.Capabilities, api.CapSpaceRead) || !slices.Contains(view.Capabilities, api.CapTasksManage) {
		return nil, errForbidden
	}
	before, err := s.aiReadNotificationPolicy(r.Context(), view.PeriodID, divisionID)
	if err != nil {
		return nil, err
	}
	text := fmt.Sprintf("Jadwal divisi %s: %v, jam %02d:%02d WIB, overdue setiap %d hari.", view.Name, before.TaskDays, before.LocalHour, before.LocalMinute, before.OverdueDays)
	data := map[string]any{"spaceId": view.ID, "periodId": view.PeriodID, "divisionId": divisionID, "pengaturan": before}
	return mcpResult(text, data), nil
}

func mcpSiapkanPengaturanNotifikasi(s *Server, r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Board   string `json:"board"`
		Hari    []int  `json:"hari_sebelum"`
		Jam     int    `json:"jam"`
		Menit   int    `json:"menit"`
		Overdue int    `json:"overdue_hari"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	_, view, sp, err := s.aiSpace(r.Context(), human(p), in.Board)
	if err != nil {
		return nil, err
	}
	divisionID, err := aiDivisionTarget(view, sp)
	if err != nil || !slices.Contains(view.Capabilities, api.CapTasksManage) || view.ReadOnly {
		return nil, errForbidden
	}
	before, err := s.aiReadNotificationPolicy(r.Context(), view.PeriodID, divisionID)
	if err != nil {
		return nil, err
	}
	after := api.NotificationPolicy{TaskDays: slices.Clone(in.Hari), LocalHour: in.Jam, LocalMinute: in.Menit, OverdueDays: in.Overdue}
	if err := validateNotificationPolicy(after); err != nil {
		return nil, err
	}
	before, after = aiNormNotificationPolicy(before), aiNormNotificationPolicy(after)
	payload := aiSettingsDraft{
		Domain: "notification", SpaceID: view.ID, PeriodID: view.PeriodID, DivisionID: divisionID, DivisionName: view.Name, SpaceName: view.Name,
		Before: map[string]any{"pengaturan": before}, After: map[string]any{"pengaturan": after}, Notification: &after,
	}
	lines := aiSettingsDiff("Pengaturan notifikasi "+view.Name, before, after)
	d, err := s.aiNewDraft(r, p, c, "settings.notification", fmt.Sprintf("Ubah pengaturan notifikasi %s", view.Name), payload, lines)
	if err != nil {
		return nil, err
	}
	return aiDraftResult(d, nil), nil
}

func mcpBacaPengaturanUlangTahun(s *Server, r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Board string `json:"board"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	h := human(p)
	period, view, sp, err := s.aiSpace(r.Context(), h, in.Board)
	if err != nil {
		return nil, err
	}
	divisionID, err := aiDivisionTarget(view, sp)
	if err != nil {
		return nil, errForbidden
	}
	kader, err := s.kaderisasiDivision(r.Context(), s.store.DB())
	if err != nil {
		return nil, err
	}
	// Kaderisasi is the division the Space (board) belongs to, not the
	// Space's own ID: kader.ID is a division ID (birthday_access.go).
	if kader == nil || divisionID != kader.ID {
		return nil, errForbidden
	}
	if period.ID != sp.PeriodID {
		return nil, badRequest("Space ini tidak ada di periode berjalan.")
	}
	cfg, err := s.aiReadBirthdaySettings(r.Context(), period.ID, divisionID)
	if err != nil {
		return nil, err
	}
	data := map[string]any{"spaceId": sp.ID, "periodId": period.ID, "divisionId": divisionID, "pengaturan": birthdaySafe(cfg)}
	return mcpResult(fmt.Sprintf("Pengaturan Ulang Tahun %s: aktif=%t, jam=%s, susulan=%s, autoSync=%t.", sp.Name, cfg.Enabled, cfg.Time, cfg.FollowUp, cfg.AutoSync), data), nil
}

func mcpSiapkanPengaturanUlangTahun(s *Server, r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Board        string `json:"board"`
		Aktif        bool   `json:"aktif"`
		Jam          string `json:"jam"`
		JamSusulan   string `json:"jam_susulan"`
		Sertakan     bool   `json:"sertakan_besok"`
		KabarKosong  bool   `json:"kabar_saat_kosong"`
		AutoSync     *bool  `json:"auto_sync"`
		TemplatSurat string `json:"templat_surat"`
		TemplatGrup  string `json:"templat_grup"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	h := human(p)
	period, view, sp, err := s.aiSpace(r.Context(), h, in.Board)
	if err != nil {
		return nil, err
	}
	divisionID, err := aiDivisionTarget(view, sp)
	if err != nil {
		return nil, errForbidden
	}
	kader, err := s.kaderisasiDivision(r.Context(), s.store.DB())
	if err != nil {
		return nil, err
	}
	// Kaderisasi is the division the Space (board) belongs to, not the
	// Space's own ID: kader.ID is a division ID (birthday_access.go).
	if kader == nil || divisionID != kader.ID {
		return nil, errForbidden
	}
	if view.ReadOnly {
		return nil, errPeriodClosed
	}
	if period.ID != sp.PeriodID {
		return nil, badRequest("Space ini tidak ada di periode berjalan.")
	}
	before, err := s.aiReadBirthdaySettings(r.Context(), period.ID, divisionID)
	if err != nil {
		return nil, err
	}
	if !aiBirthdayEditAccess(period, view, p, divisionID, before, s.now()) {
		return nil, errForbidden
	}
	autoSync := before.AutoSync
	if in.AutoSync != nil {
		autoSync = *in.AutoSync
	}
	proposed := api.BirthdaySettings{Enabled: in.Aktif, Tomorrow: in.Sertakan, Empty: in.KabarKosong, AutoSync: autoSync, Time: in.Jam, FollowUp: in.JamSusulan, Letter: in.TemplatSurat, GroupText: in.TemplatGrup}
	after, err := birthdaySettingsEdit(before, &proposed)
	if err != nil {
		return nil, err
	}
	payload := aiSettingsDraft{Domain: "birthday", SpaceID: sp.ID, PeriodID: period.ID, DivisionID: divisionID, DivisionName: sp.Name, SpaceName: sp.Name,
		Before: map[string]any{"pengaturan": birthdaySafe(before)}, After: map[string]any{"pengaturan": birthdaySafe(after)}, BirthdayEnabled: &after.Enabled, Birthday: &after}
	lines := aiSettingsBirthdayDiff(view.Name, before, after)
	d, err := s.aiNewDraft(r, p, c, "settings.birthday", fmt.Sprintf("Ubah pengaturan Ulang Tahun %s", sp.Name), payload, lines)
	if err != nil {
		return nil, err
	}
	return aiDraftResult(d, nil), nil
}

func mcpBacaTemplateWA(s *Server, r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Board string `json:"board"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	_, view, sp, err := s.aiSpace(r.Context(), human(p), in.Board)
	if err != nil {
		return nil, err
	}
	divisionID, err := aiDivisionTarget(view, sp)
	if err != nil {
		return nil, err
	}
	if p.admin() || !slices.Contains(view.Capabilities, api.CapWhatsAppManage) {
		return nil, errForbidden
	}
	conn, err := s.aiDivisionWAConnection(r.Context(), s.store.DB(), view.PeriodID, divisionID)
	if err != nil {
		return nil, err
	}
	cur := aiWASettingsOf(*conn)
	data := map[string]any{"spaceId": sp.ID, "periodId": view.PeriodID, "divisionId": divisionID, "template": cur}
	return mcpResult(fmt.Sprintf("Bot WhatsApp %s: nama %q, bahasa %s, %d templat.", view.Name, cur.DisplayName, cur.Language, len(cur.Templates)), data), nil
}

func mcpSiapkanTemplateWA(s *Server, r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Board       string            `json:"board"`
		DisplayName *string           `json:"display_name"`
		Greeting    *string           `json:"greeting"`
		Language    *string           `json:"language"`
		Templates   map[string]string `json:"templates"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	_, view, sp, err := s.aiSpace(r.Context(), human(p), in.Board)
	if err != nil {
		return nil, err
	}
	divisionID, err := aiDivisionTarget(view, sp)
	if err != nil {
		return nil, err
	}
	if p.admin() || !slices.Contains(view.Capabilities, api.CapWhatsAppManage) || view.ReadOnly {
		return nil, errForbidden
	}
	conn, err := s.aiDivisionWAConnection(r.Context(), s.store.DB(), view.PeriodID, divisionID)
	if err != nil {
		return nil, err
	}
	before := aiWASettingsOf(*conn)
	after := aiMergeWASettings(before, in.DisplayName, in.Greeting, in.Language, in.Templates)
	req := after.request()
	if err := validateWA(&req); err != nil {
		return nil, err
	}
	after = aiWASettingsOfReq(req)
	if err := aiValidateWATemplateTokens(after.Templates); err != nil {
		return nil, err
	}
	payload := aiSettingsDraft{
		Domain: "whatsapp_template", SpaceID: sp.ID, PeriodID: view.PeriodID, DivisionID: divisionID, DivisionName: view.Name, SpaceName: view.Name,
		WAConnectionID: conn.ID, Before: map[string]any{"template": before}, After: map[string]any{"template": after}, WA: &after,
	}
	lines := aiSettingsWADiff(view.Name, before, after)
	d, err := s.aiNewDraft(r, p, c, "settings.whatsapp_template", fmt.Sprintf("Ubah template WhatsApp %s", view.Name), payload, lines)
	if err != nil {
		return nil, err
	}
	return aiDraftResult(d, nil), nil
}

func aiDivisionTarget(view api.Space, sp store.Space) (id.ID, error) {
	if view.Kind != api.SpaceDivision || len(sp.Divisions) != 1 {
		return id.Nil, badRequest("Pilih Space divisi untuk pengaturan ini.")
	}
	return sp.Divisions[0].ID, nil
}

// aiDivisionScope is the caller's scope in one division of a period, read
// from the database inside the transaction of the change. It mirrors
// loadScope: the admin's caps, a member's binding, or nothing for someone
// with no membership and no org.monitor.
func (s *Server) aiDivisionScope(ctx context.Context, q store.Querier, p *principal, periodID, divisionID id.ID) (*scope, error) {
	period, err := s.store.Period(ctx, q, periodID, store.LockShare)
	if err != nil {
		return nil, notFound(err, errNotFound)
	}
	div, err := s.store.PeriodDivision(ctx, q, periodID, divisionID)
	if err != nil {
		return nil, notFound(err, errNotFound)
	}
	sc := &scope{period: period, division: div, caps: []string{}}
	if p.admin() {
		sc.admin, sc.caps = true, authz.Normalize(authz.AdminCaps)
		return sc, nil
	}
	m, err := s.store.ActiveMembership(ctx, q, periodID, divisionID, p.User.ID)
	if errors.Is(err, store.ErrNotFound) {
		return sc, nil
	}
	if err != nil {
		return nil, err
	}
	roles, err := s.store.CustomRoles(ctx, q, periodID, divisionID)
	if err != nil {
		return nil, err
	}
	sc.member = &m
	sc.binding = bindingOf(m, rolesByID(roles))
	sc.caps = sc.binding.Capabilities()
	return sc, nil
}

// aiBirthdayEditAccess is the CanEdit rule of birthdayAccess
// (birthday_access.go): an admin, the kadiv of Kaderisasi, or a registered
// PJ (cfg.Managers). An ordinary Kaderisasi member may read, not edit, and
// a monitoring BPH sees the cards only.
func aiBirthdayEditAccess(period api.Period, view api.Space, p *principal, divisionID id.ID, cfg api.BirthdaySettings, now time.Time) bool {
	sc := &scope{period: period, division: api.Division{ID: divisionID}, caps: []string{}}
	switch {
	case view.Access == api.AccessMonitor || view.Access == api.AccessArchive:
		sc.monitor = true
	case p.admin():
		sc.admin = true
	default:
		i := slices.IndexFunc(view.Roles, func(a api.Access) bool { return a.DivisionID == divisionID })
		if i < 0 || len(view.Roles[i].Roles) == 0 || view.Roles[i].Roles[0] == api.RoleMonitor {
			return false
		}
		sc.member = &store.Membership{UserID: p.User.ID, Role: view.Roles[i].Roles[0]}
	}
	return birthdayAccess(sc, cfg, now).CanEdit
}

func (s *Server) aiDivisionWAConnection(ctx context.Context, q store.Querier, periodID, divisionID id.ID) (*api.WAConnection, error) {
	conns, err := s.store.WAConnections(ctx, q, periodID, divisionID)
	if err != nil {
		return nil, err
	}
	if len(conns) == 0 {
		return nil, badRequest("Divisi ini belum punya bot WhatsApp.")
	}
	return &conns[0], nil
}

func aiWASettingsOf(c api.WAConnection) aiWASettings {
	templates := maps.Clone(c.Templates)
	if templates == nil {
		templates = map[string]string{}
	}
	return aiWASettings{DisplayName: c.DisplayName, Greeting: c.Greeting, Language: c.Language, Templates: templates}
}

// aiNormWASettings gives w a cloned, non-nil Templates map, so two states
// compare equal even when one came from JSON with a null map.
func aiNormWASettings(w aiWASettings) aiWASettings {
	w.Templates = maps.Clone(w.Templates)
	if w.Templates == nil {
		w.Templates = map[string]string{}
	}
	return w
}

// aiMergeWASettings applies only the given changes to before. The templates
// map is cloned first, so before.Templates is never mutated by the merge.
func aiMergeWASettings(before aiWASettings, displayName, greeting, language *string, templates map[string]string) aiWASettings {
	after := aiNormWASettings(before)
	if displayName != nil {
		after.DisplayName = *displayName
	}
	if greeting != nil {
		after.Greeting = *greeting
	}
	if language != nil {
		after.Language = *language
	}
	for k, v := range templates {
		after.Templates[k] = v
	}
	return after
}

func aiWASettingsOfReq(r api.WAConnectionRequest) aiWASettings {
	templates := r.Templates
	if templates == nil {
		templates = map[string]string{}
	}
	return aiWASettings{DisplayName: r.DisplayName, Greeting: r.Greeting, Language: r.Language, Templates: templates}
}

func (w aiWASettings) request() api.WAConnectionRequest {
	return api.WAConnectionRequest{DisplayName: w.DisplayName, Greeting: w.Greeting, Language: w.Language, Templates: maps.Clone(w.Templates)}
}

// aiWATemplateTokens are the placeholders a template may carry: the bot's
// own ({body} mandatory, {title}, {name}, {greeting}) and the task ones an
// AI writes for a message about a task.
var aiWATemplateTokens = []string{"{body}", "{title}", "{name}", "{greeting}", "{judul}", "{tenggat}", "{sisa}", "{pj}", "{space}", "{tautan}"}

// aiValidateWATemplateTokens refuses {placeholders} the bot does not fill
// in, so a template never sends "{tenggat}" literally to a group.
func aiValidateWATemplateTokens(templates map[string]string) error {
	for key, value := range templates {
		for i := 0; i < len(value); i++ {
			if value[i] != '{' {
				continue
			}
			end := strings.IndexByte(value[i:], '}')
			if end < 0 {
				break
			}
			token := value[i : i+end+1]
			if aiPlaceholderLike(token) && !slices.Contains(aiWATemplateTokens, token) {
				return badRequest(fmt.Sprintf("Token %s pada templat %q tidak dikenal. Yang didukung: %s.", token, key, strings.Join(aiWATemplateTokens, ", ")))
			}
			i += end
		}
	}
	return nil
}

// aiPlaceholderLike reports whether a {…} looks like a placeholder name
// (letters, digits, underscore) instead of ordinary text.
func aiPlaceholderLike(token string) bool {
	if len(token) < 3 || len(token) > 24 {
		return false
	}
	for _, r := range token[1 : len(token)-1] {
		if r != '_' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func aiSettingsWADiff(title string, before, after aiWASettings) []api.AIDraftLine {
	lines := []api.AIDraftLine{{Text: title}}
	if before.DisplayName != after.DisplayName {
		lines = append(lines, api.AIDraftLine{Text: "Nama bot", Detail: fmt.Sprintf("%q → %q", before.DisplayName, after.DisplayName)})
	}
	if before.Greeting != after.Greeting {
		lines = append(lines, api.AIDraftLine{Text: "Sapaan", Detail: fmt.Sprintf("%q → %q", before.Greeting, after.Greeting)})
	}
	if before.Language != after.Language {
		lines = append(lines, api.AIDraftLine{Text: "Bahasa", Detail: fmt.Sprintf("%s → %s", before.Language, after.Language)})
	}
	keys := []string{}
	for k := range before.Templates {
		keys = append(keys, k)
	}
	for k := range after.Templates {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		if before.Templates[k] != after.Templates[k] {
			lines = append(lines, api.AIDraftLine{Text: "Templat " + k, Detail: fmt.Sprintf("%q → %q", before.Templates[k], after.Templates[k])})
		}
	}
	if len(lines) == 1 {
		lines = append(lines, api.AIDraftLine{Text: "Tidak ada perubahan", Detail: "tetap seperti sekarang"})
	}
	return lines
}

func (s *Server) aiReadNotificationPolicy(ctx context.Context, periodID, divisionID id.ID) (api.NotificationPolicy, error) {
	out := api.DefaultNotificationPolicy()
	err := s.store.DB().QueryRow(ctx, `select task_days,local_hour,local_minute,overdue_days from notification_policies where period_id=$1 and division_id=$2`, periodID, divisionID).Scan(&out.TaskDays, &out.LocalHour, &out.LocalMinute, &out.OverdueDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return aiNormNotificationPolicy(out), nil
	}
	return aiNormNotificationPolicy(out), err
}

func (s *Server) aiReadBirthdaySettings(ctx context.Context, periodID, divisionID id.ID) (api.BirthdaySettings, error) {
	var cfg api.BirthdaySettings
	err := s.store.DB().QueryRow(ctx, `select settings from birthday_settings where period_id=$1 and division_id=$2`, periodID, divisionID).Scan(&cfg)
	if errors.Is(err, pgx.ErrNoRows) {
		return bday.Defaults(), nil
	}
	return cfg, err
}

func aiNormNotificationPolicy(p api.NotificationPolicy) api.NotificationPolicy {
	p.TaskDays = slices.Clone(p.TaskDays)
	slices.Sort(p.TaskDays)
	p.TaskDays = slices.Compact(p.TaskDays)
	if p.TaskDays == nil {
		p.TaskDays = []int{}
	}
	return p
}

func birthdaySafe(cfg api.BirthdaySettings) map[string]any {
	return map[string]any{"enabled": cfg.Enabled, "tomorrow": cfg.Tomorrow, "empty": cfg.Empty, "autoSync": cfg.AutoSync, "time": cfg.Time, "followUp": cfg.FollowUp, "letter": cfg.Letter, "groupText": cfg.GroupText, "source": cfg.Source, "managerIDs": cfg.Managers}
}

func aiSettingsDiff(title string, before api.NotificationPolicy, after api.NotificationPolicy) []api.AIDraftLine {
	lines := []api.AIDraftLine{{Text: title}}
	if !slices.Equal(before.TaskDays, after.TaskDays) {
		lines = append(lines, api.AIDraftLine{Text: "Hari sebelum tenggat", Detail: fmt.Sprintf("%v → %v", before.TaskDays, after.TaskDays)})
	}
	if before.LocalHour != after.LocalHour || before.LocalMinute != after.LocalMinute {
		lines = append(lines, api.AIDraftLine{Text: "Jam lokal", Detail: fmt.Sprintf("%02d:%02d → %02d:%02d", before.LocalHour, before.LocalMinute, after.LocalHour, after.LocalMinute)})
	}
	if before.OverdueDays != after.OverdueDays {
		lines = append(lines, api.AIDraftLine{Text: "Overdue setiap hari", Detail: fmt.Sprintf("%d → %d", before.OverdueDays, after.OverdueDays)})
	}
	if len(lines) == 1 {
		lines = append(lines, api.AIDraftLine{Text: "Tidak ada perubahan", Detail: "tetap seperti sekarang"})
	}
	return lines
}

func aiSettingsBirthdayDiff(title string, before api.BirthdaySettings, after api.BirthdaySettings) []api.AIDraftLine {
	lines := []api.AIDraftLine{{Text: title}}
	add := func(name string, from, to any) {
		if fmt.Sprint(from) != fmt.Sprint(to) {
			lines = append(lines, api.AIDraftLine{Text: name, Detail: fmt.Sprintf("%v → %v", from, to)})
		}
	}
	add("Aktif", before.Enabled, after.Enabled)
	add("Jam utama", before.Time, after.Time)
	add("Jam susulan", before.FollowUp, after.FollowUp)
	add("Sertakan besok", before.Tomorrow, after.Tomorrow)
	add("Kabar saat kosong", before.Empty, after.Empty)
	add("Sinkron otomatis Sheets", before.AutoSync, after.AutoSync)
	add("Templat surat", before.Letter, after.Letter)
	add("Templat pesan grup", before.GroupText, after.GroupText)
	if len(lines) == 1 {
		lines = append(lines, api.AIDraftLine{Text: "Tidak ada perubahan", Detail: "tetap seperti sekarang"})
	}
	return lines
}

// aiSettingsFromMap reads one typed before/after state back from a draft's
// undo payload.
func aiSettingsFromMap[T any](m map[string]any, key string) (T, error) {
	var out T
	raw, ok := m[key]
	if !ok || raw == nil {
		return out, errors.New("missing " + key)
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return out, err
	}
	return out, nil
}

// aiSettingsPlan is what a draft will do: leave expected (the state the
// stored data must be in, checked in the transaction) for target.
type aiSettingsPlan struct {
	Domain   string
	Expected any
	Target   any
}

// aiSettingsForwardPlan is the plan of running a siapkan_* draft forward:
// expected = Before, target = After.
func aiSettingsForwardPlan(payload aiSettingsDraft) (aiSettingsPlan, error) {
	switch payload.Domain {
	case "notification":
		before, err := aiSettingsFromMap[api.NotificationPolicy](payload.Before, "pengaturan")
		if err != nil {
			return aiSettingsPlan{}, badRequest("Draf pengaturan notifikasi tidak lengkap.")
		}
		after := before
		if payload.Notification != nil {
			after = *payload.Notification
		} else if a, err := aiSettingsFromMap[api.NotificationPolicy](payload.After, "pengaturan"); err == nil {
			after = a
		}
		return aiSettingsPlan{Domain: payload.Domain, Expected: aiNormNotificationPolicy(before), Target: aiNormNotificationPolicy(after)}, nil
	case "birthday":
		before, err := aiSettingsFromMap[api.BirthdaySettings](payload.Before, "pengaturan")
		if err != nil {
			return aiSettingsPlan{}, badRequest("Draf pengaturan Ulang Tahun tidak lengkap.")
		}
		after := before
		if payload.Birthday != nil {
			after = *payload.Birthday
		} else if payload.BirthdayEnabled != nil {
			after.Enabled = *payload.BirthdayEnabled
		} else if a, err := aiSettingsFromMap[api.BirthdaySettings](payload.After, "pengaturan"); err == nil {
			after = a
		}
		return aiSettingsPlan{Domain: payload.Domain, Expected: before, Target: after}, nil
	case "whatsapp_template":
		before, err := aiSettingsFromMap[aiWASettings](payload.Before, "template")
		if err != nil {
			return aiSettingsPlan{}, badRequest("Draf template WhatsApp tidak lengkap.")
		}
		after := before
		if payload.WA != nil {
			after = *payload.WA
		} else if a, err := aiSettingsFromMap[aiWASettings](payload.After, "template"); err == nil {
			after = a
		}
		return aiSettingsPlan{Domain: payload.Domain, Expected: aiNormWASettings(before), Target: aiNormWASettings(after)}, nil
	default:
		return aiSettingsPlan{}, badRequest("Jenis draf pengaturan tidak dikenal.")
	}
}

// aiSettingsUndoPlan is the plan of undoing an action: the data must still
// be at After, and goes back to Before.
func aiSettingsUndoPlan(payload aiSettingsDraft) (aiSettingsPlan, error) {
	switch payload.Domain {
	case "notification":
		before, err := aiSettingsFromMap[api.NotificationPolicy](payload.Before, "pengaturan")
		if err != nil {
			return aiSettingsPlan{}, badRequest("Draf pengaturan tidak dapat dipulihkan.")
		}
		after, err := aiSettingsFromMap[api.NotificationPolicy](payload.After, "pengaturan")
		if err != nil {
			return aiSettingsPlan{}, badRequest("Draf pengaturan tidak dapat dipulihkan.")
		}
		return aiSettingsPlan{Domain: payload.Domain, Expected: aiNormNotificationPolicy(after), Target: aiNormNotificationPolicy(before)}, nil
	case "birthday":
		before, err := aiSettingsFromMap[api.BirthdaySettings](payload.Before, "pengaturan")
		if err != nil {
			return aiSettingsPlan{}, badRequest("Draf pengaturan tidak dapat dipulihkan.")
		}
		after, err := aiSettingsFromMap[api.BirthdaySettings](payload.After, "pengaturan")
		if err != nil {
			return aiSettingsPlan{}, badRequest("Draf pengaturan tidak dapat dipulihkan.")
		}
		return aiSettingsPlan{Domain: payload.Domain, Expected: after, Target: before}, nil
	case "whatsapp_template":
		before, err := aiSettingsFromMap[aiWASettings](payload.Before, "template")
		if err != nil {
			return aiSettingsPlan{}, badRequest("Draf template WhatsApp tidak dapat dipulihkan.")
		}
		after, err := aiSettingsFromMap[aiWASettings](payload.After, "template")
		if err != nil {
			return aiSettingsPlan{}, badRequest("Draf template WhatsApp tidak dapat dipulihkan.")
		}
		return aiSettingsPlan{Domain: payload.Domain, Expected: aiNormWASettings(after), Target: aiNormWASettings(before)}, nil
	default:
		return aiSettingsPlan{}, badRequest("Jenis draf pengaturan tidak dikenal.")
	}
}

func (s *Server) aiApplySettingsDraft(r *http.Request, p *principal, payload *aiSettingsDraft) error {
	plan, err := aiSettingsForwardPlan(*payload)
	if err != nil {
		return err
	}
	return s.aiApplySettingsPlan(r, p, payload, plan)
}

func (s *Server) aiApplySettingsPlan(r *http.Request, p *principal, payload *aiSettingsDraft, plan aiSettingsPlan) error {
	switch plan.Domain {
	case "notification":
		expected, _ := plan.Expected.(api.NotificationPolicy)
		target, _ := plan.Target.(api.NotificationPolicy)
		payload.Notification = &target
		return s.aiApplyNotificationPolicy(r, p, payload, expected, target)
	case "birthday":
		expected, _ := plan.Expected.(api.BirthdaySettings)
		target, _ := plan.Target.(api.BirthdaySettings)
		payload.BirthdayEnabled, payload.Birthday = &target.Enabled, &target
		return s.aiApplyBirthdaySettings(r, p, payload, expected, target)
	case "whatsapp_template":
		expected, _ := plan.Expected.(aiWASettings)
		target, _ := plan.Target.(aiWASettings)
		payload.WA = &target
		return s.aiApplyWATemplate(r, p, payload, expected, target)
	default:
		return badRequest("Jenis draf pengaturan tidak dikenal.")
	}
}

// aiApplyNotificationPolicy writes target when the stored policy still
// equals expected: the draft's Before when it runs forward, and its After
// when the member undoes it.
func (s *Server) aiApplyNotificationPolicy(r *http.Request, p *principal, payload *aiSettingsDraft, expected, target api.NotificationPolicy) error {
	expected, target = aiNormNotificationPolicy(expected), aiNormNotificationPolicy(target)
	return s.store.Tx(r.Context(), func(q store.Querier) error {
		if _, err := s.lockedAccount(r, q, p); err != nil {
			return err
		}
		if p.admin() {
			return errForbidden
		}
		sc, err := s.aiDivisionScope(r.Context(), q, p, payload.PeriodID, payload.DivisionID)
		if err != nil {
			return err
		}
		if err := sc.require(api.CapTasksManage); err != nil {
			return err
		}
		if err := validateNotificationPolicy(target); err != nil {
			return err
		}
		current, err := s.aiReadNotificationPolicyQ(r.Context(), q, payload.PeriodID, payload.DivisionID)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(expected, current) {
			return conflict("Pengaturan notifikasi berubah setelah draf dibuat. Siapkan draf baru.")
		}
		if _, err := q.Exec(r.Context(), `insert into notification_policies(period_id,division_id,task_days,local_hour,local_minute,overdue_days) values($1,$2,$3,$4,$5,$6) on conflict(period_id,division_id) do update set task_days=excluded.task_days,local_hour=excluded.local_hour,local_minute=excluded.local_minute,overdue_days=excluded.overdue_days`, payload.PeriodID, payload.DivisionID, target.TaskDays, target.LocalHour, target.LocalMinute, target.OverdueDays); err != nil {
			return err
		}
		if _, err := q.Exec(r.Context(), `update tasks set notification_revision=notification_revision+1 where period_id=$1 and owner_division_id=$2`, payload.PeriodID, payload.DivisionID); err != nil {
			return err
		}
		payload.Before = map[string]any{"pengaturan": current}
		payload.After = map[string]any{"pengaturan": target}
		return s.record(r, q, p, store.AuditEvent{Action: "notifications.policy.ai", PeriodID: &payload.PeriodID, ScopeType: "division", ScopeID: &payload.DivisionID,
			Before: payload.Before, After: payload.After})
	})
}

// aiApplyBirthdaySettings writes target when the stored settings still
// equal expected in every field the AI may change (source and managers
// stay as they are).
func (s *Server) aiApplyBirthdaySettings(r *http.Request, p *principal, payload *aiSettingsDraft, expected, target api.BirthdaySettings) error {
	return s.store.Tx(r.Context(), func(q store.Querier) error {
		if _, err := s.lockedAccount(r, q, p); err != nil {
			return err
		}
		if _, err := q.Exec(r.Context(), `insert into birthday_settings(period_id,division_id,settings) values($1,$2,$3) on conflict do nothing`, payload.PeriodID, payload.DivisionID, bday.Defaults()); err != nil {
			return err
		}
		var cfg api.BirthdaySettings
		err := q.QueryRow(r.Context(), `select settings from birthday_settings where period_id=$1 and division_id=$2 for update`, payload.PeriodID, payload.DivisionID).Scan(&cfg)
		if err != nil {
			return err
		}
		sc, err := s.aiDivisionScope(r.Context(), q, p, payload.PeriodID, payload.DivisionID)
		if err != nil {
			return err
		}
		if sc.closed() {
			return errPeriodClosed
		}
		if !birthdayAccess(sc, cfg, s.now()).CanEdit {
			return errForbidden
		}
		if !birthdayMutableEqual(expected, cfg) {
			return conflict("Pengaturan Ulang Tahun berubah setelah draf dibuat. Siapkan draf baru.")
		}
		next, err := birthdaySettingsEdit(cfg, &target)
		if err != nil {
			return err
		}
		if _, err := q.Exec(r.Context(), `update birthday_settings set settings=$3 where period_id=$1 and division_id=$2`, payload.PeriodID, payload.DivisionID, next); err != nil {
			return err
		}
		payload.Before = map[string]any{"pengaturan": birthdaySafe(cfg)}
		payload.After = map[string]any{"pengaturan": birthdaySafe(next)}
		payload.Birthday = &next
		payload.BirthdayEnabled = &next.Enabled
		return s.record(r, q, p, store.AuditEvent{Action: "birthday.settings.ai", TargetType: "division", TargetID: &payload.DivisionID,
			Before: map[string]any{"enabled": cfg.Enabled, "time": cfg.Time, "followUp": cfg.FollowUp, "tomorrow": cfg.Tomorrow, "empty": cfg.Empty, "autoSync": cfg.AutoSync},
			After:  map[string]any{"enabled": next.Enabled, "time": next.Time, "followUp": next.FollowUp, "tomorrow": next.Tomorrow, "empty": next.Empty, "autoSync": next.AutoSync}})
	})
}

// aiApplyWATemplate writes the bot's name, greeting, language and message
// templates when the stored connection still equals expected. It never
// connects, disconnects, sends or touches the session.
func (s *Server) aiApplyWATemplate(r *http.Request, p *principal, payload *aiSettingsDraft, expected, target aiWASettings) error {
	return s.store.Tx(r.Context(), func(q store.Querier) error {
		if _, err := s.lockedAccount(r, q, p); err != nil {
			return err
		}
		if p.admin() {
			return errForbidden
		}
		sc, err := s.aiDivisionScope(r.Context(), q, p, payload.PeriodID, payload.DivisionID)
		if err != nil {
			return err
		}
		if err := sc.require(api.CapWhatsAppManage); err != nil {
			return err
		}
		if payload.WAConnectionID == id.Nil {
			return badRequest("Draf template WhatsApp tidak lengkap.")
		}
		conn, err := s.store.WAConnection(r.Context(), q, payload.WAConnectionID, store.LockUpdate)
		if err != nil {
			return notFound(err, errNotFound)
		}
		current := aiWASettingsOf(conn)
		if conn.PeriodID != payload.PeriodID || conn.DivisionID != payload.DivisionID || !reflect.DeepEqual(aiNormWASettings(expected), aiNormWASettings(current)) {
			return conflict("Pengaturan bot WhatsApp berubah setelah draf dibuat. Siapkan draf baru.")
		}
		req := aiNormWASettings(target).request()
		if err := validateWA(&req); err != nil {
			return err
		}
		next := aiWASettingsOfReq(req)
		if err := aiValidateWATemplateTokens(next.Templates); err != nil {
			return err
		}
		data, err := json.Marshal(next.Templates)
		if err != nil {
			return err
		}
		if _, err := q.Exec(r.Context(), `update wa_connections set display_name=$2,language=$3,greeting=$4,templates=$5,version=version+1,updated_at=$6 where id=$1`, conn.ID, next.DisplayName, next.Language, next.Greeting, data, s.now().UTC()); err != nil {
			return err
		}
		payload.Before = map[string]any{"template": current}
		payload.After = map[string]any{"template": next}
		payload.WA = &next
		return s.waAudit(r, q, p, conn, "whatsapp.templates.ai", map[string]any{"before": current, "after": next})
	})
}

func birthdayMutableEqual(a, b api.BirthdaySettings) bool {
	return a.Enabled == b.Enabled && a.Tomorrow == b.Tomorrow && a.Empty == b.Empty && a.AutoSync == b.AutoSync && a.Time == b.Time && a.FollowUp == b.FollowUp && a.Letter == b.Letter && a.GroupText == b.GroupText
}

func (s *Server) aiReadNotificationPolicyQ(ctx context.Context, q store.Querier, periodID, divisionID id.ID) (api.NotificationPolicy, error) {
	out := api.DefaultNotificationPolicy()
	err := q.QueryRow(ctx, `select task_days,local_hour,local_minute,overdue_days from notification_policies where period_id=$1 and division_id=$2 for update`, periodID, divisionID).Scan(&out.TaskDays, &out.LocalHour, &out.LocalMinute, &out.OverdueDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return aiNormNotificationPolicy(out), nil
	}
	return aiNormNotificationPolicy(out), err
}

// aiUndoSettings restores Before when the current state is still After:
// the undo runs forward with expected = After and target = Before.
func (s *Server) aiUndoSettings(r *http.Request, p *principal, a store.AIAction) error {
	var payload aiSettingsDraft
	if err := json.Unmarshal(a.Undo, &payload); err != nil {
		return badRequest("Draf pengaturan tidak dapat dipulihkan.")
	}
	plan, err := aiSettingsUndoPlan(payload)
	if err != nil {
		return err
	}
	return s.aiApplySettingsPlan(r, p, &payload, plan)
}
