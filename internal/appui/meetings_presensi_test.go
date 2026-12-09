package appui

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
)

// attendanceAPI is a meeting service for Kehadiran: the shared timer and
// attendance as the server does them (meetingBegan).
type attendanceAPI struct {
	*fakeAPI
	MeetingsAPI
	mu       sync.Mutex
	meeting  api.Meeting
	requests []api.AttendanceRequest
	fail     error
}

func (f *attendanceAPI) SpaceMeetings(context.Context, id.ID) ([]api.Meeting, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return []api.Meeting{f.meeting}, nil
}
func (f *attendanceAPI) MeetingCandidates(context.Context, id.ID) ([]api.PersonRef, error) {
	return nil, nil
}
func (f *attendanceAPI) SpaceNotes(context.Context, id.ID) ([]api.Note, error) { return nil, nil }

func (f *attendanceAPI) MeetingTimer(_ context.Context, _ id.ID, req api.MeetingTimerRequest) (api.Meeting, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	next, err := api.ApplyTimer(f.meeting.Timer, req.Action, time.Now())
	if err != nil {
		return api.Meeting{}, err
	}
	next.ServerNow = time.Now()
	f.meeting.Timer, f.meeting.TimerVersion = next, f.meeting.TimerVersion+1
	return f.meeting, nil
}

func (f *attendanceAPI) RecordAttendance(_ context.Context, _ id.ID, uid id.ID, req api.AttendanceRequest) (api.Meeting, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, req)
	if f.fail != nil {
		return api.Meeting{}, f.fail
	}
	now := time.Now()
	at := req.ArrivedAt
	if req.Status == "present" && at == nil {
		var start time.Time
		switch {
		case f.meeting.Timer != nil:
			start = f.meeting.Timer.StartedAt
		case !now.Before(f.meeting.StartsAt):
			start = f.meeting.StartsAt
		default:
			return api.Meeting{}, &client.Error{Status: 409, Code: api.CodeConflict, Message: "Hadir bisa dicatat setelah rapat dimulai."}
		}
		at = &start
	}
	for i := range f.meeting.Participants {
		if f.meeting.Participants[i].UserID == uid {
			f.meeting.Participants[i].AttendanceStatus, f.meeting.Participants[i].ArrivedAt = req.Status, at
		}
	}
	return f.meeting, nil
}

func attendanceHarness(t *testing.T, w, ht int) (*harness, *attendanceAPI) {
	t.Helper()
	h := newChromeHarness(t, nil)
	h.tt.SetSize(w, ht)
	sp := testAuthorizedSpace(h.app, h.api.divisions[0])
	m := meetingAt("Rapat pleno PSDM", time.Now().Add(time.Hour), nil)
	m.OrganizerID, m.CanManage, m.CanRunTimer = h.app.user.ID, true, true
	m.Participants = []api.MeetingParticipant{
		{UserID: id.New(), DisplayName: "Anggota A", AttendanceStatus: "unrecorded"},
		{UserID: id.New(), DisplayName: "Anggota B", AttendanceStatus: "unrecorded"},
		{UserID: id.New(), DisplayName: "Anggota C", AttendanceStatus: "unrecorded"},
	}
	f := &attendanceAPI{fakeAPI: h.api, meeting: m}
	h.app.api = f
	h.app.meetings = meetingsState{space: sp.ID, loaded: true, items: []api.Meeting{m}}
	h.app.router.Push(PathSpaces)
	h.app.chrome.tab = "Rapat"
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	return h, f
}

