package server

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// waWhen is how bot messages show an instant, in the space's zone (WIB
// when it has none): "16 Des 2026 · 08.52 WIB", as meeting notices do.
func waWhen(t time.Time, zone string) string {
	return timeutil.Format(t, zoneOrWIB(zone), "2 Jan 2006 · 15.04 MST")
}

// waDue is a task's Deadline in a bot message: its date ("16 Des 2026")
// or its instant (waWhen), "-" when it has neither.
func waDue(date *string, at *time.Time, zone string) string {
	if date != nil {
		if d, err := timeutil.ParseDate(*date); err == nil {
			return fmt.Sprintf("%d %s %d", d.Day, timeutil.ShortMonths[d.Month-1], d.Year)
		}
		return *date
	}
	if at != nil {
		return waWhen(*at, zone)
	}
	return "-"
}

// waCommandValues are what a custom command's response may name: the
// app shows them as [Nama pengirim], [Tanggal] and so on, and saves the
// placeholders below.
type waCommandValues struct {
	Sender, Group, Bot, Args string
	At                       time.Time
	Zone                     string
}

// renderWACommandText fills a custom command's response. A response
// without placeholders, as every one saved before they existed, is sent
// as it is.
func renderWACommandText(response string, v waCommandValues) string {
	if !strings.Contains(response, "{") {
		return response
	}
	loc := zoneOrWIB(v.Zone)
	out := strings.NewReplacer(
		"{sender}", v.Sender,
		"{date}", timeutil.Format(v.At, loc, "2 Jan 2006"),
		"{time}", timeutil.Format(v.At, loc, "15.04"),
		"{group}", v.Group,
		"{name}", v.Bot,
		"{args}", v.Args,
	).Replace(response)
	// A response naming {args} many times could grow far past a chat
	// message: what the filling adds is cut at waCommandTextMax runes. A
	// response saved longer than that, which fills nothing in, is sent
	// whole as before.
	limit := max(waCommandTextMax, utf8.RuneCountInString(response))
	if out != response && utf8.RuneCountInString(out) > limit {
		out = string([]rune(out)[:limit])
	}
	return out
}

// waCommandTextMax is the longest filled response sent, in runes.
const waCommandTextMax = 4096
