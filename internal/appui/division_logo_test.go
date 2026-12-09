package appui

import (
	"bytes"
	"image"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/seed"
)

// Every seeded division has its real logo; BPH has HIMASIF's; Medhum, a
// shared Space and no division, has none, nor does an unknown slug.
func TestEverySeededDivisionHasItsLogo(t *testing.T) {
	want := map[string]*[]byte{
		"bph":      &himasifLogoData,
		"humas":    &humasLogoData,
		"kader":    &kaderisasiLogoData,
		"litbang":  &litbangLogoData,
		"mediatek": &mediatekLogoData,
		"psdm":     &psdmLogoData,
	}
	if len(seed.Divisions) != len(want) {
		t.Fatalf("seed has %d divisions, the table %d", len(seed.Divisions), len(want))
	}
	for _, d := range seed.Divisions {
		data, ok := spaceDivisionLogoData[normalizedSlug(d.Slug)]
		if !ok || want[d.Slug] == nil || !bytes.Equal(data, *want[d.Slug]) {
			t.Errorf("%s: wrong or missing logo", d.Slug)
		}
		if divisionLogo(d.Slug) == nil {
			t.Errorf("%s: no bitmap", d.Slug)
		}
	}
	img, _, err := image.Decode(bytes.NewReader(himasifLogoData))
	if err != nil || img.Bounds().Dx() != 320 || img.Bounds().Dy() != 320 {
		t.Fatalf("HIMASIF logo: %v, %v", err, img.Bounds())
	}
	med, hum := api.Division{Slug: "mediatek"}, api.Division{Slug: "humas"}
	if spaceLogo(api.Space{Name: "Medhum", Kind: api.SpaceShared, Divisions: []api.Division{hum, med}}) != nil {
		t.Error("Medhum took a division's logo")
	}
	if spaceLogo(api.Space{Name: "Medhum", Kind: api.SpaceShared, Divisions: []api.Division{med}}) != nil {
		t.Error("a shared Space of one division took its logo")
	}
	if spaceLogo(api.Space{Name: "Baru", Kind: api.SpaceDivision, Divisions: []api.Division{{Slug: "baru"}}}) != nil {
		t.Error("an unknown division got a logo")
	}
	if spaceLogo(api.Space{Name: "BPH", Kind: api.SpaceDivision, Divisions: []api.Division{{Slug: "bph"}}}) != divisionLogo("bph") {
		t.Error("BPH's Space does not use the HIMASIF logo")
	}
}

// seededSpaces gives the app a Space of every seeded division and Medhum,
// shared by Mediatek and Humas, as a BPH member sees them.
func seededSpaces(h *harness) []api.Space {
	var spaces []api.Space
	var med, hum api.Division
	for _, d := range seed.Divisions {
		div := api.Division{ID: id.New(), Slug: d.Slug, Name: d.Name}
		switch d.Slug {
		case "mediatek":
			med = div
		case "humas":
			hum = div
		}
		spaces = append(spaces, api.Space{ID: id.New(), PeriodID: h.app.periodID, Name: d.Name, Kind: api.SpaceDivision, Divisions: []api.Division{div}, Access: api.AccessMember, Capabilities: []string{api.CapSpaceRead}})
	}
	spaces = append(spaces, api.Space{ID: id.New(), PeriodID: h.app.periodID, Name: "Medhum", Kind: api.SpaceShared, Divisions: []api.Division{hum, med}, Access: api.AccessMember, Capabilities: []string{api.CapSpaceRead}})
	h.app.access.spaces = spaces
	h.app.selectSpace(spaces[0].ID)
	return spaces
}

// logoColor is the color that marks slug's logo: the mean of its
// saturated pixels when it has a share of them (HIMASIF's yellow), else the
// mean of its opaque pixels (Humas' gray). least is how many pixels of it a
// 20 DIP mark shows at least: a few of a vivid color, which nothing else
// in the sidebar has, many of a gray, which a neutral mark has too.
func logoColor(t *testing.T, slug string) (color [3]int, least int) {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(spaceDivisionLogoData[normalizedSlug(slug)]))
	if err != nil {
		t.Fatal(err)
	}
	var all, vivid [3]int
	n, v := 0, 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a < 0xf000 {
				continue
			}
			c := [3]int{int(r >> 8), int(g >> 8), int(bl >> 8)}
			for i := range c {
				all[i] += c[i]
			}
			n++
			if max(c[0], c[1], c[2])-min(c[0], c[1], c[2]) > 60 {
				for i := range c {
					vivid[i] += c[i]
				}
				v++
			}
		}
	}
	if v*20 >= n {
		return [3]int{vivid[0] / v, vivid[1] / v, vivid[2] / v}, 5
	}
	return [3]int{all[0] / n, all[1] / n, all[2] / n}, 80
}

