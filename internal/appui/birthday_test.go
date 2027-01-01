package appui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

type birthdayFake struct {
	*fakeAPI
	member    api.Member
	dashboard api.BirthdayDashboard
	actions   []api.BirthdayAction
}

func (f *birthdayFake) Members(context.Context, id.ID, id.ID) ([]api.Member, error) {
	return []api.Member{f.member}, nil
}

func (f *birthdayFake) Birthdays(context.Context, id.ID, id.ID) (api.BirthdayDashboard, error) {
	return f.dashboard, nil
}
func (f *birthdayFake) BirthdayAction(_ context.Context, _, _ id.ID, r api.BirthdayAction) (api.BirthdayDashboard, error) {
	f.actions = append(f.actions, r)
	if r.Action == "promote" {
		f.dashboard.Settings.Source = "space"
	}
	if r.Action == "managers" {
		f.dashboard.Settings.Managers = r.Settings.Managers
	}
	if r.Action == "confirm" {
		f.dashboard.People[0].ConfirmedBy = "Petugas"
	}
	return f.dashboard, nil
}

func birthdayHarness(t *testing.T) (*harness, *birthdayFake) {
	h := newHarness(t, &fakeAPI{}, "")
	f := &birthdayFake{fakeAPI: h.api, dashboard: api.BirthdayDashboard{
		Today: "2026-12-31", CanConfirm: true, CanManage: true, CanEdit: true,
		Settings: api.BirthdaySettings{Source: "sheets", Letter: "Halo {nama}"},
		People: []api.BirthdayPerson{
			{ID: id.New(), Name: "Contoh A", MonthDay: "12-31", Phone: "62000"},
			{ID: id.New(), Name: "Contoh B", MonthDay: "01-01"},
			{ID: id.New(), Name: "Contoh C", MonthDay: "12-31", Officer: true},
		},
	}}
	a := h.app
	a.api = f
	pid, did, sid := id.New(), id.New(), id.New()
	a.periodID = pid
	a.periods = []api.Period{{ID: pid}}
	a.access.selected = sid
	a.access.spaces = []api.Space{{ID: sid, PeriodID: pid, Kind: api.SpaceDivision, Access: api.AccessMember, Divisions: []api.Division{{ID: did, Slug: "kader"}}, Roles: []api.Access{{DivisionID: did}}}}
	h.tt = ui.NewTester(a.prokerPage, 390, 844)
	return h, f
}

func TestBirthdayDashboard(t *testing.T) {
	h, f := birthdayHarness(t)
	h.tt.Frame()
	h.click("Ulang Tahun")
	h.settle()
	texts := strings.Join(h.tt.Texts(), " ")
	if !strings.Contains(texts, "Contoh A") || !strings.Contains(texts, "Contoh B") || strings.Contains(texts, "Contoh C") || !strings.Contains(texts, "1 Januari 2027") {
		t.Fatal(texts)
	}
	h.click("Siapkan ucapan")
	if !strings.Contains(strings.Join(h.tt.Texts(), " "), "Halo Contoh A") {
		t.Fatal(h.tt.Texts())
	}
	h.click("Batal")
	h.click("Sudah diucapkan")
	h.click("Batal")
	if len(f.actions) != 0 {
		t.Fatal("cancelled greeting recorded")
	}
	h.click("Sudah diucapkan")
	h.click("Ya, catat ucapan")
	h.settle()
	if len(f.actions) != 1 || f.actions[0].Action != "confirm" || f.actions[0].Date != f.dashboard.Today || f.actions[0].PersonID != f.dashboard.People[0].ID {
		t.Fatal(f.actions)
	}
	h.app.birthdayRequest(f.actions[0])
	if h.app.inflight != 0 {
		t.Fatal("duplicate confirmation")
	}
	h.click("Kalender")
	h.click("Jan")
	if !strings.Contains(strings.Join(h.tt.Texts(), " "), "Contoh B") {
		t.Fatal(h.tt.Texts())
	}
}

