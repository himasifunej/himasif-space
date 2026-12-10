package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/id"
)

// within fails unless the element labelled s is inside the w×h window.
func (h *harness) within(t *testing.T, s string, w, hgt float32) ui.Rect {
	t.Helper()
	r, ok := h.tt.Find(s)
	if !ok {
		t.Fatalf("%q not found; texts %q", s, h.tt.Texts())
	}
	if r.X < 0 || r.Y < 0 || r.X+r.W > w+.5 || r.Y+r.H > hgt+.5 {
		t.Fatalf("%q at %+v is out of the %vx%v window", s, r, w, hgt)
	}
	return r
}

func overlap(a, b ui.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// Demo 1.0.6: the header's Ping box ran off the left edge and its toggle,
// "Pilih banyak" and Kirim collided. At every width the box, or the
// dialog where the header is narrow, stays in the window, and the three
// controls keep apart.
func TestPingComposerFitsEveryWidth(t *testing.T) {
	for _, size := range []struct {
		w, h float32
		box  bool
	}{{1440, 900, true}, {1180, 800, true}, {1024, 768, false}, {768, 1024, false}} {
		h, _, people := pingAHarness(t)
		h.tt.SetSize(int(size.w), int(size.h))
		h.settle()
		h.tt.Frame()
		h.click("Ping")
		h.tt.Frame()
		if h.app.pingUI.boxOpen != size.box || h.app.chrome.pingOpen == size.box {
			t.Fatalf("%v: box %v dialog %v", size.w, h.app.pingUI.boxOpen, h.app.chrome.pingOpen)
		}
		h.app.notificationSettingsState.recipients = []id.ID{people[0].ID}
		h.tt.Frame()
		h.tt.Frame()
		send := h.within(t, "Kirim ke 1 orang", size.w, size.h)
		wa := h.within(t, "Juga ke WhatsApp", size.w, size.h)
		if overlap(send, wa) {
			t.Fatalf("%v: Kirim %+v runs into the WhatsApp toggle %+v", size.w, send, wa)
		}
		if size.box {
			panel := h.within(t, "Kirim ping cepat", size.w, size.h)
			more := h.within(t, "Pilih banyak", size.w, size.h)
			if overlap(send, more) || overlap(more, wa) {
				t.Fatalf("%v: Pilih banyak %+v, Kirim %+v, toggle %+v collide", size.w, more, send, wa)
			}
			for _, r := range []ui.Rect{send, more, wa} {
				if r.X < panel.X || r.X+r.W > panel.X+panel.W+.5 {
					t.Fatalf("%v: %+v sticks out of the box %+v", size.w, r, panel)
				}
			}
		}
	}
}

// On a phone the composer is a sheet from the bottom, the whole width.
func TestPingComposerPhoneSheet(t *testing.T) {
	h, _, people := pingAHarness(t)
	h.tt.SetSize(390, 844)
	h.settle()
	h.app.chrome.pingOpen = true
	h.tt.Frame()
	h.app.notificationSettingsState.recipients = []id.ID{people[0].ID}
	h.settle()
	h.tt.Frame()
	send := h.within(t, "Kirim ke 1 orang", 390, 844)
	h.within(t, "Tutup ping", 390, 844)
	if send.W < 300 {
		t.Fatalf("Kirim on a phone is %v wide; want the sheet's width", send.W)
	}
	if send.Y+send.H < 844-120 {
		t.Fatalf("Kirim at %+v; want it at the bottom sheet's foot", send)
	}
}

// The header gives up its words before the title: between 900 and 1100
// px the members chip and Ping are icons, under 900 the header is narrow.
func TestHeaderLayoutWidths(t *testing.T) {
	for _, c := range []struct {
		w              float32
		narrow, labels bool
	}{{1192, false, true}, {1000, false, false}, {899, true, false}} {
		l := headerLayoutFor(c.w)
		if l.narrow != c.narrow || l.membersLabel != c.labels || l.pingLabel != c.labels {
			t.Fatalf("%v: %+v", c.w, l)
		}
	}
}
