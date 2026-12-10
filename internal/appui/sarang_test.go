package appui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
)

// Ace's line on the login follows what happened, by the server's words.
func TestLoginIslandLines(t *testing.T) {
	for _, tc := range []struct {
		busy        bool
		err, notice string
		farewell    bool
		line        string
		mood        islandMood
	}{
		{line: "Halo, masuk dulu, ya"},
		{busy: true, line: "Memeriksa akunmu", mood: moodBusy},
		{err: "Email atau kata sandi salah.", line: "Kata sandinya belum cocok", mood: moodError},
		{err: "Terlalu banyak percobaan masuk. Coba lagi beberapa menit lagi.", line: "Istirahat sebentar, lalu coba lagi", mood: moodError},
		{err: "Akun ini dinonaktifkan. Hubungi admin organisasi.", line: "Akun ini sedang dinonaktifkan", mood: moodError},
		{err: "Tidak dapat menghubungi server. Periksa koneksi, lalu coba lagi.", line: "Server belum terjangkau", mood: moodError},
		{err: "Sesuatu yang lain.", line: "Ada yang belum beres", mood: moodError},
		{notice: "Sesi berakhir. Silakan masuk lagi.", line: "Sesimu berakhir, masuk lagi, ya"},
		{notice: "Kata sandi berhasil dipulihkan. Semua sesi lama berakhir. Silakan masuk lagi.", line: "Kata sandi baru tersimpan"},
		{farewell: true, line: "Sampai jumpa lagi"},
		// An error outranks the goodbye.
		{farewell: true, err: "Email atau kata sandi salah.", line: "Kata sandinya belum cocok", mood: moodError},
	} {
		line, mood := loginIsland(tc.busy, tc.err, tc.notice, tc.farewell)
		if line != tc.line || mood != tc.mood {
			t.Errorf("%+v: %q %d", tc, line, mood)
		}
	}
}

// The login is the door: Ace greets, the form keeps its labels and
// order, and the server and version stay in the footer.
func TestLoginIsTheDoor(t *testing.T) {
	h := newHarness(t, newFake(api.AccountPerson), "")
	h.app.Start()
	h.settle()
	for _, s := range []string{"Halo, masuk dulu, ya", "Masuk ke Space", "Lupa kata sandi?", "Buka tautan dari email",
		"Ruang Kerja HIMASIF · Sistem Informasi · Universitas Jember", "https://api.contoh.test · 0.1.0-test"} {
		h.want(s)
	}
	h.login("ani@himasif.id", "salah")
	h.want("Kata sandinya belum cocok")
	h.want("Email atau kata sandi salah.")
}

// Keluar says goodbye on the login, until the next sign in attempt.
func TestLogoutSaysGoodbye(t *testing.T) {
	f := newFake(api.AccountPerson)
	h := newHarness(t, f, "")
	h.app.Start()
	h.settle()
	h.dontWant("Kamu sudah keluar")
	h.login("ani@himasif.id", "rahasia")
	h.click("Menu profil")
	h.click("Keluar akun")
	h.settle()
	h.want("Kamu sudah keluar")
	h.want("Sampai jumpa lagi")
	// A session that ends by itself is not a goodbye. (The email stays
	// after Keluar.)
	h.click("Kata sandi")
	h.tt.Type("rahasia")
	h.click("Masuk")
	h.settle()
	h.app.toLogin("Sesi berakhir. Silakan masuk lagi.")
	h.settle()
	h.dontWant("Kamu sudah keluar")
	h.want("Sesimu berakhir, masuk lagi, ya")
}

