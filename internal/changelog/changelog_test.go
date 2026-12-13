package changelog

import "testing"

func TestShortDate(t *testing.T) {
	for date, want := range map[string]string{"2026-12-13": "13 Des 2026", "2026-05-01": "1 Mei 2026", "2026-13-01": "2026-13-01", "kapan": "kapan"} {
		if got := (Notes{Date: date}).ShortDate(); got != want {
			t.Errorf("%s = %q, want %q", date, got, want)
		}
	}
	if len(All) == 0 || All[0].ShortDate() == All[0].Date {
		t.Fatalf("newest release's date %q is not YYYY-MM-DD", All[0].Date)
	}
	if n, ok := For("v1.1.0-rc.2"); !ok || n.Version != "1.1.0" {
		t.Fatal("1.1.0-rc.2 takes 1.1.0's notes")
	}
}
