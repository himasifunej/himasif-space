package appui

import (
	"context"
	"strings"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
)

// tradeFake is the web client: an empty token means the browser's
// session cookie, which the fake keeps as valid[""].
type tradeFake struct {
	*fakeAPI
	traded []string
}

func (f *tradeFake) WebSession(_ context.Context, token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.traded = append(f.traded, token)
	if f.unreachable {
		return errOffline
	}
	if !f.valid[token] {
		return unauthenticated("Sesi tidak valid.")
	}
	f.valid[""] = true
	return nil
}

func newWebHarness(t *testing.T, f *fakeAPI, legacy string) (*harness, *fakeWeb, *tradeFake) {
	h := newHarness(t, f, legacy)
	tf := &tradeFake{fakeAPI: f}
	h.app.api = tf
	h.app.ClientName = "web"
	h.app.SignInPage = "/masuk"
	web := newFakeWeb(false, false)
	h.app.Web = web
	return h, web, tf
}

// Without a cookie session the web goes to the server's /masuk page, with
// the route to come back to; it never draws a login form of its own.
func TestWebStartGoesToSignInPage(t *testing.T) {
	f := newFake(api.AccountPerson)
	h, web, _ := newWebHarness(t, f, "")
	h.app.router.Replace(PathSpaces)
	h.app.Start()
	h.settle()
	h.tt.Frame()
	if len(web.went) != 1 || web.went[0] != "/masuk?next=%2F%23%2Fspaces" {
		t.Fatalf("went %q", web.went)
	}
	h.want("Buka halaman masuk")
	h.dontWant("Kata sandi")
	h.tt.Frame()
	if len(web.went) != 1 {
		t.Fatalf("sent again: %q", web.went)
	}
}

// With the cookie session the app opens without any token stored.
func TestWebStartWithCookieSession(t *testing.T) {
	f := newFake(api.AccountPerson)
	f.valid[""] = true
	h, web, _ := newWebHarness(t, f, "")
	h.app.Start()
	h.settle()
	if h.app.screen != screenShell || len(web.went) != 0 {
		t.Fatalf("screen %d went %q", h.app.screen, web.went)
	}
	if h.tokens.get() != "" {
		t.Fatalf("a token was stored: %q", h.tokens.get())
	}
}

// A token an older build left in the tab moves to the cookie once, and is
// no longer kept by the page.
func TestWebStartTradesLegacyToken(t *testing.T) {
	f := newFake(api.AccountPerson)
	f.valid["tok-lama"] = true
	h, _, tf := newWebHarness(t, f, "tok-lama")
	h.app.Start()
	h.settle()
	if len(tf.traded) != 1 || tf.traded[0] != "tok-lama" {
		t.Fatalf("traded %q", tf.traded)
	}
	if h.app.screen != screenShell || h.tokens.get() != "" {
		t.Fatalf("screen %d token %q", h.app.screen, h.tokens.get())
	}
}

// Keluar ends the session on the server and goes to /masuk saying so; it
// stays signed in rather than seem signed out when the server is away.
func TestWebLogout(t *testing.T) {
	f := newFake(api.AccountPerson)
	f.valid[""] = true
	h, web, _ := newWebHarness(t, f, "")
	h.app.Start()
	h.settle()

	f.unreachable = true
	h.app.logout()
	h.settle()
	if h.app.screen != screenShell || len(web.went) != 0 || h.app.loggingOut {
		t.Fatalf("offline logout: screen %d went %q", h.app.screen, web.went)
	}
	h.want("Keluar perlu koneksi ke server. Coba lagi saat terhubung.")

	f.unreachable = false
	h.app.logout()
	h.settle()
	h.tt.Frame()
	if f.valid[""] {
		t.Fatal("cookie session not ended on the server")
	}
	if len(web.went) != 1 || web.went[0] != "/masuk?info=keluar" {
		t.Fatalf("went %q", web.went)
	}
}

// The /masuk page's links open the app's account flows, above the door.
func TestWebAccountActionFromSignInPage(t *testing.T) {
	f := newFake(api.AccountPerson)
	h, web, _ := newWebHarness(t, f, "")
	h.app.Start()
	h.app.OpenAccountAction("lupa")
	h.settle()
	h.tt.Frame()
	h.want("Lupa kata sandi")
	if len(web.went) != 0 {
		t.Fatalf("left for /masuk during the flow: %q", web.went)
	}
	h.app.OpenAccountAction("tidak-dikenal")
	if !strings.HasPrefix(h.app.SignInPage, "/masuk") {
		t.Fatal(h.app.SignInPage)
	}
}

// The desktop keeps its own login and bearer token.
func TestDesktopKeepsOwnLogin(t *testing.T) {
	h := newHarness(t, newFake(api.AccountPerson), "")
	h.app.Start()
	h.settle()
	h.want("Kata sandi")
	if h.app.cookieSession() {
		t.Fatal("desktop in cookie mode")
	}
}

// An invitation for another account pauses for a login the flow resumes
// after: on the web it stays in the app, and the previous account's
// cookie session is ended on the server.
func TestWebInvitationLoginStaysInApp(t *testing.T) {
	f := newFake(api.AccountPerson)
	f.valid[""] = true
	h, web, _ := newWebHarness(t, f, "")
	h.app.Start()
	h.settle()
	h.app.pauseAccountForLogin("Masuk dengan email undangan untuk menerima keanggotaan.")
	h.settle()
	h.tt.Frame()
	if f.valid[""] {
		t.Fatal("previous cookie session not ended")
	}
	if len(web.went) != 0 {
		t.Fatalf("left for /masuk: %q", web.went)
	}
	h.want("Kata sandi")
	h.want("Masuk dengan email undangan untuk menerima keanggotaan.")
}
