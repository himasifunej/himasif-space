package server

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
)

// The instant of the owner's report (9 Dec 2026): an invite that ends at
// 01.52 UTC ends at 08.52 WIB, and every text a person reads says so with
// Indonesian month names, whatever the machine's zone.
var wibProbe = time.Date(2026, 12, 16, 1, 52, 0, 0, time.UTC)

func withUTCLocal(t *testing.T) {
	t.Helper()
	old := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = old })
}

func TestInvitationMailShowsWIB(t *testing.T) {
	withUTCLocal(t)
	m := invitationMail(&Server{}, "a@himasif.test", "Mediatek", "2026/2027", "", "tok", wibProbe)
	if !strings.Contains(m.Text, "Berlaku sampai: 16 Des 2026 · 08.52 WIB\n") {
		t.Fatalf("invitation expiry not in WIB:\n%s", m.Text)
	}
	for _, body := range []string{m.Text, m.HTML} {
		if !strings.Contains(body, "16 Des 2026 · 08.52 WIB") {
			t.Fatalf("invitation expiry not in WIB:\n%s", body)
		}
		if strings.Contains(body, "Dec") || strings.Contains(body, "01.52") {
			t.Fatalf("invitation shows UTC or English:\n%s", body)
		}
	}
}

func TestWATimesShowWIB(t *testing.T) {
	withUTCLocal(t)
	if got := waWhen(wibProbe, ""); got != "16 Des 2026 · 08.52 WIB" {
		t.Errorf("waWhen = %q", got)
	}
	if got := waWhen(wibProbe, "Asia/Jakarta"); got != "16 Des 2026 · 08.52 WIB" {
		t.Errorf("waWhen = %q", got)
	}
	if got := waWhen(wibProbe, "Asia/Makassar"); got != "16 Des 2026 · 09.52 WITA" {
		t.Errorf("waWhen in another space zone = %q", got)
	}
	date := "2026-12-16"
	if got := waDue(&date, nil, ""); got != "16 Des 2026" {
		t.Errorf("waDue(date) = %q", got)
	}
	if got := waDue(nil, &wibProbe, "Asia/Jakarta"); got != "16 Des 2026 · 08.52 WIB" {
		t.Errorf("waDue(at) = %q", got)
	}
	// A meeting notice (device and WhatsApp) of a meeting with no zone.
	if got := meetingWhen(wibProbe.In(zoneOrWIB(""))); got != "16 Des 2026 · 08.52 WIB" {
		t.Errorf("meetingWhen = %q", got)
	}
	v := waCommandValues{At: wibProbe}
	if got := renderWACommandText("{date} {time}", v); got != "16 Des 2026 08.52" {
		t.Errorf("custom command = %q", got)
	}
}

// !cek, !tugas and !jadwal answer with the Deadline and the meeting time
// in WIB, not "2026-12-16T01:52:00Z".
func TestWACommandsShowWIB(t *testing.T) {
	withUTCLocal(t)
	o := newTaskOrg(t)
	o.srv.now = func() time.Time { return time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { o.srv.now = time.Now })
	ctx := context.Background()
	sid := o.spaces["division-mediatek"]
	req := o.taskRequest()
	req.Title, req.DeadlineDate, req.PostingDate, req.DeadlineAt = "Poster WIB", nil, nil, &wibProbe
	var task api.Task
	if c := o.call("POST", "/api/spaces/"+sid.String()+"/tasks", o.kadiv, req, &task); c != 201 {
		t.Fatalf("create task = %d", c)
	}
	var m api.Meeting
	if c := o.call("POST", "/api/spaces/"+sid.String()+"/meetings", o.kadiv, api.MeetingRequest{Title: "Rapat WIB", Location: "Sekre", StartsAt: wibProbe, TimeZone: "Asia/Jakarta"}, &m); c != 201 {
		t.Fatalf("meeting = %d", c)
	}
	db := o.st.DB()
	u, err := o.st.UserForUpdate(ctx, db, o.memberID)
	if err != nil {
		t.Fatal(err)
	}
	p := &principal{User: u}
	rq := (&http.Request{}).WithContext(ctx)
	group := api.WAGroup{SpaceID: sid}
	for _, c := range []struct {
		cmd  string
		args []string
	}{{"cek", []string{task.ID.String()}}, {"tugas", nil}, {"jadwal", nil}} {
		reply, err := o.srv.runWACommand(rq, db, p, o.period, api.WAConnection{}, group, waInbound{}, c.cmd, c.args)
		if err != nil {
			t.Fatalf("!%s: %v", c.cmd, err)
		}
		if !strings.Contains(reply.Text, "16 Des 2026 · 08.52 WIB") || strings.Contains(reply.Text, "01:52") || strings.Contains(reply.Text, "2026-12-16") {
			t.Errorf("!%s not in WIB:\n%s", c.cmd, reply.Text)
		}
	}
}
