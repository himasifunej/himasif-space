package appui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// meetingTabs are the detail's sub-tabs.
var meetingTabs = [...]string{"Ringkasan", "Kehadiran", "Notulen"}

func (a *App) meetingsView(c *ui.Context) {
	a.ensureMeetings()
	if a.meetings.toast != "" {
		c.AddToast(ui.Toast{Title: a.meetings.toast, Type: "success", Timeout: 4 * time.Second})
		a.meetings.toast = ""
	}
	if st := &a.notes.summary; st.toast != "" && !a.notes.summary.open {
		c.AddToast(ui.Toast{Title: st.toast, Type: "success", Timeout: 5 * time.Second})
		st.toast = ""
	}
	ui.Column(c).Fill().MinWidth(0).Children(func() { a.meetingsPage(c) })
	if a.meetings.confirmOpen {
		i := slices.IndexFunc(a.meetings.items, func(x api.Meeting) bool { return x.ID == a.meetings.confirmID })
		if i < 0 {
			a.meetings.confirmOpen = false
		} else {
			a.meetingCancelDialog(c, a.meetings.items[i])
		}
	}
	if m := a.selectedMeeting(); m != nil {
		if st := &a.notes.summary; st.open && m.NoteID != nil && st.note == *m.NoteID {
			a.noteSummaryDialog(c)
		}
	}
}

// visibleMeetings are the meetings the list shows: all, or with "Saya
// diundang" only those the user organizes or is invited to.
func (a *App) visibleMeetings() []api.Meeting {
	if !a.meetings.mine {
		return a.meetings.items
	}
	out := []api.Meeting{}
	for _, m := range a.meetings.items {
		if meetingInvites(m, a.user.ID) {
			out = append(out, m)
		}
	}
	return out
}

// selectedMeeting is the meeting the detail shows; on a wide screen the
// default one when none is chosen.
func (a *App) selectedMeeting() *api.Meeting {
	items := a.visibleMeetings()
	if i := slices.IndexFunc(items, func(m api.Meeting) bool { return m.ID == a.meetings.selected }); i >= 0 {
		return &items[i]
	}
	if def := meetingDefault(items, time.Now()); def != id.Nil {
		i := slices.IndexFunc(items, func(m api.Meeting) bool { return m.ID == def })
		return &items[i]
	}
	return nil
}

func (a *App) canCreateMeeting() bool {
	sp := a.selectedSpace()
	return sp != nil && !sp.ReadOnly && !a.isAdmin() && slices.Contains(sp.Capabilities, api.CapTasksManage) && a.conn == connOnline
}

func (a *App) selectMeeting(mid id.ID) {
	if a.meetings.selected != mid {
		a.meetings.tab = 0
		a.meetings.participant = id.Nil
	}
	a.meetings.selected = mid
	a.meetings.mobileDetail = true
	a.meetings.menuOpen = false
}

func (a *App) meetingsPage(c *ui.Context) {
	t := c.Theme()
	mobile := isMobile(c)
	if mobile && a.meetings.mobileDetail {
		if m := a.selectedMeeting(); m != nil && m.ID == a.meetings.selected {
			a.meetingMobileDetail(c, *m)
			return
		}
		a.meetings.mobileDetail = false
	}
	ui.Column(c).Fill().MinWidth(0).Children(func() {
		pad := float32(32)
		if mobile {
			pad = 16
		}
		ui.Row(c).FillWidth().Padding(20, pad, 16, pad).Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "Rapat").FontSize(22).Bold()
				sub := ""
				if sp := a.selectedSpace(); sp != nil {
					sub = sp.Name + " · "
				}
				if a.meetings.loaded {
					sub += fmt.Sprintf("%d rapat periode ini", len(a.meetings.items))
				} else {
					sub += "Memuat rapat…"
				}
				muted(c, sub).FontSize(13)
			})
			if pick := segmented(c, "Tampilkan rapat", []string{"Semua", "Saya diundang"}, map[bool]int{false: 0, true: 1}[a.meetings.mine]); pick >= 0 {
				a.meetings.mine = pick == 1
			}
			if a.canCreateMeeting() {
				if outlineButton(c.Key("meeting-new"), "Buat rapat", "plus", true).Disabled(a.meetings.busy).Clicked() {
					a.beginMeeting(nil)
				}
			}
		})
		if a.meetings.err != "" {
			ui.Text(c, a.meetings.err).FontSize(13).TextColor(t.Danger).Padding(0, pad, 8, pad)
		}
		ui.Box(c).FillWidth().Height(1).Background(t.Border)
		if mobile {
			ui.Scroll(c.Key("meetings-list")).Grow(1).MinHeight(0).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(8, 8, 24, 8).Children(func() { a.meetingList(c, true, false) })
			})
			return
		}
		listW := float32(340)
		if viewportMode(c) == layoutTablet {
			listW = 280
		}
		if w := a.chrome.preferences.MeetingListWidth; w > 0 {
			listW = w
		}
		// The detail keeps room to read (the sidebar and the detail's own
		// columns); the list gives way first.
		w, _ := c.Size()
		listW = min(listW, meetingListMax(w))
		narrow := listW < meetingListCompact
		ui.Row(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c.Key("meetings-list-column")).Width(listW).Shrink(0).FillHeight().MinHeight(0).Children(func() {
				ui.Scroll(c.Key("meetings-list")).Grow(1).MinHeight(0).FillWidth().Children(func() {
					pad := float32(12)
					if narrow {
						pad = 6
					}
					ui.Column(c).FillWidth().Padding(pad).Children(func() { a.meetingList(c, false, narrow) })
				})
				a.meetingListEdge(c, listW, w)
			})
			ui.Box(c).Width(1).FillHeight().Background(t.Border)
			ui.Scroll(c.Key("meeting-detail")).Grow(1).MinWidth(0).FillHeight().Children(func() {
				ui.Column(c).FillWidth().MaxWidth(1040).Padding(24, 32, 40, 32).Gap(16).Children(func() {
					if m := a.selectedMeeting(); m != nil {
						a.meetingDetail(c, *m, false)
					} else if a.meetings.loaded {
						a.meetingsEmpty(c)
					}
				})
			})
		})
	})
}

