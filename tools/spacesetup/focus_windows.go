package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	focusUser32            = windows.NewLazySystemDLL("user32.dll")
	installerForeground    = focusUser32.NewProc("GetForegroundWindow")
	installerSetForeground = focusUser32.NewProc("SetForegroundWindow")
	installerThread        = focusUser32.NewProc("GetWindowThreadProcessId")
	installerAttachInput   = focusUser32.NewProc("AttachThreadInput")
	installerSetActive     = focusUser32.NewProc("SetActiveWindow")
	installerSetFocus      = focusUser32.NewProc("SetFocus")
	installerGetFocus      = focusUser32.NewProc("GetFocus")
	installerFlash         = focusUser32.NewProc("FlashWindowEx")
)

type installerFlashInfo struct {
	size    uint32
	window  uintptr
	flags   uint32
	count   uint32
	timeout uint32
}

// focusInstallerWindow runs once on the window thread, after Show. Windows
// may give the foreground permission to the process that launched us instead.
func focusInstallerWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	installerSetForeground.Call(hwnd)
	foreground, _, _ := installerForeground.Call()
	if foreground != 0 && foreground != hwnd {
		thread := uintptr(windows.GetCurrentThreadId())
		other, _, _ := installerThread.Call(foreground, 0)
		if other != 0 && other != thread {
			// The queues are shared only for this one activation request.
			if attached, _, _ := installerAttachInput.Call(thread, other, 1); attached != 0 {
				installerSetForeground.Call(hwnd)
				focusActiveInstaller(hwnd)
				installerAttachInput.Call(thread, other, 0)
			}
		}
	}
	if focusActiveInstaller(hwnd) {
		return
	}
	const flashTaskbar = 2
	info := installerFlashInfo{window: hwnd, flags: flashTaskbar, count: 3}
	info.size = uint32(unsafe.Sizeof(info))
	installerFlash.Call(uintptr(unsafe.Pointer(&info)))
}

func focusActiveInstaller(hwnd uintptr) bool {
	if foreground, _, _ := installerForeground.Call(); foreground != hwnd {
		return false
	}
	installerSetActive.Call(hwnd)
	installerSetFocus.Call(hwnd)
	focus, _, _ := installerGetFocus.Call()
	return focus == hwnd
}
