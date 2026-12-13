package server

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/changelog"
)

// The public site of Space: the landing page at "/" for a browser that is
// not signed in, and the docs at /docs (#136). Their look is option D of
// canvas 463fe0064280 with the owner's edits (#138): the app drawn in
// HTML and CSS with sample data, the floating nav with Ace in it, the
// real logos, footer F1. Both are pages of the server, like /developers:
// plain HTML from embedded files, one script, no wasm. In the docs the
// script fetches another page behind a skeleton instead of reloading.
//
// "/" decides on the server, from the web's session cookie (#124): a
// session in force gets the web app exactly as before, anything else the
// landing. No hint cookie: the session cookie already says it, and a
// signed-in member never sees the landing, not even for a frame.
//
// What the server cannot see is the URL's fragment. Links into the app
// keep their page there ("/#/tugas/…" from /t/…, "/#/undangan?token=…"
// from an invitation email), and some of them are for people not signed
// in yet (invitations, password recovery). The landing's script, run in
// <head> before anything is drawn, sends such a visit to /app, the same
// web app at a path of its own, which carries on as "/" always did.

//go:embed site
var siteFiles embed.FS

// siteDoc is one article of the docs, from site/docs/NN-slug.html: a
// header between --- lines (title, summary, group, roles, keywords) and
// the article's HTML.
type siteDoc struct {
	Slug, Title, Summary, Group, Keywords string
	File                                  string // in site/docs, for "Ubah di GitHub"
	Roles                                 []string
	Body                                  template.HTML
	Heads                                 []siteHead
	Prev, Next                            *siteDoc
}

type siteHead struct{ ID, Title string }

// siteGroup is a heading of the docs' sidebar and its articles.
type siteGroup struct {
	Name string
	Docs []*siteDoc
}

// siteGroups is the order of the sidebar.
var siteGroupNames = []string{"Mulai", "Panduan per peran", "Fitur", "Hubungkan AI", "Bantuan"}

var (
	siteDocs    []*siteDoc
	siteDocBy   = map[string]*siteDoc{}
	siteGroups  []siteGroup
	siteAssets  = map[string]siteAsset{}
	siteTmpl    *template.Template
	siteHeadsRe = regexp.MustCompile(`<h2 id="([^"]+)">(.*?)</h2>`)
	siteTagRe   = regexp.MustCompile(`<[^>]+>`)
)

// siteModTime is when the site's files changed: when the server started.
var siteModTime = time.Now()

// siteAsset is a file served under /situs/: its bytes and a version of
// its content for the address, so it can be kept by browsers for good.
type siteAsset struct {
	body    []byte
	version string
}

func init() {
	if err := loadSite(); err != nil {
		panic("site: " + err.Error())
	}
}

func loadSite() error {
	assets, _ := fs.Sub(siteFiles, "site/situs")
	err := fs.WalkDir(assets, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(assets, p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		siteAssets[p] = siteAsset{body: b, version: hex.EncodeToString(sum[:6])}
		return nil
	})
	if err != nil {
		return err
	}
	entries, err := fs.ReadDir(siteFiles, "site/docs")
	if err != nil {
		return err
	}
	for _, e := range entries {
		b, err := fs.ReadFile(siteFiles, "site/docs/"+e.Name())
		if err != nil {
			return err
		}
		src := string(b)
		// /docs/baru's releases are written from internal/changelog.
		src = strings.Replace(src, "<!-- rilis -->", siteReleasesHTML(), 1)
		d, err := parseSiteDoc(e.Name(), src)
		if err != nil {
			return fmt.Errorf("%s: %w", e.Name(), err)
		}
		siteDocs = append(siteDocs, d)
		siteDocBy[d.Slug] = d
	}
	// Files are numbered in the order of the sidebar.
	sort.SliceStable(siteDocs, func(i, j int) bool { return siteGroupIndex(siteDocs[i].Group) < siteGroupIndex(siteDocs[j].Group) })
	for i, d := range siteDocs {
		if i > 0 {
			d.Prev = siteDocs[i-1]
		}
		if i+1 < len(siteDocs) {
			d.Next = siteDocs[i+1]
		}
	}
	for _, name := range siteGroupNames {
		g := siteGroup{Name: name}
		for _, d := range siteDocs {
			if d.Group == name {
				g.Docs = append(g.Docs, d)
			}
		}
		siteGroups = append(siteGroups, g)
	}
	siteTmpl, err = template.New("site").Funcs(template.FuncMap{
		"asset":    siteAssetURL,
		"roleName": func(slug string) string { return siteRoleNames[slug] },
		"has": func(list []string, v string) bool {
			for _, x := range list {
				if x == v {
					return true
				}
			}
			return false
		},
	}).ParseFS(siteFiles, "site/*.tmpl")
	return err
}

