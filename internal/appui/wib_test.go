package appui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
)

// The owner's report (9 Dec 2026, about 09.00 WIB): a pending invite read
// "berlaku hingga 16 Dec 01:52" on the web, which runs with time.Local as
// UTC. Every time shows in WIB with Indonesian months, whatever the
// device's zone, the sync chip included.
func TestTimesShowWIBWhateverTheDevice(t *testing.T) {
	defer func(l *time.Location) { time.Local = l }(time.Local)
	time.Local = time.UTC

	at := time.Date(2026, 12, 16, 1, 52, 0, 0, time.UTC)
	sent := time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC) // 9 Des 03.00 WIB
	inv := api.Invitation{Status: api.InvitationPending, CreatedAt: sent, ExpiresAt: at}
	a := &App{}
	if got, want := inviteStatus(inv, a.homeZone()), "dikirim 9 Des · berlaku hingga Rab, 16 Des · 08.52"; got != want {
		t.Errorf("pending invite = %q, want %q", got, want)
	}
	inv.Status = api.InvitationExpired
	if got, want := inviteStatus(inv, a.homeZone()), "kedaluwarsa 16 Des 2026"; got != want {
		t.Errorf("expired invite = %q, want %q", got, want)
	}
	for _, zone := range []string{"", "Asia/Jakarta", "Bukan/Zona"} {
		if got, want := taskTimestamp(at, zone), "16 Des 2026 · 08.52 WIB"; got != want {
			t.Errorf("taskTimestamp(%q) = %q, want %q", zone, got, want)
		}
		if got, want := taskDate(nil, &at, zone), "16 Des 2026 · 08.52 WIB"; got != want {
			t.Errorf("taskDate(%q) = %q, want %q", zone, got, want)
		}
	}
	if got, want := pingDayLabel(at, at, "Bukan/Zona"), "Hari ini · Rab 16 Des"; got != want {
		t.Errorf("pingDayLabel = %q, want %q", got, want)
	}
	if got := monitorDate(api.MonitorSpaceSummary{LastMeeting: "Rapat", LastMeetingAt: &at}); got != "Rapat · 16 Des" {
		t.Errorf("monitorDate = %q", got)
	}
	a.conn, a.syncedAt = connOnline, time.Date(2026, 12, 9, 2, 2, 0, 0, time.UTC)
	if got, want := a.syncState(&ui.Theme{}).text, "Tersinkron · 09.02"; got != want {
		t.Errorf("sync chip = %q, want %q", got, want)
	}
	// Ace's "today" is WIB's day: 23.30 UTC on 15 Dec is 16 Dec 06.30 WIB.
	a.screen = screenShell
	a.meetings.items = []api.Meeting{{Title: "Rapat", StartsAt: at}}
	if got, want := a.IslandToday(time.Date(2026, 12, 15, 23, 30, 0, 0, time.UTC)), "Rapat · 08.52"; got != want {
		t.Errorf("IslandToday = %q, want %q", got, want)
	}
}
