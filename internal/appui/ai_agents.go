package appui

import (
	"bytes"
	"embed"
	"image/png"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
)

// The AIs Pengaturan → Integrasi offers, with their marks. The logos are
// the brands' own files (assets/SOURCES.md), drawn unchanged: Claude from
// Simple Icons in its brand color, Gemini's 2025 star (a PNG rendered from
// Google's SVG, whose blurred colors MyGo's SVG cannot draw), the OpenAI Blossom from
// OpenAI's logo pack in black or white as provided, Muse traced from the
// owner's PNG (muse-source.png). "Lainnya" gets a plain icon.

//go:embed assets/ai/*.svg
var aiLogoFiles embed.FS

func aiLogo(name string) *ui.SVG {
	b, err := aiLogoFiles.ReadFile("assets/ai/" + name)
	if err != nil {
		panic(err)
	}
	return ui.MustParseSVG(b)
}

var (
	aiLogoClaude       = aiLogo("claude.svg")
	aiLogoOpenAIBlack  = aiLogo("openai-blossom-black.svg")
	aiLogoOpenAIWhite  = aiLogo("openai-blossom-white.svg")
	aiLogoMuse         = aiLogo("muse.svg")
	aiBrandClaude      = ui.Hex("#D97757") // Simple Icons "claude"
	aiAgentChoiceOrder = api.AIAgents
	// aiMuseOnDark is Muse's blue lightened for dark themes: the traced
	// gradient's dark end is 2.5:1 on a dark surface, this is 5.8:1.
	aiMuseOnDark = ui.Hex("#4C94FF")
)

//go:embed assets/ai/gemini.png
var aiLogoGeminiPNG []byte

// aiLogoGemini is Gemini's star, decoded the first time a page shows it.
var aiLogoGemini = sync.OnceValue(func() *ui.Bitmap {
	img, err := png.Decode(bytes.NewReader(aiLogoGeminiPNG))
	if err != nil {
		panic("appui: invalid embedded Gemini logo: " + err.Error())
	}
	return ui.NewBitmap(FitImage(img, logoSide))
})

// aiAgent is how the page speaks of one AI: its name, the monogram drawn
// when it has no logo, where its key goes, and how its member connects it.
type aiAgent struct {
	key, label, mono string
	// where says where an API key is pasted, after "tempel di".
	where string
	// oauthSteps are the connector's steps under the server address on
	// the Izinkan way, for AIs that add a server themselves; Muse is sent
	// a prompt instead.
	oauthSteps []string
	// keySteps are the same on the API key way, under the address.
	keySteps []string
	// bearerHint says the key goes in as an API key or Bearer token.
	bearerHint bool
}

var aiAgentInfo = map[string]aiAgent{
	api.AIAgentMuse: {key: api.AIAgentMuse, label: "Muse", where: "halaman connect Muse (jalur API key / Bearer)"},
	api.AIAgentClaude: {key: api.AIAgentClaude, label: "Claude", where: "connector Claude",
		oauthSteps: []string{
			"Di Claude: Pengaturan → Connectors → Tambah connector khusus. Isi nama Space dan alamat server di atas.",
			"Tekan Hubungkan. Claude membuka halaman Izinkan Space: masuk bila diminta, periksa izinnya, lalu tekan Izinkan.",
		},
		keySteps: []string{
			"Di Claude: Pengaturan → Connectors → Tambah connector khusus. Isi nama Space dan alamat server di atas.",
			"Pilih masuk dengan API key atau header Authorization: Bearer, lalu tempel key di bawah.",
		}},
	api.AIAgentChatGPT: {key: api.AIAgentChatGPT, label: "ChatGPT", where: "connector ChatGPT",
		oauthSteps: []string{
			"Di ChatGPT: Pengaturan → Apps & Connectors → Advanced → Developer mode, lalu Buat connector. Isi alamat server di atas dan pilih OAuth.",
			"ChatGPT membuka halaman Izinkan Space: masuk bila diminta, periksa izinnya, lalu tekan Izinkan.",
		},
		keySteps: []string{
			"Di ChatGPT: Pengaturan → Apps & Connectors → Advanced → Developer mode, lalu Buat connector. Isi alamat server di atas.",
			"Pilih masuk dengan API key atau Bearer token, lalu tempel key di bawah.",
		}},
	api.AIAgentGemini: {key: api.AIAgentGemini, label: "Gemini", where: "pengaturan server MCP Gemini", bearerHint: true,
		oauthSteps: []string{
			"Tambahkan alamat server di atas sebagai server MCP di Gemini (mis. Gemini CLI).",
			"Saat Gemini meminta masuk, halaman Izinkan Space terbuka: masuk bila diminta, lalu tekan Izinkan.",
		}},
	api.AIAgentOther: {key: api.AIAgentOther, label: "Lainnya", mono: "AI", where: "pengaturan server MCP AI-mu", bearerHint: true,
		oauthSteps: []string{
			"Tambahkan alamat server di atas sebagai server MCP di AI-mu, dengan masuk lewat OAuth.",
			"AI-mu membuka atau mengirim halaman Izinkan Space: masuk bila diminta, lalu tekan Izinkan.",
		}},
}

