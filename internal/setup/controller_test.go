package setup

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// fakeSystem is Windows for the flow: Space's folder in memory, an NSIS
// run that waits for the test.
type fakeSystem struct {
	mu         sync.Mutex
	dir, ver   string
	running    bool
	extractErr error
	code       int
	runErr     error
	ran        []string
	opened     []string
	cleaned    int
	files      files
	release    chan struct{}
}

func newFake() *fakeSystem {
	return &fakeSystem{files: files{}, release: make(chan struct{})}
}

func (f *fakeSystem) Registered() (string, string) { return f.dir, f.ver }
func (f *fakeSystem) LocalAppData() string         { return `C:\Users\ana\AppData\Local` }
func (f *fakeSystem) SpaceRunning(string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running
}
func (f *fakeSystem) Extract() (string, func(), error) {
	if f.extractErr != nil {
		return "", nil, f.extractErr
	}
	return `C:\Temp\space-pasang-1\space-setup.exe`, func() {
		f.mu.Lock()
		f.cleaned++
		f.mu.Unlock()
	}, nil
}
func (f *fakeSystem) RunInstaller(path, dir string) (int, error) {
	f.mu.Lock()
	f.ran = append(f.ran, NSISCommandLine(path, dir))
	f.mu.Unlock()
	<-f.release
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = false
	return f.code, f.runErr
}
func (f *fakeSystem) Stat(_, name string) Stat {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.files[name]
}
func (f *fakeSystem) OpenSpace(dir string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, dir)
	return nil
}

var testPayload = Payload{Version: "1.2.0", Files: []FileSize{{"Space.exe", 1000}, {"icon.png", 10}}}

// harness runs a controller with its window's thread as a queue the test
// drains, and its clocks in the test's hands.
type harness struct {
	t      *testing.T
	ctl    *Controller
	sys    *fakeSystem
	queue  chan func()
	ticks  chan time.Time
	later  []func()
	quit   bool
	now    time.Time
	closed bool
}

func newHarness(t *testing.T, sys *fakeSystem) *harness {
	h := &harness{t: t, sys: sys, queue: make(chan func(), 64), ticks: make(chan time.Time), now: time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)}
	h.ctl = NewController(testPayload, sys, func(fn func()) { h.queue <- fn }, func() { h.quit = true })
	started := h.now
	h.ctl.now = func() time.Time { return started }
	h.ctl.after = func(_ time.Duration, fn func()) { h.queue <- func() { h.later = append(h.later, fn) } }
	h.ctl.tick = func(time.Duration) (<-chan time.Time, func()) { return h.ticks, func() {} }
	return h
}

// drain applies what the flow sent to the window until want holds.
func (h *harness) until(want func() bool) {
	h.t.Helper()
	deadline := time.After(5 * time.Second)
	for !want() {
		select {
		case fn := <-h.queue:
			fn()
		case <-deadline:
			h.t.Fatalf("the flow did not get there; state %v, failure %+v", h.ctl.State, h.ctl.Failure)
		}
	}
}

func (h *harness) tick(d time.Duration) {
	h.now = h.now.Add(d)
	h.ticks <- h.now
}

func TestInstallFirstTimeOpensSpace(t *testing.T) {
	sys := newFake()
	h := newHarness(t, sys)
	if h.ctl.Action() != "Pasang Space" || h.ctl.Where() != `Untuk akunmu di …\Programs\Space` {
		t.Fatalf("Ready says %q, %q", h.ctl.Action(), h.ctl.Where())
	}
	h.ctl.Install()
	if h.ctl.State != Installing || !h.ctl.Busy() {
		t.Fatalf("after the click: %v", h.ctl.State)
	}
	h.tick(Tick)
	h.until(func() bool { return h.ctl.Doing == DoingPrepare })
	sys.mu.Lock()
	sys.files["Space.exe"] = Stat{true, 500, h.now}
	sys.mu.Unlock()
	h.tick(time.Second)
	h.until(func() bool { return h.ctl.Fraction > .4 })
	close(sys.release)
	h.until(func() bool { return h.ctl.State == Done })
	if h.ctl.Fraction != 1 || h.ctl.Busy() {
		t.Errorf("Done at %v, busy %v", h.ctl.Fraction, h.ctl.Busy())
	}
	if len(sys.ran) != 1 || sys.ran[0] != `"C:\Temp\space-pasang-1\space-setup.exe" /S /D=C:\Users\ana\AppData\Local\Programs\Space` {
		t.Errorf("NSIS ran as %q", sys.ran)
	}
	if len(sys.opened) != 1 || sys.cleaned != 1 {
		t.Errorf("Space opened %v, temporary folder removed %d times", sys.opened, sys.cleaned)
	}
	h.until(func() bool { return len(h.later) == 1 })
	h.later[0]()
	h.until(func() bool { return h.quit })
}

