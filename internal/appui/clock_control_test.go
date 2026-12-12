package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// #122: the clock is written as HH.MM while it is typed.
func TestFormatClockTyping(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "1": "1", "10": "10", "102": "10.2", "1020": "10.20", "10201": "10.20",
		"9": "09", "930": "09.30", "24": "02.4", "2359": "23.59",
		"10:20": "10.20", "9.30": "09.30", "9.3": "9.3", "10.": "10.", "1a0b2": "10.2",
	} {
		if got := formatClockTyping(in); got != want {
			t.Errorf("formatClockTyping(%q) = %q, want %q", in, got, want)
		}
	}
}

// #122: the arrows move five minutes, to a multiple of five, round
// midnight; an empty clock starts at 09.00.
func TestStepClock(t *testing.T) {
	for _, c := range []struct {
		in   string
		dir  int
		want string
	}{
		{"10.20", 1, "10.25"}, {"10.20", -1, "10.15"}, {"10.22", 1, "10.25"}, {"10.22", -1, "10.20"},
		{"23.55", 1, "00.00"}, {"00.00", -1, "23.55"}, {"", 1, "09.00"}, {"abc", -1, "09.00"},
	} {
		if got := stepClock(c.in, c.dir); got != c.want {
			t.Errorf("stepClock(%q, %d) = %q, want %q", c.in, c.dir, got, c.want)
		}
	}
}

// #122: one control per clock. Typed digits become HH.MM, Up and Down in
// the field step five minutes, and where the platform has a time picker
// (the web) a phone opens it from the field and a desktop beside it.
func TestClockControl(t *testing.T) {
	a := New(nil, nil, func(fn func()) { fn() })
	clock := ""
	view := func(w int) *ui.Tester {
		return ui.NewTester(func(c *ui.Context) {
			c.SetTheme(spaceTheme(false, "sand", false))
			ui.Column(c).FillWidth().Padding(16).Children(func() { a.clockControl(c, "k", "Jam", &clock) })
		}, w, 400)
	}
	tt := view(1440)
	tt.Frame()
	if tt.HasText("Pilih jam dari daftar") {
		t.Fatal("desktop app offers a picker it does not have")
	}
	if err := tt.Click("Jam"); err != nil {
		t.Fatal(err)
	}
	tt.Type("1020")
	tt.Frame()
	if clock != "10.20" {
		t.Fatalf("typed 1020 → %q", clock)
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if clock != "10.25" {
		t.Fatalf("Up → %q", clock)
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if clock != "10.15" {
		t.Fatalf("Down Down → %q", clock)
	}

	var asked []string
	a.PickTime = func(current string, done func(string)) { asked = append(asked, current); done("07:45") }
	tt = view(1440)
	tt.Frame()
	if err := tt.Click("Pilih jam dari daftar"); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != "10:15" || clock != "07.45" {
		t.Fatalf("desktop browser picker: asked %v, clock %q", asked, clock)
	}
	tt = view(390)
	tt.Frame()
	if tt.HasText("Majukan jam 5 menit") {
		t.Fatal("phone shows arrows beside its own picker")
	}
	if err := tt.Click("Jam: 07.45"); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 2 || asked[1] != "07:45" {
		t.Fatalf("phone picker asked %v", asked)
	}
}
