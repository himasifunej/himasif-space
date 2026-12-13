package server

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// TestAIConfirmPageDemo serves the confirmation page with dummy data on
// SPACE_AI_DEMO_ADDR (e.g. 127.0.0.1:8795) for a browser check (Playwright
// at 1440 and 390), then stops after SPACE_AI_DEMO_FOR (default 3m). It is
// skipped unless the address is set.
func TestAIConfirmPageDemo(t *testing.T) {
	addr := os.Getenv("SPACE_AI_DEMO_ADDR")
	if addr == "" {
		t.Skip("SPACE_AI_DEMO_ADDR not set")
	}
	o := newOrg(t)
	o.srv.now = func() time.Time { return aiNow }
	kTok, _ := o.kadiv("mediatek", "demo-kadiv@himasif.test")
	for _, n := range []string{"Galen Pratama", "Sari Dewi", "Sari Lestari", "Rafi Akbar"} {
		o.join(kTok, o.period.ID, "mediatek", "demo-"+strings.ToLower(strings.Fields(n)[0]+strings.Fields(n)[1])+"@himasif.test", n)
	}
	kAI := o.aiToken(kTok, "Muse", kadivScopes...).Token
	var dr draftResult
	o.tool(kAI, "siapkan_tugas_banyak", map[string]any{"board": "Mediatek", "baris": []map[string]any{
		{"judul": "Desain feed Hari Ibu", "hasil": "3 slide 1080×1350", "pic": "Galen", "tenggat": "2026-11-10"},
		{"judul": "Edit reels wisuda", "hasil": "1 video 30 detik", "pic": "Rafi", "tenggat": "2026-11-12"},
		{"judul": "Poster open recruitment", "pic": "Sari", "tenggat": "2026-11-13"},
		{"judul": "Caption mingguan", "pic": "Budi", "tenggat": "2026-11-14"},
		{"judul": "Thumbnail YouTube", "pic": "Sari Lestari", "tenggat": "14/11"},
	}}, &dr)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	hs := &http.Server{Handler: o.srv.Handler()}
	go hs.Serve(ln)
	defer hs.Close()
	path := linkPath(t, dr.Draf.Tautan)
	fmt.Printf("DEMO http://%s%s login demo-kadiv@himasif.test / kata-sandi-anggota ; other demo-galenpratama@himasif.test\n", addr, path)
	os.WriteFile(os.Getenv("SPACE_AI_DEMO_OUT"), []byte("http://"+addr+path), 0o600)
	d := 3 * time.Minute
	if v, err := time.ParseDuration(os.Getenv("SPACE_AI_DEMO_FOR")); err == nil {
		d = v
	}
	time.Sleep(d)
}
