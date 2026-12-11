package server

import (
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
)

func TestInsertIntoSection(t *testing.T) {
	content := []api.NoteBlock{
		{Type: api.BlockHeading, Level: 2, Text: "Rapat inti"},
		para("a"),
		{Type: api.BlockHeading, Level: 2, Text: "Keputusan penting"},
		para("b"),
		{Type: api.BlockHeading, Level: 3, Text: "Sub"},
		para("c"),
		{Type: api.BlockHeading, Level: 2, Text: "Tindak lanjut"},
	}
	src := &api.BlockSource{Kind: api.BlockSourceAI, Name: "Muse"}
	out, heads := insertIntoSection(content, "keputusan  PENTING", []api.NoteBlock{para("x")}, src)
	if len(heads) != 0 || out[6].Spans[0].Text != "x" || out[7].Text != "Tindak lanjut" {
		t.Fatalf("into existing section %+v", out)
	}
	out, heads = insertIntoSection(content, "Eval sie PDD", []api.NoteBlock{para("y")}, src)
	if len(heads) != 1 || out[len(out)-2].Text != "Eval sie PDD" || out[len(out)-2].Source == nil || out[len(out)-1].Spans[0].Text != "y" {
		t.Fatalf("new section %+v", out)
	}
}

func TestKeepBlockMeta(t *testing.T) {
	src := &api.BlockSource{Kind: api.BlockSourceAI, Name: "Muse"}
	ai := para("dari AI")
	ai.ID, ai.Source = "b-1", src
	old := []api.NoteBlock{para("orang"), ai}
	next := []api.NoteBlock{para("orang"), para("dari AI"), para("baru")}
	got := keepBlockMeta(old, next)
	if got[1].ID != "b-1" || got[1].Source != src || got[0].Source != nil || got[2].ID != "" {
		t.Fatalf("kept %+v", got)
	}
	// An edited AI block becomes the person's.
	got = keepBlockMeta(old, []api.NoteBlock{para("orang"), para("dari AI, diubah")})
	if got[1].Source != nil {
		t.Fatalf("edited block kept AI mark %+v", got[1])
	}
}

// buat_proker's reply names who reads the main note as it was made.
func TestProkerNoteReaders(t *testing.T) {
	for v, want := range map[string]string{
		"":                         "terbaca semua pengurus",
		api.NoteVisibilityPengurus: "terbaca semua pengurus",
		api.NoteVisibilityDivision: "Hanya divisi ini",
		api.NoteVisibilityPrivate:  "Pribadi: hanya terbaca olehmu",
	} {
		if got := prokerNoteReaders(v); got != want {
			t.Errorf("%q: %q, want %q", v, got, want)
		}
	}
}
