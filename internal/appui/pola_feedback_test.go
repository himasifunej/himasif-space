package appui

import (
	"strings"
	"testing"
	"time"
)

// countText counts the texts on screen equal to s.
func countText(h *harness, s string) int {
	n := 0
	for _, x := range h.tt.Texts() {
		if x == s {
			n++
		}
	}
	return n
}

// Audit F-08, F33: a failed load is an ErrorState whose Coba lagi loads
// again; an empty list says so once, with its action, not twice.
func TestReminderEmptyAndErrorStates(t *testing.T) {
	h, f := reminderHarness(t)
	h.tt.SetSize(1440, 900)
	h.app.router.Replace(PathReminder)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()

	// Failed load: the error, Coba lagi, and no empty list.
	h.app.reminders.loaded, h.app.reminders.err = false, "Tidak dapat menghubungi server. Periksa koneksi, lalu coba lagi."
	h.tt.Frame()
	h.want("Pengingat belum dapat dimuat")
	h.dontWant("Belum ada pengingat")
	captureNativeUI(t, h, "error-reminder-1440")
	h.click("Coba lagi")
	settleReminders(t, h)
	h.tt.Frame()
	if !h.app.reminders.loaded || h.app.reminders.err != "" {
		t.Fatalf("Coba lagi did not load: loaded %v err %q", h.app.reminders.loaded, h.app.reminders.err)
	}

	// Empty: one message, in the panel, with Reminder baru.
	f.items = nil
	h.app.loadReminders()
	settleReminders(t, h)
	h.tt.Frame()
	if n := countText(h, "Belum ada pengingat"); n != 1 {
		t.Fatalf("%d empty messages, want 1: %q", n, h.tt.Texts())
	}
	h.dontWant("Pilih pengingat")
	captureNativeUI(t, h, "empty-reminder-1440")

	h.tt.SetSize(390, 844)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	if n := countText(h, "Belum ada pengingat"); n != 1 {
		t.Fatalf("phone: %d empty messages, want 1", n)
	}
	captureNativeUI(t, h, "empty-reminder-390")
}

// Audit F33: Rapat with no meetings says so once, in the detail pane,
// with Buat rapat for who may create one.
func TestMeetingsEmptyStateOnce(t *testing.T) {
	h, _ := drawerHarness(t, nil)
	h.app.tasks.draft = nil
	h.app.chrome.tab = "Rapat"
	h.app.meetings = meetingsState{space: h.app.selectedSpaceID(), loaded: true}
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	if n := countText(h, "Belum ada rapat"); n != 1 {
		t.Fatalf("%d empty messages, want 1: %q", n, h.tt.Texts())
	}
	h.dontWant("Belum ada rapat.")
	captureNativeUI(t, h, "empty-rapat-1440")
}

// Audit F37, F36: a toast shows at the bottom, right on a desktop and in
// the middle on a phone, away from the search box and tabs; and it says
// what happened.
func TestToastAtTheBottom(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		h := newChromeHarness(t, nil)
		h.tt.SetSize(size[0], size[1])
		testAuthorizedSpace(h.app, h.api.divisions[0])
		h.app.router.Push(PathSpaces)
		h.tt.Frame()
		h.app.toast("Undangan dikirim ke 232410101090@mail.unej.ac.id.", nil)
		h.tt.Frame()
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
		r, ok := h.tt.Find("Undangan dikirim ke 232410101090@mail.unej.ac.id.")
		if !ok {
			t.Fatalf("no toast in %q", h.tt.Texts())
		}
		if r.Y < float32(size[1])/2 {
			t.Fatalf("%dx%d: toast at %+v, not at the bottom", size[0], size[1], r)
		}
		mid := r.X + r.W/2
		if size[0] > mobileMaxWidth && mid < float32(size[0])/2 {
			t.Fatalf("desktop toast at %+v, not at the right", r)
		}
		if size[0] < mobileMaxWidth && (mid < float32(size[0])*.3 || mid > float32(size[0])*.7) {
			t.Fatalf("phone toast at %+v, not centred", r)
		}
		captureNativeUI(t, h, map[int]string{1440: "toast-1440", 390: "toast-390"}[size[0]])
	}
	for _, action := range []string{"Checklist", "Komentar", "Pencocokan bukti", "Tugas"} {
		if s := taskDoneText(action); strings.Contains(s, "server") || s == "" {
			t.Errorf("%s: %q", action, s)
		}
	}
}
