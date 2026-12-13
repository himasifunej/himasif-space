package appui

import (
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

func knowledgeFixture(canEdit bool) knowledgeUIState {
	now := time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC)
	return knowledgeUIState{
		loaded: true,
		page: api.Knowledge{Version: 2, UpdatedAt: now, UpdatedBy: "Kadiv Uji", CanEdit: canEdit, Pending: 1,
			Body: "# Pengetahuan HIMASIF\n\nPembuka halaman uji.\n\n## Medhum\n\n- **Medhum bukan divisi.** Alur bersama Humas dan Mediatek.\n- Tenggat desain = posting dikurangi 2 hari.\n"},
		proposals: []api.KnowledgeProposal{{ID: id.New(), Section: "Kontak sekretariat", Body: "Sekretariat di gedung uji.", Reason: "data dummy",
			Status: "pending", ProposedBy: "Anggota Uji", Via: "Muse", CreatedAt: now}},
		versions: []api.KnowledgeVersion{{Version: 2, Summary: "Medhum", Source: "app", Author: "Kadiv Uji", CreatedAt: now},
			{Version: 1, Summary: "Isi awal dari Space", Source: "seed", CreatedAt: now.Add(-time.Hour)}},
		needsLoaded: true, needsDays: 7,
		needs: api.AINeeds{Groups: []api.AINeedGroup{{Pattern: "unggah foto bukti", Kind: "request", Count: 3, People: 2, LastAt: now,
			Examples: []string{"Ingin unggah foto bukti tugas dari chat."}}}},
	}
}

// #112: Pengetahuan HIMASIF reads the page for everyone; an editor (BPH,
// kadiv) sees AI proposals with Terima/Tolak, Sunting and the history, and
// Kebutuhan AI. At desktop and phone widths.
func TestKnowledgePage(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		for _, editor := range []bool{true, false} {
			h := redesignHarness(t)
			h.tt.SetSize(size[0], size[1])
			h.app.knowledge = knowledgeFixture(editor)
			h.app.chrome.settingsDetail = true
			h.openSettings("Pengetahuan")
			h.tt.Frame()
			for _, want := range []string{"Pengetahuan HIMASIF", "Medhum bukan divisi. Alur bersama Humas dan Mediatek.", "Riwayat versi"} {
				if _, ok := h.tt.Find(want); !ok {
					t.Errorf("%v editor=%v: no %q in %q", size, editor, want, h.tt.Texts())
				}
			}
			for _, s := range h.tt.Texts() {
				if strings.Contains(s, "**") {
					t.Errorf("Markdown marks drawn: %q", s)
				}
			}
			queue := "Usulan dari AI (1)"
			if size[0] < 600 {
				queue = "Usulan dari AI · 1 dari 1"
			}
			for _, want := range []string{queue, "Setujui", "Tolak", "Sunting"} {
				if _, ok := h.tt.Find(want); ok != editor {
					t.Errorf("%v editor=%v: %q shown=%v", size, editor, want, ok)
				}
			}
			groups := h.app.settingsGroups()
			offered := false
			for _, g := range groups {
				for _, e := range g.entries {
					offered = offered || e.key == "Kebutuhan AI"
				}
			}
			if offered != editor {
				t.Errorf("Kebutuhan AI offered=%v for editor=%v", offered, editor)
			}
		}
		h := redesignHarness(t)
		h.tt.SetSize(size[0], size[1])
		h.app.knowledge = knowledgeFixture(true)
		h.app.chrome.settingsDetail = true
		h.openSettings("Kebutuhan AI")
		h.tt.Frame()
		for _, want := range []string{"Kebutuhan AI", "unggah foto bukti", "diminta anggota"} {
			if _, ok := h.tt.Find(want); !ok {
				t.Errorf("%v: no %q in needs page %q", size, want, h.tt.Texts())
			}
		}
	}
}

// A proposal shows what it changes against the section on the page now.
func TestKnowledgeDiff(t *testing.T) {
	body := "# P\n\n## Cara pinjam ruang\n\n1. Isi form.\n2. Minta tanda tangan.\n\n## Lain\n\nx\n"
	if got := knowledgeSection(body, "cara pinjam ruang"); got != "1. Isi form.\n2. Minta tanda tangan." {
		t.Fatalf("section %q", got)
	}
	d := knowledgeDiff(knowledgeSection(body, "Cara pinjam ruang"), "1. Isi form.\n2. Bawa KTM ketua acara.\n2. Minta tanda tangan.")
	ops := ""
	for _, l := range d {
		ops += map[int]string{0: "=", 1: "+", -1: "-"}[l.op]
	}
	if ops != "=+=" {
		t.Errorf("diff %q: %+v", ops, d)
	}
	if got := knowledgeDiff("a", "b"); len(got) != 2 || got[0].op != -1 || got[1].op != 1 {
		t.Errorf("replace diff %+v", got)
	}
}