func (a *App) meetingsEmpty(c *ui.Context) {
	ui.Column(c).FillWidth().Gap(8).Padding(40, 0).Children(func() {
		ui.Text(c, "Belum ada rapat").FontSize(16).Bold()
		if a.meetings.mine {
			muted(c, "Tidak ada rapat yang mengundang kamu. Pilih Semua untuk melihat rapat lain di Space ini.").FontSize(13)
		} else if a.canCreateMeeting() {
			muted(c, "Buat rapat pertama: tanggal, peserta, dan pengingat. Notulennya bisa ditautkan dari Catatan.").FontSize(13)
		} else {
			muted(c, "Rapat yang dibuat pengurus Space ini akan muncul di sini.").FontSize(13)
		}
	})
}

// The Rapat page's list is dragged between meetingListNarrow, the dates
// alone, and meetingListWidest; below meetingListCompact it shows the
// dates only, a drag ending there snapping to the narrow width.
const (
	meetingListNarrow  float32 = 72
	meetingListCompact float32 = 180
	meetingListWidest  float32 = 640
)

// meetingListWidth is a saved width within the range, or 0 for the
// layout's own.
func meetingListWidth(w float32) float32 {
	if w <= 0 || w != w {
		return 0
	}
	return min(max(w, meetingListNarrow), meetingListWidest)
}

// meetingListMax is the widest the list may be in a window w wide: the
// sidebar and a readable detail keep their room.
func meetingListMax(w float32) float32 {
	return max(meetingListNarrow, min(meetingListWidest, w-640))
}

// meetingListEdge is the list's right edge, dragged (or moved with the
// arrow keys) to resize it; letting go keeps the width on the device.
func (a *App) meetingListEdge(c *ui.Context, shown, window float32) {
	edge := ui.Box(c.Key("meetings-list-resize")).Label("Ubah lebar daftar rapat").Tooltip("Tarik untuk mengubah lebar · panah kiri/kanan").
		Absolute().Right(0).Top(0).Width(6).FillHeight().Cursor(ui.CursorResizeEW).Focusable()
	holdTouchPan(edge)
	set := func(w float32) {
		a.chrome.preferences.MeetingListWidth = min(max(w, meetingListNarrow), meetingListMax(window))
	}
	dx, _, held := edge.Dragged()
	if held && dx != 0 {
		set(shown + dx)
	}
	if _, _, ended := edge.DragEnded(); ended {
		if a.chrome.preferences.MeetingListWidth < meetingListCompact {
			set(meetingListNarrow) // between the two, it goes to the dates
		}
		a.savePreferences(c)
	}
	step := float32(24)
	if shown <= meetingListCompact {
		step = meetingListCompact - meetingListNarrow // the dates, or a list again
	}
	if edge.Shortcut(0, ui.KeyLeft) {
		set(shown - step)
		a.savePreferences(c)
	}
	if edge.Shortcut(0, ui.KeyRight) {
		set(shown + step)
		a.savePreferences(c)
	}
	if edge.Hovered() || held || edge.FocusVisible() {
		edge.Background(c.Theme().Accent)
	}
}

// meetingList draws the grouped list; narrow, the dates alone.
func (a *App) meetingList(c *ui.Context, mobile, narrow bool) {
	t := c.Theme()
	now := c.Now()
	items := a.visibleMeetings()
	if a.meetings.loading && !a.meetings.loaded {
		ui.Spinner(c).Label("Memuat rapat")
		return
	}
	if a.meetings.loaded && len(items) == 0 {
		if mobile {
			ui.Column(c).Padding(0, 8).Children(func() { a.meetingsEmpty(c) })
		} else {
			muted(c, "Belum ada rapat.").Padding(8)
		}
		return
	}
	sel := id.Nil
	if !mobile {
		if m := a.selectedMeeting(); m != nil {
			sel = m.ID
		}
	}
	for _, s := range meetingSections(items, now) {
		if narrow {
			// The group as a rule between the dates, named on hover.
			ui.Box(c.Key(fmt.Sprint("group-", s.group))).FillWidth().Padding(10, 8, 6, 8).Tooltip(meetingGroupNames[s.group]).Children(func() {
				ui.Box(c).FillWidth().Height(1).Background(t.Border)
			})
		} else {
			ui.Row(c.Key(fmt.Sprint("group-", s.group))).FillWidth().Padding(14, 10, 6, 10).Children(func() {
				ui.Text(c, strings.ToUpper(meetingGroupNames[s.group])).FontSize(11).FontWeight(600).TextColor(faint(t)).Grow(1)
				ui.Text(c, fmt.Sprint(len(s.items))).Font(FontMono).FontSize(11).TextColor(faint(t))
			})
		}
		for _, m := range s.items {
			a.meetingRow(c, m, m.ID == sel, now, narrow)
		}
	}
}

func (a *App) meetingRow(c *ui.Context, m api.Meeting, selected bool, now time.Time, narrow bool) {
	t := c.Theme()
	loc := meetingLoc(m)
	start := m.StartsAt.In(loc)
	b := ui.ButtonBase(c.Key(m.ID)).Label(m.Title).FillWidth().Row().AlignItems(ui.Start).Gap(14).Padding(10, 12).MinHeight(56).Radius(10).Border(1, ui.RGBA(0, 0, 0, 0))
	if narrow {
		// The date alone; the title and time on hover.
		meta, _ := meetingRowMeta(m, now)
		b.Justify(ui.Center).Padding(10, 0).Tooltip(m.Title + " · " + meta)
	}
	switch {
	case selected:
		b.Background(accentSoft(t)).BorderColor(ui.RGBA(t.Accent.R, t.Accent.G, t.Accent.B, .45))
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.FocusRing(b.FocusVisible()).Children(func() {
		ui.Column(c).Width(32).Shrink(0).AlignItems(ui.Center).Gap(0).Children(func() {
			ui.Text(c, strings.ToUpper(shortDays[start.Weekday()])).FontSize(10).TextColor(faint(t))
			ui.Text(c, fmt.Sprintf("%02d", start.Day())).Font(FontMono).FontSize(18).FontWeight(500).TextColor(t.Text)
			if narrow {
				ui.Text(c, strings.ToUpper(noteMonths[start.Month()-1])).FontSize(10).TextColor(faint(t))
			}
		})
		if narrow {
			return
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			title := ui.Text(c, m.Title).FontSize(14).FontWeight(500).MaxLines(2)
			if m.Cancelled {
				title.TextColor(t.TextMuted)
			}
			meta, warn := meetingRowMeta(m, now)
			ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, meta).FontSize(12).TextColor(t.TextMuted).MaxLines(1).Shrink(1).MinWidth(0)
				if m.Cancelled {
					ui.Text(c, "Dibatalkan").FontSize(12).TextColor(t.Danger)
				}
				if warn != "" {
					ui.Text(c, warn).FontSize(12).TextColor(t.Warning)
				}
			})
		})
	})
	if b.Clicked() {
		a.selectMeeting(m.ID)
	}
}

