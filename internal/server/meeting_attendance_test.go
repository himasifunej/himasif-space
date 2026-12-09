package server

import (
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Audit 1.0.2 F05: Hadir after "Mulai rapat" was refused because only the
// scheduled time counted. Hadir without a time is taken once the meeting
// began by the button (the shared timer) or by the clock; before either it
// is refused with what to do. Izin is taken any time.
func TestMeetingAttendanceAfterMulaiRapat(t *testing.T) {
	o := newTaskOrg(t)
	sid := o.spaces["division-mediatek"]
	starts := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	req := api.MeetingRequest{Title: "Rapat pleno", Location: "Sekre", StartsAt: starts, TimeZone: "Asia/Jakarta", Participants: []id.ID{o.memberID}}
	var m api.Meeting
	if c := o.call("POST", "/api/spaces/"+sid.String()+"/meetings", o.kadiv, req, &m); c != 201 {
		t.Fatalf("meeting = %d", c)
	}
	path := "/api/meetings/" + m.ID.String()
	mark := func(status string, at *time.Time, want int) api.Meeting {
		t.Helper()
		var out api.Meeting
		if c := o.call("PUT", path+"/attendance/"+o.memberID.String(), o.kadiv, api.AttendanceRequest{Status: status, ArrivedAt: at, ExpectedVersion: m.Version}, &out); c != want {
			t.Fatalf("%s = %d, want %d", status, c, want)
		}
		return out
	}
	// Before the start and before Mulai rapat: refused, Izin is fine.
	var refused api.ErrorResponse
	if c := o.call("PUT", path+"/attendance/"+o.memberID.String(), o.kadiv, api.AttendanceRequest{Status: "present", ExpectedVersion: m.Version}, &refused); c != 409 || !strings.Contains(refused.Error.Message, "tekan Mulai rapat") {
		t.Fatalf("early present = %d %+v", c, refused)
	}
	mark("excused", nil, 200)
	future := time.Now().Add(time.Minute)
	mark("present", &future, 400)

	// Mulai rapat: the shared timer starts now, ahead of the schedule.
	var started api.Meeting
	if c := o.call("POST", path+"/timer", o.kadiv, api.MeetingTimerRequest{Action: api.TimerStart}, &started); c != 200 || started.Timer == nil {
		t.Fatalf("start = %d", c)
	}
	out := mark("present", nil, 200)
	p := out.Participants[0]
	if p.AttendanceStatus != "present" || p.ArrivedAt == nil || p.ArrivedAt.Sub(started.Timer.StartedAt).Abs() > time.Millisecond {
		t.Fatalf("participant %+v, want arrival at the timer's start %v", p, started.Timer.StartedAt)
	}
	if out.Version != m.Version {
		t.Fatalf("attendance changed the meeting's version %d → %d", m.Version, out.Version)
	}
	// An explicit arrival in the past still counts as given.
	past := time.Now().Add(-2 * time.Minute).Truncate(time.Second)
	if out = mark("present", &past, 200); !out.Participants[0].ArrivedAt.Equal(past) {
		t.Fatalf("explicit arrival %v", out.Participants[0].ArrivedAt)
	}
}

func TestMeetingBegan(t *testing.T) {
	now := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	m := api.Meeting{StartsAt: now.Add(10 * time.Minute)}
	if _, ok := meetingBegan(m, now); ok {
		t.Fatal("began before the start without the timer")
	}
	m.Timer = &api.MeetingTimer{StartedAt: now.Add(-5 * time.Minute)}
	if at, ok := meetingBegan(m, now); !ok || !at.Equal(now.Add(-5*time.Minute)) {
		t.Fatalf("by the button %v %v", at, ok)
	}
	m.StartsAt = now.Add(-20 * time.Minute)
	if at, ok := meetingBegan(m, now); !ok || !at.Equal(m.StartsAt) {
		t.Fatalf("scheduled earlier than the button %v %v", at, ok)
	}
	m.Timer = nil
	if at, ok := meetingBegan(m, now); !ok || !at.Equal(m.StartsAt) {
		t.Fatalf("by the clock %v %v", at, ok)
	}
}
