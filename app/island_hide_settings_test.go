//go:build !js

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/appui"
)

// #127: Pengaturan › Notifikasi dan pulau Ace chooses how Ace hides
// between notices, while it stays on screen; the choice is saved.
func TestIslandHideSetting(t *testing.T) {
	prefs, _ := loadDevicePreferences(nil)
	d := &desktopDevice{root: t.TempDir(), prefs: prefs}
	d.island = &islandPresenter{d: d}
	d.notificationPrefs.Store(prefs)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).Fill().Children(func() { appui.SettingsBlock(c, func() { d.islandHideSettings(c) }) })
	}, 900, 1600)
	tt.Frame()
	for _, want := range []string{"Saat disembunyikan", "Mata Ace mengintip", "Garis tipis", "Tidak disembunyikan"} {
		if _, ok := tt.Find(want); !ok {
			t.Fatalf("no %q in %q", want, tt.Texts())
		}
	}
	tt.Click("Garis tipis")
	tt.Frame()
	if d.prefs.IslandHide != "garis" {
		t.Fatalf("hide %q", d.prefs.IslandHide)
	}
	if saved, _ := loadDevicePreferences(readPrefs(t, d)); saved.IslandHide != "garis" {
		t.Errorf("saved %q", saved.IslandHide)
	}
	// Ace not kept on screen: nothing to hide.
	d.prefs.IslandAlwaysOn = false
	tt.Frame()
	if _, ok := tt.Find("Saat disembunyikan"); ok {
		t.Error("shown without Selalu tampil")
	}
}

func readPrefs(t *testing.T, d *desktopDevice) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(d.root, "preferences.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}
