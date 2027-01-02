package appui

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Synthetic delivery source kinds for Ace & OS birthday notifications.
const (
	BirthdayDeliveryConfirm = "birthday_confirm"
	BirthdayDeliverySummary = "birthday_summary"
)

// birthdayPendingConfirm remembers a today's birthday whose WhatsApp link was
// opened by a Kaderisasi member who then closed the dialog before confirming.
// Stored on App so Ace can keep offering a quick confirm action even after
// leaving the Program Kerja tab.
type birthdayPendingConfirm struct {
	PeriodID   id.ID
	SpaceID    id.ID
	DivisionID id.ID
	PersonID   id.ID
	Name       string
	Date       string
	At         time.Time
}

// birthdaySummaryBadge tracks today's unconfirmed birthday count for the
// active period's Kaderisasi Space (never for BPH monitors).
type birthdaySummaryBadge struct {
	PeriodID   id.ID
	SpaceID    id.ID
	DivisionID id.ID
	TodayDate  string
	Today      int
	Done       int
	UpdatedAt  time.Time
}

type birthdayAceState struct {
	pending       *birthdayPendingConfirm
	confirmBusy   bool
	summary       birthdaySummaryBadge
	bellReadDate  string
	notifiedDate  string
	checkedPeriod id.ID
	loading       bool
}

// kaderBirthdaySpace returns the active period's writable Kaderisasi division
// Space for the current account, or nil for BPH/monitors/other divisions.
func (a *App) kaderBirthdaySpace() *api.Space {
	for i := range a.access.spaces {
		sp := &a.access.spaces[i]
		if !a.birthdayAllowed(sp) || birthdayReadOnly(sp) {
			continue
		}
		if len(sp.Divisions) == 1 && (sp.Divisions[0].Slug == "kader" || sp.Divisions[0].Slug == "kaderisasi") {
			return sp
		}
	}
	return nil
}

func (a *App) birthdayService() (birthdayAPI, bool) {
	if live, ok := a.api.(*client.Client); ok {
		return live.AccountSession(), true
	}
	svc, ok := a.api.(birthdayAPI)
	return svc, ok
}

// recordBirthdayPending saves a pending confirmation when a Kaderisasi member
// opens WhatsApp for today's birthday and closes the dialog before confirming,
// and fires a friendly device/Ace notification when a.Notifications is wired.
func (a *App) recordBirthdayPending(periodID, spaceID, divisionID, personID id.ID, name, date string, now time.Time) {
	if periodID == id.Nil || divisionID == id.Nil || personID == id.Nil || name == "" || date == "" {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}
	a.birthdayAce.pending = &birthdayPendingConfirm{
		PeriodID:   periodID,
		SpaceID:    spaceID,
		DivisionID: divisionID,
		PersonID:   personID,
		Name:       name,
		Date:       date,
		At:         now,
	}
	if a.Notifications == nil || a.user.ID == id.Nil {
		return
	}
	sink := a.Notifications
	uid := a.user.ID
	sid := spaceID
	delivery := api.Delivery{
		ID:          id.New(),
		SourceKind:  BirthdayDeliveryConfirm,
		SourceID:    personID,
		SpaceID:     &sid,
		Title:       fmt.Sprintf("Sudah kirim ucapan ke %s?", name),
		Body:        "Konfirmasi agar pengingat susulan berhenti.",
		Channel:     "device",
		TimeZone:    timeutil.DefaultZoneName,
		ScheduledAt: now,
		AvailableAt: now,
	}
	a.async(func() func() {
		_ = sink.Notify(uid, delivery)
		return nil
	})
}

func (a *App) clearBirthdayPending(personID id.ID) {
	if a.birthdayAce.pending == nil {
		return
	}
	if personID == id.Nil || a.birthdayAce.pending.PersonID == personID {
		a.birthdayAce.pending = nil
	}
}

