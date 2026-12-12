package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/auth"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// Page sessions: who is looking at one of the server's own pages (the
// OAuth Izinkan screen, later the AI draft confirmation). The app keeps
// its session as a bearer token in its own storage, which a server page
// never receives, so a page signs the member in one of these ways:
//   - the web app's session cookie (#124, web_session.go): a member signed
//     in to Space on the web is signed in to pages at once
//     (adoptWebSession);
//   - a small script finds a session token an older web build kept in the
//     tab and trades it at POST /oauth/session; or
//   - the member types their email and password on the page itself.
//
// Either sets a short cookie signed with a key made when the process
// starts: the account, a fingerprint of its password hash (a new password
// ends it) and an expiry. Nothing is stored; a restart signs everyone out
// of pages, which only means one more tap. Forms on pages carry a CSRF
// token derived from the cookie.

const pageSessionTTL = 15 * time.Minute

// pageKey signs page cookies and CSRF tokens.
var pageKey = func() []byte {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}()

func pageMAC(parts ...string) string {
	m := hmac.New(sha256.New, pageKey)
	m.Write([]byte(strings.Join(parts, "\x00")))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// pageCookieName is __Host-space_page on https, where the prefix pins the
// cookie to this host, and space_page on http (development).
func (s *Server) pageCookieName() string {
	if s.pageSecure() {
		return "__Host-space_page"
	}
	return "space_page"
}

func (s *Server) pageSecure() bool { return strings.HasPrefix(s.cfg.PublicURL, "https://") }

func passwordPrint(u store.User) string { return pageMAC("pw", u.PasswordHash)[:16] }

// setPageSession signs u in to the server's pages.
func (s *Server) setPageSession(w http.ResponseWriter, u store.User) {
	exp := strconv.FormatInt(s.now().Add(pageSessionTTL).Unix(), 10)
	body := u.ID.String() + "." + exp + "." + passwordPrint(u)
	http.SetCookie(w, &http.Cookie{Name: s.pageCookieName(), Value: body + "." + pageMAC("page", body), Path: "/",
		MaxAge: int(pageSessionTTL / time.Second), HttpOnly: true, Secure: s.pageSecure(), SameSite: http.SameSiteLaxMode})
}

// clearPageSession signs out of the server's pages.
func (s *Server) clearPageSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: s.pageCookieName(), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.pageSecure(), SameSite: http.SameSiteLaxMode})
}

// pageUser returns who is signed in to the server's pages, if anyone: an
// account in force whose password has not changed since.
func (s *Server) pageUser(r *http.Request) (store.User, bool) {
	c, err := r.Cookie(s.pageCookieName())
	if err != nil {
		return store.User{}, false
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 4 {
		return store.User{}, false
	}
	body := strings.Join(parts[:3], ".")
	if !hmac.Equal([]byte(parts[3]), []byte(pageMAC("page", body))) {
		return store.User{}, false
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || s.now().Unix() >= exp {
		return store.User{}, false
	}
	uid, err := id.Parse(parts[0])
	if err != nil {
		return store.User{}, false
	}
	u, err := s.store.UserByID(r.Context(), uid)
	if err != nil || u.DisabledAt != nil || u.PasswordHash == "" || passwordPrint(u) != parts[2] {
		return store.User{}, false
	}
	return u, true
}

// pageCSRF is the CSRF token of the page session of r (or of none).
func (s *Server) pageCSRF(r *http.Request) string {
	v := ""
	if c, err := r.Cookie(s.pageCookieName()); err == nil {
		v = c.Value
	}
	return pageMAC("csrf", v)
}

// checkPageCSRF reports whether a form posted the CSRF token of its page.
func (s *Server) checkPageCSRF(r *http.Request) bool {
	return hmac.Equal([]byte(r.PostFormValue("csrf")), []byte(s.pageCSRF(r)))
}

// pageSessionFromApp answers POST /oauth/session: the page's script sends
// the app's session token as a Bearer, and is signed in to pages as that
// account. Only from a page of this origin (Origin checked), as JSON.
func (s *Server) pageSessionFromApp(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if o := r.Header.Get("Origin"); o != s.origin() {
		writeError(w, http.StatusForbidden, api.CodeForbidden, "Hanya dari halaman Space sendiri.")
		return
	}
	p, err := s.principal(r)
	if err != nil {
		s.answerError(w, r, nil, err)
		return
	}
	s.setPageSession(w, p.User)
	w.WriteHeader(http.StatusNoContent)
}

// pageLogin checks an email and password typed on a page, with the
// limits of the app's own login. The message is for the page.
func (s *Server) pageLogin(r *http.Request, email, password string) (store.User, string) {
	email = store.NormalizeEmail(email)
	if email == "" || password == "" || len(email) > 254 {
		return store.User{}, "Isi email dan kata sandi."
	}
	now := s.now()
	ipKey, emailKey := "ip:"+clientIP(r), "email:"+email
	if !s.loginLimit.allow(ipKey, now) {
		return store.User{}, "Terlalu banyak percobaan masuk. Coba lagi beberapa menit lagi."
	}
	if !s.loginLimit.allow(emailKey, now) {
		s.loginLimit.forgive(ipKey, now)
		return store.User{}, "Terlalu banyak percobaan masuk. Coba lagi beberapa menit lagi."
	}
	busy := func() (store.User, string) {
		s.loginLimit.forgive(ipKey, now)
		s.loginLimit.forgive(emailKey, now)
		return store.User{}, "Server sedang sibuk. Coba lagi beberapa detik lagi."
	}
	ctx, cancel := context.WithTimeout(r.Context(), hashWait)
	defer cancel()
	u, err := s.store.UserByEmail(r.Context(), email)
	if errors.Is(err, store.ErrNotFound) || (err == nil && u.PasswordHash == "") {
		if auth.BurnTimeContext(ctx, password) != nil {
			return busy()
		}
		return store.User{}, wrongCredentials
	}
	if err != nil {
		s.log.Error("page login", "request_id", requestID(r.Context()), "err", err)
		return store.User{}, "Space sedang bermasalah. Coba lagi sebentar lagi."
	}
	if err := auth.VerifyPasswordContext(ctx, u.PasswordHash, password); err != nil {
		if errors.Is(err, auth.ErrBusy) {
			return busy()
		}
		return store.User{}, wrongCredentials
	}
	s.loginLimit.forgive(ipKey, now)
	s.loginLimit.forgive(emailKey, now)
	if u.DisabledAt != nil {
		return store.User{}, "Akun ini dinonaktifkan. Hubungi admin organisasi."
	}
	return u, ""
}
