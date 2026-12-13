package appui

import (
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
)

// On a phone the tour's first step is the bottom bar, not the sidebar, and
// its card does not cover the bar it lights (demo 1.0.5 #13).
func TestTourPhoneFirstStepIsBottomBar(t *testing.T) {
	steps := tourStepsFor(api.GuideRoleKadiv, func(string) bool { return true }, true)
	if steps[0].title != "Navigasi bawah" || steps[0].target != "sidebar" {
		t.Fatalf("phone first step %+v", steps[0])
	}
	if desk := tourSteps(api.GuideRoleKadiv, func(string) bool { return true }); desk[0].title != "Sidebar" {
		t.Fatalf("desktop first step %+v", desk[0])
	}
	h, _ := onbHarness(t, api.RoleMember, api.OnboardWelcome, api.OnboardChecklistHidden)
	h.tt.SetSize(390, 844)
	h.settle()
	h.app.startTour()
	h.tt.Advance(time.Second)
	h.tt.Frame()
	h.want("Navigasi bawah")
	h.dontWant("Sidebar")
	nav, ok := h.app.onb.targets["mobile-nav"]
	if !ok {
		t.Fatal("bottom bar not measured")
	}
	if !h.tt.HasText("Lewati") {
		t.Fatal("tour card not shown")
	}
	r, ok := h.tt.Find("Lewati tur")
	if !ok {
		t.Fatal("Lewati tur not found")
	}
	if r.Y+r.H > nav.Y {
		t.Fatalf("tour card (to y=%v) covers the bottom bar at y=%v", r.Y+r.H, nav.Y)
	}
}

// Lainnya is the phone's profile menu: Panduan, Ulangi tur and the welcome
// replay are there (demo 1.0.5 #14).
func TestLainnyaHasPanduanAndReplays(t *testing.T) {
	h, _ := onbHarness(t, api.RoleMember, api.OnboardWelcome, api.OnboardChecklistHidden)
	h.tt.SetSize(390, 844)
	h.app.navigate(PathLainnya)
	h.settle()
	for _, s := range []string{"Panduan", "Ulangi tur", "Ulangi sambutan Ace"} {
		h.want(s)
	}
	// The menu is longer than a phone (Refleksi, List hari-H): scroll to
	// the profile part, as a member does.
	h.tt.Scroll(195, 500, 0, 2000)
	h.tt.Frame()
	h.click("Ulangi tur")
	h.settle()
	if !h.app.onb.tour.open {
		t.Fatal("Ulangi tur did not open the tour")
	}
	h.app.endTour()
	h.app.navigate(PathLainnya)
	h.settle()
	// The last row of Lainnya is under the bottom bar until the page is
	// scrolled, as a finger would.
	h.tt.Scroll(195, 400, 0, 2000)
	h.settle()
	h.click("Ulangi sambutan Ace")
	h.settle()
	if !h.app.onb.welcome || h.app.onb.ace.step != 0 {
		t.Fatalf("welcome replay: welcome=%v step=%d", h.app.onb.welcome, h.app.onb.ace.step)
	}
	h.want("1 DARI 3 · PROFIL")
	h.app.navigate(PathLainnya)
	h.app.onb.welcome = false
	h.settle()
	h.click("Panduan")
	h.settle()
	if h.app.router.Path() != PathPanduan {
		t.Fatalf("Panduan opened %q", h.app.router.Path())
	}
}

// The admin account can replay the tour, as kadiv, to review it, and has
// Panduan in the sidebar (demo 1.0.5 #5).
func TestAdminReplaysTour(t *testing.T) {
	h, _ := onbHarness(t, api.RoleMember)
	h.app.user.Kind = api.AccountOrganizationAdmin
	h.app.access.spaces[0].Roles = nil
	h.tt.SetSize(1440, 900)
	h.settle()
	if h.app.onboardingActive() {
		t.Fatal("onboarding active for the admin")
	}
	if !h.app.tourAvailable() {
		t.Fatal("tour not available to the admin")
	}
	if h.app.welcomeAvailable() {
		t.Fatal("welcome offered to the admin")
	}
	h.want("Panduan")
	h.click("Menu profil")
	h.settle()
	h.want("Ulangi tur")
	h.dontWant("Ulangi sambutan Ace")
	h.click("Ulangi tur")
	h.settle()
	if !h.app.onb.tour.open || h.app.onb.tour.role != api.GuideRoleKadiv {
		t.Fatalf("admin tour %+v", h.app.onb.tour)
	}
	h.tt.Advance(time.Second)
	h.tt.Frame()
	h.want("TUR UNTUK KADIV")
}

// Linking WhatsApp from Ace's card moves the card on, without a toast over
// it (demo 1.0.5 #16).
func TestAceWAStepAdvancesWhenLinked(t *testing.T) {
	h, _ := onbHarness(t, api.RoleMember)
	h.tt.SetSize(390, 844)
	h.settle()
	if !h.app.aceCardOpen() {
		t.Fatal("Ace's card not open")
	}
	steps := h.app.aceSteps()
	h.app.onb.ace.step = 1
	if steps[1] != aceStepWA {
		t.Fatalf("steps %v", steps)
	}
	h.app.aceLinkedWA()
	if h.app.onb.ace.step != 2 || !h.app.onb.data.WhatsAppLinked {
		t.Fatalf("after link: step %d linked %v", h.app.onb.ace.step, h.app.onb.data.WhatsAppLinked)
	}
	// On another step, a link does not move the card.
	h.app.aceLinkedWA()
	if h.app.onb.ace.step != 2 {
		t.Fatalf("moved from step %d", h.app.onb.ace.step)
	}
}
