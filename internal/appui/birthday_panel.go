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
// program is loaded, the Space and day below it (canvas fbee589a9457 Opsi A).
// It stays at the exact same position in list, birthday detail, and proker
// detail views so there is zero layout shift.
func (a *App) birthdayHeader(c *ui.Context) {
	s := a.birthday
	sp := a.selectedSpace()
	size := float32(26)
	if viewportMode(c) == layoutDesktop {
		size = 32
	}
	ui.Column(c.Key("proker-header")).FillWidth().MinWidth(0).Gap(4).Children(func() {
		ui.Text(c, "Program Kerja").FontSize(size).Bold()
		if s != nil && sp != nil {
			if counts := s.counts; !counts.day.IsZero() {
				day := counts.day
				dateText := fmt.Sprintf("%s, %d %s", longDays[day.Weekday()], day.Day(), monthName(day.Month()))
				if sp.Name != "" {
					muted(c, sp.Name+" · "+dateText)
				} else {
					muted(c, dateText)
				}
			} else if p := a.period(); p != nil {
				if sp.Name != "" {
					muted(c, fmt.Sprintf("%s · %s", sp.Name, p.Label))
				} else {
					muted(c, p.Label)
				}
			} else if sp.Name != "" {
				muted(c, sp.Name)
			}
		} else if sp != nil && sp.Name != "" {
			muted(c, sp.Name)
		}
	})
}

func birthdaySummaryLine(s *birthdayState) string {
	if s == nil {
		return "Memuat…"
	}
	if counts := s.counts; !counts.day.IsZero() {
		if counts.done > 0 && counts.done == counts.today {
			return fmt.Sprintf("%d selesai · %d besok", counts.done, counts.tomorrow)
		}
		return fmt.Sprintf("%d hari ini · %d besok", counts.today, counts.tomorrow)
	}
	if s.err != "" {
		return "Buka untuk mencoba lagi"
	}
	return "Memuat…"
}

func (a *App) birthdayCard(c *ui.Context) {
	s := a.birthday
	t := c.Theme()
	pad := float32(14)
	if viewportMode(c) == layoutDesktop {
		pad = 16
	}
	summary := birthdaySummaryLine(s)
	b := ui.ButtonBase(c.Key("birthday-open")).Label("Ulang Tahun").Row().FillWidth().AlignItems(ui.Center).Gap(14).Padding(pad).Radius(12).Border(1, t.Border).Background(accentSoft(t)).TextColor(t.Accent).Transition(motionState)
	if b.Hovered() {
		b.BorderColor(t.Accent)
	}
	b.FocusRing(b.FocusVisible())
	touchTarget(c, b)
	b.Children(func() {
		ui.Box(c).Size(40, 40).Radius(8).Background(t.Surface).Border(1, t.Border).Center().Shrink(0).Children(func() {
			ui.Icon(c, spaceIcon("cake")).Size(20, 20).TextColor(t.Accent)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, "Ulang Tahun").FontSize(16).FontWeight(600).TextColor(t.Text)
			muted(c, summary)
		})
		ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			if viewportMode(c) == layoutDesktop {
				muted(c, "Buka").FontSize(12)
			}
			ui.Icon(c, spaceIcon("right")).Size(16, 16).TextColor(t.TextMuted).Shrink(0)
		})
	})
	if b.Clicked() {
		a.proker.selected, a.proker.chain = id.Nil, id.Nil
		if s.closed && !s.busy {
			a.openBirthdays()
		} else {
			s.closed = false
			s.tab = "Ringkasan"
		}
	}
}

func birthdayPersonKey(p api.BirthdayPerson, i int) string {
	if p.ID != id.Nil {
		return p.ID.String()
	}
	return fmt.Sprintf("%s-%d-%s", p.MonthDay, i, p.Name)
}

func birthdayPanelBox(c *ui.Context, key string, fn func()) {
	t := c.Theme()
	ui.Column(c.Key(key)).FillWidth().MinWidth(0).Padding(16).Gap(12).Radius(12).Background(t.Surface).Border(1, t.Border).Children(fn)
}

func (a *App) birthdaySummary(c *ui.Context, phone bool) {
	s := a.birthday
	day := s.counts.day
	today, _ := birthdayPeople(s.data, day.Format("01-02"))
	tomorrow, _ := birthdayPeople(s.data, day.AddDate(0, 0, 1).Format("01-02"))
	next := day.AddDate(0, 0, 1)

	todayCard := func() {
		birthdayPanelBox(c, "bday-today", func() {
			ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, fmt.Sprintf("Hari ini · %d orang", len(today))).FontSize(16).Bold().Grow(1).MinWidth(0)
				muted(c, fmt.Sprintf("%d %s %d", day.Day(), monthName(day.Month()), day.Year())).FontSize(12).Shrink(0)
			})
			if len(today) == 0 {
				muted(c, "Tidak ada ulang tahun.")
				return
			}
			for i, p := range today {
				a.birthdayPerson(c.Key(birthdayPersonKey(p, i)), p, true, i > 0)
			}
		})
	}
	tomorrowCard := func() {
		birthdayPanelBox(c, "bday-tomorrow", func() {
			ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, fmt.Sprintf("Besok · %d orang", len(tomorrow))).FontSize(16).Bold().Grow(1).MinWidth(0)
				muted(c, fmt.Sprintf("%d %s %d", next.Day(), monthName(next.Month()), next.Year())).FontSize(12).Shrink(0)
			})
			if len(tomorrow) == 0 {
				muted(c, "Tidak ada ulang tahun.")
				return
			}
			for i, p := range tomorrow {
				a.birthdayPerson(c.Key(birthdayPersonKey(p, i)), p, false, i > 0)
			}
		})
	}
	stacked := phone
	if !stacked {
		if w, _ := viewSize(c); w < tabletMaxWidth {
			stacked = true
		}
	}
	if stacked {
		ui.Column(c.Key("bday-summary")).FillWidth().MinWidth(0).Gap(12).Children(func() {
			todayCard()
			tomorrowCard()
			a.birthdayStatusCard(c)
		})
		return
	}
	ui.Row(c.Key("bday-summary")).FillWidth().MinWidth(0).Gap(16).AlignItems(ui.Start).Children(func() {
		ui.Column(c.Key("bday-main")).Grow(1).MinWidth(0).Gap(16).Children(todayCard)
		ui.Column(c.Key("bday-side")).Width(340).Shrink(0).Gap(16).Children(func() {
			tomorrowCard()
			a.birthdayStatusCard(c)
		})
	})
}

