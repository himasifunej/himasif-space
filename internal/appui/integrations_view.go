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
// 0004). "Buat token" opens the owner's option A (canvas 5bfe8399a67b,
// designs 9 and 10): a dialog on a desktop, a bottom sheet on a phone, of
// four steps, izin → token → prompt → menunggu, while Ace says what to do
// next from its island (in the dialog where there is none). The token is
// shown in that dialog only, once; the list below says when each AI last
// used Space, or why Space last refused it.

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

// The steps of Buat token.
const (
	aiStepAllow = iota + 1
	aiStepToken
	aiStepPrompt
	aiStepWait
)

// aiHelpAfter is how long step 4 waits for the AI's first request before
// it shows what usually went wrong.
const aiHelpAfter = 2 * time.Minute

type integrationsUIState struct {
	loaded, loading, busy bool
	err, notice           string
	conns                 []api.AIConnection
	// polled is when the list was last asked for while waiting (by the
	// view's clock).
	polled time.Time

	// Buat token.
	open  bool
	step  int
	agent string
	name  string
	// named is whether the member typed the name, which choosing another
	// AI then keeps.
	named        bool
	write, tasks bool
	days         int
	// token is the token just made, shown in step 2 only, once; made is
	// its connection.
	token string
	made  id.ID
	// copied are the Salin buttons pressed in this flow, to say Tersalin.
	copied map[string]bool
	pasted bool
	// waitFrom is when step 4 began.
	waitFrom time.Time
	// said is the Ace line said last, so it is said once; inCard shows it
	// in the dialog when there is no island to say it.
	said   string
	inCard bool

	confirm     id.ID
	confirmOpen bool
	// drafts adds the scopes of AI drafts (Space 1.1): evidence, and for
	// kadiv, 45 and BPH tasks, Ping, reviews and the monitoring summary,
	// each confirmed by the member in Space before it runs.
	drafts bool
	// #114: refleksi (fill own; read for Kaderisasi, kadiv, BPH) and the
	// division's list hari-H (notes:read and notes:write).
	reflWrite, reflRead, harih bool
	// fit is which scopes fit the member's roles (#119), from the server;
	// nil until it answers, and then every scope is offered. touched is
	// whether the member changed a choice, which a late answer keeps.
	fit     []api.AIScopeFit
	touched bool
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
	if st.loading || st.busy {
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
			st.loading, st.busy = false, false
			if err != nil {
				st.err = a.failed(err)
				return
			}
			a.conn = connOnline
			st.conns, st.loaded = conns, true
			if notice != "" {
				st.notice = notice
			}
		}
	})
}

