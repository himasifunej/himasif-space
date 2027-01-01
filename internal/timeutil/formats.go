package timeutil

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// The one table of date and time formats (audit 1.0.1 "Format tanggal &
// jam", F28, F-12, F-13). Every screen, notification, email and bot
// message shows instants through these, in the zone given (WIB by
// default), with Indonesian names and a dot in the clock. Never ISO dates,
// "02 Jan", "15:04" or AM/PM for what a person reads.
//
//	Clock       07.00                    a time alone
//	ShortDate   9 Des                    a date this year
//	LongDate    9 Des 2026               across years, archives
//	DateClock   Rab, 9 Des · 07.00       lists and cards
//	Full        9 Des 2026 · 07.00 WIB   details, notifications, email
//	DayDate     Sel, 10 Nov 2026         a deadline date without a clock
//	FullDay     Sel, 10 Nov 2026 · 15.00 WIB   task reminders in WA
//	DayTitle    Rabu, 9 Desember         Untukku and Agenda day headings
//	ClockRange  07.00–08.30              a meeting's hours
//	Relative    hari ini, besok, 3 hari lagi, kemarin
const (
	LayoutClock     = "15.04"
	LayoutShortDate = "2 Jan"
	LayoutLongDate  = "2 Jan 2006"
	LayoutDateClock = "Mon, 2 Jan · 15.04"
	LayoutFull      = "2 Jan 2006 · 15.04 MST"
	LayoutDayDate   = "Mon, 2 Jan 2006"
	LayoutFullDay   = "Mon, 2 Jan 2006 · 15.04 MST"
	LayoutDayTitle  = "Monday, 2 January"
)

// Clock is "07.00".
func Clock(t time.Time, loc *time.Location) string { return Format(t, loc, LayoutClock) }

// ShortDate is "9 Des".
func ShortDate(t time.Time, loc *time.Location) string { return Format(t, loc, LayoutShortDate) }

// LongDate is "9 Des 2026".
func LongDate(t time.Time, loc *time.Location) string { return Format(t, loc, LayoutLongDate) }

// DateClock is "Rab, 9 Des · 07.00".
func DateClock(t time.Time, loc *time.Location) string { return Format(t, loc, LayoutDateClock) }

// Full is "9 Des 2026 · 07.00 WIB".
func Full(t time.Time, loc *time.Location) string { return Format(t, loc, LayoutFull) }

// DayDate is "Sel, 10 Nov 2026".
func DayDate(t time.Time, loc *time.Location) string { return Format(t, loc, LayoutDayDate) }

// FullDay is "Sel, 10 Nov 2026 · 15.00 WIB".
func FullDay(t time.Time, loc *time.Location) string { return Format(t, loc, LayoutFullDay) }

// DayTitle is "Rabu, 9 Desember".
func DayTitle(t time.Time, loc *time.Location) string { return Format(t, loc, LayoutDayTitle) }

// ClockRange is "07.00–08.30"; without an end, the start alone.
func ClockRange(start time.Time, end *time.Time, loc *time.Location) string {
	if end == nil {
		return Clock(start, loc)
	}
	return Clock(start, loc) + "–" + Clock(*end, loc)
}

// DateText shows a date without time as LongDate does: "9 Des 2026".
func DateText(d Date) string {
	if d.IsZero() {
		return ""
	}
	return fmt.Sprintf("%d %s %d", d.Day, ShortMonths[d.Month-1], d.Year)
}

// Relative names d from today within a week: "hari ini", "besok",
// "kemarin", "3 hari lagi", "2 hari lalu"; further away, ShortDate (with
// the year when it is not today's).
func Relative(d, today Date) string {
	n := int(d.utc().Sub(today.utc()).Hours() / 24)
	switch {
	case n == 0:
		return "hari ini"
	case n == 1:
		return "besok"
	case n == -1:
		return "kemarin"
	case n > 1 && n <= 7:
		return strconv.Itoa(n) + " hari lagi"
	case n < -1 && n >= -7:
		return strconv.Itoa(-n) + " hari lalu"
	}
	if d.Year != today.Year {
		return DateText(d)
	}
	return fmt.Sprintf("%d %s", d.Day, ShortMonths[d.Month-1])
}

// ParseClock reads a 24-hour clock as people type it: "16.30", "16:30",
// "7.05", "0730" or "16". There is no AM or PM.
func ParseClock(s string) (hour, minute int, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 0, false
	}
	var hs, ms string
	if i := strings.IndexAny(s, ".:"); i >= 0 {
		hs, ms = s[:i], s[i+1:]
	} else if len(s) == 4 {
		hs, ms = s[:2], s[2:]
	} else {
		hs, ms = s, "00"
	}
	if len(hs) < 1 || len(hs) > 2 || len(ms) != 2 {
		return 0, 0, false
	}
	h, err1 := strconv.Atoi(hs)
	m, err2 := strconv.Atoi(ms)
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 || strings.ContainsAny(hs+ms, "+-") {
		return 0, 0, false
	}
	return h, m, true
}

// ClockText is the shown clock of hour and minute: "07.05".
func ClockText(hour, minute int) string { return fmt.Sprintf("%02d.%02d", hour, minute) }

// WireClock is the "15:04" a typed clock is sent as to the server, which
// reads only that; "" when s is not a clock.
func WireClock(s string) string {
	h, m, ok := ParseClock(s)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", h, m)
}

// AtClock is the instant of date d at a typed clock in loc.
func AtClock(d Date, clock string, loc *time.Location) (time.Time, bool) {
	h, m, ok := ParseClock(clock)
	if !ok || d.IsZero() {
		return time.Time{}, false
	}
	if loc == nil {
		loc = Zone("")
	}
	return d.At(h, m, loc), true
}
