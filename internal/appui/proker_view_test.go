package appui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

var prokerNow = time.Date(2026, 12, 12, 5, 0, 0, 0, time.UTC) // Sab 12 Des 12.00 WIB

func prokerMeetingAt(title string, start time.Time, note *id.ID) api.Meeting {
	end := start.Add(90 * time.Minute)
	return api.Meeting{ID: id.New(), Title: title, StartsAt: start, EndsAt: &end, TimeZone: "Asia/Jakarta", NoteID: note}
}

// The notulen status follows the server's rule: planned until the end,
// written once the note passed its first version, and while it waits the
// day after the end gives the chain's step.
func TestProkerMeetingStatus(t *testing.T) {
	nid := id.New()
	wed := time.Date(2026, 12, 9, 12, 30, 0, 0, time.UTC) // Rab 9 Des 19.30 WIB
	m := prokerMeetingAt("Eval TM 1 (contoh)", wed, &nid)
	template := &api.Note{ID: nid, Version: 1}
	cases := []struct {
		now   time.Time
		note  *api.Note
		state prokerMeetingState
		step  int
	}{
		{wed.Add(-time.Hour), template, prokerMeetingPlanned, 0},
		{wed.Add(2 * time.Hour), template, prokerMeetingWaiting, 0},
		{wed.Add(24 * time.Hour), template, prokerMeetingWaiting, 1},
		{prokerNow, template, prokerMeetingWaiting, 3},
		{prokerNow, &api.Note{ID: nid, Version: 4}, prokerMeetingFilled, 0},
		{prokerNow, nil, prokerMeetingWaiting, 3},
	}
	for i, tc := range cases {
		state, step := prokerMeetingStatus(m, tc.note, tc.now)
		if state != tc.state || step != tc.step {
			t.Errorf("case %d: got %v/%d, want %v/%d", i, state, step, tc.state, tc.step)
		}
	}
	m.Cancelled = true
	if s, _ := prokerMeetingStatus(m, template, prokerNow); s != prokerMeetingCancelled {
		t.Errorf("cancelled meeting is %v", s)
	}
	if got := prokerStatusLabel(prokerMeetingWaiting, 5); got != "Belum dinotulen · H+3" {
		t.Errorf("label %q", got)
	}
}

// The chain: end, H+1 notulen, H+2 chair, H+3 kadiv at 09.00 in the
// meeting's zone; the step reached today is the one marked now.
func TestProkerChain(t *testing.T) {
	wed := time.Date(2026, 12, 9, 12, 30, 0, 0, time.UTC)
	m := prokerMeetingAt("Eval TM 1 (contoh)", wed, nil)
	m.Notetaker = &api.PersonRef{DisplayName: "Sinta Notulis (contoh)"}
	pk := &api.Proker{Name: "ITC (contoh)", Chair: &api.PersonRef{DisplayName: "Raka Pratama (contoh)"}}
	// Fri 11 Dec 10.00 WIB: H+2 is today.
	steps := prokerChain(m, pk, "Nadia Putri (contoh)", time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC))
	if len(steps) != 4 {
		t.Fatalf("%d steps", len(steps))
	}
	loc, _ := time.LoadLocation("Asia/Jakarta")
	if at := steps[1].at.In(loc); at.Day() != 10 || at.Hour() != 9 {
		t.Errorf("H+1 at %v", at)
	}
	if steps[1].who != "Sinta Notulis (contoh)" || steps[2].who != "Raka Pratama (contoh)" || steps[3].who != "Nadia Putri (contoh)" {
		t.Errorf("who: %q %q %q", steps[1].who, steps[2].who, steps[3].who)
	}
	if !steps[1].done || !steps[2].done || steps[3].done || !steps[2].now || steps[1].now {
		t.Errorf("progress: %+v", steps)
	}
}

