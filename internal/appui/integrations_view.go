package appui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Pengaturan → Integrasi: the AIs a member allowed to work for them (ADR
// 0004). "Hubungkan AI" (#123, was "Buat token") opens a dialog on a
// desktop, a bottom sheet on a phone, in the owner's option A style (canvas
// 5bfe8399a67b), while Ace says what to do next from its island (in the
// dialog where there is none). It starts with the AI, then goes one of two
// ways:
//
//   - Izinkan (OAuth), for Muse, Claude, ChatGPT, Gemini and any AI that
//     takes MCP's OAuth: no key. The member sends the prompt or adds the
//     server address, the AI sends or opens the Izinkan page, the member
//     presses Izinkan there, and the dialog, watching for a new connection
//     of theirs, says Terhubung.
//   - API key, for Lainnya or an AI without Izinkan: the scopes, then the
//     prompt first (the AI then reminds the member to copy the key from
//     Space), then the key, shown once, then waiting for its first request.
//
// The list below says when each AI last used Space, or why Space last
// refused it.

// IntegrationsAPI is what the page asks the server.
type IntegrationsAPI interface {
	AIConnections(context.Context) ([]api.AIConnection, error)
	CreateAIToken(context.Context, api.AITokenRequest) (api.AITokenCreated, error)
	RevokeAIConnection(context.Context, id.ID) error
}

var _ IntegrationsAPI = (*client.Client)(nil)

// AIScopeFitAPI says which scopes fit the member's roles (Space 1.1). It
// is separate from IntegrationsAPI so an older server or a test double
// without it still works: then every scope is offered.
type AIScopeFitAPI interface {
	AIScopeFit(context.Context) ([]api.AIScopeFit, error)
}

var _ AIScopeFitAPI = (*client.Client)(nil)

// The steps of Hubungkan AI. Izinkan goes pick → send → wait; API key
// goes pick → allow → prompt → token → wait.
const (
	aiStepPick = iota + 1
	aiStepSend
	aiStepAllow
	aiStepPrompt
	aiStepToken
	aiStepWait
)

// aiHelpAfter is how long the last step waits for the AI's first request before
// it shows what usually went wrong.
const aiHelpAfter = 2 * time.Minute

type integrationsUIState struct {
	loaded, loading, busy bool
	err, notice           string
	conns                 []api.AIConnection
	// polled is when the list was last asked for while waiting (by the
	// view's clock).
	polled time.Time
	// The list kept fresh (#133, integrations_live.go): seen are the
	// connections of the last list (seenSet once one loaded), to tell
	// which AI connected or disconnected elsewhere; stale asks for the
	// list again, heard says the server told of a change; shown and
	// onPage whether the page was drawn since the last frame and the one
	// before; loadedAt when the last list arrived.
	seen          map[id.ID]api.AIConnection
	seenSet       bool
	stale, heard  bool
	shown, onPage bool
	loadedAt      time.Time

	// Hubungkan AI.
	open  bool
	step  int
	agent string
	name  string
	// viaKey is the API key way; otherwise the AI is allowed with Izinkan
	// (OAuth).
	viaKey bool
	// known are the connections there were when the dialog opened (once
	// the list had loaded: knownSet), so Izinkan's new one is told apart.
	known    map[id.ID]bool
	knownSet bool
	// named is whether the member typed the name, which choosing another
	// AI then keeps.
	named        bool
	write, tasks bool
	days         int
	// token is the key just made, shown in its step only, once; made is
	// its connection, or the one Izinkan made.
	token string
	made  id.ID
	// copied are the Salin buttons pressed in this flow, to say Tersalin.
	copied map[string]bool
	pasted bool
	// waitFrom is when the waiting began: the send step of Izinkan, the
	// last step of API key.
	waitFrom time.Time
	// said is the Ace line said last, so it is said once; inCard shows it
	// in the dialog when there is no island to say it.
	said   string
	inCard bool

	confirm     id.ID
	confirmOpen bool
	// drafts adds the scopes of AI drafts (Space 1.1): evidence, and for
	// kadiv, 45 and BPH tasks, Ping, reviews and the monitoring summary,
	// each run after the member's yes in the chat (#125).
	drafts bool
	// #114: refleksi (fill own; read for Kaderisasi, kadiv, BPH) and the
	// division's list hari-H (notes:read and notes:write).
	reflWrite, reflRead, harih bool
	// fit is which scopes fit the member's roles (#119), from the server;
	// nil until it answers, and then every scope is offered. touched is
	// whether the member changed a choice, which a late answer keeps.
	fit     []api.AIScopeFit
	touched bool

	// The Riwayat of a connection (#125, ai_history.go): which, its list,
	// and whether its switch is being changed.
	historyOf   id.ID
	historyOpen bool
	history     aiActionsState
	switching   bool
}

func (a *App) integrationsService() (IntegrationsAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(IntegrationsAPI)
	return s, ok
}

// runIntegrations loads the connections, then runs op (nil to only load).
func (a *App) runIntegrations(op func(IntegrationsAPI) (string, error)) {
	s, ok := a.integrationsService()
	if !ok {
		a.integrations.err = "Layanan integrasi belum tersedia."
		return
	}
	st := &a.integrations
	// A change waits for no list being loaded: while Hubungkan AI watches
	// for a connection the list is loaded every few seconds, and the key
	// must still be made at once.
	if st.busy || op == nil && st.loading {
		return
	}
	gen := a.gen
	if op != nil {
		st.busy = true
		st.err, st.notice = "", ""
	} else {
		st.loading = true
	}
	a.async(func() func() {
		var notice string
		var err error
		if op != nil {
			notice, err = op(s)
		}
		var conns []api.AIConnection
		if err == nil {
			conns, err = s.AIConnections(context.Background())
		}
		return func() {
			if gen != a.gen {
				return
			}
			if op != nil {
				st.busy = false
			} else {
				st.loading = false
			}
			if err != nil {
				st.err = a.failed(err)
				return
			}
			a.conn = connOnline
			a.aiConnectionsChanged(conns, op == nil)
			st.conns, st.loaded = conns, true
			if notice != "" {
				st.notice = notice
			}
		}
	})
}

// startAIFlow opens Hubungkan AI on its first step, picking the AI.
func (a *App) startAIFlow() {
	st := &a.integrations
	st.open, st.step, st.agent, st.viaKey = true, aiStepPick, api.AIAgentMuse, false
	st.name, st.named = aiAgentOf(st.agent).listName(), false
	st.known, st.knownSet = map[id.ID]bool{}, st.loaded
	for _, c := range st.conns {
		st.known[c.ID] = true
	}
	// Everything that fits the member's roles starts ticked (#119);
	// reading refleksi waits for the server to say it fits.
	st.write, st.tasks, st.drafts, st.reflWrite, st.harih, st.days = true, true, true, true, true, 90
	st.reflRead, st.touched = st.fit != nil && aiFits(st.fit, api.ScopeReflectionsRead), false
	st.token, st.made, st.pasted, st.copied = "", id.Nil, false, map[string]bool{}
	st.err, st.notice, st.said = "", "", ""
	a.loadAIScopeFit()
}

// loadAIScopeFit asks which scopes fit the member's roles, then ticks
// reading refleksi when it fits and the member has not chosen yet.
func (a *App) loadAIScopeFit() {
	s, ok := a.integrationsService()
	if !ok {
		return
	}
	f, ok := s.(AIScopeFitAPI)
	if !ok {
		return
	}
	gen := a.gen
	a.async(func() func() {
		fit, err := f.AIScopeFit(context.Background())
		return func() {
			if gen != a.gen || err != nil {
				return
			}
			st := &a.integrations
			st.fit = fit
			if !st.touched {
				st.reflRead = aiFits(fit, api.ScopeReflectionsRead)
			}
		}
	})
}

// aiFits reports whether scope fits the member. With no answer from the
// server, every scope does.
func aiFits(fit []api.AIScopeFit, scope string) bool {
	if fit == nil {
		return true
	}
	for _, f := range fit {
		if f.Scope == scope {
			return f.Applies
		}
	}
	return false
}

// aiFitReason is why scope does not fit the member, or "".
func aiFitReason(fit []api.AIScopeFit, scope string) string {
	for _, f := range fit {
		if f.Scope == scope && !f.Applies {
			return f.Reason
		}
	}
	return ""
}

// closeAIFlow closes Hubungkan AI. A key already made stays connected,
// and the toast says so: it is not shown again.
func (a *App) closeAIFlow() {
	st := &a.integrations
	if st.viaKey && st.made != id.Nil && st.step < aiStepWait {
		a.toastInfoText("Key tetap ada di daftar. Putuskan bila tidak dipakai.")
	}
	st.open, st.token, st.copied = false, "", nil
	if a.Ace != nil && st.said != "" {
		a.Ace.Hush()
	}
	st.said = ""
}

func (a *App) createAIToken() {
	st := &a.integrations
	name := strings.TrimSpace(st.name)
	if name == "" {
		st.err = "Beri nama AI-nya dulu, misalnya Muse."
		return
	}
	scopes := []string{api.ScopeRemindersRead, api.ScopeKnowledgeRead, api.ScopeKnowledgePropose}
	if st.write {
		scopes = append(scopes, api.ScopeRemindersWrite)
	}
	if st.tasks || st.drafts {
		scopes = append(scopes, api.ScopeTasksRead)
	}
	if st.drafts {
		scopes = append(scopes, api.ScopeTasksEvidence, api.ScopeTasksWrite, api.ScopeTasksReview, api.ScopePingSend, api.ScopeMembersRead, api.ScopeMonitorRead)
	}
	if st.reflWrite {
		scopes = append(scopes, api.ScopeReflectionsWrite)
	}
	if st.reflRead {
		scopes = append(scopes, api.ScopeReflectionsRead)
	}
	if st.harih {
		scopes = append(scopes, api.ScopeNotesRead, api.ScopeNotesWrite)
	}
	// A scope that does not fit the member's roles is left out: the AI
	// could never use it.
	scopes = slices.DeleteFunc(scopes, func(sc string) bool { return !aiFits(st.fit, sc) })
	req := api.AITokenRequest{Name: name, Scopes: scopes, Days: st.days, Agent: st.agent}
	a.runIntegrations(func(s IntegrationsAPI) (string, error) {
		made, err := s.CreateAIToken(context.Background(), req)
		if err != nil {
			return "", err
		}
		a.update(func() {
			st.token, st.made, st.step, st.pasted = made.Token, made.Connection.ID, aiStepToken, false
			st.known[made.Connection.ID] = true
		})
		return "", nil
	})
}

// aiServerURL is the MCP address the member gives their AI.
func (a *App) aiServerURL() string {
	base := strings.TrimRight(a.ServerURL, "/")
	if base == "" {
		base = "https://space.tiyoouw.app"
	}
	return base + "/mcp"
}

// aiDocsURL is the developers' page, without its scheme.
func (a *App) aiDocsURL() string {
	u := strings.TrimSuffix(a.aiServerURL(), "/mcp") + "/developers"
	return strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
}

// aiPrompt is what the member sends their AI, never holding a key: for
// Izinkan, Muse's connect prompt with OAuth (note d9b96e2067b6 §10b,
// without its test steps); for API key, a prompt saying the key comes
// from Space and goes in the AI's connect page, not the chat.
func (a *App) aiPrompt(agent, name string, viaKey bool) string {
	server := a.aiServerURL()
	docs := strings.TrimSuffix(server, "/mcp") + "/developers"
	hello := "Halo"
	if n := strings.TrimSpace(name); n != "" && agent != api.AIAgentOther {
		hello += " " + n
	}
	if !viaKey {
		return fmt.Sprintf("%[1]s, aku mau menyambungkan \"Himasif Space\" (aplikasi kerja organisasiku) sebagai server MCP lewat OAuth, tanpa token yang ditempel.\n"+
			"- URL server MCP (Streamable HTTP): %[2]s\n"+
			"- Masuk: OAuth 2.1. Server menjawab 401 dengan header WWW-Authenticate yang menunjuk metadata di /.well-known/oauth-protected-resource; daftar klien lewat Dynamic Client Registration, pakai PKCE (S256) dan parameter \"resource\" = %[2]s, lalu simpan refresh token.\n"+
			"- Jangan minta token, kata sandi, atau kode OAuth lewat chat. Kirimkan saja tautan Izinkan; aku yang membukanya di browser, masuk ke Space, lalu menekan Izinkan.\n"+
			"- Dokumentasi: %[3]s (ringkas: /llms.txt)\n"+
			"Setelah tersambung, baca resource himasif://aku lalu sapa aku dengan namaku di Space.", hello, server, docs)
	}
	return fmt.Sprintf("%[1]s, tolong sambungkan \"Himasif Space\" (aplikasi kerja organisasiku) sebagai server MCP.\n"+
		"- URL server MCP (Streamable HTTP): %[2]s\n"+
		"- Masuk: API key, dikirim sebagai header Authorization: Bearer.\n"+
		"- Key-nya kusalin dari Space setelah pesan ini, lalu kutempel sendiri di halaman connect-mu. Jangan minta key lewat chat; cukup ingatkan aku untuk menyalinnya dari Space dan tunjukkan tempat menempelnya.\n"+
		"- Dokumentasi: %[3]s (ringkas: /llms.txt)\n"+
		"Setelah tersambung, baca resource himasif://aku lalu sapa aku dengan namaku di Space.", hello, server, docs)
}

var aiScopeLabels = map[string]string{
	api.ScopeRemindersRead:  "baca Pengingat",
	api.ScopeRemindersWrite: "ubah Pengingat",
	api.ScopeTasksRead:      "baca tugasku",
	api.ScopeTasksWrite:     "siapkan tugas",
	api.ScopeTasksEvidence:  "siapkan setoran bukti",
	api.ScopeTasksReview:    "siapkan tinjauan",
	api.ScopePingSend:       "siapkan Ping",
	api.ScopeMembersRead:    "baca nama anggota",
	api.ScopeMonitorRead:    "ringkasan BPH",
	api.ScopeNotesRead:      "baca Catatan",
	api.ScopeNotesWrite:     "tulis Catatan",
	// #112: the knowledge page, and proposing changes BPH or kadiv decide.
	api.ScopeKnowledgeRead:    "baca Pengetahuan HIMASIF",
	api.ScopeKnowledgePropose: "usulkan perbaikan Pengetahuan",
	api.ScopeReflectionsWrite: "isi refleksiku",
	api.ScopeReflectionsRead:  "baca refleksi (Kaderisasi, kadiv, BPH)",
}

func aiScopeLabel(s string) string {
	if l, ok := aiScopeLabels[s]; ok {
		return l
	}
	return s
}

func aiScopesText(scopes []string) string {
	out := []string{}
	for _, s := range scopes {
		out = append(out, aiScopeLabel(s))
	}
	return strings.Join(out, ", ")
}

// aiStatus is a connection's state as its row says it: "ok" (it used
// Space), "bad" (Space refused it since), or "wait" (nothing reached
// Space yet); the line, and what to do about a refusal.
func aiStatus(conn api.AIConnection, now time.Time) (state, line, fix string) {
	name := conn.Name
	refused := conn.LastRefusedAt != nil && (conn.LastUsedAt == nil || !conn.LastRefusedAt.Before(conn.LastUsedAt.Add(-time.Minute)))
	switch {
	case refused:
		when := noteRelative(*conn.LastRefusedAt, now, "")
		if conn.LastRefusal == "rate_limited" {
			return "bad", "Ditolak " + when + ": terlalu banyak permintaan",
				name + " mengirim terlalu banyak permintaan. Tunggu sebentar; bila terus terjadi, putuskan."
		}
		scope := aiScopeLabel(conn.LastRefusalDetail)
		return "bad", "Ditolak " + when + ": izin kurang (" + scope + ")",
			name + " tidak diberi izin " + scope + ". Hubungkan lagi dengan izin itu (Hubungkan AI), lalu putuskan yang ini."
	case conn.LastUsedAt != nil:
		return "ok", name + " terakhir memakai " + noteRelative(*conn.LastUsedAt, now, ""), ""
	}
	return "wait", "Belum ada permintaan yang sampai ke Space", ""
}

func aiStatusDot(c *ui.Context, state string) {
	t := c.Theme()
	color := faint(t)
	switch state {
	case "ok":
		color = t.Success
	case "bad":
		color = t.Danger
	}
	ui.Box(c).Size(8, 8).Radius(4).Shrink(0).Background(color)
}

func (a *App) aiConnection(cid id.ID) (api.AIConnection, bool) {
	for _, c := range a.integrations.conns {
		if c.ID == cid {
			return c, true
		}
	}
	return api.AIConnection{}, false
}

func (a *App) integrationsSettings(c *ui.Context) {
	st := &a.integrations
	a.integrationsShown()
	if !st.loaded && !st.loading && st.err == "" {
		a.runIntegrations(nil)
	}
	t := c.Theme()
	settingsBody(c, "Integrasi", "AI dan aplikasi lain yang boleh bekerja di Space atas namamu.", func() {
		if a.user.Kind == api.AccountOrganizationAdmin {
			pageNotice(c, "lock", "Tidak untuk akun admin", "Akun admin bersama tidak dapat disambungkan ke AI. Masuk dengan akun pribadimu.")
			return
		}
		if st.err != "" && !st.open {
			pageNotice(c, "alert", "Belum berhasil", st.err)
		}
		if st.notice != "" {
			pageNotice(c, "check", "Selesai", st.notice)
		}
		blocked := st.busy || a.conn != connOnline
		pageSection(c, "Hubungkan AI", "", func() {
			ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Row(c).Size(44, 44).Shrink(0).Radius(10).Center().Background(t.SurfaceHover).Border(1, t.Border).Children(func() {
					ui.Icon(c, spaceIcon("spark")).Size(20, 20).TextColor(t.Text)
				})
				ui.Column(c).Grow(1).MinWidth(220).Width(0).Gap(4).Children(func() {
					muted(c, "Muse, Claude, ChatGPT atau Gemini boleh mengurus Pengingat-mu dan membaca tugasmu. Kamu bisa memutusnya kapan saja.")
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						for _, k := range aiAgentChoiceOrder {
							aiAgentMark(c.Key("hero-"+k), k, "", 22)
						}
					})
				})
				// Labeled apart from the page and the section of the same name.
				if primarySpaceButton(c.Key("connect-ai"), "Hubungkan AI", "plus").Label("Hubungkan AI baru").Disabled(blocked).Clicked() {
					a.startAIFlow()
				}
			})
		})
		count := ""
		if st.loaded {
			count = fmt.Sprintf("%d koneksi", len(st.conns))
		}
		pageSection(c, "Terhubung", count, func() {
			if !st.loaded {
				muted(c, "Memuat…")
				return
			}
			if len(st.conns) == 0 {
				muted(c, "Belum ada AI yang terhubung. Yang kamu sambungkan muncul di sini, dengan kapan terakhir memakai Space.")
				return
			}
			for _, conn := range st.conns {
				a.aiConnectionRow(c, conn, blocked)
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Icon(c, spaceIcon("external")).Size(15, 15).TextColor(t.TextMuted)
			muted(c, "Untuk pengembang:")
			ui.Text(c, a.aiDocsURL()).Font(FontMono).FontSize(12).Selectable()
		})
	})
	if st.historyOpen {
		a.aiHistoryDialog(c)
	}
	if st.confirmOpen {
		if conn, ok := a.aiConnection(st.confirm); ok {
			if confirmDialogView(c, &st.confirmOpen, confirmDialog{
				key: "ai-revoke", title: "Putuskan " + conn.Name + "?",
				body:   "Akses " + conn.Name + " ke Space langsung berhenti. Pengingat yang sudah dibuat tetap ada.",
				action: "Putuskan", icon: "close", busy: st.busy,
			}) {
				cid, name := conn.ID, conn.Name
				st.confirmOpen = false
				a.runIntegrations(func(s IntegrationsAPI) (string, error) {
					return name + " sudah diputus. Ia tidak bisa lagi membaca atau mengubah apa pun.", s.RevokeAIConnection(context.Background(), cid)
				})
			}
		} else {
			st.confirmOpen = false
		}
	}
}