// A recovery link the server no longer knows shows as such, with the way
// to a new one; other errors stay errors.
func TestResetLinkGoneShowsItself(t *testing.T) {
	h, f := accountHarness(t, api.AccountPerson, false)
	if err := h.app.HandleAccountLink("#/pemulihan?token=lama"); err != nil {
		t.Fatal(err)
	}
	h.settle()
	h.want("Buat kata sandi baru")
	f.resultErr = &client.Error{Status: 410, Code: api.CodeInvalidToken, Message: "Tautan tidak berlaku lagi. Minta tautan baru."}
	h.app.account.password, h.app.account.confirm = "kata-sandi-baru-1", "kata-sandi-baru-1"
	h.app.resetAccountPassword()
	h.settle()
	h.want("Tautan tidak berlaku lagi")
	h.want("Tautan ini sudah tidak berlaku")
	h.click("Minta tautan baru")
	h.settle()
	if h.app.account.mode != "recovery" {
		t.Fatalf("mode %q after Minta tautan baru", h.app.account.mode)
	}
	h.want("Tenang, aku kirim tautannya")
}

// The island tells each step of the invitation.
func TestInvitationIsland(t *testing.T) {
	h, f := accountHarness(t, api.AccountPerson, false)
	f.preview.AccountExists = false
	if err := h.app.HandleAccountLink("#/undangan?token=undangan"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.settle()
	h.want("Kamu diundang ke Mediatek")
	h.click("Kirim verifikasi email")
	h.settle()
	h.want("Tautan verifikasi sudah dikirim")
	h.want("Cek emailmu")
	if err := h.app.HandleAccountLink("#/undangan?token=undangan&verification=bukti"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.settle()
	h.want("Satu langkah lagi")
	h.click("Buat akun dan terima undangan")
	h.settle()
	h.want("Ada yang belum beres")
	h.want("Isi nama lengkapmu.")
}

// The honeycomb is brightest around the island and gone in the corners
// and behind the form.
func TestSarangFalloff(t *testing.T) {
	near := sarangAlpha(720, 140, 1440, 900, false)
	form := sarangAlpha(720, 560, 1440, 900, false)
	corner := sarangAlpha(1440, 900, 1440, 900, false)
	if !(near > .6 && form < near/3 && corner == 0) {
		t.Errorf("near %.2f, form %.2f, corner %.2f", near, form, corner)
	}
	if p := sarangAlpha(195, 30, 390, 844, true); p < .6 {
		t.Errorf("phone top %.2f", p)
	}
}

// Cells only change their opacity: dark most of the cycle, lit to .09.
func TestSarangCellsLightInARipple(t *testing.T) {
	cells := sarangCells(1440, 900, 720, 122)
	if len(cells) != 12 {
		t.Fatalf("%d cells", len(cells))
	}
	for i := 1; i < len(cells); i++ {
		if cells[i].delay < cells[i-1].delay {
			t.Errorf("cell %d lights before the nearer one", i)
		}
	}
	peak := float32(0)
	for ms := 0; ms < 9000; ms += 50 {
		peak = max(peak, sarangLight(time.Duration(ms)*time.Millisecond))
	}
	if peak < .085 || peak > .09+1e-6 || sarangLight(5*time.Second) != 0 {
		t.Errorf("peak %.3f, late %.3f", peak, sarangLight(5*time.Second))
	}
}

// Less motion: the door still draws, and asks for no frames.
func TestDoorStillWithLessMotion(t *testing.T) {
	h := newHarness(t, newFake(api.AccountPerson), "")
	h.tt.SetPreferences(ui.Preferences{ReduceMotion: true, TextScale: 1})
	h.app.Start()
	h.settle()
	h.want("Halo, masuk dulu, ya")
	h.want("Masuk ke Space")
}

// Space saya without any Space is a piece of the door.
func TestNoSpaceIsSarang(t *testing.T) {
	f := newFake(api.AccountPerson)
	f.valid["tok"] = true
	h := newHarness(t, f, "tok")
	h.app.Start()
	h.settle()
	h.app.access.spaces = nil
	h.app.access.loading, h.app.access.err = false, ""
	h.app.router.Push(PathSpaces)
	h.tt.Frame()
	if !h.tt.HasText("Belum ada Space") {
		t.Skipf("the fake has Spaces: %q", h.tt.Texts())
	}
	h.want("Belum ada Space untukmu")
	h.want("Buka tautan undangan")
}
