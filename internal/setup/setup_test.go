package setup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"
	"testing/fstest"
	"time"
)

func TestSilentPassesNSISCommandLinesOn(t *testing.T) {
	for _, args := range [][]string{{"/S"}, {"/S", `/D=C:\Users\a b\AppData\Local\Programs\Space`}, {"/NCRC"}} {
		if !Silent(args) {
			t.Errorf("Silent(%q) = false; the updater's /S must reach NSIS without a window", args)
		}
	}
	for _, args := range [][]string{nil, {}, {"--foo"}} {
		if Silent(args) {
			t.Errorf("Silent(%q) = true; a double click opens the window", args)
		}
	}
}

func TestArgsTailKeepsSpacesOfD(t *testing.T) {
	for in, want := range map[string]string{
		`"C:\Unduhan\Pasang Space 1.2.0.exe" /S /D=C:\Users\Ana Bel\AppData\Local\Programs\Space`: `/S /D=C:\Users\Ana Bel\AppData\Local\Programs\Space`,
		`setup.exe /S`:           `/S`,
		`  "a b.exe"   /S  `:     `/S  `,
		`setup.exe`:              ``,
		`"unterminated /S`:       ``,
		"setup.exe\t/S /D=C:\\x": "/S /D=C:\\x",
	} {
		if got := ArgsTail(in); got != want {
			t.Errorf("ArgsTail(%q) = %q, want %q", in, got, want)
		}
	}
	if got := NSISCommandLine(`C:\T\space-setup.exe`, `C:\Users\Ana Bel\AppData\Local\Programs\Space`); got != `"C:\T\space-setup.exe" /S /D=C:\Users\Ana Bel\AppData\Local\Programs\Space` {
		t.Errorf("NSISCommandLine = %q; /D= goes last and unquoted", got)
	}
}

