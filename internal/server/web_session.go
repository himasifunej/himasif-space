package server

import (
	"net/http"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/auth"
)

// The web's session cookie (#124). The web app used to keep its bearer
// token in the tab's sessionStorage, which the browser forgets with the
// tab: every new tab, closed browser or launch of the installed PWA asked
// for the password again. Now the web keeps its session in a cookie:
//
//   - HttpOnly (scripts never read it), Secure on https, SameSite=Lax,
//     Path=/, __Host- prefixed on https; its value is the session token,
//     whose SHA-256 alone is stored, so a session is revoked as before
//     (Keluar, password change, disable, Pengaturan → Perangkat);
//   - only sessions of client "web" are accepted from it;
//   - it lasts the session TTL (30 days by default) and is extended as it
//     is used, at most once a day;
//   - a request that changes something with it must say it comes from
//     the app (X-Space-Request: 1, a header a cross-site form cannot set
//     without a CORS preflight the server never allows), and its Origin
//     and Sec-Fetch-Site, when the browser sends them, must be this
//     origin. SameSite=Lax already keeps the cookie off cross-site posts.
//
// The /masuk page sets it after a login; the app trades a bearer token it
// got from an in-app flow (an invitation, a password reset) for it at
// POST /api/auth/web-session. Desktop keeps its bearer token in its own
// file, unchanged.

// webSessionHeader is the header the app sends on every request.
const webSessionHeader = "X-Space-Request"

// webSessionRefresh is how often, at most, a used cookie session is
// extended (a quarter of the session's lifetime, when shorter).
const webSessionRefresh = 24 * time.Hour

func (s *Server) webSessionCookieName() string {
	if s.pageSecure() {
		return "__Host-space_session"
	}
	return "space_session"
}

// setWebSession keeps token in the cookie until expires.
func (s *Server) setWebSession(w http.ResponseWriter, token string, expires time.Time) {
	maxAge := int(expires.Sub(s.now()) / time.Second)
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(w, &http.Cookie{Name: s.webSessionCookieName(), Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.pageSecure(), SameSite: http.SameSiteLaxMode})
}

// clearWebSession removes the cookie.
func (s *Server) clearWebSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: s.webSessionCookieName(), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.pageSecure(), SameSite: http.SameSiteLaxMode})
}

// webSessionToken is the token in the cookie, if any.
func (s *Server) webSessionToken(r *http.Request) (string, bool) {
	c, err := r.Cookie(s.webSessionCookieName())
	if err != nil {
		return "", false
	}
	t := strings.TrimSpace(c.Value)
	return t, t != "" && len(t) <= 128
}

// safeMethod: a request that changes nothing.
func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// sameOriginRequest reports whether the browser says r comes from a page
// of this origin, or says nothing (a browser always sends Origin on a
// cross-site post and Sec-Fetch-Site on any fetch).
func (s *Server) sameOriginRequest(r *http.Request) bool {
	if o := r.Header.Get("Origin"); o != "" && o != s.origin() {
		return false
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
		return true
	}
	return false
}

// cookieRequestAllowed is the CSRF check of a request made with the
// cookie: always from this origin, as far as the browser tells; a change
// also needs the app's header.
func (s *Server) cookieRequestAllowed(r *http.Request) bool {
	if !s.sameOriginRequest(r) {
		return false
	}
	return safeMethod(r.Method) || r.Header.Get(webSessionHeader) == "1"
}

// refreshWebSession extends a cookie session used more than a day after
// it was last extended, and sends the cookie again with the new expiry.
func (s *Server) refreshWebSession(w http.ResponseWriter, r *http.Request, p *principal) {
	if p == nil || !p.viaCookie {
		return
	}
	now := s.now()
	next := now.Add(s.cfg.SessionTTL).UTC()
	every := min(webSessionRefresh, s.cfg.SessionTTL/4)
	if p.Session.ExpiresAt.Add(every).After(next) {
		return
	}
	token, ok := s.webSessionToken(r)
	if !ok {
		return
	}
	if err := s.store.ExtendSession(r.Context(), p.Session.ID, next, now); err != nil {
		s.log.Warn("web session: extend", "request_id", requestID(r.Context()), "err", err)
		return
	}
	p.Session.ExpiresAt = next
	s.setWebSession(w, token, next)
}

// webSessionFromBearer answers POST /api/auth/web-session: the web app
// sends the bearer token an in-app flow gave it (an invitation accepted, a
// password reset) and gets the same session as its cookie. Only a web
// session, only from this origin.
func (s *Server) webSessionFromBearer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Header.Get(webSessionHeader) != "1" || !s.sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, api.CodeForbidden, "Hanya dari aplikasi Space sendiri.")
		return
	}
	token, ok := bearer(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, api.CodeUnauthenticated, "Silakan masuk terlebih dahulu.")
		return
	}
	p, err := s.principal(r)
	if err != nil {
		s.answerError(w, r, nil, err)
		return
	}
	if p.Session.Client != "web" {
		writeError(w, http.StatusForbidden, api.CodeForbidden, "Sesi ini bukan sesi web.")
		return
	}
	s.setWebSession(w, token, p.Session.ExpiresAt)
	w.WriteHeader(http.StatusNoContent)
}

// adoptWebSession signs a browser that is signed in to the web app (its
// session cookie) in to the server's pages too, on a GET, and loads the
// page again so its forms carry the new page session's CSRF token. It
// reports whether it answered.
func (s *Server) adoptWebSession(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	token, ok := s.webSessionToken(r)
	if !ok {
		return false
	}
	sess, u, err := s.store.SessionUser(r.Context(), auth.HashToken(token), s.now())
	if err != nil || sess.Client != "web" || u.PasswordHash == "" {
		return false
	}
	s.setPageSession(w, u)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, r.URL.RequestURI(), http.StatusSeeOther)
	return true
}
