package ai

import (
	"strings"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
)

func TestNoteBlocks(t *testing.T) {
	in := "## Eval TM 1\nKonsumsi telat.\n\n- satu\n- dua\n- [ ] cek vendor\n- [x] bayar\n1. pertama\n2) kedua\n> penting\n---\n#bukan judul"
	got := NoteBlocks(in)
	want := []string{api.BlockHeading, api.BlockParagraph, api.BlockBulletedList, api.BlockChecklist, api.BlockNumberedList, api.BlockCallout, api.BlockDivider, api.BlockParagraph}
	if len(got) != len(want) {
		t.Fatalf("blocks %+v", got)
	}
	for i, b := range got {
		if b.Type != want[i] {
			t.Fatalf("block %d = %s, want %s", i, b.Type, want[i])
		}
	}
	if got[0].Level != 2 || got[0].Text != "Eval TM 1" || len(got[2].Items) != 2 || !got[3].Items[1].Checked || got[4].Items[1].Spans[0].Text != "kedua" {
		t.Fatalf("blocks %+v", got)
	}
	if err := api.ValidateNoteContent(got); err != nil {
		t.Fatal(err)
	}
	if len(NoteBlocks(" \n\n ")) != 0 {
		t.Fatal("blank text gives blocks")
	}
	long := NoteBlocks(strings.Repeat("a", api.NoteMaxBlockText+10))
	if len(long) != 2 || api.ValidateNoteContent(long) != nil {
		t.Fatalf("long line %d blocks", len(long))
	}
}

func TestBlockTextRoundTrip(t *testing.T) {
	in := "# Judul\n- [ ] a\n- [x] b\n1. x\n> y"
	var lines []string
	for _, b := range NoteBlocks(in) {
		lines = append(lines, BlockText(b))
	}
	if out := strings.Join(lines, "\n"); out != in {
		t.Fatalf("round trip %q", out)
	}
}

func TestNoteToolsDescribed(t *testing.T) {
	for _, tool := range NoteTools {
		if tool.Scope != api.ScopeNotesRead && tool.Scope != api.ScopeNotesWrite {
			t.Fatalf("%s scope %q", tool.Name, tool.Scope)
		}
		if !strings.Contains(tool.Description, "Pakai saat:") || tool.Schema == nil {
			t.Fatalf("%s description %q", tool.Name, tool.Description)
		}
	}
}
