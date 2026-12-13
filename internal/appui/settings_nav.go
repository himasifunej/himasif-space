package appui

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

type settingsEntry struct{ key, label, detail, icon string }
type settingsGroup struct {
	title   string
	entries []settingsEntry
}

// settingsGroups is the navigation of canvas A: the account, this device,
// then the selected division. Keys stay the tab names other pages link to.
func (a *App) settingsGroups() []settingsGroup {
	division := "Divisi"
	if sp := a.settingsSpace(); sp != nil {
		division = "Divisi " + sp.Name
		if strings.HasPrefix(strings.ToLower(sp.Name), "divisi") {
			division = sp.Name
		}
		// Medhum is a shared flow of Humas and Mediatek, not a division.
		if sp.Kind == api.SpaceShared {
			division = "Space " + sp.Name + " (bersama)"
		}
	}
	account := []settingsEntry{{"Akun", "Akun dan aplikasi", "Nama, email, kata sandi, keluar", "user"}}
	account = append(account, settingsEntry{"Integrasi", "Hubungkan AI", "Muse, Claude, ChatGPT: koneksi, izin, dan riwayatnya", "spark"})
	if a.isMonitor() {
		account = append(account, settingsEntry{"Ringkasan mingguan", "Ringkasan mingguan BPH", "Senin 07.00, WhatsApp atau email", "eye"})
	}
	himasif := []settingsEntry{{"Pengetahuan", "Pengetahuan HIMASIF", "Divisi, aturan, istilah; dibaca AI", "book"}}
	if a.canReadAINeeds() {
		himasif = append(himasif, settingsEntry{"Kebutuhan AI", "Kebutuhan AI", "Yang diminta lewat AI tapi belum ada", "spark"})
	}
	groups := []settingsGroup{
		{"Akun", account},
		{"HIMASIF", himasif},
		{"Perangkat ini", []settingsEntry{
			{"Perangkat", "Notifikasi dan pulau Ace", "Pulau Ace, toast, bel, aplikasi desktop", "bell"},
			{"Tampilan", "Tampilan dan tema", "Tema, palet, aksen, warna board", "palette"},
			{"Sinkronisasi", "Sinkronisasi perangkat", "Antrean perubahan di perangkat ini", "refresh"},
		}},
		{division, []settingsEntry{
			{"Space", "Identitas space", "Jenis, akses, dan logo divisi", "grid"},
			{"WhatsApp", "WhatsApp divisi", "Kode !link, perangkat bot, grup", "whatsapp"},
			{"Pengingat", "Pengingat dan ping", "Jadwal pengingat bawaan, kirim ping", "clock"},
			{"Command", "Perintah bot", "Pemicu dan template balasan", "terminal"},
			{"Aktivitas", "Aktivitas WhatsApp", "Antrean dan status pengiriman", "message"},
			{"Status layanan", "Status layanan", "API, bot, penjadwal, sumber", "shield"},
			{"Darurat", "Pusat darurat", "Sheet Google saat server mati", "archive"},
		}},
		{"Tentang", []settingsEntry{
			{"Tentang", "Tentang Space", "Versi dan riwayat perubahan", "book"},
		}},
	}
	// Evaluasi SOP is hidden from the menus until a policy is on (PRD
	// EVA-11); whoever may turn one on finds it here.
	if a.sopConfigurable() {
		last := len(groups) - 1
		groups = append(groups[:last:last], settingsGroup{"Evaluasi", []settingsEntry{{"Evaluasi SOP", "Evaluasi SOP", "Kebijakan SOP Humas dan Mediatek", "shield"}}}, groups[last])
	}
	return groups
}

// settingsDivisionTabs are the pages under "Divisi …", set per Space.
var settingsDivisionTabs = []string{"Space", "WhatsApp", "Pengingat", "Command", "Aktivitas"}

// settingsSpace is the Space the "Divisi …" pages are about: the one
// open, else the one opened last, else the first division the person
// manages (a kadiv has one), else their first division (audit F10).
func (a *App) settingsSpace() *api.Space {
	if sp := a.selectedSpace(); sp != nil {
		return sp
	}
	spaces := a.access.spaces
	for i := range spaces {
		if spaces[i].ID == a.access.lastSpace && a.access.lastSpace != id.Nil {
			return &spaces[i]
		}
	}
	manages := func(s api.Space) bool {
		for _, r := range s.Roles {
			if slices.Contains(r.Capabilities, api.CapWhatsAppManage) || slices.Contains(r.Capabilities, api.CapTasksManage) {
				return true
			}
		}
		return false
	}
	for _, pick := range []func(api.Space) bool{
		func(s api.Space) bool { return s.Kind != api.SpaceShared && manages(s) },
		func(s api.Space) bool { return s.Kind != api.SpaceShared },
	} {
		for i := range spaces {
			if pick(spaces[i]) {
				return &spaces[i]
			}
		}
	}
	return nil
}