func TestProkerSplitAndKadiv(t *testing.T) {
	med, hum := api.Division{ID: id.New(), Name: "Mediatek"}, api.Division{ID: id.New(), Name: "Humas"}
	list := []api.Proker{{Name: "Gathering (contoh)", OwnerDivisionID: med.ID}, {Name: "Sosmed (contoh)", OwnerDivisionID: hum.ID}, {Name: "ITC (contoh)", OwnerDivisionID: med.ID}}
	own, others := prokerSplit(list, []api.Division{med})
	if len(own) != 2 || own[0].Name != "Gathering (contoh)" || len(others) != 1 {
		t.Fatalf("own %v others %v", own, others)
	}
	sp := &api.Space{Kind: api.SpaceDivision, Divisions: []api.Division{med}, Roles: []api.Access{{DivisionID: med.ID, Roles: []string{api.RoleKadiv}}}}
	if spaceKadivDivision(sp) != med.ID {
		t.Error("kadiv not found")
	}
	// A pendamping leads like the kadiv (owner's decision, 12 Dec 2026).
	sp.Roles[0].Roles = []string{api.RoleCompanion}
	if spaceKadivDivision(sp) != med.ID {
		t.Error("pendamping may not create a proker")
	}
	sp.Roles[0].Roles = []string{api.RoleMember, api.Role45}
	if spaceKadivDivision(sp) != id.Nil {
		t.Error("member or 45 may create a proker")
	}
}

// The Pendamping texts of Ubah akses and the Kewenangan role card say it
// is the kadiv's equal for operations (owner's decision, 12 Dec 2026).
func TestPendampingRoleTexts(t *testing.T) {
	want := "Setara kadiv untuk operasional: tugas, tenggat, ping, tinjauan, proker. Tanpa role, akses, dan bot."
	if memberBaseRoles[1].code != api.RoleCompanion || memberBaseRoles[1].desc != want {
		t.Errorf("Ubah akses: %+v", memberBaseRoles[1])
	}
	for _, r := range memberRoleSummary {
		if r.role == "Pendamping" && r.text != want {
			t.Errorf("Kewenangan role: %q", r.text)
		}
	}
}

// prokerFixture opens the Proker tab of a Mediatek Space with one proker,
// its main note and three meetings (one waiting for its notulen).
func prokerFixture(t *testing.T, w, h int, kadiv bool) *harness {
	t.Helper()
	hs, sp := newSpaceTabsHarness(t, &fakePreferences{})
	hs.tt.SetSize(w, h)
	if kadiv {
		sp.Roles[0].Roles = []string{api.RoleKadiv}
		hs.app.access.spaces[0] = sp
	}
	d := sp.Divisions[0]
	mainID, evalID, intiID := id.New(), id.New(), id.New()
	pk := api.Proker{ID: id.New(), PeriodID: hs.app.periodID, OwnerDivisionID: d.ID, DivisionName: d.Name, Name: "ITC (contoh)",
		Chair: &api.PersonRef{ID: id.New(), DisplayName: "Raka Pratama (contoh)"}, NoteID: &mainID, Meetings: 3}
	other := api.Proker{ID: id.New(), PeriodID: hs.app.periodID, OwnerDivisionID: id.New(), DivisionName: "Humas", Name: "Sosmed (contoh)"}
	now := time.Now()
	past := now.Add(-5 * 24 * time.Hour) // H+3 has passed whatever the hour
	ref := &api.ProkerRef{ID: pk.ID, Name: pk.Name}
	m1 := prokerMeetingAt("Rapat perdana ITC (contoh)", past.Add(-96*time.Hour), &intiID)
	m2 := prokerMeetingAt("Eval TM 1 (contoh)", past, &evalID)
	m3 := prokerMeetingAt("TM 2 (contoh)", now.Add(96*time.Hour), nil)
	for _, m := range []*api.Meeting{&m1, &m2, &m3} {
		m.Proker = ref
	}
	m1.Notetaker = &api.PersonRef{DisplayName: "Sinta Notulis (contoh)"}
	hs.app.proker = prokerUIState{period: hs.app.periodID, loaded: true, items: []api.Proker{pk, other}, selected: pk.ID, detailFor: pk.ID,
		meetings: []api.Meeting{m1, m2, m3},
		notes: []api.Note{
			{ID: mainID, SpaceID: sp.ID, Title: "Catatan proker — ITC (contoh)", Kind: api.NoteKindProker, Visibility: api.NoteVisibilityPengurus, Proker: ref, Version: 3},
			{ID: intiID, SpaceID: sp.ID, Title: "Rapat perdana ITC (contoh)", Kind: api.NoteKindRapat, Proker: ref, Version: 5},
			{ID: evalID, SpaceID: sp.ID, Title: "Eval TM 1 (contoh)", Kind: api.NoteKindRapat, Proker: ref, Version: 1},
		}}
	hs.app.chrome.tab = "Proker"
	hs.tt.Frame()
	hs.tt.Frame()
	return hs
}

