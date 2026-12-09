package appui

import "testing"

// The sidebar separates the Space brand from the period picker, and marks
// each Space with its division's logo (the owner's 1.0.1 decision; canvas
// A's letter tiles are gone). The rendered frame is checked directly.
func TestSidebarBrandGapAndSpaceTile(t *testing.T) {
	h := newChromeHarness(t, nil)
	space := testAuthorizedSpace(h.app, h.api.divisions[0])
	h.app.router.Push(PathSpaces)
	h.tt.SetSize(1280, 900)
	h.tt.Frame()

	brand, ok := h.tt.Find("Ruang Kerja HIMASIF")
	if !ok {
		t.Fatalf("no Space brand; texts %q", h.tt.Texts())
	}
	p := h.app.period()
	if p == nil {
		t.Fatal("no selected period")
	}
	picker, ok := h.tt.Find(periodLabel(*p))
	if !ok {
		t.Fatalf("no period picker; texts %q", h.tt.Texts())
	}
	// The brand row's 12 px bottom padding separates it from the picker; a
	// growing spacer would leave hundreds of pixels.
	gap := picker.Y - (brand.Y + brand.H)
	t.Logf("brand %+v, picker %+v, gap %.1f", brand, picker, gap)
	if gap < 8 || gap > 30 {
		t.Errorf("period picker sits %.1f px below the brand; want about 12", gap)
	}

	row, ok := h.tt.Find(space.Name)
	if !ok {
		t.Fatalf("no %q row; texts %q", space.Name, h.tt.Texts())
	}
	color, least := logoColor(t, space.Divisions[0].Slug)
	if n := logoPixels(h.tt.Image(), color, int(row.X), int(row.Y+row.H/2)-12, 40, 24); n < least {
		t.Errorf("%q shows %d logo pixels beside the name; want the Mediatek logo", space.Name, n)
	}
}