// aiConnectionRow is one AI in Terhubung: its mark, name and token's end,
// its state, its scopes and expiry, Putuskan, and the fix of a refusal.
func (a *App) aiConnectionRow(c *ui.Context, conn api.AIConnection, blocked bool) {
	t := c.Theme()
	state, line, fix := aiStatus(conn, c.Now())
	// On a phone Putuskan goes under the row, so the status line keeps its width.
	w, _ := viewSize(c)
	narrow := isMobile(c) || w < 600
	revoke := func() {
		ui.Row(c).Gap(8).Shrink(0).Children(func() {
			if spaceButton(c.Key("history"), "Riwayat", "clock", false).Border(1, t.Border).Clicked() {
				a.aiOpenHistory(conn.ID)
			}
			if spaceButton(c.Key("revoke"), "Putuskan", "close", false).Border(1, t.Border).TextColor(t.Danger).Disabled(blocked).Clicked() {
				a.integrations.confirm, a.integrations.confirmOpen = conn.ID, true
			}
		})
	}
	ui.Column(c.Key(conn.ID.String())).FillWidth().Gap(10).Padding(12).Radius(10).Border(1, t.Border).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			aiAgentMark(c, conn.Agent, conn.Name, 36)
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, conn.Name).Bold().MaxLines(1).Shrink(1).MinWidth(0)
					if tag := aiConnectionTag(conn); tag != "" {
						ui.Text(c, tag).Font(FontMono).FontSize(12).TextColor(faint(t)).Shrink(0)
					}
				})
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					aiStatusDot(c, state)
					ui.Text(c, line).FontSize(13).TextColor(t.TextMuted).MaxLines(2).Shrink(1).MinWidth(0)
				})
				extra := "Izin: " + aiScopesText(conn.Scopes)
				if conn.ConfirmInSpace {
					extra += " · persetujuan di Space"
				}
				if conn.ExpiresAt != nil {
					extra += " · berlaku hingga " + timeutil.ShortDate(*conn.ExpiresAt, homeLoc())
				}
				ui.Text(c, extra).FontSize(12).TextColor(faint(t)).MaxLines(2)
			})
			if !narrow {
				revoke()
			}
		})
		if narrow {
			ui.Row(c).FillWidth().Justify(ui.End).Children(revoke)
		}
		if fix != "" {
			ui.Text(c, fix).FontSize(13).Padding(10, 12).Radius(8).Background(t.SurfaceHover).FillWidth()
		}
	})
}