// logoPixels counts the pixels of the w×h box at x, y close to want, the
// mean color of a logo: its artwork drawn there, where a letter tile or a
// neutral mark has none.
func logoPixels(img *image.RGBA, want [3]int, x, y, w, h int) int {
	n := 0
	for py := y; py < y+h; py++ {
		for px := x; px < x+w; px++ {
			if !(image.Point{px, py}.In(img.Bounds())) {
				continue
			}
			c := img.RGBAAt(px, py)
			if abs(int(c.R)-want[0])+abs(int(c.G)-want[1])+abs(int(c.B)-want[2]) < 80 {
				n++
			}
		}
	}
	return n
}

// colorfulPixels counts the saturated pixels in the w×h box at x, y.
func colorfulPixels(img *image.RGBA, x, y, w, h int) int {
	n := 0
	for py := y; py < y+h; py++ {
		for px := x; px < x+w; px++ {
			if !(image.Point{px, py}.In(img.Bounds())) {
				continue
			}
			c := img.RGBAAt(px, py)
			if int(max(c.R, c.G, c.B))-int(min(c.R, c.G, c.B)) > 60 {
				n++
			}
		}
	}
	return n
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// The sidebar marks each division's Space with its logo, drawn as an
// image, and Medhum with a neutral mark: no letter tiles.
func TestSidebarMarksSpacesWithDivisionLogos(t *testing.T) {
	h := newChromeHarness(t, nil)
	spaces := seededSpaces(h)
	h.app.router.Push(PathSpaces)
	h.tt.SetSize(1280, 900)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	for _, letter := range []string{"B", "H", "K", "L", "M", "P", "MH"} {
		for _, s := range h.tt.Texts() {
			if s == letter {
				t.Errorf("letter tile %q still drawn", letter)
			}
		}
	}
	img := h.tt.Image()
	sidebar, ok := h.tt.Find("Ruang Kerja HIMASIF")
	if !ok {
		t.Fatal("no sidebar")
	}
	for _, s := range spaces {
		// The sidebar is drawn before the page, so its row comes first:
		// the row's button, whose mark starts it.
		row, found := h.tt.Find(s.Name)
		if !found || row.X > sidebar.X+200 {
			t.Fatalf("no sidebar row %q", s.Name)
		}
		x, y := int(row.X), int(row.Y+row.H/2)-12
		if s.Kind == api.SpaceShared {
			if n := colorfulPixels(img, x, y, 40, 24); n > 0 {
				t.Errorf("Medhum's mark has %d colorful pixels; want a neutral mark", n)
			}
			continue
		}
		color, least := logoColor(t, s.Divisions[0].Slug)
		n := logoPixels(img, color, x, y, 40, 24)
		t.Logf("%s: %d logo pixels", s.Name, n)
		if n < least {
			t.Errorf("%s's mark has %d pixels of its logo's color; want its logo", s.Name, n)
		}
	}
	captureNativeUI(t, h, "logo-sidebar")
	// Space saya lists them with the same marks.
	h.app.selectSpace(id.Nil)
	h.app.router.Replace(PathSpaces)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	captureNativeUI(t, h, "logo-space-saya")
}

// Identitas space shows the division's own logo, HIMASIF's for BPH, and
// no logo row for Medhum.
func TestIdentitasSpaceShowsDivisionLogo(t *testing.T) {
	h := newChromeHarness(t, nil)
	spaces := seededSpaces(h)
	h.tt.SetSize(1280, 900)
	for _, s := range spaces {
		h.app.selectSpace(s.ID)
		h.openSettings("Space")
		h.tt.Frame()
		if s.Kind == api.SpaceShared {
			h.dontWant("Mengikuti identitas divisi.")
			continue
		}
		row, ok := h.tt.Find("Logo")
		if !ok {
			t.Fatalf("%s: no Logo row; texts %q", s.Name, h.tt.Texts())
		}
		// The 44 px mark sits at the end of the row, right of the page.
		color, least := logoColor(t, s.Divisions[0].Slug)
		n := logoPixels(h.tt.Image(), color, 1280-140, int(row.Y)-20, 120, 64)
		t.Logf("%s: %d logo pixels", s.Name, n)
		// The 44 DIP mark shows about five times the 20 DIP one's.
		if n < 5*least {
			t.Errorf("%s: Identitas space shows %d logo pixels; want its logo", s.Name, n)
		}
		if s.Divisions[0].Slug == "bph" {
			captureNativeUI(t, h, "logo-identitas-bph")
		}
		if s.Divisions[0].Slug == "mediatek" {
			captureNativeUI(t, h, "logo-identitas-mediatek")
		}
	}
}