// meetingDetail is the detail: status, title, the facts, the actions and
// the sub-tabs. On a phone the actions sit in the bottom bar instead.
func (a *App) meetingDetail(c *ui.Context, m api.Meeting, mobile bool) {
	t := c.Theme()
	now := c.Now()
	status, kind := meetingStatus(m, now)
	color := map[meetingStatusKind]ui.Color{statusSoon: t.Accent, statusLive: t.Success, statusDone: t.TextMuted, statusCancelled: t.Danger}[kind]
	if kind == statusSoon && m.StartsAt.Sub(now) > time.Hour {
		c.After(time.Minute)
	} else if kind == statusSoon {
		c.After(15 * time.Second)
	}
	ui.Column(c.Key("meeting-head")).FillWidth().Gap(6).Children(func() {
		ui.Text(c, status).FontSize(13).FontWeight(500).TextColor(color)
		ui.Text(c, m.Title).FontSize(22).Bold().FillWidth()
	})
	a.meetingFacts(c, m, mobile)
	if !mobile {
		ui.Row(c.Key("meeting-actions")).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			a.meetingPrimaryActions(c, m)
			a.meetingMoreMenu(c, m)
		})
	}
	if mobile && a.meetingRemindable(m, c.Now()) {
		label, ready := a.pingRemindLabel(m.ID, "peserta", c.Now())
		if !ready {
			c.After(pingRemindGap)
		}
		if outlineButton(c.Key("meeting-remind-mobile"), label, "ping", false).Height(44).FillWidth().Justify(ui.Center).Disabled(!ready || a.conn != connOnline).Clicked() {
			a.remindMeeting(m)
		}
	}
	if m.Timer != nil && !m.Cancelled {
		a.meetingTimerBar(c, m)
	}
	a.meetingTabBar(c, m)
	switch a.meetings.tab {
	case 1:
		a.meetingAttendance(c, m, mobile)
	case 2:
		a.meetingNotes(c, m)
	default:
		a.meetingOverview(c, m, mobile)
	}
}