// prokerListFixture is prokerFixture with no proker open, so the tab
// shows the Varian A list.
func prokerListFixture(t *testing.T, w, h int, kadiv bool) *harness {
	t.Helper()
	hs := prokerFixture(t, w, h, kadiv)
	hs.app.proker.selected, hs.app.proker.chain = id.Nil, id.Nil
	hs.tt.Frame()
	hs.tt.Frame()
	return hs
}

// The Varian A list: the own prokers as cards, "+ Tambah proker" only for
// the kadiv, the other divisions' prokers folded behind a read-only
// section; a card opens the proker's page.
func TestProkerList(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		for _, kadiv := range []bool{true, false} {
			h := prokerListFixture(t, size[0], size[1], kadiv)
			for _, want := range []string{"Program Kerja", "Proker Media dan Teknologi", "1 proker", "ITC (contoh)", "Ketua: Raka Pratama (contoh) · Berjalan",
				"Proker divisi lain · 1", "baca saja"} {
				if !h.tt.HasText(want) {
					t.Errorf("%v kadiv=%v: no %q in %q", size, kadiv, want, h.tt.Texts())
				}
			}
			if _, ok := h.tt.Find("Tambah proker"); ok != kadiv {
				t.Errorf("%v: Tambah proker shown=%v for kadiv=%v", size, ok, kadiv)
			}
			if kadiv && !h.tt.HasText("Buat program kerja baru") {
				t.Errorf("%v: no add card helper text", size)
			}
			// The other divisions' prokers stay folded until their section opens.
			if h.tt.HasText("Sosmed (contoh)") {
				t.Errorf("%v: other division proker shown while folded", size)
			}
			h.clickScrolled("Proker divisi lain · 1")
			h.want("Sosmed (contoh)")
			h.clickScrolled("Proker divisi lain · 1")
			if h.tt.HasText("Sosmed (contoh)") {
				t.Errorf("%v: other division proker still shown after fold", size)
			}
			// A card opens the existing proker detail page.
			h.clickScrolled("ITC (contoh)")
			for _, want := range []string{"Rapat perdana ITC (contoh)", "Eval TM 1 (contoh)", "Catatan utama", "List hari-H", "Tim", "1 belum dinotulen"} {
				if !h.tt.HasText(want) {
					t.Errorf("%v kadiv=%v: detail missing %q", size, kadiv, want)
				}
			}
			h.clickScrolled("Kembali ke Program Kerja")
			h.want("Proker divisi lain · 1")
		}
	}
}

// The detail page keeps the header, meetings in order with their status,
// the main note, hari-H and team cards, at desktop and phone widths.
func TestProkerPage(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		for _, kadiv := range []bool{true, false} {
			h := prokerFixture(t, size[0], size[1], kadiv)
			for _, want := range []string{"Rapat perdana ITC (contoh)", "Eval TM 1 (contoh)", "TM 2 (contoh)",
				"Terisi", "Belum dinotulen · H+3", "Urus notulen", "Catatan utama", "Buka catatan utama", "List hari-H", "Tim", "Ketua: Raka Pratama (contoh)", "1 belum dinotulen"} {
				if !h.tt.HasText(want) {
					t.Errorf("%v kadiv=%v: no %q in %q", size, kadiv, want, h.tt.Texts())
				}
			}
		}
	}
}

