package server

import (
	"encoding/json"
	"html"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/changelog"
	"github.com/himasifunej/himasif-space/internal/config"
)

const testAppPage = "<!doctype html><title>Space app</title>"

// siteServer is a server without a database, for what the site shows a
// browser that is not signed in.
func siteServer(t *testing.T, index bool) http.Handler {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte(testAppPage), 0o644)
	cfg := config.Config{Env: "production", SessionTTL: time.Hour, WebDir: dir, PublicURL: "https://space.test", SiteIndex: index}
	return New(cfg, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
}

func siteGet(h http.Handler, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// The docs are well formed: every article has a known group and a slug of
// its own, every link to /docs/… names an article (and its section), and
// every picture and script the pages ask for is there.
func TestSiteContent(t *testing.T) {
	if len(siteDocs) < 20 {
		t.Fatalf("%d articles", len(siteDocs))
	}
	for _, want := range []string{"mulai", "pasang", "anggota", "kadiv", "pendamping", "bph", "ai", "faq", "baru", "medhum"} {
		if siteDocBy[want] == nil {
			t.Errorf("no article %q", want)
		}
	}
	h := siteServer(t, true)
	link := regexp.MustCompile(`href="(/[^"]*)"`)
	src := regexp.MustCompile(`src="(/situs/[^"?]+)`)
	pages := append([]string{"/", "/docs"}, docPaths()...)
	for _, p := range pages {
		rec := siteGet(h, p)
		if rec.Code != 200 {
			t.Errorf("%s = %d", p, rec.Code)
			continue
		}
		body := rec.Body.String()
		for _, m := range link.FindAllStringSubmatch(body, -1) {
			target := m[1]
			path, frag, _ := strings.Cut(target, "#")
			path, _, _ = strings.Cut(path, "?")
			if slug, ok := strings.CutPrefix(path, "/docs/"); ok {
				d := siteDocBy[slug]
				if d == nil {
					t.Errorf("%s links to %s: no such article", p, target)
					continue
				}
				if frag != "" && !strings.Contains(string(d.Body), `id="`+frag+`"`) {
					t.Errorf("%s links to %s: no such section", p, target)
				}
			}
			if strings.HasPrefix(path, "/situs/") && siteGet(h, path).Code != 200 {
				t.Errorf("%s links to missing %s", p, target)
			}
		}
		for _, m := range src.FindAllStringSubmatch(body, -1) {
			if siteGet(h, m[1]).Code != 200 {
				t.Errorf("%s shows missing %s", p, m[1])
			}
		}
	}
}

// "Yang baru" follows internal/changelog by itself (the owner's 1.1.1
// report: the landing still said "Segera" with 1.1's features, and 1.0.7
// on top): after Nanti and Segera, the three newest releases with their
// notes, and /docs/baru every release since 1.0.0.
func TestSiteReleasesFollowChangelog(t *testing.T) {
	h := siteServer(t, true)
	body := siteGet(h, "/").Body.String()
	_, rest, ok := strings.Cut(body, `id="baru"`)
	if !ok {
		t.Fatal("no Yang baru")
	}
	section, _, _ := strings.Cut(rest, "</section>")
	got := regexp.MustCompile(`<div><b>([^<]+)</b><small>([^<]+)</small></div>`).FindAllStringSubmatch(section, -1)
	var versions []string
	for _, m := range got {
		versions = append(versions, m[1]+" · "+m[2])
	}
	want := []string{"Nanti · Dalam rencana", "Segera · Hampir rilis"}
	for _, n := range changelog.All[:3] {
		want = append(want, n.Version+" · "+n.ShortDate())
	}
	if !slices.Equal(versions, want) {
		t.Fatalf("Yang baru = %q, want %q", versions, want)
	}
	if strings.Contains(section, "Hubungkan AI: pilih AI-mu") {
		t.Error("Segera still lists 1.1's features")
	}
	for _, n := range changelog.All[:3] {
		for _, note := range n.Notes {
			if !strings.Contains(section, html.EscapeString(note)) {
				t.Errorf("Yang baru lacks %s: %q", n.Version, note)
			}
		}
	}
	if n, _ := changelog.For("1.1.0"); n.ShortDate() != "13 Des 2026" || !strings.Contains(section, "<b>1.1.0</b><small>13 Des 2026</small>") {
		t.Errorf("1.1.0 = %+v", n)
	}

	docs := siteGet(h, "/docs/baru").Body.String()
	for _, n := range changelog.All {
		id := `id="v` + strings.ReplaceAll(n.Version, ".", "-") + `"`
		if strings.HasPrefix(n.Version, "0.") {
			if strings.Contains(docs, id) {
				t.Errorf("/docs/baru lists the pilot's %s", n.Version)
			}
			continue
		}
		if !strings.Contains(docs, id) || !strings.Contains(docs, n.ShortDate()) {
			t.Errorf("/docs/baru lacks %s", n.Version)
		}
	}
	if !strings.Contains(docs, `id="segera"`) || strings.Contains(docs, "Belum dirilis") || strings.Contains(docs, "<!-- rilis -->") {
		t.Error("/docs/baru: Segera from siteUpcoming, no Belum dirilis, no placeholder")
	}
}

// The landing and the docs allow Cloudflare Web Analytics' beacon and
// nothing else besides themselves: its script host in script-src, its
// report host in connect-src, every other directive as strict as before.
func TestSiteCSPAllowsCloudflareBeaconOnly(t *testing.T) {
	h := siteServer(t, true)
	want := map[string]string{
		"default-src":     "'none'",
		"img-src":         "'self' data:",
		"style-src":       "'self' 'unsafe-inline'",
		"font-src":        "'self'",
		"script-src":      "'self' https://static.cloudflareinsights.com",
		"connect-src":     "'self' https://cloudflareinsights.com",
		"form-action":     "'none'",
		"frame-ancestors": "'none'",
		"base-uri":        "'none'",
	}
	for _, path := range []string{"/", "/docs", "/docs/ai", "/docs/anggota"} {
		rec := siteGet(h, path)
		if rec.Code != 200 {
			t.Fatalf("%s = %d", path, rec.Code)
		}
		got := map[string]string{}
		for _, d := range strings.Split(rec.Header().Get("Content-Security-Policy"), ";") {
			name, value, _ := strings.Cut(strings.TrimSpace(d), " ")
			if name != "" {
				got[name] = value
			}
		}
		if len(got) != len(want) {
			t.Errorf("%s: directives %v, want %v", path, got, want)
		}
		for name, value := range want {
			if got[name] != value {
				t.Errorf("%s: %s = %q, want %q", path, name, got[name], value)
			}
		}
	}
	// The sign-in page keeps its own policy, with no third-party script.
	if csp := siteGet(h, "/masuk").Header().Get("Content-Security-Policy"); strings.Contains(csp, "cloudflareinsights") {
		t.Errorf("/masuk CSP %q", csp)
	}
}

// /developers allows the same beacon and nothing else: no script of its
// own, no image or font from anywhere (owner, 13 Dec 2026). /masuk, which
// /app shows before signing in, stays without it.
func TestDevelopersCSPAllowsCloudflareBeaconOnly(t *testing.T) {
	h := siteServer(t, true)
	got := map[string]string{}
	rec := siteGet(h, "/developers")
	for _, d := range strings.Split(rec.Header().Get("Content-Security-Policy"), ";") {
		name, value, _ := strings.Cut(strings.TrimSpace(d), " ")
		if name != "" {
			got[name] = value
		}
	}
	want := map[string]string{
		"default-src":     "'none'",
		"style-src":       "'unsafe-inline'",
		"script-src":      "https://static.cloudflareinsights.com",
		"connect-src":     "'self' https://cloudflareinsights.com",
		"base-uri":        "'none'",
		"form-action":     "'none'",
		"frame-ancestors": "'none'",
	}
	if rec.Code != 200 || !maps.Equal(got, want) {
		t.Fatalf("/developers %d CSP %v, want %v", rec.Code, got, want)
	}
	for _, path := range []string{"/masuk", "/app"} {
		if csp := siteGet(h, path).Header().Get("Content-Security-Policy"); strings.Contains(csp, "cloudflareinsights") {
			t.Errorf("%s CSP %q", path, csp)
		}
	}
}

// "/" without a session is the landing page; the app's links and its
// own pages are untouched.
func TestSiteLandingSignedOut(t *testing.T) {
	h := siteServer(t, true)
	rec := siteGet(h, "/")
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, "Semua dalam satu ruang bersama.") {
		t.Fatalf("/ = %d %.200s", rec.Code, body)
	}
	hd := rec.Header()
	if !strings.Contains(hd.Get("Vary"), "Cookie") || hd.Get("Cache-Control") != "no-cache" || hd.Get("X-Robots-Tag") != "" {
		t.Errorf("/ headers: vary %q cache %q robots %q", hd.Get("Vary"), hd.Get("Cache-Control"), hd.Get("X-Robots-Tag"))
	}
	if csp := hd.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || !strings.Contains(csp, "connect-src 'self'") || strings.Contains(csp, "unsafe-eval") {
		t.Errorf("CSP %q", csp)
	}
	for _, want := range []string{
		`<link rel="canonical" href="https://space.test/">`, `property="og:image" content="https://space.test/situs/og.png"`,
		`<meta name="description"`, `href="/unduh/windows"`, `href="/masuk"`, `id="pasang-hp"`, `href="/docs/anggota"`, `href="/docs/bph"`,
		// The owner's edits on canvas 463fe0064280 (#138).
		"BPH dan kelima divisi HIMASIF", `<b data-count="5">5</b><span>divisi, dan BPH juga punya Space sendiri</span>`,
		"Space dikembangkan oleh kepengurusan HIMASIF 2025/2026, Astra. Viva Viva Fortis!", "Lima divisi dan BPH, satu Space.",
		`<b>Nanti</b><small>Dalam rencana</small>`, `<small>Hampir rilis</small>`, `aria-label="Logo Space"`, `alt="Logo BPH HIMASIF"`,
		// Footer F1, the nav's Ace, Ctrl K.
		"Space siap untuk divisimu.", "Versi " + changelog.All[0].Version + " · " + changelog.All[0].ShortDate(), `id="ace-nav"`, `<div class="pal" id="pal" hidden data-items="[`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("landing lacks %s", want)
		}
	}
	// The real logos of HIMASIF and its divisions are the site's own files.
	for _, name := range []string{"himasif", "humas", "kaderisasi", "litbang", "mediatek", "psdm"} {
		src := siteAssetURL("img/logo-" + name + ".webp")
		if !strings.Contains(body, `src="`+src+`"`) {
			t.Errorf("landing lacks the %s logo", name)
		}
		if rec := siteGet(h, src); rec.Code != 200 || rec.Header().Get("Content-Type") != "image/webp" || rec.Body.Len() > 16<<10 {
			t.Errorf("%s = %d %q, %d bytes", src, rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
		}
	}
	// The page stays light: no screenshots, the app is drawn in HTML.
	if strings.Contains(body, "img/untukku") || len(body) > 96<<10 {
		t.Errorf("landing is %d bytes", len(body))
	}
	// A cookie that holds no session gets the landing too, and is
	// forgotten. (A real session is TestSiteHomeSignedIn's, with a DB.)
	rec = siteGet(h, "/", &http.Cookie{Name: "__Host-space_session", Value: ""})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Semua dalam satu ruang") {
		t.Errorf("/ with an empty cookie = %d", rec.Code)
	}
	// The sign-in page's "Lupa kata sandi?" and "Buka tautan dari email"
	// (/?akun=…) and /app are the web app.
	for _, p := range []string{"/?akun=lupa", "/?akun=tautan", "/app", "/app?akun=lupa", "/semua/yang/lain"} {
		rec := siteGet(h, p)
		if rec.Code != 200 || rec.Body.String() != testAppPage || rec.Header().Get("X-Robots-Tag") != "noindex" {
			t.Errorf("%s = %d robots %q %.80s", p, rec.Code, rec.Header().Get("X-Robots-Tag"), rec.Body.String())
		}
	}
	// Card links still go to the app's page in the fragment, which the
	// landing's script hands to /app.
	if rec := siteGet(h, "/t/0193f3c2-7a6d-7c39-9d11-1f0a5c2b8e01"); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/#/tugas/0193f3c2-7a6d-7c39-9d11-1f0a5c2b8e01" {
		t.Errorf("/t/ = %d %s", rec.Code, rec.Header().Get("Location"))
	}
	js := siteGet(h, "/situs/space.js").Body.String()
	for _, want := range []string{`l.replace("/app" + l.search + l.hash)`, `(display-mode: standalone)`, `l.replace("/masuk")`} {
		if !strings.Contains(js, want) {
			t.Errorf("space.js lacks %s", want)
		}
	}
	if !strings.Contains(body, `<script src="/situs/space.js?v=`) || strings.Index(body, "space.js") > strings.Index(body, "</head>") {
		t.Error("the landing's script is not loaded in <head>")
	}
}

