package server

import (
	"bytes"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
)

func render(t *testing.T, tpl *template.Template, v any) string {
	t.Helper()
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, v); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// The server's pages wear the app's look (#129): the Space mark and the
// honeycomb tile, no HIMASIF logo, no band image, no browser-blue links.
func assertSpaceLook(t *testing.T, name, page string) {
	t.Helper()
	if name != "back" && !strings.Contains(page, `stroke="#dfcba8"`) {
		t.Errorf("%s: no Space mark", name)
	}
	for _, want := range []string{"84px 144px", `class="island`, "/halaman/font/IBMPlexSans-Regular.woff2", "prefers-color-scheme:dark", `id="fail" role="alert"`} {
		if !strings.Contains(page, want) {
			t.Errorf("%s: missing %q", name, want)
		}
	}
	for _, bad := range []string{"himasif-mark.png", "band-sarang", "ace-eyes.png", "Ace: "} {
		if strings.Contains(page, bad) {
			t.Errorf("%s: still has %q", name, bad)
		}
	}
}

func TestLoginPageTemplate(t *testing.T) {
	page := render(t, loginPage, loginView{Island: "Hmm, belum bisa masuk.", Message: "Email atau kata sandi salah.", Email: "galen@contoh.id", Next: "/", CSRF: "c", Nonce: "n0"})
	assertSpaceLook(t, "masuk", page)
	for _, want := range []string{
		`<form method="post" action="/masuk" id="masuk"`, `name="email" type="email"`, `autocomplete="username"`,
		`name="password" type="password" autocomplete="current-password"`, `value="galen@contoh.id"`,
		`class="island bad"`, `role="alert"`, `<script nonce="n0">`, `data-busy="Memeriksa…"`, "Masuk ke Space",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("masuk: missing %q", want)
		}
	}
}

func TestOAuthPageTemplates(t *testing.T) {
	fit := []api.AIScopeFit{
		{Scope: api.ScopeRemindersRead, Label: "Membaca Pengingat pribadimu", Applies: true},
		{Scope: api.ScopeTasksRead, Label: "Membaca tugas divisi", Applies: true},
		{Scope: "monitor:read", Label: "Membaca ringkasan pemantauan", Reason: "Hanya untuk pemantau BPH"},
		{Scope: api.ScopeTasksWrite, Label: "Menyiapkan tugas baru", Applies: true},
		{Scope: api.ScopeRemindersWrite, Label: "Membuat Pengingat pribadi", Applies: true},
	}
	scopes, asked := oauthScopeViews(fit, oauthRequest{asked: true, scopes: []string{api.ScopeRemindersRead, api.ScopeTasksRead, api.ScopeRemindersWrite}})
	v := oauthView{View: "consent", ClientName: "Muse", RedirectHost: "muse.example", Verified: true, ClientHost: "muse.example", LogoURL: "/oauth/logo/muse.svg",
		UserName: "Galen Uji", UserEmail: "galen@contoh.id", Scopes: scopes, Asked: asked, CSRF: "c", Nonce: "n1",
		EmailOff: "<!--email_off-->", EmailOn: "<!--/email_off-->", Params: map[string]string{"client_id": "x"}}
	v.Groups, v.On, v.Fit = oauthGroupViews(v.Scopes, v.ClientName, v.ConfirmInSpace)
	v.PrepareChat, v.PrepareSpace = oauthPrepareChat, oauthPrepareSpace
	v.Initials = initials(v.UserName)
	page := render(t, oauthPage, v)
	assertSpaceLook(t, "consent", page)
	for _, want := range []string{
		"Izinkan Muse mengakses Space-mu?", `<img src="/oauth/logo/muse.svg"`, "<!--email_off-->galen@contoh.id<!--/email_off-->",
		`<details class="perm" id="perm">`, "3 dari 4 dipilih", "Melihat Pengingat dan tugas.", "Mengubah Pengingat atas namamu, tercatat “lewat Muse”.",
		// Every scope still submits by itself, without the script.
		`name="grant" value="reminders:read" data-g="read" data-n="Pengingat" checked`,
		`name="grant" value="tasks:write" data-g="prepare" data-n="tugas baru">`,
		`name="grant" value="monitor:read" data-g="read" data-n="pemantauan BPH" disabled`, "Hanya untuk pemantau BPH",
		`name="action" value="allow"`, `name="action" value="deny"`, `name="action" value="logout"`, "alamat terverifikasi milik muse.example",
		`<li data-g="prepare" hidden>`, `<li data-g="none" hidden>`, `var client = "Muse", prepared = "Baru dijalankan setelah kamu setujui di chat, dan bisa kamu batalkan di Space.";`, "securitypolicyviolation",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("consent: missing %q", want)
		}
	}
	if strings.Contains(page, "<code>") {
		t.Error("consent: scope codes are shown as text again")
	}

	v.View = "login"
	v.Message = "Email atau kata sandi salah."
	page = render(t, oauthPage, v)
	assertSpaceLook(t, "login", page)
	for _, want := range []string{"Masuk ke Space dulu", "<b>Muse</b>", `name="action" value="login"`, `autocomplete="current-password"`, `role="alert"`} {
		if !strings.Contains(page, want) {
			t.Errorf("login: missing %q", want)
		}
	}

	page = render(t, oauthPage, oauthView{View: "error", Title: "AI ini belum dikenal Space", Message: oauthUnknownAI, Detail: "Dokumen metadata AI ini tidak bisa dipakai: 404.", RequestID: "req-1", When: "12 Des 2026, 14.32 WIB", Mood: "bad", Nonce: "n2"})
	assertSpaceLook(t, "error", page)
	for _, want := range []string{"AI ini belum dikenal Space", "belum terdaftar di Space", "Detail untuk pengembang", "tidak bisa dipakai: 404.", "req-1", `href="/developers#oauth"`, `class="island bad"`, `class="link broken"`} {
		if !strings.Contains(page, want) {
			t.Errorf("error: missing %q", want)
		}
	}

	page = render(t, oauthPage, oauthView{View: "back", ClientName: "ChatGPT", RedirectHost: "chatgpt.com", BackURL: "https://chatgpt.com/cb?code=c", Title: "Mengirimmu kembali ke ChatGPT…", Mood: "ok", Nonce: "n3"})
	assertSpaceLook(t, "back", page)
	for _, want := range []string{`id="back" href="https://chatgpt.com/cb?code=c"`, "Lanjut ke chatgpt.com", "location.replace(a.href)", `class="island ok"`, `class="okmark"`} {
		if !strings.Contains(page, want) {
			t.Errorf("back: missing %q", want)
		}
	}
}

