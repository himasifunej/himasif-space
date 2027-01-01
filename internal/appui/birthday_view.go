package appui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

func birthdayTime(value string) string {
	if value == "" {
		return "Belum ada"
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return t.In(timeutil.Zone("Asia/Jakarta")).Format("02/01/2006 15:04 WIB")
}

// birthdaySubTab renders one underline tab in the horizontal sub-tab bar
// (canvas fbee589a9457 Opsi A).
func birthdaySubTab(c *ui.Context, key, text, count string, on, phone bool) bool {
	t := c.Theme()
	padX := float32(12)
	fontSize := float32(14)
	h := float32(38)
	if phone {
		padX = 8
		fontSize = 12
		h = touchMin
	}
	b := ui.ButtonBase(c.Key("bday-tab-"+key)).Label(text).Row().AlignItems(ui.Center).Gap(6).Height(h).Padding(0, padX).Shrink(0).BorderWidth(0, 0, 2, 0).BorderColor(ui.RGBA(0, 0, 0, 0)).TextColor(t.TextMuted).Transition(motionState)
	if on {
		b.BorderColor(t.Accent).TextColor(t.Text)
	} else if b.Hovered() {
		b.TextColor(t.Text)
	}
	b.FocusRing(b.FocusVisible()).Children(func() {
		txt := ui.Text(c, text).FontSize(fontSize).MaxLines(1)
		if on {
			txt.FontWeight(600)
		} else {
			txt.FontWeight(500)
		}
		if count != "" && !phone {
			ui.Text(c, count).Font(FontMono).FontSize(12).TextColor(t.TextMuted).MaxLines(1)
		}
	})
	return b.Clicked() && !on
}

func (a *App) birthdayPage(c *ui.Context, phone bool) {
	s := a.birthday
	t := c.Theme()

	ui.Column(c.Key("bday-back")).Children(func() {
		if backLink(c, "Program Kerja").Clicked() {
			a.closeBirthdayPanel()
		}
	})
	if a.birthday != s {
		return
	}

	// Detail header card, uniform with prokerDetail (canvas fbee589a9457 Opsi A).
	ui.Row(c.Key("bday-head")).FillWidth().MinWidth(0).Wrap().AlignItems(ui.Center).Gap(14).Padding(16).Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Box(c).Size(40, 40).Radius(8).Background(accentSoft(t)).Border(1, t.Border).Center().Shrink(0).Children(func() {
			ui.Icon(c, spaceIcon("cake")).Size(20, 20).TextColor(t.Accent)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "Ulang Tahun").FontSize(20).Bold()
				prokerBadge(c, "Bawaan", t.Accent)
				if s.monitor {
					prokerBadge(c, "Hanya baca", t.TextMuted)
				}
			})
			muted(c, birthdaySummaryLine(s)).FontSize(12)
		})
		if !s.busy {
			a.birthdayReload(c)
		}
	})

	if s.monitor {
		ui.Row(c.Key("bday-ro-notice")).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(10).Padding(12, 16).Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
			ui.Icon(c, spaceIcon("lock")).Size(16, 16).TextColor(t.TextMuted).Shrink(0)
			muted(c, "Pemantauan Kaderisasi · Hanya baca. Nomor WhatsApp, isi Birthday Letter, dan konfirmasi ucapan hanya tersedia di Space Kaderisasi.").FontSize(13).Grow(1).MinWidth(0)
		})
	}
	if s.err != "" {
		pageNotice(c, "alert", "Belum berhasil", s.err)
	}
	if s.busy {
		muted(c, "Memproses…")
		return
	}
	if !s.loaded {
		return
	}

	d := s.data
	tabs := []string{"Ringkasan", "Kalender"}
	if d.CanEdit || d.CanManage {
		tabs = append(tabs, "Data")
	}
	tabs = append(tabs, "Riwayat")
	if d.CanManage {
		tabs = append(tabs, "PJ")
	}
	if d.CanEdit && birthdaySettingsRenderer != nil {
		tabs = append(tabs, "Pengaturan")
	}
	if !slices.Contains(tabs, s.tab) {
		s.tab = tabs[0]
	}

	tabGap := float32(6)
	if phone {
		tabGap = 2
	}
	ui.Row(c.Key("bday-subtabs")).FillWidth().MinWidth(0).Wrap().Gap(tabGap).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		for _, tab := range tabs {
			count := ""
			switch tab {
			case "Ringkasan":
				if rem := s.counts.today - s.counts.done; rem > 0 {
					count = fmt.Sprint(rem)
				}
			case "Data":
				if n := len(d.People); n > 0 {
					count = fmt.Sprint(n)
				}
			}
			if birthdaySubTab(c, tab, tab, count, s.tab == tab, phone) {
				s.tab, s.err, s.ask = tab, "", ""
				if tab == "PJ" && s.members == nil {
					a.birthdayMembers()
				}
			}
		}
	})

	switch s.tab {
	case "Riwayat":
		birthdayPanelBox(c, "bday-hist-box", func() {
			ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "Riwayat pengiriman").FontSize(16).Bold().Grow(1).MinWidth(0)
				muted(c, "Maksimal 30 terakhir").FontSize(12).Shrink(0)
			})
			muted(c, "Waktu mengikuti pembaruan status WhatsApp.").FontSize(12)
			if len(d.History) == 0 {
				muted(c, "Belum ada pengiriman dari Space.")
				return
			}
			for i, item := range d.History {
				kind := "Pengingat harian"
				if item.FollowUp {
					kind = "Pengingat susulan"
				}
				label := map[string]string{"queued": "Dalam antrean", "sending": "Sedang dikirim", "accepted": "Diterima bot", "delivered": "Terkirim", "read": "Dibaca", "failed": "Gagal", "cancelled": "Dibatalkan"}[item.Status]
				if label == "" {
					label = "Belum diketahui"
				}
				color := t.TextMuted
				switch item.Status {
				case "delivered", "read":
					color = t.Success
				case "failed":
					color = t.Danger
				}
				r := ui.Row(c.Key(fmt.Sprint("hist-", i))).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(12)
				if i > 0 {
					r.Padding(10, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(t.Border)
				}
				r.Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, kind).Bold()
						muted(c, birthdayTime(item.At)).FontSize(12)
					})
					prokerBadge(c, label, color)
				})
			}
		})
	case "Pengaturan":
		birthdaySettingsRenderer(a, c, d, a.birthdayRequest)
	case "PJ":
		birthdayPanelBox(c, "bday-pj-box", func() {
			a.birthdayPJ(c)
		})
	case "Data":
		birthdayPanelBox(c, "bday-data-box", func() {
			a.birthdayData(c)
		})
	case "Kalender":
		birthdayPanelBox(c, "bday-cal-box", func() {
			a.birthdayCalendar(c)
		})
	default:
		a.birthdaySummary(c, phone)
	}
}