// Divisions have no proker quota (NTP-02): even with 4+ prokers, the
// "+ Tambah proker" card remains active and opens the create form.
func TestProkerUnlimitedAdd(t *testing.T) {
	h := prokerListFixture(t, 1440, 900, true)
	a := h.app
	d := a.selectedSpace().Divisions[0]
	for i := range 4 {
		a.proker.items = append(a.proker.items, api.Proker{ID: id.New(), PeriodID: a.periodID, OwnerDivisionID: d.ID, DivisionName: d.Name, Name: "Proker " + string(rune('A'+i))})
	}
	h.tt.Frame()
	if !h.tt.HasText("5 proker") || !h.tt.HasText("Tambah proker") || !h.tt.HasText("Buat program kerja baru") {
		t.Fatalf("unexpected texts with 5 prokers: %q", h.tt.Texts())
	}
	if h.tt.HasText("Kuota proker penuh") || h.tt.HasText("5 dari 4") {
		t.Fatalf("quota text leaked: %q", h.tt.Texts())
	}
	h.clickScrolled("Tambah proker")
	h.want("Nama proker")
	if h.tt.HasText("Sisa kuota proker") {
		t.Fatalf("create form still shows quota text: %q", h.tt.Texts())
	}
}

// Urus notulen opens the chain; Kembali goes back to the proker.
func TestProkerChainView(t *testing.T) {
	h := prokerFixture(t, 390, 844, false)
	h.click("Urus notulen")
	for _, want := range []string{"Eval TM 1 (contoh) belum dinotulen", "RANTAI PENGINGAT", "H+1 · Notulen", "H+2 · Ketua proker", "H+3 · Kadiv penyelenggara", "Saya tulis sekarang"} {
		h.want(want)
	}
	h.click("Kembali ke proker")
	h.want("Catatan utama")
}

// The kadiv's create form shows the main note's readers, Semua pengurus
// by default.
func TestProkerCreateForm(t *testing.T) {
	h := prokerListFixture(t, 1440, 900, true)
	h.click("Tambah proker")
	for _, want := range []string{"Tambah proker", "Nama proker", "Ketua proker", "Semua pengurus", "Hanya divisi ini"} {
		h.want(want)
	}
	if h.tt.HasText("Sisa kuota proker") {
		t.Errorf("create form still shows quota text: %q", h.tt.Texts())
	}
	if h.app.proker.divisionOnly {
		t.Error("main note defaults to the division")
	}
}

// Design 8 & 9: Tambah proker opens as a Modal Dialog with an inline
// searchable Ketua proker picker inside the modal flow so it NEVER overlaps
// the visibility options (Semua pengurus / Hanya divisi ini) below.
func TestProkerCreateModalAndPicker(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		h := prokerListFixture(t, size[0], size[1], true)
		p1 := api.PersonRef{ID: id.New(), DisplayName: "Kadiv Kader Edryan"}
		p2 := api.PersonRef{ID: id.New(), DisplayName: "Hafizah Dini Azahra"}
		h.app.proker.people = []api.PersonRef{p1, p2}
		h.app.proker.peopleFor = h.app.selectedSpaceID()

		h.clickScrolled("Tambah proker")
		h.want("Nama proker")
		h.want("Ketua proker")
		h.want("Siapa yang bisa membaca catatan utama")
		h.want("Semua pengurus")
		h.want("Hanya divisi ini")

		// Expand inline Ketua proker picker.
		h.click("Ketua proker: Belum ditentukan")
		h.want("Kadiv Kader Edryan")
		h.want("Hafizah Dini Azahra")

		// Geometry check: expanded inline picker candidate sits strictly ABOVE
		// the visibility option cards (zero overlap).
		candRect, ok1 := h.tt.Find("Hafizah Dini Azahra")
		visRect, ok2 := h.tt.Find("Semua pengurus")
		if !ok1 || !ok2 {
			t.Fatalf("%v: missing picker or visibility rect (%v, %v)", size, ok1, ok2)
		}
		if candRect.Y+candRect.H > visRect.Y+0.5 {
			t.Fatalf("%v: inline picker overlaps visibility options: cand=%+v vis=%+v", size, candRect, visRect)
		}

		// Search inside inline picker narrows candidates.
		h.app.proker.chairQuery = "hafizah"
		h.tt.Frame()
		h.tt.Frame()
		if !h.tt.HasText("Hafizah Dini Azahra") || h.tt.HasText("Kadiv Kader Edryan") {
			t.Fatalf("%v: picker search did not filter: %q", size, h.tt.Texts())
		}

		// Select candidate -> chair updates and picker collapses.
		h.click("Hafizah Dini Azahra")
		if h.app.proker.chair != p2.ID || h.app.proker.chairOpen {
			t.Fatalf("%v: chair=%v open=%v", size, h.app.proker.chair, h.app.proker.chairOpen)
		}

		// Visibility radio cards remain clickable without overlap.
		h.click("Hanya divisi ini")
		if !h.app.proker.divisionOnly {
			t.Fatalf("%v: divisionOnly not toggled", size)
		}
		h.click("Semua pengurus")
		if h.app.proker.divisionOnly {
			t.Fatalf("%v: divisionOnly not toggled back", size)
		}

		// Closing via Batal closes modal cleanly.
		h.click("Batal")
		if h.app.proker.creating {
			t.Fatalf("%v: modal did not close on Batal", size)
		}
	}
}

