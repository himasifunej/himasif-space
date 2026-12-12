package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/config"
)

const webOrigin = "http://space.test"

// cookieOf returns the Set-Cookie of name in h, parsed, or nil.
func cookieOf(h http.Header, name string) *http.Cookie {
	for _, c := range (&http.Response{Header: h}).Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// raw sends a request with exactly the cookie and headers given.
func raw(t *testing.T, base, method, path, cookie string, headers map[string]string, body any) (int, http.Header, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, base+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		req.Header.Set("Cookie", "space_session="+cookie)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, data
}

// signInPage signs b in at /masuk and returns the session cookie set.
func signInPage(t *testing.T, b *browser, email, password, next string) (int, http.Header) {
	t.Helper()
	_, page, _ := b.do("GET", "/masuk", nil, nil)
	form := url.Values{"csrf": {csrfOf(t, page)}, "email": {email}, "password": {password}, "next": {next}}
	c, _, h := b.do("POST", "/masuk", form, map[string]string{"Origin": webOrigin})
	return c, h
}

// The sign-in page is a real HTML form a password manager recognises.
func TestWebSignInPageForm(t *testing.T) {
	o := newOrg(t)
	b := newBrowser(t, o.url)
	c, page, h := b.do("GET", "/masuk", nil, nil)
	if c != 200 {
		t.Fatalf("GET /masuk = %d", c)
	}
	for _, want := range []string{
		`<form method="post" action="/masuk"`,
		`name="email" type="email"`,
		`autocomplete="username"`,
		`type="password" autocomplete="current-password"`,
		`<button type="submit">Masuk</button>`,
		`name="csrf"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "form-action 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("CSP %q", csp)
	}
	if h.Get("Referrer-Policy") != "same-origin" {
		t.Errorf("Referrer-Policy %q (no-referrer makes Chrome post Origin: null)", h.Get("Referrer-Policy"))
	}
	if h.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control %q", h.Get("Cache-Control"))
	}
	if ck := cookieOf(h, "space_masuk"); ck == nil || !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode {
		t.Errorf("form cookie %+v", ck)
	}
}

// A login at /masuk opens a web session in an HttpOnly, SameSite=Lax
// cookie of the session's lifetime, which the API accepts in place of a
// bearer, and then goes to the app.
func TestWebSignInPageSetsSessionCookie(t *testing.T) {
	o := newOrg(t)
	o.kadiv("mediatek", "web-masuk@himasif.test")
	b := newBrowser(t, o.url)

	// A wrong password: the form again, no session.
	c, h := signInPage(t, b, "web-masuk@himasif.test", "salah-sekali", "")
	if c != 401 || cookieOf(h, "space_session") != nil {
		t.Fatalf("wrong password = %d %v", c, h["Set-Cookie"])
	}
	// No CSRF token (a form posted from elsewhere): refused.
	if c, _, h := b.do("POST", "/masuk", url.Values{"email": {"web-masuk@himasif.test"}, "password": {"kata-sandi-anggota"}}, nil); c != 403 || cookieOf(h, "space_session") != nil {
		t.Fatalf("no csrf = %d", c)
	}
	// Another site's Origin: refused even with the token.
	_, page, _ := b.do("GET", "/masuk", nil, nil)
	evil := url.Values{"csrf": {csrfOf(t, page)}, "email": {"web-masuk@himasif.test"}, "password": {"kata-sandi-anggota"}}
	if c, _, _ := b.do("POST", "/masuk", evil, map[string]string{"Origin": "https://jahat.example"}); c != 403 {
		t.Fatalf("foreign origin = %d", c)
	}

	c, h = signInPage(t, b, "web-masuk@himasif.test", "kata-sandi-anggota", "/#/spaces")
	if c != http.StatusSeeOther || h.Get("Location") != "/#/spaces" {
		t.Fatalf("login = %d %q", c, h.Get("Location"))
	}
	ck := cookieOf(h, "space_session")
	if ck == nil {
		t.Fatalf("no session cookie: %v", h["Set-Cookie"])
	}
	if !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode || ck.Path != "/" || ck.MaxAge < 3500 || ck.MaxAge > 3600 || len(ck.Value) < 32 {
		t.Fatalf("cookie attributes %+v", ck)
	}
	// The API knows the browser by its cookie.
	var me api.User
	code, _, body := raw(t, o.url, "GET", "/api/me", ck.Value, map[string]string{"Sec-Fetch-Site": "same-origin"}, nil)
	json.Unmarshal(body, &me)
	if code != 200 || me.Email != "web-masuk@himasif.test" {
		t.Fatalf("me by cookie = %d %s", code, body)
	}
	// Signed in: /masuk goes straight to the app.
	if c, _, h := b.do("GET", "/masuk?next=/%23/jobdesk", nil, nil); c != http.StatusSeeOther || h.Get("Location") != "/#/jobdesk" {
		t.Fatalf("masuk when signed in = %d %q", c, h.Get("Location"))
	}
	// Recorded as a web login from the page.
	var n int
	if err := o.st.DB().QueryRow(context.Background(), `select count(*) from audit_events where action='auth.login' and after->>'page'='/masuk' and after->>'client'='web'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit = %d %v", n, err)
	}
}

// The way back after a login is a path of this origin only.
func TestWebSignInSafeNext(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "/",
		"/":                      "/",
		"/#/spaces":              "/#/spaces",
		"//jahat.example/":       "/",
		"https://jahat.example/": "/",
		"/\\jahat.example":       "/",
		"/masuk":                 "/",
		"/api/me":                "/",
		"/#/a b":                 "/",
		"/#/x\n":                 "/",
	} {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}

// With the cookie, reading needs this origin and a change also the app's
// header: another site's page can do neither.
func TestWebSessionCSRF(t *testing.T) {
	o := newOrg(t)
	o.kadiv("mediatek", "web-csrf@himasif.test")
	b := newBrowser(t, o.url)
	_, h := signInPage(t, b, "web-csrf@himasif.test", "kata-sandi-anggota", "")
	tok := cookieOf(h, "space_session").Value

	for _, tc := range []struct {
		name    string
		method  string
		headers map[string]string
		want    int
	}{
		{"read, same origin", "GET", map[string]string{"Sec-Fetch-Site": "same-origin"}, 200},
		{"read, cross site", "GET", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"read, foreign origin", "GET", map[string]string{"Origin": "https://jahat.example"}, 403},
		{"change without header", "POST", map[string]string{"Origin": webOrigin}, 403},
		{"change, header, foreign origin", "POST", map[string]string{"Origin": "https://jahat.example", "X-Space-Request": "1"}, 403},
		{"change, header, same-site subdomain", "POST", map[string]string{"Origin": webOrigin, "X-Space-Request": "1", "Sec-Fetch-Site": "same-site"}, 403},
	} {
		path := "/api/me"
		if tc.method == "POST" {
			path = "/api/auth/password"
		}
		if c, _, body := raw(t, o.url, tc.method, path, tok, tc.headers, map[string]string{}); c != tc.want {
			t.Errorf("%s = %d %s", tc.name, c, body)
		}
	}
	// A bearer is not a cookie: the desktop and tools are unchanged.
	code, r, _ := o.login("web-csrf@himasif.test", "kata-sandi-anggota")
	if code != 200 {
		t.Fatal(code)
	}
	if c := o.call("POST", "/api/auth/logout", r.Token, nil, nil); c != 204 {
		t.Fatalf("bearer logout = %d", c)
	}
}

// Keluar ends the session on the server and removes the cookie; the old
// cookie value is no use afterwards.
func TestWebSessionLogoutRevokes(t *testing.T) {
	o := newOrg(t)
	o.kadiv("mediatek", "web-keluar@himasif.test")
	b := newBrowser(t, o.url)
	_, h := signInPage(t, b, "web-keluar@himasif.test", "kata-sandi-anggota", "")
	tok := cookieOf(h, "space_session").Value
	app := map[string]string{"Origin": webOrigin, "X-Space-Request": "1", "Sec-Fetch-Site": "same-origin"}

	c, h, _ := raw(t, o.url, "POST", "/api/auth/logout", tok, app, nil)
	if c != 204 {
		t.Fatalf("logout = %d", c)
	}
	if ck := cookieOf(h, "space_session"); ck == nil || ck.MaxAge >= 0 || ck.Value != "" {
		t.Fatalf("logout cookie %+v", ck)
	}
	if c, _, _ := raw(t, o.url, "GET", "/api/me", tok, nil, nil); c != 401 {
		t.Fatalf("me after logout = %d", c)
	}
	// /masuk forgets a revoked cookie and shows the form.
	req, _ := http.NewRequest("GET", o.url+"/masuk?info=keluar", nil)
	req.Header.Set("Cookie", "space_session="+tok)
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(page), "sudah keluar") {
		t.Fatalf("masuk after logout = %d", resp.StatusCode)
	}
	if ck := cookieOf(resp.Header, "space_session"); ck == nil || ck.MaxAge >= 0 {
		t.Fatalf("revoked cookie kept: %v", resp.Header["Set-Cookie"])
	}
}

