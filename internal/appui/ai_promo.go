package appui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Hubungkan AI where members find it (#135, the owner's pick from canvas
// 09c257a9009a): option A, an entry in the sidebar above Panduan (on a
// phone a row on top of Menu) that turns into "AI terhubung · N" with its
// list once an AI is connected; option B's greeting by Ace, once, for a
// member with no AI yet; and option C's Ctrl K action. Each opens Hubungkan
// AI on a first step that shows what an AI can do in Space, per role, and
// why it is safe.

// aiDocsPage is the members' page on Hubungkan AI of the docs site (#136),
// on the member's own server. Empty would make Pelajari open the Panduan
// article instead.
const aiDocsPage = "/docs/ai"

// aiGuideSlug is the Panduan article Pelajari opens without aiDocsPage.
const aiGuideSlug = "hubungkan-ai"

// aiPromoRefresh is how old the list may be when another page opens
// before it is asked for again, so the sidebar's count follows a
// connection made in the AI's own app. The realtime "ai" event (#133)
// refreshes it sooner where the server sends it.
const aiPromoRefresh = 2 * time.Minute

// aiPromoIdleRefresh is how old the list may grow while one page stays
// open; the chrome's 15-second tick checks it.
const aiPromoIdleRefresh = 10 * time.Minute

// aiGreetAfter is how long Space is open before Ace greets, so the
// greeting does not crowd the first look at Untukku; aiGreetFor how long
// the island says it.
const (
	aiGreetAfter = 20 * time.Second
	aiGreetFor   = 12 * time.Second
)

// aiStepIntro is Hubungkan AI's first step when opened from the sidebar,
// Menu, Ace or Ctrl K: what an AI can do, then Mulai hubungkan.
const aiStepIntro = 100

// The Ace greeting's line.
const aiGreetLine = "AI-mu bisa bikin Pengingat dan membaca tugasmu. Coba Hubungkan AI."

// aiPromoState is the promotion's own state, beside integrationsUIState.
type aiPromoState struct {
	// listedAt is when the list was last asked for here; path the page it
	// was asked on.
	listedAt time.Time
	path     string
	// since is when this session first could greet; greetUntil when the
	// island's greeting ends (zero when none is shown).
	since, greetUntil time.Time
	// popOpen is the connected list beside the sidebar's entry.
	popOpen bool
	// role is the intro's tab: "anggota", "kadiv" or "bph".
	role string
}

// aiPromoAvailable tells whether this account may connect an AI at all:
// not the shared admin account (ADR 0004), and with a server that knows
// integrations.
func (a *App) aiPromoAvailable() bool {
	if a.isAdmin() || a.user.ID == id.Nil {
		return false
	}
	_, ok := a.integrationsService()
	return ok
}

// aiPromoTick keeps the list of connections fresh for the sidebar's
// count and greets once. It runs every frame of the signed-in shell.
func (a *App) aiPromoTick(c *ui.Context) {
	if !a.aiPromoAvailable() {
		return
	}
	st, p := &a.integrations, &a.aiPromo
	now := c.Now()
	path := a.router.Path()
	switch {
	case st.loading || st.busy || st.open:
		// Hubungkan AI asks for the list itself while it waits.
	case !st.loaded && st.err == "" && p.listedAt.IsZero():
		a.aiPromoList(now, path)
	case st.loaded && path != p.path && now.Sub(p.listedAt) >= aiPromoRefresh,
		st.loaded && now.Sub(p.listedAt) >= aiPromoIdleRefresh:
		// Another page opened, or one page stayed open long: a connection
		// made in the AI's own app shows without a reload.
		a.aiPromoList(now, path)
	}
	a.aiGreet(c, now)
}

func (a *App) aiPromoList(now time.Time, path string) {
	a.aiPromo.listedAt, a.aiPromo.path = now, path
	a.runIntegrations(nil)
}

// aiConnectedCount is how many AIs the member has connected, and whether
// the list is known.
func (a *App) aiConnectedCount() (int, bool) {
	st := &a.integrations
	return len(st.conns), st.loaded
}

// aiGreeted tells whether Ace already greeted this account on this device.
func (a *App) aiGreeted() bool {
	return slices.Contains(strings.Split(a.chrome.preferences.AIGreeted, ","), a.user.ID.String())
}

// aiGreet has Ace say, once per account and device, that an AI can work
// in Space: only for a member with no AI connected, not during onboarding
// or the tour, and not while Hubungkan AI is open. The island says it for
// a while; where there is none (the web, the island off) a toast with
// Lihat does.
func (a *App) aiGreet(c *ui.Context, now time.Time) {
	p, st := &a.aiPromo, &a.integrations
	if !p.greetUntil.IsZero() {
		if !now.Before(p.greetUntil) {
			p.greetUntil = time.Time{}
			if a.Ace != nil && !st.open {
				a.Ace.Hush()
			}
		} else {
			c.After(p.greetUntil.Sub(now))
		}
		return
	}
	if p.since.IsZero() {
		p.since = now
	}
	if !st.loaded || len(st.conns) > 0 || st.open || a.aiGreeted() || a.aiOnboardingBusy() {
		return
	}
	if wait := p.since.Add(aiGreetAfter).Sub(now); wait > 0 {
		c.After(wait)
		return
	}
	ids := strings.Trim(a.chrome.preferences.AIGreeted+","+a.user.ID.String(), ",")
	a.chrome.preferences.AIGreeted = ids
	a.savePreferences(c)
	if a.Ace != nil && a.Ace.Say(aiGreetLine, AceFaceWink) {
		p.greetUntil = now.Add(aiGreetFor)
		c.After(aiGreetFor)
		return
	}
	a.chrome.toastQueue = append(a.chrome.toastQueue, ui.Toast{Title: "AI-mu bisa bekerja di Space", Description: "Claude, ChatGPT, Gemini atau Muse bisa membuat Pengingat dan membaca tugasmu.", Type: toastInfo, Timeout: aiGreetFor, Action: "Lihat", OnAction: a.openAIIntro})
}

// aiOnboardingBusy tells whether onboarding has the member's attention:
// its progress not in yet, the welcome or the profile open, or the tour.
// A member who finished onboarding is not busy.
func (a *App) aiOnboardingBusy() bool {
	if a.onb.tour.open {
		return true
	}
	if _, ok := a.onboardingService(); ok && !a.onb.off && !a.onb.loaded {
		return true
	}
	return a.onboardingActive() && (a.onb.welcome || a.onb.profileOpen)
}

// openAIIntro opens Hubungkan AI on its first step, what an AI can do.
func (a *App) openAIIntro() {
	a.startAIFlow()
	a.integrations.step = aiStepIntro
	a.aiPromo.popOpen = false
	if a.aiPromo.role == "" {
		a.aiPromo.role = a.aiIntroRole()
	}
	a.aiGreetDone()
}

// openAIPick opens Hubungkan AI on picking the AI, for one more.
func (a *App) openAIPick() {
	a.aiPromo.popOpen = false
	a.startAIFlow()
	a.aiGreetDone()
}

// aiGreetDone ends the island's greeting early: the member answered it.
func (a *App) aiGreetDone() {
	a.aiPromo.greetUntil = time.Time{}
}

// aiLearn opens the members' page on Hubungkan AI: the docs site's page
// on the member's server, or the Panduan article without aiDocsPage.
func (a *App) aiLearn(c *ui.Context) {
	a.aiPromo.popOpen = false
	if aiDocsPage != "" {
		// The desktop opens it in the browser, so it needs the server.
		c.OpenURL(strings.TrimSuffix(a.aiServerURL(), "/mcp") + aiDocsPage)
		return
	}
	if a.integrations.open {
		a.closeAIFlow()
	}
	a.ensureGuides()
	a.guide.open = aiGuideSlug
	a.navigate(PathPanduan)
}

// aiIntroRole is the intro's first tab: BPH for a monitor, kadiv for a
// kadiv, 45 or pendamping, anggota otherwise.
func (a *App) aiIntroRole() string {
	if a.isMonitor() {
		return "bph"
	}
	if r := a.onboardRole(); r == api.GuideRoleKadiv || r == api.GuideRole45 {
		return "kadiv"
	}
	return "anggota"
}

// aiExample is one sentence a member may say to their AI, what Space then
// does, and whether the AI asks first.
type aiExample struct{ say, does, note string }

var aiIntroRoles = []struct{ key, label string }{{"anggota", "Anggota"}, {"kadiv", "Kadiv & 45"}, {"bph", "BPH"}}

var aiIntroExamples = map[string][]aiExample{
	"anggota": {
		{"Ingatkan aku Kamis jam 7 malam setor bukti poster.", "Pengingat dibuat", "langsung"},
		{"Tugasku apa saja yang tenggatnya minggu ini?", "Membaca tugasmu", ""},
		{"Rangkum notulen rapat Senin, bagian tindak lanjut untukku.", "Membaca Catatan", ""},
	},
	"kadiv": {
		{"Buat tugas desain feed untuk Raka, tenggat Jumat.", "Draf tugas", "bertanya dulu di chat"},
		{"Ping anggota yang belum setor bukti minggu ini.", "Ping disiapkan", "bertanya dulu di chat"},
		{"Jadikan tindak lanjut di notulen kemarin tugas.", "Draf tugas", "bertanya dulu di chat"},
		{"Ubah jadwal Pengingat tugas jadi H-2 dan H-1, jam 7 pagi.", "Draf jadwal Pengingat", "bertanya dulu di chat"},
	},
	// BPH through an AI reads only the monitor summary (ringkasan_divisi,
	// monitor:read): figures per Space and workload, never the tasks of
	// the divisions it monitors. The examples ask only for that.
	"bph": {
		{"Ringkas kemajuan divisi yang kupantau.", "Ringkasan BPH", "angka per divisi"},
		{"Divisi mana yang paling banyak tugas lewat tenggat?", "Ringkasan BPH", "angka per divisi"},
		{"Siapa yang bebannya paling berat di divisi yang kupantau?", "Ringkasan BPH", "angka per divisi"},
	},
}

// aiSettingsNote is the intro's line on the division settings an AI may
// read and prepare drafts of, as far as the member's scopes allow: the
// reminder schedule, the WhatsApp bot templates, and the Kaderisasi
// birthday settings. Nothing changes before the member approves, and every
// change is in Riwayat AI (#121).
const aiSettingsNote = "AI juga bisa membaca dan menyiapkan draf perubahan jadwal Pengingat tugas, template bot WhatsApp, dan pengaturan Ulang Tahun Kaderisasi, sesuai izin yang kamu berikan. Semua perubahan tetap lewat persetujuanmu dulu dan tercatat di Riwayat AI."

// aiSafety are the four lines the intro promises.
var aiSafety = []struct{ icon, text string }{
	{"chat", "Sebelum mengubah tugas atau mengirim Ping, AI-mu bertanya dulu di chat."},
	{"undo", "Yang dikerjakan AI tercatat di Riwayat dan bisa kamu Batalkan."},
	{"trash", "AI tidak pernah menghapus apa pun di Space."},
	{"shield", "AI tidak bisa lebih dari hakmu. Putuskan kapan saja."},
}

// aiStepIntroView is Hubungkan AI's first step: examples per role, the
// safety lines, the brief sent by itself, and Pelajari.
func (a *App) aiStepIntroView(c *ui.Context) {
	p := &a.aiPromo
	t := c.Theme()
	if p.role == "" {
		p.role = a.aiIntroRole()
	}
	mine := a.aiIntroRole()
	aiStepTitle(c, "Minta AI-mu bekerja di Space", "Claude, ChatGPT, Gemini atau Muse boleh membuat Pengingat, membaca tugas dan Catatan-mu, dan menyiapkan tugas atau Ping. Begini contohnya:")
	ui.Row(c.Key("ai-roles")).Gap(4).Padding(4).Radius(10).Background(t.SurfaceHover).Wrap().Children(func() {
		for _, r := range aiIntroRoles {
			on := p.role == r.key
			b := ui.ButtonBase(c.Key("role-"+r.key)).Label(r.label).Row().AlignItems(ui.Center).Gap(6).Padding(6, 12).MinHeight(32).Radius(7).TextColor(t.TextMuted).Transition(motionState)
			if on {
				b.Background(t.Surface).TextColor(t.Text)
			} else if b.Hovered() {
				b.TextColor(t.Text)
			}
			b.FocusRing(b.FocusVisible())
			touchTarget(c, b)
			b.Children(func() {
				ui.Text(c, r.label).FontSize(13).FontWeight(500)
				if r.key == mine {
					ui.Text(c, "peranmu").Font(FontMono).FontSize(10).TextColor(t.Accent)
				}
			})
			if b.Clicked() {
				p.role = r.key
			}
		}
	})
	ui.Column(c.Key("ai-examples-" + p.role)).FillWidth().Gap(10).Children(func() {
		for i, ex := range aiIntroExamples[p.role] {
			ui.Row(c.Key(i)).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
				ui.Row(c).Size(24, 24).Shrink(0).Center().Radius(12).Background(t.SurfaceHover).Margin(2, 0, 0, 0).Children(func() {
					ui.Icon(c, spaceIcon("chat")).Size(13, 13).TextColor(t.TextMuted)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, "“"+ex.say+"”").FontSize(13).LineHeight(1.45).Padding(8, 12).Radius(12, 12, 12, 4).Background(t.SurfaceHover).Border(1, t.Border)
					ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Icon(c, spaceIcon("check")).Size(13, 13).TextColor(t.TextMuted)
						ui.Text(c, ex.does).FontSize(12).TextColor(t.TextMuted)
						if ex.note != "" {
							ui.Text(c, ex.note).FontSize(11).TextColor(t.TextMuted).Padding(1, 6).Radius(4).Border(1, t.Border)
						}
					})
				})
			})
		}
	})
	ui.Row(c.Key("ai-settings")).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
		ui.Icon(c, spaceIcon("settings")).Size(15, 15).Shrink(0).TextColor(t.TextMuted).Margin(2, 0, 0, 0)
		muted(c, aiSettingsNote).FontSize(13).Grow(1).MinWidth(0)
	})
	ui.Column(c.Key("ai-safety")).FillWidth().Gap(8).Padding(12, 14).Radius(10).Background(spaceMix(t.Success, t.Surface, .9)).Border(1, spaceMix(t.Success, t.Border, .7)).Children(func() {
		for _, s := range aiSafety {
			ui.Row(c.Key(s.icon)).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
				ui.Icon(c, spaceIcon(s.icon)).Size(15, 15).Shrink(0).TextColor(t.Success).Margin(2, 0, 0, 0)
				ui.Text(c, s.text).FontSize(13).Grow(1).MinWidth(0)
			})
		}
	})
	ui.Row(c.Key("ai-brief")).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
		ui.Icon(c, spaceIcon("send")).Size(15, 15).Shrink(0).TextColor(t.TextMuted).Margin(2, 0, 0, 0)
		muted(c, "Begitu terhubung, Space mengirim brief singkat sesuai peranmu ke AI-mu, jadi kamu tidak perlu menjelaskan apa itu Space.").FontSize(13).Grow(1).MinWidth(0)
	})
}

