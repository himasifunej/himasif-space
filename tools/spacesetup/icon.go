//go:build !js

package main

import _ "embed"

// icon is Space's icon, the app's own (app/resources/icon.png; a test keeps
// them the same), for the window and its taskbar button.
//
//go:embed resources/icon.png
var icon []byte

func windowIcon() []byte { return icon }