// aiWho is how the dialog speaks of the AI: the name in the list, or
// "AI-mu" for Lainnya unnamed.
func (a *App) aiWho() string {
	st := &a.integrations
	name := strings.TrimSpace(st.name)
	if name == "" || st.agent == api.AIAgentOther && !st.named {
		if st.agent == api.AIAgentOther {
			return "AI-mu"
		}
		return aiAgentOf(st.agent).label
	}
	return name
}

// aiStepAt is the step's number and how many steps its way has: Izinkan
// three, API key five.
func (a *App) aiStepAt() (n, total int) {
	st := &a.integrations
	if st.step == aiStepIntro {
		return 0, 3
	}
	if st.step == aiStepPick {
		// Lainnya goes the API key way from here.
		if st.agent == api.AIAgentOther {
			return 1, 5
		}
		return 1, 3
	}
	if !st.viaKey {
		switch st.step {
		case aiStepSend:
			return 2, 3
		}
		return 3, 3
	}
	switch st.step {
	case aiStepAllow:
		return 2, 5
	case aiStepPrompt:
		return 3, 5
	case aiStepToken:
		return 4, 5
	}
	return 5, 5
}

// aiAce is what Ace says on a step of Hubungkan AI, and its face.
func (a *App) aiAce(conn *api.AIConnection, now time.Time) aceLine {
	st := &a.integrations
	ai := a.aiWho()
	switch st.step {
	case aiStepIntro:
		return aceLine{"Ini yang bisa AI-mu kerjakan di Space.", AceFaceHappy}
	case aiStepPick:
		return aceLine{"Pilih AI-mu. Muse, Claude, ChatGPT, dan Gemini cukup lewat Izinkan.", AceFaceHappy}
	case aiStepSend:
		if st.agent == api.AIAgentMuse {
			return aceLine{"Salin prompt, kirim ke " + ai + ".", AceFaceLook}
		}
		return aceLine{"Tambahkan alamat server di " + ai + ".", AceFaceLook}
	case aiStepAllow:
		return aceLine{"Pilih izinnya. Key-nya hanya untuk AI ini.", AceFaceHappy}
	case aiStepPrompt:
		return aceLine{"Kirim prompt dulu, key-nya sesudah itu.", AceFaceLook}
	case aiStepToken:
		return aceLine{"Salin key, tempel di " + aiAgentOf(st.agent).where + ". Jangan di chat ya.", AceFaceWink}
	}
	if conn != nil {
		switch state, _, _ := aiStatus(*conn, now); {
		case state == "bad":
			return aceLine{"Ditolak: izin kurang. Lihat caranya di bawah.", ""}
		case state == "ok" || !st.viaKey:
			return aceLine{conn.Name + " terhubung!", AceFaceHappy}
		}
	}
	if now.Sub(st.waitFrom) >= aiHelpAfter {
		return aceLine{"Belum ada kabar dari " + ai + ".", ""}
	}
	if !st.viaKey {
		return aceLine{"Tekan Izinkan di Space ya.", AceFaceWink}
	}
	return aceLine{"Menunggu " + ai + "…", AceFaceLook}
}

