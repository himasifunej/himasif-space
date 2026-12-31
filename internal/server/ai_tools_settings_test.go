package server

import (
	"encoding/json"
	"testing"

	"github.com/himasifunej/himasif-space/internal/ai"
	"github.com/himasifunej/himasif-space/internal/api"
)

func TestSettingsToolsRegisteredWithSafeScopes(t *testing.T) {
	for _, tt := range []struct{ name, scope string }{
		{"baca_pengaturan_notifikasi", api.ScopeNotificationSettingsRead},
		{"siapkan_pengaturan_notifikasi", api.ScopeNotificationSettingsWrite},
		{"baca_pengaturan_ulang_tahun", api.ScopeBirthdaySettingsRead},
		{"siapkan_pengaturan_ulang_tahun", api.ScopeBirthdaySettingsWrite},
	} {
		tool, ok := ai.Lookup(tt.name)
		if !ok {
			t.Fatalf("%s not registered", tt.name)
		}
		if tool.Scope != tt.scope {
			t.Errorf("%s scope = %q, want %q", tt.name, tool.Scope, tt.scope)
		}
		if _, ok := mcpHandlers[tt.name]; !ok {
			t.Errorf("%s has no MCP handler", tt.name)
		}
	}
	if aiDraftScope["settings.notification"] != api.ScopeNotificationSettingsWrite {
		t.Error("notification draft has no matching run scope")
	}
	if aiDraftScope["settings.birthday"] != api.ScopeBirthdaySettingsWrite {
		t.Error("birthday draft has no matching run scope")
	}
}

func TestSettingsDraftValidationUsesExistingRules(t *testing.T) {
	if err := validateNotificationPolicy(api.NotificationPolicy{TaskDays: []int{2, 1, 0}, LocalHour: 6, OverdueDays: 1}); err != nil {
		t.Fatal(err)
	}
	if err := validateNotificationPolicy(api.NotificationPolicy{TaskDays: []int{366}, LocalHour: 6, OverdueDays: 1}); err == nil {
		t.Fatal("accepted out-of-range task day")
	}
	next := api.BirthdaySettings{Enabled: true, Time: "07:10", FollowUp: "08:10", Tomorrow: true, Empty: true, Letter: "Halo {nama}", GroupText: "{daftar}"}
	if _, err := birthdaySettingsEdit(next, &next); err != nil {
		t.Fatal(err)
	}
	next.Time = "08:10"
	if _, err := birthdaySettingsEdit(next, &next); err == nil {
		t.Fatal("accepted follow-up before main time")
	}
}

func TestSettingsDiffAndSafeProjection(t *testing.T) {
	before := api.NotificationPolicy{TaskDays: []int{2, 1, 0}, LocalHour: 6, OverdueDays: 1}
	after := api.NotificationPolicy{TaskDays: []int{1, 0}, LocalHour: 7, OverdueDays: 2}
	lines := aiSettingsDiff("Contoh", before, after)
	if len(lines) != 4 {
		t.Fatalf("diff lines = %d, want 4", len(lines))
	}
	b := api.BirthdaySettings{Enabled: true, Time: "07:10", Letter: "Halo {nama}", GroupText: "{daftar}"}
	safe := birthdaySafe(b)
	for _, blocked := range []string{"phone", "Phone", "token", "secret"} {
		if _, ok := safe[blocked]; ok {
			t.Errorf("birthday projection contains %s", blocked)
		}
	}
	blob, err := json.Marshal(safe)
	if err != nil {
		t.Fatal(err)
	}
	if len(blob) == 0 {
		t.Fatal("empty projection")
	}
}