// listName is the name a new token of this AI gets in the list: its
// label, but "AI lain" for Lainnya, which names no AI.
func (g aiAgent) listName() string {
	if g.key == api.AIAgentOther {
		return "AI lain"
	}
	return g.label
}

// aiAgentOf is the AI a key names; an unknown or empty key (a connection
// made before 1.1.0) is "Lainnya" under the connection's own name.
func aiAgentOf(key string) aiAgent {
	if a, ok := aiAgentInfo[key]; ok {
		return a
	}
	return aiAgentInfo[api.AIAgentOther]
}

// aiAgentMark draws an AI's mark in a rounded tile of size: its logo, or
// its monogram (the first letters of name for an unknown one).
func aiAgentMark(c *ui.Context, key, name string, size float32) {
	t := c.Theme()
	dark := spaceLuminance(t.Surface) < .35
	tile := ui.Row(c).Size(size, size).Shrink(0).Radius(size/4).Center().Background(t.SurfaceHover).Border(1, t.Border)
	if key == api.AIAgentClaude || key == api.AIAgentGemini || key == api.AIAgentChatGPT || key == api.AIAgentMuse {
		// The light tile under a colored logo on a dark theme would read as
		// a sticker; the logos keep their own color on the theme's surface.
		tile.Background(t.Surface)
	}
	logo := size * .58
	// OpenAI's file keeps the Blossom's clear space inside it (the mark is
	// about half its box), so the file is drawn larger for the same mark.
	blossom := size * .92
	// Muse's mark is wide (its file is square, the stroke a third less
	// high), so it is drawn larger to match the others' weight.
	muse := size * .78
	// Decorative: the chip or row around it names the AI.
	tile.Children(func() {
		switch key {
		case api.AIAgentClaude:
			ui.Icon(c, aiLogoClaude).Size(logo, logo).TextColor(aiBrandClaude)
		case api.AIAgentGemini:
			ui.Image(c, aiLogoGemini()).Size(logo, logo).Fit(ui.Contain)
		case api.AIAgentChatGPT:
			if dark {
				ui.Image(c, aiLogoOpenAIWhite).Size(blossom, blossom).Fit(ui.Contain)
			} else {
				ui.Image(c, aiLogoOpenAIBlack).Size(blossom, blossom).Fit(ui.Contain)
			}
		case api.AIAgentMuse:
			if dark {
				ui.Icon(c, aiLogoMuse).Size(muse, muse).TextColor(aiMuseOnDark)
			} else {
				ui.Image(c, aiLogoMuse).Size(muse, muse).Fit(ui.Contain)
			}
		case api.AIAgentOther:
			ui.Icon(c, spaceIcon("spark")).Size(logo*.85, logo*.85).TextColor(t.TextMuted)
		default:
			mono := aiAgentOf(key).mono
			if key == "" {
				mono = aiMonogram(name)
			}
			ui.Text(c, mono).FontSize(size * .32).Bold().TextColor(t.Text)
		}
	})
}

// aiMonogram is the first two letters of a name, in capitals: "Mus" → "MU".
func aiMonogram(name string) string {
	r := []rune(strings.ToUpper(strings.TrimSpace(name)))
	if len(r) == 0 {
		return "AI"
	}
	return string(r[:min(2, len(r))])
}
