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
		a.birthdayData(c, phone)
	case "Kalender":
		a.birthdayCalendar(c, phone)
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

func birthdayDate(md string) string {
	d, err := time.Parse("01-02", md)
	if err != nil {
		return "Tanggal belum valid"
	}
	return fmt.Sprintf("%d %s", d.Day(), monthName(d.Month()))
}

func birthdayShortName(name string) string {
	parts := strings.Fields(name)
	if len(parts) <= 1 {
		return name
	}
	r := []rune(parts[1])
	if len(r) == 0 {
		return parts[0]
	}
	return parts[0] + " " + string(r[0]) + "."
}

func birthdayMonthDaysCount(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func birthdayMonthPeople(d api.BirthdayDashboard, month time.Month) (byDay map[int][]api.BirthdayPerson, total, confirmed int) {
	byDay = make(map[int][]api.BirthdayPerson)
	prefix := fmt.Sprintf("%02d-", month)
	for _, p := range d.People {
		if p.Officer || !strings.HasPrefix(p.MonthDay, prefix) || len(p.MonthDay) != 5 {
			continue
		}
		dt, err := time.Parse("2006-01-02", "2000-"+p.MonthDay)
		if err != nil {
			continue
		}
		day := dt.Day()
		byDay[day] = append(byDay[day], p)
		total++
		if p.ConfirmedBy != "" || p.ConfirmedAt != "" {
			confirmed++
		}
	}
	for day := range byDay {
		slices.SortStableFunc(byDay[day], func(a, b api.BirthdayPerson) int {
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
	}
	return byDay, total, confirmed
}

func birthdayMonthCounts(d api.BirthdayDashboard) [13]int {
	var counts [13]int
	for _, p := range d.People {
		if p.Officer || len(p.MonthDay) != 5 {
			continue
		}
		dt, err := time.Parse("2006-01-02", "2000-"+p.MonthDay)
		if err != nil {
			continue
		}
		counts[dt.Month()]++
	}
	return counts
}

func birthdayDefaultDay(d api.BirthdayDashboard, year int, month time.Month) int {
	byDay, _, _ := birthdayMonthPeople(d, month)
	maxDay := birthdayMonthDaysCount(year, month)
	for day := 1; day <= maxDay; day++ {
		if len(byDay[day]) > 0 {
			return day
		}
	}
	return 1
}

// birthdayCalendar implements Kalender Opsi K1 (canvas 4f34086ab80b Design 2
// Desktop + Design 4 Mobile): a real 7-column Sen–Min month grid beside a
// selected-day detail panel (stacked below on mobile) that shows greeting
// actions (Siapkan ucapan / Sudah diucapkan) via birthdayPerson/birthdayDialog.
func (a *App) birthdayCalendar(c *ui.Context, phone bool) {
	s := a.birthday
	t := c.Theme()
	today := s.counts.day
	if today.IsZero() {
		today = c.Now().In(homeLoc())
	}
	todayDate := timeutil.DateOf(today)
	if s.month < time.January || s.month > time.December {
		s.month = today.Month()
	}
	if s.year == 0 {
		s.year = today.Year()
	}
	maxDay := birthdayMonthDaysCount(s.year, s.month)
	if s.selectedDay < 1 || s.selectedDay > maxDay {
		if s.year == today.Year() && s.month == today.Month() {
			s.selectedDay = today.Day()
		} else {
			s.selectedDay = birthdayDefaultDay(s.data, s.year, s.month)
		}
	}
	byDay, total, confirmed := birthdayMonthPeople(s.data, s.month)
	monthCounts := birthdayMonthCounts(s.data)
	w, _ := viewSize(c)
	stacked := phone || w < tabletMaxWidth

	setMonth := func(year int, month time.Month) {
		s.year, s.month = year, month
		if year == today.Year() && month == today.Month() {
			s.selectedDay = today.Day()
		} else {
			s.selectedDay = birthdayDefaultDay(s.data, year, month)
		}
	}

	ui.Column(c.Key("bday-k1")).FillWidth().MinWidth(0).Gap(12).Children(func() {
		// Calendar header bar: month + year, confirmed summary, and prev/today/next controls.
		head := ui.Row(c.Key("bday-cal-head")).FillWidth().MinWidth(0).Wrap().AlignItems(ui.Center).Gap(12)
		head.Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				titleSize := float32(20)
				if phone {
					titleSize = 18
				}
				ui.Text(c, fmt.Sprintf("%s %d", monthName(s.month), s.year)).FontSize(titleSize).Bold()
				meta := fmt.Sprintf("%d dari %d ucapan dikonfirmasi", confirmed, total)
				if phone {
					meta = fmt.Sprintf("%d/%d ucapan dikonfirmasi", confirmed, total)
				} else if !s.monitor {
					meta += " · Klik tanggal untuk kelola ucapan"
				}
				muted(c, meta).FontSize(13)
			})
			ui.Row(c.Key("bday-cal-nav")).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
				if spaceIconButton(c.Key("cal-prev"), "Bulan sebelumnya", "left").Border(1, t.Border).Background(t.Surface).Clicked() {
					prev := time.Date(s.year, s.month, 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
					setMonth(prev.Year(), prev.Month())
				}
				todayBtn := spaceButton(c.Key("cal-today"), "Hari ini", "", false).Border(1, t.Border).Background(t.Surface)
				if todayBtn.Clicked() {
					s.year, s.month, s.selectedDay = today.Year(), today.Month(), today.Day()
				}
				if spaceIconButton(c.Key("cal-next"), "Bulan berikutnya", "right").Border(1, t.Border).Background(t.Surface).Clicked() {
					next := time.Date(s.year, s.month, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
					setMonth(next.Year(), next.Month())
				}
			})
		})

		// 12-month quick jump strip (keeps Jan..Des directly reachable on desktop and mobile).
		ui.Row(c.Key("bday-month-strip")).FillWidth().MinWidth(0).Wrap().Gap(4).Padding(4).Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
			for i, name := range noteMonths {
				m := time.Month(i + 1)
				on := s.month == m
				b := ui.ButtonBase(c.Key("m-"+name)).Label(name).Row().AlignItems(ui.Center).Justify(ui.Center).Gap(4).Height(32).Padding(0, 10).Radius(8).TextColor(t.TextMuted).Transition(motionState)
				if !phone {
					b.Grow(1).Basis(0).MinWidth(56)
				}
				if on {
					b.Background(accentSoft(t)).Border(1, spaceMix(t.Accent, t.Border, .45)).TextColor(t.Text)
				} else if b.Hovered() {
					b.Background(t.SurfaceHover).TextColor(t.Text)
				}
				b.FocusRing(b.FocusVisible())
				touchTarget(c, b)
				b.Children(func() {
					txt := ui.Text(c, name).FontSize(12).MaxLines(1)
					if on {
						txt.FontWeight(600)
					} else {
						txt.FontWeight(500)
					}
					if n := monthCounts[m]; n > 0 && !phone {
						ui.Text(c, fmt.Sprint(n)).Font(FontMono).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
					}
				})
				if b.Clicked() && !on {
					setMonth(s.year, m)
				}
			}
		})

		days := agendaMonthDays(s.year, s.month)
		selDate := timeutil.Date{Year: s.year, Month: s.month, Day: min(s.selectedDay, birthdayMonthDaysCount(s.year, s.month))}
		selIsToday := selDate == todayDate
		selTime := time.Date(selDate.Year, selDate.Month, selDate.Day, 12, 0, 0, 0, time.UTC)
		selPeople := byDay[selDate.Day]

		gridCard := func() {
			ui.Column(c.Key("bday-grid-card")).FillWidth().MinWidth(0).Radius(12).Background(t.Surface).Border(1, t.Border).Clip().Children(func() {
				// Weekday header row (Sen–Min)
				ui.Row(c.Key("bday-weekdays")).FillWidth().Background(spaceMix(t.Surface, t.Background, .5)).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					for _, wd := range agendaDayNames {
						cell := ui.Box(c.Key("wd-"+wd)).Grow(1).Basis(0).MinWidth(0).Padding(10, 8)
						if stacked {
							cell.Center().Padding(8, 4)
						}
						cell.Children(func() {
							ui.Text(c, strings.ToUpper(wd)).FontSize(11).FontWeight(600).TextColor(t.TextMuted).MaxLines(1)
						})
					}
				})
				// Weeks rows
				gridGap := float32(1)
				gridBg := t.Border
				if stacked {
					gridGap = 4
					gridBg = t.Surface
				}
				weeksBox := ui.Column(c.Key("bday-weeks")).FillWidth().Gap(gridGap).Background(gridBg)
				if stacked {
					weeksBox.Padding(6)
				}
				weeksBox.Children(func() {
					for wIdx := 0; wIdx*7 < len(days); wIdx++ {
						ui.Row(c.Key(fmt.Sprint("wk-", wIdx))).FillWidth().Gap(gridGap).Children(func() {
							for _, day := range days[wIdx*7 : wIdx*7+7] {
								inMonth := day.Month == s.month
								isToday := day == todayDate
								isSel := inMonth && day.Day == selDate.Day
								var list []api.BirthdayPerson
								if inMonth {
									list = byDay[day.Day]
								}
								if stacked {
									cell := ui.ButtonBase(c.Key("mcell-" + day.String())).Label(fmt.Sprintf("%d %s", day.Day, monthName(day.Month))).Grow(1).Basis(0).MinWidth(0).Height(44).Radius(8).Column().Center().Gap(3).Transition(motionState)
									if !inMonth {
										cell.Disabled(true)
									} else if isSel {
										cell.Background(accentSoft(t)).Border(1, t.Accent)
									} else if cell.Hovered() {
										cell.Background(t.SurfaceHover)
									}
									cell.FocusRing(cell.FocusVisible()).Children(func() {
										num := ui.Box(c).Size(24, 24).Radius(6).Center()
										numColor := t.Text
										if !inMonth {
											numColor = faint(t)
										}
										if isToday {
											num.Background(t.Accent)
											numColor = t.AccentText
										}
										num.Children(func() {
											txt := ui.Text(c, fmt.Sprint(day.Day)).Font(FontMono).FontSize(12).TextColor(numColor)
											if isToday {
												txt.FontWeight(600)
											}
										})
										ui.Row(c).Height(6).Gap(3).AlignItems(ui.Center).Children(func() {
											for di, p := range list {
												if di == 3 {
													break
												}
												dotColor := t.Accent
												if p.ConfirmedBy != "" || p.ConfirmedAt != "" {
													dotColor = t.Success
												}
												ui.Box(c.Key(di)).Size(5, 5).Radius(3).Background(dotColor)
											}
										})
									})
									if inMonth && cell.Clicked() {
										s.selectedDay = day.Day
									}
									continue
								}
								// Desktop K1 cell
								cell := ui.ButtonBase(c.Key("dcell-" + day.String())).Label(fmt.Sprintf("%d %s", day.Day, monthName(day.Month))).Grow(1).Basis(0).MinWidth(0).MinHeight(96).Padding(7).Gap(4).Column().AlignItems(ui.Stretch).Justify(ui.Start).Background(t.Surface).Transition(motionState)
								if !inMonth {
									cell.Background(t.Background).Disabled(true)
								} else if isSel {
									cell.Background(accentSoft(t)).Border(1, t.Accent)
								} else if cell.Hovered() {
									cell.Background(t.SurfaceHover)
								}
								cell.FocusRing(cell.FocusVisible()).Children(func() {
									ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
										num := ui.Box(c).Size(24, 24).Radius(6).Center()
										numColor := t.Text
										if !inMonth {
											numColor = faint(t)
										}
										if isToday {
											num.Background(t.Accent)
											numColor = t.AccentText
										}
										num.Children(func() {
											txt := ui.Text(c, fmt.Sprint(day.Day)).Font(FontMono).FontSize(12).TextColor(numColor)
											if isToday {
												txt.FontWeight(600)
											}
										})
										if len(list) > 0 {
											ui.Text(c, fmt.Sprint(len(list))).Font(FontMono).FontSize(11).TextColor(t.Accent)
										}
									})
									if !inMonth || len(list) == 0 {
										return
									}
									for pi, p := range list {
										if pi == 2 {
											muted(c, fmt.Sprintf("+%d lagi", len(list)-2)).FontSize(11)
											break
										}
										done := p.ConfirmedBy != "" || p.ConfirmedAt != ""
										dotColor := t.Accent
										chipBorder := t.Border
										if done {
											dotColor = t.Success
											chipBorder = spaceMix(t.Success, t.Border, .55)
										}
										ui.Row(c.Key(pi)).FillWidth().MinWidth(0).Padding(3, 6).Gap(4).Radius(6).Background(spaceMix(t.Surface, t.Background, .45)).Border(1, chipBorder).AlignItems(ui.Center).Children(func() {
											ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(dotColor)
											ui.Text(c, birthdayShortName(p.Name)).FontSize(11).TextColor(t.Text).MaxLines(1).Grow(1).MinWidth(0)
										})
									}
								})
								if inMonth && cell.Clicked() {
									s.selectedDay = day.Day
								}
							}
						})
					}
				})
			})
		}

		detailPanel := func() {
			birthdayPanelBox(c, "bday-k1-detail", func() {
				ui.Row(c.Key("k1-detail-head")).FillWidth().MinWidth(0).AlignItems(ui.Start).Gap(10).Padding(0, 0, 10, 0).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, fmt.Sprintf("%s, %d %s %d", longDays[selTime.Weekday()], selDate.Day, monthName(selDate.Month), selDate.Year)).FontSize(15).Bold()
						sub := "Tidak ada yang berulang tahun"
						if len(selPeople) > 0 {
							sub = fmt.Sprintf("%d anggota berulang tahun", len(selPeople))
							if selIsToday {
								sub += " · Hari ini"
							}
						}
						muted(c, sub).FontSize(12)
					})
					ui.Text(c, fmt.Sprintf("%d %s", selDate.Day, noteMonths[selDate.Month-1])).Font(FontMono).FontSize(12).TextColor(t.Accent).Shrink(0)
				})
				if len(selPeople) == 0 {
					muted(c, fmt.Sprintf("Tidak ada ulang tahun tercatat pada %d %s %d.", selDate.Day, monthName(selDate.Month), selDate.Year)).FontSize(13)
				} else {
					for i, p := range selPeople {
						a.birthdayPerson(c.Key("cal-"+birthdayPersonKey(p, i)), p, selIsToday, i > 0)
					}
				}
				if !stacked {
					ui.Row(c.Key("k1-legend")).FillWidth().Wrap().Gap(14).Padding(10, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(6, 6).Radius(3).Background(t.Accent)
							muted(c, "Belum dikonfirmasi").FontSize(11)
						})
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(6, 6).Radius(3).Background(t.Success)
							muted(c, "Ucapan dikonfirmasi").FontSize(11)
						})
					})
				}
			})
		}

		if stacked {
			ui.Column(c.Key("bday-cal-split")).FillWidth().MinWidth(0).Gap(12).Children(func() {
				gridCard()
				detailPanel()
			})
		} else {
			ui.Row(c.Key("bday-cal-split")).FillWidth().MinWidth(0).Gap(16).AlignItems(ui.Start).Children(func() {
				ui.Column(c.Key("bday-cal-left")).Grow(1).MinWidth(0).Children(gridCard)
				ui.Column(c.Key("bday-cal-right")).Width(360).Shrink(0).Children(detailPanel)
			})
		}
	})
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