// Audit F05/F06, design 11: before the start, Hadir says why under its
// row without moving any row; after Mulai rapat Kehadiran opens and Hadir
// is taken at once (the server takes when the meeting began).
func TestAttendanceAfterMulaiRapat(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		h, f := attendanceHarness(t, size[0], size[1])
		phone := size[0] < mobileMaxWidth
		if phone {
			h.click("Rapat pleno PSDM")
			h.tt.Frame()
		}
		h.click("Kehadiran · 0/3")
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
		h.want("Presensi belum dibuka")
		if phone {
			h.tt.Scroll(195, 500, 0, 420)
			h.tt.Advance(time.Second)
			h.tt.Frame()
		}
		rows := func() []float32 {
			out := []float32{}
			for _, n := range []string{"Anggota A", "Anggota B", "Anggota C"} {
				r, ok := h.tt.Find("Kehadiran " + n)
				if !ok {
					t.Fatalf("no attendance control for %s in %q", n, h.tt.Texts())
				}
				out = append(out, r.Y)
				if phone && n == "Anggota A" && r.H < 44 {
					t.Fatalf("phone: Hadir/Izin/Tidak hadir %+v, want 44 px tall", r)
				}
			}
			return out
		}
		before := rows()
		clickSegment(t, h, "Anggota A", 0)
		h.tt.Frame()
		h.want("Tekan Mulai rapat dulu, atau tunggu pukul " + meetingClock(f.meeting.StartsAt.In(meetingLoc(f.meeting))) + ".")
		if after := rows(); after[0] != before[0] || after[1] != before[1] || after[2] != before[2] {
			t.Fatalf("an inline hint moved the rows: %v → %v", before, after)
		}
		if len(f.requests) != 0 || h.app.meetings.err != "" {
			t.Fatal("Hadir before the start reached the server or the page header")
		}
		if phone {
			// The phone's Mulai rapat sits in the bar above the tabs.
			h.app.startMeeting(h.app.meetings.items[0])
		} else {
			h.click("Mulai rapat")
		}
		h.settle()
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
		if h.app.meetings.tab != 1 {
			t.Fatal("Mulai rapat did not open Kehadiran")
		}
		h.want("Presensi dibuka")
		if phone {
			h.tt.Scroll(195, 500, 0, 300)
			h.tt.Advance(time.Second)
			h.tt.Frame()
		}
		clickSegment(t, h, "Anggota A", 0)
		h.settle()
		h.tt.Frame()
		if len(f.requests) != 1 || f.requests[0].Status != "present" || f.requests[0].ArrivedAt != nil {
			t.Fatalf("requests %+v, want one Hadir without a time", f.requests)
		}
		if p := h.app.meetings.items[0].Participants[0]; p.AttendanceStatus != "present" || p.ArrivedAt == nil {
			t.Fatalf("participant %+v", p)
		}
		if after := rows(); after[1] != before[1]+(after[0]-before[0]) || after[2] != before[2]+(after[0]-before[0]) {
			t.Fatalf("Tersimpan moved the rows: %v → %v", before, after)
		}
		// A failure says so under its row; the rows stay put.
		mid := rows()
		f.fail = &client.Error{Status: 503, Code: "unavailable", Message: "Koneksi terputus."}
		h.tt.Advance(time.Second)
		h.tt.Frame()
		clickSegment(t, h, "Anggota B", 0)
		h.settle()
		h.tt.Frame()
		h.want("Belum tersimpan: Koneksi terputus.")
		if after := rows(); after[0] != mid[0] || after[1] != mid[1] || after[2] != mid[2] {
			t.Fatalf("an error moved the rows: %v → %v", mid, after)
		}
		captureNativeUI(t, h, map[bool]string{false: "presensi-1440", true: "presensi-390"}[phone])
	}
}

// clickSegment clicks option i (Hadir, Izin, Tidak hadir) of who's row.
func clickSegment(t *testing.T, h *harness, who string, i int) {
	t.Helper()
	r, ok := h.tt.Find("Kehadiran " + who)
	if !ok {
		t.Fatalf("no row of %s", who)
	}
	h.tt.Advance(300 * time.Millisecond)
	h.tt.ClickAt(r.X+r.W*(float32(i)+.5)/3, r.Y+r.H/2)
	h.tt.Advance(300 * time.Millisecond)
}