func TestUpdateKeepsTheRegisteredFolder(t *testing.T) {
	sys := newFake()
	sys.dir, sys.ver = `D:\Aplikasi\Space`, "1.1.2"
	h := newHarness(t, sys)
	if h.ctl.Action() != "Perbarui Space" || h.ctl.Where() != `Space 1.1.2 ada di …\Aplikasi\Space` {
		t.Fatalf("over 1.1.2: %q, %q", h.ctl.Action(), h.ctl.Where())
	}
	sys.ver = "1.2.0"
	if h := newHarness(t, sys); h.ctl.Action() != "Pasang ulang" {
		t.Fatalf("over the same version: %q", h.ctl.Action())
	}
	h.ctl.Install()
	close(sys.release)
	h.until(func() bool { return h.ctl.State == Done })
	if sys.ran[0] != `"C:\Temp\space-pasang-1\space-setup.exe" /S /D=D:\Aplikasi\Space` {
		t.Errorf("NSIS ran as %q", sys.ran)
	}
}

func TestRunningSpaceIsAskedFirst(t *testing.T) {
	sys := newFake()
	sys.running = true
	h := newHarness(t, sys)
	h.ctl.Install()
	if h.ctl.State != AskClose || len(sys.ran) != 0 {
		t.Fatalf("Space runs: %v, NSIS ran %v", h.ctl.State, sys.ran)
	}
	h.ctl.Back()
	if h.ctl.State != Ready {
		t.Fatalf("Batal: %v", h.ctl.State)
	}
	h.ctl.Install()
	h.ctl.CloseAndInstall()
	h.tick(Tick)
	h.until(func() bool { return h.ctl.Doing == DoingClose })
	close(sys.release)
	h.until(func() bool { return h.ctl.State == Done })
}

func TestFailureOffersRetry(t *testing.T) {
	sys := newFake()
	sys.code = 2
	h := newHarness(t, sys)
	h.ctl.Install()
	sys.release <- struct{}{}
	h.until(func() bool { return h.ctl.State == Failed })
	if h.ctl.Failure.Title != "Space masih berjalan" || len(sys.opened) != 0 || h.ctl.Busy() {
		t.Fatalf("failure %+v, opened %v", h.ctl.Failure, sys.opened)
	}
	sys.code = 0
	h.ctl.Retry()
	if h.ctl.State != Installing || h.ctl.Failure != nil {
		t.Fatalf("Coba lagi: %v %+v", h.ctl.State, h.ctl.Failure)
	}
	close(sys.release)
	h.until(func() bool { return h.ctl.State == Done })
	if len(sys.ran) != 2 {
		t.Errorf("NSIS ran %d times", len(sys.ran))
	}
}

func TestBrokenPayloadCannotInstall(t *testing.T) {
	sys := newFake()
	sys.extractErr = errors.New("disk full")
	h := newHarness(t, sys)
	h.ctl.Install()
	h.until(func() bool { return h.ctl.State == Failed })
	if h.ctl.Failure.Title != BrokenFailure.Title || len(sys.ran) != 0 {
		t.Fatalf("%+v, ran %v", h.ctl.Failure, sys.ran)
	}
}

// shot renders the view at scale into SPACE_SETUP_SHOTS/name.png, for a
// person to look at; without the variable it only renders.
func shot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	tt.Frame()
	img := tt.Image()
	dir := os.Getenv("SPACE_SETUP_SHOTS")
	if dir == "" {
		return
	}
	out, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if err := png.Encode(out, img); err != nil {
		t.Fatal(err)
	}
}

func newViewTester(t *testing.T, v *View, reduced bool) *ui.Tester {
	t.Helper()
	_ = RegisterFonts()
	return ui.NewTesterWith(v.Draw, WindowWidth, WindowHeight, ui.TesterOptions{
		Dark: true, Now: time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC), Preferences: ui.Preferences{ReduceMotion: reduced}})
}