func (a *App) birthdayReload(c *ui.Context) {
	if spaceButton(c.Key("reload"), "Muat ulang", "", false).Disabled(a.birthday.draft != nil).Clicked() {
		a.birthdayRequest(api.BirthdayAction{})
	}
}

func birthdaySource(source string) string {
	switch source {
	case "sheets":
		return "Google Sheets"
	case "space":
		return "Space"
	}
	return "belum tersedia"
}

func birthdayPeople(d api.BirthdayDashboard, prefix string) ([]api.BirthdayPerson, int) {
	var people []api.BirthdayPerson
	confirmed := 0
	for _, p := range d.People {
		if p.Officer || !strings.HasPrefix(p.MonthDay, prefix) {
			continue
		}
		people = append(people, p)
		if p.ConfirmedBy != "" || p.ConfirmedAt != "" {
			confirmed++
		}
	}
	return people, confirmed
}

func (a *App) birthdayList(c *ui.Context, prefix string) {
	s := a.birthday
	people, confirmed := birthdayPeople(s.data, prefix)
	if len(people) == 0 {
		muted(c, "Tidak ada ulang tahun.")
		return
	}
	muted(c, fmt.Sprintf("%d dari %d ucapan dikonfirmasi", confirmed, len(people)))
	slices.SortStableFunc(people, func(a, b api.BirthdayPerson) int { return strings.Compare(a.MonthDay, b.MonthDay) })
	for i, p := range people {
		ui.Column(c.Key(birthdayPersonKey(p, i))).FillWidth().MinWidth(0).Gap(6).Padding(14).Radius(10).Background(c.Theme().Surface).Border(1, c.Theme().Border).Children(func() {
			ui.Text(c, p.Name).Bold()
			muted(c, birthdayDate(p.MonthDay)+" · "+p.Cohort)
		})
	}
}

