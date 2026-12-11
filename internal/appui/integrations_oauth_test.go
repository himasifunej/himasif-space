package appui

import (
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
)

// An AI connected with OAuth has no token hint: the list names it by its
// AI and the way it connected.
func TestAIConnectionTag(t *testing.T) {
	if got := aiConnectionTag(api.AIConnection{Kind: "oauth", Name: "Muse"}); got != "lewat Izinkan (OAuth)" {
		t.Fatalf("oauth %q", got)
	}
	if got := aiConnectionTag(api.AIConnection{Kind: "token", Name: "Mus", TokenHint: "-aQ8"}); got != "…-aQ8" {
		t.Fatalf("token %q", got)
	}
}
