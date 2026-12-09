package appui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Muted and faint text reach WCAG AA (4.5:1) on the page, a card and a
// hovered row in every theme: both defaults and every palette, dark and
// light (audit A-01: faint was 2.66–3.72:1; A-02: light muted on a
// hovered row 4.21:1).
func TestTextTokensReachContrastAA(t *testing.T) {
	type theme struct {
		name string
		t    *ui.Theme
	}
	var themes []theme
	for _, dark := range []bool{true, false} {
		mode := map[bool]string{true: "gelap", false: "terang"}[dark]
		themes = append(themes, theme{"bawaan " + mode, spaceTheme(dark, "", false)})
		for _, p := range spacePalettes {
			themes = append(themes, theme{p.name + " " + mode, paletteTheme(dark, Preferences{Palette: p.key})})
		}
		// A custom accent must not change the text tokens' contrast.
		themes = append(themes, theme{"aksen kustom " + mode, paletteTheme(dark, Preferences{Accent: "#123456", Palette: "sakura"})})
	}
	for _, th := range themes {
		muted, light := th.t.TextMuted, faint(th.t)
		line := th.name + ":"
		for i, ground := range textGrounds(th.t) {
			name := [...]string{"latar", "kartu", "hover"}[i]
			m, f := spaceContrast(muted, ground), spaceContrast(light, ground)
			line += fmt.Sprintf(" %s muted %.2f faint %.2f;", name, m, f)
			if m < textContrastMin || f < textContrastMin {
				t.Errorf("%s on %s: muted %.2f:1, faint %.2f:1, want ≥ %.1f:1", th.name, name, m, f, textContrastMin)
			}
		}
		t.Log(line)
		// faint stays at most as strong as muted: the hierarchy holds.
		if spaceContrast(light, th.t.Background) > spaceContrast(muted, th.t.Background)+1e-9 {
			t.Errorf("%s: faint is stronger than muted", th.name)
		}
	}
}

// A theme whose muted text already reads keeps its colour exactly.
func TestReadableMutedKeepsGoodColours(t *testing.T) {
	dark := spaceTheme(true, "", false)
	if dark.TextMuted != ui.Hex("#aaa294") {
		t.Fatalf("dark muted changed to %+v", dark.TextMuted)
	}
	light := spaceTheme(false, "", false)
	if light.TextMuted == ui.Hex("#6d6c60") {
		t.Fatal("light muted kept its 4.21:1 on a hovered row")
	}
}
