//go:build !js

package main

import (
	"encoding/json"
	"testing"
)

// A preferences.json from 0.4.4 keeps the island and the bell; the star
// mascot's keys are reported, for the file to be written without them.
func TestLoadDevicePreferencesDropsStarMascot(t *testing.T) {
	old := `{"islandEnabled":true,"islandStyle":"A","islandReplaceToast":false,"islandReduceMotion":true,"islandAlwaysOn":false,"autostart":true,"aceMode":"edge","aceName":"Bintang","mascot":"kucing.gif","audio":"bel.wav","volume":0.7,"sound":true,"X":120,"Y":340}`
	prefs, legacy := loadDevicePreferences([]byte(old))
	if !legacy {
		t.Fatal("the mascot's keys were not reported")
	}
	want := devicePreferences{IslandEnabled: true, IslandStyle: "A", IslandReduceMotion: true, IslandAnchor: .5, LyricsFetch: true, Autostart: true, Audio: "bel.wav", Volume: .7, Sound: true, QuietFrom: 22, QuietTo: 6, AceTired: true, AceTiredRatio: "2.5", AceTiredTop: 15, AceTiredHeavy: 2, AceTiredSleepy: 6}
	if prefs != want {
		t.Fatalf("prefs %+v, want %+v", prefs, want)
	}
	data, _ := json.Marshal(prefs)
	var raw map[string]any
	_ = json.Unmarshal(data, &raw)
	for _, k := range legacyDeviceKeys {
		if _, ok := raw[k]; ok {
			t.Errorf("saved file still has %q: %s", k, data)
		}
	}
	if _, legacy := loadDevicePreferences(data); legacy {
		t.Error("a file written by 0.4.5 is reported as legacy")
	}
}

// No file, or a broken one, gives the defaults: the island on, always
// shown, glass, replacing Windows' toasts; the bell on at 45%; Ace ikut
// capek on, 2,5× from 15.
func TestLoadDevicePreferencesDefaults(t *testing.T) {
	want := devicePreferences{IslandEnabled: true, IslandStyle: "C", IslandReplaceToast: true, IslandAlwaysOn: true, LyricsFetch: true, IslandAnchor: .5, Volume: .45, Sound: true, QuietFrom: 22, QuietTo: 6, AceTired: true, AceTiredRatio: "2.5", AceTiredTop: 15, AceTiredHeavy: 2, AceTiredSleepy: 6}
	for _, data := range []string{"", "{", `{"islandStyle":"Z","volume":4}`} {
		if prefs, legacy := loadDevicePreferences([]byte(data)); prefs != want || legacy {
			t.Errorf("%q: %+v legacy %v", data, prefs, legacy)
		}
	}
}

// #127: how Ace hides between notices is kept; unknown, it is the default
// (Ace's eyes peeking).
func TestLoadDevicePreferencesIslandHide(t *testing.T) {
	for data, want := range map[string]string{
		`{"islandHide":"garis"}`: "garis",
		`{"islandHide":"tidak"}`: "tidak",
		`{"islandHide":"intip"}`: "intip",
		`{"islandHide":"Z"}`:     "",
		`{}`:                     "",
	} {
		if prefs, _ := loadDevicePreferences([]byte(data)); prefs.IslandHide != want {
			t.Errorf("%s: %q, want %q", data, prefs.IslandHide, want)
		}
	}
}