func siteGroupIndex(name string) int {
	for i, g := range siteGroupNames {
		if g == name {
			return i
		}
	}
	return len(siteGroupNames)
}

// parseSiteDoc reads one article file.
func parseSiteDoc(file, src string) (*siteDoc, error) {
	slug := strings.TrimSuffix(file, ".html")
	if i := strings.IndexByte(slug, '-'); i > 0 {
		if _, err := strconv.Atoi(slug[:i]); err == nil {
			slug = slug[i+1:]
		}
	}
	rest, ok := strings.CutPrefix(src, "---\n")
	if !ok {
		return nil, fmt.Errorf("no header")
	}
	head, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return nil, fmt.Errorf("header not closed")
	}
	d := &siteDoc{Slug: slug, File: file, Body: template.HTML(strings.TrimSpace(body))}
	for _, line := range strings.Split(head, "\n") {
		k, v, _ := strings.Cut(line, ":")
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "title":
			d.Title = v
		case "summary":
			d.Summary = v
		case "group":
			d.Group = v
		case "roles":
			d.Roles = strings.Fields(v)
		case "keywords":
			d.Keywords = v
		}
	}
	if d.Title == "" || d.Summary == "" || siteGroupIndex(d.Group) == len(siteGroupNames) {
		return nil, fmt.Errorf("title, summary and a known group are needed")
	}
	for _, m := range siteHeadsRe.FindAllStringSubmatch(body, -1) {
		d.Heads = append(d.Heads, siteHead{ID: m[1], Title: strings.TrimSpace(siteTagRe.ReplaceAllString(m[2], ""))})
	}
	return d, nil
}

// siteAssetURL is the address of a file of the site, with its version.
func siteAssetURL(name string) string {
	a, ok := siteAssets[name]
	if !ok {
		panic("site: no asset " + name)
	}
	return "/situs/" + name + "?v=" + a.version
}

// siteView is what the site's templates are given.
type siteView struct {
	Origin    string
	Path      string // of the page, for its canonical address
	Title     string
	Desc      string
	Index     bool // may search engines index it
	Page      string
	Doc       *siteDoc
	Docs      []*siteDoc
	Groups    []siteGroup
	Changes   []siteRelease
	Latest    siteRelease // the newest release out, for the footer
	Search    string      // Ctrl K's items, JSON
	DocsIndex bool
}

// siteRoleNames are the roles a doc is for, as its header names them.
var siteRoleNames = map[string]string{"anggota": "Anggota", "kadiv": "Kadiv dan 45", "pendamping": "Pendamping", "bph": "BPH"}

type siteRelease struct {
	Version, Date string
	Notes         []string
}

// siteUpcoming is "Nanti" and "Segera" of "Yang baru": what is planned,
// and what is about to ship, written by hand. The releases after them
// come from internal/changelog, so they follow every release by
// themselves.
var siteUpcoming = []siteRelease{
	{"Nanti", "Dalam rencana", []string{
		"Aplikasi HP untuk Android dan iPhone",
		"Aplikasi untuk Mac dan Linux",
		"Pembaruan untuk setiap Space divisi",
	}},
	{"Segera", "Hampir rilis", []string{
		"Installer Windows baru bergaya Sarang",
	}},
}

// siteReleasesShown is how many releases the landing lists after them.
const siteReleasesShown = 3

// siteReleases is every release of internal/changelog, newest first, as
// the site writes it.
var siteReleases = func() []siteRelease {
	var out []siteRelease
	for _, n := range changelog.All {
		out = append(out, siteRelease{n.Version, n.ShortDate(), n.Notes})
	}
	return out
}()

// siteChanges is "Yang baru" of the landing: what is coming, then the
// newest releases.
var siteChanges = append(slices.Clone(siteUpcoming), siteReleases[:min(siteReleasesShown, len(siteReleases))]...)