func birthdayFilterChip(c *ui.Context, key, text string, count int, on bool) bool {
	t := c.Theme()
	label := text
	if count >= 0 {
		label = fmt.Sprintf("%s %d", text, count)
	}
	b := ui.ButtonBase(c.Key("bday-fchip-"+key)).Label(label).Tooltip(label).Row().AlignItems(ui.Center).Gap(6).Height(32).Padding(0, 12).Radius(16).Border(1, t.Border).Background(t.Surface).TextColor(t.TextMuted).Shrink(0).Transition(motionState)
	if on {
		b.Background(accentSoft(t)).BorderColor(spaceMix(t.Accent, t.Border, .45)).TextColor(t.Text)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover).TextColor(t.Text)
	}
	b.FocusRing(b.FocusVisible())
	touchTarget(c, b)
	b.Children(func() {
		txt := ui.Text(c, text).FontSize(12).MaxLines(1)
		if on {
			txt.FontWeight(600)
		} else {
			txt.FontWeight(500)
		}
		if count >= 0 {
			numColor := faint(t)
			if on {
				numColor = t.Accent
			}
			ui.Text(c, fmt.Sprint(count)).Font(FontMono).FontSize(11).TextColor(numColor).MaxLines(1)
		}
	})
	return b.Clicked()
}