// meetingFacts is the grid Waktu · Tempat · Tautan · Pengingat, two by two
// on a phone.
func (a *App) meetingFacts(c *ui.Context, m api.Meeting, mobile bool) {
	t := c.Theme()
	fact := func(key, label string, body func()) {
		grow := float32(1)
		if key == "when" {
			grow = 1.5
		}
		ui.Column(c.Key(key)).Grow(grow).Basis(0).MinWidth(140).Gap(4).Children(func() {
			ui.Text(c, label).FontSize(12).TextColor(t.TextMuted)
			body()
		})
	}
	ui.Column(c.Key("meeting-facts")).FillWidth().Gap(0).Children(func() {
		ui.Box(c).FillWidth().Height(1).Background(t.Border)
		ui.Row(c).FillWidth().Wrap().Gap(16).Padding(14, 0).Children(func() {
			fact("when", "Waktu", func() {
				ui.Text(c, meetingWhen(m)).Font(FontMono).FontSize(13)
				if m.EndsAt == nil {
					ui.Text(c, "Jam selesai belum diisi").FontSize(12).TextColor(faint(t))
				}
			})
			fact("where", "Tempat", func() {
				place := meetingPlace(m)
				if place == "" {
					ui.Text(c, "Belum diisi").FontSize(13).TextColor(faint(t))
				} else {
					ui.Text(c, place).FontSize(13)
				}
			})
			fact("link", "Tautan", func() {
				url := strings.TrimSpace(m.JoinURL)
				if url == "" {
					ui.Text(c, "Tidak ada").FontSize(13).TextColor(faint(t))
					return
				}
				b := ui.ButtonBase(c.Key("join")).Label("Buka tautan rapat").Tooltip(url).Row().Justify(ui.Start).AlignItems(ui.Center).FillWidth().MinWidth(0)
				b.FocusRing(b.FocusVisible()).Children(func() {
					txt := ui.Text(c, strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://")).FontSize(13).TextColor(t.Accent).MaxLines(1)
					if b.Hovered() {
						txt.Underline()
					}
				})
				if b.Clicked() && ui.SafeToOpen(url) {
					c.OpenURL(url)
				}
			})
			if !mobile {
				fact("remind", "Pengingat", func() { ui.Text(c, meetingReminders(m.ReminderMinutes)).FontSize(13) })
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(t.Border)
	})
}

// meetingPrimaryActions: Mulai rapat (the shared timer), Buka notulen and
// Ubah.
func (a *App) meetingPrimaryActions(c *ui.Context, m api.Meeting) {
	online := a.conn == connOnline
	if !m.Cancelled && m.Timer == nil && m.CanRunTimer {
		if outlineButton(c.Key("meeting-start"), "Mulai rapat", "play", true).Disabled(!online || a.notes.timerBusy).Tooltip("Mulai timer bersama dan buka presensi: semua yang membuka rapat ini melihat waktu yang sama").Clicked() {
			a.startMeeting(m)
		}
	}
	if a.meetingRemindable(m, c.Now()) {
		label, ready := a.pingRemindLabel(m.ID, "peserta", c.Now())
		if !ready {
			c.After(pingRemindGap)
		}
		if outlineButton(c.Key("meeting-remind"), label, "ping", false).Tooltip("Kirim ping tentang rapat ini ke pesertanya").Disabled(!ready || !online).Clicked() {
			a.remindMeeting(m)
		}
	}
	if m.NoteID != nil {
		if outlineButton(c.Key("meeting-note"), "Buka notulen", "note", false).Clicked() {
			a.openMeetingNote(m)
		}
	}
	if m.CanManage {
		b := ui.ButtonBase(c.Key("meeting-edit")).Label("Ubah").Row().AlignItems(ui.Center).Gap(8).Height(34).Padding(0, 10).Radius(8).TextColor(c.Theme().TextMuted)
		if b.Hovered() {
			b.Background(c.Theme().SurfaceHover).TextColor(c.Theme().Text)
		}
		b.Disabled(!online || a.meetings.busy).FocusRing(b.FocusVisible()).Children(func() {
			ui.Icon(c, spaceIcon("edit")).Size(15, 15)
			ui.Text(c, "Ubah").FontSize(13)
		})
		if b.Clicked() {
			a.beginMeeting(&m)
		}
	}
}

func (a *App) openMeetingNote(m api.Meeting) {
	if m.NoteID == nil {
		return
	}
	a.chrome.tab = "Catatan"
	a.ensureNotes()
	a.openNote(*m.NoteID)
}

// meetingCanSummarize: the meeting has a note the user may steer (the
// server checks the note's permission when it is sent).
func meetingCanSummarize(m api.Meeting) bool {
	return m.NoteID != nil && (m.CanManage || m.CanRunTimer)
}

func (a *App) summarizeMeeting(m api.Meeting) {
	if m.NoteID != nil {
		a.loadNoteSummary(*m.NoteID)
	}
}

// meetingMoreMenu is the … of the detail: copy the link, send the summary,
// cancel or make active again.
func (a *App) meetingMoreMenu(c *ui.Context, m api.Meeting) {
	t := c.Theme()
	_, summaryOK := a.noteSummaryService()
	hasLink := strings.TrimSpace(m.JoinURL) != ""
	canSummary := summaryOK && meetingCanSummarize(m) && !a.offlineMode()
	if !hasLink && !canSummary && !m.CanManage {
		return
	}
	anchor := spaceIconButton(c.Key("meeting-more"), "Lainnya", "more")
	if anchor.Clicked() {
		a.meetings.menuOpen = !a.meetings.menuOpen
	}
	popover(c.Key("meeting-menu"), anchor, &a.meetings.menuOpen, 260, func() {
		item := func(key, label, icon string, danger bool) bool {
			b := ui.ButtonBase(c.Key(key)).Label(label).FillWidth().Row().AlignItems(ui.Center).Gap(10).Height(34).Padding(0, 10).Radius(8).TextColor(t.Text)
			if danger {
				b.TextColor(t.Danger)
			}
			if b.Hovered() {
				b.Background(t.SurfaceHover)
			}
			b.FocusRing(b.FocusVisible()).Children(func() {
				ui.Icon(c, spaceIcon(icon)).Size(16, 16)
				ui.Text(c, label).FontSize(13)
			})
			return b.Clicked()
		}
		if hasLink && item("copy", "Salin tautan rapat", "link", false) {
			c.WriteClipboard(strings.TrimSpace(m.JoinURL))
			a.meetings.menuOpen = false
			a.meetings.toast = "Tautan rapat disalin."
		}
		if canSummary && item("wa", "Kirim ringkasan ke WhatsApp", "whatsapp", false) {
			a.meetings.menuOpen = false
			a.summarizeMeeting(m)
		}
		if m.CanManage && a.conn == connOnline {
			if m.Cancelled {
				if item("restore", "Aktifkan kembali", "undo", false) {
					a.meetings.menuOpen = false
					a.setMeetingCancelled(m, false)
				}
			} else if item("cancel", "Batalkan rapat…", "close", true) {
				a.meetings.menuOpen = false
				a.meetings.confirmOpen, a.meetings.confirmID = true, m.ID
			}
		}
	})
}

func (a *App) meetingCancelDialog(c *ui.Context, m api.Meeting) {
	t := c.Theme()
	ui.DialogBase(c.Key("meeting-cancel"), &a.meetings.confirmOpen, func(backdrop, panel ui.Element) {
		dialogMotion(backdrop, panel)
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(min(float32(440), mustWidth(c)-32)).Padding(20).Gap(12).Radius(14).Background(t.Surface).Border(1, t.Border).Label("Batalkan rapat").Children(func() {
			ui.Text(c, "Batalkan rapat ini?").FontSize(16).Bold()
			ui.Text(c, m.Title+" · "+meetingWhen(m)).FontSize(13).TextColor(t.TextMuted)
			ui.Text(c, "Rapat tetap ada di daftar dengan tanda Dibatalkan, dan bisa diaktifkan kembali dari menu yang sama.").FontSize(13).LineHeight(1.45)
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
				if spaceButton(c.Key("cancel-back"), "Kembali", "", false).Border(1, t.Border).Clicked() {
					a.meetings.confirmOpen = false
				}
				b := dangerDisabled(c, dangerButton(c, "Batalkan rapat", ""), a.meetings.busy)
				if b.Clicked() && !a.meetings.busy {
					a.setMeetingCancelled(m, true)
				}
			})
		})
	})
}

// meetingTimerBar shows the shared timer while it runs: the running time,
// who steers it and, for them, Jeda / Lanjutkan and Hentikan. The agenda
// steps are in the note's Rapat panel, where the agenda is.
func (a *App) meetingTimerBar(c *ui.Context, m api.Meeting) {
	t := c.Theme()
	now := c.Now()
	tm := sharedNoteTimer(*m.Timer, a.meetings.skew)
	paused := !tm.pausedAt.IsZero()
	if !paused {
		c.After(time.Second)
	}
	ui.Row(c.Key("meeting-timer")).FillWidth().Wrap().Gap(12).Padding(12, 16).Radius(10).Border(1, t.Border).Background(t.Surface).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, spaceIcon("timer")).Size(18, 18)
		ui.Text(c, noteClock(tm.running(now))).Font(FontMono).FontSize(20).FontWeight(600)
		sub := "Timer bersama berjalan"
		if paused {
			sub = "Timer bersama dijeda"
		}
		if m.Timer.Agenda > 0 {
			sub += fmt.Sprintf(" · agenda %d", m.Timer.Agenda+1)
		}
		if by := m.Timer.UpdatedBy.DisplayName; by != "" {
			sub += " · diatur " + by
		}
		muted(c, sub).FontSize(13).Grow(1).MinWidth(0)
		if !m.CanRunTimer {
			return
		}
		busy := a.notes.timerBusy || a.conn != connOnline
		if paused {
			if outlineButton(c.Key("timer-resume"), "Lanjutkan", "play", false).Height(30).Disabled(busy).Clicked() {
				a.runMeetingTimer(m.ID, m.TimerVersion, api.TimerResume)
			}
		} else if outlineButton(c.Key("timer-pause"), "Jeda", "pause", false).Height(30).Disabled(busy).Clicked() {
			a.runMeetingTimer(m.ID, m.TimerVersion, api.TimerPause)
		}
		if outlineButton(c.Key("timer-stop"), "Hentikan", "close", false).Height(30).Disabled(busy).Clicked() {
			a.runMeetingTimer(m.ID, m.TimerVersion, api.TimerStop)
		}
	})
	if a.notes.timerErr != "" {
		ui.Text(c, a.notes.timerErr).FontSize(12).TextColor(t.Danger)
	}
}

