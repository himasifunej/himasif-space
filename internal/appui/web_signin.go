package appui

import (
	"context"
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/client"
)

// The web's session lives in the server's HttpOnly cookie and its login
// is the server's /masuk page, a real HTML form a password manager knows
// (#124). The web app sets SignInPage; the desktop leaves it "" and keeps
// its bearer token and its own login.

// WebSessionAPI trades a web bearer token for the session cookie; the
// client has it.
type WebSessionAPI interface {
	WebSession(ctx context.Context, token string) error
}

// cookieSession tells whether the session is the browser's cookie.
func (a *App) cookieSession() bool { return a.SignInPage != "" }

// startCookieSession is Start's first step on the web: a token an older
// build kept in the tab moves to the cookie, then the cookie is asked.
func (a *App) startCookieSession() {
	legacy, _ := a.tokens.Load()
	if legacy == "" {
		return
	}
	trade, ok := a.api.(WebSessionAPI)
	if !ok {
		a.api.SetToken(legacy)
		return
	}
	err := trade.WebSession(context.Background(), legacy)
	switch {
	case err == nil, client.IsUnauthenticated(err):
		_ = a.tokens.Clear()
	default:
		// Not traded now (offline): it serves this tab, and is traded at
		// the next launch.
		a.api.SetToken(legacy)
	}
}

// signInURL is the /masuk page to go to from the login: why, and the
// page to come back to.
func (a *App) signInURL(next string) string {
	q := url.Values{}
	switch {
	case a.farewellGen == a.gen && a.gen > 0:
		q.Set("info", "keluar")
	case strings.HasPrefix(a.notice, "Sesi berakhir"):
		q.Set("info", "sesi")
	}
	if next != "" && next != "/" && next != PathUntukku {
		q.Set("next", "/#"+next)
	}
	if len(q) == 0 {
		return a.SignInPage
	}
	return a.SignInPage + "?" + q.Encode()
}

// webSignIn is the login on the web: the browser goes to the /masuk page
// once; the door says so, with a button should the browser stay.
func (a *App) webSignIn(c *ui.Context) {
	if a.signInSent != a.gen {
		a.signInSent = a.gen
		target := a.signInURL(a.signInNext)
		a.signInNext = ""
		if a.Web != nil {
			a.Web.Go(target)
		}
	}
	a.frontDoor(c, "Membuka halaman masuk…", moodBusy, func() {
		doorTitle(c, "Masuk ke Space")
		doorLead(c, "Halaman masuk sedang dibuka.")
		if doorButton(c, "open-signin", "Buka halaman masuk", true).Clicked() && a.Web != nil {
			a.Web.Go(a.signInURL(""))
		}
	})
}

// OpenAccountAction opens an account flow the /masuk page links to:
// "lupa" (forgotten password) or "tautan" (a link from an email).
func (a *App) OpenAccountAction(action string) {
	switch action {
	case "lupa":
		a.openRecovery()
	case "tautan":
		a.openAccountLink()
	}
}