// Opsi A (canvas fbee589a9457): Ulang Tahun opens as a uniform full detail
// page inside the same Program Kerja shell (0px header shift) with the same
// "← Program Kerja" back link as a regular proker, horizontal sub-tabs
// filtered by Kaderisasi vs BPH read-only permissions, and clean return to
// the Proker list on both desktop (1440) and phone (390).
func TestProkerBirthdayOpsiAFlow(t *testing.T) {
	roles := []struct {
		name     string
		slug     string
		divName  string
		readOnly bool
	}{
		{name: "kaderisasi", slug: "kader", divName: "Kaderisasi", readOnly: false},
		{name: "bph", slug: "bph", divName: "BPH", readOnly: true},
	}
	for _, role := range roles {
		for _, size := range [][2]int{{1440, 900}, {390, 844}} {
			t.Run(role.name, func(t *testing.T) {
				h, sp := newSpaceTabsHarness(t, &fakePreferences{})
				bf := &birthdayFake{fakeAPI: h.api, dashboard: api.BirthdayDashboard{
					Today: "2026-12-31", CanConfirm: true, CanManage: true, CanEdit: true,
					Settings: api.BirthdaySettings{Source: "sheets", Enabled: true, Letter: "Halo {nama}"},
					People: []api.BirthdayPerson{
						{ID: id.New(), Name: "Nadia Contoh", Cohort: "2024", MonthDay: "12-31", Phone: "628120001"},
						{ID: id.New(), Name: "Raka Contoh", Cohort: "2025", MonthDay: "01-01", Phone: "628120002"},
					},
				}}
				h.app.api = bf
				sp.Name = role.divName
				sp.Divisions[0].Name = role.divName
				sp.Divisions[0].Slug = role.slug
				if !role.readOnly {
					sp.Roles[0].Roles = []string{api.RoleKadiv}
				}
				h.app.access.spaces[0] = sp
				d := sp.Divisions[0]
				mainID := id.New()
				pk := api.Proker{ID: id.New(), PeriodID: h.app.periodID, OwnerDivisionID: d.ID, DivisionName: d.Name, Name: "Mabim (contoh)", NoteID: &mainID}
				other := api.Proker{ID: id.New(), PeriodID: h.app.periodID, OwnerDivisionID: id.New(), DivisionName: "Humas", Name: "Sosmed (contoh)"}
				h.app.proker = prokerUIState{
					period: h.app.periodID, loaded: true, items: []api.Proker{pk, other},
					detailFor: pk.ID,
					notes:     []api.Note{{ID: mainID, SpaceID: sp.ID, Title: "Catatan utama Mabim", Kind: api.NoteKindProker, Visibility: api.NoteVisibilityPengurus, Version: 2}},
				}
				h.app.chrome.tab = "Proker"
				h.tt = ui.NewTester(h.app.prokerPage, size[0], size[1])
				h.tt.Frame()
				h.settle()

				// List state: Bawaan -> Ulang Tahun card, own proker grid, folded others.
				for _, want := range []string{"Program Kerja", "Bawaan", "Ulang Tahun", "1 hari ini · 1 besok", "Proker " + role.divName, "1 proker", "Mabim (contoh)", "Proker divisi lain · 1", "baca saja"} {
					if !h.tt.HasText(want) {
						t.Fatalf("%s %v list missing %q in %q", role.name, size, want, h.tt.Texts())
					}
				}
				headList, ok := h.tt.Find("Program Kerja")
				if !ok {
					t.Fatalf("%s %v: no Program Kerja heading", role.name, size)
				}

				// Click Ulang Tahun -> uniform detail page with 0px header shift.
				h.clickScrolled("Ulang Tahun")
				h.settle()
				headBday, ok := h.tt.Find("Program Kerja")
				if !ok || headBday.X != headList.X || headBday.Y != headList.Y {
					t.Fatalf("%s %v: header jumped from (%v,%v) to (%v,%v)", role.name, size, headList.X, headList.Y, headBday.X, headBday.Y)
				}
				bdayBack, ok := h.tt.Find("Kembali ke Program Kerja")
				if !ok {
					t.Fatalf("%s %v: missing back link on Ulang Tahun detail", role.name, size)
				}
				if h.tt.HasText("Proker divisi lain · 1") {
					t.Fatalf("%s %v: proker list still rendered beside Ulang Tahun detail", role.name, size)
				}
				for _, tab := range []string{"Ringkasan", "Kalender", "Riwayat"} {
					if _, ok := h.tt.Find(tab); !ok {
						t.Fatalf("%s %v: missing sub-tab %q", role.name, size, tab)
					}
				}
				if role.readOnly {
					if !h.tt.HasText("Hanya baca") {
						t.Fatalf("%s %v: missing read-only indicator", role.name, size)
					}
					for _, blocked := range []string{"Data", "PJ", "Pengaturan", "Siapkan ucapan", "Sudah diucapkan"} {
						if _, ok := h.tt.Find(blocked); ok {
							t.Fatalf("%s %v: %q must not appear for BPH", role.name, size, blocked)
						}
					}
					if h.tt.HasText("Halo Nadia Contoh") || h.tt.HasText("628120001") {
						t.Fatalf("%s %v: private letter or phone leaked to BPH", role.name, size)
					}
				} else {
					for _, tab := range []string{"Data", "PJ", "Pengaturan"} {
						if _, ok := h.tt.Find(tab); !ok {
							t.Fatalf("%s %v: missing Kaderisasi sub-tab %q", role.name, size, tab)
						}
					}
					if !h.tt.HasText("Halo Nadia Contoh") || !h.tt.HasText("Siapkan ucapan") {
						t.Fatalf("%s %v: missing Kaderisasi greeting actions", role.name, size)
					}
					h.click("Data")
					h.want("Nadia Contoh")
					h.click("Pengaturan")
					h.want("Jadwal pengingat")
				}
				h.click("Kalender")
				h.click("Jan")
				h.want("Raka Contoh")
				h.click("Riwayat")
				h.want("Riwayat pengiriman")

				// Back link returns cleanly to Proker list with 0px header shift.
				h.click("Kembali ke Program Kerja")
				h.settle()
				if !h.tt.HasText("Bawaan") || !h.tt.HasText("Mabim (contoh)") || !h.tt.HasText("Proker divisi lain · 1") {
					t.Fatalf("%s %v: back link did not return to Proker list: %q", role.name, size, h.tt.Texts())
				}
				headReturn, _ := h.tt.Find("Program Kerja")
				if headReturn.X != headList.X || headReturn.Y != headList.Y {
					t.Fatalf("%s %v: header jumped after return (%v,%v) vs (%v,%v)", role.name, size, headReturn.X, headReturn.Y, headList.X, headList.Y)
				}

				// Opening a regular proker places the back link at the exact same position as Ulang Tahun detail.
				h.clickScrolled("Mabim (contoh)")
				h.settle()
				prokerBack, ok := h.tt.Find("Kembali ke Program Kerja")
				if !ok || prokerBack.X != bdayBack.X || prokerBack.Y != bdayBack.Y {
					t.Fatalf("%s %v: back link mismatch proker (%v,%v) vs birthday (%v,%v)", role.name, size, prokerBack.X, prokerBack.Y, bdayBack.X, bdayBack.Y)
				}
				h.click("Kembali ke Program Kerja")
				h.settle()
				h.want("Ulang Tahun")
			})
		}
	}
}