func (a *App) birthdayStatusCard(c *ui.Context) {
	d := a.birthday.data
	t := c.Theme()
	status := "Pengingat nonaktif"
	badgeText, badgeColor := "Nonaktif", t.TextMuted
	if d.Settings.Enabled {
		status = "Jadwal diaktifkan"
		badgeText, badgeColor = "Aktif", t.Success
	}
	if !d.SendingAllowed {
		status = "Uji coba · pengiriman Space dimatikan di server"
		badgeText, badgeColor = "Uji coba", t.Warning
	}
	birthdayPanelBox(c, "bday-status", func() {
		ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "Status pengingat").FontSize(16).Bold().Grow(1).MinWidth(0)
			prokerBadge(c, badgeText, badgeColor)
		})
		row := func(key, label, value string, divider bool) {
			r := ui.Row(c.Key(key)).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(12)
			if divider {
				r.Padding(8, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(t.Border)
			}
			r.Children(func() {
				muted(c, label).FontSize(13).Grow(1).MinWidth(0)
				ui.Text(c, value).FontSize(13).TextColor(t.Text).Shrink(0)
			})
		}
		muted(c, status).FontSize(12)
		row("source", "Sumber data", birthdaySource(d.Settings.Source), true)
		row("sync", "Sinkronisasi terakhir", birthdayTime(d.LastSync), true)
		row("send", "Pengiriman terakhir", birthdayTime(d.LastSend), true)
	})
}

func (a *App) birthdayPerson(c *ui.Context, p api.BirthdayPerson, today, divider bool) {
	s := a.birthday
	t := c.Theme()
	done := p.ConfirmedAt != "" || p.ConfirmedBy != ""
	wrap := ui.Column(c).FillWidth().MinWidth(0).Gap(8)
	if divider {
		wrap.Padding(12, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(t.Border)
	}
	wrap.Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(10).Children(func() {
			avatar(c, p.Name, 40)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, p.Name).FontSize(15).Bold().MaxLines(2)
				if p.Cohort != "" {
					muted(c, "Angkatan "+p.Cohort).FontSize(12)
				}
			})
			if today && !done {
				ui.Text(c, "●  Belum diucapkan").FontSize(12).TextColor(t.Accent).Shrink(0)
			}
		})
		if done {
			detail := "Sudah diucapkan"
			if p.ConfirmedBy != "" {
				detail += " · " + p.ConfirmedBy
			}
			if p.ConfirmedAt != "" {
				detail += " · " + birthdayTime(p.ConfirmedAt)
			}
			muted(c, detail).FontSize(12)
			return
		}
		if p.OpenedAt != "" {
			muted(c, "Link dibuka · "+birthdayTime(p.OpenedAt)).FontSize(12)
		}
		if !s.data.CanConfirm || (!today && p.Phone == "") {
			return
		}
		letter := strings.ReplaceAll(s.data.Settings.Letter, "{nama}", p.Name)
		if today && letter != "" {
			ui.Column(c).FillWidth().MinWidth(0).Padding(4, 0, 4, 12).Gap(4).BorderWidth(0, 0, 0, 2).BorderColor(t.Border).Children(func() {
				if !strings.HasPrefix(strings.TrimSpace(letter), "Birthday Letter") {
					ui.Text(c, "Birthday Letter").FontSize(12).Bold()
				}
				ui.Text(c, letter).FontSize(14).LineHeight(1.45).TextColor(t.TextMuted).MaxLines(5)
			})
		}
		// Action row shared by Ringkasan and Kalender K1; wrapping layout is
		// ready for upcoming Salin/Unduh Kartu buttons in 1.2.2.
		ui.Row(c.Key("bday-actions")).FillWidth().Wrap().Gap(8).Children(func() {
			style := func(b ui.Element) ui.Element {
				if viewportMode(c) != layoutDesktop {
					b.FillWidth()
				}
				return b.MinHeight(40).Justify(ui.Center)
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
	})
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
							s.waOpenedFor, s.waOpenedName, s.waOpenedDate = p.ID, p.Name, s.data.Today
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
					s.waOpenedFor, s.waOpenedName, s.waOpenedDate = id.Nil, "", ""
					a.birthdayRequest(api.BirthdayAction{Action: "confirm", PersonID: p.ID, Date: s.data.Today})
				}
			}
			if spaceButton(c.Key("cancel"), "Batal", "", false).Clicked() {
				open = false
			}
		})
	})
	if !open {
		if s.waOpenedFor == p.ID && today && !s.monitor && s.data.CanConfirm {
			a.recordBirthdayPending(s.period, s.space, s.division, p.ID, s.waOpenedName, s.waOpenedDate, c.Now())
		}
		s.waOpenedFor, s.waOpenedName, s.waOpenedDate = id.Nil, "", ""
		s.dialog, s.recipient = "", id.Nil
	}
}
