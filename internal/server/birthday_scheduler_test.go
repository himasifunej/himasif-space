package server

import (
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

func bdayWIB(y int, mo time.Month, d, hh, mm int) time.Time {
	return time.Date(y, mo, d, hh, mm, 0, 0, timeutil.Zone("Asia/Jakarta"))
}

func birthdayTargetFor(settings api.BirthdaySettings) birthdayTarget {
	return birthdayTarget{Period: id.New(), Division: id.New(), Connection: id.New(), Group: id.New(), JID: "120363000000000000@g.us", Settings: settings}
}

func birthdayDailyKey(b birthdayTarget, day string) string {
	return "birthday:" + b.Period.String() + ":" + b.Division.String() + ":" + day
}

func TestBirthdaySlotBoundaries(t *testing.T) {
	enabled := func() api.BirthdaySettings {
		return api.BirthdaySettings{Enabled: true, Time: "07:10", FollowUp: "16:00", Source: "space"}
	}
	today := "2026-12-31"

	for _, tc := range []struct {
		name     string
		settings func() api.BirthdaySettings
		at       time.Time
		want     string // "" means no slot; otherwise suffix relative to birthdayDailyKey
		follow   bool
	}{
		{"disabled", func() api.BirthdaySettings { c := enabled(); c.Enabled = false; return c }, bdayWIB(2026, 12, 31, 7, 10), "", false},
		{"invalid time", func() api.BirthdaySettings { c := enabled(); c.Time = "24:00"; return c }, bdayWIB(2026, 12, 31, 7, 10), "", false},
		{"blank time", func() api.BirthdaySettings { c := enabled(); c.Time = ""; return c }, bdayWIB(2026, 12, 31, 7, 10), "", false},
		{"midnight before time", enabled, bdayWIB(2026, 12, 31, 0, 0), "", false},
		{"one minute before", enabled, bdayWIB(2026, 12, 31, 7, 9), "", false},
		{"at daily time", enabled, bdayWIB(2026, 12, 31, 7, 10), ":daily", false},
		{"seconds ignored", enabled, time.Date(2026, 12, 31, 7, 10, 59, 0, timeutil.Zone("Asia/Jakarta")), ":daily", false},
		{"just before follow up", enabled, bdayWIB(2026, 12, 31, 15, 59), ":daily", false},
		{"at follow up", enabled, bdayWIB(2026, 12, 31, 16, 0), ":followup", true},
		{"end of day", enabled, bdayWIB(2026, 12, 31, 23, 59), ":followup", true},
		{"no follow up", func() api.BirthdaySettings { c := enabled(); c.FollowUp = ""; return c }, bdayWIB(2026, 12, 31, 23, 59), ":daily", false},
		{"follow up invalid", func() api.BirthdaySettings { c := enabled(); c.FollowUp = "16:60"; return c }, bdayWIB(2026, 12, 31, 23, 59), ":daily", false},
		{"follow up equals daily", func() api.BirthdaySettings { c := enabled(); c.FollowUp = "07:10"; return c }, bdayWIB(2026, 12, 31, 23, 59), ":daily", false},
		{"follow up before daily", func() api.BirthdaySettings { c := enabled(); c.FollowUp = "07:00"; return c }, bdayWIB(2026, 12, 31, 23, 59), ":daily", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := birthdayTargetFor(tc.settings())
			want := ""
			if tc.want != "" {
				want = birthdayDailyKey(b, today) + tc.want
			}
			key, follow := b.slot(tc.at)
			if key != want || follow != tc.follow {
				t.Fatalf("got (%q,%v), want (%q,%v)", key, follow, want, tc.follow)
			}
		})
	}
}

func TestBirthdaySlotIdentityStablePerDay(t *testing.T) {
	cfg := api.BirthdaySettings{Enabled: true, Time: "07:10", FollowUp: "16:00", Source: "space"}
	b := birthdayTargetFor(cfg)
	today := bdayWIB(2026, 12, 31, 7, 10)

	key1, _ := b.slot(today)
	key2, _ := b.slot(today.Add(3 * time.Hour))
	if key1 != key2 {
		t.Fatalf("daily key changed within the same day: %q vs %q", key1, key2)
	}
	keyTomorrow, _ := b.slot(today.AddDate(0, 0, 1))
	if keyTomorrow == key1 {
		t.Fatal("next day reused the previous slot key")
	}

	// Changing only the group/JID or connection does not create a second key.
	other := b
	other.JID = "120363000000000001@g.us"
	other.Group, other.Connection = id.New(), id.New()
	if k, _ := other.slot(today); k != key1 {
		t.Fatalf("group change altered slot key: %q vs %q", k, key1)
	}

	followKey, _ := b.slot(bdayWIB(2026, 12, 31, 16, 0))
	if followKey != birthdayDailyKey(b, "2026-12-31")+":followup" {
		t.Fatalf("follow-up key unexpected: %q", followKey)
	}
}

func TestBirthdaySnapshotSensitivity(t *testing.T) {
	cfg := api.BirthdaySettings{Enabled: true, Time: "07:10", FollowUp: "16:00", Source: "space"}
	b := birthdayTargetFor(cfg)
	key := birthdayDailyKey(b, "2026-12-31") + ":daily"
	people := []api.BirthdayPerson{{ID: id.New(), Name: "Contoh", Cohort: "2026", MonthDay: "12-31", Phone: "628000000001"}}

	base := b.snapshot(key, people)
	if base != b.snapshot(key, people) {
		t.Fatal("snapshot is not deterministic")
	}
	if base == b.snapshot(key+":followup", people) {
		t.Fatal("follow-up slot shares the daily snapshot")
	}
	if base == b.snapshot(key, []api.BirthdayPerson{{ID: people[0].ID, Name: "Lain", Cohort: "2026", MonthDay: "12-31", Phone: "628000000001"}}) {
		t.Fatal("different person does not change the snapshot")
	}
	if base == b.snapshot(key, nil) {
		t.Fatal("empty roster shares the populated snapshot")
	}
	changed := b
	changed.JID = "120363000000000001@g.us"
	if base == changed.snapshot(key, people) {
		t.Fatal("group remap does not change the snapshot")
	}
	changed = b
	changed.Settings.Time = "07:11"
	if base == changed.snapshot(key, people) {
		t.Fatal("settings edit does not change the snapshot")
	}
}