func TestViewPages(t *testing.T) {
	sys := newFake()
	h := newHarness(t, sys)
	var minimized, closed int
	v := &View{C: h.ctl, Win: Window{Minimize: func() { minimized++ }, Close: func() { closed++ }}}
	tt := newViewTester(t, v, false)
	for _, s := range []string{"Hai, aku Ace.", "Space", "Ruang Kerja HIMASIF · 1.2.0", "Pasang Space", `Untuk akunmu di …\Programs\Space`} {
		if !tt.HasText(s) {
			t.Errorf("Ready lacks %q; texts %q", s, tt.Texts())
		}
	}
	for _, scale := range []float32{1, 1.5, 2} {
		tt.SetScale(scale)
		shot(t, tt, "siap-"+map[float32]string{1: "100", 1.5: "150", 2: "200"}[scale])
	}
	tt.SetScale(1)
	if err := tt.Click("Kecilkan"); err != nil || minimized != 1 {
		t.Fatalf("minimize: %v, %d", err, minimized)
	}

	sys.running = true
	if err := tt.Click("Pasang Space"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Tutup Space dulu?") || !tt.HasText("Tutup Space dan pasang") {
		t.Fatalf("AskClose: %q", tt.Texts())
	}
	shot(t, tt, "space-berjalan")
	if err := tt.Click("Tutup Space dan pasang"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Memasang Space") || !tt.HasText("Sebentar ya…") {
		t.Fatalf("Installing: %q", tt.Texts())
	}
	// The window does not close halfway.
	_ = tt.Click("Tutup")
	if closed != 0 {
		t.Fatal("the window closed while NSIS runs")
	}
	// Wait for the initial file snapshot before simulating writes by NSIS.
	h.ticks <- h.now
	h.until(func() bool { return h.ctl.Doing == DoingClose })
	sys.mu.Lock()
	sys.files["Space.exe"] = Stat{true, 610, h.now}
	sys.mu.Unlock()
	h.tick(time.Second)
	h.until(func() bool { return h.ctl.Fraction > .5 })
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText(DoingFiles) {
		t.Fatalf("Installing at %v: %q", h.ctl.Fraction, tt.Texts())
	}
	shot(t, tt, "memasang")
	tt.SetScale(2)
	shot(t, tt, "memasang-200")
	tt.SetScale(1)
	sys.code = 1
	sys.release <- struct{}{}
	h.until(func() bool { return h.ctl.State == Failed })
	tt.Frame()
	if !tt.HasText("Pemasangan tidak selesai") || !tt.HasText("Coba lagi") {
		t.Fatalf("Failed: %q", tt.Texts())
	}
	shot(t, tt, "gagal")
	sys.code = 0
	if err := tt.Click("Coba lagi"); err != nil {
		t.Fatal(err)
	}
	close(sys.release)
	h.until(func() bool { return h.ctl.State == Done })
	tt.Frame()
	if !tt.HasText("Siap! Membuka Space…") || !tt.HasText("100%") || !tt.HasText(DoingDone) {
		t.Fatalf("Done: %q", tt.Texts())
	}
	shot(t, tt, "selesai")
	if err := tt.Click("Tutup jendela"); err != nil || closed != 1 {
		t.Fatalf("close after: %v %d", err, closed)
	}
}

func TestDoneLabelAndPercentageChangeTogether(t *testing.T) {
	h := newHarness(t, newFake())
	h.ctl.State, h.ctl.Fraction, h.ctl.Doing = Installing, .865, DoingShortcut
	tt := newViewTester(t, &View{C: h.ctl}, false)
	tt.Frame()
	if !tt.HasText("86%") || tt.HasText(DoingDone) {
		t.Fatalf("while NSIS runs: %q", tt.Texts())
	}
	h.ctl.State, h.ctl.Fraction, h.ctl.Doing = Done, 1, DoingDone
	tt.Frame()
	if !tt.HasText("100%") || !tt.HasText(DoingDone) {
		t.Fatalf("on the first completed frame: %q", tt.Texts())
	}
}

func TestViewReducedMotionStillShowsEverything(t *testing.T) {
	sys := newFake()
	h := newHarness(t, sys)
	v := &View{C: h.ctl}
	tt := newViewTester(t, v, true)
	h.ctl.Install()
	h.ctl.Fraction, h.ctl.Doing = .5, DoingFiles
	tt.Frame()
	if !tt.HasText("50%") || tt.FramePending() {
		t.Fatalf("reduced motion: %q, frames pending %v", tt.Texts(), tt.FramePending())
	}
	shot(t, tt, "memasang-gerak-dikurangi")
	close(sys.release)
	h.until(func() bool { return h.ctl.State == Done })
}

func TestViewBrokenBuild(t *testing.T) {
	quit := 0
	ctl := Broken(func(fn func()) { fn() }, func() {})
	v := &View{C: ctl, Win: Window{Close: func() { quit++ }}}
	tt := newViewTester(t, v, false)
	if !tt.HasText(BrokenFailure.Title) || tt.HasText("Coba lagi") {
		t.Fatalf("broken: %q", tt.Texts())
	}
	shot(t, tt, "rusak")
	if err := tt.Click("Tutup"); err != nil || quit != 1 {
		t.Fatalf("close: %v %d", err, quit)
	}
}