// aiIntroFoot is the intro's actions: Pelajari, Nanti saja and Mulai
// hubungkan.
func (a *App) aiIntroFoot(c *ui.Context) {
	t := c.Theme()
	learn := ui.ButtonBase(c.Key("ai-learn")).Label("Pelajari Hubungkan AI").Row().AlignItems(ui.Center).Gap(6).MinHeight(36).Padding(0, 4).TextColor(t.Accent)
	learn.FocusRing(learn.FocusVisible())
	touchTarget(c, learn)
	learn.Children(func() {
		ui.Icon(c, spaceIcon("book")).Size(15, 15)
		ui.Text(c, "Pelajari").FontSize(13).FontWeight(500)
	})
	if learn.Clicked() {
		a.aiLearn(c)
	}
	ui.Box(c.Key("ai-foot-gap")).Grow(1)
	if spaceButton(c.Key("ai-later"), "Nanti saja", "", false).Border(1, t.Border).Clicked() {
		a.closeAIFlow()
	}
	if primarySpaceButton(c.Key("ai-start"), "Mulai hubungkan", "right").Clicked() {
		a.integrations.step = aiStepPick
	}
}

// aiLogoStack draws the marks of keys overlapping, as the sidebar's entry
// and Menu's row show the AIs.
func aiLogoStack(c *ui.Context, keys []string, size float32) {
	ui.Row(c.Key("ai-stack")).Shrink(0).AlignItems(ui.Center).Children(func() {
		for i, k := range keys {
			m := ui.Row(c.Key(i)).Shrink(0)
			if i > 0 {
				m.Margin(0, 0, 0, -size*.3)
			}
			m.Children(func() { aiAgentMark(c.Key("m"+k), k, "", size) })
		}
	})
}