func birthdaySyncDiffSummary(sc *api.BirthdaySyncCheck) string {
	var parts []string
	if sc.Added > 0 {
		parts = append(parts, fmt.Sprintf("+%d baru", sc.Added))
	}
	if sc.Updated > 0 {
		parts = append(parts, fmt.Sprintf("%d diperbarui", sc.Updated))
	}
	if sc.Removed > 0 {
		parts = append(parts, fmt.Sprintf("%d dihapus", sc.Removed))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, ", ")
}

func (a *App) birthdaySyncBanner(c *ui.Context, phone bool) {
	s := a.birthday
	d := s.data
	if d.Settings.Source != "sheets" || d.SyncCheck == nil {
		return
	}
	sc := d.SyncCheck
	t := c.Theme()
	switch {
	case sc.Error != "":
		bg := spaceMix(t.Danger, t.Surface, .10)
		border := spaceMix(t.Danger, t.Border, .45)
		box := ui.Column(c.Key("bday-sync-banner")).FillWidth().MinWidth(0).Padding(14, 16).Gap(12).Radius(12).Background(bg).Border(1, border)
		if !phone {
			box.Row().AlignItems(ui.Center).Justify(ui.SpaceBetween)
		}
		box.Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).Gap(12).AlignItems(ui.Start).Children(func() {
				ui.Box(c).Size(34, 34).Radius(8).Background(spaceMix(t.Danger, t.Surface, .18)).Center().Shrink(0).Children(func() {
					ui.Icon(c, spaceIcon("alert")).Size(16, 16).TextColor(t.Danger)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, "Gagal memeriksa Google Sheets").FontSize(14).Bold()
					sub := sc.Error
					if sc.CheckedAt != "" {
						sub += " · Diperiksa " + birthdayTime(sc.CheckedAt)
					}
					muted(c, sub).FontSize(12)
				})
			})
			if d.CanManage {
				btn := spaceButton(c.Key("recheck-sync"), "Cek lagi", "refresh", false).Border(1, border).Background(t.Surface)
				if phone {
					btn.FillWidth().Justify(ui.Center)
				}
				if btn.Clicked() {
					a.birthdayRequest(api.BirthdayAction{Action: "checkSync"})
				}
			}
		})
	case sc.HasChanges:
		border := spaceMix(t.Accent, t.Border, .45)
		title := "Terdeteksi perubahan di Google Sheets"
		if sum := birthdaySyncDiffSummary(sc); sum != "" {
			title += " (" + sum + ")"
		}
		box := ui.Column(c.Key("bday-sync-banner")).FillWidth().MinWidth(0).Padding(14, 16).Gap(12).Radius(12).Background(accentSoft(t)).Border(1, border)
		if !phone {
			box.Row().AlignItems(ui.Center).Justify(ui.SpaceBetween)
		}
		box.Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).Gap(12).AlignItems(ui.Start).Children(func() {
				ui.Box(c).Size(34, 34).Radius(8).Background(spaceMix(t.Accent, t.Surface, .2)).Center().Shrink(0).Children(func() {
					ui.Icon(c, spaceIcon("info")).Size(16, 16).TextColor(t.Accent)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, title).FontSize(14).Bold()
					muted(c, "Data di Space saat ini belum diubah. Tinjau atau terapkan pembaruan saat siap.").FontSize(12)
					if len(sc.Sample) > 0 {
						muted(c, "Contoh: "+strings.Join(sc.Sample, " · ")).FontSize(12)
					}
				})
			})
			if d.CanManage {
				btn := primarySpaceButton(c.Key("sync-now"), "Sinkronkan sekarang", "refresh")
				if phone {
					btn.FillWidth().Justify(ui.Center)
				}
				if btn.Clicked() {
					a.birthdayRequest(api.BirthdayAction{Action: "sync"})
				}
			}
		})
	case sc.CheckedAt != "":
		bg := spaceMix(t.Success, t.Surface, .10)
		border := spaceMix(t.Success, t.Border, .45)
		ui.Row(c.Key("bday-sync-banner")).FillWidth().MinWidth(0).Padding(12, 16).Gap(12).Radius(12).Background(bg).Border(1, border).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(32, 32).Radius(8).Background(spaceMix(t.Success, t.Surface, .18)).Center().Shrink(0).Children(func() {
				ui.Icon(c, spaceIcon("check")).Size(16, 16).TextColor(t.Success)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "Data Space sudah sesuai dengan Google Sheets").FontSize(13).FontWeight(600)
				muted(c, "Terakhir diperiksa "+birthdayTime(sc.CheckedAt)).FontSize(12)
			})
		})
	}
}

