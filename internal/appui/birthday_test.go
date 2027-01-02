package appui

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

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
	a.access.spaces = []api.Space{{ID: sid, PeriodID: pid, Name: "Kaderisasi", Kind: api.SpaceDivision, Access: api.AccessMember, Divisions: []api.Division{{ID: did, Name: "Kaderisasi", Slug: "kader"}}, Roles: []api.Access{{DivisionID: did}}}}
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
	if h.tt.HasText("Contoh A") && strings.Contains(strings.Join(h.tt.Texts(), " "), "Link dibuka") {
		t.Fatal("unexpected Link dibuka")
	}
	h.click("Kalender")
	h.click("Jan")
	if !strings.Contains(strings.Join(h.tt.Texts(), " "), "Contoh B") {
		t.Fatal(h.tt.Texts())
	}
}

func TestBirthdayOpenedAtIndicator(t *testing.T) {
	h, f := birthdayHarness(t)
	f.dashboard.People[0].OpenedAt = "2026-12-31T03:15:00Z"
	h.tt.Frame()
	h.click("Ulang Tahun")
	h.settle()
	texts := strings.Join(h.tt.Texts(), " ")
	for _, want := range []string{"Link dibuka · 31/12/2026 10:15 WIB", "Belum diucapkan", "Sudah diucapkan"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("missing %q when OpenedAt set and !done: %s", want, texts)
		}
	}
	// Once confirmed, Link dibuka is superseded by Sudah diucapkan.
	h.click("Sudah diucapkan")
	h.click("Ya, catat ucapan")
	h.settle()
	after := strings.Join(h.tt.Texts(), " ")
	if strings.Contains(after, "Link dibuka") || !strings.Contains(after, "Sudah diucapkan") {
		t.Fatalf("expected Link dibuka cleared after confirm: %s", after)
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
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		h, f := birthdayHarness(t)
		f.dashboard.People[0].ConfirmedBy = "Petugas"
		f.dashboard.People[0].ConfirmedAt = "2026-12-31T10:00:00+07:00"
		a := h.app
		sp := a.selectedSpace()
		sp.Name = "BPH"
		sp.Divisions[0].Name = "BPH"
		sp.Divisions[0].Slug = "bph"
		h.tt.SetSize(size[0], size[1])
		h.tt.Frame()
		h.settle()
		h.click("Ulang Tahun")
		h.settle()
		texts := strings.Join(h.tt.Texts(), " ")
		if !strings.Contains(texts, "Hanya baca") || !strings.Contains(texts, "Contoh A") || !strings.Contains(texts, "Contoh B") || strings.Contains(texts, "Contoh C") || !strings.Contains(texts, "1 Januari 2027") || !strings.Contains(texts, "Sudah diucapkan") || strings.Contains(texts, "Petugas") || strings.Contains(texts, "Siapkan ucapan") || strings.Contains(texts, "Halo Contoh A") || strings.Contains(texts, "62000") || a.birthday.data.CanManage || a.birthday.data.CanEdit || a.birthday.data.CanConfirm {
			t.Fatalf("%v: %s", size, texts)
		}
		if p := a.birthday.data.People[0]; p.Phone != "" || p.ID != id.Nil || p.ConfirmedBy != "" || p.ConfirmedAt == "" {
			t.Fatalf("%v monitor payload: %+v", size, p)
		}
		for _, allowed := range []string{"Ringkasan", "Kalender", "Riwayat"} {
			if _, ok := h.tt.Find(allowed); !ok {
				t.Fatalf("%v: %s sub-tab missing for BPH", size, allowed)
			}
		}
		for _, blocked := range []string{"Data", "PJ", "Pengaturan"} {
			if _, ok := h.tt.Find(blocked); ok {
				t.Fatalf("%v: %s tab shown to BPH", size, blocked)
			}
		}
		h.click("Kalender")
		h.click("Jan")
		texts = strings.Join(h.tt.Texts(), " ")
		if !strings.Contains(texts, "Contoh B") {
			t.Fatalf("%v: %s", size, texts)
		}
		h.click("Kembali ke Program Kerja")
		h.settle()
		if !h.tt.HasText("Bawaan") || !h.tt.HasText("Ulang Tahun") || strings.Contains(strings.Join(h.tt.Texts(), " "), "Contoh B") {
			t.Fatalf("%v: did not return to Program Kerja list: %q", size, h.tt.Texts())
		}
		a.selectedSpace().Roles = nil
		if a.birthday.current(a) {
			t.Fatalf("%v: revoked BPH member", size)
		}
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
	for _, tab := range []string{"Ringkasan", "Kalender", "Data", "Riwayat", "PJ", "Pengaturan"} {
		if _, ok := h.tt.Find(tab); !ok {
			t.Fatalf("sub-tab %q not visible on Ringkasan", tab)
		}
	}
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
	h.click("Data")
	h.settle()
	if !strings.Contains(strings.Join(h.tt.Texts(), " "), "Menampilkan 1–40 dari 95") {
		t.Fatalf("first page header: %q", h.tt.Texts())
	}
	if !h.tt.HasText("Orang 000") || h.tt.HasText("Orang 040") {
		t.Fatalf("page 1 shows the wrong rows: %q", h.tt.Texts())
	}
	h.clickScrolled("Berikutnya")
	if !strings.Contains(strings.Join(h.tt.Texts(), " "), "Menampilkan 41–80 dari 95") {
		t.Fatalf("second page: %q", h.tt.Texts())
	}
	h.clickScrolled("Berikutnya")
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
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		h, f := birthdayHarness(t)
		f.dashboard.CanEdit, f.dashboard.CanManage = false, false
		h.tt = ui.NewTester(h.app.prokerPage, size[0], size[1])
		h.tt.Frame()
		h.settle()
		if !strings.Contains(strings.Join(h.tt.Texts(), " "), "1 hari ini · 1 besok") {
			t.Fatalf("%v: %q", size, h.tt.Texts())
		}
		headBefore, ok := h.tt.Find("Program Kerja")
		if !ok {
			t.Fatalf("%v: missing Program Kerja header", size)
		}
		h.click("Ulang Tahun")
		h.settle()
		headOpen, ok := h.tt.Find("Program Kerja")
		if !ok || headOpen.X != headBefore.X || headOpen.Y != headBefore.Y {
			t.Fatalf("%v: header shifted from (%v,%v) to (%v,%v)", size, headBefore.X, headBefore.Y, headOpen.X, headOpen.Y)
		}
		texts := strings.Join(h.tt.Texts(), " ")
		if !strings.Contains(texts, "Program Kerja") || !strings.Contains(texts, "Siapkan ucapan") || !strings.Contains(texts, "Ringkasan") || !strings.Contains(texts, "Kalender") || !strings.Contains(texts, "Riwayat") {
			t.Fatalf("%v: %s", size, texts)
		}
		for _, blocked := range []string{"Data", "PJ", "Pengaturan"} {
			if _, ok := h.tt.Find(blocked); ok {
				t.Fatalf("%v: %s tab shown without manage/edit", size, blocked)
			}
		}
		h.click("Kembali ke Program Kerja")
		h.settle()
		headBack, ok := h.tt.Find("Program Kerja")
		if !ok || headBack.X != headBefore.X || headBack.Y != headBefore.Y {
			t.Fatalf("%v: header shifted on close from (%v,%v) to (%v,%v)", size, headBefore.X, headBefore.Y, headBack.X, headBack.Y)
		}
		if len(h.app.birthday.data.People) != 0 || strings.Contains(strings.Join(h.tt.Texts(), " "), "Contoh A") {
			t.Fatalf("%v: detail still open", size)
		}
		if !strings.Contains(strings.Join(h.tt.Texts(), " "), "1 hari ini · 1 besok") {
			t.Fatalf("%v: card counts lost after return: %q", size, h.tt.Texts())
		}
	}
}

