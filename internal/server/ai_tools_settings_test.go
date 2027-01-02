package server

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/ai"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

func TestSettingsToolsRegisteredWithSafeScopes(t *testing.T) {
	for _, tt := range []struct{ name, scope string }{
		{"baca_pengaturan_notifikasi", api.ScopeNotificationSettingsRead},
		{"siapkan_pengaturan_notifikasi", api.ScopeNotificationSettingsWrite},
		{"baca_pengaturan_ulang_tahun", api.ScopeBirthdaySettingsRead},
		{"siapkan_pengaturan_ulang_tahun", api.ScopeBirthdaySettingsWrite},
		{"baca_template_wa", api.ScopeWATemplatesRead},
		{"siapkan_template_wa", api.ScopeWATemplatesWrite},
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
	for kind, scope := range map[string]string{
		"settings.notification":      api.ScopeNotificationSettingsWrite,
		"settings.birthday":          api.ScopeBirthdaySettingsWrite,
		"settings.whatsapp_template": api.ScopeWATemplatesWrite,
	} {
		if aiDraftScope[kind] != scope {
			t.Errorf("%s draft has no matching run scope", kind)
		}
	}
}

func TestSettingsToolsAnnotationsAndScopesIssued(t *testing.T) {
	for _, name := range []string{"baca_pengaturan_notifikasi", "baca_pengaturan_ulang_tahun", "baca_template_wa"} {
		tool, _ := ai.Lookup(name)
		if tool.Annotations["readOnlyHint"] != true {
			t.Errorf("%s is not read-only", name)
		}
	}
	for _, name := range []string{"siapkan_pengaturan_notifikasi", "siapkan_pengaturan_ulang_tahun", "siapkan_template_wa"} {
		tool, _ := ai.Lookup(name)
		if tool.Annotations["readOnlyHint"] != false || tool.Annotations["destructiveHint"] != false {
			t.Errorf("%s annotations = %v", name, tool.Annotations)
		}
	}
	for _, sc := range []string{api.ScopeWATemplatesRead, api.ScopeWATemplatesWrite} {
		if api.AIScopeLabel[sc] == "" {
			t.Errorf("scope %s has no label", sc)
		}
		found := false
		for _, issued := range api.AIScopesIssued {
			if issued == sc {
				found = true
			}
		}
		if !found {
			t.Errorf("scope %s not issued", sc)
		}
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
	b := api.BirthdaySettings{Enabled: true, AutoSync: true, Time: "07:10", Letter: "Halo {nama}", GroupText: "{daftar}"}
	safe := birthdaySafe(b)
	if safe["autoSync"] != true {
		t.Errorf("birthdaySafe autoSync = %v, want true", safe["autoSync"])
	}
	for _, blocked := range []string{"phone", "Phone", "token", "secret"} {
		if _, ok := safe[blocked]; ok {
			t.Errorf("birthday projection contains %s", blocked)
		}
	}
	if _, err := json.Marshal(safe); err != nil {
		t.Fatal(err)
	}
}

// Bug 1: the Kaderisasi check compares the Space's division ID with the
// Kaderisasi division ID, never the Space's own ID.
func TestBirthdayKaderisasiComparesDivisionIDNotSpaceID(t *testing.T) {
	spaceID, kaderID, otherID := id.New(), id.New(), id.New()
	if spaceID == kaderID {
		t.Fatal("fixture made the Space and division the same ID")
	}
	divisionID, err := aiDivisionTarget(api.Space{ID: spaceID, Kind: api.SpaceDivision, Divisions: []api.Division{{ID: kaderID}}},
		store.Space{ID: spaceID, Divisions: []api.Division{{ID: kaderID}}})
	if err != nil || divisionID != kaderID {
		t.Fatalf("division target = %v, %v", divisionID, err)
	}
	if spaceID == divisionID {
		t.Fatal("fixture: space and division share an ID")
	}
	if divisionID == otherID {
		t.Fatal("division target did not return the Space's division")
	}
	// A shared Space (no single division) is refused.
	if _, err := aiDivisionTarget(api.Space{ID: spaceID, Kind: api.SpaceShared}, store.Space{ID: spaceID}); err == nil {
		t.Fatal("shared Space accepted as a division target")
	}
}

// Bug 3: CanEdit for Ulang Tahun follows birthdayAccess: admin, Kadiv
// Kaderisasi, or a registered PJ (cfg.Managers). A plain Kaderisasi member
// may read but not edit; a monitoring BPH cannot edit.
func TestBirthdayEditAccessMatchesBirthdayAccess(t *testing.T) {
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	period := api.Period{Status: api.PeriodActive}
	did := id.New()
	plain, kadiv, pj, outsider := id.New(), id.New(), id.New(), id.New()
	cfg := api.BirthdaySettings{Enabled: true, Time: "07:00", Managers: []id.ID{pj}}

	member := func(uid id.ID, role string) *principal {
		return &principal{User: store.User{ID: uid}, monitor: &monitorState{}}
	}
	view := func(uid id.ID, role, access string) api.Space {
		return api.Space{ID: id.New(), Kind: api.SpaceDivision, PeriodID: id.New(), Access: access,
			Divisions: []api.Division{{ID: did}}, Roles: []api.Access{{DivisionID: did, Roles: []string{role}, Capabilities: []string{api.CapSpaceRead}}}}
	}

	if !aiBirthdayEditAccess(period, view(kadiv, api.RoleKadiv, api.AccessMember), member(kadiv, api.RoleKadiv), did, cfg, now) {
		t.Error("kadiv Kaderisasi cannot edit")
	}
	if aiBirthdayEditAccess(period, view(plain, api.RoleMember, api.AccessMember), member(plain, api.RoleMember), did, cfg, now) {
		t.Error("plain Kaderisasi member may edit")
	}
	if !aiBirthdayEditAccess(period, view(pj, api.RoleMember, api.AccessMember), member(pj, api.RoleMember), did, cfg, now) {
		t.Error("registered PJ cannot edit")
	}
	if aiBirthdayEditAccess(period, view(outsider, api.RoleKadiv, api.AccessMonitor), member(outsider, api.RoleKadiv), did, cfg, now) {
		t.Error("monitoring BPH may edit")
	}
	admin := &principal{User: store.User{Kind: api.AccountOrganizationAdmin}, monitor: &monitorState{}}
	if !aiBirthdayEditAccess(period, view(id.New(), api.RoleKadiv, api.AccessAdmin), admin, did, cfg, now) {
		t.Error("organization admin cannot edit")
	}
	closed := api.Period{Status: api.PeriodClosed}
	if aiBirthdayEditAccess(closed, view(kadiv, api.RoleKadiv, api.AccessMember), member(kadiv, api.RoleKadiv), did, cfg, now) {
		t.Error("closed period still allows edit")
	}
}

// Bug 2: forward drafts check Before and write After; undo checks After and
// writes Before, so Batalkan never conflicts with its own change.
func TestNotificationPlanForwardAndUndo(t *testing.T) {
	before := api.NotificationPolicy{TaskDays: []int{2, 1, 0}, LocalHour: 6, OverdueDays: 1}
	after := api.NotificationPolicy{TaskDays: []int{1, 0}, LocalHour: 7, OverdueDays: 2}
	payload := aiSettingsDraft{Domain: "notification", Notification: &after,
		Before: map[string]any{"pengaturan": before}, After: map[string]any{"pengaturan": after}}
	before, after = aiNormNotificationPolicy(before), aiNormNotificationPolicy(after)

	f, err := aiSettingsForwardPlan(payload)
	if err != nil {
		t.Fatal(err)
	}
	if exp, _ := f.Expected.(api.NotificationPolicy); !equalInts(exp.TaskDays, before.TaskDays) || exp.LocalHour != before.LocalHour {
		t.Errorf("forward expected = %+v, want before", exp)
	}
	if tgt, _ := f.Target.(api.NotificationPolicy); !equalInts(tgt.TaskDays, after.TaskDays) || tgt.LocalHour != after.LocalHour {
		t.Errorf("forward target = %+v, want after", tgt)
	}

	u, err := aiSettingsUndoPlan(payload)
	if err != nil {
		t.Fatal(err)
	}
	if exp, _ := u.Expected.(api.NotificationPolicy); !equalInts(exp.TaskDays, after.TaskDays) || exp.LocalHour != after.LocalHour {
		t.Errorf("undo expected = %+v, want after", exp)
	}
	if tgt, _ := u.Target.(api.NotificationPolicy); !equalInts(tgt.TaskDays, before.TaskDays) || tgt.LocalHour != before.LocalHour {
		t.Errorf("undo target = %+v, want before", tgt)
	}
}

func TestBirthdayPlanForwardAndUndoPreservesFullTarget(t *testing.T) {
	before := api.BirthdaySettings{Enabled: true, AutoSync: false, Time: "07:10", FollowUp: "08:10", Tomorrow: false, Empty: false,
		Letter: "Halo {nama}", GroupText: "Besok: {daftar}", Source: "sheets", Managers: []id.ID{id.New()}}
	after := before
	after.Time, after.Tomorrow, after.AutoSync, after.Letter = "09:00", true, true, "Selamat {nama}"
	payload := aiSettingsDraft{Domain: "birthday", BirthdayEnabled: &after.Enabled, Birthday: &after,
		Before: map[string]any{"pengaturan": birthdaySafe(before)}, After: map[string]any{"pengaturan": birthdaySafe(after)}}

	lines := aiSettingsBirthdayDiff("Kaderisasi", before, after)
	foundAutoSyncLine := false
	for _, l := range lines {
		if l.Text == "Sinkron otomatis Sheets" && l.Detail == "false → true" {
			foundAutoSyncLine = true
		}
	}
	if !foundAutoSyncLine {
		t.Fatalf("missing autoSync diff line: %+v", lines)
	}

	f, err := aiSettingsForwardPlan(payload)
	if err != nil {
		t.Fatal(err)
	}
	if exp, _ := f.Expected.(api.BirthdaySettings); !birthdayMutableEqual(exp, before) {
		t.Errorf("forward expected = %+v, want before", exp)
	}
	if tgt, _ := f.Target.(api.BirthdaySettings); !birthdayMutableEqual(tgt, after) || !tgt.AutoSync {
		t.Errorf("forward target = %+v, want after with autoSync=true", tgt)
	}

	u, err := aiSettingsUndoPlan(payload)
	if err != nil {
		t.Fatal(err)
	}
	if exp, _ := u.Expected.(api.BirthdaySettings); !birthdayMutableEqual(exp, after) || !exp.AutoSync {
		t.Errorf("undo expected = %+v, want after with autoSync=true", exp)
	}
	tgt, _ := u.Target.(api.BirthdaySettings)
	if !birthdayMutableEqual(tgt, before) {
		t.Errorf("undo target = %+v, want before", tgt)
	}
	// The undo must carry the whole birthday state, including AutoSync.
	if tgt.Time != before.Time || tgt.FollowUp != before.FollowUp || tgt.Letter != before.Letter || tgt.GroupText != before.GroupText || tgt.Tomorrow != before.Tomorrow || tgt.Empty != before.Empty || tgt.AutoSync != before.AutoSync {
		t.Errorf("undo target lost fields: %+v", tgt)
	}
}

func TestBirthdayAIAutoSyncBackwardCompatibleAndNormalization(t *testing.T) {
	tool, ok := ai.Lookup("siapkan_pengaturan_ulang_tahun")
	if !ok {
		t.Fatal("siapkan_pengaturan_ulang_tahun not registered")
	}
	req, _ := tool.Schema["required"].([]string)
	for _, r := range req {
		if r == "auto_sync" {
			t.Fatal("auto_sync must be optional to preserve legacy MCP contract")
		}
	}
	props, _ := tool.Schema["properties"].(map[string]any)
	if _, ok := props["auto_sync"]; !ok {
		t.Fatal("auto_sync missing from MCP schema properties")
	}

	// Legacy draft without autoSync field must unmarshal cleanly with AutoSync=false.
	legacyBefore := map[string]any{"enabled": false, "tomorrow": true, "empty": true, "time": "07:10", "followUp": "", "letter": "Halo {nama}", "groupText": "{daftar}", "source": "sheets"}
	legacyAfter := map[string]any{"enabled": true, "tomorrow": true, "empty": true, "time": "07:10", "followUp": "", "letter": "Halo {nama}", "groupText": "{daftar}", "source": "sheets"}
	legacy := aiSettingsDraft{Domain: "birthday", Before: map[string]any{"pengaturan": legacyBefore}, After: map[string]any{"pengaturan": legacyAfter}}
	fp, err := aiSettingsForwardPlan(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if exp, _ := fp.Expected.(api.BirthdaySettings); exp.AutoSync {
		t.Errorf("legacy before autoSync = true, want false")
	}
	if tgt, _ := fp.Target.(api.BirthdaySettings); tgt.AutoSync || !tgt.Enabled {
		t.Errorf("legacy target = %+v", tgt)
	}

	// birthdayMutableEqual must detect AutoSync changes for optimistic concurrency & undo.
	a := api.BirthdaySettings{Enabled: true, Time: "07:10", Letter: "Halo {nama}", GroupText: "{daftar}", AutoSync: false}
	b := a
	b.AutoSync = true
	if birthdayMutableEqual(a, b) {
		t.Fatal("birthdayMutableEqual ignored AutoSync difference")
	}
}

func TestWATemplatePlanForwardAndUndo(t *testing.T) {
	before := aiWASettings{DisplayName: "Bot Mediatek", Greeting: "Halo", Language: "id",
		Templates: map[string]string{"reminder": "{greeting}\n{taami}\n{body}"}}
	after := aiWASettings{DisplayName: "Bot Medtek", Greeting: "Halo Medtek", Language: "en",
		Templates: map[string]string{"reminder": "{greeting}\n{judul}\n{body}", "ping": "{body}"}}
	// A typo in a placeholder is caught before it ever reaches a group.
	if err := aiValidateWATemplateTokens(before.Templates); err == nil {
		t.Fatal("accepted unknown token {taami}")
	}
	if err := aiValidateWATemplateTokens(after.Templates); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"{judul}", "{tenggat}", "{sisa}", "{pj}", "{space}", "{tautan}", "{title}", "{name}", "{greeting}", "{body}"} {
		if err := aiValidateWATemplateTokens(map[string]string{"reminder": token}); err != nil {
			t.Errorf("token %s rejected: %v", token, err)
		}
	}
	// Ordinary braces in text are not placeholders.
	if err := aiValidateWATemplateTokens(map[string]string{"reminder": "{body} (biaya {±} 0)"}); err != nil {
		t.Errorf("ordinary brace text rejected: %v", err)
	}

	payload := aiSettingsDraft{Domain: "whatsapp_template", WA: &after,
		Before: map[string]any{"template": before}, After: map[string]any{"template": after}}
	f, err := aiSettingsForwardPlan(payload)
	if err != nil {
		t.Fatal(err)
	}
	if exp, _ := f.Expected.(aiWASettings); exp.DisplayName != before.DisplayName || exp.Language != before.Language {
		t.Errorf("forward expected = %+v", exp)
	}
	if tgt, _ := f.Target.(aiWASettings); tgt.DisplayName != after.DisplayName || tgt.Templates["ping"] != "{body}" {
		t.Errorf("forward target = %+v", tgt)
	}
	u, err := aiSettingsUndoPlan(payload)
	if err != nil {
		t.Fatal(err)
	}
	if exp, _ := u.Expected.(aiWASettings); exp.DisplayName != after.DisplayName {
		t.Errorf("undo expected = %+v", exp)
	}
	if tgt, _ := u.Target.(aiWASettings); tgt.DisplayName != before.DisplayName || tgt.Templates["reminder"] != before.Templates["reminder"] {
		t.Errorf("undo target = %+v", tgt)
	}
}

func TestWASettingsValidationAndSafeProjection(t *testing.T) {
	// The WhatsApp validation rules stay the ones the app uses.
	ok := aiWASettings{DisplayName: "Bot", Greeting: "Halo", Language: "id", Templates: map[string]string{"reminder": "{greeting}\n{body}"}}
	req := ok.request()
	if err := validateWA(&req); err != nil {
		t.Fatal(err)
	}
	bad := aiWASettings{DisplayName: "Bot", Language: "id", Templates: map[string]string{"reminder": "tanpa isi"}}
	req = bad.request()
	if err := validateWA(&req); err == nil {
		t.Fatal("accepted template without {body}")
	}
	badKey := aiWASettings{DisplayName: "Bot", Language: "id", Templates: map[string]string{"unknown": "{body}"}}
	req = badKey.request()
	if err := validateWA(&req); err == nil {
		t.Fatal("accepted unknown template key")
	}
	// The AI projection carries only name, greeting, language and templates.
	conn := api.WAConnection{ID: id.New(), DisplayName: "Bot", Greeting: "Halo", Language: "id", AccountJID: "628123@s.whatsapp.net",
		Status: "connected", LastError: "koneksi putus", Templates: map[string]string{"reply": "{body}"}}
	got := aiWASettingsOf(conn)
	blob, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	s := string(blob)
	for _, leaked := range []string{"accountJid", "status", "lastError", "628123", "koneksi putus"} {
		if contains(s, leaked) {
			t.Errorf("WA projection leaks %s: %s", leaked, s)
		}
	}
}

func TestWASettingsDiff(t *testing.T) {
	before := aiWASettings{DisplayName: "Bot A", Greeting: "Halo", Language: "id", Templates: map[string]string{"reminder": "{body}"}}
	after := before
	after.DisplayName = "Bot B"
	after.Templates = map[string]string{"reminder": "{judul}\n{body}"}
	lines := aiSettingsWADiff("Contoh", before, after)
	if len(lines) != 3 {
		t.Fatalf("diff lines = %d, want 3", len(lines))
	}
	if same := aiSettingsWADiff("Contoh", before, before); len(same) != 2 {
		t.Fatalf("unchanged diff lines = %d, want 2", len(same))
	}
}

func TestWAMergeDoesNotAliasBeforeTemplates(t *testing.T) {
	before := aiWASettings{DisplayName: "Bot A", Greeting: "Halo", Language: "id",
		Templates: map[string]string{"reminder": "{body}"}}
	after := aiMergeWASettings(before, nil, nil, nil, map[string]string{"ping": "{judul}\n{body}"})
	if before.Templates["ping"] != "" {
		t.Fatalf("merge mutated before.Templates: %+v", before.Templates)
	}
	if len(before.Templates) != 1 || before.Templates["reminder"] != "{body}" {
		t.Fatalf("before.Templates changed: %+v", before.Templates)
	}
	if after.Templates["reminder"] != "{body}" || after.Templates["ping"] != "{judul}\n{body}" {
		t.Fatalf("after.Templates = %+v", after.Templates)
	}
	// A template-only change must show up in the diff, not as "Tidak ada perubahan".
	lines := aiSettingsWADiff("Contoh", before, after)
	if len(lines) != 2 || lines[1].Text != "Templat ping" {
		t.Fatalf("diff = %+v", lines)
	}
	// The payload keeps Before as the old templates; undo restores them.
	payload := aiSettingsDraft{Domain: "whatsapp_template", WA: &after,
		Before: map[string]any{"template": before}, After: map[string]any{"template": after}}
	blob, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	var back aiSettingsDraft
	if err := json.Unmarshal(blob, &back); err != nil {
		t.Fatal(err)
	}
	f, err := aiSettingsForwardPlan(back)
	if err != nil {
		t.Fatal(err)
	}
	if exp, _ := f.Expected.(aiWASettings); !reflect.DeepEqual(exp, aiNormWASettings(before)) {
		t.Fatalf("forward expected = %+v", exp)
	}
	if tgt, _ := f.Target.(aiWASettings); tgt.Templates["ping"] != "{judul}\n{body}" || tgt.Templates["reminder"] != "{body}" {
		t.Fatalf("forward target = %+v", tgt)
	}
	u, err := aiSettingsUndoPlan(back)
	if err != nil {
		t.Fatal(err)
	}
	if exp, _ := u.Expected.(aiWASettings); exp.Templates["ping"] != "{judul}\n{body}" {
		t.Fatalf("undo expected = %+v", exp)
	}
	if tgt, _ := u.Target.(aiWASettings); tgt.Templates["ping"] != "" || tgt.Templates["reminder"] != "{body}" {
		t.Fatalf("undo target = %+v", tgt)
	}
}

func TestWAPlanNormalizesNilAndEmptyTemplates(t *testing.T) {
	// A nil map from JSON and an empty map from the store are the same state.
	nilT := aiWASettings{DisplayName: "Bot A", Language: "id"}
	emptyT := aiWASettings{DisplayName: "Bot A", Language: "id", Templates: map[string]string{}}
	payload := aiSettingsDraft{Domain: "whatsapp_template",
		Before: map[string]any{"template": nilT}, After: map[string]any{"template": emptyT},
		WA: &emptyT}
	for _, plan := range []struct {
		name string
		fn   func(aiSettingsDraft) (aiSettingsPlan, error)
	}{{"forward", aiSettingsForwardPlan}, {"undo", aiSettingsUndoPlan}} {
		p, err := plan.fn(payload)
		if err != nil {
			t.Fatalf("%s: %v", plan.name, err)
		}
		exp, ok := p.Expected.(aiWASettings)
		if !ok || exp.Templates == nil || !reflect.DeepEqual(exp, aiNormWASettings(emptyT)) {
			t.Fatalf("%s expected = %+v", plan.name, p.Expected)
		}
		tgt, ok := p.Target.(aiWASettings)
		if !ok || tgt.Templates == nil || !reflect.DeepEqual(tgt, aiNormWASettings(emptyT)) {
			t.Fatalf("%s target = %+v", plan.name, p.Target)
		}
		if !reflect.DeepEqual(exp, tgt) {
			t.Fatalf("%s: nil and empty templates should compare equal", plan.name)
		}
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