func TestBirthdayScope(t *testing.T) {
	h, _ := birthdayHarness(t)
	a := h.app
	sp := a.selectedSpace()
	sp.Divisions[0].Slug = "humas"
	if a.birthdayAllowed(sp) {
		t.Fatal("other division")
	}
	sp.Divisions[0].Slug = "kaderisasi"
	sp.Kind = api.SpaceShared
	if a.birthdayAllowed(sp) {
		t.Fatal("shared")
	}
	sp.Kind = api.SpaceDivision
	sp.Access = api.AccessMonitor
	if a.birthdayAllowed(sp) {
		t.Fatal("no monitor permission")
	}
	a.periods[0].Monitor = true
	a.openBirthdays()
	h.settle()
	s := a.birthday
	texts := strings.Join(h.tt.Texts(), " ")
	if s.data.People[0].Phone != "" || s.data.Settings.Letter != "" || s.data.CanManage || s.data.CanEdit || s.data.CanConfirm || s.data.People[0].Name != "Contoh A" || !strings.Contains(texts, "Contoh A") || strings.Contains(texts, "Siapkan ucapan") || strings.Contains(texts, "Kelola program") {
		t.Fatal("monitor detail")
	}
	a.periods[0].Monitor = false
	if s.current(a) {
		t.Fatal("revoked monitor")
	}
	a.user.Kind = api.AccountOrganizationAdmin
	sp.Access = api.AccessAdmin
	sp.Roles = nil
	if !a.birthdayAllowed(sp) {
		t.Fatal("admin")
	}
	sp.PeriodStatus = api.PeriodClosed
	if a.birthdayAllowed(sp) {
		t.Fatal("closed")
	}
}

func TestBirthdayBPH(t *testing.T) {
	h, f := birthdayHarness(t)
	f.dashboard.People[0].ConfirmedBy = "Petugas"
	f.dashboard.People[0].ConfirmedAt = "2026-12-31T10:00:00+07:00"
	a := h.app
	a.selectedSpace().Divisions[0].Slug = "bph"
	h.tt.Frame()
	h.click("Ulang Tahun")
	h.settle()
	texts := strings.Join(h.tt.Texts(), " ")
	if !strings.Contains(texts, "Hanya baca") || !strings.Contains(texts, "Contoh A") || !strings.Contains(texts, "Contoh B") || strings.Contains(texts, "Contoh C") || !strings.Contains(texts, "1 Januari 2027") || !strings.Contains(texts, "Sudah diucapkan") || strings.Contains(texts, "Petugas") || strings.Contains(texts, "Siapkan ucapan") || strings.Contains(texts, "Kelola program") || a.birthday.data.CanManage || a.birthday.data.CanEdit || a.birthday.data.CanConfirm {
		t.Fatal(texts)
	}
	if p := a.birthday.data.People[0]; p.Phone != "" || p.ID != id.Nil || p.ConfirmedBy != "" || p.ConfirmedAt == "" {
		t.Fatalf("monitor payload: %+v", p)
	}
	h.click("Kalender")
	h.click("Jan")
	texts = strings.Join(h.tt.Texts(), " ")
	if !strings.Contains(texts, "Contoh B") {
		t.Fatal(texts)
	}
	for _, blocked := range []string{"Data", "PJ", "Pengaturan"} {
		if _, ok := h.tt.Find(blocked); ok {
			t.Fatalf("%s tab shown to BPH", blocked)
		}
	}
	a.selectedSpace().Roles = nil
	if a.birthday.current(a) {
		t.Fatal("revoked BPH member")
	}
}

func TestBirthdayStaleResult(t *testing.T) {
	h, _ := birthdayHarness(t)
	a := h.app
	a.openBirthdays()
	old := a.birthday
	a.birthdaySettingsState = "draft"
	a.selectSpace(id.Nil)
	h.settle()
	if old.loaded || a.birthday != nil || a.birthdaySettingsState != nil {
		t.Fatal("stale data")
	}
}

func TestBirthdayActions(t *testing.T) {
	h, f := birthdayHarness(t)
	a := h.app
	a.openBirthdays()
	h.settle()
	s := a.birthday
	save := api.BirthdayAction{Action: "savePerson", Person: &api.BirthdayPerson{Name: "Awal"}}
	if s.permits(save) || !s.permits(api.BirthdayAction{Action: "sync"}) {
		t.Fatal("sheets")
	}
	for _, p := range s.data.People[1:] {
		if s.permits(api.BirthdayAction{Action: "confirm", Date: s.data.Today, PersonID: p.ID}) {
			t.Fatal("ineligible person")
		}
	}
	s.data.CanManage = false
	if s.permits(api.BirthdayAction{Action: "managers", Settings: &s.data.Settings}) || s.permits(api.BirthdayAction{Action: "promote"}) {
		t.Fatal("management")
	}
	s.data.Settings.Source = "space"
	if s.permits(save) {
		t.Fatal("PJ cannot modify the roster")
	}
	s.data.CanManage = true
	a.birthdayRequest(save)
	save.Person.Name = "Baru"
	h.settle()
	if len(f.actions) != 1 || f.actions[0].Person.Name != "Awal" {
		t.Fatal("draft changed")
	}
	if birthdayDate("02-29") != "29 Februari" || birthdayTime("2026-12-31T17:00:00Z") != "01/01/2027 00:00 WIB" {
		t.Fatal("calendar")
	}
}