// aiConnectedKeys are the marks of the member's AIs, each once, in the
// list's order; an unnamed AI shows as Lainnya.
func (a *App) aiConnectedKeys() []string {
	var out []string
	for _, conn := range a.integrations.conns {
		k := conn.Agent
		if _, ok := aiAgentInfo[k]; !ok {
			k = api.AIAgentOther
		}
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// aiSidebarEntry is option A's entry above Panduan: "Hubungkan AI" with
// the AIs' marks while none is connected, "AI terhubung · N" with a list
// beside it once one is.
func (a *App) aiSidebarEntry(c *ui.Context, collapsed bool) {
	if !a.aiPromoAvailable() {
		return
	}
	t := c.Theme()
	n, known := a.aiConnectedCount()
	connected := known && n > 0
	label := "Hubungkan AI"
	if connected {
		label = fmt.Sprintf("AI terhubung · %d", n)
	}
	b := ui.ButtonBase(c.Key("ai-entry")).Label(label).Tooltip(label).FillWidth().Row().AlignItems(ui.Center).Gap(10).Shrink(0).Radius(10).Transition(motionState)
	if collapsed {
		b.Justify(ui.Center).Height(36)
	} else {
		b.Height(40).Padding(0, 10)
	}
	switch {
	case connected:
		b.TextColor(t.TextMuted)
		if a.aiPromo.popOpen || b.Hovered() {
			b.Background(t.SurfaceHover).TextColor(t.Text)
		}
	default:
		b.Background(accentSoft(t)).Border(1, spaceMix(t.Accent, t.Border, .6)).TextColor(t.Text)
		if b.Hovered() {
			b.Background(spaceMix(t.Accent, t.Surface, .8))
		}
	}
	b.FocusRing(b.FocusVisible())
	b.Children(func() {
		if collapsed {
			if connected {
				aiAgentMark(c, a.aiConnectedKeys()[0], "", 22)
			} else {
				ui.Icon(c, spaceIcon("spark")).Size(16, 16).TextColor(t.Accent)
			}
			return
		}
		if connected {
			ui.Box(c.Key("live")).Size(8, 8).Shrink(0).Radius(4).Background(t.Success)
			ui.Text(c, label).FontSize(14).Grow(1).MinWidth(0).MaxLines(1)
			aiLogoStack(c, a.aiConnectedKeys(), 18)
			return
		}
		aiLogoStack(c, aiAgentChoiceOrder[:4], 20)
		ui.Text(c, label).FontSize(14).FontWeight(500).Grow(1).MinWidth(0).MaxLines(1)
	})
	if b.Clicked() {
		if connected {
			a.aiPromo.popOpen = !a.aiPromo.popOpen
		} else {
			a.openAIIntro()
		}
	}
	if connected {
		a.aiConnectedPopover(c, b)
	}
}

// aiConnectedPopover lists the member's AIs and when each last used
// Space, with Hubungkan AI lain, Kelola (Pengaturan → Integrasi, where
// Riwayat and Putuskan are) and Pelajari.
func (a *App) aiConnectedPopover(c *ui.Context, anchor ui.Element) {
	t := c.Theme()
	ui.PopoverBase(c.Key("ai-connected"), anchor, &a.aiPromo.popOpen, func(panel ui.Element) {
		popPanel(panel, 0)
		panel.Width(320).Padding(12).Gap(4).Radius(12).Background(t.Surface).Border(1, t.Border).Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, .35)).MarginStart(18).Label("AI terhubung")
		ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(4, 8, 8, 8).Children(func() {
			ui.Text(c, "AI terhubung").FontSize(15).FontWeight(600).Grow(1)
			muted(c, "sebatas hakmu").FontSize(12)
		})
		now := c.Now()
		for _, conn := range a.integrations.conns {
			_, line, _ := aiStatus(conn, now)
			ui.Row(c.Key(conn.ID.String())).FillWidth().Gap(10).AlignItems(ui.Center).Padding(6, 8).Children(func() {
				aiAgentMark(c, conn.Agent, conn.Name, 32)
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, conn.Name).FontSize(13).FontWeight(500).MaxLines(1)
					ui.Text(c, line).FontSize(12).TextColor(t.TextMuted).MaxLines(1)
				})
			})
		}
		ui.Box(c).FillWidth().Height(1).Background(t.Border).Margin(6, 0, 2, 0)
		if navRow(c.Key("ai-more"), "Hubungkan AI lain", false, false, iconLead(c, "plus"), "", false, nil).Clicked() {
			a.openAIPick()
		}
		if navRow(c.Key("ai-manage"), "Kelola, Riwayat, Putuskan", false, false, iconLead(c, "settings"), "", false, nil).Clicked() {
			a.aiPromo.popOpen = false
			a.openSettings("Integrasi", "")
		}
		if navRow(c.Key("ai-learn-pop"), "Pelajari Hubungkan AI", false, false, iconLead(c, "book"), "", false, nil).Clicked() {
			a.aiLearn(c)
		}
	})
}