func (a *App) meetingTabBar(c *ui.Context, m api.Meeting) {
	t := c.Theme()
	tally := meetingTallyOf(m)
	ui.Column(c.Key("meeting-tabs")).FillWidth().Gap(0).Children(func() {
		ui.Row(c).FillWidth().Gap(4).Children(func() {
			for i, name := range meetingTabs {
				label := name
				if i == 1 && len(m.Participants) > 0 {
					label = fmt.Sprintf("%s · %d/%d", name, tally.present, len(m.Participants))
				}
				b := ui.ButtonBase(c.Key(name)).Label(label).Column().AlignItems(ui.Center).Gap(0).Padding(0, 12).Height(40).Justify(ui.End).TextColor(t.TextMuted)
				on := a.meetings.tab == i
				if on {
					b.TextColor(t.Text)
				} else if b.Hovered() {
					b.TextColor(t.Text)
				}
				b.FocusRing(b.FocusVisible()).Children(func() {
					txt := ui.Text(c, label).FontSize(14).MaxLines(1).Padding(0, 0, 10, 0)
					if on {
						txt.FontWeight(600)
					}
					ink := ui.Box(c).FillWidth().Height(2).Radius(1)
					if on {
						ink.Background(t.Accent)
					}
				})
				if b.Clicked() {
					a.meetings.tab = i
					a.meetings.participant = id.Nil
				}
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(t.Border)
	})
}

// meetingOverview is Ringkasan: the purpose and agenda beside the people.
func (a *App) meetingOverview(c *ui.Context, m api.Meeting, mobile bool) {
	t := c.Theme()
	purpose := func() {
		col := ui.Column(c.Key("purpose")).MinWidth(0).Gap(8)
		if mobile {
			col.FillWidth()
		} else {
			col.Grow(1).Basis(0)
		}
		col.Children(func() {
			ui.Text(c, "TUJUAN DAN AGENDA").FontSize(11).FontWeight(600).TextColor(faint(t))
			if d := strings.TrimSpace(m.Description); d != "" {
				ui.Text(c, d).FontSize(14).LineHeight(1.55).Selectable().FillWidth()
			} else {
				muted(c, "Belum ada tujuan atau agenda.").FontSize(13)
			}
			if mobile {
				ui.Text(c, "Pengingat: "+meetingReminders(m.ReminderMinutes)).FontSize(12).TextColor(t.TextMuted)
			}
		})
	}
	people := func() {
		w := float32(320)
		col := ui.Column(c.Key("people")).Gap(0).Shrink(0)
		if mobile {
			col.FillWidth()
		} else {
			col.Width(w)
		}
		col.Children(func() {
			ui.Text(c, fmt.Sprintf("PESERTA · %d", len(m.Participants))).FontSize(11).FontWeight(600).TextColor(faint(t)).Padding(0, 0, 8, 0)
			if len(m.Participants) == 0 {
				muted(c, "Belum ada peserta.").FontSize(13)
			}
			for _, p := range m.Participants {
				ui.Row(c.Key(p.UserID)).FillWidth().Gap(10).Padding(8, 0).AlignItems(ui.Center).Children(func() {
					avatar(c, p.DisplayName, 28)
					ui.Text(c, p.DisplayName).FontSize(14).Grow(1).MinWidth(0).MaxLines(1)
					status := ui.Text(c, meetingStatusLabel(p.AttendanceStatus)).FontSize(12).TextColor(t.TextMuted)
					if p.AttendanceStatus == "present" {
						status.TextColor(t.Success)
					}
				})
				ui.Box(c.Key(fmt.Sprint(p.UserID, "-rule"))).FillWidth().Height(1).Background(t.Border)
			}
			if m.OrganizerID == a.user.ID && len(m.Participants) > 0 {
				b := ui.ButtonBase(c.Key("to-attendance")).Label("Catat kehadiran").Row().AlignItems(ui.Center).Gap(4).Padding(10, 0).TextColor(t.Accent)
				b.FocusRing(b.FocusVisible()).Children(func() {
					ui.Text(c, "Catat kehadiran").FontSize(13)
					ui.Icon(c, spaceIcon("right")).Size(14, 14)
				})
				if b.Clicked() {
					a.meetings.tab = 1
				}
			}
		})
	}
	if mobile {
		ui.Column(c.Key("overview")).FillWidth().Gap(20).Children(func() { purpose(); people() })
		return
	}
	ui.Row(c.Key("overview")).FillWidth().Gap(40).AlignItems(ui.Start).Children(func() { purpose(); people() })
}

// meetingAttendance is Kehadiran in "mode presensi di tempat" (canvas
// 53ef1346e34e, design 11): one row a person, Hadir / Izin / Tidak hadir
// right in the row for the organizer (the only one the server lets record
// it), the arrival and note under the name. The line above the rows and
// the message line of every row always take their place, so a hint, an
// error or "Tersimpan" never moves a row (audit F06).
func (a *App) meetingAttendance(c *ui.Context, m api.Meeting, mobile bool) {
	t := c.Theme()
	now := c.Now()
	tally := meetingTallyOf(m)
	organizer := m.OrganizerID == a.user.ID
	can := organizer && m.CanManage && !m.Cancelled && a.conn == connOnline
	ui.Column(c.Key("attendance")).FillWidth().Gap(0).Children(func() {
		ui.Text(c, fmt.Sprintf("%d hadir · %d izin · %d tidak hadir · %d belum dicatat", tally.present, tally.excused, tally.absent, tally.unrecorded)).FontSize(13).TextColor(t.TextMuted).Padding(0, 0, 8, 0)
		if organizer && !m.Cancelled {
			title, body, icon := meetingAttendanceBanner(m, now.Add(a.meetings.skew))
			ui.Row(c.Key("attendance-banner")).Label(title).FillWidth().Gap(10).AlignItems(ui.Center).Padding(10, 14).Margin(0, 0, 8, 0).Radius(10).Background(t.Surface).Border(1, t.Border).Children(func() {
				ui.Icon(c, spaceIcon(icon)).Size(18, 18).TextColor(t.TextMuted).Shrink(0)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, title).FontSize(13).FontWeight(600)
					muted(c, body).FontSize(12).MaxLines(2)
				})
			})
		} else if !organizer {
			muted(c, "Kehadiran dicatat penyelenggara rapat.").FontSize(12).Padding(0, 0, 8, 0)
		}
		if len(m.Participants) == 0 {
			muted(c, "Belum ada peserta. Tambahkan lewat Ubah.").FontSize(13)
		}
		for _, p := range m.Participants {
			a.meetingAttendanceRow(c, m, p, can, mobile, now)
		}
	})
}

