package appui

import "github.com/egoist/mygo/ui"

// touchMin is a finger's target on a phone: 44 px each way (Apple HIG,
// WCAG 2.5.5), audit A-05 / F64. The desktop keeps its denser sizes.
const touchMin = 44

// touchTarget grows a pressable element to touchMin on a phone layout,
// as a minimum: a caller's own Height stays on the desktop. The shared
// buttons, links and segments call it so pages need not each remember.
func touchTarget(c *ui.Context, b ui.Element) ui.Element {
	if isMobile(c) {
		b.MinHeight(touchMin).MinWidth(touchMin)
	}
	return b
}
