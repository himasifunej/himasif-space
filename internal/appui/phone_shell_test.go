package appui

import (
	"strconv"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Otomatis switches to the phone layout below 768 and back from 800: in
// between, the layout stays as it was, so a window dragged across the
// line does not flicker. Selalu HP and Selalu desktop ignore the width.
func TestPhoneLayoutHysteresis(t *testing.T) {
	for _, c := range []struct {
		pref     string
		w        float32
		was, got bool
	}{
		{layoutAuto, 390, false, true},
		{layoutAuto, 767, false, true},
		{layoutAuto, 768, false, false},
		{layoutAuto, 790, false, false},
		{layoutAuto, 790, true, true},
		{layoutAuto, 799, true, true},
		{layoutAuto, 800, true, false},
		{layoutAuto, 1440, true, false},
		{layoutPinPhone, 1440, false, true},
		{layoutPinPhone, 390, false, true},
		{layoutPinDesktop, 390, true, false},
		{layoutPinDesktop, 1440, false, false},
	} {
		if got := phoneLayout(c.pref, c.w, c.was); got != c.got {
			t.Errorf("phoneLayout(%q, %v, was %v) = %v, want %v", c.pref, c.w, c.was, got, c.got)
		}
	}
	for in, want := range map[string]string{"": "", "phone": "phone", "desktop": "desktop", "tablet": "", "HP": ""} {
		if got := NormalizePreferences(Preferences{Layout: in}).Layout; got != want {
			t.Errorf("normalize %q: %q", in, got)
		}
	}
}

// The same window, resized: through the gap the layout keeps what it had.
func TestPhoneLayoutFollowsTheWindowWithAGap(t *testing.T) {
	h := redesignHarness(t)
	h.app.selectSpace(h.app.access.spaces[0].ID)
	h.app.navigate(PathUntukku)
	phone := func() bool {
		_, ace := h.tt.Find("Ace · notifikasi dan aksi cepat")
		return ace
	}
	for _, step := range []struct {
		w     int
		phone bool
	}{{390, true}, {767, true}, {790, true}, {800, false}, {790, false}, {767, true}} {
		h.tt.SetSize(step.w, 900)
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
		h.tt.Frame()
		if phone() != step.phone || h.app.chrome.phone != step.phone {
			t.Fatalf("%d px: phone %v (shell %v), want %v", step.w, h.app.chrome.phone, phone(), step.phone)
		}
	}
}

// Pengaturan › Tampilan › Tata letak: picked, saved on the device, and
// the shell changes at once. Selalu HP on a wide window is one column of
// phoneColumn DIPs in its middle.
func TestTampilanLayoutSetting(t *testing.T) {
	h := redesignHarness(t)
	store := &fakePreferences{value: DefaultPreferences()}
	h.app.PreferencesStore = store
	h.tt.SetSize(1440, 2400)
	h.openSettings("Tampilan")
	h.want("Tata letak")
	h.want("Otomatis")
	h.want("Sekarang: tampilan desktop")

	h.click("Selalu HP")
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.tt.Frame()
	if h.app.chrome.preferences.Layout != layoutPinPhone || store.value.Layout != layoutPinPhone {
		t.Fatalf("not saved: %+v / %+v", h.app.chrome.preferences, store.value)
	}
	if !h.app.chrome.phone {
		t.Fatal("Selalu HP kept the desktop layout")
	}
	bar, ok := h.tt.Find("Ace · notifikasi dan aksi cepat")
	if !ok {
		t.Fatalf("no Ace on Selalu HP: %q", h.tt.Texts())
	}
	left := float32(1440-phoneColumn) / 2
	if bar.X < left || bar.X+bar.W > left+phoneColumn {
		t.Fatalf("Ace at %+v, outside the column %v–%v", bar, left, left+phoneColumn)
	}
	h.want("Sekarang: tampilan HP, satu kolom di tengah jendela")
	captureNativeUI(t, h, "hp-selalu-1440")

	h.click("Selalu desktop")
	h.tt.SetSize(390, 844)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.tt.Frame()
	if store.value.Layout != layoutPinDesktop || h.app.chrome.phone {
		t.Fatalf("Selalu desktop on a phone: saved %q, phone %v", store.value.Layout, h.app.chrome.phone)
	}
	if _, ace := h.tt.Find("Ace · notifikasi dan aksi cepat"); ace {
		t.Fatal("Selalu desktop still shows the phone's bar")
	}

	h.click("Otomatis")
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.tt.Frame()
	if store.value.Layout != layoutAuto || !h.app.chrome.phone {
		t.Fatalf("Otomatis at 390: saved %q, phone %v", store.value.Layout, h.app.chrome.phone)
	}
}

// On a phone Ace holds what the bell holds on wider windows: its count of
// unread news, and a sheet with the quick actions and the news. The bell
// is not on a phone.
func TestAceHoldsNotificationsOnPhone(t *testing.T) {
	h, _ := bellFixture(t, 2)
	h.tt.SetSize(390, 844)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.tt.Frame()
	if _, bell := h.tt.Find("Notifikasi"); bell {
		t.Fatal("a bell on the phone")
	}
	unread := bellUnread(h.app.bell(time.Now()))
	if unread == 0 {
		t.Fatal("the fixture has no unread news")
	}
	label := "Ace · " + strconv.Itoa(unread) + " notifikasi belum dibaca"
	pill, ok := h.tt.Find(label)
	if !ok {
		t.Fatalf("no %q: %q", label, h.tt.Texts())
	}
	if pill.W < touchMin || pill.H < touchMin {
		t.Fatalf("Ace is %+v, under a finger's 44", pill)
	}
	// Option D: a tap on Ace opens its card, the day and Aksi cepat, no
	// higher than A's; all the news are a tap further.
	h.click(label)
	h.settle()
	h.tt.Frame()
	captureNativeUI(t, h, "hp-ace-card-0390")
	for _, want := range []string{"Aksi cepat", "Tugas", "Ping", "Ingatkan", "Untukku", "Semua kabar · " + strconv.Itoa(unread)} {
		h.want(want)
	}
	if card, ok := h.tt.Find("Ace"); !ok || card.H > 190 || card.W > 370 {
		t.Fatalf("Ace's card is %+v, past 366×190", card)
	}
	h.click("Semua kabar · " + strconv.Itoa(unread))
	h.settle()
	h.tt.Frame()
	captureNativeUI(t, h, "hp-ace-0390")
	for _, want := range []string{"Kabar dan aksi cepat", "Buat tugas", "Buka pengingat pribadi", "Kabar baru · " + strconv.Itoa(unread), "Tandai semua dibaca", "[DUMMY] LPJ"} {
		h.want(want)
	}
	h.click("Tandai semua dibaca")
	h.settle()
	h.tt.Frame()
	if n := bellUnread(h.app.bell(time.Now())); n != 0 {
		t.Fatalf("unread after Tandai semua dibaca: %d", n)
	}
	h.want("Kabar baru")
	// Pengingat leaves the sheet for the page.
	h.click("Buka pengingat pribadi")
	h.tt.Frame()
	if h.app.chrome.notificationsOpen || h.app.router.Path() != PathReminder {
		t.Fatalf("Pengingat: sheet open %v, on %s", h.app.chrome.notificationsOpen, h.app.router.Path())
	}
}

// The Space pill opens a sheet of the Space cards; a card opens it.
func TestSpaceSwitcherSheet(t *testing.T) {
	h := redesignHarness(t)
	h.tt.SetSize(390, 844)
	h.app.navigate(PathUntukku)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.click("Pindah Space")
	h.tt.Frame()
	h.want("Divisi")
	captureNativeUI(t, h, "hp-pindah-space-0390")
	first := h.app.access.spaces[0]
	h.click(first.Name)
	h.tt.Frame()
	if h.app.chrome.periodOpen || h.app.router.Path() != PathSpaces || h.app.selectedSpaceID() != first.ID {
		t.Fatalf("card: sheet %v, on %s, space %v", h.app.chrome.periodOpen, h.app.router.Path(), h.app.selectedSpaceID())
	}
}

// Option D on the phone: a new notice comes up as one line above the bar
// for aceStripFor, not one already there when Space opened; a tap opens its
// details, Tutup closes them.
func TestAceNoticeLineOnPhone(t *testing.T) {
	now := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	a := &App{}
	old := []bellItem{{key: "lama", title: "Lama", at: now.Add(-time.Hour), deliveries: []api.Delivery{{ID: id.New(), Channel: "device"}}}}
	if _, ok := a.aceStrip(old, now); ok {
		t.Fatal("a line for news there before")
	}
	fresh := append([]bellItem{{key: "baru", title: "Rapat Divisi", body: "10 menit lagi", at: now, deliveries: []api.Delivery{{ID: id.New(), Channel: "device"}}}}, old...)
	it, ok := a.aceStrip(fresh, now)
	if !ok || it.key != "baru" {
		t.Fatalf("no line for a new notice: %+v %v", it, ok)
	}
	if _, ok := a.aceStrip(fresh, now.Add(aceStripFor)); ok {
		t.Fatal("the line stayed past aceStripFor")
	}
	a.ace.stripOpen = true
	if _, ok := a.aceStrip(fresh, now.Add(time.Minute)); !ok {
		t.Fatal("the details closed by themselves")
	}
}
