//go:build !js

package island

import (
	"math"
	"testing"
	"time"
)

func TestPriorityFIFOReplacementAndOverflow(t *testing.T) {
	now := time.Unix(100, 0)
	m := Machine{}
	if !m.Push(Item{Tag: "first"}, now) || m.State != Banner {
		t.Fatal("first must immediately become banner")
	}
	m.Push(Item{Tag: "info", Priority: 0}, now)
	m.Push(Item{Tag: "ping1", Priority: 3}, now)
	m.Push(Item{Tag: "ping2", Priority: 3}, now)
	m.Push(Item{Tag: "info", Priority: 2, Value: "replacement"}, now)
	for _, want := range []string{"ping1", "ping2", "info"} {
		m.Dismiss(now)
		now = now.Add(120 * time.Millisecond)
		m.Tick(now, false, false, false)
		if m.Current == nil || m.Current.Tag != want {
			t.Fatalf("want %s, got %+v", want, m.Current)
		}
	}
	if m.Current.Value != "replacement" {
		t.Fatal("tag did not replace")
	}
	m.Push(Item{Tag: "info", Value: "current replacement"}, now)
	if m.Current.Value != "current replacement" || len(m.Queue) != 0 {
		t.Fatal("current replacement enqueued twice")
	}
	for i := 0; i < Capacity; i++ {
		if !m.Push(Item{}, now) {
			t.Fatal("premature overflow")
		}
	}
	if m.Push(Item{}, now) {
		t.Fatal("overflow must return false for OS fallback")
	}
}

func TestHoverClickLeaveEscapeAndExpiry(t *testing.T) {
	now := time.Unix(100, 0)
	m := Machine{}
	m.Push(Item{}, now)
	m.Tick(now, true, false, false)
	m.Tick(now.Add(3*time.Second), true, false, false)
	if m.State != Banner {
		t.Fatal("the pointer alone expanded the notice")
	}
	m.Tick(now.Add(3*time.Second), true, true, false)
	if m.State != Expanded {
		t.Fatal("did not expand on click")
	}
	leave := now.Add(4 * time.Second)
	m.Tick(leave, false, false, false)
	m.Tick(leave.Add(OpenAway-time.Millisecond), false, false, false)
	if !m.Closing.IsZero() {
		t.Fatal("closed before OpenAway")
	}
	m.Tick(leave.Add(OpenAway), false, false, false)
	if m.Closing.IsZero() {
		t.Fatal("did not close after OpenAway")
	}
	m.Tick(leave.Add(OpenAway+120*time.Millisecond), false, false, false)
	if m.State != Hidden || m.Current != nil {
		t.Fatal("did not hide after exit")
	}
	m.Push(Item{}, now)
	m.Tick(now, true, true, false)
	if m.State != Expanded {
		t.Fatal("click should expand immediately")
	}
	m.Tick(now, false, false, true)
	m.Tick(now.Add(120*time.Millisecond), false, false, false)
	if m.State != Hidden {
		t.Fatal("escape did not hide")
	}
	m.Push(Item{}, now)
	m.Tick(now.Add(BannerDuration), false, false, false)
	if m.Closing.IsZero() {
		t.Fatal("banner did not expire")
	}
}

func TestHoverPausesExpiry(t *testing.T) {
	now := time.Unix(100, 0)
	m := Machine{}
	m.Push(Item{}, now)
	m.Tick(now.Add(10*time.Second), true, false, false)
	if !m.Closing.IsZero() {
		t.Fatal("hover must pause expiry")
	}
}

func TestSpringContinuityAndSettling(t *testing.T) {
	p, v := 200., 0.
	for i := 0; i < 120; i++ {
		p, v = Spring(p, v, 380, 1./120)
	}
	if math.Abs(p-380) > .1 || math.Abs(v) > .2 {
		t.Fatalf("spring did not settle %v %v", p, v)
	}
	p, v = Spring(240, 123, 440, 0)
	if p != 240 || v != 123 {
		t.Fatal("target change must retain position and velocity")
	}
	a, b := Spring(200, 0, 440, .1)
	a, b = Spring(a, b, 440, .1)
	c, d := Spring(200, 0, 440, .2)
	if math.Abs(a-c) > 1e-9 || math.Abs(b-d) > 1e-9 {
		t.Fatal("spring depends on frame rate")
	}
	for _, x := range []float64{0, .1, .5, 1} {
		if y := Ease(x); y < 0 || y > 1 {
			t.Fatalf("invalid ease %v", y)
		}
	}
	if math.Abs(Ease(0)) > 1e-6 || math.Abs(Ease(1)-1) > 1e-6 {
		t.Fatal("ease endpoints")
	}
}