func TestOAuthSummary(t *testing.T) {
	for in, want := range map[string]string{"": "", "a": "a", "a b": "a dan b", "a b c": "a, b dan c", "a b c d e": "a, b, c, dan 2 lainnya"} {
		if got := oauthJoin(strings.Fields(in)); got != want {
			t.Errorf("join(%q) = %q, want %q", in, got, want)
		}
	}
	for _, sc := range api.AIScopesOAuth() {
		if g, n := oauthScopeKind(sc); g == "" || n == "" {
			t.Errorf("%s has no group or words", sc)
		}
	}
	if g, _ := oauthScopeKind("x:read"); g != "read" {
		t.Errorf("unknown read scope in %q", g)
	}
	if g, _ := oauthScopeKind("x:send"); g != "write" {
		t.Errorf("unknown scope in %q", g)
	}
}

func TestOAuthIslandWords(t *testing.T) {
	s := &Server{}
	for in, want := range map[string]string{"Ace: masuk dulu, lalu izinkan Muse.": "Masuk dulu, lalu izinkan Muse.", "Halo!": "Halo!", "Ace: ": "Ace: "} {
		v := oauthView{Island: in}
		s.islandWords(&v)
		if v.Island != want {
			t.Errorf("island %q = %q, want %q", in, v.Island, want)
		}
	}
}

func TestInitials(t *testing.T) {
	for in, want := range map[string]string{"Raka Pratama": "RP", "Galen": "GA", "": "AI", "raka bima sakti": "RB"} {
		if got := initials(in); got != want {
			t.Errorf("initials(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPageFont(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /halaman/font/{file}", pageFont)
	for path, code := range map[string]int{"/halaman/font/IBMPlexSans-SemiBold.woff2": 200, "/halaman/font/fonts.go": 404, "/halaman/font/nope.woff2": 404} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != code {
			t.Errorf("%s = %d, want %d", path, rec.Code, code)
		}
		if code == 200 && (rec.Header().Get("Content-Type") != "font/woff2" || rec.Body.Len() < 10000) {
			t.Errorf("%s: %s, %d bytes", path, rec.Header().Get("Content-Type"), rec.Body.Len())
		}
	}
}