// siteReleasesHTML is the body of /docs/baru below its header: what is
// coming, then every release since 1.0.0, from the same lists.
func siteReleasesHTML() string {
	var b strings.Builder
	write := func(id, title, small string, notes []string) {
		fmt.Fprintf(&b, "<h2 id=%q>%s <small style=\"font-weight:400;color:var(--mu)\">· %s</small></h2>\n<ul>\n",
			id, template.HTMLEscapeString(title), template.HTMLEscapeString(small))
		for _, n := range notes {
			fmt.Fprintf(&b, "<li>%s</li>\n", template.HTMLEscapeString(n))
		}
		b.WriteString("</ul>\n")
	}
	for _, r := range siteUpcoming {
		if r.Version == "Segera" {
			write("segera", r.Version, r.Date, r.Notes)
		}
	}
	for _, r := range siteReleases {
		if r.Version < "1." {
			continue // before 1.0.0, the pilot's versions
		}
		write("v"+strings.ReplaceAll(r.Version, ".", "-"), r.Version, r.Date, r.Notes)
	}
	return b.String()
}

// siteIndexable reports whether search engines may index this instance's
// site (SPACE_SITE_INDEX; on by default in production only).
func (s *Server) siteIndexable() bool { return s.cfg.SiteIndex }

func (s *Server) siteView(path, title, desc string, doc *siteDoc) siteView {
	v := siteView{Origin: s.origin(), Path: path, Title: title, Desc: desc, Index: s.siteIndexable(),
		Doc: doc, Docs: siteDocs, Groups: siteGroups, Changes: siteChanges, Search: siteSearch(doc)}
	for _, r := range siteChanges {
		if r.Version != "" && r.Version[0] >= '0' && r.Version[0] <= '9' {
			v.Latest = r
			break
		}
	}
	return v
}

// siteSearchItem is one line of Ctrl K: a page of the docs, or a part
// of the page being read.
type siteSearchItem struct {
	Title string `json:"t"`
	Group string `json:"g"`
	Href  string `json:"h"`
	Words string `json:"k,omitempty"`
}

// siteSearch is what Ctrl K searches on a page: the docs, and first the
// parts of doc when there is one.
func siteSearch(doc *siteDoc) string {
	var items []siteSearchItem
	if doc != nil {
		for _, h := range doc.Heads {
			items = append(items, siteSearchItem{h.Title, "Di halaman ini", "#" + h.ID, ""})
		}
	}
	for _, d := range siteDocs {
		items = append(items, siteSearchItem{d.Title, d.Group, "/docs/" + d.Slug, d.Keywords + " " + d.Summary})
	}
	b, _ := json.Marshal(items)
	return string(b)
}

// siteCSP is the landing's and the docs' policy. Cloudflare Web Analytics
// injects its beacon into these pages at the edge: the script comes from
// static.cloudflareinsights.com and reports to cloudflareinsights.com (or
// /cdn-cgi/rum on this origin, which 'self' covers). Those two hosts are
// the only ones besides 'self' (owner's decision, 13 Dec 2026).
const siteCSP = "default-src 'none'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; font-src 'self'; " +
	"script-src 'self' https://static.cloudflareinsights.com; connect-src 'self' https://cloudflareinsights.com; " +
	"form-action 'none'; frame-ancestors 'none'; base-uri 'none'"

// renderSite writes one of the site's pages.
func (s *Server) renderSite(w http.ResponseWriter, r *http.Request, status int, name string, v siteView) {
	var buf bytes.Buffer
	if err := siteTmpl.ExecuteTemplate(&buf, name, v); err != nil {
		s.internal(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Security-Policy", siteCSP)
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	if !v.Index {
		h.Set("X-Robots-Tag", "noindex")
	}
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		w.Write(buf.Bytes())
	}
}

// home answers "/": the web app for a browser signed in to it, as
// always; the landing page for anyone else. ?akun= (the sign-in page's
// "Lupa kata sandi?" and "Buka tautan dari email") is the app's too.
func (s *Server) home(app http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Cookie")
		if app != nil && (s.signedInWeb(r) || r.URL.Query().Has("akun")) {
			w.Header().Set("X-Robots-Tag", "noindex")
			app.ServeHTTP(w, r)
			return
		}
		if _, ok := s.webSessionToken(r); ok {
			s.clearWebSession(w) // revoked or expired: forget it
		}
		v := s.siteView("/", "Space — Ruang Kerja HIMASIF",
			"Tugas, rapat, notulen, dan Pengingat BPH dan semua divisi HIMASIF di satu tempat. Setiap tugas punya hasil yang diharapkan, satu PJ utama, dan tenggat. Untuk Windows, web, dan HP.", nil)
		v.Page = "landing"
		s.renderSite(w, r, http.StatusOK, "landing", v)
	}
}