func TestSiteDocs(t *testing.T) {
	h := siteServer(t, true)
	for path, want := range map[string]string{
		"/docs": "Docs Space", "/docs/": "Docs Space", "/docs/ai": "Sambungkan dalam 4 langkah", "/docs/medhum": "Medhum bukan divisi",
	} {
		rec := siteGet(h, path)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s = %d, want %q", path, rec.Code, want)
		}
		if !strings.Contains(rec.Body.String(), `<div class="pal" id="pal"`) {
			t.Errorf("%s has no palette", path)
		}
	}
	ai := siteGet(h, "/docs/ai").Body.String()
	// The page's parts lead Ctrl K, then every page of the docs.
	m := regexp.MustCompile(`data-items="([^"]*)"`).FindStringSubmatch(ai)
	var items []siteSearchItem
	if m == nil || json.Unmarshal([]byte(html.UnescapeString(m[1])), &items) != nil || len(items) != len(siteDocBy["ai"].Heads)+len(siteDocs) ||
		items[0].Href != "#apa" || items[len(items)-1].Href != "/docs/baru" {
		t.Errorf("/docs/ai's Ctrl K items: %v", items)
	}
	// A page fetched by the script has what it swaps in: the article, the
	// TOC, the side list; the skeleton stands in meanwhile.
	for _, want := range []string{`<div class="dskel" id="dskel"`, `<div class="dcontent">`, `<aside class="dtoc`, `<div class="ddm mtoc"`, `<span class="dbar-t">Hubungkan AI</span>`,
		`<span class="chip">Kadiv dan 45</span>`, `blob/dev/internal/server/site/docs/50-ai.html`, `id="dlg"`} {
		if !strings.Contains(ai, want) {
			t.Errorf("/docs/ai lacks %s", want)
		}
	}
	for _, want := range []string{"Izinkan", "tanpa key", "AI-ku tidak mendukung Izinkan", "Jangan kirim key lewat chat", `href="/developers"`, `href="/llms.txt"`, `href="/developers/openapi.json"`, `aria-current="page">Hubungkan AI</a>`} {
		if !strings.Contains(ai, want) {
			t.Errorf("/docs/ai lacks %s", want)
		}
	}
	rec := siteGet(h, "/docs/tidak-ada")
	if rec.Code != 404 || rec.Header().Get("X-Robots-Tag") != "noindex" || !strings.Contains(rec.Body.String(), "Halaman ini tidak ada") {
		t.Errorf("/docs/tidak-ada = %d %q", rec.Code, rec.Header().Get("X-Robots-Tag"))
	}
	// The developer pages are as they were.
	if rec := siteGet(h, "/developers"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "/mcp") {
		t.Errorf("/developers = %d", rec.Code)
	}
}

