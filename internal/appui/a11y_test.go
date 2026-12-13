package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
)

// What a screen reader gets of the signed-in window (MyGo's Tester.Access,
// v0.11): no button goes without a name, and a search box reads as a
// search field.
func TestShellAccessible(t *testing.T) {
	f := newFake(api.AccountPerson)
	f.valid["tok"] = true
	h := newHarness(t, f, "tok")
	h.app.Start()
	h.settle()
	if h.app.screen != screenShell {
		t.Fatalf("screen %d", h.app.screen)
	}
	unnamed := func(page string) {
		for _, a := range h.tt.AccessAll() {
			if a.Role == ui.RoleButton && a.Name == "" && a.Bounds.W > 0 {
				t.Errorf("%s: a button at %v has no name", page, a.Bounds)
			}
		}
	}
	unnamed("Untukku")
	h.app.navigate(PathPengaturan)
	h.settle()
	unnamed("Pengaturan")
	find, ok := h.tt.Access("Cari pengaturan")
	if !ok {
		t.Fatalf("no settings search in %q", h.tt.Texts())
	}
	if !find.Search || find.Placeholder != "Cari pengaturan…" {
		t.Errorf("settings search %+v", find)
	}
}