// startAIFlow opens Buat token on its first step.
func (a *App) startAIFlow() {
	st := &a.integrations
	st.open, st.step, st.agent = true, aiStepAllow, api.AIAgentMuse
	st.name, st.named = aiAgentOf(st.agent).listName(), false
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

// closeAIFlow closes Buat token. A token already made stays connected,
// and the toast says so: it is not shown again.
func (a *App) closeAIFlow() {
	st := &a.integrations
	if st.made != id.Nil && st.step < aiStepWait {
		a.toastInfoText("Token tetap ada di daftar. Putuskan bila tidak dipakai.")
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

// aiPrompt is what the member sends their AI in step 3: Muse's connect
// prompt (the Bearer way, and a User-Agent of its own so Cloudflare does
// not answer 1010), or a first request for an AI already connected. It
// never holds the token.
func (a *App) aiPrompt(agent, name string) string {
	server := a.aiServerURL()
	docs := strings.TrimSuffix(server, "/mcp") + "/developers"
	if agent == api.AIAgentMuse {
		return fmt.Sprintf("Halo %[1]s, tolong sambungkan \"Himasif Space\" sebagai server MCP.\n"+
			"- URL server: %[2]s\n"+
			"- Cara masuk: API key / Bearer token. Tokennya kutempel sendiri di halaman connect-mu, jangan minta lewat chat.\n"+
			"- Kirim User-Agent dengan namamu (mis. %[1]s/1.0), bukan bawaan Python, supaya tidak ditolak Cloudflare (error 1010).\n"+
			"- Petunjuk lengkap: %[3]s\n"+
			"Setelah tersambung, panggil tools/list lalu ceritakan alat apa saja yang kamu lihat.", name, server, docs)
	}
	return "Pakai server MCP \"Himasif Space\": tampilkan pengingatku untuk 7 hari ke depan dan tugas yang kupegang. " +
		"Kalau belum bisa, sebutkan galat yang kamu terima (mis. 401 atau 403)."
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
			"Token " + name + " tidak diberi izin " + scope + ". Buat token baru dengan izin itu, lalu putuskan yang ini."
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
		pageSection(c, "Sambungkan AI-mu", "", func() {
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
				if primarySpaceButton(c.Key("make-token"), "Buat token", "plus").Disabled(blocked).Clicked() {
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
	if st.open {
		a.aiFlowDialog(c)
	}
	if st.confirmOpen {
		if conn, ok := a.aiConnection(st.confirm); ok {
			if confirmDialogView(c, &st.confirmOpen, confirmDialog{
				key: "ai-revoke", title: "Putuskan " + conn.Name + "?",
				body:   "Token " + conn.Name + " langsung berhenti. Pengingat yang sudah dibuat tetap ada.",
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
		if spaceButton(c.Key("revoke"), "Putuskan", "close", false).Border(1, t.Border).TextColor(t.Danger).Disabled(blocked).Clicked() {
			a.integrations.confirm, a.integrations.confirmOpen = conn.ID, true
		}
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

// aiAce is what Ace says on a step of Buat token, and its face.
func (a *App) aiAce(conn *api.AIConnection, now time.Time) aceLine {
	st := &a.integrations
	ai := strings.TrimSpace(st.name)
	if ai == "" {
		ai = aiAgentOf(st.agent).label
	}
	switch st.step {
	case aiStepAllow:
		return aceLine{"Pilih AI-mu dan izinnya. Tokennya hanya untuk AI ini.", AceFaceHappy}
	case aiStepToken:
		return aceLine{"Salin token, tempel di " + aiAgentOf(st.agent).where + ". Jangan di chat ya.", AceFaceWink}
	case aiStepPrompt:
		return aceLine{"Salin prompt, kirim ke " + ai + ".", AceFaceLook}
	}
	if conn != nil {
		switch state, _, _ := aiStatus(*conn, now); state {
		case "ok":
			return aceLine{ai + " terhubung!", AceFaceHappy}
		case "bad":
			return aceLine{"Ditolak: izin kurang. Lihat caranya di bawah.", ""}
		}
	}
	if now.Sub(st.waitFrom) >= aiHelpAfter {
		return aceLine{"Belum ada kabar dari " + ai + ".", ""}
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

// aiFlowDialog is Buat token: centered on a desktop, a bottom sheet on a
// phone, with its step, four bars and close at the top, the step in the
// middle and its actions at the foot.
func (a *App) aiFlowDialog(c *ui.Context) {
	st := &a.integrations
	t := c.Theme()
	w, h := viewSize(c)
	phone := isMobile(c) || w < 600
	now := c.Now()
	var conn *api.AIConnection
	if cn, ok := a.aiConnection(st.made); ok {
		conn = &cn
	}
	if st.step == aiStepWait {
		a.aiPoll(c, conn, now)
	}
	line := a.aiAce(conn, now)
	if st.said != line.text {
		st.said, st.inCard = line.text, true
		if a.Ace != nil && a.Ace.Say(line.text, line.face) {
			st.inCard = false
		}
	}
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
		panel.Column().Background(t.Surface).Border(1, t.Border).Label("Buat token untuk AI").Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Padding(14, 18, 12, 20).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
				ui.Text(c, fmt.Sprintf("Langkah %d dari 4", st.step)).FontSize(12).TextColor(t.TextMuted).Grow(1).MinWidth(0)
				ui.Row(c).Gap(4).Shrink(0).Children(func() {
					for i := range 4 {
						bar := ui.Box(c.Key(i)).Size(22, 4).Radius(2).Background(t.Border)
						if i < st.step {
							bar.Background(t.Accent)
						}
					}
				})
				if spaceIconButton(c, "Tutup Buat token", "close").Clicked() {
					a.closeAIFlow()
				}
			})
			ui.Scroll(c.Key("ai-flow-scroll")).Grow(1).MinHeight(0).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(16, 20, 18, 20).Gap(14).Children(func() {
					if st.inCard {
						a.aceSaysInCard(c, line)
					}
					switch st.step {
					case aiStepAllow:
						a.aiStepAllowView(c)
					case aiStepToken:
						a.aiStepTokenView(c)
					case aiStepPrompt:
						a.aiStepPromptView(c)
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

// aiPoll asks for the list while step 4 waits: every 5 seconds for the
// first two minutes, then every 15, and stops after 15 minutes (Cek lagi
// asks once more), until the AI used Space.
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

func (a *App) aiStepAllowView(c *ui.Context) {
	st := &a.integrations
	t := c.Theme()
	aiStepTitle(c, "AI mana?", "Satu token untuk satu AI. AI tidak pernah bisa lebih dari hakmu di Space.")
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
	scope("scope-drafts", "Menyiapkan draf untuk kusetujui", "Setor bukti; sejauh hakmu juga tugas, Ping, ACC atau revisi, ringkasan BPH. Tidak ada yang terjadi sebelum kamu menekan Setuju di Space", &st.drafts, false)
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
}

// aiTokenWhere is where step 2 tells the member to paste the token.
func (a *App) aiTokenWhere() string {
	st := &a.integrations
	where := aiAgentOf(st.agent).where
	if st.agent == api.AIAgentMuse && strings.TrimSpace(st.name) != "" {
		where = strings.Replace(where, "Muse", strings.TrimSpace(st.name), 1)
	}
	return where
}

func (a *App) aiStepTokenView(c *ui.Context) {
	st := &a.integrations
	t := c.Theme()
	info := aiAgentOf(st.agent)
	aiStepTitle(c, "Token untuk "+st.name, "Salin, lalu tempel di "+a.aiTokenWhere()+".")
	if st.agent != api.AIAgentMuse {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, "Alamat server MCP").FontSize(12).TextColor(t.TextMuted)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c.Key("mcp-url"), a.aiServerURL()).Font(FontMono).FontSize(13).Selectable().Grow(1).MinWidth(0).MaxLines(2).Padding(9, 12).Radius(8).Background(t.SurfaceHover)
				a.aiCopy(c, "copy-url", "Salin", a.aiServerURL(), "Alamat server tersalin.", false)
			})
		})
		for i, s := range info.steps {
			ui.Row(c.Key(fmt.Sprint("step", i))).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
				ui.Row(c).Size(22, 22).Shrink(0).Center().Radius(11).Background(t.SurfaceHover).Children(func() {
					ui.Text(c, fmt.Sprint(i+1)).FontSize(12).Bold()
				})
				ui.Text(c, s).FontSize(13).Grow(1).MinWidth(0)
			})
		}
		if info.bearerHint {
			muted(c, "Cara masuk: API key / Bearer token, di header Authorization: Bearer spc_pat_….").FontSize(13)
		}
	}
	ui.Column(c).FillWidth().Gap(10).Padding(14).Radius(12).Border(1, t.Border).Background(spaceMix(t.Accent, t.Surface, .93)).Children(func() {
		ui.Text(c.Key("ai-token"), st.token).Font(FontMono).FontSize(13).Selectable().FillWidth().MaxLines(3)
		ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			a.aiCopy(c, "copy-token", "Salin token", st.token, "Token tersalin. Tempel di "+a.aiTokenWhere()+", bukan di chat.", true)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
			ui.Icon(c, spaceIcon("alert")).Size(16, 16).Shrink(0).TextColor(t.Warning)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "Hanya tampil sekali. Jangan kirim lewat chat.").FontSize(13).Bold()
				ui.Text(c, "Siapa pun yang memegangnya bisa membuat pengingat atas namamu.").FontSize(12).TextColor(t.TextMuted)
			})
		})
	})
}

func (a *App) aiStepPromptView(c *ui.Context) {
	st := &a.integrations
	t := c.Theme()
	note := "Kirim di chat. Isinya tanpa token."
	if st.agent != api.AIAgentMuse {
		note = "Kirim di chat " + st.name + " untuk mencoba sambungannya. Isinya tanpa token."
	}
	aiStepTitle(c, "Prompt untuk "+st.name, note)
	prompt := a.aiPrompt(st.agent, st.name)
	ui.Text(c.Key("ai-prompt"), prompt).FontSize(13).LineHeight(1.5).Selectable().FillWidth().Padding(12, 14).Radius(10).Background(t.SurfaceHover)
	ui.Row(c).Gap(8).Children(func() {
		a.aiCopy(c, "copy-prompt", "Salin prompt", prompt, "Prompt tersalin. Kirim ke "+st.name+".", true)
	})
}

func (a *App) aiStepWaitView(c *ui.Context, conn *api.AIConnection, now time.Time) {
	st := &a.integrations
	t := c.Theme()
	state, line := "wait", "Belum ada permintaan yang sampai ke Space"
	fix := ""
	if conn != nil {
		state, line, fix = aiStatus(*conn, now)
	}
	title := "Menunggu " + st.name
	note := "Begitu " + st.name + " memakai token, statusnya berubah di sini. Dialog ini boleh ditutup."
	if state == "ok" {
		title, note = st.name+" terhubung", "Coba minta "+st.name+": \"ingatkan aku besok jam 9 ketemuan di sekre\"."
	}
	aiStepTitle(c, title, note)
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Padding(12).Radius(10).Border(1, t.Border).Children(func() {
		aiAgentMark(c, st.agent, st.name, 36)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, st.name).Bold()
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				aiStatusDot(c, state)
				ui.Text(c.Key("ai-wait-status"), line).FontSize(13).TextColor(t.TextMuted).Shrink(1).MinWidth(0)
			})
		})
	})
	if fix != "" {
		ui.Text(c, fix).FontSize(13).Padding(10, 12).Radius(8).Background(t.SurfaceHover).FillWidth()
	}
	if state == "wait" && now.Sub(st.waitFrom) >= aiHelpAfter {
		ui.Column(c.Key("ai-help")).FillWidth().Gap(8).Padding(12, 14).Radius(10).Background(t.SurfaceHover).Children(func() {
			ui.Text(c, "Belum ada yang sampai ke Space setelah 2 menit").FontSize(13).Bold()
			ui.Text(c, st.name+" bilang 403 / error 1010? Itu Cloudflare, bukan tokennya: minta "+st.name+" memakai User-Agent namanya (sudah ada di prompt).").FontSize(13)
			ui.Text(c, st.name+" bilang 401? Token salah salin. Putuskan, lalu buat token baru.").FontSize(13)
			ui.Text(c, "Token belum ditempel? Token tidak bisa ditampilkan lagi. Putuskan, lalu buat token baru.").FontSize(13)
		})
	}
}