func TestSiteSEOFiles(t *testing.T) {
	h := siteServer(t, true)
	robots := siteGet(h, "/robots.txt").Body.String()
	for _, want := range []string{"Allow: /$", "Allow: /docs", "Disallow: /\n", "Sitemap: https://space.test/sitemap.xml"} {
		if !strings.Contains(robots, want) {
			t.Errorf("robots.txt lacks %q:\n%s", want, robots)
		}
	}
	sm := siteGet(h, "/sitemap.xml")
	if sm.Code != 200 || !strings.Contains(sm.Body.String(), "<loc>https://space.test/</loc>") || !strings.Contains(sm.Body.String(), "<loc>https://space.test/docs/ai</loc>") || strings.Contains(sm.Body.String(), "space.test/masuk<") {
		t.Errorf("sitemap = %d\n%s", sm.Code, sm.Body.String())
	}
	css := siteGet(h, siteAssetURL("space.css"))
	if css.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" || css.Header().Get("Content-Type") != "text/css; charset=utf-8" {
		t.Errorf("css headers %v", css.Header())
	}
	if siteGet(h, "/situs/space.css").Header().Get("Cache-Control") != "public, max-age=3600" {
		t.Error("unversioned asset kept for good")
	}
	if siteGet(h, "/situs/tidak-ada.css").Code != 404 || siteGet(h, "/situs/").Code != 404 {
		t.Error("a file the site does not have")
	}

	// A test instance (SPACE_SITE_INDEX=false) keeps search engines out.
	h = siteServer(t, false)
	if r := siteGet(h, "/robots.txt").Body.String(); r != "User-agent: *\nDisallow: /\n" {
		t.Errorf("robots.txt of a test instance:\n%s", r)
	}
	if siteGet(h, "/sitemap.xml").Code != 404 {
		t.Error("sitemap of a test instance")
	}
	rec := siteGet(h, "/")
	if rec.Header().Get("X-Robots-Tag") != "noindex" || !strings.Contains(rec.Body.String(), `<meta name="robots" content="noindex">`) || strings.Contains(rec.Body.String(), `rel="canonical"`) {
		t.Errorf("landing of a test instance: robots %q", rec.Header().Get("X-Robots-Tag"))
	}
}

