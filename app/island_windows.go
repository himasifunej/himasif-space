//go:build windows && !js

package main

import (
	"syscall"
	"unsafe"
)

var islandUser32 = syscall.NewLazyDLL("user32.dll")
var islandGDI32 = syscall.NewLazyDLL("gdi32.dll")
var islandQueryState = syscall.NewLazyDLL("shell32.dll").NewProc("SHQueryUserNotificationState")

// The procedures are looked up once: the island asks some at every frame
// of its motion.
var (
	procIslandGetForegroundWindow   = islandUser32.NewProc("GetForegroundWindow")
	procIslandGetAsyncKeyState      = islandUser32.NewProc("GetAsyncKeyState")
	procIslandGetClassName          = islandUser32.NewProc("GetClassNameW")
	procIslandGetDesktopWindow      = islandUser32.NewProc("GetDesktopWindow")
	procIslandGetShellWindow        = islandUser32.NewProc("GetShellWindow")
	procIslandGetWindowRect         = islandUser32.NewProc("GetWindowRect")
	procIslandGetWindowLongPtr      = islandUser32.NewProc("GetWindowLongPtrW")
	procIslandSetWindowLongPtr      = islandUser32.NewProc("SetWindowLongPtrW")
	procIslandMonitorFromWindow     = islandUser32.NewProc("MonitorFromWindow")
	procIslandMonitorFromPoint      = islandUser32.NewProc("MonitorFromPoint")
	procIslandGetMonitorInfo        = islandUser32.NewProc("GetMonitorInfoW")
	procIslandIsIconic              = islandUser32.NewProc("IsIconic")
	procIslandGetCursorPos          = islandUser32.NewProc("GetCursorPos")
	procIslandScreenToClient        = islandUser32.NewProc("ScreenToClient")
	procIslandGetClientRect         = islandUser32.NewProc("GetClientRect")
	procIslandSetWindowPos          = islandUser32.NewProc("SetWindowPos")
	procIslandSetWindowRgn          = islandUser32.NewProc("SetWindowRgn")
	procIslandSetCompositionAttr    = islandUser32.NewProc("SetWindowCompositionAttribute")
	procIslandCreateRoundRectRgn    = islandGDI32.NewProc("CreateRoundRectRgn")
	procIslandDeleteObject          = islandGDI32.NewProc("DeleteObject")
	procIslandCreateEllipticRgn     = islandGDI32.NewProc("CreateEllipticRgn")
	procIslandCreateRectRgn         = islandGDI32.NewProc("CreateRectRgn")
	procIslandCombineRgn            = islandGDI32.NewProc("CombineRgn")
	procIslandGetDpiForMonitor      = syscall.NewLazyDLL("shcore.dll").NewProc("GetDpiForMonitor")
	procIslandDwmSetWindowAttribute = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
)

func islandSupported() bool { return true }

// islandEnvironmentAllowed tells whether a new notice may interrupt: it
// fails closed when Windows cannot tell (islandInterruptAllowed), and a
// borderless fullscreen window also needs geometry.
func islandEnvironmentAllowed() bool {
	state, ok := islandUserState()
	return islandInterruptAllowed(state, ok) && islandForegroundFullscreen(0) == ""
}

// islandObstructed tells whether the island (its window, 0 before it has
// one), already on screen, should step aside: a fullscreen app or game, a
// presentation, a locked screen (islandStateObstructs), or a borderless
// window over the island's monitor. Quiet time and an unknown state keep
// it, unlike a new interruption.
func islandObstructed(island uintptr) bool {
	if islandStateObstructs(islandUserState()) {
		return true
	}
	return islandForegroundFullscreen(island) != ""
}

// islandDiagnose says why the island may not be seen ("" when nothing in
// Windows keeps it away) and Windows' state, for the log.
func islandDiagnose(island uintptr) (note, state string) {
	s, ok := islandUserState()
	full := islandForegroundFullscreen(island)
	return islandStateNote(s, ok, full), "quns=" + qunsName(s, ok) + " fullscreen=" + full
}