func TestInstallDirKeepsTheRegisteredFolder(t *testing.T) {
	local := `C:\Users\ana\AppData\Local`
	if got := InstallDir("", local); got != local+`\Programs\Space` {
		t.Errorf("first install into %q", got)
	}
	if got := InstallDir(`D:\Apps\Space\`, local); got != `D:\Apps\Space` {
		t.Errorf("a folder the user chose must stay: %q", got)
	}
	if got := ShortDir(local + `\Programs\Space`); got != `…\Programs\Space` {
		t.Errorf("ShortDir = %q", got)
	}
	if got := ShortDir(`D:\Space`); got != `D:\Space` {
		t.Errorf("ShortDir of a short folder = %q", got)
	}
}

func TestExitFailureSaysWhatToDo(t *testing.T) {
	if ExitFailure(0, nil) != nil {
		t.Fatal("exit 0 is a success")
	}
	if f := ExitFailure(2, nil); f == nil || f.Title != "Space masih berjalan" {
		t.Errorf("exit 2 (CloseApp could not close Space) = %+v", f)
	}
	if f := ExitFailure(1, nil); f == nil || f.Title != "Pemasangan tidak selesai" {
		t.Errorf("exit 1 = %+v", f)
	}
	if f := ExitFailure(0, errors.New("access denied")); f == nil || f.Title != "Pemasang tidak bisa dijalankan" {
		t.Errorf("a start that failed = %+v", f)
	}
	if f := ExitFailure(7, nil); f == nil || f.Detail != "Pemasang berhenti dengan kode 7. Coba lagi." {
		t.Errorf("exit 7 = %+v", f)
	}
}

func payloadFS(t *testing.T, installer []byte, tamper bool) fstest.MapFS {
	t.Helper()
	sum := sha256.Sum256(installer)
	p := Payload{Version: "1.2.0", Installer: "space-setup-1.2.0-amd64.exe", SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(installer)),
		Files: []FileSize{{"Space.exe", 1000}, {"icon.png", 10}}}
	raw, _ := json.Marshal(p)
	data := installer
	if tamper {
		data = append([]byte("x"), installer[1:]...)
	}
	return fstest.MapFS{"payload.json": {Data: raw}, PayloadInstaller: {Data: data}}
}

func TestLoadPayloadChecksTheInstaller(t *testing.T) {
	p, data, err := LoadPayload(payloadFS(t, []byte("MZ nsis"), false))
	if err != nil || p.Version != "1.2.0" || string(data) != "MZ nsis" || len(p.Files) != 2 {
		t.Fatalf("LoadPayload = %+v, %q, %v", p, data, err)
	}
	if _, _, err := LoadPayload(payloadFS(t, []byte("MZ nsis"), true)); err == nil {
		t.Error("an installer that differs from payload.json must be refused")
	}
	if _, _, err := LoadPayload(fstest.MapFS{"README.md": {Data: []byte("x")}}); !errors.Is(err, ErrNoPayload) {
		t.Errorf("a build without the installer: %v", err)
	}
}

// files is a folder whose files a test grows.
type files map[string]Stat

func (f files) stat(name string) Stat { return f[name] }

func TestProgressFollowsTheFilesAndNeverGoesBack(t *testing.T) {
	t0 := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	dir := files{}
	sizes := []FileSize{{"Space.exe", 1000}, {"icon.png", 10}, {".mygo-files", 0}}
	p := NewProgress(sizes, dir.stat, false, t0)
	f, doing := p.Step(dir.stat, t0.Add(500*time.Millisecond))
	if f <= 0 || f >= .15 || doing != DoingPrepare {
		t.Fatalf("before any file: %v %q", f, doing)
	}
	dir["Space.exe"] = Stat{true, 500, t0}
	half, doing := p.Step(dir.stat, t0.Add(time.Second))
	if doing != DoingFiles || half < .4 || half > .5 {
		t.Fatalf("half of Space.exe written: %v %q", half, doing)
	}
	// A smaller read (NSIS truncated a file to rewrite it) does not go back.
	dir["Space.exe"] = Stat{true, 100, t0}
	if again, _ := p.Step(dir.stat, t0.Add(1100*time.Millisecond)); again < half {
		t.Fatalf("the bar went back: %v after %v", again, half)
	}
	dir["Space.exe"] = Stat{true, 1000, t0}
	dir["icon.png"] = Stat{true, 10, t0}
	f, doing = p.Step(dir.stat, t0.Add(2*time.Second))
	if doing != DoingRegister || f < 1-shareAfter-.01 || f >= 1 {
		t.Fatalf("every file written: %v %q", f, doing)
	}
	f, doing = p.Step(dir.stat, t0.Add(10*time.Second))
	if doing != DoingShortcut || f > progressCap {
		t.Fatalf("waiting for NSIS to exit: %v %q; the bar stays short of 100%% until it does", f, doing)
	}
}

func TestProgressOverAnEarlierVersionStartsFromNothing(t *testing.T) {
	t0 := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	old := t0.Add(-48 * time.Hour)
	dir := files{"Space.exe": {true, 1000, old}, "icon.png": {true, 10, old}}
	p := NewProgress([]FileSize{{"Space.exe", 1000}, {"icon.png", 10}}, dir.stat, true, t0)
	if f, doing := p.Step(dir.stat, t0.Add(time.Second)); f > .15 || doing != DoingClose {
		t.Fatalf("the old files count as written: %v %q", f, doing)
	}
	dir["Space.exe"] = Stat{true, 0, t0}
	if f, doing := p.Step(dir.stat, t0.Add(2*time.Second)); f > .25 || doing != DoingClose {
		t.Fatalf("a truncated file: %v %q", f, doing)
	}
	dir["Space.exe"] = Stat{true, 600, t0}
	if f, doing := p.Step(dir.stat, t0.Add(3*time.Second)); doing != DoingFiles || f < .5 {
		t.Fatalf("rewriting Space.exe: %v %q", f, doing)
	}
}

func TestProgressKeepsMovingWhileNSISClosesSpace(t *testing.T) {
	t0 := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	dir := files{}
	p := NewProgress([]FileSize{{"Space.exe", 100}}, dir.stat, true, t0)
	f, doing := p.Step(dir.stat, t0.Add(11*time.Second))
	if doing != DoingClose || f < .6 || f >= progressCap {
		t.Fatalf("waiting for Space: %v %q", f, doing)
	}
	dir["Space.exe"] = Stat{true, 100, t0}
	next, doing := p.Step(dir.stat, t0.Add(11*time.Second+Tick))
	if doing != DoingRegister || next <= f || next-f > .1 {
		t.Fatalf("one sample wrote all bytes: %v after %v, %q", next, f, doing)
	}
	if last, _ := p.Step(dir.stat, t0.Add(time.Hour)); last != progressCap {
		t.Fatalf("still waiting for NSIS to exit: %v", last)
	}
}

func TestCells(t *testing.T) {
	for _, c := range []struct {
		f    float64
		want int
	}{{0, 0}, {.03, 0}, {.5, 7}, {.99, 14}, {1, 14}, {-1, 0}, {2, 14}} {
		if got := Cells(c.f, 14); got != c.want {
			t.Errorf("Cells(%v) = %d, want %d", c.f, got, c.want)
		}
	}
}
