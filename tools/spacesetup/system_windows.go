//go:build windows && !js

package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/himasifunej/himasif-space/internal/setup"
)

// winSystem is setup.System on Windows.
type winSystem struct {
	payload   setup.Payload
	installer []byte
}

func newSystem(p setup.Payload, installer []byte) setup.System {
	return &winSystem{payload: p, installer: installer}
}

func (s *winSystem) Registered() (dir, version string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, setup.UninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return "", ""
	}
	defer k.Close()
	dir, _, _ = k.GetStringValue("InstallLocation")
	version, _, _ = k.GetStringValue("DisplayVersion")
	// An entry whose folder is gone (deleted by hand) is a first install.
	if dir != "" {
		if _, err := os.Stat(filepath.Join(dir, "Space.exe")); err != nil {
			return dir, ""
		}
	}
	return dir, version
}

func (s *winSystem) LocalAppData() string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return d
	}
	d, _ := os.UserCacheDir()
	return d
}

// SpaceRunning looks for a process whose program is in dir, as NSIS's
// CloseApp does: Space, its update helper, a second copy.
func (s *winSystem) SpaceRunning(dir string) bool {
	prefix := strings.ToLower(strings.TrimRight(dir, `\`) + `\`)
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	self := uint32(os.Getpid())
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ProcessID == self || e.ProcessID == 0 {
			continue
		}
		if path := processPath(e.ProcessID); path != "" && strings.HasPrefix(strings.ToLower(path), prefix) {
			return true
		}
	}
	return false
}

func processPath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func (s *winSystem) Extract() (string, func(), error) {
	return extract(s.installer)
}

// extract writes the NSIS installer into a new folder of %TEMP%, which
// only this user can write to.
func extract(installer []byte) (string, func(), error) {
	if len(installer) == 0 {
		return "", nil, setup.ErrNoPayload
	}
	dir, err := os.MkdirTemp("", "space-pasang-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, setup.PayloadInstaller)
	if err := os.WriteFile(path, installer, 0o700); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

func (s *winSystem) RunInstaller(path, dir string) (int, error) {
	return runHidden(path, setup.NSISCommandLine(path, dir))
}

// runHidden runs the installer with the command line as written and waits:
// its exit code, or an error when it did not start.
func runHidden(path, cmdline string) (int, error) {
	cmd := exec.Command(path)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: cmdline, HideWindow: true}
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}

func (s *winSystem) Stat(dir, name string) setup.Stat {
	fi, err := os.Stat(filepath.Join(dir, name))
	if err != nil {
		return setup.Stat{}
	}
	return setup.Stat{Exists: true, Size: fi.Size(), Mod: fi.ModTime()}
}

func (s *winSystem) OpenSpace(dir string) error {
	cmd := exec.Command(filepath.Join(dir, "Space.exe"))
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// runSilent is "Pasang Space.exe /S …": the NSIS installer with the same
// command line, no window, and its exit code.
func runSilent(files fs.FS) int {
	_, installer, err := setup.LoadPayload(files)
	if err != nil {
		return 1
	}
	path, cleanup, err := extract(installer)
	if err != nil {
		return 1
	}
	defer cleanup()
	tail := setup.ArgsTail(windows.UTF16PtrToString(windows.GetCommandLine()))
	code, err := runHidden(path, `"`+path+`" `+tail)
	if err != nil {
		return 1
	}
	return code
}

// fallbackPayload: on Windows a build without its payload cannot install.
func fallbackPayload() (setup.Payload, bool) { return setup.Payload{}, false }