func islandUserState() (uint32, bool) {
	var state uint32
	hr, _, _ := islandQueryState.Call(uintptr(unsafe.Pointer(&state)))
	return state, int32(hr) >= 0
}

// islandForegroundFullscreen is the class of the foreground window when it
// is a borderless window covering its monitor, the island's one when island
// is not 0; "" otherwise.
func islandForegroundFullscreen(island uintptr) string {
	hwnd, _, _ := procIslandGetForegroundWindow.Call()
	if hwnd == 0 || hwnd == island {
		return ""
	}
	// The shell desktop covers the monitor too, but is never a fullscreen
	// app; nor is Explorer's WorkerW behind the icons, in front once the
	// desktop is clicked, nor the taskbar.
	desktop, _, _ := procIslandGetDesktopWindow.Call()
	shell, _, _ := procIslandGetShellWindow.Call()
	if hwnd == desktop || hwnd == shell {
		return ""
	}
	class := islandClassName(hwnd)
	if islandShellClass(class) {
		return ""
	}
	// A window with a title bar is not fullscreen, even maximized over a
	// monitor whose taskbar hides itself; borderless video and games have
	// none. Windows reports the other kinds through QUNS above.
	const wsCaption = 0x00C00000
	if style, _, _ := procIslandGetWindowLongPtr.Call(hwnd, uintptr(islandGWLStyle)); style&wsCaption == wsCaption {
		return ""
	}
	var r islandRect
	ok, _, _ := procIslandGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	if ok == 0 {
		return ""
	}
	monitor, _, _ := procIslandMonitorFromWindow.Call(hwnd, 2)
	// A game on the other monitor leaves Ace on this one.
	if island != 0 {
		if own, _, _ := procIslandMonitorFromWindow.Call(island, 2); own != monitor {
			return ""
		}
	}
	info := struct {
		Size          uint32
		Monitor, Work islandRect
		Flags         uint32
	}{Size: 40}
	ok, _, _ = procIslandGetMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return ""
	}
	m := info.Monitor
	if r.Left <= m.Left && r.Top <= m.Top && r.Right >= m.Right && r.Bottom >= m.Bottom {
		if class == "" {
			return "?"
		}
		return class
	}
	return ""
}

// islandClassName is a window's class name, "" when Windows gives none.
func islandClassName(hwnd uintptr) string {
	var buf [128]uint16
	n, _, _ := procIslandGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// GWL_STYLE and GWL_EXSTYLE.
var islandGWLStyle, islandGWLExStyle = int32(-16), int32(-20)

// islandWorkArea is the work area, in physical pixels, and the scale of
// the monitor the island belongs on: Space's, or the pointer's while Space
// is hidden or minimized.
func islandWorkArea(space uintptr, cursor bool) (islandRect, float64, bool) {
	iconic, _, _ := procIslandIsIconic.Call(space)
	var monitor uintptr
	if cursor || iconic != 0 {
		var pt struct{ X, Y int32 }
		procIslandGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		// MonitorFromPoint receives POINT by value on 64-bit Windows.
		packed := uint64(uint32(pt.X)) | uint64(uint32(pt.Y))<<32
		monitor, _, _ = procIslandMonitorFromPoint.Call(uintptr(packed), 2)
	} else {
		monitor, _, _ = procIslandMonitorFromWindow.Call(space, 2)
	}
	info := struct {
		Size          uint32
		Monitor, Work islandRect
		Flags         uint32
	}{Size: 40}
	ok, _, _ := procIslandGetMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return islandRect{}, 1, false
	}
	dpiX, dpiY := uint32(96), uint32(96)
	if procIslandGetDpiForMonitor.Find() == nil {
		procIslandGetDpiForMonitor.Call(monitor, 0, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY)))
	}
	return info.Work, float64(dpiX) / 96, true
}

// islandTravel is how far, in physical pixels, a shape group DIP wide
// moves from the work area's left edge to its right one.
func islandTravel(space uintptr, cursor bool, group float64) float64 {
	work, scale, ok := islandWorkArea(space, cursor)
	if !ok {
		return 0
	}
	return float64(work.Right-work.Left) - (2*islandTopGap+group)*scale
}

