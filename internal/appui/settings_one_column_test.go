package appui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The owner's 1.0.1 report: Notifikasi dan Dynamic Island opened a second
// column beside the settings navigation, with only "Notifikasi browser"
// and "Aplikasi desktop" in it. The navigation picks the page; every page
// stacks its sections under its title, with no column of its own, from a
// laptop to a phone.
func TestSettingsPagesStackTheirSections(t *testing.T) {
	tabs := []string{"Akun", "Perangkat", "Tampilan", "Sinkronisasi", "Space", "WhatsApp", "Pengingat", "Command", "Aktivitas", "Status layanan", "Darurat", "Tentang"}
	for _, size := range [][2]int{{1440, 900}, {1024, 768}, {390, 844}} {
		for _, tab := range tabs {
			name := fmt.Sprintf("%dx%d/%s", size[0], size[1], tab)
			h := redesignHarness(t)
			h.tt.SetSize(size[0], size[1])
			// The web app's Perangkat page, the one that had the column.
			h.app.DeviceSettings = (&BrowserNotifications{Permission: func() string { return BrowserPermissionDefault }}).View
			h.app.chrome.settingsDetail = true
			settingsPage.outline = nil // only this page's sections
			h.openSettings(tab)
			h.tt.Frame()
			if _, ok := h.tt.Find("Bagian pengaturan"); ok {
				t.Errorf("%s: the page still has a column of sections", name)
			}
			if len(settingsPage.outline) > 1 {
				t.Errorf("%s: more than one page drawn: %q", name, settingsPage.outline)
			}
			var page string
			for p := range settingsPage.outline {
				page = p
			}
			sections := settingsPage.outline[page]
			count := map[string]int{}
			for _, s := range h.tt.Texts() {
				count[s]++
			}
			var left, top float32 = -1, -1
			for _, s := range sections {
				r, ok := h.tt.Find(s)
				if !ok {
					t.Errorf("%s: no heading %q in %q", name, s, h.tt.Texts())
					continue
				}
				if count[s] > 1 {
					continue // the same words elsewhere ("Space" in the sidebar)
				}
				// One column: every heading starts at the same left, each
				// under the one before.
				if left >= 0 && (r.X != left || r.Y <= top) {
					t.Errorf("%s: %q at %+v, not under the heading before (x %v, y %v)", name, s, r, left, top)
				}
				left, top = r.X, r.Y
			}
			if tab == "Perangkat" {
				if page != "Notifikasi dan Dynamic Island" || len(sections) != 2 || sections[0] != "Notifikasi browser" || sections[1] != "Aplikasi desktop" {
					t.Errorf("%s: page %q, sections %q", name, page, sections)
				}
				// Two sections are not a long page: no jump row either.
				if _, ok := h.tt.Find("Langsung ke bagian"); ok {
					t.Errorf("%s: a jump row over two sections", name)
				}
			}
			if size[0] == 1440 {
				captureNativeUI(t, h, "pengaturan-"+tab)
			}
		}
	}
}

