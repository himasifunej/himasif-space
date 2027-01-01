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
		"Poster open recruitment", "Sel, 10 Nov 2026 · 15.00 WIB", "H-2", "Sari", "Mediatek", "https://space.test/t/abc",
	})
	if title != "Poster open recruitment" || !strings.Contains(body, "H-2") || !strings.Contains(body, "Tenggat: Sel, 10 Nov 2026 · 15.00 WIB") || !strings.Contains(body, "PJ utama: Sari") || !strings.Contains(body, "Space: Mediatek") {
		t.Fatalf("reminder message = %q / %q", title, body)
	}

	_, overdue := waDeliveryText("id", "overdue", "Poster open recruitment", "old", []string{
		"Poster open recruitment", "Sel, 10 Nov 2026 · 15.00 WIB", "Lewat 3 hari", "Sari", "Mediatek", "https://space.test/t/abc",
	})
	if !strings.Contains(overdue, "Lewat 3 hari") {
		t.Fatalf("overdue message = %q", overdue)
	}

	conn := api.WAConnection{DisplayName: "Bot Mediatek", Greeting: "Halo", Language: "id", Templates: map[string]string{"reminder": "{greeting}\n{sisa} {judul}\n{tenggat}\nPJ: {pj}\n{space}\n{tautan}\n{body}"}}
	rendered := renderWAText(conn, "reminder", title, body, map[string]string{
		"judul": title, "tenggat": "Sel, 10 Nov 2026 · 15.00 WIB", "sisa": "H-2", "pj": "Sari", "space": "Mediatek", "tautan": "https://space.test/t/abc",
	})
	for _, want := range []string{"H-2 Poster open recruitment", "Sel, 10 Nov 2026 · 15.00 WIB", "PJ: Sari", "Mediatek", "https://space.test/t/abc"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered missing %q: %q", want, rendered)
		}
	}

	if got := taskDeadlineText(due, false, loc); got != "Sel, 10 Nov 2026 · 15.00 WIB" {
		t.Fatalf("deadline = %q", got)
	}
	if got := taskDeadlineText(due, true, loc); got != "Sel, 10 Nov 2026 · tanpa jam" {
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

// A reminder's custom template may carry its content through the reminder's
// own tokens instead of {body}; the body must not be appended a second time.
func TestWAReminderTemplateWithoutBody(t *testing.T) {
	req := &api.WAConnectionRequest{DisplayName: "Bot", Templates: map[string]string{"reminder": "{sisa} {judul} — {tenggat} (PJ: {pj})"}}
	if err := validateWA(req); err != nil {
		t.Fatalf("custom reminder with {judul} rejected: %v", err)
	}
	req.Templates = map[string]string{"reminder": "{sisa} {judul} — {tenggat}"}
	if err := validateWA(req); err != nil {
		t.Fatalf("custom reminder with {judul} rejected: %v", err)
	}
	if req.Templates["reminder"] == "" {
		t.Fatal("template erased")
	}

	conn := api.WAConnection{DisplayName: "Bot Mediatek", Language: "id", Templates: map[string]string{"reminder": "{sisa} {judul} — {tenggat} (PJ: {pj})"}}
	title, body := waDeliveryText("id", "reminder", "Poster open recruitment", "old", []string{
		"Poster open recruitment", "Sel, 10 Nov 2026 · 15.00 WIB", "H-2", "Sari", "Mediatek", "https://space.test/t/abc",
	})
	rendered := renderWAText(conn, "reminder", title, body, map[string]string{
		"judul": title, "tenggat": "Sel, 10 Nov 2026 · 15.00 WIB", "sisa": "H-2", "pj": "Sari", "space": "Mediatek", "tautan": "https://space.test/t/abc",
	})
	want := "Bot Mediatek\nH-2 Poster open recruitment — Sel, 10 Nov 2026 · 15.00 WIB (PJ: Sari)"
	if rendered != want {
		t.Fatalf("custom reminder rendered\n%q\nwant\n%q", rendered, want)
	}
	if strings.Contains(rendered, "Tugas:") {
		t.Fatalf("body appended again: %q", rendered)
	}

	// A reminder template with {body} keeps receiving the body as before.
	conn.Templates["reminder"] = "{judul} — {tenggat}\n{body}"
	withBody := renderWAText(conn, "reminder", title, body, map[string]string{"judul": title, "tenggat": "Sel, 10 Nov 2026 · 15.00 WIB"})
	if !strings.Contains(withBody, "Tugas: Poster open recruitment") || !strings.Contains(withBody, "PJ utama: Sari") {
		t.Fatalf("legacy reminder template lost the body: %q", withBody)
	}
}

// A meeting, notulen or notice also uses the reminder template, but carries
// no task values. A custom reminder built on task tokens must fall back to
// the body there so raw placeholders never reach the group.
func TestWAReminderTemplateWithoutTaskValues(t *testing.T) {
	conn := api.WAConnection{DisplayName: "Bot Mediatek", Greeting: "Halo", Language: "id", Templates: map[string]string{"reminder": "{greeting}\n{sisa} {judul} — {tenggat} (PJ: {pj})"}}
	title, body := waDeliveryText("id", "reminder", "Rapat mingguan", "old", []string{"Rapat mingguan"})
	if title != "Rapat mingguan" {
		t.Fatalf("non-task title = %q", title)
	}
	rendered := renderWAText(conn, "reminder", title, body, map[string]string{})
	want := "Bot Mediatek\nHalo\nPengingat: Rapat mingguan"
	if rendered != want {
		t.Fatalf("non-task reminder rendered\n%q\nwant\n%q", rendered, want)
	}
	for _, raw := range []string{"{judul}", "{tenggat}", "{sisa}", "{pj}", "{space}", "{tautan}"} {
		if strings.Contains(rendered, raw) {
			t.Fatalf("raw token %q leaked: %q", raw, rendered)
		}
	}

	// Without any values passed the same fallback applies.
	conn.Templates["reminder"] = "{sisa} {judul} — {tenggat}"
	rendered = renderWAText(conn, "reminder", "Notulen rapat", "Notulen belum diisi: Rapat mingguan")
	if strings.Contains(rendered, "{judul}") || !strings.Contains(rendered, "Notulen belum diisi: Rapat mingguan") {
		t.Fatalf("notulen reminder = %q", rendered)
	}
}

// Only a reminder may leave out {body}; every other kind still needs it.
func TestWATemplateValidation(t *testing.T) {
	for _, kind := range []string{"ping", "reply", "weekly", "followup"} {
		req := &api.WAConnectionRequest{DisplayName: "Bot", Templates: map[string]string{kind: "tanpa isi"}}
		if err := validateWA(req); err == nil {
			t.Fatalf("%s without {body} accepted", kind)
		}
		req.Templates = map[string]string{kind: "Halo {body}"}
		if err := validateWA(req); err != nil {
			t.Fatalf("%s with {body} rejected: %v", kind, err)
		}
	}
	// A reminder without {body} or {judul} still needs one of them.
	if err := validateWA(&api.WAConnectionRequest{DisplayName: "Bot", Templates: map[string]string{"reminder": "tanpa isi"}}); err == nil {
		t.Fatal("reminder with neither {body} nor {judul} accepted")
	}
	if err := validateWA(&api.WAConnectionRequest{DisplayName: "Bot", Templates: map[string]string{"reminder": "{body}"}}); err != nil {
		t.Fatalf("legacy reminder with {body} rejected: %v", err)
	}

	// Other kinds still get the body appended when it is missing from a
	// stored template written by an earlier version.
	conn := api.WAConnection{DisplayName: "Bot", Language: "id", Templates: map[string]string{"ping": "Ping!"}}
	if got := renderWAText(conn, "ping", "Ping · Mediatek", "Mohon perbarui progres."); got != "Bot\nPing!\nMohon perbarui progres." {
		t.Fatalf("ping without {body} = %q", got)
	}
	conn.Templates["reply"] = "{body}\nSIAP!"
	if got := renderWAText(conn, "reply", "", "Halo"); got != "Bot\nHalo\nSIAP!" {
		t.Fatalf("reply with {body} = %q", got)
	}
}