// K1 Calendar (Design 2 Desktop + Design 4 Mobile): 7-column Sen–Min grid +
// selected day detail panel with Siapkan ucapan & Sudah diucapkan buttons;
// BPH monitor stays 100% read-only without buttons, letter, or phone numbers.
func TestBirthdayCalendarK1AndSendButton(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		h, f := birthdayHarness(t)
		f.dashboard.People[0].Cohort = "2024"
		f.dashboard.People[1].Cohort = "2025"
		f.dashboard.People[1].Phone = "628111222333"
		h.tt = ui.NewTester(h.app.prokerPage, size[0], size[1])
		h.tt.Frame()
		h.settle()
		h.click("Ulang Tahun")
		h.settle()
		h.click("Kalender")
		h.settle()

		texts := strings.Join(h.tt.Texts(), " ")
		for _, wd := range []string{"SEN", "SEL", "RAB", "KAM", "JUM", "SAB", "MIN"} {
			if !strings.Contains(texts, wd) {
				t.Fatalf("%v: missing weekday %s in %s", size, wd, texts)
			}
		}
		// Today (31 Des 2026) is auto-selected in K1 detail panel with both buttons.
		if !strings.Contains(texts, "Contoh A") || !strings.Contains(texts, "Siapkan ucapan") || !strings.Contains(texts, "Sudah diucapkan") {
			t.Fatalf("%v: missing today person or send buttons in K1 detail: %s", size, texts)
		}
		// Prepare button opens birthdayDialog directly from K1 detail panel.
		h.clickScrolled("Siapkan ucapan")
		if !strings.Contains(strings.Join(h.tt.Texts(), " "), "Halo Contoh A") {
			t.Fatalf("%v: dialog did not open from K1 panel: %q", size, h.tt.Texts())
		}
		h.click("Batal")
		// Confirm button confirms greeting directly from K1 detail panel.
		h.clickScrolled("Sudah diucapkan")
		h.click("Ya, catat ucapan")
		h.settle()
		if len(f.actions) != 1 || f.actions[0].Action != "confirm" || f.actions[0].PersonID != f.dashboard.People[0].ID {
			t.Fatalf("%v: confirm from K1 failed: %+v", size, f.actions)
		}
		// Switching to Jan auto-selects 1 Jan and still offers Siapkan ucapan for non-today with phone.
		h.click("Jan")
		texts = strings.Join(h.tt.Texts(), " ")
		if !strings.Contains(texts, "Contoh B") || !strings.Contains(texts, "Siapkan ucapan") {
			t.Fatalf("%v: Jan K1 detail missing Contoh B or Siapkan ucapan: %s", size, texts)
		}
	}

	// BPH monitor stays 100% read-only on K1 calendar too.
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		h, f := birthdayHarness(t)
		f.dashboard.People[0].Cohort = "2024"
		sp := h.app.selectedSpace()
		sp.Name = "BPH"
		sp.Divisions[0].Name = "BPH"
		sp.Divisions[0].Slug = "bph"
		h.tt = ui.NewTester(h.app.prokerPage, size[0], size[1])
		h.tt.Frame()
		h.settle()
		h.click("Ulang Tahun")
		h.settle()
		h.click("Kalender")
		h.settle()
		texts := strings.Join(h.tt.Texts(), " ")
		if !strings.Contains(texts, "Contoh A") {
			t.Fatalf("%v BPH: missing Contoh A in K1 detail: %s", size, texts)
		}
		for _, forbidden := range []string{"Siapkan ucapan", "Sudah diucapkan", "Halo Contoh A", "62000"} {
			if strings.Contains(texts, forbidden) {
				t.Fatalf("%v BPH: leaked %q in K1 calendar: %s", size, forbidden, texts)
			}
		}
	}
}