// DismissBirthdayPending hides the pending confirm prompt ("Nanti").
func (a *App) DismissBirthdayPending(personID id.ID) {
	a.clearBirthdayPending(personID)
}

// ConfirmBirthdayPending directly confirms the pending birthday greeting from
// Ace (Pulau Ace HP, Dynamic Island desktop, or bell card).
func (a *App) ConfirmBirthdayPending(personID id.ID) {
	p := a.birthdayAce.pending
	if p == nil || a.birthdayAce.confirmBusy {
		return
	}
	if personID != id.Nil && p.PersonID != personID {
		return
	}
	svc, ok := a.birthdayService()
	if !ok {
		a.toast("Layanan ulang tahun belum tersedia.", nil)
		return
	}
	pending := *p
	gen := a.gen
	a.birthdayAce.confirmBusy = true
	a.async(func() func() {
		d, err := svc.BirthdayAction(context.Background(), pending.PeriodID, pending.DivisionID, api.BirthdayAction{
			Action:   "confirm",
			PersonID: pending.PersonID,
			Date:     pending.Date,
		})
		return func() {
			if gen != a.gen {
				return
			}
			a.birthdayAce.confirmBusy = false
			if err != nil {
				a.toast("Belum dapat mencatat ucapan: "+a.accessFailure(err), nil)
				return
			}
			a.clearBirthdayPending(pending.PersonID)
			if today, perr := time.Parse(time.DateOnly, d.Today); perr == nil {
				current, done := birthdayPeople(d, today.Format("01-02"))
				next, _ := birthdayPeople(d, today.AddDate(0, 0, 1).Format("01-02"))
				counts := birthdayCounts{day: today, today: len(current), done: done, tomorrow: len(next)}
				a.syncBirthdayAceCounts(pending.PeriodID, pending.SpaceID, pending.DivisionID, false, d.Today, counts)
				if a.birthday != nil && a.birthday.period == pending.PeriodID && a.birthday.division == pending.DivisionID && !a.birthday.monitor {
					a.birthday.counts = counts
					if !a.birthday.closed {
						a.birthday.data = d
						a.birthday.loaded = true
						a.birthday.views = birthdayViews(d.People)
					}
				}
			}
			a.toast("Ucapan untuk "+pending.Name+" dicatat", nil)
		}
	})
}

// syncBirthdayAceCounts updates the unconfirmed-today summary for Kaderisasi
// members (never BPH monitors) and triggers at most 1 OS notification per day.
func (a *App) syncBirthdayAceCounts(periodID, spaceID, divisionID id.ID, monitor bool, todayDate string, counts birthdayCounts) {
	if monitor || todayDate == "" || periodID == id.Nil || spaceID == id.Nil || divisionID == id.Nil {
		return
	}
	sp := a.kaderBirthdaySpace()
	if sp == nil || sp.ID != spaceID || sp.PeriodID != periodID {
		return
	}
	a.birthdayAce.summary = birthdaySummaryBadge{
		PeriodID:   periodID,
		SpaceID:    spaceID,
		DivisionID: divisionID,
		TodayDate:  todayDate,
		Today:      counts.today,
		Done:       counts.done,
		UpdatedAt:  time.Now(),
	}
	if counts.today > counts.done {
		a.maybeNotifyBirthdaySummary(a.birthdayAce.summary)
	}
}

func (a *App) maybeNotifyBirthdaySummary(sum birthdaySummaryBadge) {
	rem := sum.Today - sum.Done
	if rem <= 0 || sum.TodayDate == "" || a.birthdayAce.notifiedDate == sum.TodayDate {
		return
	}
	if a.Notifications == nil || a.user.ID == id.Nil {
		return
	}
	a.birthdayAce.notifiedDate = sum.TodayDate
	sink := a.Notifications
	uid := a.user.ID
	sid := sum.SpaceID
	now := time.Now()
	delivery := api.Delivery{
		ID:          id.New(),
		SourceKind:  BirthdayDeliverySummary,
		SourceID:    sid,
		SpaceID:     &sid,
		Title:       fmt.Sprintf("%d ulang tahun hari ini belum diucapkan", rem),
		Body:        "Buka Ringkasan Ulang Tahun di Space Kaderisasi.",
		Channel:     "device",
		TimeZone:    timeutil.DefaultZoneName,
		ScheduledAt: now,
		AvailableAt: now,
	}
	a.async(func() func() {
		_ = sink.Notify(uid, delivery)
		return nil
	})
}