// islandCursorX is the pointer's x on screen, in physical pixels.
func islandCursorX() (float64, bool) {
	var pt struct{ X, Y int32 }
	ok, _, _ := procIslandGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return float64(pt.X), ok != 0
}

// islandPosition puts the island's window, w×h DIP, at the top of its
// monitor's work area: anchor 0 at the left edge, 1 at the right one, in
// physical Win32 coordinates at the boundary. MyGo's public DIP coordinates
// are per-monitor and can overlap when DPI differs across screens.
func islandPosition(hwnd, space uintptr, cursor bool, w, h int, anchor float64) bool {
	work, scale, ok := islandWorkArea(space, cursor)
	if !ok {
		return false
	}
	x, y, pw, ph := islandPlace(work, scale, w, h, anchor)
	// Moving to a monitor of another DPI makes Windows send WM_DPICHANGED
	// during the move, and MyGo applies the rectangle it suggests, scaled
	// once more. A second move, now in the new DPI, puts it right.
	for range 2 {
		if moved, _, _ := procIslandSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(pw), uintptr(ph), 0x0014); moved == 0 { // NOZORDER | NOACTIVATE
			return false
		}
		var r islandRect
		if got, _, _ := procIslandGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); got == 0 || int(r.Left) == x && int(r.Top) == y && int(r.Right-r.Left) == pw && int(r.Bottom-r.Top) == ph {
			break
		}
	}
	return true
}

// islandPointer is where the pointer is over the window, in the DIP of a
// window w×h: physical pixels at the boundary, as islandPosition.
func islandPointer(hwnd uintptr, w, h float64) (float64, float64, bool) {
	var pt struct{ X, Y int32 }
	var rect islandRect
	ok, _, _ := procIslandGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	if ok == 0 {
		return 0, 0, false
	}
	procIslandScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	ok, _, _ = procIslandGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
	if ok == 0 || rect.Right == 0 || rect.Bottom == 0 {
		return 0, 0, false
	}
	return float64(pt.X) * w / float64(rect.Right), float64(pt.Y) * h / float64(rect.Bottom), true
}

func islandPrepareWindow(hwnd uintptr) {
	// WS_EX_NOACTIVATE keeps keyboard focus in the foreground application even
	// on hover/click. Buttons remain mouse-operable; Open explicitly focuses Space.
	style, _, _ := procIslandGetWindowLongPtr.Call(hwnd, uintptr(islandGWLExStyle))
	procIslandSetWindowLongPtr.Call(hwnd, uintptr(islandGWLExStyle), style|0x08000000|0x00000080)
}

// islandWindowScale is the window's pixels per DIP, w DIP being its width
// (0: unknown).
func islandWindowScale(hwnd uintptr, w int) float64 {
	var client islandRect
	ok, _, _ := procIslandGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client)))
	if ok == 0 || w == 0 || client.Right <= 0 {
		return 0
	}
	return float64(client.Right) / float64(w)
}

// islandSetRegion cuts the window to the pieces (islandRegionFor). The
// region is all Windows shows and hit-tests of the window: the rest of it,
// kept for the largest shape, is the desktop's. It is set without a redraw
// of its own: MyGo draws the window's next frame anyway, and the redraw
// SetWindowRgn would do, erasing the window on every change, flickered.
func islandSetRegion(hwnd uintptr, pieces []islandRgnPiece) {
	region, _, _ := procIslandCreateRectRgn.Call(0, 0, 0, 0)
	if region == 0 {
		return
	}
	i := func(v int) uintptr { return uintptr(int32(v)) }
	for _, p := range pieces {
		var part uintptr
		switch {
		case p.Ellipse:
			part, _, _ = procIslandCreateEllipticRgn.Call(i(p.L), i(p.T), i(p.R), i(p.B))
		case p.Round > 0:
			part, _, _ = procIslandCreateRoundRectRgn.Call(i(p.L), i(p.T), i(p.R)+1, i(p.B)+1, i(p.Round), i(p.Round))
		default:
			part, _, _ = procIslandCreateRectRgn.Call(i(p.L), i(p.T), i(p.R), i(p.B))
		}
		if part == 0 {
			continue
		}
		if p.Hole != ([4]int{}) {
			if hole, _, _ := procIslandCreateEllipticRgn.Call(i(p.Hole[0]), i(p.Hole[1]), i(p.Hole[2]), i(p.Hole[3])); hole != 0 {
				procIslandCombineRgn.Call(part, part, hole, 4) // RGN_DIFF
				procIslandDeleteObject.Call(hole)
			}
		}
		procIslandCombineRgn.Call(region, region, part, 2) // RGN_OR
		procIslandDeleteObject.Call(part)
	}
	ok, _, _ := procIslandSetWindowRgn.Call(hwnd, region, 0)
	if ok == 0 {
		procIslandDeleteObject.Call(region)
	} // OS owns successful regions.
}

