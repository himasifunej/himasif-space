package appui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// The phone card of Aktivitas WhatsApp showed the device's zone with an
// English month and a padded day ("09 Dec 01.52"); like the rest of the
// app it shows WIB with Indonesian names ("9 Des 08.52").
func TestWhatsAppActivityPhoneShowsWIB(t *testing.T) {
	h := redesignHarness(t)
	h.tt.SetSize(390, 844)
	// 01.52 UTC is 08.52 WIB, whatever the machine's zone is.
	at := time.Date(2026, time.December, 9, 1, 52, 0, 0, time.UTC)
	h.app.whatsapp.outbox = []api.WAOutboxItem{{ID: id.New(), GroupName: "Mediatek 2025/2026", Status: "read", Attempts: 1, CreatedAt: at}}
	h.app.chrome.settingsDetail = true
	h.openSettings("Aktivitas")
	h.want("Rab, 9 Des · 08.52")
	h.dontWant("Dec")
}

// No page formats a time with the device's zone or Go's English layout:
// times go through showAt/timeutil.Format in the space's zone (wib.go).
func TestNoDeviceZoneOrEnglishDateLayouts(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	local := regexp.MustCompile(`\.Local\(\)|\btime\.Local\b`)
	english := regexp.MustCompile(`\.Format\("[^"]*(Jan|Mon)`)
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for n, line := range strings.Split(string(b), "\n") {
			code, _, _ := strings.Cut(line, "//")
			if local.MatchString(code) || english.MatchString(code) {
				t.Errorf("%s:%d formats with the device zone or an English layout: %s", name, n+1, strings.TrimSpace(line))
			}
		}
	}
}
