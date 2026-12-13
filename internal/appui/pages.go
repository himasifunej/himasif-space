package appui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/timeutil"
	"github.com/himasifunej/himasif-space/internal/workspaceui"
)

// page renders only data the current service can confirm. Unavailable task,
// membership and bot services never turn into local sample data or saves.
func (a *App) page(c *ui.Context, r *ui.Route) {
	switch {
	case r.Match(PathUntukTask):
		// The task's sheet (task_sheet.go) opens beside the page it came
		// from, which keeps its title.
		if a.untuk.from == PathJobdesk {
			r.Title("Jobdesk saya")
			a.jobdeskView(c)
		} else {
			r.Title("Untukku")
			a.untukkuView(c)
		}
	case r.Match(PathUntukRapat):
		r.Title("Rapat")
		a.untukMeetingView(c)
	case r.Match(PathUntukku):
		r.Title("Untukku")
		a.untukkuView(c)
	case r.Match(PathJobdesk):
		r.Title("Jobdesk saya")
		a.markOnboarding(api.OnboardTasks)
		a.jobdeskView(c)
	case r.Match(PathPanduan):
		r.Title("Panduan")
		a.guideView(c)
	case r.Match(PathRefleksi):
		r.Title("Refleksi periode")
		a.refleksiView(c)
	case r.Match(PathHariH):
		// List hari-H is a kind of note (#121): the old page's links open
		// the division's Catatan filtered to it.
		r.Title("Catatan")
		if !a.harihNote.redirect {
			a.harihNote.redirect = true
			a.async(func() func() {
				return func() { a.harihNote.redirect = false; a.openHariHNotes() }
			})
		}
	case r.Match(PathReminder):
		r.Title("Pengingat pribadi")
		a.remindersView(c)
	case r.Match(PathSpaces):
		a.spaces(c, r)
	case r.Match(PathMedhum):
		a.spaces(c, r)
	case r.Match(PathEvaluasi):
		r.Title("Evaluasi SOP")
		a.sopView(c)
	case r.Match(PathArchiveAccess):
		r.Title("Izin arsip")
		a.archiveManagementView(c)
	case r.Match(PathArsip):
		a.archivePage(c, r)
	case r.Match(PathPengaturan):
		a.settings(c, r)
	case r.Match(PathLainnya):
		r.Title("Lainnya")
		a.lainnyaPage(c)
	case r.Match(PathTaskCard):
		a.cardPage(c, r, "task")
	case r.Match(PathMeetingCard):
		a.cardPage(c, r, "meeting")
	case r.Match(PathPemantauan):
		a.monitoringPage(c, r)
	case r.Match(PathOrganisasi) && a.isAdmin():
		a.organizationPage(c, r)
	case r.Match(PathOrganisasi):
		a.noAccessPage(c, r, "Organisasi", organizationDeniedText, nil)
	case a.screen == screenShell && isAccountLinkPath(a.router.Path()):
		// A link opened while signed in: the account flow shows above
		// Untukku, never above a missing page.
		r.Title("Untukku")
		a.leaveAccountLinkRoute()
		a.untukkuView(c)
	default:
		r.Title("Tidak ditemukan")
		pageBody(c, "Halaman tidak ditemukan", func() {
			muted(c, "Halaman ini tidak ada atau tidak tersedia untuk akunmu.")
			if spaceButton(c, "Ke Untukku", "arrow", false).Clicked() {
				a.router.Replace(PathUntukku)
			}
		})
	}
}

func pageBody(c *ui.Context, title string, fn func()) {
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().MinWidth(0).MaxWidth(pageMaxWidth).Padding(26).Gap(20).Children(func() {
			ui.Text(c, title).FontSize(26).Bold()
			fn()
		})
	})
}

// settingsBody gives each settings page the same readable header and content
// width while allowing the page to present its own actions and state.
func settingsBody(c *ui.Context, title, description string, fn func()) {
	ui.Scroll(c).Fill().Label("Isi pengaturan").Children(func() {
		ui.Column(c).FillWidth().MinWidth(0).MaxWidth(1000).Padding(26).Gap(20).Children(func() {
			ui.Column(c).FillWidth().MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, title).FontSize(26).Bold()
				muted(c, description)
			})
			fn()
		})
	})
}

func (a *App) periodLine(c *ui.Context) {
	if p := a.period(); p != nil {
		muted(c, "Periode "+periodLabel(*p))
	}
}

func (a *App) spaces(c *ui.Context, r *ui.Route) {
	if s := a.selectedSpace(); s != nil {
		a.spacePage(c, r, s.Kind == api.SpaceShared)
		return
	}
	r.Title("Space saya")
	a.spacePicker(c)
}