// aiCopy is a Salin button that reads Tersalin once pressed in this flow.
func (a *App) aiCopy(c *ui.Context, key, label, value, toast string, primary bool) {
	st := &a.integrations
	done := st.copied[key]
	text, icon := label, "link"
	if done {
		text, icon = "Tersalin", "check"
	}
	var b ui.Element
	if primary && !done {
		b = primarySpaceButton(c.Key(key), text, icon)
	} else {
		b = spaceButton(c.Key(key), text, icon, done).Border(1, c.Theme().Border)
	}
	if b.Clicked() {
		c.WriteClipboard(value)
		if st.copied == nil {
			st.copied = map[string]bool{}
		}
		st.copied[key] = true
		a.toastInfoText(toast)
	}
}

// aiNewConn is the connection made since the dialog opened that is not
// a key of its own: what Izinkan made. The one for the chosen AI comes
// first, then the newest.
func (a *App) aiNewConn() *api.AIConnection {
	st := &a.integrations
	if !st.loaded {
		return nil
	}
	if !st.knownSet {
		// The list had not loaded when the dialog opened: what it holds
		// now was there before.
		for _, c := range st.conns {
			st.known[c.ID] = true
		}
		st.knownSet = true
		return nil
	}
	var best *api.AIConnection
	for i := range st.conns {
		c := &st.conns[i]
		if st.known[c.ID] {
			continue
		}
		mine, bestMine := c.Agent == st.agent, best != nil && best.Agent == st.agent
		if best == nil || mine && !bestMine || mine == bestMine && c.CreatedAt.After(best.CreatedAt) {
			best = c
		}
	}
	if best == nil {
		return nil
	}
	cn := *best
	return &cn
}