// meetingAttendanceBanner is the line above the rows for the organizer:
// open since Mulai rapat or the scheduled start, or when Hadir opens.
func meetingAttendanceBanner(m api.Meeting, now time.Time) (title, body, icon string) {
	loc := meetingLoc(m)
	if _, ok := meetingArrivalDefault(m, now); ok {
		if m.Timer != nil && m.Timer.StartedAt.Before(m.StartsAt) {
			return "Presensi dibuka", "Sejak Mulai rapat pukul " + meetingClock(m.Timer.StartedAt.In(loc)) + ". Ketuk status tiap peserta; tersimpan otomatis.", "users"
		}
		return "Presensi dibuka", "Ketuk status tiap peserta; tersimpan otomatis.", "users"
	}
	return "Presensi belum dibuka", "Hadir bisa dicatat setelah Mulai rapat atau pukul " + meetingClock(m.StartsAt.In(loc)) + "; Izin bisa dicatat sekarang.", "clock"
}

// meetingRowNote is what the message line of one attendance row says.
type meetingRowNote struct {
	text string
	err  bool
}

func (a *App) meetingAttendanceRow(c *ui.Context, m api.Meeting, p api.MeetingParticipant, can, mobile bool, now time.Time) {
	t := c.Theme()
	loc := meetingLoc(m)
	editing := a.meetings.participant == p.UserID
	info := func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, p.DisplayName).FontSize(14).MaxLines(1)
			parts := []string{}
			if p.ArrivedAt != nil {
				parts = append(parts, "datang "+meetingClock(p.ArrivedAt.In(loc)))
			}
			if n := strings.TrimSpace(p.AttendanceNote); n != "" {
				parts = append(parts, n)
			}
			if len(parts) > 0 {
				line := strings.Join(parts, " · ")
				if can {
					b := ui.ButtonBase(c.Key("edit-line")).Label("Ubah waktu datang atau catatan").Tooltip("Ubah waktu datang atau catatan").Row().Justify(ui.Start).MinWidth(0)
					b.FocusRing(b.FocusVisible()).Children(func() {
						txt := ui.Text(c, line).FontSize(12).TextColor(t.TextMuted).MaxLines(1)
						if b.Hovered() {
							txt.Underline()
						}
					})
					if b.Clicked() {
						a.beginAttendanceEdit(m, p, p.AttendanceStatus)
					}
				} else {
					ui.Text(c, line).FontSize(12).TextColor(t.TextMuted).MaxLines(2)
				}
			} else if !can {
				ui.Text(c, meetingStatusLabel(p.AttendanceStatus)).FontSize(12).TextColor(t.TextMuted)
			}
		})
	}
	choice := func() {
		if !can {
			if mobile {
				return
			}
			s := ui.Text(c, meetingStatusLabel(p.AttendanceStatus)).FontSize(13).TextColor(t.TextMuted)
			if p.AttendanceStatus == "present" {
				s.TextColor(t.Success)
			}
			return
		}
		statuses := []string{"present", "excused", "absent"}
		pick := attendanceSegment(c, p, slices.Index(statuses, p.AttendanceStatus), mobile)
		if pick < 0 || a.meetings.busy {
			return
		}
		status := statuses[pick]
		if status == p.AttendanceStatus {
			a.beginAttendanceEdit(m, p, status)
			return
		}
		if status == "present" && p.ArrivedAt == nil {
			if _, ok := meetingArrivalDefault(m, now.Add(a.meetings.skew)); !ok {
				a.meetings.noteRow(p.UserID, "Tekan Mulai rapat dulu, atau tunggu pukul "+meetingClock(m.StartsAt.In(loc))+".", true)
				return
			}
			// The server takes when the meeting began, by its own clock.
			a.attendance(m.ID, p.UserID, m.Version, status, "", p.AttendanceNote)
			return
		}
		arrival := ""
		if status == "present" {
			arrival = p.ArrivedAt.In(loc).Format("2006-01-02 15:04")
		}
		a.attendance(m.ID, p.UserID, m.Version, status, arrival, p.AttendanceNote)
	}
	message := func(indent float32) {
		note := a.meetings.rowNotes[p.UserID]
		if a.meetings.busy && a.meetings.saving == p.UserID {
			note = meetingRowNote{text: "Menyimpan…"}
		}
		ui.Row(c.Key("row-note")).FillWidth().Height(20).Gap(6).AlignItems(ui.Center).Padding(0, 0, 0, indent).Children(func() {
			if note.text == "" {
				return
			}
			color := t.TextMuted
			if note.err {
				color = t.Danger
				ui.Icon(c, spaceIcon("alert")).Size(14, 14).TextColor(color).Shrink(0)
			}
			ui.Text(c, note.text).FontSize(12).TextColor(color).MaxLines(1)
		})
	}
	ui.Column(c.Key(p.UserID)).FillWidth().Gap(0).Children(func() {
		if mobile {
			ui.Column(c).FillWidth().Gap(8).Padding(12, 0, 4, 0).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					avatar(c, p.DisplayName, 32)
					info()
				})
				choice()
				message(0)
			})
		} else {
			ui.Column(c).FillWidth().Gap(2).Padding(10, 0, 4, 0).Children(func() {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					avatar(c, p.DisplayName, 32)
					info()
					choice()
				})
				message(44)
			})
		}
		if editing && can {
			a.meetingAttendanceEditor(c, m, p)
		}
		ui.Box(c).FillWidth().Height(1).Background(t.Border)
	})
}

