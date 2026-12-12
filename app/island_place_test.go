//go:build !js

package main

import (
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The island's window lands inside the work area of its monitor, whatever
// the saved anchor, Windows' scale, or the monitor's place and size.
func TestIslandPlaceStaysOnTheMonitor(t *testing.T) {
	cases := []struct {
		name   string
		work   islandRect
		scale  float64
		anchor float64
	}{
		{"middle", islandRect{0, 0, 1920, 1040}, 1, .5},
		{"left", islandRect{0, 0, 1920, 1040}, 1.25, 0},
		{"right at 150%", islandRect{0, 0, 2560, 1400}, 1.5, 1},
		{"anchor past the right", islandRect{0, 0, 1366, 728}, 1, 7},
		{"anchor before the left", islandRect{0, 0, 1366, 728}, 1, -3},
		{"anchor not a number", islandRect{0, 0, 1366, 728}, 1, math.NaN()},
		{"monitor left of the primary", islandRect{-1920, 0, 0, 1040}, 1, 1},
		{"monitor above, taskbar on top", islandRect{0, -1080 + 48, 1920, 0}, 1, .5},
		{"scale unknown", islandRect{0, 0, 1920, 1040}, 0, .5},
		{"scale absurd", islandRect{0, 0, 1920, 1040}, 300, .5},
		{"monitor narrower than the window", islandRect{100, 0, 300, 600}, 2, 1},
	}
	for _, c := range cases {
		x, y, pw, ph := islandPlace(c.work, c.scale, islandEnvelope[0], islandEnvelope[1], c.anchor)
		if pw <= 0 || ph <= 0 {
			t.Errorf("%s: size %dx%d", c.name, pw, ph)
		}
		if x < int(c.work.Left) || y < int(c.work.Top) || y >= int(c.work.Bottom) {
			t.Errorf("%s: at %d,%d outside %+v", c.name, x, y, c.work)
		}
		if pw <= int(c.work.Right-c.work.Left) && x+pw > int(c.work.Right) {
			t.Errorf("%s: %d+%d past the right edge %d", c.name, x, pw, c.work.Right)
		}
	}
	// Anchor 0 sits a gap from the left, 1 a gap from the right, at the
	// very top: the notch hangs from the edge (#127).
	work := islandRect{0, 0, 1920, 1040}
	x, y, pw, _ := islandPlace(work, 1, islandEnvelope[0], islandEnvelope[1], 0)
	if x != islandTopGap || y != 0 {
		t.Errorf("left at %d,%d", x, y)
	}
	x, _, _, _ = islandPlace(work, 1, islandEnvelope[0], islandEnvelope[1], 1)
	if x+pw != 1920-islandTopGap {
		t.Errorf("right ends at %d", x+pw)
	}
}

// The desktop and the taskbar cover a monitor without a title bar but are
// no fullscreen app: Ace stays when the desktop is clicked.
func TestIslandShellIsNoFullscreen(t *testing.T) {
	for _, class := range []string{"Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd"} {
		if !islandShellClass(class) {
			t.Errorf("%s counted as an app", class)
		}
	}
	for _, class := range []string{"", "Chrome_WidgetWin_1", "UnityWndClass", "mygo"} {
		if islandShellClass(class) {
			t.Errorf("%s counted as the shell", class)
		}
	}
}

// Windows' quiet time, the first hour after a new or upgraded Windows,
// does not keep Ace off the island; a fullscreen game or a presentation
// does, and says so.
func TestIslandWindowsStates(t *testing.T) {
	if !islandInterruptAllowed(qunsAcceptsNotices, true) || !islandInterruptAllowed(qunsQuietTime, true) {
		t.Error("accepting or quiet time refused")
	}
	for _, s := range []uint32{qunsNotPresent, qunsBusy, qunsD3DFullscreen, qunsPresentationMode, qunsApp} {
		if islandInterruptAllowed(s, true) || !islandStateObstructs(s, true) {
			t.Errorf("state %d", s)
		}
		if islandStateNote(s, true, "") == "" {
			t.Errorf("state %d says nothing", s)
		}
	}
	if islandInterruptAllowed(qunsAcceptsNotices, false) {
		t.Error("unknown state allowed a new interruption")
	}
	if islandStateObstructs(qunsQuietTime, true) || islandStateObstructs(0, false) {
		t.Error("quiet time or unknown hides Ace on screen")
	}
	if islandStateNote(qunsAcceptsNotices, true, "") != "" {
		t.Error("a free Windows has a note")
	}
	if n := islandStateNote(qunsAcceptsNotices, true, "UnityWndClass"); !strings.Contains(n, "UnityWndClass") {
		t.Errorf("fullscreen note %q", n)
	}
	if qunsName(qunsQuietTime, true) != "quiet-time" || qunsName(0, false) != "unknown" {
		t.Error("state names")
	}
}

// The desktop app's log sits beside preferences.json and starts again
// once it is big, keeping the last one.
func TestDeviceLogFile(t *testing.T) {
	root := filepath.Join(t.TempDir(), "device")
	path := openDeviceLog(root)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	if path != filepath.Join(root, deviceLogName) {
		t.Fatalf("log at %q", path)
	}
	islandLogf("shown at %d,%d", 6, 6)
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "ace: shown at 6,6") {
		t.Fatalf("log %q", data)
	}
	if err := os.WriteFile(path, make([]byte, deviceLogMax+1), 0o600); err != nil {
		t.Fatal(err)
	}
	openDeviceLog(root)
	if fi, err := os.Stat(path + ".1"); err != nil || fi.Size() <= deviceLogMax {
		t.Fatalf("old log %v %v", fi, err)
	}
}