func TestBirthdayManagement(t *testing.T) {
	h, f := birthdayHarness(t)
	f.member = api.Member{UserID: id.New(), DisplayName: "Anggota contoh"}
	h.app.openBirthdays()
	h.settle()
	h.clickScrolled("Kelola program")
	h.click("PJ")
	h.settle()
	h.click("Anggota contoh")
	h.click("Simpan PJ")
	h.settle()
	if len(f.actions) != 1 || f.actions[0].Action != "managers" || len(f.dashboard.Settings.Managers) != 1 || f.dashboard.Settings.Managers[0] != f.member.UserID {
		t.Fatal("manager selection")
	}
	h.click("Data")
	h.click("Sinkronkan data")
	h.settle()
	h.click("Beralih ke Space")
	if len(f.actions) != 2 || f.actions[1].Action != "sync" {
		t.Fatal("promotion without approval")
	}
	h.click("Ya, alihkan")
	h.settle()
	h.click("Tambah orang")
	h.clickScrolled("Simpan")
	if len(f.actions) != 3 || h.app.birthday.err == "" {
		t.Fatal("empty form")
	}
	*h.app.birthday.draft = api.BirthdayPerson{Name: "Contoh", MonthDay: "02-29", Phone: "62000", Cohort: "2026"}
	h.clickScrolled("Simpan")
	h.settle()
	if len(f.actions) != 4 || f.actions[3].Action != "savePerson" || h.app.birthday.draft != nil {
		t.Fatal("save")
	}
}

// The Data tab pages the roster (386 people on SpaceDev), filters with the
// pre-computed search key, and returns to page 1 when the search changes.
func TestBirthdayDataPaginationAndSearch(t *testing.T) {
	h, f := birthdayHarness(t)
	h.tt.SetSize(1440, 4000)
	f.dashboard.Settings.Source = "space"
	f.dashboard.People = nil
	for i := range 95 {
		f.dashboard.People = append(f.dashboard.People, api.BirthdayPerson{ID: id.New(), Name: fmt.Sprintf("Orang %03d", i), Cohort: "2025", MonthDay: "05-10"})
	}
	h.app.openBirthdays()
	h.settle()
	h.clickScrolled("Kelola program")
	h.click("Data")
	h.settle()
	if !strings.Contains(strings.Join(h.tt.Texts(), " "), "Menampilkan 1–40 dari 95") {
		t.Fatalf("first page header: %q", h.tt.Texts())
	}
	if !h.tt.HasText("Orang 000") || h.tt.HasText("Orang 040") {
		t.Fatalf("page 1 shows the wrong rows: %q", h.tt.Texts())
	}
	h.click("Berikutnya")
	if !strings.Contains(strings.Join(h.tt.Texts(), " "), "Menampilkan 41–80 dari 95") {
		t.Fatalf("second page: %q", h.tt.Texts())
	}
	h.click("Berikutnya")
	if !strings.Contains(strings.Join(h.tt.Texts(), " "), "Menampilkan 81–95 dari 95") {
		t.Fatalf("last page: %q", h.tt.Texts())
	}
	// A new search goes back to page 1 and narrows the results.
	h.app.birthday.query = "Orang 090"
	h.tt.Frame()
	h.tt.Frame()
	if !strings.Contains(strings.Join(h.tt.Texts(), " "), "Menampilkan 1–1 dari 1") || !h.tt.HasText("Orang 090") {
		t.Fatalf("search result: %q", h.tt.Texts())
	}
	if h.app.birthday.page != 0 {
		t.Fatalf("search kept page %d", h.app.birthday.page)
	}
}

func TestBirthdayPanelDesktop(t *testing.T) {
	h, f := birthdayHarness(t)
	f.dashboard.CanEdit, f.dashboard.CanManage = false, false
	h.tt = ui.NewTester(h.app.prokerPage, 1440, 900)
	h.tt.Frame()
	h.settle()
	if !strings.Contains(strings.Join(h.tt.Texts(), " "), "1 hari ini · 1 besok") {
		t.Fatal(h.tt.Texts())
	}
	h.click("Ulang Tahun")
	h.settle()
	texts := strings.Join(h.tt.Texts(), " ")
	if !strings.Contains(texts, "Program Kerja") || !strings.Contains(texts, "Siapkan ucapan") || strings.Contains(texts, "Kelola program") {
		t.Fatal(texts)
	}
	h.click("Tutup")
	h.settle()
	if len(h.app.birthday.data.People) != 0 || strings.Contains(strings.Join(h.tt.Texts(), " "), "Contoh A") {
		t.Fatal("panel still open")
	}
}