// attendanceSegment is Hadir / Izin / Tidak hadir of one person: 40 px
// tall, 44 and the full width on a phone; the chosen one is tinted in its
// status colour, bold and checked. It returns the option clicked, or -1.
func attendanceSegment(c *ui.Context, p api.MeetingParticipant, selected int, mobile bool) int {
	t := c.Theme()
	clicked := -1
	h := float32(40)
	if mobile {
		h = 44
	}
	row := ui.Row(c.Key("status")).Label("Kehadiran "+p.DisplayName).Height(h).Radius(10).Border(1, t.Border).Gap(0).Shrink(0)
	if mobile {
		row.FillWidth()
	}
	row.Children(func() {
		for i, o := range []string{"Hadir", "Izin", "Tidak hadir"} {
			if i > 0 {
				ui.Box(c.Key(fmt.Sprint("sep", i))).Width(1).FillHeight().Background(t.Border)
			}
			b := ui.ButtonBase(c.Key(i)).Label(o).FillHeight().Padding(0, 14).Row().Gap(6).Center().TextColor(t.TextMuted)
			if mobile {
				b.Grow(1).Basis(0)
			} else {
				b.MinWidth(88)
			}
			switch i {
			case 0:
				b.Radius(9, 0, 0, 9)
			case 2:
				b.Radius(0, 9, 9, 0)
			}
			on := i == selected
			if on {
				color := []ui.Color{t.Success, t.Warning, t.Danger}[i]
				b.Background(spaceMix(color, t.Surface, .2)).TextColor(t.Text)
			} else if b.Hovered() {
				b.Background(t.SurfaceHover).TextColor(t.Text)
			}
			b.FocusRing(b.FocusVisible()).Children(func() {
				if on {
					ui.Icon(c, spaceIcon("check")).Size(14, 14)
				}
				txt := ui.Text(c, o).FontSize(13).MaxLines(1)
				if on {
					txt.FontWeight(600)
				}
			})
			if b.Clicked() {
				clicked = i
			}
		}
	})
	return clicked
}

// noteRow sets the message line of one attendance row.
func (s *meetingsState) noteRow(uid id.ID, text string, err bool) {
	if s.rowNotes == nil {
		s.rowNotes = map[id.ID]meetingRowNote{}
	}
	s.rowNotes[uid] = meetingRowNote{text: text, err: err}
}

// startMeeting is Mulai rapat: the shared timer starts, and for the
// organizer Kehadiran opens, where Hadir is taken from now on (design 11).
func (a *App) startMeeting(m api.Meeting) {
	a.runMeetingTimer(m.ID, m.TimerVersion, api.TimerStart)
	if m.OrganizerID == a.user.ID && m.CanManage && len(m.Participants) > 0 {
		a.meetings.tab = 1
	}
}

// beginAttendanceEdit opens the arrival and note of one person under the
// row, for the status chosen.
func (a *App) beginAttendanceEdit(m api.Meeting, p api.MeetingParticipant, status string) {
	if a.meetings.participant == p.UserID {
		a.meetings.participant = id.Nil
		return
	}
	a.meetings.participant = p.UserID
	a.meetings.note = p.AttendanceNote
	a.meetings.arrival = ""
	at := p.ArrivedAt
	if at == nil {
		if def, ok := meetingArrivalDefault(m, time.Now().Add(a.meetings.skew)); ok {
			at = &def
		}
	}
	if at != nil {
		a.meetings.arrival = at.In(meetingLoc(m)).Format("2006-01-02 15:04")
	}
}

func (a *App) meetingAttendanceEditor(c *ui.Context, m api.Meeting, p api.MeetingParticipant) {
	t := c.Theme()
	ui.Column(c.Key("editor")).FillWidth().Gap(10).Padding(12, 14).Margin(0, 0, 12, 0).Radius(10).Background(t.Surface).Border(1, t.Border).Children(func() {
		if p.AttendanceStatus == "present" || p.AttendanceStatus == "" || p.AttendanceStatus == "unrecorded" {
			ui.Field(c, "Waktu datang · zona "+m.TimeZone, func() {
				ui.TextInput(c.Key("arrival"), &a.meetings.arrival).Label("Waktu datang").Placeholder("2026-11-05 19:00").FillWidth()
			})
		}
		ui.Field(c, "Catatan · opsional", func() {
			ui.TextInput(c.Key("attendance-note"), &a.meetings.note).Label("Catatan kehadiran").Placeholder("Contoh: terlambat karena kelas").FillWidth()
		})
		ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			status := p.AttendanceStatus
			if status == "" || status == "unrecorded" {
				status = "present"
			}
			if outlineButton(c.Key("save"), "Simpan", "check", true).Height(30).Disabled(a.meetings.busy).Clicked() {
				arrival := ""
				if status == "present" {
					arrival = a.meetings.arrival
				}
				a.attendance(m.ID, p.UserID, m.Version, status, arrival, a.meetings.note)
			}
			if outlineButton(c.Key("close"), "Batal", "", false).Height(30).Clicked() {
				a.meetings.participant = id.Nil
			}
			ui.Box(c).Grow(1)
			if p.AttendanceStatus != "" && p.AttendanceStatus != "unrecorded" {
				b := ui.ButtonBase(c.Key("clear")).Label("Hapus catatan hadir").Padding(4, 6).Radius(6).TextColor(t.Danger)
				b.FocusRing(b.FocusVisible()).Children(func() { ui.Text(c, "Hapus catatan hadir").FontSize(12) })
				if b.Clicked() && !a.meetings.busy {
					a.attendance(m.ID, p.UserID, m.Version, "unrecorded", "", "")
				}
			}
		})
	})
}

