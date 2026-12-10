//go:build js

package main

import (
	"strings"
	"syscall/js"
	"time"

	"github.com/himasifunej/himasif-space/internal/appui"
)

// webPlatform is appui.WebPlatform in the browser.
type webPlatform struct{}

var _ appui.WebPlatform = webPlatform{}

// WindowsDesktop: a Windows computer, not a phone or a tablet (Windows
// phones are long gone; touch laptops are computers).
func (webPlatform) WindowsDesktop() bool {
	nav := js.Global().Get("navigator")
	ua := strings.ToLower(nav.Get("userAgent").String())
	if strings.Contains(ua, "mobile") || strings.Contains(ua, "android") || strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad") {
		return false
	}
	if data := nav.Get("userAgentData"); data.Truthy() {
		if data.Get("mobile").Truthy() {
			return false
		}
		if p := data.Get("platform"); p.Truthy() {
			return strings.EqualFold(p.String(), "Windows")
		}
	}
	return strings.Contains(ua, "windows nt")
}

func localStorage() (js.Value, bool) {
	var s js.Value
	ok := true
	func() {
		defer func() {
			if recover() != nil {
				ok = false
			}
		}()
		s = js.Global().Get("localStorage")
	}()
	return s, ok && s.Truthy()
}

func (webPlatform) Get(key string) string {
	s, ok := localStorage()
	if !ok {
		return ""
	}
	v := s.Call("getItem", key)
	if v.IsNull() || v.IsUndefined() {
		return ""
	}
	return v.String()
}

func (webPlatform) Set(key, value string) {
	if s, ok := localStorage(); ok {
		func() {
			defer func() { _ = recover() }() // full or blocked storage
			s.Call("setItem", key, value)
		}()
	}
}

// OpenApp opens link through a hidden frame, so the page stays when no app
// answers, and reports whether the browser lost the focus or the page hid
// within wait: the sign that the app opened. Browsers that ask first count
// once the person agrees within wait.
func (webPlatform) OpenApp(link string, wait time.Duration) <-chan bool {
	out := make(chan bool, 1)
	win, doc := js.Global(), js.Global().Get("document")
	left := false
	var onBlur, onHide js.Func
	onBlur = js.FuncOf(func(js.Value, []js.Value) any { left = true; return nil })
	onHide = js.FuncOf(func(js.Value, []js.Value) any {
		if doc.Get("visibilityState").String() == "hidden" {
			left = true
		}
		return nil
	})
	win.Call("addEventListener", "blur", onBlur)
	doc.Call("addEventListener", "visibilitychange", onHide)
	frame := doc.Call("createElement", "iframe")
	frame.Get("style").Set("display", "none")
	frame.Set("src", link)
	doc.Get("body").Call("appendChild", frame)
	var done js.Func
	done = js.FuncOf(func(js.Value, []js.Value) any {
		win.Call("removeEventListener", "blur", onBlur)
		doc.Call("removeEventListener", "visibilitychange", onHide)
		frame.Call("remove")
		onBlur.Release()
		onHide.Release()
		done.Release()
		out <- left
		return nil
	})
	win.Call("setTimeout", done, wait.Milliseconds())
	return out
}

// Go opens path of this origin in the tab: a download leaves the page as
// it is.
func (webPlatform) Go(path string) {
	js.Global().Get("location").Call("assign", path)
}

// The page (patch_web_index.py) keeps what a PWA needs in globals:
// space_safe, the safe-area insets measured from CSS env(), and
// space_install, the browser's deferred install prompt.
var _ appui.WebShell = webPlatform{}

// Standalone reports Space opened installed, from the home screen.
func (webPlatform) Standalone() (yes bool) {
	defer func() {
		if recover() != nil {
			yes = false
		}
	}()
	g := js.Global()
	if g.Get("navigator").Get("standalone").Truthy() {
		return true // Safari on iOS
	}
	mm := g.Get("matchMedia")
	if mm.Type() != js.TypeFunction {
		return false
	}
	for _, mode := range []string{"standalone", "fullscreen", "minimal-ui"} {
		if g.Call("matchMedia", "(display-mode: "+mode+")").Get("matches").Truthy() {
			return true
		}
	}
	return false
}

func (webPlatform) SafeArea() (top, right, bottom, left float32) {
	defer func() {
		if recover() != nil {
			top, right, bottom, left = 0, 0, 0, 0
		}
	}()
	s := js.Global().Get("space_safe")
	if !s.Truthy() {
		return 0, 0, 0, 0
	}
	f := func(k string) float32 {
		v := s.Get(k)
		if v.Type() != js.TypeNumber {
			return 0
		}
		return float32(v.Float())
	}
	return f("top"), f("right"), f("bottom"), f("left")
}

func (webPlatform) CanInstall() bool {
	return js.Global().Get("space_install").Truthy()
}

func (webPlatform) Install() {
	p := js.Global().Get("space_install")
	if !p.Truthy() {
		return
	}
	js.Global().Set("space_install", js.Null())
	p.Call("prompt")
}

func (webPlatform) IOS() bool {
	ua := strings.ToLower(js.Global().Get("navigator").Get("userAgent").String())
	return strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad")
}