// aiToKey turns to the API key way, at its scopes.
func (a *App) aiToKey() {
	st := &a.integrations
	st.viaKey, st.step, st.copied = true, aiStepAllow, map[string]bool{}
}

// aiToIzinkan turns to the Izinkan way, at sending, and starts watching
// for the connection it makes.
func (a *App) aiToIzinkan(now time.Time) {
	st := &a.integrations
	st.viaKey, st.step, st.copied = false, aiStepSend, map[string]bool{}
	st.waitFrom, st.polled = now, time.Time{}
}

// aiFlowDialog is Hubungkan AI: centered on a desktop, a bottom sheet on
// a phone, with its step, its bars and close at the top, the step in the
// middle and its actions at the foot.
func (a *App) aiFlowDialog(c *ui.Context) {
	st := &a.integrations
	t := c.Theme()
	w, h := viewSize(c)
	phone := isMobile(c) || w < 600
	now := c.Now()
	// Izinkan: the member allows the AI on Space's own page; the new
	// connection it makes is what the dialog waits for.
	if !st.viaKey && st.made == id.Nil && (st.step == aiStepSend || st.step == aiStepWait) {
		if n := a.aiNewConn(); n != nil {
			st.made, st.step = n.ID, aiStepWait
		}
	}
	var conn *api.AIConnection
	if cn, ok := a.aiConnection(st.made); ok {
		conn = &cn
	}
	if st.step == aiStepWait || !st.viaKey && st.step == aiStepSend {
		a.aiPoll(c, conn, now)
	}
	line := a.aiAce(conn, now)
	if st.said != line.text {
		st.said, st.inCard = line.text, true
		if a.Ace != nil && a.Ace.Say(line.text, line.face) {
			st.inCard = false
		}
	}
	n, total := a.aiStepAt()
	open := true
	ui.DialogBase(c.Key("ai-flow"), &open, func(backdrop, panel ui.Element) {
		dialogMotion(backdrop, panel)
		backdrop.Background(ui.RGBA(0, 0, 0, .45))
		if phone {
			backdrop.Justify(ui.End)
			panel.Width(w).MaxHeight(h-56).Radius(18, 18, 0, 0)
		} else {
			// Room above for Ace speaking from the island.
			backdrop.Justify(ui.Start).Padding(min(float32(110), h/7), 0, 0, 0)
			panel.Width(min(float32(560), w-48)).MaxHeight(h - 150).Radius(16)
		}
		panel.Column().Background(t.Surface).Border(1, t.Border).Label("Hubungkan AI").Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Padding(14, 18, 12, 20).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, "Hubungkan AI").FontSize(13).FontWeight(600).MaxLines(1)
					// Short, to fit beside the bars on a phone.
					way := "Izinkan"
					if st.viaKey {
						way = "API key"
					}
					if st.step == aiStepPick {
						way = "pilih AI"
					}
					sub := fmt.Sprintf("Langkah %d dari %d · %s", n, total, way)
					if st.step == aiStepIntro {
						sub = "Yang bisa dilakukan AI-mu"
					}
					ui.Text(c, sub).FontSize(12).TextColor(t.TextMuted).MaxLines(1)
				})
				ui.Row(c).Gap(4).Shrink(0).Children(func() {
					for i := range total {
						bar := ui.Box(c.Key(i)).Size(22, 4).Radius(2).Background(t.Border)
						if i < n {
							bar.Background(t.Accent)
						}
					}
				})
				if spaceIconButton(c, "Tutup Hubungkan AI", "close").Clicked() {
					a.closeAIFlow()
				}
			})
			ui.Scroll(c.Key("ai-flow-scroll")).Grow(1).MinHeight(0).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(16, 20, 18, 20).Gap(14).Children(func() {
					if st.inCard {
						a.aceSaysInCard(c, line)
					}
					switch st.step {
					case aiStepIntro:
						a.aiStepIntroView(c)
					case aiStepPick:
						a.aiStepPickView(c)
					case aiStepSend:
						a.aiStepSendView(c)
					case aiStepAllow:
						a.aiStepAllowView(c)
					case aiStepPrompt:
						a.aiStepPromptView(c)
					case aiStepToken:
						a.aiStepTokenView(c)
					default:
						a.aiStepWaitView(c, conn, now)
					}
					if st.err != "" {
						ui.Text(c, st.err).FontSize(13).TextColor(t.Danger)
					}
				})
			})
			ui.Row(c).FillWidth().Gap(8).Wrap().Justify(ui.End).AlignItems(ui.Center).Padding(12, 20, 16, 20).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
				a.aiFlowFoot(c, conn)
			})
		})
	})
	if !open {
		a.closeAIFlow()
	}
}

// aiPoll asks for the list while the dialog waits for the AI: every 5
// seconds for the first two minutes, then every 15, and stops after 15
// minutes (Cek lagi asks once more), until the AI used Space.
func (a *App) aiPoll(c *ui.Context, conn *api.AIConnection, now time.Time) {
	st := &a.integrations
	if conn != nil && conn.LastUsedAt != nil {
		return
	}
	waited := now.Sub(st.waitFrom)
	if waited > 15*time.Minute {
		return
	}
	every := 5 * time.Second
	if waited > aiHelpAfter {
		every = 15 * time.Second
	}
	if now.Sub(st.polled) >= every && !st.loading && !st.busy {
		st.polled = now
		a.runIntegrations(nil)
	}
	next := every - now.Sub(st.polled)
	if waited < aiHelpAfter && st.waitFrom.Add(aiHelpAfter).Sub(now) < next {
		next = st.waitFrom.Add(aiHelpAfter).Sub(now)
	}
	c.After(max(next, 200*time.Millisecond))
}

func aiStepTitle(c *ui.Context, title, note string) {
	ui.Text(c, title).FontSize(19).FontWeight(600)
	if note != "" {
		muted(c, note).FontSize(13)
	}
}

