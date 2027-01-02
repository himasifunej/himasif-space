package appui

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
)

type birthdayAPI interface {
	Birthdays(context.Context, id.ID, id.ID) (api.BirthdayDashboard, error)
	BirthdayAction(context.Context, id.ID, id.ID, api.BirthdayAction) (api.BirthdayDashboard, error)
}

// Registered by the settings and onboarding view.
var birthdaySettingsRenderer func(*App, *ui.Context, api.BirthdayDashboard, func(api.BirthdayAction))

type birthdayCounts struct {
	day                   time.Time
	today, done, tomorrow int
}

// birthdayPersonView is one roster row with its formatted date and lowercase
// search key, so the Data tab does not parse dates or lowercase names per frame.
type birthdayPersonView struct {
	person api.BirthdayPerson
	date   string
	key    string
}

func birthdayViews(people []api.BirthdayPerson) []birthdayPersonView {
	views := make([]birthdayPersonView, len(people))
	for i, p := range people {
		views[i] = birthdayPersonView{person: p, date: birthdayDate(p.MonthDay), key: strings.ToLower(p.Name + " " + p.Cohort)}
	}
	return views
}

type birthdayState struct {
	counts                  birthdayCounts
	period, space, division id.ID
	monitor, closed         bool
	dialog                  string
	recipient               id.ID
	busy, loaded            bool
	tab, err                string
	data                    api.BirthdayDashboard
	month                   time.Month
	year                    int
	selectedDay             int
	members                 []api.Member
	managers                []id.ID
	draft                   *api.BirthdayPerson
	ask                     string
	query                   string
	cohortFilter            string
	// views holds each person's formatted date and search key, built once
	// when the dashboard arrives so the Data list does not format dates or
	// lowercase names on every frame.
	views        []birthdayPersonView
	querySeen    string
	filterSeen   string
	page         int
	waOpenedFor  id.ID
	waOpenedName string
	waOpenedDate string
}

func (a *App) birthdayAllowed(sp *api.Space) bool {
	if sp == nil || sp.PeriodID != a.periodID || a.periodID == id.Nil || sp.Kind != api.SpaceDivision || len(sp.Divisions) != 1 || sp.PeriodStatus == api.PeriodClosed {
		return false
	}
	if p := a.period(); p != nil && p.Status == api.PeriodClosed {
		return false
	}
	d := sp.Divisions[0]
	if d.ID == id.Nil || (d.Slug != "kader" && d.Slug != "kaderisasi" && d.Slug != "bph") {
		return false
	}
	if sp.Access == api.AccessMonitor {
		return a.isMonitor()
	}
	if sp.ReadOnly {
		return false
	}
	return a.isAdmin() || slices.ContainsFunc(sp.Roles, func(r api.Access) bool { return r.DivisionID == d.ID && !r.ReadOnly })
}

func birthdayReadOnly(sp *api.Space) bool {
	return sp.Access == api.AccessMonitor || sp.Divisions[0].Slug == "bph"
}

func (s *birthdayState) current(a *App) bool {
	sp := a.selectedSpace()
	return a.birthday == s && a.birthdayAllowed(sp) && s.period == a.periodID && s.space == sp.ID && s.division == sp.Divisions[0].ID && s.monitor == birthdayReadOnly(sp)
}

func (a *App) resetBirthdays() {
	a.birthday = nil
	a.birthdaySettingsState = nil
}

func (a *App) closeBirthdayPanel() {
	s := a.birthday
	a.resetBirthdays()
	if s.loaded && !s.busy {
		a.birthday = &birthdayState{period: s.period, space: s.space, division: s.division, monitor: s.monitor, closed: true, counts: s.counts}
	}
}

func (a *App) openBirthdays() {
	sp := a.selectedSpace()
	if !a.birthdayAllowed(sp) {
		return
	}
	var counts birthdayCounts
	if a.birthday != nil && a.birthday.current(a) {
		counts = a.birthday.counts
	}
	a.resetBirthdays()
	a.birthday = &birthdayState{counts: counts, period: a.periodID, space: sp.ID, division: sp.Divisions[0].ID, monitor: birthdayReadOnly(sp), tab: "Ringkasan"}
	a.birthdayRequest(api.BirthdayAction{})
}

func (s *birthdayState) permits(req api.BirthdayAction) bool {
	if req.Action == "" {
		return true
	}
	if !s.loaded || s.monitor {
		return false
	}
	d := s.data
	switch req.Action {
	case "settings":
		return d.CanEdit && req.Settings != nil
	case "managers":
		return d.CanManage && req.Settings != nil
	case "sync", "checkSync", "promote":
		return d.CanManage && d.Settings.Source == "sheets"
	case "savePerson":
		return d.CanManage && d.Settings.Source == "space" && req.Person != nil
	case "deletePerson":
		return d.CanManage && d.Settings.Source == "space" && req.PersonID != id.Nil
	case "confirm":
		return d.CanConfirm && req.Date == d.Today && len(req.Date) == 10 && slices.ContainsFunc(d.People, func(p api.BirthdayPerson) bool {
			return p.ID == req.PersonID && !p.Officer && p.MonthDay == req.Date[5:] && p.ConfirmedAt == "" && p.ConfirmedBy == ""
		})
	}
	return false
}

