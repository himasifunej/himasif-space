package appui

import (
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

func TestRefleksiPreset(t *testing.T) {
	// 07.32 WIB on 12 Dec: seven days on, at the next five minutes.
	now := time.Date(2026, 12, 12, 0, 32, 10, 0, time.UTC)
	date, clock := refleksiPreset(now, 7)
	if date != "2026-12-19" || clock != "07.35" {
		t.Fatalf("preset %s %s", date, clock)
	}
	// 23.58 WIB rounds into the next day.
	date, clock = refleksiPreset(time.Date(2026, 12, 12, 16, 58, 0, 0, time.UTC), 3)
	if date != "2026-12-16" || clock != "00.00" {
		t.Fatalf("preset across midnight %s %s", date, clock)
	}
	closes, ok := refleksiCloses("2026-12-19", "07.35")
	if !ok || !closes.Equal(time.Date(2026, 12, 19, 0, 35, 0, 0, time.UTC)) {
		t.Fatalf("closes %v %v", closes, ok)
	}
}

func TestRefleksiClosesProblem(t *testing.T) {
	now := time.Date(2026, 12, 12, 3, 0, 0, 0, time.UTC) // 10.00 WIB
	for _, c := range []struct{ date, clock, want string }{
		{"2026-12-19", "10.00", ""},
		{"", "10.00", "Pilih tanggal dan jam tenggat."},
		{"2026-12-19", "", "Pilih tanggal dan jam tenggat."},
		{"2026-12-12", "09.55", "Tenggat harus setelah sekarang."},
		{"2026-12-12", "10.00", "Tenggat harus setelah sekarang."},
		{"2027-03-15", "10.00", "Putaran refleksi paling lama 3 bulan."},
	} {
		if got := refleksiClosesProblem(c.date, c.clock, now); got != c.want {
			t.Errorf("%s %s: %q, want %q", c.date, c.clock, got, c.want)
		}
	}
}

// The open-round form starts on the kind the period lacks, sends the
// tenggat chosen, and the round's tools send Perpanjang and Tutup.
func TestRefleksiManagerTools(t *testing.T) {
	h := newChromeHarness(t, nil)
	h.tt.SetSize(1440, 1600) // the whole page, form included, without scrolling
	rid := id.New()
	closes := time.Now().Add(72 * time.Hour)
	f := &refleksiFake{fakeAPI: h.api, checks: map[id.ID]bool{}, ov: api.ReflectionOverview{
		CanRead: true, CanManage: true, Notice: api.ReflectionNotice,
		Rounds: []api.ReflectionRound{{ID: rid, Kind: api.ReflectionAwal, Title: "Refleksi awal periode 2026/2027", Open: true,
			ClosesAt: closes, Submitted: 1, Expected: 2,
			Questions: []api.ReflectionQuestion{{ID: "q1", Text: "Apa yang kamu rasakan dengan mankep-mu?"}}}},
	}}
	h.app.api = f
	h.click("Refleksi")
	h.drain()
	h.want("Rekap sudah/belum")
	h.want("Perpanjang 3 hari")
	h.want("Tutup sekarang")
	h.want("Sudah dibuka di periode ini. Ubah tenggatnya di putaran itu.")
	if got := h.app.refleksi.newKind; got != api.ReflectionAkhir {
		t.Fatalf("form kind %q, want akhir", got)
	}
	h.click("3 hari")
	wantDate, wantClock := h.app.refleksi.newDate, h.app.refleksi.newClock
	h.click("Buka putaran")
	h.drain()
	if len(f.opened) != 1 || f.opened[0].Kind != api.ReflectionAkhir {
		t.Fatalf("opened %+v; err %q date %q clock %q now %v", f.opened, h.app.refleksi.err, wantDate, wantClock, h.tt.Now())
	}
	at, _ := refleksiCloses(wantDate, wantClock)
	if !f.opened[0].ClosesAt.Equal(at) {
		t.Fatalf("closes %v, want %v", f.opened[0].ClosesAt, at)
	}
	h.click("Perpanjang 3 hari")
	h.drain()
	if len(f.updates) != 1 || f.updates[0].ClosesAt == nil || !f.updates[0].ClosesAt.Equal(closes.Add(72*time.Hour)) {
		t.Fatalf("extend %+v", f.updates)
	}
	h.click("Tutup sekarang")
	h.drain()
	if len(f.updates) != 2 || !f.updates[1].CloseNow {
		t.Fatalf("close %+v", f.updates)
	}
}

// A member who neither reads nor manages sees no tools and no form.
func TestRefleksiMemberHasNoTools(t *testing.T) {
	h := newChromeHarness(t, nil)
	f := &refleksiFake{fakeAPI: h.api, checks: map[id.ID]bool{}, ov: api.ReflectionOverview{
		Notice: api.ReflectionNotice,
		Rounds: []api.ReflectionRound{{ID: id.New(), Kind: api.ReflectionAwal, Title: "Refleksi awal periode 2026/2027", Open: true,
			ClosesAt:  time.Now().Add(72 * time.Hour),
			Questions: []api.ReflectionQuestion{{ID: "q1", Text: "Apa yang kamu rasakan dengan mankep-mu?"}}}},
	}}
	h.app.api = f
	h.click("Refleksi")
	h.drain()
	h.want("Apa yang kamu rasakan dengan mankep-mu?")
	for _, s := range []string{"Rekap sudah/belum", "Baca refleksi", "Perpanjang 3 hari", "Tutup sekarang", "Buka putaran"} {
		h.dontWant(s)
	}
}
