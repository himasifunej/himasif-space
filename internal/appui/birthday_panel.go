package appui

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// birthdayHeader is the Proker page's title and, while the birthday
// program is loaded, the Space and day below it (canvas f2edc5446160).
func (a *App) birthdayHeader(c *ui.Context) {
	s := a.birthday
	size := float32(26)
	if viewportMode(c) == layoutDesktop {
		size = 32
	}
	ui.Text(c, "Program Kerja").FontSize(size).Bold()
	if s != nil {
		if counts := s.counts; !counts.day.IsZero() {
			day := counts.day
			muted(c, fmt.Sprintf("%s · %s, %d %s", a.selectedSpace().Name, longDays[day.Weekday()], day.Day(), monthName(day.Month())))
		} else if p := a.period(); p != nil {
			muted(c, fmt.Sprintf("%s · %s", a.selectedSpace().Name, p.Label))
		}
	} else if sp := a.selectedSpace(); sp != nil {
		muted(c, sp.Name)
	}
}

func (a *App) birthdayCard(c *ui.Context) {
	s := a.birthday
	t := c.Theme()
	pad := float32(14)
	if viewportMode(c) == layoutDesktop {
		pad = 16
	}
	summary := "Memuat…"
	if counts := s.counts; !counts.day.IsZero() {
		summary = fmt.Sprintf("%d hari ini · %d besok", counts.today, counts.tomorrow)
		if counts.done > 0 && counts.done == counts.today {
			summary = fmt.Sprintf("%d selesai · %d besok", counts.done, counts.tomorrow)
		}
	} else if s.err != "" {
		summary = "Buka untuk mencoba lagi"
	}
	b := ui.ButtonBase(c.Key("birthday-open")).Label("Ulang Tahun").Row().FillWidth().AlignItems(ui.Center).Gap(14).Padding(pad).Radius(12).Border(1, t.Border).Background(accentSoft(t)).TextColor(t.Accent)
	if b.Hovered() {
		b.BorderColor(t.Accent)
	}
	b.FocusRing(b.FocusVisible()).Children(func() {
		ui.Icon(c, spaceIcon("cake")).Size(28, 28).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, "Ulang Tahun").FontSize(16).FontWeight(600)
			muted(c, summary)
		})
		ui.Icon(c, spaceIcon("right")).Size(16, 16).Shrink(0)
	})
	if b.Clicked() {
		if s.closed && !s.busy {
			a.openBirthdays()
		} else {
			s.closed = false
			s.tab = "Ringkasan"
		}
	}
}

func (a *App) birthdayPanel(c *ui.Context, own []api.Proker) {
	_, h := viewSize(c)
	if viewportMode(c) != layoutDesktop {
		ui.Column(c).Fill().Children(func() {
			if h >= 650 && a.birthday.tab == "Ringkasan" {
				ui.Column(c).FillWidth().Padding(12, 16).Gap(6).Children(func() {
					a.birthdayHeader(c)
					a.birthdayCard(c)
				})
			}
			a.birthdayPage(c)
		})
		return
	}
	ui.Row(c).Fill().Padding(20).Gap(22).Children(func() {
		ui.Scroll(c.Key("programs")).Grow(1).MinWidth(0).FillHeight().Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				a.birthdayHeader(c)
				a.birthdayCard(c)
				for _, pk := range own {
					if spaceButton(c.Key(pk.ID.String()), pk.Name, "folder", false).FillWidth().MinHeight(80).Border(1, c.Theme().Border).Clicked() {
						a.proker.selected, a.proker.chain = pk.ID, id.Nil
						a.closeBirthdayPanel()
						return
					}
				}
			})
		})
		if a.birthday != nil {
			a.birthdayPage(c)
		}
	})
}

func birthdayPersonKey(p api.BirthdayPerson, i int) string {
	if p.ID != id.Nil {
		return p.ID.String()
	}
	return fmt.Sprintf("%s-%d-%s", p.MonthDay, i, p.Name)
}