// aiStepPickView is the first step: which AI, and the way it connects.
func (a *App) aiStepPickView(c *ui.Context) {
	st := &a.integrations
	t := c.Theme()
	aiStepTitle(c, "AI mana?", "AI tidak pernah bisa lebih dari hakmu di Space, dan bisa kamu putuskan kapan saja.")
	ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
		for _, k := range aiAgentChoiceOrder {
			info := aiAgentOf(k)
			on := st.agent == k
			b := ui.ButtonBase(c.Key("ai-"+k)).Label(info.label).Row().AlignItems(ui.Center).Gap(8).Padding(6, 12, 6, 6).MinHeight(40).Radius(10).Border(1, t.Border).Transition(motionState)
			if on {
				b.Background(spaceMix(t.Accent, t.Surface, .85)).Border(1, t.Accent)
			} else if b.Hovered() {
				b.Background(t.SurfaceHover)
			}
			b.FocusRing(b.FocusVisible())
			touchTarget(c, b)
			b.Children(func() {
				aiAgentMark(c, k, "", 28)
				ui.Text(c, info.label).FontSize(14)
			})
			if b.Clicked() {
				prev := aiAgentOf(st.agent).listName()
				st.agent = k
				if !st.named || strings.TrimSpace(st.name) == "" || st.name == prev {
					st.name, st.named = info.listName(), false
				}
			}
		}
	})
	icon, way, note := "lock", "Lewat Izinkan, tanpa key", "Kamu mengirim prompt atau alamat server, lalu menekan Izinkan di halaman Space. Izinnya dipilih di sana."
	switch st.agent {
	case api.AIAgentClaude, api.AIAgentChatGPT, api.AIAgentGemini:
		note = "Kamu menambahkan alamat server di " + aiAgentOf(st.agent).label + ", lalu menekan Izinkan di halaman Space. Izinnya dipilih di sana."
	case api.AIAgentOther:
		icon, way, note = "link", "Lewat API key", "Kamu memilih izin, mengirim prompt, lalu menempel key dari Space di halaman connect AI-mu. AI-mu mendukung Izinkan (OAuth)? Pilih caranya di langkah berikut."
	}
	ui.Row(c.Key("ai-way")).FillWidth().Gap(10).AlignItems(ui.Start).Padding(12, 14).Radius(10).Background(t.SurfaceHover).Children(func() {
		ui.Icon(c, spaceIcon(icon)).Size(16, 16).Shrink(0).TextColor(t.TextMuted)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, way).FontSize(13).Bold()
			ui.Text(c, note).FontSize(12).TextColor(t.TextMuted)
		})
	})
}

// aiServerRow is the MCP address with its Salin.
func (a *App) aiServerRow(c *ui.Context) {
	t := c.Theme()
	ui.Column(c.Key("ai-server")).FillWidth().Gap(6).Children(func() {
		ui.Text(c, "Alamat server MCP").FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c.Key("mcp-url"), a.aiServerURL()).Font(FontMono).FontSize(13).Selectable().Grow(1).MinWidth(0).MaxLines(2).Padding(9, 12).Radius(8).Background(t.SurfaceHover)
			a.aiCopy(c, "copy-url", "Salin", a.aiServerURL(), "Alamat server tersalin.", false)
		})
	})
}

// aiNumbered are steps under a number each.
func aiNumbered(c *ui.Context, key string, steps []string) {
	t := c.Theme()
	for i, s := range steps {
		ui.Row(c.Key(fmt.Sprint(key, i))).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
			ui.Row(c).Size(22, 22).Shrink(0).Center().Radius(11).Background(t.SurfaceHover).Children(func() {
				ui.Text(c, fmt.Sprint(i+1)).FontSize(12).Bold()
			})
			ui.Text(c, s).FontSize(13).Grow(1).MinWidth(0)
		})
	}
}

// aiPromptBox is the prompt with its Salin prompt.
func (a *App) aiPromptBox(c *ui.Context, prompt string) {
	t := c.Theme()
	ui.Text(c.Key("ai-prompt"), prompt).FontSize(13).LineHeight(1.5).Selectable().FillWidth().Padding(12, 14).Radius(10).Background(t.SurfaceHover)
	ui.Row(c).Gap(8).Children(func() {
		a.aiCopy(c, "copy-prompt", "Salin prompt", prompt, "Prompt tersalin. Kirim ke "+a.aiWho()+".", true)
	})
}

// aiStepSendView is Izinkan's second step: Muse gets the prompt, an AI
// that adds a server itself the address and its connector's steps.
func (a *App) aiStepSendView(c *ui.Context) {
	st := &a.integrations
	ai := a.aiWho()
	if st.agent == api.AIAgentMuse {
		aiStepTitle(c, "Kirim prompt ke "+ai, ai+" lalu mengirim tautan Izinkan. Tanpa token, tanpa key.")
		a.aiPromptBox(c, a.aiPrompt(st.agent, st.name, false))
	} else {
		aiStepTitle(c, "Tambahkan Space di "+ai, "Tanpa key: "+ai+" meminta izin lewat halaman Izinkan Space.")
		a.aiServerRow(c)
		aiNumbered(c, "oauth-step", aiAgentOf(st.agent).oauthSteps)
	}
	if doorLink(c, "ai-no-izinkan", "AI-ku tidak mendukung Izinkan: pakai API key").Clicked() {
		a.aiToKey()
	}
}