// meetingNotes is Notulen: the linked note, opening it and sending its
// summary; without one, how to add it.
func (a *App) meetingNotes(c *ui.Context, m api.Meeting) {
	t := c.Theme()
	ui.Column(c.Key("notes")).FillWidth().Gap(12).Children(func() {
		if m.NoteID == nil {
			muted(c, "Belum ada notulen terkait rapat ini.").FontSize(13)
			if m.CanManage {
				ui.Row(c).Wrap().Gap(8).Children(func() {
					if outlineButton(c.Key("link-note"), "Tautkan notulen", "link", false).Disabled(a.conn != connOnline).Clicked() {
						a.beginMeeting(&m)
					}
					if outlineButton(c.Key("new-note"), "Buat notulensi di Catatan", "plus", false).Clicked() {
						a.chrome.tab = "Catatan"
						a.ensureNotes()
						a.beginNote()
						a.notes.templateKind = api.TemplateMeeting
						a.notes.newTitle = "Notulensi · " + m.Title
						// Linked to this meeting, not the next one (createNote).
						a.notes.share.meetingID = m.ID
					}
				})
				muted(c, "Catatan baru langsung tertaut ke rapat ini.").FontSize(12)
			}
			return
		}
		title := "Notulen rapat"
		if i := slices.IndexFunc(a.meetings.notes, func(n api.Note) bool { return n.ID == *m.NoteID }); i >= 0 {
			title = a.meetings.notes[i].Title
		}
		ui.Row(c).FillWidth().Gap(12).Padding(14, 16).Radius(10).Border(1, t.Border).Background(t.Surface).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, spaceIcon("note")).Size(18, 18)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, title).FontSize(14).FontWeight(500).MaxLines(1)
				muted(c, "Agenda dengan durasi, keputusan, dan action item ditulis di sini.").FontSize(12)
			})
			if outlineButton(c.Key("open-note"), "Buka", "note", false).Height(30).Clicked() {
				a.openMeetingNote(m)
			}
		})
		if _, ok := a.noteSummaryService(); ok && meetingCanSummarize(m) && !a.offlineMode() {
			ui.Row(c).FillWidth().Wrap().Gap(12).AlignItems(ui.Center).Children(func() {
				if outlineButton(c.Key("wa-summary"), "Kirim ringkasan ke WhatsApp", "whatsapp", false).Disabled(a.notes.summary.busy).Clicked() {
					a.summarizeMeeting(m)
				}
				muted(c, "Keputusan dan action item (PJ + tenggat) dikirim bot ke grup WhatsApp divisi. Kamu melihat pesannya dulu.").FontSize(12).Grow(1).Basis(0).MinWidth(200)
			})
		}
	})
}

// meetingMobileDetail is the phone's detail page: back, the detail, and
// the actions in a bar at the bottom.
func (a *App) meetingMobileDetail(c *ui.Context, m api.Meeting) {
	t := c.Theme()
	ui.Column(c.Key("meeting-mobile")).Fill().MinWidth(0).Children(func() {
		ui.Row(c).FillWidth().Height(48).Padding(0, 4).Gap(4).AlignItems(ui.Center).Children(func() {
			if spaceIconButton(c.Key("meeting-back"), "Kembali ke daftar rapat", "left").Size(44, 44).Clicked() {
				a.meetings.mobileDetail = false
				a.meetings.menuOpen = false
			}
			ui.Text(c, "Rapat").FontSize(15).FontWeight(600).Grow(1)
			a.meetingMoreMenu(c, m)
		})
		ui.Box(c).FillWidth().Height(1).Background(t.Border)
		if a.meetings.err != "" {
			ui.Text(c, a.meetings.err).FontSize(13).TextColor(t.Danger).Padding(8, 16)
		}
		ui.Scroll(c.Key("meeting-mobile-body")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(16, 16, 24, 16).Gap(16).Children(func() { a.meetingDetail(c, m, true) })
		})
		online := a.conn == connOnline
		start := !m.Cancelled && m.Timer == nil && m.CanRunTimer
		if !start && m.NoteID == nil && !m.CanManage {
			return
		}
		ui.Box(c).FillWidth().Height(1).Background(t.Border)
		ui.Row(c.Key("meeting-bar")).FillWidth().Gap(8).Padding(10, 16).Background(t.Surface).Children(func() {
			if start {
				if outlineButton(c.Key("bar-start"), "Mulai rapat", "play", true).Height(44).Grow(1).Justify(ui.Center).Disabled(!online || a.notes.timerBusy).Clicked() {
					a.startMeeting(m)
				}
			}
			if m.NoteID != nil {
				b := outlineButton(c.Key("bar-note"), "Notulen", "note", false).Height(44).Justify(ui.Center)
				if !start {
					b.Grow(1)
				}
				if b.Clicked() {
					a.openMeetingNote(m)
				}
			}
			if m.CanManage {
				b := outlineButton(c.Key("bar-edit"), "Ubah", "edit", false).Height(44).Justify(ui.Center).Disabled(!online || a.meetings.busy)
				if !start && m.NoteID == nil {
					b.Grow(1)
				}
				if b.Clicked() {
					a.beginMeeting(&m)
				}
			}
		})
	})
}