// aiMenuRow is the phone's row on top of Menu: Hubungkan AI, or what is
// connected, which opens Pengaturan → Integrasi.
func (a *App) aiMenuRow(c *ui.Context) {
	if !a.aiPromoAvailable() {
		return
	}
	t := c.Theme()
	n, known := a.aiConnectedCount()
	connected := known && n > 0
	label, detail := "Hubungkan AI", "Claude, ChatGPT, Gemini, Muse"
	keys := aiAgentChoiceOrder[:4]
	if connected {
		label = fmt.Sprintf("AI terhubung · %d", n)
		keys = a.aiConnectedKeys()
		names := make([]string, 0, n)
		for _, conn := range a.integrations.conns {
			names = append(names, conn.Name)
		}
		detail = strings.Join(names, ", ") + " · Riwayat, Putuskan"
	}
	b := ui.ButtonBase(c.Key("ai-menu-row")).Label(label).FillWidth().Row().AlignItems(ui.Center).Gap(12).Padding(12, 14).MinHeight(64).Radius(14).Background(t.Surface).Border(1, t.Border)
	if !connected {
		b.Background(accentSoft(t)).Border(1, spaceMix(t.Accent, t.Border, .6))
	}
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.FocusRing(b.FocusVisible()).Children(func() {
		aiLogoStack(c, keys, 24)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, label).FontSize(15).FontWeight(500).MaxLines(1)
			ui.Text(c, detail).FontSize(12).TextColor(t.TextMuted).MaxLines(1)
		})
		ui.Icon(c, spaceIcon("right")).Size(16, 16).TextColor(t.TextMuted)
	})
	if b.Clicked() {
		if connected {
			a.openSettings("Integrasi", "")
		} else {
			a.openAIIntro()
		}
	}
}

// aiFlowRoot draws Hubungkan AI over the window wherever it was opened.
func (a *App) aiFlowRoot(c *ui.Context) {
	if a.integrations.open {
		a.aiFlowDialog(c)
	}
}
