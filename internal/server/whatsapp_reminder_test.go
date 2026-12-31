package server

import (
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

func TestWAReminderMessage(t *testing.T) {
	loc := timeutil.Zone("Asia/Jakarta")
	due := time.Date(2026, time.November, 10, 15, 0, 0, 0, loc)

	title, body := waDeliveryText("id", "reminder", "Poster open recruitment", "old", []string{
		"Poster open recruitment", "10 Nov 2026 · 15.00 WIB", "H-2", "Sari", "Mediatek", "https://space.test/t/abc",
	})
	if title != "Poster open recruitment" || !strings.Contains(body, "H-2") || !strings.Contains(body, "Tenggat: 10 Nov 2026 · 15.00 WIB") || !strings.Contains(body, "PJ utama: Sari") || !strings.Contains(body, "Space: Mediatek") {
		t.Fatalf("reminder message = %q / %q", title, body)
	}

	_, overdue := waDeliveryText("id", "overdue", "Poster open recruitment", "old", []string{
		"Poster open recruitment", "10 Nov 2026 · 15.00 WIB", "Lewat 3 hari", "Sari", "Mediatek", "https://space.test/t/abc",
	})
	if !strings.Contains(overdue, "Lewat 3 hari") {
		t.Fatalf("overdue message = %q", overdue)
	}

	conn := api.WAConnection{DisplayName: "Bot Mediatek", Greeting: "Halo", Language: "id", Templates: map[string]string{"reminder": "{greeting}\n{sisa} {judul}\n{tenggat}\nPJ: {pj}\n{space}\n{tautan}\n{body}"}}
	rendered := renderWAText(conn, "reminder", title, body, map[string]string{
		"judul": title, "tenggat": "10 Nov 2026 · 15.00 WIB", "sisa": "H-2", "pj": "Sari", "space": "Mediatek", "tautan": "https://space.test/t/abc",
	})
	for _, want := range []string{"H-2 Poster open recruitment", "10 Nov 2026 · 15.00 WIB", "PJ: Sari", "Mediatek", "https://space.test/t/abc"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered missing %q: %q", want, rendered)
		}
	}

	if got := taskDeadlineText(due, false, loc); got != "10 Nov 2026 · 15.00 WIB" {
		t.Fatalf("deadline = %q", got)
	}
	if got := taskDeadlineText(due, true, loc); got != "10 Nov 2026 · 23.59 WIB" {
		t.Fatalf("date deadline = %q", got)
	}
	if got := taskReminderRemaining(2, false); got != "H-2" {
		t.Fatalf("remaining H-2 = %q", got)
	}
	if got := taskReminderRemaining(0, false); got != "Hari H" {
		t.Fatalf("remaining day = %q", got)
	}
	if got := taskReminderRemaining(3, true); got != "Lewat 3 hari" {
		t.Fatalf("remaining overdue = %q", got)
	}

	legacyTitle, legacyBody := waDeliveryText("id", "reminder", "", "", []string{"Poster open recruitment"})
	if legacyTitle != "Poster open recruitment" || legacyBody != "Pengingat: Poster open recruitment" {
		t.Fatalf("legacy reminder = %q / %q", legacyTitle, legacyBody)
	}
}
