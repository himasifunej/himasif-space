package timeutil

import (
	"testing"
	"time"
)

func TestFormatShowsWIBWithIndonesianNames(t *testing.T) {
	// A device or browser in UTC must not change what is shown.
	defer func(l *time.Location) { time.Local = l }(time.Local)
	time.Local = time.UTC

	at := time.Date(2026, 12, 16, 1, 52, 0, 0, time.UTC)
	for _, tc := range []struct{ layout, want string }{
		{"2 Jan 15.04", "16 Des 08.52"},
		{"2 Jan 2006 15.04 MST", "16 Des 2026 08.52 WIB"},
		{"Mon, 2 January 2006", "Rab, 16 Desember 2026"},
		{"Monday 15.04", "Rabu 08.52"},
	} {
		if got := Format(at, Zone(""), tc.layout); got != tc.want {
			t.Errorf("Format(%q) = %q, want %q", tc.layout, got, tc.want)
		}
		if got := Format(at, nil, tc.layout); got != tc.want {
			t.Errorf("Format(nil zone, %q) = %q, want %q", tc.layout, got, tc.want)
		}
	}
	may := time.Date(2026, 5, 4, 17, 0, 0, 0, time.UTC)
	if got := Format(may, Zone("Asia/Jakarta"), "Mon 2 Jan / January"); got != "Sel 5 Mei / Mei" {
		t.Errorf("May = %q", got)
	}
}

func TestZoneFallsBackToWIB(t *testing.T) {
	for _, name := range []string{"", "Not/AZone"} {
		loc := Zone(name)
		if loc == nil {
			t.Fatalf("Zone(%q) is nil", name)
		}
		at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).In(loc)
		if _, off := at.Zone(); off != 7*3600 {
			t.Errorf("Zone(%q) offset = %d", name, off)
		}
	}
	if Zone("Asia/Makassar").String() != "Asia/Makassar" {
		t.Error("a known zone is kept")
	}
}
