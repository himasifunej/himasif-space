package appui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

var testTime = time.Date(2026, 11, 11, 9, 30, 0, 0, homeLoc())

// devicePageForTest is a device page drawn with the rows' helpers, as the
// desktop's Perangkat page is.
func devicePageForTest(island, sound *bool, toggled *int) func(*ui.Context) {
	return func(c *ui.Context) {
		nav := []SettingsNavItem{{Title: "Pulau Ace", Icon: "spark", Status: "Kaca"}, {Title: "Suara bel", Icon: "play", Status: "45%"}}
		SettingsLayout(c, "Notifikasi dan pulau Ace", "Laptop ini.", nav, func() { SettingsSaved(c, testTime) }, func() {
			SettingSection(c, "Pulau Ace", "Ace di atas tengah layar.", func() {
				SettingPreview(c, 120, func() { ui.Text(c, "Pratinjau") })
				if SettingSwitch(c, "Tampilkan pulau Ace", "Saat mati, kabar muncul sebagai toast Windows.", island) {
					*toggled++
				}
				SettingRow(c, "Kurangi gerak", "Ikut pengaturan animasi Windows.", func() { Segmented(c, "Kurangi gerak", []string{"Ikut Windows", "Kurangi"}, 0) })
			})
			SettingSection(c, "Suara bel", "", func() {
				SettingSwitch(c, "Suara bel", "Bunyi saat pengingat dan ping masuk.", sound)
				SettingRow(c, "Bunyi bel", "Bel bawaan Space", func() { SettingButton(c, "Ganti…", "upload") })
			})
		})
	}
}

// The device page's search keeps the sections and rows that hold every
// word typed, and says so when none does; a switch reports its change.
func TestSettingsRowsSearchAndSwitch(t *testing.T) {
	settingsPage.query, settingsPage.words = "", nil
	island, sound, toggled := true, true, 0
	tt := ui.NewTester(devicePageForTest(&island, &sound, &toggled), 1400, 900)
	tt.Frame()
	for _, s := range []string{"Pulau Ace", "Pratinjau", "Kurangi gerak", "Bunyi bel", "Tersimpan · 09.30"} {
		if !tt.HasText(s) {
			t.Fatalf("no %q in %q", s, tt.Texts())
		}
	}
	if err := tt.Click("Tampilkan pulau Ace"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if island || toggled != 1 {
		t.Fatalf("switch: pulau Ace %v, toggled %d", island, toggled)
	}

	settingsPage.query = "bunyi"
	tt.Frame()
	if !tt.HasText("Bunyi bel") || tt.HasText("Kurangi gerak") || tt.HasText("Pratinjau") || tt.HasText("Tampilkan pulau Ace") {
		t.Fatalf("search bunyi: %q", tt.Texts())
	}
	settingsPage.query = "pulau"
	tt.Frame()
	if !tt.HasText("Tampilkan pulau Ace") || !tt.HasText("Kurangi gerak") || tt.HasText("Bunyi bel") {
		t.Fatalf("search pulau Ace (a section's title shows all its rows): %q", tt.Texts())
	}
	settingsPage.query = "zzqx"
	tt.Frame()
	if !tt.HasText(`Tidak ada pengaturan yang cocok dengan "zzqx".`) {
		t.Fatalf("no empty state: %q", tt.Texts())
	}
	if err := tt.Click("Hapus pencarian"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if settingsPage.query != "" || !tt.HasText("Bunyi bel") {
		t.Fatalf("clearing the search: %q", settingsPage.query)
	}
}

// Design 10: SettingSwitch must align flush-right across wide cards (no 40%
// dead whitespace after the 600px label column).
func TestSettingSwitchRightAligned(t *testing.T) {
	settingsPage.query, settingsPage.words = "", nil
	on := false
	const width = 1100
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(spaceTheme(true, "sand", false))
		SettingsBlock(c, func() {
			ui.Column(c).FillWidth().Padding(20).Children(func() {
				SettingSection(c, "Jadwal pengingat", "Semua jam menggunakan WIB.", func() {
					SettingSwitch(c, "Pengingat otomatis", "Kirim pengingat ke grup WhatsApp Kaderisasi.", &on)
				})
			})
		})
	}, width, 400)
	tt.Frame()
	labelRect, ok1 := tt.Find("Pengingat otomatis")
	if !ok1 {
		t.Fatal("label not found")
	}
	// The switch's accessible label is also "Pengingat otomatis"; check the switch
	// control sits far to the right of the card (> 900 px in an 1100 px viewport),
	// not clustered at ~620 px.
	// Find all matching rects by clicking near right edge (width - 56, labelRect.Y + labelRect.H/2).
	clickX := float32(width - 56)
	clickY := labelRect.Y + labelRect.H/2
	tt.ClickAt(clickX, clickY)
	tt.Frame()
	if !on {
		t.Fatalf("switch was not flush-right at x=%v (label=%+v); click did not toggle it", clickX, labelRect)
	}
}
