package appui

import (
	"slices"
	"testing"
)

// The bot settings and the bot canvas list only commands the bot answers
// for everyone with task rights (runWACommand): !rekap and !eval answer
// only with an active SOP policy, so they are not shown as core commands.
func TestWACoreCommandsWithoutSOP(t *testing.T) {
	for _, want := range []string{"!tugas", "!hari", "!pending", "!jadwal", "!cek", "!done", "!bantu", "!summary"} {
		if !slices.Contains(waCoreCommands, want) {
			t.Errorf("core commands miss %s: %v", want, waCoreCommands)
		}
	}
	for _, sop := range []string{"!rekap", "!eval"} {
		if slices.Contains(waCoreCommands, sop) {
			t.Errorf("core commands show %s, which needs an SOP policy", sop)
		}
	}
}

// The BPH examples of Hubungkan AI ask only for what ringkasan_divisi
// answers: an AI never reads the tasks of the divisions BPH monitors.
func TestAIIntroBPHExamplesAreTheSummary(t *testing.T) {
	for _, ex := range aiIntroExamples["bph"] {
		if ex.does != "Ringkasan BPH" {
			t.Errorf("%q does %q, want the monitor summary", ex.say, ex.does)
		}
	}
}