// appPage answers /app: the web app at a path of its own, signed in or
// not, for the links the landing's script hands on.
func appPage(app http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex")
		r = r.Clone(r.Context())
		r.URL.Path = "/"
		app.ServeHTTP(w, r)
	}
}

// docsPage answers /docs and /docs/{slug}.
func (s *Server) docsPage(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if slug == "" {
		v := s.siteView("/docs", "Docs · Space HIMASIF", "Panduan memakai Space: mulai, panduan per peran (anggota, kadiv, pendamping, BPH), fitur, Hubungkan AI, dan pertanyaan umum.", nil)
		v.DocsIndex = true
		s.renderSite(w, r, http.StatusOK, "docs", v)
		return
	}
	d, ok := siteDocBy[slug]
	if !ok {
		v := s.siteView(r.URL.Path, "Tidak ditemukan · Docs Space", "Halaman docs ini tidak ada.", nil)
		v.Index = false
		v.DocsIndex = true
		v.Page = "404"
		s.renderSite(w, r, http.StatusNotFound, "docs", v)
		return
	}
	v := s.siteView("/docs/"+d.Slug, d.Title+" · Docs Space HIMASIF", d.Summary, d)
	s.renderSite(w, r, http.StatusOK, "docs", v)
}

// siteAsset answers /situs/{file...}: the site's CSS, script and images.
func serveSiteAsset(w http.ResponseWriter, r *http.Request) {
	name := path.Clean(r.PathValue("file"))
	a, ok := siteAssets[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	if r.URL.Query().Get("v") == a.version {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "public, max-age=3600")
	}
	h.Set("ETag", `"`+a.version+`"`)
	switch path.Ext(name) {
	case ".css":
		h.Set("Content-Type", "text/css; charset=utf-8")
	case ".js":
		h.Set("Content-Type", "text/javascript; charset=utf-8")
	case ".webp":
		h.Set("Content-Type", "image/webp")
	case ".png":
		h.Set("Content-Type", "image/png")
	case ".svg":
		h.Set("Content-Type", "image/svg+xml")
	}
	http.ServeContent(w, r, "", siteModTime, bytes.NewReader(a.body))
}

// robotsTxt lets search engines read the landing, the docs and the
// developer pages, and nothing of the app.
func (s *Server) robotsTxt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if !s.siteIndexable() {
		fmt.Fprint(w, "User-agent: *\nDisallow: /\n")
		return
	}
	fmt.Fprintf(w, "User-agent: *\nAllow: /$\nAllow: /docs\nAllow: /developers\nAllow: /llms.txt\nAllow: /situs/\nAllow: /halaman/font/\nAllow: /halaman/ikon/\nAllow: /favicon.ico\nAllow: /apple-touch-icon.png\nAllow: /unduh/windows\nDisallow: /\n\nSitemap: %s/sitemap.xml\n", s.origin())
}

// sitemapXML lists the pages robots.txt opens.
func (s *Server) sitemapXML(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if !s.siteIndexable() {
		http.NotFound(w, r)
		return
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, p := range append([]string{"/", "/docs", "/developers"}, docPaths()...) {
		fmt.Fprintf(&b, "<url><loc>%s%s</loc></url>\n", template.HTMLEscapeString(s.origin()), p)
	}
	b.WriteString("</urlset>\n")
	w.Write([]byte(b.String()))
}

func docPaths() []string {
	out := make([]string, 0, len(siteDocs))
	for _, d := range siteDocs {
		out = append(out, "/docs/"+d.Slug)
	}
	return out
}

// siteRoutes registers the site; app is the web app, nil without one.
func (s *Server) siteRoutes(mux *http.ServeMux, app http.Handler) {
	mux.HandleFunc("GET /{$}", s.home(app))
	if app != nil {
		mux.HandleFunc("GET /app", appPage(app))
	}
	mux.HandleFunc("GET /docs", s.docsPage)
	mux.HandleFunc("GET /docs/{$}", s.docsPage)
	mux.HandleFunc("GET /docs/{slug}", s.docsPage)
	mux.HandleFunc("GET /situs/{file...}", serveSiteAsset)
	mux.HandleFunc("GET /robots.txt", s.robotsTxt)
	mux.HandleFunc("GET /sitemap.xml", s.sitemapXML)
}
