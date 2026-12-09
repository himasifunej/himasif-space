package timeutil

import (
	"strings"
	"time"
)

// Months and ShortMonths are the Indonesian month names every screen,
// email and bot message uses.
var (
	Months      = [...]string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	ShortMonths = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	Days        = [...]string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
	ShortDays   = [...]string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"}
)

// Zone is the named zone for showing an instant, never nil: a name this
// system does not know, or none, is the default zone, and WIB is the
// fallback when even that cannot be loaded. Never time.Local: the web app
// runs with time.Local as UTC, and the device's zone is not the space's.
func Zone(name string) *time.Location {
	if name != "" {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
	}
	if loc, err := LoadZone(DefaultZoneName); err == nil && loc != nil {
		return loc
	}
	return wib
}

// Format shows t in loc (the default zone when nil) with a time.Format
// layout, Indonesian month and day names in place of the English ones.
// Use the app's 24-hour clock with a dot, "15.04"; "MST" gives "WIB".
func Format(t time.Time, loc *time.Location, layout string) string {
	if loc == nil {
		loc = Zone("")
	}
	t = t.In(loc)
	s := t.Format(layout)
	m, d := t.Month(), t.Weekday()
	s = strings.ReplaceAll(s, m.String(), Months[m-1])
	s = strings.ReplaceAll(s, m.String()[:3], ShortMonths[m-1])
	s = strings.ReplaceAll(s, d.String(), Days[d])
	s = strings.ReplaceAll(s, d.String()[:3], ShortDays[d])
	return s
}
