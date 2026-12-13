package appui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Live check 1.0.7, BPH › Anggota: the tab's first frame showed the cards
// before the table, and the table cut a lone "Lihat tugas" to "Liha…".
// The first frame decides by memberPageWidth's estimate, as nothing has a
// size yet; at every width it lands on the side of the table's 900 that
// the laid-out page does, and the button is as wide as its words.
func TestMembersFirstFrameAndLihatTugas(t *testing.T) {
	for _, size := range []struct {
		w, h      int
		collapsed bool
		table     bool
	}{{1440, 900, false, true}, {1280, 800, false, true}, {1280, 800, true, true}, {1100, 800, false, false}, {1100, 800, true, true}, {1024, 768, false, false}, {900, 900, false, false}, {390, 844, false, false}} {
		name := fmt.Sprintf("%dx%d collapsed=%v", size.w, size.h, size.collapsed)
		var est float32
		n := 0
		var app *App
		h := newChromeHarnessAfterView(t, nil, func(c *ui.Context) {
			if app == nil {
				return
			}
			// A fresh element each frame: no bounds yet, as the panel on
			// the tab's first frame.
			n++
			est = app.memberPageWidth(c, ui.Box(c.Key(fmt.Sprint("probe-", n))).Absolute().Size(0, 0))
		})
		app = h.app
		h.app.chrome.preferences.SidebarCollapsed = size.collapsed
		h.tt.SetSize(size.w, size.h)
		d := h.api.divisions[0]
		testAuthorizedSpace(h.app, d)
		h.app.access.members = memberManagementState{division: d.ID, loaded: true, members: []api.Member{
			{UserID: id.New(), DisplayName: "Nara Tekno", Role: api.RoleMember},
			{UserID: id.New(), DisplayName: "Bima Konten", Role: api.RoleMember},
		}}
		h.app.router.Push(PathSpaces)
		h.app.chrome.tab = "Anggota"
		h.tt.Frame()
		table := slices.Contains(h.tt.Texts(), "Beban aktif")
		if table != size.table {
			t.Fatalf("%s: table = %v, want %v", name, table, size.table)
		}
		if first := !isMobileWidth(size.w) && est >= 900; first != table {
			t.Fatalf("%s: first frame estimates %v (table %v); the page settles on table %v", name, est, first, table)
		}
		if !table {
			continue
		}
		r, ok := h.tt.Find("Lihat tugas Nara Tekno")
		if !ok {
			t.Fatalf("%s: no Lihat tugas; texts %q", name, h.tt.Texts())
		}
		// Icon 16, gap, the words at 13 px (about 66), padding 10 + 10.
		if r.W < 108 {
			t.Fatalf("%s: Lihat tugas is %v wide: its words are cut", name, r.W)
		}
	}
}

func isMobileWidth(w int) bool { return w < mobileMaxWidth }