// birthdayPendingSummary returns today's unconfirmed birthday count if the
// signed-in account is a Kaderisasi member (not BPH monitor) and at least one
// greeting today is still unconfirmed.
func (a *App) birthdayPendingSummary() (birthdaySummaryBadge, int, bool) {
	sp := a.kaderBirthdaySpace()
	if sp == nil || sp.PeriodID != a.periodID {
		return birthdaySummaryBadge{}, 0, false
	}
	if a.birthday != nil && !a.birthday.monitor && a.birthday.space == sp.ID && a.birthday.period == a.periodID && !a.birthday.counts.day.IsZero() {
		rem := a.birthday.counts.today - a.birthday.counts.done
		if rem <= 0 {
			return birthdaySummaryBadge{}, 0, false
		}
		sum := a.birthdayAce.summary
		if sum.SpaceID != sp.ID || sum.PeriodID != a.periodID || sum.TodayDate == "" {
			sum = birthdaySummaryBadge{
				PeriodID:   a.periodID,
				SpaceID:    sp.ID,
				DivisionID: sp.Divisions[0].ID,
				TodayDate:  a.birthday.counts.day.Format(time.DateOnly),
				Today:      a.birthday.counts.today,
				Done:       a.birthday.counts.done,
				UpdatedAt:  time.Now(),
			}
		} else {
			sum.Today, sum.Done = a.birthday.counts.today, a.birthday.counts.done
		}
		return sum, rem, true
	}
	sum := a.birthdayAce.summary
	if sum.PeriodID != a.periodID || sum.SpaceID != sp.ID || sum.TodayDate == "" {
		return birthdaySummaryBadge{}, 0, false
	}
	rem := sum.Today - sum.Done
	if rem <= 0 {
		return birthdaySummaryBadge{}, 0, false
	}
	return sum, rem, true
}

// tickBirthdayAce performs a single background summary check per active period
// for Kaderisasi members so bell(now) and Ace know about unconfirmed birthdays
// even before opening Program Kerja.
func (a *App) tickBirthdayAce(_ time.Time) {
	if a.screen != screenShell || a.periodID == id.Nil || a.birthdayAce.loading || a.birthdayAce.checkedPeriod == a.periodID {
		return
	}
	sp := a.kaderBirthdaySpace()
	if sp == nil {
		return
	}
	svc, ok := a.birthdayService()
	if !ok {
		return
	}
	gen, pid, sid, did := a.gen, a.periodID, sp.ID, sp.Divisions[0].ID
	a.birthdayAce.checkedPeriod = pid
	a.birthdayAce.loading = true
	a.async(func() func() {
		d, err := svc.Birthdays(context.Background(), pid, did)
		return func() {
			if gen != a.gen {
				return
			}
			a.birthdayAce.loading = false
			if err != nil {
				return
			}
			today, perr := time.Parse(time.DateOnly, d.Today)
			if perr != nil {
				return
			}
			current, done := birthdayPeople(d, today.Format("01-02"))
			next, _ := birthdayPeople(d, today.AddDate(0, 0, 1).Format("01-02"))
			counts := birthdayCounts{day: today, today: len(current), done: done, tomorrow: len(next)}
			a.syncBirthdayAceCounts(pid, sid, did, false, d.Today, counts)
		}
	})
}

