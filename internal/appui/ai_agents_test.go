package appui

import (
	"bytes"
	"os"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
)

// Muse is drawn with its traced mark (#120), not the "MU" monogram, and
// the OAuth Izinkan page serves the same file.
func TestMuseMark(t *testing.T) {
	if m := aiAgentInfo[api.AIAgentMuse].mono; m != "" {
		t.Fatalf("Muse still has the monogram %q", m)
	}
	if w, h := aiLogoMuse.Size(); w != 148 || h != 148 {
		t.Fatalf("muse.svg is %v×%v, want the PNG's 148×148", w, h)
	}
	for _, name := range []string{"claude.svg", "openai-blossom-black.svg", "muse.svg"} {
		app, err := aiLogoFiles.ReadFile("assets/ai/" + name)
		if err != nil {
			t.Fatal(err)
		}
		srv, err := os.ReadFile("../server/ai_logos/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(bytes.ReplaceAll(app, []byte("\r"), nil), bytes.ReplaceAll(srv, []byte("\r"), nil)) {
			t.Errorf("%s differs between appui and the server's ai_logos", name)
		}
	}
}

// Gemini is its 2025 star (#134): the server serves Google's SVG, the app
// draws the same file rendered, since MyGo cannot draw its blur filters.
func TestGeminiMark(t *testing.T) {
	if w, h := aiLogoGemini().Size(); w != 128 || h != 128 {
		t.Fatalf("gemini.png is %v×%v, want 128×128", w, h)
	}
	srv, err := os.ReadFile("../server/ai_logos/gemini.svg")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`viewBox="0 0 65 65"`, "#FC413D", "#FFE432", "#00B95C", "feGaussianBlur"} {
		if !bytes.Contains(srv, []byte(want)) {
			t.Errorf("the server's gemini.svg is not the 2025 star: no %q", want)
		}
	}
}