func (a *App) birthdayRequest(req api.BirthdayAction) {
	s := a.birthday
	if s == nil || !s.current(a) || s.busy || !s.permits(req) {
		return
	}
	svc, ok := a.api.(birthdayAPI)
	if live, yes := a.api.(*client.Client); yes {
		svc = live.AccountSession()
	}
	if !ok {
		s.err = "Layanan ulang tahun belum tersedia."
		return
	}
	if req.Settings != nil {
		settings := *req.Settings
		settings.Managers = slices.Clone(settings.Managers)
		req.Settings = &settings
	}
	if req.Person != nil {
		p := *req.Person
		req.Person = &p
	}
	s.busy, s.err = true, ""
	pid, did := s.period, s.division
	a.async(func() func() {
		var d api.BirthdayDashboard
		var err error
		if req.Action == "" {
			d, err = svc.Birthdays(context.Background(), pid, did)
		} else {
			d, err = svc.BirthdayAction(context.Background(), pid, did, req)
		}
		return func() {
			if !s.current(a) {
				return
			}
			s.busy = false
			if err != nil {
				s.err = a.accessFailure(err)
				if req.Action == "" {
					s.loaded = false
					s.data = api.BirthdayDashboard{}
					s.views = nil
					s.page = 0
					s.members = nil
					s.draft = nil
					a.birthdaySettingsState = nil
				}
				return
			}
			today, err := time.Parse(time.DateOnly, d.Today)
			if err != nil {
				s.err = "Tanggal server tidak valid."
				return
			}
			current, done := birthdayPeople(d, today.Format("01-02"))
			next, _ := birthdayPeople(d, today.AddDate(0, 0, 1).Format("01-02"))
			s.counts = birthdayCounts{day: today, today: len(current), done: done, tomorrow: len(next)}
			a.syncBirthdayAceCounts(s.period, s.space, s.division, s.monitor, d.Today, s.counts)
			if s.closed {
				// Only the counts belong on the program list.
				return
			}
			if s.monitor {
				d.CanConfirm, d.CanManage, d.CanEdit = false, false, false
				d.SyncCheck = nil
				d.Settings = api.BirthdaySettings{Source: d.Settings.Source, Enabled: d.Settings.Enabled}
				d.People = slices.Clone(d.People)
				for i, p := range d.People {
					d.People[i] = api.BirthdayPerson{Name: p.Name, Cohort: p.Cohort, MonthDay: p.MonthDay, Officer: p.Officer, OpenedAt: p.OpenedAt, ConfirmedAt: p.ConfirmedAt}
				}
			}
			if s.month == 0 {
				s.month = today.Month()
				s.year = today.Year()
				s.selectedDay = today.Day()
			}
			if s.year == 0 {
				s.year = today.Year()
			}
			if s.selectedDay == 0 {
				if s.month == today.Month() && s.year == today.Year() {
					s.selectedDay = today.Day()
				} else {
					s.selectedDay = birthdayDefaultDay(d, s.year, s.month)
				}
			}
			s.data, s.loaded, s.ask, s.draft = d, true, "", nil
			s.views = birthdayViews(s.data.People)
			s.managers = slices.Clone(d.Settings.Managers)
			if req.Action == "confirm" {
				s.waOpenedFor, s.waOpenedName, s.waOpenedDate = id.Nil, "", ""
				a.clearBirthdayPending(req.PersonID)
			}
			if !d.CanEdit || req.Action == "" {
				a.birthdaySettingsState = nil
			}
			if !d.CanManage {
				s.members = nil
			}
			switch req.Action {
			case "":
			case "checkSync":
				switch {
				case d.SyncCheck != nil && d.SyncCheck.Error != "":
					a.toast("Pemeriksaan Google Sheets gagal", nil)
				case d.SyncCheck != nil && d.SyncCheck.HasChanges:
					a.toast("Perubahan terdeteksi di Google Sheets", nil)
				default:
					a.toast("Data Space sudah sesuai Google Sheets", nil)
				}
			default:
				a.toast("Perubahan tersimpan", nil)
			}
		}
	})
}

func (a *App) birthdayMembers() {
	s := a.birthday
	if s == nil || !s.current(a) || s.busy || !s.data.CanManage {
		return
	}
	svc, ok := a.api.(interface {
		Members(context.Context, id.ID, id.ID) ([]api.Member, error)
	})
	if live, yes := a.api.(*client.Client); yes {
		svc = live.AccountSession()
	}
	if !ok {
		s.err = "Daftar anggota belum tersedia."
		return
	}
	s.busy, s.err = true, ""
	pid, did := s.period, s.division
	a.async(func() func() {
		list, err := svc.Members(context.Background(), pid, did)
		return func() {
			if !s.current(a) {
				return
			}
			s.busy = false
			if err != nil {
				s.err = a.accessFailure(err)
				return
			}
			s.members = list
		}
	})
}