// A long page starts with a row of its sections; a click scrolls to one
// and outlines it, and a search keeps finding a section, which opens its
// page scrolled to it.
func TestSettingsJumpRowAndSearch(t *testing.T) {
	settingsPage.query, settingsPage.words, settingsPage.outline = "", nil, nil
	titles := []string{"Dynamic Island", "Ace", "Notifikasi Windows", "Suara bel", "Pembaruan aplikasi"}
	view := func(c *ui.Context) {
		var nav []SettingsNavItem
		for _, s := range titles {
			nav = append(nav, SettingsNavItem{Title: s, Icon: "bell"})
		}
		SettingsLayout(c, "Notifikasi dan Dynamic Island", "Laptop ini.", nav, nil, func() {
			for _, s := range titles {
				SettingSection(c, s, "", func() {
					for i := 0; i < 4; i++ {
						SettingRow(c, fmt.Sprintf("%s %d", s, i), "Baris yang cukup panjang untuk mengisi halaman.", func() {})
					}
				})
			}
		})
	}
	tt := ui.NewTester(view, 1440, 600)
	tt.Frame()
	if _, ok := tt.Find("Bagian pengaturan"); ok {
		t.Fatal("a column of sections beside the page")
	}
	jump, ok := tt.Find("Langsung ke bagian")
	if !ok {
		t.Fatalf("no jump row: %q", tt.Texts())
	}
	head, _ := tt.Find("Notifikasi dan Dynamic Island")
	first, _ := tt.Find("Dynamic Island")
	if jump.Y <= head.Y || jump.Y >= first.Y {
		t.Fatalf("the jump row at %+v is not between the title %+v and the first section %+v", jump, head, first)
	}
	if err := tt.Click("Ke bagian Pembaruan aplikasi"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if r, ok := tt.Find("Pembaruan aplikasi 0"); !ok || r.Y < 0 || r.Y > 600 {
		t.Fatalf("the click did not scroll to the section: %+v %v (reveal %+v)", r, ok, revealing)
	}
	revealing.title = ""

	// The search of Pengaturan finds a section of the device page (the
	// desktop's, as the Ctrl K index of this build has it) and opens the
	// page scrolled to it, with no column to pick it from.
	device := []string{"Dynamic Island", "Ace", "Notifikasi Windows", "Mulai bersama Windows", "Suara bel", "Pembaruan aplikasi"}
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		h := redesignHarness(t)
		h.tt.SetSize(size[0], size[1])
		h.app.DeviceSettings = func(c *ui.Context) {
			SettingsLayout(c, "Notifikasi dan Dynamic Island", "Laptop ini.", nil, nil, func() {
				for _, s := range device {
					SettingSection(c, s, "", func() {
						for i := 0; i < 4; i++ {
							SettingRow(c, fmt.Sprintf("%s %d", s, i), "Baris yang cukup panjang untuk mengisi halaman.", func() {})
						}
						if s == "Mulai bersama Windows" {
							SettingRow(c, "Jalankan saat masuk Windows", "", func() {})
						}
					})
				}
			})
		}
		if size[0] == 1440 {
			h.openSettings("Perangkat")
			h.tt.Frame()
			captureNativeUI(t, h, "pengaturan-perangkat-desktop-lompat")
		}
		h.openSettings("Akun")
		h.app.chrome.settingsDetail = false
		h.tt.Frame()
		h.app.chrome.settingsFind = "jalankan saat masuk"
		h.tt.Frame()
		h.click("Jalankan saat masuk Windows — Notifikasi dan Dynamic Island › Mulai bersama Windows")
		for i := 0; i < 4; i++ {
			h.tt.Advance(100 * time.Millisecond)
			h.tt.Frame()
		}
		if h.app.chrome.settingsTab != "Perangkat" || revealing.title != "Mulai bersama Windows" || !revealing.scrolled {
			t.Fatalf("%v: opened %q, reveal %+v", size, h.app.chrome.settingsTab, revealing)
		}
		// The section's box is scrolled into view: its first row shows.
		if r, ok := h.tt.Find("Mulai bersama Windows 0"); !ok || r.W == 0 || r.Y < 0 || r.Y+r.H > float32(size[1]) {
			t.Fatalf("%v: the section is not in view: %+v %v", size, r, ok)
		}
		if _, ok := h.tt.Find("Bagian pengaturan"); ok {
			t.Errorf("%v: a column of sections", size)
		}
		// Six sections make a long page: it starts with the jump row.
		if _, ok := h.tt.Find("Langsung ke bagian"); !ok {
			t.Errorf("%v: no jump row on the device page", size)
		}
		if size[0] == 1440 {
			captureNativeUI(t, h, "pengaturan-perangkat-desktop-cari")
		}
		revealing.title = ""
	}
}