// aiFlowFoot is the step's actions.
func (a *App) aiFlowFoot(c *ui.Context, conn *api.AIConnection) {
	st := &a.integrations
	t := c.Theme()
	blocked := st.busy || a.conn != connOnline
	switch st.step {
	case aiStepAllow:
		if spaceButton(c.Key("ai-cancel"), "Batal", "", false).Border(1, t.Border).Clicked() {
			a.closeAIFlow()
		}
		label := "Buat token sekarang"
		if st.busy {
			label = "Membuat token…"
		}
		if primarySpaceButton(c.Key("ai-make"), label, "lock").Disabled(blocked).Clicked() {
			a.createAIToken()
		}
	case aiStepToken:
		// In the foot, so a phone sees it under a long token step.
		// Its own line: the button wraps under it, at the right.
		ui.Row(c).FillWidth().Children(func() {
			where, _, _ := strings.Cut(a.aiTokenWhere(), " (")
			ui.Checkbox(c.Key("ai-pasted"), &st.pasted, "Sudah kutempel di "+where)
		})
		if primarySpaceButton(c.Key("ai-next-prompt"), "Lanjut: prompt untuk "+st.name, "right").Disabled(!st.pasted).Clicked() {
			st.step = aiStepPrompt
		}
	case aiStepPrompt:
		if spaceButton(c.Key("ai-back"), "Kembali", "left", false).Border(1, t.Border).Clicked() {
			// Still this dialog: the token shows until it closes.
			st.step = aiStepToken
		}
		if primarySpaceButton(c.Key("ai-sent"), "Sudah kukirim", "send").Clicked() {
			st.step, st.waitFrom, st.polled = aiStepWait, c.Now(), time.Time{}
		}
	default:
		done := conn != nil && conn.LastUsedAt != nil
		if !done {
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
