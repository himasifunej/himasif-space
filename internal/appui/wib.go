package appui

import (
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Every time the app shows is in the space's zone, WIB (Asia/Jakarta) by
// default, with Indonesian month names and the "15.04" clock, whatever
// the device's zone: the web app runs with time.Local as UTC, and a
// desktop set to another zone must not move a Deadline. Never .Local()
// or time.Local for what a person reads.

// homeLoc is the default zone, never nil (a fixed UTC+7 "WIB" when the
// zone database is missing).
func homeLoc() *time.Location { return timeutil.Zone(timeutil.DefaultZoneName) }

// showAt shows t in loc (the default zone when nil) with a time.Format
// layout, Indonesian names in place of English ones.
func showAt(t time.Time, loc *time.Location, layout string) string {
	return timeutil.Format(t, loc, layout)
}

// inviteStatus is a pending invite's line in Anggota: "dikirim 9 Des ·
// berlaku hingga 16 Des 08.52", or when it lapsed "kedaluwarsa 16 Des 2026".
func inviteStatus(inv api.Invitation, loc *time.Location) string {
	if inv.Status == api.InvitationExpired {
		return "kedaluwarsa " + showAt(inv.ExpiresAt, loc, "2 Jan 2006")
	}
	return "dikirim " + showAt(inv.CreatedAt, loc, "2 Jan") + " · berlaku hingga " + showAt(inv.ExpiresAt, loc, "2 Jan 15.04")
}