func (a *App) divisionCatalog(c *ui.Context) {
	t := c.Theme()
	switch {
	case a.divisionsLoading && len(a.divisions) == 0:
		pageUnavailable(c, "refresh", "Memuat divisi…", "Mengambil direktori divisi HIMASIF.")
	case a.divisionsErr != "":
		pageNotice(c, "alert", "Divisi belum dapat dimuat", a.divisionsErr)
		if spaceButton(c, "Muat ulang divisi", "refresh", false).Disabled(a.divisionsLoading).Clicked() {
			a.loadDivisions()
		}
	case len(a.divisions) == 0:
		pageUnavailable(c, "grid", "Belum ada divisi", "Direktori divisi masih kosong.")
	default:
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			for _, division := range a.divisions {
				entry := ui.Column(c.Key(division.ID)).FillWidth().MinWidth(0).Padding(16).Gap(14).Radius(11).Background(t.Surface).Border(1, t.Border)
				wide := entry.Bounds().W >= 480
				if wide {
					entry.Row().AlignItems(ui.Center)
				}
				entry.Children(func() {
					details := ui.Row(c).MinWidth(0).Gap(14).AlignItems(ui.Center)
					if wide {
						details.Grow(1)
					} else {
						details.FillWidth()
					}
					details.Children(func() {
						pageDivisionMark(c, division)
						ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
							ui.Text(c, division.Name).FontSize(14).Bold()
							muted(c, division.Slug)
						})
					})
					muted(c, "Identitas organisasi")
				})
			}
		})
	}
}

func (a *App) spacePage(c *ui.Context, r *ui.Route, shared bool) {
	title := a.spaceTitle()
	if shared {
		title = "Medhum"
	}
	r.Title(title)
	sp := a.selectedSpace()
	medhum := sp != nil && sp.Code == "medhum"
	if medhum {
		// Older entry points name the tabs that are now Medhum sub-tabs.
		if sub, ok := map[string]string{"Kalender konten": medhumTabList, "Konsep dan bukti": medhumTabInbox, "Sumber kalender": medhumTabSources}[a.chrome.tab]; ok {
			a.ensureMedhum()
			a.chrome.tab, a.medhum.tab = medhumSpaceTab, sub
		}
	}
	a.resolveSpaceTab(sp)
	page := ui.Column(c).Fill().MinWidth(0)
	a.tourTarget("space-page", page)
	page.Children(func() {
		a.spaceTabBar(c, sp)
		if s := a.selectedSpace(); s != nil && s.ReadOnly {
			pageNotice(c, "lock", "Hanya baca", "Periode atau akses arsip ini tidak mengizinkan perubahan.")
		} else if s != nil && s.Access == api.AccessMonitor {
			pageNotice(c, "eye", "Mode pemantauan", "Kamu membuka divisi ini lewat izin pemantauan: tugas, bukti, komentar dan notulen dapat dibaca. Divisi tidak diberi tahu; pembukaan ini tercatat di log admin.")
		}

		switch a.chrome.tab {
		case medhumSpaceTab:
			if medhum {
				a.medhumPage(c)
			} else {
				a.overviewPage(c, title, shared)
			}
		case "Board tugas":
			a.markOnboarding(api.OnboardTasks)
			a.spaceTasksView(c)
		case "Agenda":
			a.agendaCalendar(c)
		case "Catatan":
			a.notesPage(c)
		case "Proker":
			a.prokerPage(c)
		case "Rapat":
			a.meetingsView(c)
		case "Tinjauan":
			a.spaceReviewPage(c)
		case "Ping":
			a.spacePingPage(c)
		case "Anggota":
			a.membersPage(c)
		case "Bot WhatsApp":
			a.whatsappSettings(c)
		default:
			a.overviewPage(c, title, shared)
		}
	})
}

func (a *App) agendaPage(c *ui.Context) {
	a.meetingsView(c)
}

func (a *App) notesPage(c *ui.Context) {
	a.notesView(c)
}

func (a *App) organizationPage(c *ui.Context, r *ui.Route) {
	r.Title("Pengaturan organisasi")
	a.organizationAdminView(c)
}

func (a *App) reminderSettings(c *ui.Context) { a.notificationSettings(c) }

func info(c *ui.Context, rows [][2]string) {
	ui.Column(c).FillWidth().Gap(13).Children(func() {
		for _, row := range rows {
			entry := ui.Column(c.Key(row[0])).FillWidth().MinWidth(0).Gap(7)
			wide := entry.Bounds().W >= 370
			if wide {
				entry.Row().Gap(16).AlignItems(ui.Start)
			}
			entry.Children(func() {
				label := ui.Text(c, row[0]).FontSize(12).TextColor(c.Theme().TextMuted)
				if wide {
					label.Width(140).Shrink(0)
				}
				value := strings.TrimSpace(row[1])
				if value == "" {
					value = "Belum tersedia"
				}
				text := ui.Text(c, value).MinWidth(0).FontSize(12).Selectable()
				if wide {
					text.Grow(1)
				} else {
					text.FillWidth()
				}
			})
		}
	})
}

