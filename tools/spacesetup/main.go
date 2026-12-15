//go:build !js

// Command spacesetup is "Pasang Space", Space's own installer for Windows:
// design C of the installer canvas f7630851126f. A dark frameless window
// with Ace and the Sarang's cells runs the NSIS installer of the same
// version silently, then opens Space. Run with NSIS's own arguments (/S,
// /D=…) it shows nothing and passes them on. The flow and the window are
// in internal/setup; this is the program and its Windows side.
//
// scripts/release/build_release.py puts the NSIS installer and its
// payload.json in payload/ and builds it:
//
//	go tool mygo build -platform windows/amd64 -skip-installer ./tools/spacesetup
//
// Elsewhere than on Windows it is a preview whose install only pretends
// (system_other.go), for go tool mygo dev ./tools/spacesetup.
package main

import (
	"embed"
	"errors"
	"io/fs"
	"log"
	"os"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/setup"
)

//go:embed payload
var payloadDir embed.FS

func main() {
	files, err := fs.Sub(payloadDir, "payload")
	if err != nil {
		log.Fatal(err)
	}
	if setup.Silent(os.Args[1:]) {
		os.Exit(runSilent(files))
	}
	payload, installer, perr := setup.LoadPayload(files)
	if errors.Is(perr, setup.ErrNoPayload) {
		if p, ok := fallbackPayload(); ok {
			payload, perr = p, nil
		}
	}
	if perr != nil {
		log.Printf("spacesetup: %v", perr)
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	if err := setup.RegisterFonts(); err != nil {
		log.Printf("spacesetup: fonts: %v", err)
	}
	mygo.App.WhenReady(func() {
		var win *mygo.Window
		quit := func() {
			win.Close()
			mygo.App.Quit()
		}
		update := func(fn func()) { win.Update(fn) }
		var ctl *setup.Controller
		if perr != nil {
			ctl = setup.Broken(update, quit)
		} else {
			ctl = setup.NewController(payload, newSystem(payload, installer), update, quit)
		}
		view := &setup.View{C: ctl}
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:             "Pasang Space",
			Width:             setup.WindowWidth,
			Height:            setup.WindowHeight,
			UseContentSize:    true,
			Position:          centerUnderCursor(),
			Frameless:         true,
			CornerRadius:      14,
			BackgroundColor:   "#151411",
			DisableResize:     true,
			DisableMaximize:   true,
			DisableFullScreen: true,
			Hidden:            runtime.GOOS == "windows",
			AlwaysOnTop:       runtime.GOOS == "windows",
			Content:           ui.View(view.Draw),
		})
		view.Win = setup.Window{Minimize: win.Minimize, Close: quit}
		_ = win.SetIcon(windowIcon())
		// Alt+F4 or the taskbar's Close while NSIS writes would leave
		// Space half installed: the window stays until it is done.
		win.OnClose(func(e *mygo.CloseEvent) {
			if ctl.Busy() {
				e.PreventDefault()
			}
		})
		if runtime.GOOS == "windows" {
			win.OnReadyToShow(func() {
				win.Show()
				// Let Windows grant foreground activation normally. Keep the
				// window visible briefly if SmartScreen retained foreground.
				win.Focus()
				time.AfterFunc(800*time.Millisecond, func() { win.SetAlwaysOnTop(false) })
			})
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// centerUnderCursor centres the window on the display the pointer is on,
// where the user just double-clicked the installer, rather than on the
// primary one.
func centerUnderCursor() *mygo.Point {
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	a := d.WorkArea
	if a.Width == 0 || a.Height == 0 {
		return nil
	}
	return &mygo.Point{X: a.X + (a.Width-setup.WindowWidth)/2, Y: a.Y + (a.Height-setup.WindowHeight)/2}
}
