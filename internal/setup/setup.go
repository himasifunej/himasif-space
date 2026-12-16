// Package setup is Space's own Windows installer, option C of the
// installer canvas f7630851126f: a dark frameless window with Ace, cells
// of the Sarang filling as it goes, one click, and Space opening at the
// end. It does not install anything itself. Inside it is the NSIS
// installer of the same version (option A), which it runs silently into
// Space's folder (/S /D=…), so the per-user install in HKCU, the folder
// %LOCALAPPDATA%\Programs\Space, Uninstall.exe and its cleanup, and the
// updater's own silent runs all stay NSIS's.
//
// The package holds what can be tested without Windows: the command line,
// the folder, the progress read from the files NSIS writes, what a failure
// says, the flow (Controller) and the window's view. tools/spacesetup is
// the program, with the Windows side (registry, processes, starting).
package setup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

// Payload is payload.json, written by scripts/release/build_release.py
// beside the NSIS installer it embeds: what the installer is and the files
// it writes into Space's folder, whose sizes the progress follows.
type Payload struct {
	Version   string     `json:"version"`
	Installer string     `json:"installer"`
	SHA256    string     `json:"sha256"`
	Bytes     int64      `json:"bytes"`
	Files     []FileSize `json:"files"`
}

// FileSize is a file the NSIS installer writes, by its name in Space's
// folder.
type FileSize struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

// PayloadInstaller is the name of the NSIS installer in the payload
// folder; the release names it so whatever its version.
const PayloadInstaller = "space-setup.exe"

// ErrNoPayload is a build without the NSIS installer inside: a developer
// build, or one whose release step failed.
var ErrNoPayload = errors.New("setup: no NSIS installer in this build")

// LoadPayload reads payload.json and the installer from the embedded
// folder and checks the installer against its checksum.
func LoadPayload(files fs.FS) (Payload, []byte, error) {
	var p Payload
	raw, err := fs.ReadFile(files, "payload.json")
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil, ErrNoPayload
	}
	if err != nil {
		return p, nil, err
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, nil, fmt.Errorf("setup: payload.json: %w", err)
	}
	data, err := fs.ReadFile(files, PayloadInstaller)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil, ErrNoPayload
	}
	if err != nil {
		return p, nil, err
	}
	sum := sha256.Sum256(data)
	if int64(len(data)) != p.Bytes || !strings.EqualFold(hex.EncodeToString(sum[:]), p.SHA256) {
		return p, nil, errors.New("setup: the embedded installer does not match payload.json")
	}
	if p.Version == "" || len(p.Files) == 0 {
		return p, nil, errors.New("setup: payload.json names no version or files")
	}
	return p, data, nil
}

// Silent reports whether the command line is for NSIS: an argument in its
// style, as /S, /D=… or /NCRC. The program then shows nothing and passes
// the command line on to the NSIS installer, so "setup.exe /S /D=…", the
// way the updater and scripts run Space's installer, works with it too.
func Silent(args []string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, "/") {
			return true
		}
	}
	return false
}

// ArgsTail is what follows the program's own name in a Windows command
// line, as written. NSIS takes /D= last and unquoted, spaces and all, so
// the arguments go on as one string rather than split and joined again.
func ArgsTail(cmdline string) string {
	s := strings.TrimLeft(cmdline, " \t")
	if strings.HasPrefix(s, `"`) {
		end := strings.IndexByte(s[1:], '"')
		if end < 0 {
			return ""
		}
		s = s[end+2:]
	} else if i := strings.IndexAny(s, " \t"); i >= 0 {
		s = s[i:]
	} else {
		return ""
	}
	return strings.TrimLeft(s, " \t")
}

// NSISCommandLine runs the NSIS installer at setup silently into dir, as
// the updater does (app/updater_windows.go).
func NSISCommandLine(setup, dir string) string {
	return `"` + setup + `" /S /D=` + dir
}

// UninstallKey is where the NSIS installer registers Space, under
// HKEY_CURRENT_USER.
const UninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\id.himasif.space`

// InstallDir is the folder to install into: the one Space is registered
// in, so that a copy in a folder the user once chose is updated where it
// is (as NSIS's InstallDirRegKey does), else %LOCALAPPDATA%\Programs\Space.
func InstallDir(registered, localAppData string) string {
	if r := strings.TrimRight(strings.TrimSpace(registered), `\`); r != "" {
		return r
	}
	return strings.TrimRight(localAppData, `\`) + `\Programs\Space`
}

// ShortDir is the folder as the window shows it: its last two parts,
// "…\Programs\Space", as the canvas does.
func ShortDir(dir string) string {
	parts := strings.FieldsFunc(dir, func(r rune) bool { return r == '\\' || r == '/' })
	if len(parts) <= 2 {
		return dir
	}
	return `…\` + strings.Join(parts[len(parts)-2:], `\`)
}

// Failure is what the window says when installing did not finish.
type Failure struct {
	Title, Detail string
}

// The exit codes of the NSIS installer: 1 when it was cancelled or
// stopped on an error, 2 when CloseApp could not close a running Space
// (SetErrorLevel 2 in MyGo's template).
const (
	exitAborted      = 1
	exitSpaceRunning = 2
)

// ExitFailure is the failure of a run of the NSIS installer that exited
// with code, or could not start (err), or nil for a success.
func ExitFailure(code int, err error) *Failure {
	switch {
	case err != nil:
		return &Failure{"Pemasang tidak bisa dijalankan", "Windows tidak menjalankan pemasang Space. Coba lagi; bila tetap gagal, unduh ulang installer-nya."}
	case code == 0:
		return nil
	case code == exitSpaceRunning:
		return &Failure{"Space masih berjalan", "Space tidak bisa ditutup. Keluar dari Space lewat ikonnya di tray, lalu coba lagi."}
	case code == exitAborted:
		return &Failure{"Pemasangan tidak selesai", "Pemasang berhenti sebelum selesai, mungkin karena berkas Space sedang dipakai atau disk penuh. Coba lagi."}
	}
	return &Failure{"Pemasangan gagal", fmt.Sprintf("Pemasang berhenti dengan kode %d. Coba lagi.", code)}
}

// BrokenFailure is a build whose embedded installer is missing or does
// not match its checksum.
var BrokenFailure = Failure{"Installer ini rusak", "Isi installer tidak lengkap. Unduh ulang installer Space, lalu buka lagi."}
