package server

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// TestSiteDemo serves the built web app (SPACE_SITE_DEMO_WEB) with dummy
// data on SPACE_SITE_DEMO_ADDR (e.g. 127.0.0.1:8799), for the pictures of
// the landing page and the browser check of "/" signed in and out
// (Playwright at 1440 and 390), on the day SPACE_SITE_DEMO_NOW. It stops after SPACE_SITE_DEMO_FOR
// (default 5m) and is skipped unless the address is set. Every name in
// it is made up.
func TestSiteDemo(t *testing.T) {
	addr, web := os.Getenv("SPACE_SITE_DEMO_ADDR"), os.Getenv("SPACE_SITE_DEMO_WEB")
	if addr == "" || web == "" {
		t.Skip("SPACE_SITE_DEMO_ADDR and SPACE_SITE_DEMO_WEB not set")
	}
	o := newOrgWeb(t, web)
	origin := "http://" + addr
	o.srv.cfg.PublicURL = origin
	o.srv.cfg.SiteIndex = true

	member := func(slug, email, name string) (string, id.ID) {
		tok, acc := o.join(o.admin, o.period.ID, slug, email, name)
		for _, k := range []string{api.OnboardWelcome, api.OnboardProfile, api.OnboardTasks, api.OnboardTour, api.OnboardChecklistHidden, api.OnboardWebAppBannerOff, api.OnboardJargonLater} {
			o.call("POST", "/api/me/onboarding", tok, api.OnboardingMark{Key: k}, nil)
		}
		return tok, acc.User.ID
	}
	kTok, kID := member("mediatek", "nadia@himasif.test", "Nadia Putri")
	if c := o.call("PUT", o.scope(o.period.ID, "mediatek")+"/kadiv", o.admin, api.SetKadivRequest{UserID: kID}, nil); c != 200 {
		t.Fatalf("kadiv = %d", c)
	}
	rTok, rID := member("mediatek", "raka@himasif.test", "Raka Pratama")
	sTok, sID := member("mediatek", "salsa@himasif.test", "Salsa Amelia")
	_, dID := member("mediatek", "dimas@himasif.test", "Dimas Arya")
	sid := o.spaceID(kTok, "division-mediatek")
	div := o.div["mediatek"].ID

	jkt := timeutil.Zone(timeutil.DefaultZoneName)
	// The day the pictures show: SPACE_SITE_DEMO_NOW (RFC 3339), which the
	// browser is told too, or now.
	now := time.Now().In(jkt)
	if v, err := time.Parse(time.RFC3339, os.Getenv("SPACE_SITE_DEMO_NOW")); err == nil {
		now = v.In(jkt)
	}
	day := func(n int) *timeutil.Date { d := timeutil.DateOf(now.AddDate(0, 0, n)); return &d }
	at := func(n, h, m int) *time.Time {
		v := time.Date(now.Year(), now.Month(), now.Day()+n, h, m, 0, 0, jkt).UTC()
		return &v
	}
	tasks := map[string]api.Task{}
	task := func(title, out string, who id.ID, due *timeutil.Date, dueAt *time.Time, progress string) {
		var tk api.Task
		if c := o.call("POST", "/api/spaces/"+sid.String()+"/tasks", kTok, api.TaskWriteRequest{OwnerDivisionID: div, SpaceIDs: []id.ID{sid},
			Title: title, ExpectedOutput: out, AssigneeID: who, DeadlineDate: due, DeadlineAt: dueAt}, &tk); c != 201 {
			t.Fatalf("task %s = %d", title, c)
		}
		switch progress {
		case "":
		case api.TaskDone:
			// Done is a result handed in and matched by the kadiv.
			var ev api.TaskEvidence
			o.call("POST", "/api/tasks/"+tk.ID.String()+"/evidence", sTok, api.TaskEvidenceRequest{URL: "https://drive.example/" + tk.ID.String(), ExpectedVersion: tk.Version}, &ev)
			o.call("GET", "/api/tasks/"+tk.ID.String(), kTok, nil, &tk)
			if c := o.call("POST", "/api/tasks/"+tk.ID.String()+"/evidence/"+ev.ID.String()+"/review", kTok, api.TaskEvidenceReviewRequest{Matched: true, ExpectedVersion: tk.Version}, &tk); c != 200 {
				t.Logf("review %s = %d", title, c)
			}
		default:
			if c := o.call("POST", "/api/tasks/"+tk.ID.String()+"/move", kTok, api.TaskMoveRequest{Progress: progress, ExpectedVersion: tk.Version}, &tk); c != 200 {
				t.Logf("move %s to %s = %d", title, progress, c)
			}
		}
		tasks[title] = tk
	}
	task("Desain feed Hari Ibu", "3 slide 1080×1350, PNG", rID, nil, at(0, 16, 0), api.TaskDoing)
	task("Edit reels dokumentasi Makrab", "1 video 30 detik, 9:16", rID, day(2), nil, "")
	task("Thumbnail YouTube Talkshow", "1 gambar 1280×720", rID, day(4), nil, "")
	task("Poster Open Recruitment", "1 poster A3 dan versi feed", sID, day(1), nil, api.TaskDoing)
	task("Caption mingguan Instagram", "7 caption di dokumen bersama", dID, day(3), nil, "")
	task("Template story pengumuman", "Template Canva 1080×1920", sID, day(-1), nil, api.TaskDone)
	task("Banner website himasif.id", "1 banner 1920×600", dID, day(6), nil, "")
	if tk, ok := tasks["Thumbnail YouTube Talkshow"]; ok {
		o.call("POST", "/api/tasks/"+tk.ID.String()+"/evidence", rTok, api.TaskEvidenceRequest{URL: "https://drive.example/thumbnail-talkshow", Note: "Versi final, dua pilihan warna.", ExpectedVersion: tk.Version}, nil)
	}

	var meet api.Meeting
	o.call("POST", "/api/spaces/"+sid.String()+"/meetings", kTok, api.MeetingRequest{Title: "Rapat evaluasi bulanan Mediatek", Location: "Sekretariat HIMASIF",
		StartsAt: *at(0, 19, 0), EndsAt: at(0, 20, 30), TimeZone: timeutil.DefaultZoneName, Participants: []id.ID{kID, rID, sID, dID}, ReminderMinutes: []int{60}}, &meet)
	o.call("POST", "/api/spaces/"+sid.String()+"/meetings", kTok, api.MeetingRequest{Title: "Briefing dokumentasi Dies Natalis", Location: "Gedung Fasilkom",
		StartsAt: *at(2, 16, 0), EndsAt: at(2, 17, 0), TimeZone: timeutil.DefaultZoneName, Participants: []id.ID{kID, rID, dID}, ReminderMinutes: []int{60}}, nil)

	p := func(s string) api.NoteBlock {
		return api.NoteBlock{Type: api.BlockParagraph, Spans: []api.Span{{Text: s}}}
	}
	note := []api.NoteBlock{
		p("Sekretariat HIMASIF · hadir 4 dari 4 · notulis Salsa Amelia"),
		{Type: api.BlockHeading, Level: 2, Text: "1. Evaluasi konten November", Minutes: 15},
		p("Jangkauan feed naik setelah jadwal posting tetap Senin dan Kamis. Reels dokumentasi paling banyak disimpan."),
		{Type: api.BlockHeading, Level: 2, Text: "2. Persiapan Dies Natalis", Minutes: 20},
		p("Dokumentasi dibagi dua: foto di aula, video di lapangan. Poster harus naik paling lambat seminggu sebelum acara."),
		{Type: api.BlockHeading, Level: 2, Text: "Tindak lanjut"},
		{Type: api.BlockChecklist, Items: []api.NoteListItem{
			{Spans: []api.Span{{Text: "Desain feed Hari Ibu"}}, AssigneeID: &rID, TaskID: idPtr(tasks["Desain feed Hari Ibu"].ID)},
			{Spans: []api.Span{{Text: "Poster Open Recruitment, revisi warna"}}, AssigneeID: &sID, DueOn: day(1)},
			{Spans: []api.Span{{Text: "Pinjam kamera kedua dari Litbang"}}, AssigneeID: &dID, DueOn: day(2)},
		}},
	}
	var n api.Note
	if c := o.call("POST", "/api/spaces/"+sid.String()+"/notes", kTok, api.NoteCreateRequest{Title: "Rapat evaluasi bulanan Mediatek", Content: note, Kind: "rapat"}, &n); c != 201 {
		o.call("POST", "/api/spaces/"+sid.String()+"/notes", kTok, api.NoteCreateRequest{Title: "Rapat evaluasi bulanan Mediatek", Content: note}, &n)
	}

	list := "Tugas besar"
	for _, r := range []api.ReminderRequest{
		{Title: "Kumpulkan laporan praktikum Basis Data", DueKind: "instant", DueAt: at(0, 21, 0), TimeZone: timeutil.DefaultZoneName, List: &list},
		{Title: "Bawa kamera ke Gedung Fasilkom", DueKind: "date", DueOn: day(2), TimeZone: timeutil.DefaultZoneName},
		{Title: "Balas pesan Humas soal jadwal posting", DueKind: "none", TimeZone: timeutil.DefaultZoneName},
	} {
		if c := o.call("POST", "/api/reminders", rTok, r, nil); c != 201 {
			t.Logf("reminder %s = %d", r.Title, c)
		}
	}

	// An AI asking Raka for Izinkan: Muse, registered as a client.
	var client map[string]any
	o.call("POST", "/oauth/register", "", map[string]any{"client_name": "Muse", "redirect_uris": []string{"https://muse.example/callback"},
		"token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}}, &client)
	_, challenge := pkcePair("demo")
	q := url.Values{"client_id": {fmt.Sprint(client["client_id"])}, "redirect_uri": {"https://muse.example/callback"}, "response_type": {"code"},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"}, "state": {"demo"}, "resource": {origin + "/mcp"}}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	hs := &http.Server{Handler: o.srv.Handler()}
	go hs.Serve(ln)
	defer hs.Close()
	info := strings.Join([]string{
		"login raka@himasif.test / kata-sandi-anggota",
		"izinkan " + origin + "/oauth/authorize?" + q.Encode(),
		"note " + n.ID.String(),
		"space " + sid.String(),
	}, "\n")
	fmt.Println("DEMO " + origin + "\n" + info)
	if out := os.Getenv("SPACE_SITE_DEMO_OUT"); out != "" {
		os.WriteFile(out, []byte(info+"\n"), 0o600)
	}
	d := 5 * time.Minute
	if v, err := time.ParseDuration(os.Getenv("SPACE_SITE_DEMO_FOR")); err == nil {
		d = v
	}
	time.Sleep(d)
}

func idPtr(v id.ID) *id.ID { return &v }
