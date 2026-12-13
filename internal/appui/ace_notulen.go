package appui

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Kabar Ace for notulen (1.1, from canvas option C): on a phone, Ace's
// sheet leads with the meetings whose notulen the server's chain reminds
// the account of (113, scheduleNotulen: a ping related to the meeting,
// titled "Notulen belum diisi: …"), with the way to write it.

const aceNotulenPrefix = "Notulen belum diisi: "

// aceNotulen is one meeting waiting for its notulen, from its latest
// reminder to this device.
type aceNotulen struct {
	meeting, space id.ID
	title, body    string
	at             time.Time
	unread         bool
	deliveries     []id.ID
}

// aceNotulenItems are the notulen reminders of the last three days, one
// per meeting (its latest), newest first.
func aceNotulenItems(deliveries []api.Delivery, now time.Time) []aceNotulen {
	byMeeting := map[id.ID]int{}
	out := []aceNotulen{}
	for _, d := range deliveries {
		if d.Channel != "device" || d.Status == "cancelled" || d.RelatedKind != "meeting" || d.RelatedID == nil || !strings.HasPrefix(d.Title, aceNotulenPrefix) {
			continue
		}
		if d.AvailableAt.After(now) || now.Sub(d.AvailableAt) > 72*time.Hour {
			continue
		}
		i, ok := byMeeting[*d.RelatedID]
		if !ok {
			i = len(out)
			byMeeting[*d.RelatedID] = i
			out = append(out, aceNotulen{meeting: *d.RelatedID})
		}
		it := &out[i]
		it.deliveries = append(it.deliveries, d.ID)
		if d.SeenAt == nil {
			it.unread = true
		}
		if d.AvailableAt.After(it.at) {
			it.at, it.title, it.body = d.AvailableAt, strings.TrimPrefix(d.Title, aceNotulenPrefix), d.Body
			if d.SpaceID != nil {
				it.space = *d.SpaceID
			}
		}
	}
	slices.SortStableFunc(out, func(a, b aceNotulen) int { return b.at.Compare(a.at) })
	return out
}

// aceNotulenCards draws the cards above the sheet's news.
func (a *App) aceNotulenCards(c *ui.Context, now time.Time) {
	items := aceNotulenItems(a.deliveries.items, now)
	if len(items) == 0 {
		return
	}
	t := c.Theme()
	ui.Column(c.Key("ace-notulen")).FillWidth().Shrink(0).Padding(0, 14, 10, 14).Gap(8).Children(func() {
		for _, it := range items {
			it := it
			card := ui.Column(c.Key("an-"+it.meeting.String())).FillWidth().MinWidth(0).Gap(8).Padding(12).Radius(14).Background(t.Background).Border(1, t.Border)
			if it.unread {
				card.BorderColor(spaceMix(t.Warning, t.Border, .4))
			}
			card.Children(func() {
				ui.Row(c).FillWidth().MinWidth(0).Gap(10).AlignItems(ui.Center).Children(func() {
					aceEyes(c, AceFaceLook, .55)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, "Notulen "+it.title+" belum diisi").FontSize(13).Bold().MaxLines(2)
						muted(c, it.body).FontSize(11).MaxLines(3)
					})
				})
				ui.Row(c).Wrap().Gap(6).Children(func() {
					if primarySpaceButton(c.Key("write"), "Isi notulen", "edit").Clicked() {
						a.markDeliveriesSeen(it.deliveries)
						a.chrome.notificationsOpen = false
						a.openNotulenMeeting(it.space, it.meeting)
					}
					if it.unread && spaceButton(c.Key("later"), "Nanti", "clock", false).Clicked() {
						a.markDeliveriesSeen(it.deliveries)
					}
				})
			})
		}
	})
}

// openNotulenMeeting opens the meeting in the Rapat tab of its Space,
// where its Notulen leads to the note.
func (a *App) openNotulenMeeting(space, meeting id.ID) {
	if space != id.Nil && slices.ContainsFunc(a.access.spaces, func(s api.Space) bool { return s.ID == space }) {
		a.selectSpace(space)
	}
	a.navigate(PathSpaces)
	a.chrome.tab = "Rapat"
	a.ensureMeetings()
	a.meetings.selected = meeting
	a.meetings.mobileDetail = true
}