// Owner's batch of 8 meetings: closing the open details shows the next
// notice still open; the island folds only when the queue is empty, and a
// notice that lapses by itself folds it too. Tutup semua drops the queue.
func TestDismissKeepsTheDetailsOpenThroughTheQueue(t *testing.T) {
	now := time.Unix(0, 0)
	var m Machine
	for _, tag := range []string{"a", "b", "c"} {
		m.Push(Item{Tag: tag}, now)
	}
	m.Tick(now, true, true, false)
	if m.State != Expanded {
		t.Fatal("not open")
	}
	m.Dismiss(now)
	now = now.Add(150 * time.Millisecond)
	m.Tick(now, true, false, false)
	if m.Current == nil || m.Current.Tag != "b" || m.State != Expanded {
		t.Fatalf("after Tutup: %+v state %v", m.Current, m.State)
	}
	// A click outside: b lapses, and the island folds to c's banner.
	m.Outside(now)
	now = now.Add(150 * time.Millisecond)
	m.Tick(now, false, false, false)
	if m.Current == nil || m.Current.Tag != "c" || m.State != Banner {
		t.Fatalf("after lapse: %+v state %v", m.Current, m.State)
	}
	m.Push(Item{Tag: "d"}, now)
	m.Push(Item{Tag: "e"}, now)
	if dropped := m.DismissAll(now); len(dropped) != 2 {
		t.Fatalf("dropped %d", len(dropped))
	}
	now = now.Add(150 * time.Millisecond)
	m.Tick(now, false, false, false)
	if m.Current != nil || m.State != Hidden {
		t.Fatalf("after Tutup semua: %+v", m.Current)
	}
}

// A notice with a Hold stays that long, and keeps it when replaced.
func TestMachineHold(t *testing.T) {
	var m Machine
	now := time.Now()
	m.Push(Item{Tag: "ace", Hold: time.Minute}, now)
	if got := m.Until.Sub(now); got != time.Minute {
		t.Fatalf("until %v", got)
	}
	m.Push(Item{Tag: "ace", Hold: time.Minute}, now.Add(time.Second))
	if got := m.Until.Sub(now); got != time.Minute+time.Second {
		t.Fatalf("replaced until %v", got)
	}
	m.Tick(now.Add(BannerDuration+time.Second), false, false, false)
	if m.Current == nil || !m.Closing.IsZero() {
		t.Fatal("closed at the default banner time")
	}
}

// A notice that times out is lapsed (kept for the inbox); one closed by
// the user is not; Show opens an item at once.
func TestMachineLapsedAndShow(t *testing.T) {
	var m Machine
	now := time.Now()
	m.Push(Item{Tag: "a"}, now)
	m.Tick(now.Add(BannerDuration), false, false, false)
	if len(m.Lapsed) != 1 || m.Lapsed[0].Tag != "a" {
		t.Fatalf("lapsed %+v", m.Lapsed)
	}
	m.Lapsed = nil
	m.Tick(now.Add(BannerDuration+time.Second), false, false, false)
	m.Push(Item{Tag: "b"}, now.Add(2*BannerDuration))
	m.Dismiss(now.Add(2 * BannerDuration))
	m.Tick(now.Add(3*BannerDuration), false, false, false)
	if len(m.Lapsed) != 0 {
		t.Fatalf("a dismissed notice lapsed: %+v", m.Lapsed)
	}
	m.Show(Item{Tag: "c"}, now)
	if m.Current == nil || m.Current.Tag != "c" || m.State != Expanded {
		t.Fatalf("show %+v", m)
	}
}

// A click outside the opened details closes them at once, the notice going
// to the inbox (Lapsed); outside a banner, it does nothing.
func TestOutsideClosesOpenedDetails(t *testing.T) {
	now := time.Unix(0, 0)
	var m Machine
	m.Push(Item{Tag: "a"}, now)
	m.Outside(now)
	if !m.Closing.IsZero() {
		t.Fatal("a click outside closed a banner")
	}
	m.Tick(now, true, true, false)
	m.Outside(now)
	if m.Closing.IsZero() || len(m.Lapsed) != 1 {
		t.Fatalf("outside: closing %v lapsed %d", m.Closing, len(m.Lapsed))
	}
}