// Only web sessions ride in the cookie: a desktop token put there is
// refused, and only a web token is traded for the cookie.
func TestWebSessionOnlyWebSessions(t *testing.T) {
	o := newOrg(t)
	o.kadiv("mediatek", "web-jenis@himasif.test")
	var desk api.LoginResponse
	if c := o.call("POST", "/api/auth/login", "", api.LoginRequest{Email: "web-jenis@himasif.test", Password: "kata-sandi-anggota", Client: "desktop"}, &desk); c != 200 {
		t.Fatalf("desktop login = %d", c)
	}
	if c, _, _ := raw(t, o.url, "GET", "/api/me", desk.Token, nil, nil); c != 401 {
		t.Fatalf("desktop token as cookie = %d", c)
	}
	app := map[string]string{"Origin": webOrigin, "X-Space-Request": "1"}
	withBearer := func(tok string, h map[string]string) map[string]string {
		out := map[string]string{"Authorization": "Bearer " + tok}
		for k, v := range h {
			out[k] = v
		}
		return out
	}
	if c, _, _ := raw(t, o.url, "POST", "/api/auth/web-session", "", withBearer(desk.Token, app), nil); c != 403 {
		t.Fatalf("trade desktop token = %d", c)
	}
	_, web, _ := o.login("web-jenis@himasif.test", "kata-sandi-anggota")
	if c, _, _ := raw(t, o.url, "POST", "/api/auth/web-session", "", withBearer(web.Token, map[string]string{"Origin": webOrigin}), nil); c != 403 {
		t.Fatalf("trade without the app's header = %d", c)
	}
	if c, _, _ := raw(t, o.url, "POST", "/api/auth/web-session", "", withBearer(web.Token, map[string]string{"Origin": "https://jahat.example", "X-Space-Request": "1"}), nil); c != 403 {
		t.Fatalf("trade from another origin = %d", c)
	}
	c, h, _ := raw(t, o.url, "POST", "/api/auth/web-session", "", withBearer(web.Token, app), nil)
	if ck := cookieOf(h, "space_session"); c != 204 || ck == nil || ck.Value != web.Token || !ck.HttpOnly {
		t.Fatalf("trade = %d %+v", c, ck)
	}
	// The app's own login, from this origin, sets the cookie too; a
	// login without the page's Origin (a tool) does not.
	code, h, _ := raw(t, o.url, "POST", "/api/auth/login", "", map[string]string{"Origin": webOrigin}, api.LoginRequest{Email: "web-jenis@himasif.test", Password: "kata-sandi-anggota", Client: "web"})
	if code != 200 || cookieOf(h, "space_session") == nil {
		t.Fatalf("api login with origin = %d %v", code, h["Set-Cookie"])
	}
	code, h, _ = raw(t, o.url, "POST", "/api/auth/login", "", nil, api.LoginRequest{Email: "web-jenis@himasif.test", Password: "kata-sandi-anggota", Client: "web"})
	if code != 200 || cookieOf(h, "space_session") != nil {
		t.Fatalf("api login without origin = %d %v", code, h["Set-Cookie"])
	}
}

