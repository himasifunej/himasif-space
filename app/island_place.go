//go:build !js

package main

import "strconv"

// islandRect is a rectangle on screen in physical pixels, as Win32 has it.
type islandRect struct{ Left, Top, Right, Bottom int32 }

// islandPlace is where the island's window, w×h DIP at scale, goes in a
// monitor's work area: anchor 0 at the left edge, 1 at the right one,
// islandTopGap from the sides, and at the very top: the notch hangs from
// the edge (Pulau Ace v3, #127). The window always lands inside the work
// area, whatever the saved anchor, a scale Windows did not report, or a
// monitor narrower than the window; a window placed outside it would be
// on no screen at all.
func islandPlace(work islandRect, scale float64, w, h int, anchor float64) (x, y, pw, ph int) {
	if !(scale >= .5 && scale <= 8) {
		scale = 1
	}
	anchor = islandAnchor(anchor)
	pw, ph = int(float64(w)*scale+.5), int(float64(h)*scale+.5)
	gap := int(islandTopGap*scale + .5)
	left, top := int(work.Left), int(work.Top)
	width, height := int(work.Right-work.Left), int(work.Bottom-work.Top)
	room := width - 2*gap - pw
	if room < 0 {
		gap, room = max(0, (width-pw)/2), 0
	}
	x = left + gap + int(anchor*float64(room)+.5)
	x = max(left, min(x, left+width-pw))
	_ = height
	y = top
	return x, y, pw, ph
}

// islandShellClass tells whether a window of class is the desktop or the
// taskbar: they cover a monitor without a title bar, as a borderless game
// does, but are no fullscreen app. With the desktop clicked (or Win+D, or
// right after signing in, Space started in the tray) the foreground window
// is Explorer's WorkerW, not the shell window, and Ace hid as for a game.
func islandShellClass(class string) bool {
	switch class {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		return true
	}
	return false
}

// The states of SHQueryUserNotificationState (QUERY_USER_NOTIFICATION_STATE).
const (
	qunsNotPresent       = 1 // locked screen, screen saver, fast user switching
	qunsBusy             = 2 // a fullscreen app, or presentation settings
	qunsD3DFullscreen    = 3
	qunsPresentationMode = 4
	qunsAcceptsNotices   = 5
	qunsQuietTime        = 6 // the first hour after signing in to a new or upgraded Windows
	qunsApp              = 7 // a Windows Store app in front
)

// islandInterruptAllowed tells whether a new notice may come up on the
// island in Windows' state. Quiet time is the first hour after a clean
// install or an upgrade of Windows: for the island it is no reason to stay
// away (Space's own quiet hours keep it silent when asked), and failing
// closed on it kept Ace from ever speaking on a newly set up laptop.
func islandInterruptAllowed(state uint32, ok bool) bool {
	return ok && (state == qunsAcceptsNotices || state == qunsQuietTime)
}

// islandStateObstructs tells whether Windows' state asks the island, on
// screen, to step aside.
func islandStateObstructs(state uint32, ok bool) bool {
	if !ok {
		return false
	}
	switch state {
	case qunsNotPresent, qunsBusy, qunsD3DFullscreen, qunsPresentationMode, qunsApp:
		return true
	}
	return false
}

// islandStateNote says, for the owner and the log, why the island may not
// be seen: "" when nothing in Windows keeps it away. fullscreen is the
// class of a borderless window covering the island's monitor, if any.
func islandStateNote(state uint32, ok bool, fullscreen string) string {
	switch {
	case !ok:
		return ""
	case state == qunsBusy || state == qunsD3DFullscreen:
		return "Ada aplikasi layar penuh atau game; Ace muncul lagi setelah selesai."
	case state == qunsPresentationMode:
		return "Windows sedang mode presentasi; Ace muncul lagi setelah selesai."
	case state == qunsApp:
		return "Aplikasi Windows layar penuh ada di depan; Ace muncul lagi setelah ditutup."
	case state == qunsNotPresent:
		return "Layar terkunci."
	case fullscreen != "":
		return "Jendela layar penuh (" + fullscreen + ") menutupi layar ini; Ace muncul lagi setelah selesai."
	}
	return ""
}

// qunsName names a state for the log.
func qunsName(state uint32, ok bool) string {
	if !ok {
		return "unknown"
	}
	names := map[uint32]string{qunsNotPresent: "not-present", qunsBusy: "busy", qunsD3DFullscreen: "d3d-fullscreen", qunsPresentationMode: "presentation", qunsAcceptsNotices: "accepts", qunsQuietTime: "quiet-time", qunsApp: "app"}
	if n, ok := names[state]; ok {
		return n
	}
	return strconv.Itoa(int(state))
}
