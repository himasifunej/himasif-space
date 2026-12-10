package server

import (
	"flag"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/config"
	"github.com/himasifunej/himasif-space/internal/mail"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden emails in testdata/mail")

// goldenMails are every email Space sends, with dummy data and a fixed
// clock, as the golden files and the screenshots show them.
func goldenMails() map[string]mail.Message {
	now := time.Date(2026, 12, 10, 1, 42, 0, 0, time.UTC)
	s := &Server{cfg: config.Config{PublicURL: "https://space.himasif.id"}, now: func() time.Time { return now }}
	to := "nadia.putri@contoh.test"
	loc := timeutil.Zone(timeutil.DefaultZoneName)
	from := time.Date(2026, 11, 30, 0, 0, 0, 0, loc)
	digest := monitorDigest{From: from, To: from.AddDate(0, 0, 7), Done: 18, Overdue: 3, AwaitingReview: 2, Meetings: 6, MeetingsNoNotes: 1,
		Link:      s.cfg.PublicURL + "/#/pemantauan",
		Divisions: []digestDivision{{"PSDM", 4, 0}, {"Kaderisasi", 2, 1}, {"Litbang", 3, 0}, {"Humas", 4, 1}, {"Mediatek", 5, 1}}}
	return map[string]mail.Message{
		"undangan":       invitationMail(s, to, "Mediatek", "2026/2027", "", "CONTOH", now.Add(invitationTTL)),
		"undangan-kadiv": invitationMail(s, to, "Humas", "2026/2027", "Kadiv", "CONTOH", now.Add(invitationTTL)),
		"verifikasi":     proofMail(s, to, "CONTOH", "BUKTI"),
		"atur-ulang":     recoveryMail(s, to, "CONTOH"),
		"admin":          adminEmailMail(s, to, "BUKTI"),
		"ringkasan":      digestMail(to, s.cfg.PublicURL, digest, loc),
	}
}

var hrefs = regexp.MustCompile(`href="([^"]+)"`)

func TestMailGolden(t *testing.T) {
	dir := filepath.Join("testdata", "mail")
	for name, m := range goldenMails() {
		for ext, got := range map[string]string{".html": m.HTML, ".txt": m.Text} {
			path := filepath.Join(dir, name+ext)
			if *updateGolden {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run go test ./internal/server -run TestMailGolden -update)", err)
			}
			if got != string(want) {
				t.Errorf("%s differs from %s; if the change is meant, rerun with -update and look at the diff", name+ext, path)
			}
		}
		// Gmail clips HTML over 102 KB.
		if len(m.HTML) > 100_000 {
			t.Errorf("%s: HTML %d bytes", name, len(m.HTML))
		}
		// Every link of the HTML is also in the plain part, except the
		// footer's home page, which the text writes without a path.
		for _, h := range hrefs.FindAllStringSubmatch(m.HTML, -1) {
			u := strings.ReplaceAll(h[1], "&amp;", "&")
			if !strings.HasPrefix(u, "https://space.himasif.id") {
				t.Errorf("%s: link off Space: %s", name, u)
			}
			if !strings.Contains(m.Text, u) {
				t.Errorf("%s: text lacks %s", name, u)
			}
		}
		for _, want := range []string{"<!--[if mso]><v:roundrect", "prefers-color-scheme:dark", "[data-ogsc]", "https://space.himasif.id/mail/ace-eyes.png"} {
			if !strings.Contains(m.HTML, want) {
				t.Errorf("%s: HTML lacks %q", name, want)
			}
		}
		if strings.Contains(m.HTML, "fonts.googleapis") || strings.Contains(m.HTML, "<script") {
			t.Errorf("%s: third-party font or script", name)
		}
	}
}

func TestMailAssetsServed(t *testing.T) {
	h := mailAssets()
	for path, code := range map[string]int{"/mail/ace-eyes.png": 200, "/mail/band-sarang.png": 200, "/mail/": 404, "/mail/tidak-ada.png": 404} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != code {
			t.Errorf("%s = %d, want %d", path, rec.Code, code)
		}
		if code == 200 && (rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("Cache-Control") == "") {
			t.Errorf("%s headers %v", path, rec.Header())
		}
	}
}