// islandClearBackdrop makes what the pill leaves out show the desktop.
// MyGo's native content keeps its alpha in the window's bitmap, which DWM
// composes with it only under an accent; the blur accent of 0.4.4 also
// filled the whole rectangle with its tint (0x99402020, the purple corners
// owners saw), whatever the region. A transparent gradient of color 0 keeps
// the alpha and adds nothing. Windows 11 would also round the tool window
// itself and draw its border around the rectangle: the pill draws both.
func islandClearBackdrop(hwnd uintptr) {
	if procIslandSetCompositionAttr.Find() == nil {
		// ACCENT_ENABLE_TRANSPARENTGRADIENT; flag 2 takes GradientColor as is.
		policy := struct{ State, Flags, Color, Animation uint32 }{State: 2, Flags: 2}
		data := struct {
			Attribute uint32
			Data      uintptr
			Size      uintptr
		}{19, uintptr(unsafe.Pointer(&policy)), unsafe.Sizeof(policy)} // WCA_ACCENT_POLICY
		procIslandSetCompositionAttr.Call(hwnd, uintptr(unsafe.Pointer(&data)))
	}
	if procIslandDwmSetWindowAttribute.Find() == nil {
		corner := uint32(1)          // DWMWCP_DONOTROUND
		border := uint32(0xFFFFFFFE) // DWMWA_COLOR_NONE
		procIslandDwmSetWindowAttribute.Call(hwnd, 33, uintptr(unsafe.Pointer(&corner)), 4)
		procIslandDwmSetWindowAttribute.Call(hwnd, 34, uintptr(unsafe.Pointer(&border)), 4)
	}
}

// islandSpikeAcrylic asks for Windows' acrylic blur behind the window
// (ACCENT_ENABLE_ACRYLICBLURBEHIND, a faint tint), for the spike only: the
// window's region should keep it to the pill. 0.4.4 saw the accent paint
// the whole rectangle (the purple box), so the app does not use it until
// this is seen clean on Windows 10 and 11.
func islandSpikeAcrylic(hwnd uintptr) {
	if procIslandSetCompositionAttr.Find() != nil {
		return
	}
	policy := struct{ State, Flags, Color, Animation uint32 }{State: 4, Flags: 2, Color: 0x30202020}
	data := struct {
		Attribute uint32
		Data      uintptr
		Size      uintptr
	}{19, uintptr(unsafe.Pointer(&policy)), unsafe.Sizeof(policy)} // WCA_ACCENT_POLICY
	procIslandSetCompositionAttr.Call(hwnd, uintptr(unsafe.Pointer(&data)))
}

// islandMouseDown tells whether a mouse button (left, right or middle) is
// down now, anywhere on the screen: the island, a window that never takes
// focus and hooks nothing, reads it to close its opened card on a click
// outside (option D).
func islandMouseDown() bool {
	for _, vk := range [3]uintptr{0x01, 0x02, 0x04} { // VK_LBUTTON, VK_RBUTTON, VK_MBUTTON
		if r, _, _ := procIslandGetAsyncKeyState.Call(vk); r&0x8000 != 0 {
			return true
		}
	}
	return false
}
