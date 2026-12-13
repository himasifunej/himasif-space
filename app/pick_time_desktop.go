//go:build !js

package main

// pickTime is nil on the desktop: Windows has no time picker to open from
// MyGo, so the typed clock with its arrows is the one control (#122).
var pickTime func(current string, done func(clock string))
