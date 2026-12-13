package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// What leaves goes quicker than it came, along its own curve: an ease-in,
// slow at first, where the coming ease-out is quick at first.
func TestMotionExitsQuickerThanEnters(t *testing.T) {
	for name, tr := range map[string]ui.ElementTransition{
		"pop": motionPop, "backdrop": motionBackdrop, "row": motionRow, "toast": motionToast,
	} {
		if tr.Exit == nil {
			t.Errorf("%s: no exit", name)
		}
		if tr.ExitDuration <= 0 || tr.ExitDuration >= tr.Duration {
			t.Errorf("%s: exit %v, enter %v", name, tr.ExitDuration, tr.Duration)
		}
		if tr.ExitEase == nil || tr.ExitEase(0.25) >= tr.Ease(0.25) {
			t.Errorf("%s: the exit should start slower than the enter", name)
		}
	}
}
