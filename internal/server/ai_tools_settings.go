package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/ai"
	"github.com/himasifunej/himasif-space/internal/api"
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
		Description: ai.Desc("Membaca pengaturan Ulang Tahun Kaderisasi yang boleh dibaca: aktif, jam, susulan, sertakan besok, kabari saat kosong, sumber data, dan templat aman. Data telepon, identitas penyetuju, dan secret tidak diberikan.",
			"memeriksa jadwal dan templat Ulang Tahun sebelum menyiapkan perubahan.", "untuk mengubah daftar orang, mengirim pesan, atau mengaktifkan pengirim otomatis tanpa persetujuan.", ""),
		Schema: map[string]any{"type": "object", "properties": map[string]any{"board": mcpString("Space (board) Kaderisasi. Kosong: satu-satunya Space divisi.")}}}, mcpBacaPengaturanUlangTahun)

	registerMCPTool(ai.Tool{Name: "siapkan_pengaturan_ulang_tahun", Title: "Siapkan pengaturan ulang tahun", Scope: api.ScopeBirthdaySettingsWrite, Annotations: ai.Write,
		Description: ai.Desc("Menyiapkan draf perubahan Ulang Tahun Kaderisasi: aktif, jam utama, susulan, sertakan besok, kabari saat kosong, templat surat, dan templat pesan grup. Sumber data, daftar orang, dan pengiriman tidak diubah. "+aiDraftHow,
			"pengurus Kaderisasi ingin mengubah pengaturan Ulang Tahun setelah memeriksa kondisi sekarang.", "untuk sinkronisasi Sheets, pengalihan sumber, penghapusan orang, auth, secret, deploy, atau mengirim WhatsApp.", aiDraftBefore),
		Schema: map[string]any{"type": "object", "required": []string{"aktif", "jam", "jam_susulan", "sertakan_besok", "kabar_saat_kosong", "templat_surat", "templat_grup"}, "properties": map[string]any{
			"board":             mcpString("Space (board) Kaderisasi. Kosong: satu-satunya Space divisi."),
			"aktif":             map[string]any{"type": "boolean", "description": "Aktifkan atau nonaktifkan pengingat Ulang Tahun."},
			"jam":               mcpString("Jam utama WIB, format JJ:MM."),
			"jam_susulan":       mcpString("Jam susulan WIB, format JJ:MM; kosong untuk mematikan susulan."),
			"sertakan_besok":    map[string]any{"type": "boolean", "description": "Sertakan yang berulang tahun besok."},
			"kabar_saat_kosong": map[string]any{"type": "boolean", "description": "Kabar meski tidak ada yang berulang tahun."},
			"templat_surat":     map[string]any{"type": "string", "maxLength": 3800, "description": "Templat surat; harus memuat {nama}."},
			"templat_grup":      map[string]any{"type": "string", "maxLength": 1500, "description": "Templat pesan grup; harus memuat {daftar}."},
		}}}, mcpSiapkanPengaturanUlangTahun)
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
	slices.Sort(after.TaskDays)
	after.TaskDays = slices.Compact(after.TaskDays)
	if after.TaskDays == nil {
		after.TaskDays = []int{}
	}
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
	kader, err := s.kaderisasiDivision(r.Context(), s.store.DB())
	if err != nil {
		return nil, err
	}
	if kader == nil || view.ID != kader.ID {
		return nil, errForbidden
	}
	divisionID, err := aiDivisionTarget(view, sp)
	if err != nil {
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
	return mcpResult(fmt.Sprintf("Pengaturan Ulang Tahun %s: aktif=%t, jam=%s, susulan=%s.", sp.Name, cfg.Enabled, cfg.Time, cfg.FollowUp), data), nil
}

