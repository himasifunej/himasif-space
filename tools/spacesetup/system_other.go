//go:build !windows && !js

package main

import (
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/himasifunej/himasif-space/internal/setup"
)

// previewSystem pretends to install, for looking at the window off
// Windows (go tool mygo dev ./tools/spacesetup): Space.exe "grows" over
// a few seconds. SPACE_SETUP_PREVIEW=berjalan starts with Space running,
// =gagal fails the first run.
type previewSystem struct {
	mu      sync.Mutex
	started time.Time
	running bool
	fail    bool
}

func newSystem(setup.Payload, []byte) setup.System {
	mode := os.Getenv("SPACE_SETUP_PREVIEW")
	return &previewSystem{running: mode == "berjalan", fail: mode == "gagal"}
}

func (s *previewSystem) Registered() (string, string) { return "", "" }
func (s *previewSystem) LocalAppData() string         { return `C:\Users\anggota\AppData\Local` }
func (s *previewSystem) SpaceRunning(string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}
func (s *previewSystem) Extract() (string, func(), error) {
	return `C:\Temp\space-setup.exe`, func() {}, nil
}

const previewTook = 4 * time.Second

func (s *previewSystem) RunInstaller(string, string) (int, error) {
	s.mu.Lock()
	s.started, s.running = time.Now(), false
	fail := s.fail
	s.fail = false
	s.mu.Unlock()
	time.Sleep(previewTook + 1500*time.Millisecond)
	if fail {
		return 1, nil
	}
	return 0, nil
}

func (s *previewSystem) Stat(_, name string) setup.Stat {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started.IsZero() || name != "Space.exe" {
		return setup.Stat{}
	}
	f := min(1, float64(time.Since(s.started))/float64(previewTook))
	return setup.Stat{Exists: true, Size: int64(f * (24 << 20)), Mod: s.started}
}

func (s *previewSystem) OpenSpace(string) error { return nil }

func runSilent(fs.FS) int { return 1 }

func focusInstallerWindow(uintptr) {}

// fallbackPayload stands in for the payload a developer build lacks.
func fallbackPayload() (setup.Payload, bool) {
	return setup.Payload{Version: "1.2.0", Files: []setup.FileSize{{Name: "Space.exe", Bytes: 24 << 20}}}, true
}