// D1 Data & SyncCheck banner (Design 5 Desktop + Design 7 Mobile): source
// header with Cek sekarang (checkSync) & Beralih ke Space, non-destructive
// Error/HasChanges banner with phone-free sample & Sinkronkan sekarang,
// cohort/Pengurus filter chips, 5-column desktop table, and 40-row pagination.
func TestBirthdayDataD1AndSyncBanner(t *testing.T) {
	for _, size := range [][2]int{{1440, 1200}, {390, 900}} {
		h, f := birthdayHarness(t)
		f.dashboard.People = []api.BirthdayPerson{
			{ID: id.New(), Name: "Hafizah Dini", Cohort: "2024", MonthDay: "01-01", Phone: "6281100001"},
			{ID: id.New(), Name: "Azam Rendi", Cohort: "2026", MonthDay: "01-06", Phone: "6281100002"},
			{ID: id.New(), Name: "Edryan Pratama", Cohort: "2024", MonthDay: "01-12", Phone: "6281100003", Officer: true},
		}
		f.dashboard.SyncCheck = &api.BirthdaySyncCheck{
			CheckedAt:  "2026-12-31T00:00:00Z",
			HasChanges: true,
			Added:      3,
			Updated:    1,
			Sample:     []string{"+ Nadia (2026, 05-12)", "~ Azam Rendi (2026, 01-06)"},
		}
		h.tt = ui.NewTester(h.app.prokerPage, size[0], size[1])
		h.tt.Frame()
		h.settle()
		h.click("Ulang Tahun")
		h.settle()
		h.click("Data")
		h.settle()

		texts := strings.Join(h.tt.Texts(), " ")
		for _, want := range []string{
			"Cek sekarang",
			"Beralih ke Space",
			"Terdeteksi perubahan di Google Sheets (+3 baru, 1 diperbarui)",
			"Data di Space saat ini belum diubah.",
			"+ Nadia (2026, 05-12)",
			"Sinkronkan sekarang",
			"Hafizah Dini",
			"Azam Rendi",
			"Edryan Pratama",
		} {
			if !strings.Contains(texts, want) {
				t.Fatalf("%v: missing %q in %s", size, want, texts)
			}
		}
		// Never leak phone numbers into the Data table or SyncCheck banner.
		for _, phone := range []string{"6281100001", "6281100002", "6281100003"} {
			if strings.Contains(texts, phone) {
				t.Fatalf("%v: phone %q leaked into Data view", size, phone)
			}
		}
		if size[0] >= 1000 {
			for _, col := range []string{"NAMA", "TANGGAL LAHIR", "ANGKATAN", "STATUS", "AKSI"} {
				if !strings.Contains(texts, col) {
					t.Fatalf("%v: desktop table missing column %q", size, col)
				}
			}
		}

		// Filter chip Pengurus narrows to officers only.
		h.clickScrolled("Pengurus 1")
		h.settle()
		filtered := strings.Join(h.tt.Texts(), " ")
		if !strings.Contains(filtered, "Edryan Pratama") || strings.Contains(filtered, "Hafizah Dini") {
			t.Fatalf("%v: Pengurus chip did not filter: %s", size, filtered)
		}
		// Cohort chip 2026 narrows to 2026 only.
		h.clickScrolled("2026 1")
		h.settle()
		filtered = strings.Join(h.tt.Texts(), " ")
		if !strings.Contains(filtered, "Azam Rendi") || strings.Contains(filtered, "Edryan Pratama") {
			t.Fatalf("%v: 2026 chip did not filter: %s", size, filtered)
		}
		h.clickScrolled("Semua 3")

		// Clicking Cek sekarang dispatches action "checkSync".
		h.clickScrolled("Cek sekarang")
		h.settle()
		if len(f.actions) != 1 || f.actions[0].Action != "checkSync" {
			t.Fatalf("%v: Cek sekarang actions=%+v", size, f.actions)
		}
		// Clicking Sinkronkan sekarang dispatches action "sync".
		h.clickScrolled("Sinkronkan sekarang")
		h.settle()
		if len(f.actions) != 2 || f.actions[1].Action != "sync" {
			t.Fatalf("%v: Sinkronkan sekarang actions=%+v", size, f.actions)
		}

		// Error state SyncCheck banner shows error and Cek lagi button.
		f.dashboard.SyncCheck = &api.BirthdaySyncCheck{
			CheckedAt: "2026-12-31T01:00:00Z",
			Error:     "Google Sheets tidak dapat dibaca. Coba lagi nanti.",
		}
		h.app.birthday.data.SyncCheck = f.dashboard.SyncCheck
		h.tt.Frame()
		h.tt.Frame()
		errTexts := strings.Join(h.tt.Texts(), " ")
		if !strings.Contains(errTexts, "Gagal memeriksa Google Sheets") || !strings.Contains(errTexts, "Google Sheets tidak dapat dibaca.") || !strings.Contains(errTexts, "Cek lagi") {
			t.Fatalf("%v: missing SyncCheck error banner: %s", size, errTexts)
		}
	}
}