func pageSection(c *ui.Context, title, description string, fn func()) {
	t := c.Theme()
	section := ui.Column(c).FillWidth().MinWidth(0).Padding(20).Gap(15).Radius(11).Background(t.Surface).Border(1, t.Border)
	RevealSection(c, section, title)
	section.Children(func() {
		ui.Text(c, title).FontSize(15).Bold()
		if description != "" {
			muted(c, description)
		}
		fn()
	})
}
func pageNotice(c *ui.Context, icon, title, description string) {
	t := c.Theme()
	ui.Row(c).FillWidth().MinWidth(0).Padding(15).Gap(12).Radius(10).Background(t.Surface).Border(1, t.Border).AlignItems(ui.Start).Children(func() {
		ui.Icon(c, spaceIcon(icon)).Size(18, 18).Shrink(0).TextColor(t.Accent)
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() { ui.Text(c, title).FontSize(12).Bold(); muted(c, description) })
	})
}

// pageEmpty is emptyState without an action (audit F34: one look).
func pageEmpty(c *ui.Context, icon, title, description string) {
	emptyState(c, icon, title, description, "", nil)
}
func pageUnavailable(c *ui.Context, icon, title, description string) {
	pageSection(c, title, description, func() { ui.Icon(c, spaceIcon(icon)).Size(28, 28).TextColor(c.Theme().TextMuted) })
}
func pagePeriodCard(c *ui.Context, p api.Period) {
	pageSection(c, p.Label, "", func() {
		status := "Persiapan"
		if p.Status == api.PeriodActive {
			status = "Aktif"
		} else if p.Status == api.PeriodClosed {
			status = "Ditutup"
		}
		info(c, [][2]string{{"Status", status}, {"Mulai", timeutil.DateText(p.StartsOn)}, {"Berakhir", timeutil.DateText(p.EndsOn)}, {"Zona waktu", p.TimeZone}})
	})
}
func pageDivisionMark(c *ui.Context, d api.Division) {
	if logo := divisionLogo(d.Slug); logo != nil {
		ui.Image(c, logo).Size(44, 44).Shrink(0).Fit(ui.Contain)
	} else {
		// A division without a known logo: a neutral mark, centered.
		ui.Box(c).Size(44, 44).Shrink(0).Radius(10).Center().Background(c.Theme().Background).Children(func() { ui.Icon(c, spaceIcon("grid")).Size(24, 24).TextColor(c.Theme().TextMuted) })
	}
}
func monthName(month time.Month) string {
	names := []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	if month < time.January || month > time.December {
		return ""
	}
	return names[month-1]
}

func (a *App) unavailableBoard(c *ui.Context) {
	t := c.Theme()
	pageBody(c, "Board tugas", func() {
		pageNotice(c, "board", "Daftar tugas belum dapat dimuat", "Board belum tersedia. Jumlah dan status pekerjaan belum dapat dipastikan.")
		ui.ScrollHorizontal(c).FillWidth().Height(190).Shrink(0).Children(func() {
			ui.Row(c).FillHeight().Gap(14).Children(func() {
				for lane := workspaceui.Todo; lane <= workspaceui.Done; lane++ {
					ui.Column(c.Key(lane)).Width(244).Shrink(0).FillHeight().Padding(15).Gap(17).Radius(10).Background(t.Surface).Border(1, t.Border).Children(func() {
						ui.Row(c).FillWidth().Gap(8).Children(func() { ui.Text(c, lane.String()).Grow(1).FontSize(12).Bold(); muted(c, "—") })
						muted(c, "Data belum tersedia")
					})
				}
			})
		})
	})
}

func (a *App) homeAgenda(c *ui.Context) {
	a.ensureMeetings()
	t := c.Theme()
	if !a.meetings.loaded {
		muted(c, "Memuat rapat…")
		return
	}
	now := c.Now()
	shown := 0
	for _, m := range a.meetings.items {
		if m.Cancelled || m.StartsAt.Before(now.Add(-2*time.Hour)) || shown == 4 {
			continue
		}
		shown++
		loc, _ := timeutil.LoadZone(m.TimeZone)
		if loc == nil {
			loc = homeLoc()
		}
		at := m.StartsAt.In(loc)
		ui.Row(c.Key(m.ID)).FillWidth().Gap(12).AlignItems(ui.Center).MinHeight(40).Children(func() {
			ui.Text(c, fmt.Sprintf("%s %d", shortDays[at.Weekday()], at.Day())).FontSize(12).TextColor(t.TextMuted).Width(52).Shrink(0)
			ui.Text(c, m.Title).FontSize(13).Grow(1).MinWidth(0).MaxLines(1)
			ui.Text(c, at.Format("15.04")).FontSize(11).Padding(3, 8).Radius(6).Background(t.Background).Shrink(0)
		})
	}
	if shown == 0 {
		muted(c, "Belum ada rapat terjadwal.")
	}
}

func (a *App) homeNotes(c *ui.Context) {
	a.ensureNotes()
	if !a.notes.loaded {
		muted(c, "Memuat catatan…")
		return
	}
	for i, n := range a.notes.items {
		if i == 4 {
			break
		}
		if spaceButton(c.Key(n.ID), n.Title, "note", false).FillWidth().Clicked() {
			a.chrome.tab = "Catatan"
		}
	}
	if len(a.notes.items) == 0 {
		muted(c, "Belum ada catatan.")
	}
}