func mcpSiapkanPengaturanUlangTahun(s *Server, r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Board        string `json:"board"`
		Aktif        bool   `json:"aktif"`
		Jam          string `json:"jam"`
		JamSusulan   string `json:"jam_susulan"`
		Sertakan     bool   `json:"sertakan_besok"`
		KabarKosong  bool   `json:"kabar_saat_kosong"`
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
	kader, err := s.kaderisasiDivision(r.Context(), s.store.DB())
	if err != nil {
		return nil, err
	}
	if kader == nil || view.ID != kader.ID {
		return nil, errForbidden
	}
	divisionID, err := aiDivisionTarget(view, sp)
	if err != nil {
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
	proposed := api.BirthdaySettings{Enabled: in.Aktif, Tomorrow: in.Sertakan, Empty: in.KabarKosong, Time: in.Jam, FollowUp: in.JamSusulan, Letter: in.TemplatSurat, GroupText: in.TemplatGrup}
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

func aiDivisionTarget(view api.Space, sp store.Space) (id.ID, error) {
	if view.Kind != api.SpaceDivision || len(sp.Divisions) != 1 {
		return id.Nil, badRequest("Pilih Space divisi untuk pengaturan ini.")
	}
	return sp.Divisions[0].ID, nil
}

func (s *Server) aiReadNotificationPolicy(ctx context.Context, periodID, divisionID id.ID) (api.NotificationPolicy, error) {
	out := api.DefaultNotificationPolicy()
	err := s.store.DB().QueryRow(ctx, `select task_days,local_hour,local_minute,overdue_days from notification_policies where period_id=$1 and division_id=$2`, periodID, divisionID).Scan(&out.TaskDays, &out.LocalHour, &out.LocalMinute, &out.OverdueDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if out.TaskDays == nil {
		out.TaskDays = []int{}
	}
	return out, err
}

func (s *Server) aiReadBirthdaySettings(ctx context.Context, periodID, divisionID id.ID) (api.BirthdaySettings, error) {
	var cfg api.BirthdaySettings
	err := s.store.DB().QueryRow(ctx, `select settings from birthday_settings where period_id=$1 and division_id=$2`, periodID, divisionID).Scan(&cfg)
	if errors.Is(err, pgx.ErrNoRows) {
		return bday.Defaults(), nil
	}
	return cfg, err
}

func birthdaySafe(cfg api.BirthdaySettings) map[string]any {
	return map[string]any{"enabled": cfg.Enabled, "tomorrow": cfg.Tomorrow, "empty": cfg.Empty, "time": cfg.Time, "followUp": cfg.FollowUp, "letter": cfg.Letter, "groupText": cfg.GroupText, "source": cfg.Source, "managerIDs": cfg.Managers}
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
	add("Templat surat", before.Letter, after.Letter)
	add("Templat pesan grup", before.GroupText, after.GroupText)
	if len(lines) == 1 {
		lines = append(lines, api.AIDraftLine{Text: "Tidak ada perubahan", Detail: "tetap seperti sekarang"})
	}
	return lines
}

func (s *Server) aiApplySettingsDraft(r *http.Request, p *principal, payload aiSettingsDraft) error {
	switch payload.Domain {
	case "notification":
		if payload.Notification == nil {
			return badRequest("Draf pengaturan notifikasi tidak lengkap.")
		}
		return s.aiApplyNotificationPolicy(r, p, payload, *payload.Notification)
	case "birthday":
		return s.aiApplyBirthdaySettings(r, p, payload)
	default:
		return badRequest("Jenis draf pengaturan tidak dikenal.")
	}
}

func (s *Server) aiApplyNotificationPolicy(r *http.Request, p *principal, payload aiSettingsDraft, next api.NotificationPolicy) error {
	return s.store.Tx(r.Context(), func(q store.Querier) error {
		if _, err := s.lockedAccount(r, q, p); err != nil {
			return err
		}
		if err := validateNotificationPolicy(next); err != nil {
			return err
		}
		current, err := s.aiReadNotificationPolicyQ(r.Context(), q, payload.PeriodID, payload.DivisionID)
		if err != nil {
			return err
		}
		var expected api.NotificationPolicy
		if b, marshalErr := json.Marshal(payload.Before["pengaturan"]); marshalErr == nil {
			if unmarshalErr := json.Unmarshal(b, &expected); unmarshalErr != nil || !reflect.DeepEqual(expected, current) {
				return conflict("Pengaturan notifikasi berubah setelah draf dibuat. Siapkan draf baru.")
			}
		}
		if _, err := q.Exec(r.Context(), `insert into notification_policies(period_id,division_id,task_days,local_hour,local_minute,overdue_days) values($1,$2,$3,$4,$5,$6) on conflict(period_id,division_id) do update set task_days=excluded.task_days,local_hour=excluded.local_hour,local_minute=excluded.local_minute,overdue_days=excluded.overdue_days`, payload.PeriodID, payload.DivisionID, next.TaskDays, next.LocalHour, next.LocalMinute, next.OverdueDays); err != nil {
			return err
		}
		if _, err := q.Exec(r.Context(), `update tasks set notification_revision=notification_revision+1 where period_id=$1 and owner_division_id=$2`, payload.PeriodID, payload.DivisionID); err != nil {
			return err
		}
		payload.Before = map[string]any{"pengaturan": current}
		payload.After = map[string]any{"pengaturan": next}
		return s.record(r, q, p, store.AuditEvent{Action: "notifications.policy.ai", PeriodID: &payload.PeriodID, ScopeType: "division", ScopeID: &payload.DivisionID, After: payload.After})
	})
}

func (s *Server) aiApplyBirthdaySettings(r *http.Request, p *principal, payload aiSettingsDraft) error {
	return s.store.Tx(r.Context(), func(q store.Querier) error {
		if _, err := s.lockedAccount(r, q, p); err != nil {
			return err
		}
		var cfg api.BirthdaySettings
		err := q.QueryRow(r.Context(), `select settings from birthday_settings where period_id=$1 and division_id=$2 for update`, payload.PeriodID, payload.DivisionID).Scan(&cfg)
		if err != nil {
			return err
		}
		var expected api.BirthdaySettings
		if b, marshalErr := json.Marshal(payload.Before["pengaturan"]); marshalErr != nil || json.Unmarshal(b, &expected) != nil || birthdayMutableEqual(expected, cfg) == false {
			return conflict("Pengaturan Ulang Tahun berubah setelah draf dibuat. Siapkan draf baru.")
		}
		proposed := cfg
		if payload.Birthday != nil {
			proposed = *payload.Birthday
		} else if payload.BirthdayEnabled != nil {
			proposed.Enabled = *payload.BirthdayEnabled
		}
		next, err := birthdaySettingsEdit(cfg, &proposed)
		if err != nil {
			return err
		}
		if _, err := q.Exec(r.Context(), `update birthday_settings set settings=$3 where period_id=$1 and division_id=$2`, payload.PeriodID, payload.DivisionID, next); err != nil {
			return err
		}
		return s.record(r, q, p, store.AuditEvent{Action: "birthday.settings.ai", TargetType: "division", TargetID: &payload.DivisionID, After: map[string]any{"enabled": next.Enabled, "time": next.Time, "followUp": next.FollowUp, "tomorrow": next.Tomorrow, "empty": next.Empty}})
	})
}

func birthdayMutableEqual(a, b api.BirthdaySettings) bool {
	return a.Enabled == b.Enabled && a.Tomorrow == b.Tomorrow && a.Empty == b.Empty && a.Time == b.Time && a.FollowUp == b.FollowUp && a.Letter == b.Letter && a.GroupText == b.GroupText
}

func (s *Server) aiReadNotificationPolicyQ(ctx context.Context, q store.Querier, periodID, divisionID id.ID) (api.NotificationPolicy, error) {
	out := api.DefaultNotificationPolicy()
	err := q.QueryRow(ctx, `select task_days,local_hour,local_minute,overdue_days from notification_policies where period_id=$1 and division_id=$2 for update`, periodID, divisionID).Scan(&out.TaskDays, &out.LocalHour, &out.LocalMinute, &out.OverdueDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if out.TaskDays == nil {
		out.TaskDays = []int{}
	}
	return out, err
}

func (s *Server) aiUndoSettings(r *http.Request, p *principal, a store.AIAction) error {
	var payload aiSettingsDraft
	if err := json.Unmarshal(a.Undo, &payload); err != nil {
		return badRequest("Draf pengaturan tidak dapat dipulihkan.")
	}
	switch payload.Domain {
	case "notification":
		var before api.NotificationPolicy
		b, _ := json.Marshal(payload.Before["pengaturan"])
		if err := json.Unmarshal(b, &before); err != nil {
			return badRequest("Draf pengaturan tidak dapat dipulihkan.")
		}
		payload.Notification = &before
		return s.aiApplyNotificationPolicy(r, p, payload, before)
	case "birthday":
		var before api.BirthdaySettings
		b, _ := json.Marshal(payload.Before["pengaturan"])
		if err := json.Unmarshal(b, &before); err != nil {
			return badRequest("Draf pengaturan tidak dapat dipulihkan.")
		}
		payload.BirthdayEnabled = &before.Enabled
		payload.After = map[string]any{"pengaturan": birthdaySafe(before)}
		return s.aiApplyBirthdaySettings(r, p, payload)
	default:
		return badRequest("Jenis draf pengaturan tidak dikenal.")
	}
}