// aiStepAllowView is API key's scopes: the name in the list, what the
// key may do, and how long.
func (a *App) aiStepAllowView(c *ui.Context) {
	st := &a.integrations
	t := c.Theme()
	aiStepTitle(c, "Izin untuk "+a.aiWho(), "Satu key untuk satu AI. AI tidak pernah bisa lebih dari hakmu di Space.")
	ui.Field(c, "Nama di daftar", func() {
		before := st.name
		ui.TextInput(c.Key("ai-name"), &st.name).Placeholder(aiAgentOf(st.agent).label).Disabled(st.busy)
		if st.name != before {
			st.named = true
		}
	})
	// The rows the member may change, for Pilih semua and Kosongkan.
	choices := []*bool{&st.write, &st.tasks, &st.drafts, &st.reflWrite, &st.harih}
	if aiFits(st.fit, api.ScopeReflectionsRead) {
		choices = append(choices, &st.reflRead)
	}
	all := !slices.ContainsFunc(choices, func(on *bool) bool { return !*on })
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
		ui.Text(c, "Boleh apa saja").Bold()
		label, icon := "Pilih semua", "check"
		if all {
			label, icon = "Kosongkan", "close"
		}
		if spaceButton(c.Key("scope-all"), label, icon, false).Disabled(st.busy).Clicked() {
			for _, on := range choices {
				*on = !all
			}
			st.touched = true
		}
	})
	scope := func(key, title, note string, on *bool, fixed bool) {
		b := ui.ButtonBase(c.Key(key)).Label(title).Row().FillWidth().AlignItems(ui.Center).Gap(12).Padding(10, 12).Radius(10).Border(1, t.Border)
		if !fixed && b.Hovered() {
			b.Background(t.SurfaceHover)
		}
		b.FocusRing(b.FocusVisible())
		b.Disabled(fixed || st.busy).Children(func() {
			box := ui.Row(c).Size(20, 20).Shrink(0).Radius(5).Center().Border(1.5, t.Border)
			if *on {
				box.Background(t.Accent).Border(1.5, t.Accent)
			}
			box.Children(func() {
				if *on {
					ui.Icon(c, spaceIcon("check")).Size(14, 14).TextColor(t.AccentText)
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, title).FontSize(14)
				ui.Text(c, note).FontSize(12).TextColor(t.TextMuted)
			})
		})
		if !fixed && b.Clicked() {
			*on = !*on
			st.touched = true
		}
	}
	always := true
	scope("scope-read", "Membaca Pengingat-ku", "Selalu, untuk ringkasan harian", &always, true)
	scope("scope-knowledge", "Membaca Pengetahuan HIMASIF", "Selalu; perbaikan hanya diusulkan, BPH, kadiv, atau pendamping kadiv yang memutuskan", &always, true)
	scope("scope-write", "Membuat dan mengubah Pengingat-ku", "Membuat, menggeser waktu, menandai selesai", &st.write, false)
	scope("scope-tasks", "Membaca tugas yang kupegang", "Hanya baca; tugas tetap diurus kadiv dan 45", &st.tasks, false)
	scope("scope-drafts", "Menyiapkan draf untuk kusetujui", "Setor bukti; sejauh hakmu juga tugas, Ping, ACC atau revisi, ringkasan BPH. AI-mu bertanya dulu di chat; setelah kamu bilang ya, aksinya jalan dan bisa dibatalkan di Space", &st.drafts, false)
	scope("scope-refl-write", "Mengisi refleksiku", "Tidak anonim: dibaca Divisi Kaderisasi, kadiv divisimu, dan BPH", &st.reflWrite, false)
	if why := aiFitReason(st.fit, api.ScopeReflectionsRead); why != "" {
		off := false
		scope("scope-refl-read", "Membaca refleksi", why, &off, true)
	} else {
		scope("scope-refl-read", "Membaca refleksi", "Hanya bila kamu Kaderisasi, BPH, atau kadiv (divisimu)", &st.reflRead, false)
	}
	scope("scope-harih", "List hari-H divisiku", "Membaca, menambah, dan mencentang item; ikut membaca dan menulis Catatan", &st.harih, false)
	ui.Text(c, "Berlaku").Bold()
	ui.Row(c).Wrap().Gap(6).Children(func() {
		for _, d := range []struct {
			days  int
			label string
		}{{30, "30 hari"}, {90, "90 hari"}, {365, "1 tahun"}} {
			if spaceButton(c.Key(d.label), d.label, "calendar", st.days == d.days).Disabled(st.busy).Clicked() {
				st.days = d.days
			}
		}
	})
	if st.agent == api.AIAgentOther {
		if doorLink(c, "ai-has-izinkan", "AI-ku mendukung Izinkan (OAuth): tanpa key").Clicked() {
			a.aiToIzinkan(c.Now())
		}
	}
}

// aiStepPromptView is API key's prompt, sent before the key exists.
func (a *App) aiStepPromptView(c *ui.Context) {
	st := &a.integrations
	ai := a.aiWho()
	aiStepTitle(c, "Kirim prompt ke "+ai+" dulu", "Isinya tanpa key. "+ai+" akan mengingatkanmu menyalin key dari Space; key-nya muncul di langkah berikut.")
	a.aiPromptBox(c, a.aiPrompt(st.agent, st.name, true))
}

// aiTokenWhere is where the key step tells the member to paste the key.
func (a *App) aiTokenWhere() string {
	st := &a.integrations
	where := aiAgentOf(st.agent).where
	if st.agent == api.AIAgentMuse && strings.TrimSpace(st.name) != "" {
		where = strings.Replace(where, "Muse", strings.TrimSpace(st.name), 1)
	}
	return where
}

// aiStepTokenView is API key's key, shown once.
func (a *App) aiStepTokenView(c *ui.Context) {
	st := &a.integrations
	t := c.Theme()
	info := aiAgentOf(st.agent)
	aiStepTitle(c, "Key untuk "+a.aiWho(), "Salin, lalu tempel di "+a.aiTokenWhere()+".")
	if st.agent != api.AIAgentMuse {
		a.aiServerRow(c)
		aiNumbered(c, "key-step", info.keySteps)
		if info.bearerHint {
			muted(c, "Cara masuk: API key / Bearer token, di header Authorization: Bearer spc_pat_….").FontSize(13)
		}
	}
	ui.Column(c).FillWidth().Gap(10).Padding(14).Radius(12).Border(1, t.Border).Background(spaceMix(t.Accent, t.Surface, .93)).Children(func() {
		ui.Text(c.Key("ai-token"), st.token).Font(FontMono).FontSize(13).Selectable().FillWidth().MaxLines(3)
		ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			a.aiCopy(c, "copy-token", "Salin key", st.token, "Key tersalin. Tempel di "+a.aiTokenWhere()+", bukan di chat.", true)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
			ui.Icon(c, spaceIcon("alert")).Size(16, 16).Shrink(0).TextColor(t.Warning)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "Hanya tampil sekali. Jangan kirim lewat chat.").FontSize(13).Bold()
				ui.Text(c, "Siapa pun yang memegangnya bisa memakai Space atas namamu, sebatas izin tadi.").FontSize(12).TextColor(t.TextMuted)
			})
		})
	})
}