type birthdayNotifySink struct {
	mu    sync.Mutex
	items []api.Delivery
}

func (s *birthdayNotifySink) Notify(_ id.ID, d api.Delivery) error {
	s.mu.Lock()
	s.items = append(s.items, d)
	s.mu.Unlock()
	return nil
}

func (s *birthdayNotifySink) snapshot() []api.Delivery {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]api.Delivery(nil), s.items...)
}

// Scenario A (WA opened then dialog closed before confirm -> Ace pendingConfirm
// strip/card with Sudah diucapkan & Nanti + a.Notifications) and Scenario B
// (Kaderisasi unconfirmed today summary in bell(now)/IslandDay -> click jumps
// to Space Kaderisasi -> Proker -> Ulang Tahun -> Ringkasan, 1x OS notif/day,
// never shown for BPH monitor).
func TestAceBirthdayPendingConfirm(t *testing.T) {
	h, f := birthdayHarness(t)
	sink := &birthdayNotifySink{}
	h.app.Notifications = sink
	h.app.user = api.User{ID: id.New(), DisplayName: "Anggota Kader"}
	h.app.screen = screenShell
	h.tt = ui.NewTester(h.app.prokerPage, 390, 844)
	h.tt.Frame()
	h.settle()

	// Scenario B: loading counts for Kaderisasi member fires 1x OS summary notif
	// and adds summary row to a.bell(now) and IslandDay.
	notifs := sink.snapshot()
	if len(notifs) != 1 || notifs[0].SourceKind != BirthdayDeliverySummary || !strings.Contains(notifs[0].Title, "1 ulang tahun hari ini belum diucapkan") {
		t.Fatalf("expected 1 summary OS notif, got %+v", notifs)
	}
	// Reloading dashboard on the same day must NOT fire a duplicate OS notif (anti-spam).
	h.click("Ulang Tahun")
	h.settle()
	if got := len(sink.snapshot()); got != 1 {
		t.Fatalf("anti-spam violated: got %d summary notifs", got)
	}

	// Verify bell(now) & IslandDay include the summary item and clicking it jumps to Ringkasan.
	now := time.Date(2026, 12, 31, 9, 0, 0, 0, homeLoc())
	items := h.app.bell(now)
	var bdayBell *bellItem
	for i := range items {
		if items[i].birthdaySummary {
			bdayBell = &items[i]
			break
		}
	}
	if bdayBell == nil || bdayBell.title != "1 ulang tahun hari ini belum diucapkan" || !bdayBell.unread() {
		t.Fatalf("missing or wrong bell summary item: %+v", items)
	}
	day := h.app.IslandDay(now)
	foundDay := false
	for _, l := range day.Lines {
		if l.Kind == "birthday" && strings.Contains(l.Title, "1 ulang tahun hari ini belum diucapkan") {
			foundDay = true
		}
	}
	if !foundDay {
		t.Fatalf("IslandDay missing birthday summary: %+v", day)
	}

	// Simulate being elsewhere, then clicking the bell summary item -> jumps to Kaderisasi -> Proker -> Ulang Tahun -> Ringkasan.
	h.app.closeBirthdayPanel()
	h.app.chrome.tab = "Beranda"
	h.app.navigate(PathUntukku)
	h.app.openBell(*bdayBell)
	h.settle()
	if h.app.router.Path() != PathSpaces || h.app.chrome.tab != "Proker" || h.app.birthday == nil || h.app.birthday.closed || h.app.birthday.tab != "Ringkasan" {
		t.Fatalf("openBell did not jump to Ringkasan: path=%q tab=%q bday=%+v", h.app.router.Path(), h.app.chrome.tab, h.app.birthday)
	}

	// Scenario A: open Siapkan ucapan -> Buka WhatsApp -> Batal (closed before confirm).
	h.tt.Frame()
	h.clickScrolled("Siapkan ucapan")
	h.click("Buka WhatsApp")
	h.click("Batal")
	h.settle()

	if h.app.birthdayAce.pending == nil || h.app.birthdayAce.pending.PersonID != f.dashboard.People[0].ID || h.app.birthdayAce.pending.Name != "Contoh A" {
		t.Fatalf("pendingConfirm not recorded: %+v", h.app.birthdayAce.pending)
	}
	notifs = sink.snapshot()
	if len(notifs) != 2 || notifs[1].SourceKind != BirthdayDeliveryConfirm || notifs[1].Title != "Sudah kirim ucapan ke Contoh A?" {
		t.Fatalf("expected BirthdayDeliveryConfirm notif, got %+v", notifs)
	}

	// Render Pulau Ace HP (aceAbove): friendly strip appears with [Sudah diucapkan] & [Nanti].
	aceTT := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(spaceTheme(true, "sand", false))
		ui.Column(c).FillWidth().Children(func() { h.app.aceAbove(c) })
	}, 390, 260)
	aceTT.Frame()
	aceTexts := strings.Join(aceTT.Texts(), " ")
	if !strings.Contains(aceTexts, "Sudah kirim ucapan ke Contoh A?") || !strings.Contains(aceTexts, "Sudah diucapkan") || !strings.Contains(aceTexts, "Nanti") {
		t.Fatalf("Pulau Ace pending strip missing texts: %s", aceTexts)
	}

	// Clicking [Nanti] dismisses the pending strip without confirming.
	if err := aceTT.Click("Nanti"); err != nil {
		t.Fatal(err)
	}
	aceTT.Frame()
	if h.app.birthdayAce.pending != nil || len(f.actions) != 0 {
		t.Fatalf("Nanti did not dismiss cleanly: pending=%+v actions=%+v", h.app.birthdayAce.pending, f.actions)
	}

	// Trigger again and click [Sudah diucapkan] -> directly confirms on server!
	h.app.recordBirthdayPending(h.app.periodID, h.app.selectedSpaceID(), h.app.selectedSpace().Divisions[0].ID, f.dashboard.People[0].ID, "Contoh A", f.dashboard.Today, now)
	aceTT.Frame()
	if err := aceTT.Click("Sudah diucapkan"); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if len(f.actions) != 1 || f.actions[0].Action != "confirm" || f.actions[0].PersonID != f.dashboard.People[0].ID {
		t.Fatalf("Ace quick confirm failed: %+v", f.actions)
	}
	if h.app.birthdayAce.pending != nil {
		t.Fatalf("pending not cleared after confirm: %+v", h.app.birthdayAce.pending)
	}
	// After all today's birthdays are confirmed, bell summary disappears.
	for _, it := range h.app.bell(now) {
		if it.birthdaySummary {
			t.Fatalf("summary item still present after all confirmed: %+v", it)
		}
	}

	// BPH monitor must NEVER receive bell summary or OS notifications.
	hb, _ := birthdayHarness(t)
	bphSink := &birthdayNotifySink{}
	hb.app.Notifications = bphSink
	hb.app.user = api.User{ID: id.New(), DisplayName: "BPH"}
	hb.app.screen = screenShell
	sp := hb.app.selectedSpace()
	sp.Name = "BPH"
	sp.Divisions[0].Name = "BPH"
	sp.Divisions[0].Slug = "bph"
	hb.tt = ui.NewTester(hb.app.prokerPage, 390, 844)
	hb.tt.Frame()
	hb.settle()
	if len(bphSink.snapshot()) != 0 {
		t.Fatalf("BPH received OS birthday notif: %+v", bphSink.snapshot())
	}
	for _, it := range hb.app.bell(now) {
		if it.birthdaySummary {
			t.Fatalf("BPH received bell birthday summary: %+v", it)
		}
	}
}