// A cookie session is extended as it is used, the server's expiry and the
// cookie's together.
func TestWebSessionExtendedWhenUsed(t *testing.T) {
	o := newOrg(t)
	o.kadiv("mediatek", "web-panjang@himasif.test")
	start := time.Now()
	o.srv.now = func() time.Time { return start }
	b := newBrowser(t, o.url)
	_, h := signInPage(t, b, "web-panjang@himasif.test", "kata-sandi-anggota", "")
	tok := cookieOf(h, "space_session").Value
	expiry := func() time.Time {
		var e time.Time
		if err := o.st.DB().QueryRow(context.Background(), `select expires_at from sessions where client='web' and user_id=(select id from users where email='web-panjang@himasif.test') order by created_at desc limit 1`).Scan(&e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	first := expiry()
	// Used soon after: not extended yet (at most once per quarter of the
	// lifetime, here one hour).
	o.srv.now = func() time.Time { return start.Add(5 * time.Minute) }
	if c, h, _ := raw(t, o.url, "GET", "/api/me", tok, nil, nil); c != 200 || cookieOf(h, "space_session") != nil {
		t.Fatalf("early use = %d %v", c, h["Set-Cookie"])
	}
	later := start.Add(40 * time.Minute)
	o.srv.now = func() time.Time { return later }
	c, h, _ := raw(t, o.url, "GET", "/api/me", tok, nil, nil)
	ck := cookieOf(h, "space_session")
	if c != 200 || ck == nil || ck.Value != tok || ck.MaxAge < 3500 {
		t.Fatalf("later use = %d %+v", c, ck)
	}
	if got := expiry(); !got.After(first.Add(30*time.Minute)) || got.After(later.Add(time.Hour+time.Second)) {
		t.Fatalf("expiry %v → %v", first, got)
	}
}

// On https the cookie is __Host- prefixed and Secure.
func TestWebSessionCookieSecureOnHTTPS(t *testing.T) {
	s := &Server{cfg: config.Config{PublicURL: "https://space.example", SessionTTL: 720 * time.Hour}, now: time.Now}
	w := httptest.NewRecorder()
	s.setWebSession(w, strings.Repeat("a", 43), time.Now().Add(720*time.Hour))
	ck := cookieOf(w.Header(), "__Host-space_session")
	if ck == nil || !ck.Secure || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode || ck.Path != "/" || ck.Domain != "" || ck.MaxAge < 2591990 {
		t.Fatalf("https cookie %+v", w.Header()["Set-Cookie"])
	}
	r := httptest.NewRequest("POST", "https://space.example/api/x", nil)
	r.Header.Set("Origin", "https://space.example")
	if s.cookieRequestAllowed(r) {
		t.Fatal("a change without the app's header passed")
	}
	r.Header.Set("X-Space-Request", "1")
	if !s.cookieRequestAllowed(r) {
		t.Fatal("the app's change was refused")
	}
	r.Header.Set("Origin", "https://space.example.jahat.example")
	if s.cookieRequestAllowed(r) {
		t.Fatal("a look-alike origin passed")
	}
}
