//go:build js

package main

import (
	"sync"
	"syscall/js"
)

// pickTime opens the browser's own time picker (#122): an <input
// type="time"> out of sight, opened from the tap that asked for it, so a
// phone shows the iOS wheel or Android's clock and a desktop browser its
// list. Its step is five minutes, as the typed clock's arrows. done gets
// "HH:MM" when a time is chosen, and nothing when the picker is closed.
var pickTime = func(current string, done func(clock string)) {
	document := js.Global().Get("document")
	input := document.Call("createElement", "input")
	input.Set("type", "time")
	input.Set("step", 300)
	input.Set("value", current)
	input.Set("tabIndex", -1)
	input.Call("setAttribute", "aria-hidden", "true")
	// Rendered, as showPicker asks, but not seen: a phone anchors the
	// picker to the bottom of the screen, a browser its list near there.
	input.Get("style").Set("cssText", "position:fixed;left:50%;bottom:0;width:1px;height:1px;opacity:0;border:0;padding:0;margin:0;pointer-events:none")
	document.Get("body").Call("appendChild", input)
	var once sync.Once
	var change, blur js.Func
	finish := func() {
		once.Do(func() {
			input.Call("removeEventListener", "change", change)
			input.Call("removeEventListener", "blur", blur)
			input.Call("remove")
			change.Release()
			blur.Release()
		})
	}
	change = js.FuncOf(func(js.Value, []js.Value) any {
		if v := input.Get("value").String(); v != "" {
			done(v)
		}
		return nil
	})
	// A picker closed without a change leaves the input; it is removed
	// a moment later, after a change that a blur may come before.
	blur = js.FuncOf(func(js.Value, []js.Value) any {
		var later js.Func
		later = js.FuncOf(func(js.Value, []js.Value) any {
			later.Release()
			finish()
			return nil
		})
		js.Global().Call("setTimeout", later, 400)
		return nil
	})
	input.Call("addEventListener", "change", change)
	input.Call("addEventListener", "blur", blur)
	input.Call("focus")
	if !showPicker(input) {
		input.Call("click")
	}
}

// showPicker calls input.showPicker where the browser has it and allows it.
func showPicker(input js.Value) (ok bool) {
	if input.Get("showPicker").Type() != js.TypeFunction {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	input.Call("showPicker")
	return true
}
