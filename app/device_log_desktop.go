//go:build !js

package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
)

// deviceLogName is the desktop app's log, beside preferences.json:
// %AppData%\himasif-space\device\space.log on Windows. Before it, a
// windowed build wrote log lines to a stderr nobody saw.
const deviceLogName = "space.log"

// deviceLogMax is how big the log grows before it starts again, the old
// one kept as space.log.1.
const deviceLogMax = 512 << 10

// openDeviceLog sends the standard logger to the log file under root as
// well as stderr. It reports the file's path, "" when it cannot open it.
func openDeviceLog(root string) string {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return ""
	}
	path := filepath.Join(root, deviceLogName)
	if fi, err := os.Stat(path); err == nil && fi.Size() > deviceLogMax {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return ""
	}
	log.SetOutput(io.MultiWriter(os.Stderr, f))
	return path
}

// islandLogf logs a line about Ace's island: when and where it showed,
// and why it stayed away. Never a notice's text.
func islandLogf(format string, args ...any) { log.Printf("ace: "+format, args...) }