// OpenBirthdaySummary jumps straight to Space Kaderisasi -> Program Kerja ->
// Ulang Tahun -> Ringkasan.
func (a *App) OpenBirthdaySummary() {
	sp := a.kaderBirthdaySpace()
	if sp == nil {
		return
	}
	a.chrome.notificationsOpen = false
	a.ace.card = false
	a.selectSpace(sp.ID)
	a.navigate(PathSpaces)
	a.chrome.tab = "Proker"
	a.proker.selected, a.proker.chain = id.Nil, id.Nil
	if a.birthday != nil && a.birthday.current(a) && a.birthday.loaded {
		a.birthday.closed = false
		a.birthday.tab = "Ringkasan"
		return
	}
	a.openBirthdays()
	if a.birthday != nil {
		a.birthday.closed = false
		a.birthday.tab = "Ringkasan"
	}
}

// aceBirthdayPendingStrip renders the friendly Pulau Ace HP strip above the
// bottom bar when a Kaderisasi member opened WhatsApp for today's birthday and
// closed the dialog without confirming.
func (a *App) aceBirthdayPendingStrip(c *ui.Context, enter ui.ElementTransition) bool {
	p := a.birthdayAce.pending
	if p == nil {
		return false
	}
	mutedColor := ui.RGBA(islandText.R, islandText.G, islandText.B, .72)
	aceSurface(ui.Column(c.Key("ace-bday-pending")), enter).Padding(10, 14, 12, 14).Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, spaceIcon("cake")).Size(13, 13).TextColor(sarangAccent)
			ui.Text(c, "Ace · Ulang Tahun").FontSize(12).TextColor(mutedColor).Grow(1)
		})
		ui.Text(c, fmt.Sprintf("Sudah kirim ucapan ke %s?", p.Name)).FontSize(14).Bold().MaxLines(2)
		ui.Row(c).Wrap().Gap(8).Margin(2, 0, 0, 0).Children(func() {
			if aceButton(c, "Sudah diucapkan", true).Disabled(a.birthdayAce.confirmBusy).Clicked() {
				a.ConfirmBirthdayPending(p.PersonID)
			}
			if aceButton(c, "Nanti", false).Disabled(a.birthdayAce.confirmBusy).Clicked() {
				a.DismissBirthdayPending(p.PersonID)
			}
		})
	})
	return true
}

// aceBirthdayPendingCard renders the friendly Ace confirm card inside the
// mobile Ace sheet and desktop notification bell panel.
func (a *App) aceBirthdayPendingCard(c *ui.Context) {
	p := a.birthdayAce.pending
	if p == nil {
		return
	}
	t := c.Theme()
	ui.Column(c.Key("ace-bday-card")).FillWidth().Shrink(0).Padding(0, 10, 8, 10).Children(func() {
		ui.Column(c).FillWidth().MinWidth(0).Gap(8).Padding(12).Radius(12).Background(t.Background).Border(1, spaceMix(t.Accent, t.Border, .45)).Children(func() {
			ui.Row(c).FillWidth().MinWidth(0).Gap(10).AlignItems(ui.Center).Children(func() {
				aceEyes(c, AceFaceHappy, .55)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, fmt.Sprintf("Sudah kirim ucapan ke %s?", p.Name)).FontSize(13).Bold().MaxLines(2)
					muted(c, "Konfirmasi ucapan agar pengingat susulan berhenti.").FontSize(11).MaxLines(2)
				})
			})
			ui.Row(c).Wrap().Gap(6).Children(func() {
				if primarySpaceButton(c.Key("bday-ace-confirm"), "Sudah diucapkan", "check").Disabled(a.birthdayAce.confirmBusy).Clicked() {
					a.ConfirmBirthdayPending(p.PersonID)
				}
				if spaceButton(c.Key("bday-ace-later"), "Nanti", "clock", false).Disabled(a.birthdayAce.confirmBusy).Clicked() {
					a.DismissBirthdayPending(p.PersonID)
				}
			})
		})
	})
}
