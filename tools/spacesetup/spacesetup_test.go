//go:build !js

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// The installer shows Space's icon and is built with the app's version
// (build_release.py passes -version too; this keeps a hand build right).
func TestSameIconAndVersionAsTheApp(t *testing.T) {
	app, err := os.ReadFile("../../app/resources/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(app, icon) {
		t.Error("tools/spacesetup/resources/icon.png differs from app/resources/icon.png: copy it again")
	}
	version := func(path string) string {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var c struct{ Version string }
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		return c.Version
	}
	if a, s := version("../../app/mygo.json"), version("mygo.json"); a != s {
		t.Errorf("tools/spacesetup/mygo.json has version %q, the app %q", s, a)
	}
}

// A build without its payload still opens, on "Installer ini rusak" on
// Windows and on the preview elsewhere: it never fails to start.
func TestPayloadFolderIsEmbedded(t *testing.T) {
	if _, err := payloadDir.ReadFile("payload/README.md"); err != nil {
		t.Fatal(err)
	}
}