// aiStepWaitView is the last step: waiting for Izinkan or for the key's
// first request, then Terhubung.
func (a *App) aiStepWaitView(c *ui.Context, conn *api.AIConnection, now time.Time) {
	st := &a.integrations
	t := c.Theme()
	ai := a.aiWho()
	state, line, fix := "wait", "Belum ada permintaan yang sampai ke Space", ""
	if !st.viaKey {
		line = "Menunggu Izinkan…"
	}
	name, mark := ai, st.agent
	if conn != nil {
		state, line, fix = aiStatus(*conn, now)
		if !st.viaKey && state == "wait" {
			line = "Diizinkan; menunggu permintaan pertamanya"
		}
		name = conn.Name
		if conn.Agent != "" {
			mark = conn.Agent
		}
	}
	connected := conn != nil && (state == "ok" || !st.viaKey)
	switch {
	case connected:
		aiStepTitle(c, name+" terhubung", "Coba minta "+name+": \"ingatkan aku besok jam 9 ketemuan di sekre\".")
	case !st.viaKey && st.agent == api.AIAgentMuse:
		aiStepTitle(c, "Tekan Izinkan di Space", "Buka tautan Izinkan dari "+ai+", masuk ke Space bila diminta, lalu tekan Izinkan. Dialog ini berubah sendiri begitu tersambung.")
	case !st.viaKey:
		aiStepTitle(c, "Tekan Izinkan di Space", ai+" membuka halaman Izinkan Space. Masuk bila diminta, lalu tekan Izinkan. Dialog ini berubah sendiri begitu tersambung.")
	default:
		aiStepTitle(c, "Menunggu "+ai, "Begitu "+ai+" memakai key, statusnya berubah di sini. Dialog ini boleh ditutup.")
	}
	ui.Row(c.Key("ai-wait-row")).FillWidth().Gap(12).AlignItems(ui.Center).Padding(12).Radius(10).Border(1, t.Border).Children(func() {
		aiAgentMark(c, mark, name, 36)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			// The name alone: the header already says which way it came, and
			// a phone has no room for more beside the Terhubung pill.
			ui.Text(c, name).Bold().MaxLines(1)
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				aiStatusDot(c, state)
				ui.Text(c.Key("ai-wait-status"), line).FontSize(13).TextColor(t.TextMuted).Shrink(1).MinWidth(0)
			})
			if conn != nil {
				ui.Text(c, "Izin: "+aiScopesText(conn.Scopes)).FontSize(12).TextColor(faint(t)).MaxLines(3)
			}
		})
		if connected {
			statusPill(c, "Terhubung", t.Success)
		}
	})
	if fix != "" {
		ui.Text(c, fix).FontSize(13).Padding(10, 12).Radius(8).Background(t.SurfaceHover).FillWidth()
	}
	if conn == nil || state == "wait" && st.viaKey {
		if now.Sub(st.waitFrom) < aiHelpAfter {
			return
		}
		ui.Column(c.Key("ai-help")).FillWidth().Gap(8).Padding(12, 14).Radius(10).Background(t.SurfaceHover).Children(func() {
			if !st.viaKey {
				ui.Text(c, "Belum tersambung setelah 2 menit").FontSize(13).Bold()
				ui.Text(c, "Belum ada tautan Izinkan? Minta "+ai+": \"kirim tautan Izinkan Space\". Halaman Izinkan bilang tautannya kedaluwarsa? Minta tautan baru.").FontSize(13)
				if doorLink(c, "ai-help-key", "AI-ku tidak mendukung Izinkan: pakai API key").Clicked() {
					a.aiToKey()
				}
				return
			}
			ui.Text(c, "Belum ada yang sampai ke Space setelah 2 menit").FontSize(13).Bold()
			ui.Text(c, ai+" bilang 401? Key salah salin. Putuskan, lalu hubungkan lagi.").FontSize(13)
			ui.Text(c, "Key belum ditempel? Key tidak bisa ditampilkan lagi. Putuskan, lalu hubungkan lagi.").FontSize(13)
		})
	}
}

// aiFlowFoot is the step's actions.
func (a *App) aiFlowFoot(c *ui.Context, conn *api.AIConnection) {
	st := &a.integrations
	t := c.Theme()
	blocked := st.busy || a.conn != connOnline
	back := func(step int) {
		if spaceButton(c.Key("ai-back"), "Kembali", "left", false).Border(1, t.Border).Disabled(st.busy).Clicked() {
			st.step, st.err = step, ""
		}
	}
	switch st.step {
	case aiStepIntro:
		a.aiIntroFoot(c)
	case aiStepPick:
		if spaceButton(c.Key("ai-cancel"), "Batal", "", false).Border(1, t.Border).Clicked() {
			a.closeAIFlow()
		}
		if primarySpaceButton(c.Key("ai-next"), "Lanjut", "right").Clicked() {
			if st.agent == api.AIAgentOther {
				a.aiToKey()
			} else {
				a.aiToIzinkan(c.Now())
			}
		}
	case aiStepSend:
		back(aiStepPick)
		label := "Sudah kutambahkan"
		if st.agent == api.AIAgentMuse {
			label = "Sudah kukirim"
		}
		if primarySpaceButton(c.Key("ai-sent"), label, "send").Clicked() {
			st.step = aiStepWait
		}
	case aiStepAllow:
		back(aiStepPick)
		if primarySpaceButton(c.Key("ai-next-prompt"), "Lanjut: prompt", "right").Disabled(st.busy).Clicked() {
			if strings.TrimSpace(st.name) == "" {
				st.err = "Beri nama AI-nya dulu, misalnya Muse."
			} else {
				st.step, st.err = aiStepPrompt, ""
			}
		}
	case aiStepPrompt:
		back(aiStepAllow)
		label := "Sudah kukirim"
		if st.busy {
			label = "Membuat key…"
		}
		if primarySpaceButton(c.Key("ai-sent"), label, "send").Disabled(blocked).Clicked() {
			a.createAIToken()
		}
	case aiStepToken:
		// In the foot, so a phone sees it under a long key step. Its own
		// line: the button wraps under it, at the right.
		ui.Row(c).FillWidth().Children(func() {
			where, _, _ := strings.Cut(a.aiTokenWhere(), " (")
			ui.Checkbox(c.Key("ai-pasted"), &st.pasted, "Sudah kutempel di "+where)
		})
		if primarySpaceButton(c.Key("ai-next-wait"), "Lanjut", "right").Disabled(!st.pasted).Clicked() {
			st.step, st.waitFrom, st.polled = aiStepWait, c.Now(), time.Time{}
		}
	default:
		done := conn != nil && (conn.LastUsedAt != nil || !st.viaKey)
		if !done {
			if !st.viaKey {
				back(aiStepSend)
			}
			if spaceButton(c.Key("ai-recheck"), "Cek lagi", "refresh", false).Border(1, t.Border).Disabled(st.loading).Clicked() {
				st.polled = c.Now()
				a.runIntegrations(nil)
			}
		}
		label := "Tutup, cek nanti"
		if done {
			label = "Selesai"
		}
		if primarySpaceButton(c.Key("ai-done"), label, "check").Clicked() {
			a.closeAIFlow()
		}
	}
}

// aiConnectionTag tells connections apart next to their name: a personal
// token by its last characters, an AI allowed with OAuth (Izinkan) by
// that.
func aiConnectionTag(conn api.AIConnection) string {
	if conn.Kind == "oauth" {
		return "lewat Izinkan (OAuth)"
	}
	if conn.TokenHint != "" {
		return "…" + conn.TokenHint
	}
	return ""
}
