package timeutil

import (
	"testing"
	"time"
)

// The format table of the audit, through one helper per kind, the same
// whatever the machine's zone.
func TestFormatTable(t *testing.T) {
	defer func(l *time.Location) { time.Local = l }(time.Local)
	time.Local = time.UTC
	at := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC) // 07.00 WIB
	end := at.Add(90 * time.Minute)
	for _, tc := range []struct{ got, want string }{
		{Clock(at, nil), "07.00"},
		{ShortDate(at, nil), "9 Des"},
		{LongDate(at, nil), "9 Des 2026"},
		{DateClock(at, nil), "Rab, 9 Des · 07.00"},
		{Full(at, nil), "9 Des 2026 · 07.00 WIB"},
		{DayDate(at, nil), "Rab, 9 Des 2026"},
		{FullDay(at, nil), "Rab, 9 Des 2026 · 07.00 WIB"},
		{DayTitle(at, nil), "Rabu, 9 Desember"},
		{ClockRange(at, &end, nil), "07.00–08.30"},
		{ClockRange(at, nil, nil), "07.00"},
		{DateText(Date{Year: 2027, Month: 12, Day: 1}), "1 Des 2027"},
		{DateText(Date{}), ""},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

func TestRelative(t *testing.T) {
	today := Date{Year: 2026, Month: 12, Day: 30}
	for _, tc := range []struct {
		days int
		want string
	}{{0, "hari ini"}, {1, "besok"}, {-1, "kemarin"}, {3, "3 hari lagi"}, {-2, "2 hari lalu"}, {7, "7 hari lagi"}, {-10, "20 Des"}, {9, "8 Jan 2027"}} {
		if got := Relative(today.AddDays(tc.days), today); got != tc.want {
			t.Errorf("Relative(%+d) = %q, want %q", tc.days, got, tc.want)
		}
	}
}

// Clocks are typed in 24 hours, with a dot or a colon; never AM/PM.
func TestParseClock(t *testing.T) {
	for _, tc := range []struct {
		in       string
		h, m     int
		ok       bool
		wire, ui string
	}{
		{"16.30", 16, 30, true, "16:30", "16.30"},
		{"16:30", 16, 30, true, "16:30", "16.30"},
		{" 7.05 ", 7, 5, true, "07:05", "07.05"},
		{"0730", 7, 30, true, "07:30", "07.30"},
		{"16", 16, 0, true, "16:00", "16.00"},
		{"00.00", 0, 0, true, "00:00", "00.00"},
		{"24.00", 0, 0, false, "", ""},
		{"15.60", 0, 0, false, "", ""},
		{"3 PM", 0, 0, false, "", ""},
		{"1.5", 0, 0, false, "", ""},
		{"-1.00", 0, 0, false, "", ""},
		{"", 0, 0, false, "", ""},
	} {
		h, m, ok := ParseClock(tc.in)
		if ok != tc.ok || ok && (h != tc.h || m != tc.m) {
			t.Errorf("ParseClock(%q) = %d %d %v", tc.in, h, m, ok)
		}
		if got := WireClock(tc.in); got != tc.wire {
			t.Errorf("WireClock(%q) = %q", tc.in, got)
		}
		if ok && ClockText(h, m) != tc.ui {
			t.Errorf("ClockText(%q) = %q", tc.in, ClockText(h, m))
		}
	}
	at, ok := AtClock(Date{Year: 2026, Month: 12, Day: 9}, "07.00", nil)
	if !ok || !at.Equal(time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("AtClock = %v %v", at, ok)
	}
}
