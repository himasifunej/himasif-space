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
	for _, name := range []string{"claude.svg", "gemini.svg", "openai-blossom-black.svg", "muse.svg"} {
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