func birthdayDate(md string) string {
	d, err := time.Parse("01-02", md)
	if err != nil {
		return "Tanggal belum valid"
	}
	return fmt.Sprintf("%d %s", d.Day(), monthName(d.Month()))
}

func (a *App) birthdayCalendar(c *ui.Context) {
	s := a.birthday
	ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
		for i, name := range noteMonths {
			m := time.Month(i + 1)
			if prokerChip(c, name, name, s.month == m) {
				s.month = m
			}
		}
	})
	ui.Text(c, monthName(s.month)).FontSize(18).Bold()
	a.birthdayList(c, fmt.Sprintf("%02d-", s.month))
}

func (a *App) birthdayPJ(c *ui.Context) {
	s := a.birthday
	muted(c, "Pilih anggota Kaderisasi yang mengelola pengingat dan templat ucapan.")
	if s.members == nil {
		if !s.busy && spaceButton(c.Key("members"), "Muat anggota", "", false).Clicked() {
			a.birthdayMembers()
		}
		return
	}
	for _, m := range s.members {
		i := slices.Index(s.managers, m.UserID)
		label := m.DisplayName
		if i >= 0 {
			label += " · PJ"
		}
		if spaceButton(c.Key(m.UserID.String()), label, "", i >= 0).Clicked() {
			if i >= 0 {
				s.managers = slices.Delete(s.managers, i, i+1)
			} else {
				s.managers = append(s.managers, m.UserID)
			}
		}
	}
	if primarySpaceButton(c.Key("save-pj"), "Simpan PJ", "check").Disabled(slices.Equal(s.managers, s.data.Settings.Managers)).Clicked() {
		settings := s.data.Settings
		settings.Managers = append([]id.ID{}, s.managers...)
		a.birthdayRequest(api.BirthdayAction{Action: "managers", Settings: &settings})
	}
}

func (a *App) birthdayData(c *ui.Context) {
	s := a.birthday
	d := s.data
	if s.draft != nil {
		a.birthdayForm(c)
		return
	}
	ui.Text(c, "Sumber · "+birthdaySource(d.Settings.Source)).Bold()
	if d.Settings.Source == "sheets" && d.CanManage {
		if s.ask == "promote" {
			pageNotice(c, "alert", "Alihkan ke Space?", "Setelah beralih, kelola data langsung di Space. Sinkronisasi dari Google Sheets berhenti.")
			if primarySpaceButton(c.Key("yes"), "Ya, alihkan", "check").Clicked() {
				a.birthdayRequest(api.BirthdayAction{Action: "promote"})
			}
			if spaceButton(c.Key("no"), "Batal", "", false).Clicked() {
				s.ask = ""
			}
			return
		}
		ui.Row(c).Wrap().Gap(6).Children(func() {
			if spaceButton(c.Key("sync"), "Sinkronkan data", "", false).Clicked() {
				a.birthdayRequest(api.BirthdayAction{Action: "sync"})
			}
			if spaceButton(c.Key("promote"), "Beralih ke Space", "", false).Disabled(len(d.People) == 0).Clicked() {
				s.ask = "promote"
			}
		})
	}
	editable := d.Settings.Source == "space" && d.CanManage
	if editable && primarySpaceButton(c.Key("new"), "Tambah orang", "plus").Clicked() {
		s.draft = &api.BirthdayPerson{}
	}
	ui.TextInput(c.Key("search"), &s.query).Placeholder("Cari nama atau angkatan")
	query := strings.ToLower(strings.TrimSpace(s.query))
	if query != s.querySeen {
		// The filter changed: show the first page of the new result.
		s.querySeen, s.page = query, 0
	}
	views := s.views
	if len(views) != len(d.People) {
		// Only if views is missing (e.g. set directly in a test): rebuild once.
		views = birthdayViews(d.People)
		s.views = views
	}
	var matched []birthdayPersonView
	for _, v := range views {
		if query == "" || strings.Contains(v.key, query) {
			matched = append(matched, v)
		}
	}
	pageSize := birthdayPageSize
	pages := max(1, (len(matched)+pageSize-1)/pageSize)
	if s.page >= pages {
		s.page = pages - 1
	}
	if s.page < 0 {
		s.page = 0
	}
	start, end := s.page*pageSize, min((s.page+1)*pageSize, len(matched))
	if len(matched) > 0 {
		muted(c, fmt.Sprintf("Menampilkan %d–%d dari %d", start+1, end, len(matched)))
	} else {
		muted(c, "Tidak ada orang yang cocok.")
	}
	for _, v := range matched[start:end] {
		p := v.person
		ui.Column(c.Key(p.ID.String())).FillWidth().Gap(4).Children(func() {
			ui.Text(c, p.Name).Bold()
			muted(c, v.date+" · "+p.Cohort)
			if p.Officer {
				muted(c, "Pengurus · dikecualikan")
			}
			if editable && spaceButton(c.Key("edit-"+p.ID.String()), "Ubah", "", false).Clicked() {
				s.draft = &p
			}
		})
	}
	if pages > 1 {
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			if spaceButton(c.Key("prev"), "Sebelumnya", "", false).Disabled(s.page == 0).Clicked() {
				s.page--
			}
			muted(c, fmt.Sprintf("%d/%d", s.page+1, pages))
			if spaceButton(c.Key("next"), "Berikutnya", "", false).Disabled(s.page >= pages-1).Clicked() {
				s.page++
			}
		})
	}
}

