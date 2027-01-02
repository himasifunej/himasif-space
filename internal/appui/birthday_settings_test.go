package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/birthday"
	"github.com/himasifunej/himasif-space/internal/id"
)

func TestBirthdaySettingsDraft(t *testing.T) {
	s := birthday.Defaults()
	f := birthdayDraftFrom(s)
	f.clock, f.followUp = "8.05", "14.30"
	f.letter, f.group = "Hai [Nama] 🎉", "Hari ini\n[Daftar]"
	s.Source = "space"
	s.Managers = []id.ID{id.Nil}
	got, msg := f.settings(s)
	if msg != "" || got.Time != "08:05" || got.FollowUp != "14:30" || got.Letter != "Hai {nama} 🎉" || got.GroupText != "Hari ini\n{daftar}" || got.Source != "space" || len(got.Managers) != 1 {
		t.Fatalf("settings = %+v, %s", got, msg)
	}
	f.letter, f.group, f.followUp = " ", "", ""
	got, msg = f.settings(got)
	if msg != "" || got.FollowUp != "" || got.Letter != s.Letter || got.GroupText != s.GroupText {
		t.Fatal("failed to restore defaults or clear follow-up")
	}
	for _, invalid := range []func(*birthdaySettingsDraft){
		func(d *birthdaySettingsDraft) { d.clock = "24:00" },
		func(d *birthdaySettingsDraft) { d.followUp = "13:60" },
		func(d *birthdaySettingsDraft) { d.followUp = "07.10" },
		func(d *birthdaySettingsDraft) { d.group = "Hai [Nama]" },
		func(d *birthdaySettingsDraft) { d.letter = "Hai [Daftar]" },
	} {
		draft := birthdayDraftFrom(s)
		invalid(&draft)
		if _, msg := draft.settings(s); msg == "" {
			t.Errorf("accepted invalid draft %+v", draft)
		}
	}
}

func TestBirthdaySettingsView(t *testing.T) {
	a := New(nil, nil, func(fn func()) { fn() })
	d := api.BirthdayDashboard{Settings: birthday.Defaults(), CanEdit: true}
	d.Settings.Letter = "Halo {nama}!"
	var actions []api.BirthdayAction
	render := func(c *ui.Context) {
		c.SetTheme(spaceTheme(true, "sand", false))
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			birthdaySettingsRenderer(a, c, d, func(action api.BirthdayAction) { actions = append(actions, action) })
		})
	}
	tt := ui.NewTester(render, 380, 2600)
	if !tt.HasText("Halo Rani!") || !tt.HasText("Mulai pengingat ulang tahun") || len(actions) != 0 {
		t.Fatalf("initial view: %q", tt.Texts())
	}
	if err := tt.Click("Pengingat otomatis"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 0 {
		t.Fatal("toggle submitted before save")
	}
	if err := tt.Click("Simpan pengaturan"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Action != "settings" || actions[0].Settings == nil || !actions[0].Settings.Enabled || actions[0].Settings.Letter != d.Settings.Letter || d.Settings.Enabled {
		t.Fatalf("unexpected save: %+v", actions)
	}
	d.CanEdit = false
	readOnly := ui.NewTester(render, 380, 600)
	if _, ok := readOnly.Find("Simpan pengaturan"); ok || a.birthdaySettingsState != nil {
		t.Fatal("editor still accessible after losing permission")
	}
}

// Design 10: Sinkronisasi Google Sheets section + Sinkron otomatis Google Sheets
// switch appears only when source=="sheets", updates AutoSync on save, and hides
// when source=="space".
func TestBirthdayAutoSyncToggle(t *testing.T) {
	a := New(nil, nil, func(fn func()) { fn() })
	d := api.BirthdayDashboard{Settings: birthday.Defaults(), CanEdit: true}
	d.Settings.Source = "sheets"
	d.Settings.AutoSync = false
	var actions []api.BirthdayAction
	render := func(c *ui.Context) {
		c.SetTheme(spaceTheme(true, "sand", false))
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			birthdaySettingsRenderer(a, c, d, func(action api.BirthdayAction) { actions = append(actions, action) })
		})
	}
	tt := ui.NewTester(render, 1200, 2600)
	tt.Frame()
	if !tt.HasText("Sinkronisasi Google Sheets") || !tt.HasText("Sinkron otomatis Google Sheets") {
		t.Fatalf("missing Google Sheets sync section: %q", tt.Texts())
	}
	if !tt.HasText("Mode saat ini: Hanya beri tahu — perubahan baru di Google Sheets tampil sebagai banner di tab Data tanpa mengubah data Space otomatis.") {
		t.Fatalf("missing manual mode note: %q", tt.Texts())
	}
	if err := tt.Click("Sinkron otomatis Google Sheets"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Mode saat ini: Sinkron otomatis — Space memperbarui data harian selama perubahan di Google Sheets valid.") {
		t.Fatalf("mode note did not update to autoSync: %q", tt.Texts())
	}
	if err := tt.Click("Simpan pengaturan"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Action != "settings" || actions[0].Settings == nil || !actions[0].Settings.AutoSync {
		t.Fatalf("AutoSync not saved in settings action: %+v", actions)
	}

	// When source=="space", the Google Sheets sync section is hidden and AutoSync stays false.
	d.Settings.Source = "space"
	a.birthdaySettingsState = nil
	ttSpace := ui.NewTester(render, 1200, 2600)
	ttSpace.Frame()
	if ttSpace.HasText("Sinkronisasi Google Sheets") || ttSpace.HasText("Sinkron otomatis Google Sheets") {
		t.Fatalf("Google Sheets sync section shown for source=space: %q", ttSpace.Texts())
	}
}