func birthdayStatusPill(c *ui.Context, officer, compact bool) {
	t := c.Theme()
	label := "Aktif"
	bg, fg, border := spaceMix(t.Success, t.Surface, .14), t.Success, ui.RGBA(0, 0, 0, 0)
	if officer {
		label = "Pengurus · dikecualikan"
		if compact {
			label = "Pengurus"
		}
		bg, fg, border = spaceMix(t.Surface, t.Background, .45), t.TextMuted, t.Border
	}
	pill := ui.Row(c).Shrink(0).Height(24).Padding(0, 10).Gap(6).Radius(12).AlignItems(ui.Center).Background(bg)
	if border.A > 0 {
		pill.Border(1, border)
	}
	pill.Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(fg).Shrink(0)
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(fg).MaxLines(1)
	})
}

// birthdayData implements Data & Sinkron Opsi D1 (canvas 4f34086ab80b Design 5
// Desktop + Design 7 Mobile): source status header, non-destructive SyncCheck
// banner, search + cohort/pengurus filter chips, 5-column desktop table or
// 2-row mobile list, and 40-row pagination.
func (a *App) birthdayData(c *ui.Context, phone bool) {
	s := a.birthday
	d := s.data
	t := c.Theme()
	if s.draft != nil {
		birthdayPanelBox(c, "bday-form-box", func() {
			a.birthdayForm(c)
		})
		return
	}
	officers := 0
	cohortCounts := map[string]int{}
	for _, p := range d.People {
		if p.Officer {
			officers++
		}
		if p.Cohort != "" {
			cohortCounts[p.Cohort]++
		}
	}
	cohorts := make([]string, 0, len(cohortCounts))
	for k := range cohortCounts {
		cohorts = append(cohorts, k)
	}
	slices.SortFunc(cohorts, func(a, b string) int { return strings.Compare(b, a) })

	editable := d.Settings.Source == "space" && d.CanManage
	w, _ := viewSize(c)
	table := !phone && w >= tabletMaxWidth

	ui.Column(c.Key("bday-d1")).FillWidth().MinWidth(0).Gap(14).Children(func() {
		// Source status header
		headerCard := ui.Column(c.Key("bday-source-head")).FillWidth().MinWidth(0).Padding(14, 16).Gap(12).Radius(12).Background(t.Surface).Border(1, t.Border)
		if !phone {
			headerCard.Row().AlignItems(ui.Center).Justify(ui.SpaceBetween)
		}
		headerCard.Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).MinWidth(0).Children(func() {
					ui.Box(c).Size(8, 8).Radius(4).Background(t.Success).Shrink(0)
					title := fmt.Sprintf("Data aktif di Space (%d anggota · %d pengurus dikecualikan)", len(d.People), officers)
					if phone {
						title = fmt.Sprintf("Data aktif di Space (%d anggota)", len(d.People))
					}
					ui.Text(c, title).FontSize(15).Bold().MaxLines(2).MinWidth(0)
				})
				sub := fmt.Sprintf("Sumber · %s · Terakhir sinkron %s", birthdaySource(d.Settings.Source), birthdayTime(d.LastSync))
				if phone {
					sub = fmt.Sprintf("%d pengurus dikecualikan · %s · %s", officers, birthdaySource(d.Settings.Source), birthdayTime(d.LastSync))
				}
				muted(c, sub).FontSize(12)
			})
			ui.Row(c.Key("bday-source-actions")).Wrap().Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				if d.Settings.Source == "sheets" && d.CanManage {
					if spaceButton(c.Key("check-sync"), "Cek sekarang", "refresh", false).Border(1, t.Border).Background(t.Background).Clicked() {
						a.birthdayRequest(api.BirthdayAction{Action: "checkSync"})
					}
					if spaceButton(c.Key("sync"), "Sinkronkan data", "", false).Border(1, t.Border).Background(t.Background).Clicked() {
						a.birthdayRequest(api.BirthdayAction{Action: "sync"})
					}
					if spaceButton(c.Key("promote"), "Beralih ke Space", "", false).Border(1, t.Border).TextColor(t.Danger).Disabled(len(d.People) == 0).Clicked() {
						s.ask = "promote"
					}
				}
				if editable && primarySpaceButton(c.Key("new"), "Tambah orang", "plus").Clicked() {
					s.draft = &api.BirthdayPerson{}
				}
			})
		})

		if d.Settings.Source == "sheets" && d.CanManage && s.ask == "promote" {
			birthdayPanelBox(c, "bday-promote-confirm", func() {
				pageNotice(c, "alert", "Alihkan ke Space?", "Setelah beralih, kelola data langsung di Space. Sinkronisasi dari Google Sheets berhenti.")
				ui.Row(c).Wrap().Gap(8).Children(func() {
					if primarySpaceButton(c.Key("yes"), "Ya, alihkan", "check").Clicked() {
						a.birthdayRequest(api.BirthdayAction{Action: "promote"})
					}
					if spaceButton(c.Key("no"), "Batal", "", false).Clicked() {
						s.ask = ""
					}
				})
			})
			return
		}

		// Non-destructive Google Sheets diff banner
		a.birthdaySyncBanner(c, phone)

		// Search & filter chips toolbar
		toolbar := ui.Column(c.Key("bday-data-toolbar")).FillWidth().MinWidth(0).Gap(10)
		if table {
			toolbar.Row().AlignItems(ui.Center).Justify(ui.SpaceBetween)
		}
		toolbar.Children(func() {
			in := ui.TextInput(c.Key("search"), &s.query).Label("Cari nama atau angkatan").Placeholder("Cari nama atau angkatan…").Search()
			if table {
				in.Width(320).Shrink(0)
			} else {
				in.FillWidth()
			}
			ui.Row(c.Key("bday-filter-chips")).Wrap().Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
				if birthdayFilterChip(c, "all", "Semua", len(d.People), s.cohortFilter == "") {
					s.cohortFilter = ""
				}
				for _, cohort := range cohorts {
					if birthdayFilterChip(c, "c-"+cohort, cohort, cohortCounts[cohort], s.cohortFilter == cohort) {
						s.cohortFilter = cohort
					}
				}
				if officers > 0 {
					if birthdayFilterChip(c, "pengurus", "Pengurus", officers, s.cohortFilter == "pengurus") {
						s.cohortFilter = "pengurus"
					}
				}
			})
		})

		query := strings.ToLower(strings.TrimSpace(s.query))
		if query != s.querySeen || s.cohortFilter != s.filterSeen {
			// The filter changed: show the first page of the new result.
			s.querySeen, s.filterSeen, s.page = query, s.cohortFilter, 0
		}
		views := s.views
		if len(views) != len(d.People) {
			// Only if views is missing (e.g. set directly in a test): rebuild once.
			views = birthdayViews(d.People)
			s.views = views
		}
		var matched []birthdayPersonView
		for _, v := range views {
			p := v.person
			switch s.cohortFilter {
			case "":
			case "pengurus":
				if !p.Officer {
					continue
				}
			default:
				if p.Cohort != s.cohortFilter {
					continue
				}
			}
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

		// Table card (Desktop 5-column) or 2-row list card (Mobile)
		ui.Column(c.Key("bday-table-card")).FillWidth().MinWidth(0).Radius(12).Background(t.Surface).Border(1, t.Border).Clip().Children(func() {
			if table {
				ui.Row(c.Key("bday-thead")).FillWidth().Height(40).Padding(0, 16).Gap(12).AlignItems(ui.Center).Background(spaceMix(t.Surface, t.Background, .5)).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Text(c, "NAMA").FontSize(11).FontWeight(600).TextColor(t.TextMuted).Grow(1).MinWidth(0)
					ui.Text(c, "TANGGAL LAHIR").FontSize(11).FontWeight(600).TextColor(t.TextMuted).Width(140).Shrink(0)
					ui.Text(c, "ANGKATAN").FontSize(11).FontWeight(600).TextColor(t.TextMuted).Width(92).Shrink(0)
					ui.Text(c, "STATUS").FontSize(11).FontWeight(600).TextColor(t.TextMuted).Width(186).Shrink(0)
					ui.Row(c).Width(76).Shrink(0).Justify(ui.End).Children(func() {
						ui.Text(c, "AKSI").FontSize(11).FontWeight(600).TextColor(t.TextMuted)
					})
				})
			}
			if len(matched) == 0 {
				ui.Column(c.Key("bday-empty-data")).FillWidth().Padding(28, 16).AlignItems(ui.Center).Gap(6).Children(func() {
					muted(c, "Tidak ada orang yang cocok.").FontSize(13)
				})
			}
			for i, v := range matched[start:end] {
				p := v.person
				row := ui.Column(c.Key(birthdayPersonKey(p, start+i))).FillWidth().MinWidth(0)
				if i > 0 {
					row.BorderWidth(1, 0, 0, 0).BorderColor(spaceMix(t.Border, t.Surface, .4))
				}
				row.Children(func() {
					if table {
						ui.Row(c).FillWidth().MinWidth(0).MinHeight(52).Padding(8, 16).Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Row(c).Grow(1).MinWidth(0).Gap(10).AlignItems(ui.Center).Children(func() {
								avatar(c, p.Name, 30)
								ui.Text(c, p.Name).FontSize(13).FontWeight(500).MaxLines(1).MinWidth(0).Tooltip(p.Name)
							})
							ui.Text(c, v.date).Font(FontMono).FontSize(13).TextColor(t.Text).Width(140).Shrink(0).MaxLines(1)
							cohortText := p.Cohort
							if cohortText == "" {
								cohortText = "—"
							}
							ui.Text(c, cohortText).Font(FontMono).FontSize(13).TextColor(t.Text).Width(92).Shrink(0).MaxLines(1)
							ui.Box(c).Width(186).Shrink(0).Children(func() { birthdayStatusPill(c, p.Officer, false) })
							ui.Row(c).Width(76).Shrink(0).Justify(ui.End).AlignItems(ui.Center).Children(func() {
								if editable {
									if spaceButton(c.Key("edit-"+p.ID.String()), "Ubah", "", false).Border(1, t.Border).Padding(4, 10).MinHeight(30).Clicked() {
										cp := p
										s.draft = &cp
									}
								} else {
									muted(c, "—").FontSize(12)
								}
							})
						})
						return
					}
					// Mobile 2-row list item (Design 7)
					ui.Column(c).FillWidth().MinWidth(0).Padding(12, 14).Gap(6).Children(func() {
						ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Text(c, p.Name).FontSize(14).FontWeight(600).Grow(1).MinWidth(0).MaxLines(2)
							birthdayStatusPill(c, p.Officer, true)
						})
						ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
							meta := v.date
							if p.Cohort != "" {
								meta += " · Angkatan " + p.Cohort
							}
							muted(c, meta).FontSize(12).Grow(1).MinWidth(0)
							if editable && spaceButton(c.Key("edit-"+p.ID.String()), "Ubah", "", false).Border(1, t.Border).Padding(4, 10).MinHeight(32).Clicked() {
								cp := p
								s.draft = &cp
							}
						})
					})
				})
			}
			// Pagination footer bar
			if len(matched) > 0 {
				foot := ui.Row(c.Key("bday-page-bar")).FillWidth().Wrap().Padding(10, 16).Gap(10).AlignItems(ui.Center).Justify(ui.SpaceBetween).Background(spaceMix(t.Surface, t.Background, .5)).BorderWidth(1, 0, 0, 0).BorderColor(t.Border)
				foot.Children(func() {
					muted(c, fmt.Sprintf("Menampilkan %d–%d dari %d", start+1, end, len(matched))).FontSize(12)
					if pages > 1 {
						ui.Row(c.Key("bday-page-ctrl")).Gap(8).AlignItems(ui.Center).Children(func() {
							if spaceButton(c.Key("prev"), "Sebelumnya", "", false).Border(1, t.Border).Background(t.Surface).Disabled(s.page == 0).Clicked() {
								s.page--
							}
							ui.Text(c, fmt.Sprintf("%d/%d", s.page+1, pages)).Font(FontMono).FontSize(12).TextColor(t.Text)
							if spaceButton(c.Key("next"), "Berikutnya", "", false).Border(1, t.Border).Background(t.Surface).Disabled(s.page >= pages-1).Clicked() {
								s.page++
							}
						})
					}
				})
			}
		})
	})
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