const birthdayPageSize = 40

func (a *App) birthdayForm(c *ui.Context) {
	s := a.birthday
	p := s.draft
	for _, f := range []struct {
		label, hint string
		v           *string
	}{
		{"Nama", "Nama lengkap", &p.Name}, {"Angkatan", "2026", &p.Cohort}, {"Bulan dan tanggal", "MM-DD, misalnya 03-25", &p.MonthDay}, {"Nomor WhatsApp", "62…", &p.Phone},
	} {
		ui.Field(c, f.label, func() { ui.TextInput(c.Key(f.label), f.v).Placeholder(f.hint) })
	}
	if spaceButton(c.Key("officer"), "Pengurus · dikecualikan", "check", p.Officer).Clicked() {
		p.Officer = !p.Officer
	}
	if s.ask == "delete" {
		pageNotice(c, "alert", "Hapus data?", p.Name+" akan dihapus dari daftar ulang tahun.")
		if primarySpaceButton(c.Key("yes"), "Ya, hapus", "").Clicked() {
			a.birthdayRequest(api.BirthdayAction{Action: "deletePerson", PersonID: p.ID})
		}
		if spaceButton(c.Key("no"), "Batal", "", false).Clicked() {
			s.ask = ""
		}
		return
	}
	ui.Row(c).Wrap().Gap(8).Children(func() {
		if primarySpaceButton(c.Key("save"), "Simpan", "check").Clicked() {
			p.Name, p.Cohort, p.MonthDay, p.Phone = strings.TrimSpace(p.Name), strings.TrimSpace(p.Cohort), strings.TrimSpace(p.MonthDay), strings.TrimSpace(p.Phone)
			if _, err := time.Parse("01-02", p.MonthDay); err != nil || p.Name == "" || p.Cohort == "" || p.Phone == "" || strings.Trim(p.Phone, "0123456789") != "" {
				s.err = "Lengkapi nama, angkatan, tanggal MM-DD dan nomor berupa angka dengan kode negara."
				return
			}
			a.birthdayRequest(api.BirthdayAction{Action: "savePerson", Person: p, PersonID: p.ID})
		}
		if spaceButton(c.Key("cancel"), "Batal", "", false).Clicked() {
			s.draft = nil
			s.err = ""
		}
		if p.ID != id.Nil && spaceButton(c.Key("delete"), "Hapus", "", false).Clicked() {
			s.ask = "delete"
		}
	})
}