func (a *App) settings(c *ui.Context, r *ui.Route) {
	r.Title("Pengaturan")
	t := c.Theme()
	// The "Divisi …" pages open on the division the menu names, not on
	// "Pilih Space".
	if slices.Contains(settingsDivisionTabs, a.chrome.settingsTab) && a.selectedSpace() == nil {
		if sp := a.settingsSpace(); sp != nil {
			tab := a.chrome.tab
			a.selectSpace(sp.ID)
			a.chrome.tab = tab
		}
	}
	// Whether Kebutuhan AI is offered depends on the knowledge page's
	// canEdit (BPH and kadiv): load it once with the settings.
	if st := &a.knowledge; !st.loaded && !st.loading && st.err == "" {
		a.runKnowledge(nil)
	}
	groups := a.settingsGroups()
	content := func() {
		switch a.chrome.settingsTab {
		case "Sinkronisasi":
			a.offlineView(c)
		case "Darurat":
			a.emergencyView(c)
		case "Tampilan":
			a.appearanceSettings(c)
		case "Status layanan":
			a.operationsView(c)
		case "Perangkat":
			if a.DeviceSettings != nil {
				a.DeviceSettings(c)
			} else {
				settingsBody(c, "Notifikasi dan pulau Ace", "Pengaturan ini hanya untuk perangkat ini.", func() {
					pageNotice(c, "monitor", "Tersedia di aplikasi desktop", "Pulau Ace, toast, dan bel diatur pada aplikasi Space untuk Windows. Di browser, notifikasi mengikuti izin browser.")
				})
			}
		case "Akun":
			a.accountPage(c)
		case "Integrasi":
			a.integrationsSettings(c)
		case "Pengetahuan":
			a.knowledgeSettings(c)
		case "Kebutuhan AI":
			a.aiNeedsSettings(c)
		case "Pengingat":
			a.notificationSettings(c)
		case "Command":
			a.commandSettings(c)
		case "Aktivitas":
			a.whatsappActivity(c)
		case "Tentang":
			a.changelogSettings(c)
		case "Kredit":
			a.kreditSettings(c)
		case "Ringkasan mingguan":
			a.monitorDigestSettings(c)
		case "Evaluasi SOP":
			a.sopSettings(c)
		case "Space":
			sp := a.selectedSpace()
			a.spaceSettings(c, sp != nil && sp.Kind == api.SpaceShared)
		default:
			a.whatsappSettings(c)
		}
	}
	w, _ := viewSize(c)
	if w >= 900 {
		ui.Row(c).Fill().MinWidth(0).Children(func() {
			ui.Scroll(c.Key("settings-navigation")).Width(248).Shrink(0).FillHeight().Background(t.Surface).BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Label("Tab pengaturan").Children(func() {
				ui.Column(c).FillWidth().Padding(16, 12).Gap(2).Children(func() {
					// The top bar already says Pengaturan: the column starts
					// with the search over every page.
					if a.settingsFinder(c) {
						return
					}
					for _, g := range groups {
						muted(c.Key("g"+g.title), strings.ToUpper(g.title)).FontSize(10).Padding(12, 8, 6, 8).MaxLines(1)
						for _, e := range g.entries {
							// Kredit opens from Tentang, which stays lit.
							on := a.chrome.settingsTab == e.key || a.chrome.settingsTab == "Kredit" && e.key == "Tentang"
							if spaceButton(c.Key(e.key), e.label, e.icon, on).FillWidth().Clicked() {
								a.chrome.settingsTab = e.key
							}
						}
					}
				})
			})
			ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).FillHeight().Children(content)
		})
		return
	}
	if a.chrome.settingsDetail {
		ui.Column(c).Fill().MinWidth(0).Children(func() {
			ui.Row(c.Key("settings-back")).FillWidth().Shrink(0).Padding(6, 10).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
				if spaceButton(c, "Semua pengaturan", "left", false).Clicked() {
					a.chrome.settingsDetail = false
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).FillWidth().Children(content)
		})
		return
	}
	ui.Scroll(c).Fill().Label("Isi pengaturan").Children(func() {
		ui.Column(c).FillWidth().MinWidth(0).MaxWidth(1000).Padding(20, 16).Gap(20).Children(func() {
			if a.settingsFinder(c) {
				return
			}
			a.settingsList(c, groups)
		})
	})
}

// settingsList is the grouped list of settings pages of a narrow window.
func (a *App) settingsList(c *ui.Context, groups []settingsGroup) {
	t := c.Theme()
	for _, g := range groups {
		ui.Column(c.Key("g" + g.title)).FillWidth().Gap(8).Children(func() {
			muted(c, strings.ToUpper(g.title)).FontSize(10).Padding(0, 4)
			ui.Column(c).FillWidth().Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
				for i, e := range g.entries {
					b := ui.ButtonBase(c.Key(e.key)).Label(e.label).FillWidth().Row().Gap(12).Padding(12, 14).AlignItems(ui.Center)
					if i > 0 {
						b.BorderWidth(1, 0, 0, 0).BorderColor(t.Border)
					}
					if b.Hovered() {
						b.Background(t.SurfaceHover)
					}
					b.FocusRing(b.FocusVisible()).Children(func() {
						ui.Icon(c, spaceIcon(e.icon)).Size(18, 18).TextColor(t.TextMuted).Shrink(0)
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, e.label).MaxLines(1)
							muted(c, e.detail).FontSize(11).MaxLines(1)
						})
						ui.Icon(c, spaceIcon("chevron")).Size(16, 16).TextColor(t.TextMuted).Shrink(0)
					})
					if b.Clicked() {
						a.chrome.settingsTab = e.key
						a.chrome.settingsDetail = true
					}
				}
			})
		})
	}
}
