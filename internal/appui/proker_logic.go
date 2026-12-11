package appui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Proker as the centre (1.1, canvas a1b40b292462 option B): the logic of
// the Proker tab apart from its drawing, so it is tested headless.

// prokerMeetingState is where a meeting or eval of a proker stands with
// its notulen.
type prokerMeetingState int

const (
	prokerMeetingPlanned   prokerMeetingState = iota // not over yet
	prokerMeetingFilled                              // its note was written
	prokerMeetingWaiting                             // over, its note still the template
	prokerMeetingCancelled                           // cancelled
)

// prokerMeetingStatus is a meeting's notulen status and, while it waits,
// the step of the reminder chain reached today: 0 on the day it ended,
// 1 (H+1 notulen), 2 (H+2 ketua), 3 (H+3 kadiv) and more after. The
// server sends the chain (scheduleNotulen); this only shows it. A note
// counts as written once it has more than its first version, as the
// server reads it.
func prokerMeetingStatus(m api.Meeting, note *api.Note, now time.Time) (prokerMeetingState, int) {
	if m.Cancelled {
		return prokerMeetingCancelled, 0
	}
	end := m.StartsAt
	if m.EndsAt != nil {
		end = *m.EndsAt
	}
	if now.Before(end) {
		return prokerMeetingPlanned, 0
	}
	if note != nil && note.Version > 1 {
		return prokerMeetingFilled, 0
	}
	loc := meetingLoc(m)
	return prokerMeetingWaiting, max(dateDiff(timeutil.DateOf(end.In(loc)), timeutil.DateOf(now.In(loc))), 0)
}

// prokerChainStep is one step of the notulen reminder chain.
type prokerChainStep struct {
	title, who string
	at         time.Time
	done, now  bool
}

// prokerChain is the reminder chain of a meeting that waits for its
// notulen: the meeting's end, then H+1 to the notulen (or organiser), H+2
// to the chair (or organiser), H+3 to the kadiv, each at 09.00 in the
// meeting's zone (handoff 113).
func prokerChain(m api.Meeting, pk *api.Proker, kadiv string, now time.Time) []prokerChainStep {
	loc := meetingLoc(m)
	end := m.StartsAt
	if m.EndsAt != nil {
		end = *m.EndsAt
	}
	_, step := prokerMeetingStatus(m, nil, now)
	notetaker := "penyelenggara rapat"
	if m.Notetaker != nil {
		notetaker = m.Notetaker.DisplayName
	}
	chair := "penyelenggara rapat"
	if pk != nil && pk.Chair != nil {
		chair = pk.Chair.DisplayName
	}
	day := end.In(loc)
	at := func(n int) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day()+n, 9, 0, 0, 0, loc)
	}
	steps := []prokerChainStep{
		{title: "Rapat selesai", who: "catatan masih template", at: end, done: true},
		{title: "H+1 · Notulen", who: notetaker, at: at(1)},
		{title: "H+2 · Ketua proker", who: chair, at: at(2)},
		{title: "H+3 · Kadiv penyelenggara", who: firstNonEmpty(kadiv, "kadiv divisi"), at: at(3)},
	}
	for i := 1; i < len(steps); i++ {
		steps[i].done = !now.Before(steps[i].at)
		if steps[i].done && (i == len(steps)-1 || now.Before(steps[i+1].at)) && step >= i {
			steps[i].now = true
		}
	}
	return steps
}

// prokerStatusLabel is the badge of a meeting row.
func prokerStatusLabel(s prokerMeetingState, step int) string {
	switch s {
	case prokerMeetingFilled:
		return "Terisi"
	case prokerMeetingWaiting:
		if step >= 1 {
			return "Belum dinotulen · H+" + strconv.Itoa(min(step, 3))
		}
		return "Belum dinotulen"
	case prokerMeetingCancelled:
		return "Dibatalkan"
	}
	return "Terjadwal"
}

// prokerMeetingKind is "Eval" when the title says so (the server picks
// the Evaluasi template the same way), else "Rapat inti".
func prokerMeetingKind(m api.Meeting) string {
	if strings.Contains(strings.ToLower(m.Title), "eval") {
		return "Eval"
	}
	return "Rapat"
}

// prokerSplit puts the prokers of the given divisions first (the Space's
// own), the others after, each by name.
func prokerSplit(list []api.Proker, divisions []api.Division) (own, others []api.Proker) {
	for _, pk := range list {
		if slices.ContainsFunc(divisions, func(d api.Division) bool { return d.ID == pk.OwnerDivisionID }) {
			own = append(own, pk)
		} else {
			others = append(others, pk)
		}
	}
	byName := func(a, b api.Proker) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) }
	slices.SortStableFunc(own, byName)
	slices.SortStableFunc(others, byName)
	return own, others
}

// spaceKadivDivision is the division of sp the account is kadiv of, the
// one a new proker is organised by; Nil when none.
func spaceKadivDivision(sp *api.Space) id.ID {
	if sp == nil || sp.ReadOnly || sp.Kind != api.SpaceDivision {
		return id.Nil
	}
	for _, r := range sp.Roles {
		if r.ReadOnly || r.PeriodStatus == api.PeriodClosed {
			continue
		}
		if slices.Contains(r.Roles, api.RoleKadiv) && spaceHasDivision(sp, r.DivisionID) {
			return r.DivisionID
		}
	}
	return id.Nil
}

// prokerMeetings are the meetings of pk, oldest first.
func prokerMeetings(items []api.Meeting, pk id.ID) []api.Meeting {
	out := []api.Meeting{}
	for _, m := range items {
		if m.Proker != nil && m.Proker.ID == pk {
			out = append(out, m)
		}
	}
	slices.SortStableFunc(out, func(a, b api.Meeting) int { return a.StartsAt.Compare(b.StartsAt) })
	return out
}

// noteByID finds a note in a list.
func noteByID(list []api.Note, nid *id.ID) *api.Note {
	if nid == nil {
		return nil
	}
	for i := range list {
		if list[i].ID == *nid {
			return &list[i]
		}
	}
	return nil
}

// prokerWaiting counts the meetings of a proker whose notulen waits.
func prokerWaiting(meetings []api.Meeting, notes []api.Note, now time.Time) int {
	n := 0
	for _, m := range meetings {
		if s, _ := prokerMeetingStatus(m, noteByID(notes, m.NoteID), now); s == prokerMeetingWaiting {
			n++
		}
	}
	return n
}

// dateDiff is how many days lie from a to b.
func dateDiff(a, b timeutil.Date) int {
	ta := time.Date(a.Year, a.Month, a.Day, 0, 0, 0, 0, time.UTC)
	tb := time.Date(b.Year, b.Month, b.Day, 0, 0, 0, 0, time.UTC)
	return int(tb.Sub(ta).Hours() / 24)
}

func spaceHasDivision(sp *api.Space, d id.ID) bool {
	return slices.ContainsFunc(sp.Divisions, func(x api.Division) bool { return x.ID == d })
}
