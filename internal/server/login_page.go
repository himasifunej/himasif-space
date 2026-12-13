package server

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"errors"
	"html/template"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/himasifunej/himasif-space/internal/auth"
	"github.com/himasifunej/himasif-space/internal/store"
)

// The web's sign-in page, /masuk (#124): a page of the server, no wasm,
// with a real HTML form, so a browser's password manager recognises it
// and offers to save and fill the password (the app draws its own login
// on a canvas, which password managers cannot see). A login here opens a
// web session and keeps it in the session cookie (web_session.go), then
// goes to the app. Same look as the OAuth Izinkan page (space_page.tmpl).

//go:embed login_page.html
var loginPageHTML string

var loginPage = template.Must(template.Must(template.New("masuk").Parse(loginPageHTML)).Parse(spacePageTmpl))

type loginView struct {
	Island  string
	Message string
	Notice  string
	Email   string
	Next    string
	CSRF    string
	// Nonce lets the page's one script run: it shows that the form is
	// being sent and says when nothing happens (space_page.tmpl).
	Nonce string
}

// The sign-in form's CSRF token is bound to a random cookie of the
// browser that opened the form (double submit): a form posted from
// another site carries neither, and SameSite=Strict keeps the cookie off
// a cross-site post anyway.
const loginCSRFTTL = time.Hour

func (s *Server) loginCSRFCookieName() string {
	if s.pageSecure() {
		return "__Host-space_masuk"
	}
	return "space_masuk"
}

// loginCSRF returns the form token of r's browser, setting its cookie
// when it has none yet.
func (s *Server) loginCSRF(w http.ResponseWriter, r *http.Request) string {
	v := ""
	if c, err := r.Cookie(s.loginCSRFCookieName()); err == nil && len(c.Value) >= 22 && len(c.Value) <= 64 {
		v = c.Value
	} else {
		b := make([]byte, 24)
		rand.Read(b)
		v = base64.RawURLEncoding.EncodeToString(b)
	}
	http.SetCookie(w, &http.Cookie{Name: s.loginCSRFCookieName(), Value: v, Path: "/", MaxAge: int(loginCSRFTTL / time.Second),
		HttpOnly: true, Secure: s.pageSecure(), SameSite: http.SameSiteStrictMode})
	return pageMAC("masuk", v)
}

func (s *Server) checkLoginCSRF(r *http.Request) bool {
	c, err := r.Cookie(s.loginCSRFCookieName())
	if err != nil || c.Value == "" {
		return false
	}
	return hmac.Equal([]byte(r.PostFormValue("csrf")), []byte(pageMAC("masuk", c.Value)))
}

// safeNext is where a login goes back to: a path of the app on this
// origin ("/", "/#/spaces"), never another site.
func safeNext(next string) string {
	if next == "" || len(next) > 512 || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.ContainsAny(next, "\\") {
		return "/"
	}
	for _, r := range next {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "/"
		}
	}
	if strings.HasPrefix(next, "/masuk") || strings.HasPrefix(next, "/api/") {
		return "/"
	}
	return next
}

func (s *Server) renderLogin(w http.ResponseWriter, r *http.Request, status int, v loginView) {
	if v.Island == "" {
		v.Island = "Halo! Masuk dulu, ya."
	}
	v.CSRF = s.loginCSRF(w, r)
	v.Nonce = pageNonce()
	var buf bytes.Buffer
	if err := loginPage.Execute(&buf, v); err != nil {
		s.internal(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	// same-origin, not no-referrer: with no-referrer the browser posts
	// the form with "Origin: null", which the origin check refuses.
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; font-src 'self'; script-src 'nonce-"+v.Nonce+"'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

// signedInWeb reports whether r's cookie holds a web session in force.
func (s *Server) signedInWeb(r *http.Request) bool {
	token, ok := s.webSessionToken(r)
	if !ok {
		return false
	}
	sess, _, err := s.store.SessionUser(r.Context(), auth.HashToken(token), s.now())
	return err == nil && sess.Client == "web"
}

// loginPageGet answers GET /masuk: the form, or the app when the browser
// is signed in already.
func (s *Server) loginPageGet(w http.ResponseWriter, r *http.Request) {
	next := safeNext(r.URL.Query().Get("next"))
	if s.signedInWeb(r) {
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	if _, ok := s.webSessionToken(r); ok {
		s.clearWebSession(w) // revoked or expired: forget it
	}
	v := loginView{Next: next}
	switch r.URL.Query().Get("info") {
	case "keluar":
		v.Island, v.Notice = "Sampai jumpa lagi!", "Kamu sudah keluar dari Space di peramban ini."
	case "sesi":
		v.Island, v.Notice = "Sesimu sudah berakhir.", "Sesi berakhir. Silakan masuk lagi."
	}
	s.renderLogin(w, r, http.StatusOK, v)
}

// loginPagePost answers POST /masuk: the password checked as the API's
// login does (with its rate limits), a web session opened and kept in the
// cookie, then the app.
func (s *Server) loginPagePost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		s.renderLogin(w, r, http.StatusBadRequest, loginView{Message: "Formulir tidak terbaca. Coba lagi.", Next: "/"})
		return
	}
	next := safeNext(r.PostFormValue("next"))
	email := strings.TrimSpace(r.PostFormValue("email"))
	if !s.sameOriginRequest(r) || !s.checkLoginCSRF(r) {
		s.renderLogin(w, r, http.StatusForbidden, loginView{Message: "Halaman masuk sudah kedaluwarsa. Isi lagi lalu tekan Masuk.", Email: email, Next: next})
		return
	}
	u, msg := s.pageLogin(r, email, r.PostFormValue("password"))
	if msg != "" {
		status := http.StatusUnauthorized
		if strings.HasPrefix(msg, "Terlalu banyak") || strings.HasPrefix(msg, "Server sedang") {
			status = http.StatusTooManyRequests
		}
		s.renderLogin(w, r, status, loginView{Island: "Hmm, belum bisa masuk.", Message: msg, Email: email, Next: next})
		return
	}
	token, expires, _, err := s.startSession(r, u, store.NormalizeEmail(email), "web", "/masuk")
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) {
			s.renderLogin(w, r, ae.status, loginView{Island: "Hmm, belum bisa masuk.", Message: ae.message, Email: email, Next: next})
			return
		}
		s.log.Error("masuk: session", "request_id", requestID(r.Context()), "err", err)
		s.renderLogin(w, r, http.StatusInternalServerError, loginView{Message: "Space sedang bermasalah. Coba lagi sebentar lagi.", Email: email, Next: next})
		return
	}
	s.setWebSession(w, token, expires)
	http.Redirect(w, r, next, http.StatusSeeOther)
}