func (a *App) birthdaySummary(c *ui.Context) {
	s := a.birthday
	day := s.counts.day
	today, _ := birthdayPeople(s.data, day.Format("01-02"))
	tomorrow, _ := birthdayPeople(s.data, day.AddDate(0, 0, 1).Format("01-02"))
	ui.Text(c, "Hari ini").FontSize(20).Bold()
	if len(today) == 0 {
		muted(c, "Tidak ada ulang tahun.")
	} else {
		for i, p := range today {
			a.birthdayPerson(c.Key(birthdayPersonKey(p, i)), p, true)
		}
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Wrap().Gap(6).Children(func() {
		ui.Text(c, fmt.Sprintf("Besok · %d orang", len(tomorrow))).Grow(1).Bold()
		if spaceButton(c.Key("calendar"), "Kalender", "right", false).Clicked() {
			s.tab = "Kalender"
		}
	})
	next := day.AddDate(0, 0, 1)
	muted(c, fmt.Sprintf("%d %s %d", next.Day(), monthName(next.Month()), next.Year()))
	for i, p := range tomorrow {
		a.birthdayPerson(c.Key(birthdayPersonKey(p, i)), p, false)
	}
	if s.data.CanManage || s.data.CanEdit {
		if spaceButton(c.Key("manage"), "Kelola program", "", true).FillWidth().Justify(ui.Center).Clicked() {
			s.tab = "Data"
		}
	}
	if spaceButton(c.Key("history"), "Riwayat", "", false).Clicked() {
		s.tab = "Riwayat"
	}
}

func (a *App) birthdayPerson(c *ui.Context, p api.BirthdayPerson, today bool) {
	s := a.birthday
	t := c.Theme()
	done := p.ConfirmedAt != "" || p.ConfirmedBy != ""
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(0, 0, 10, 0).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		avatar(c, p.Name, 42)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, p.Name).FontSize(16).Bold()
			if p.Cohort != "" {
				muted(c, "Angkatan "+p.Cohort)
			}
		})
		if today && !done {
			ui.Text(c, "●  Belum diucapkan").FontSize(13).TextColor(t.Accent)
		}
	})
	if today && done {
		detail := "Sudah diucapkan"
		if p.ConfirmedBy != "" {
			detail += " · " + p.ConfirmedBy
		}
		if p.ConfirmedAt != "" {
			detail += " · " + birthdayTime(p.ConfirmedAt)
		}
		muted(c, detail)
		return
	}
	if !s.data.CanConfirm || (!today && p.Phone == "") {
		return
	}
	letter := strings.ReplaceAll(s.data.Settings.Letter, "{nama}", p.Name)
	if today && letter != "" {
		if !strings.HasPrefix(strings.TrimSpace(letter), "Birthday Letter") {
			ui.Text(c, "Birthday Letter").FontSize(13).Bold()
		}
		ui.Text(c, letter).FontSize(15).LineHeight(1.45).MaxLines(5)
	}
	ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
		style := func(b ui.Element) ui.Element {
			if viewportMode(c) != layoutDesktop {
				b.FillWidth()
			}
			return b.MinHeight(44).Justify(ui.Center)
		}
		if p.Phone != "" {
			b := spaceButton(c.Key("prepare"), "Siapkan ucapan", "chat", false)
			if today {
				b.Background(t.Accent).TextColor(t.AccentText)
			}
			if style(b).Clicked() {
				s.dialog, s.recipient = "preview", p.ID
			}
		}
		if today && style(spaceButton(c.Key("confirm"), "Sudah diucapkan", "check", true)).Clicked() {
			s.dialog, s.recipient = "confirm", p.ID
		}
	})
	if s.dialog != "" && s.recipient == p.ID {
		a.birthdayDialog(c, p, letter, today)
	}
}

func (a *App) birthdayDialog(c *ui.Context, p api.BirthdayPerson, letter string, today bool) {
	s := a.birthday
	w, h := viewSize(c)
	t := c.Theme()
	open := true
	ui.DialogBase(c.Key("letter"), &open, func(backdrop, panel ui.Element) {
		dialogMotion(backdrop, panel)
		backdrop.Background(ui.RGBA(0, 0, 0, .45))
		panel.Width(min(480, w-32)).Padding(18).Gap(12).Radius(14).Background(t.Surface).Border(1, t.Border).Children(func() {
			switch s.dialog {
			case "preview":
				ui.Text(c, "Pratinjau ucapan").FontSize(18).Bold()
				ui.Scroll(c.Key("text")).FillWidth().Height(h * .4).Children(func() { ui.Text(c, letter).FillWidth().LineHeight(1.45) })
				ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
					if primarySpaceButton(c.Key("wa"), "Buka WhatsApp", "chat").Clicked() {
						c.OpenURL("https://wa.me/" + p.Phone + "?text=" + url.QueryEscape(letter))
						if today {
							s.dialog = "return"
						} else {
							open = false
						}
					}
					if spaceButton(c.Key("copy"), "Salin ucapan", "", false).Clicked() {
						c.WriteClipboard(letter)
					}
				})
			case "return":
				ui.Text(c, "Kembali dari WhatsApp").Bold()
				muted(c, "Jika pesan sudah dikirim, catat ucapan agar pengingat susulan berhenti.")
				if primarySpaceButton(c.Key("sent"), "Sudah diucapkan", "check").Clicked() {
					s.dialog = "confirm"
				}
			case "confirm":
				ui.Text(c, "Catat ucapan untuk "+p.Name+"?").FontSize(17).Bold()
				muted(c, "Pengingat susulan untuk "+p.Name+" hari ini akan berhenti.")
				if primarySpaceButton(c.Key("yes"), "Ya, catat ucapan", "check").Clicked() {
					open = false
					a.birthdayRequest(api.BirthdayAction{Action: "confirm", PersonID: p.ID, Date: s.data.Today})
				}
			}
			if spaceButton(c.Key("cancel"), "Batal", "", false).Clicked() {
				open = false
			}
		})
	})
	if !open {
		s.dialog, s.recipient = "", id.Nil
	}
}