func TestSiteIndexConfig(t *testing.T) {
	for _, c := range []struct {
		env, v string
		want   bool
	}{{"production", "", true}, {"development", "", false}, {"production", "false", false}, {"development", "true", true}} {
		t.Setenv("SPACE_ENV", c.env)
		t.Setenv("SPACE_SITE_INDEX", c.v)
		t.Setenv("SPACE_DATABASE_URL", "postgres://x@localhost/x")
		t.Setenv("SPACE_PUBLIC_URL", "https://space.test")
		cfg, _ := config.Load()
		if cfg.SiteIndex != c.want {
			t.Errorf("SPACE_ENV=%s SPACE_SITE_INDEX=%q: %v", c.env, c.v, cfg.SiteIndex)
		}
	}
}

// A browser signed in to the web app (its session cookie, #124) gets the
// app at "/", exactly as before; signed out, revoked or with a desktop
// session's token, the landing.
func TestSiteHomeSignedIn(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte(testAppPage), 0o644)
	e := newEnv(t, dir)
	code, web, _ := e.login(adminEmail, adminPassword)
	if code != 200 {
		t.Fatalf("login = %d", code)
	}
	c, h, body := raw(t, e.url, "GET", "/", web.Token, nil, nil)
	if c != 200 || string(body) != testAppPage || h.Get("X-Robots-Tag") != "noindex" || !strings.Contains(h.Get("Vary"), "Cookie") {
		t.Fatalf("signed in / = %d robots %q vary %q %.80s", c, h.Get("X-Robots-Tag"), h.Get("Vary"), body)
	}
	// Bookmarks with a query (the PWA's start_url is "./") too.
	if c, _, body := raw(t, e.url, "GET", "/?utm_source=pwa", web.Token, nil, nil); c != 200 || string(body) != testAppPage {
		t.Errorf("signed in /? = %d", c)
	}
	// A desktop session's token is not a web session.
	var desk struct {
		Token string `json:"token"`
	}
	e.call("POST", "/api/auth/login", "", api.LoginRequest{Email: adminEmail, Password: adminPassword, Client: "desktop"}, &desk)
	if _, _, body := raw(t, e.url, "GET", "/", desk.Token, nil, nil); !strings.Contains(string(body), "Semua dalam satu ruang") {
		t.Error("a desktop token opened the app at /")
	}
	// Signed out: the landing, and the cookie is forgotten.
	if c := e.call("POST", "/api/auth/logout", web.Token, nil, nil); c != http.StatusNoContent && c != 200 {
		t.Fatalf("logout = %d", c)
	}
	c, h, body = raw(t, e.url, "GET", "/", web.Token, nil, nil)
	if c != 200 || !strings.Contains(string(body), "Semua dalam satu ruang") {
		t.Fatalf("signed out / = %d %.80s", c, body)
	}
	if k := cookieOf(h, "space_session"); k == nil || k.MaxAge >= 0 {
		t.Errorf("revoked cookie kept: %v", k)
	}
	if c, _, body := raw(t, e.url, "GET", "/", "", nil, nil); c != 200 || !strings.Contains(string(body), "Semua dalam satu ruang") {
		t.Errorf("no cookie / = %d", c)
	}
}
