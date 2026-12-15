package setup

import (
	"sync"
	"time"

	"github.com/himasifunej/himasif-space/internal/update"
)

// System is what the installer does on the machine: Windows in
// tools/spacesetup, a fake in tests.
type System interface {
	// Registered is the folder and version Space is installed with, from
	// its entry in Apps (UninstallKey), or empty strings.
	Registered() (dir, version string)
	// LocalAppData is %LOCALAPPDATA%.
	LocalAppData() string
	// SpaceRunning tells whether a program of the folder dir runs.
	SpaceRunning(dir string) bool
	// Extract writes the NSIS installer to a new temporary folder and
	// returns its path and how to remove it.
	Extract() (path string, cleanup func(), err error)
	// RunInstaller runs the NSIS installer at path silently into dir and
	// waits for it: its exit code, or an error when it did not start.
	RunInstaller(path, dir string) (code int, err error)
	// Stat describes the file name of the folder dir.
	Stat(dir, name string) Stat
	// OpenSpace starts the installed Space, without waiting for it.
	OpenSpace(dir string) error
}

// State is the page the window shows.
type State int

const (
	// Ready waits for "Pasang Space".
	Ready State = iota
	// AskClose asks to close the running Space before installing.
	AskClose
	// Installing shows the cells filling.
	Installing
	// Done says Space is opening; the window closes soon after.
	Done
	// Failed says what went wrong, with "Coba lagi".
	Failed
)

// Tick is how often the progress reads the files while NSIS runs.
const Tick = 100 * time.Millisecond

// DoneHold is how long the window stays after Space was opened, for Ace's
// "Siap!" to be read.
const DoneHold = 1200 * time.Millisecond

// Controller runs the flow of the window: Ready, maybe AskClose,
// Installing, then Done or Failed. Its fields are read by the view on the
// window's thread; Update (the window's) applies every change there.
type Controller struct {
	Payload Payload
	// Dir is the folder Space goes into, Installed the version there.
	Dir, Installed string

	State    State
	Fraction float64
	Doing    string
	Failure  *Failure

	sys    System
	update func(func())
	now    func() time.Time
	// Quit closes the window and ends the program.
	Quit func()
	// after runs fn after d, off the window's thread (time.AfterFunc;
	// tests replace it).
	after func(d time.Duration, fn func())
	// tick is the progress's clock (a ticker; tests replace it).
	tick func(d time.Duration) (<-chan time.Time, func())

	mu      sync.Mutex
	running bool
}

// NewController prepares the window's flow for payload on sys; update
// runs a function on the window's thread and redraws.
func NewController(payload Payload, sys System, update func(func()), quit func()) *Controller {
	dir, version := sys.Registered()
	c := &Controller{Payload: payload, sys: sys, update: update, Quit: quit, now: time.Now,
		after: func(d time.Duration, fn func()) { time.AfterFunc(d, fn) },
		tick: func(d time.Duration) (<-chan time.Time, func()) {
			t := time.NewTicker(d)
			return t.C, t.Stop
		}}
	c.Dir = InstallDir(dir, sys.LocalAppData())
	c.Installed = version
	return c
}

// Broken is a controller for a build without a usable installer: it
// opens on the failure, without "Coba lagi".
func Broken(update func(func()), quit func()) *Controller {
	f := BrokenFailure
	return &Controller{State: Failed, Failure: &f, update: update, Quit: quit}
}

// Action is the main button's label on Ready: install, update or install
// again, by the version already there.
func (c *Controller) Action() string {
	switch {
	case c.Installed == "":
		return "Pasang Space"
	case update.Compare(c.Payload.Version, c.Installed) > 0:
		return "Perbarui Space"
	}
	return "Pasang ulang"
}

// Where is the line under the button on Ready.
func (c *Controller) Where() string {
	if c.Installed != "" {
		return "Space " + c.Installed + " ada di " + ShortDir(c.Dir)
	}
	return "Untuk akunmu di " + ShortDir(c.Dir)
}

// Busy tells that the NSIS installer runs: the window does not close
// then, since stopping it halfway would leave Space half written.
func (c *Controller) Busy() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running
}

// Install is the main button: it asks first when Space is running.
func (c *Controller) Install() {
	if c.Busy() {
		return
	}
	if c.sys.SpaceRunning(c.Dir) {
		c.State = AskClose
		return
	}
	c.start(false)
}

// CloseAndInstall is "Tutup Space dan pasang": NSIS closes Space (its
// CloseApp, which asks it to quit, then stops it) and installs.
func (c *Controller) CloseAndInstall() {
	if c.Busy() {
		return
	}
	c.start(true)
}

// Back leaves AskClose without installing.
func (c *Controller) Back() { c.State = Ready }

// Retry is "Coba lagi" after a failure: the same as the first click,
// asking again if Space runs.
func (c *Controller) Retry() {
	c.Failure = nil
	c.State = Ready
	c.Install()
}

func (c *Controller) start(closing bool) {
	c.mu.Lock()
	c.running = true
	c.mu.Unlock()
	c.State, c.Fraction, c.Doing, c.Failure = Installing, 0, DoingPrepare, nil
	go c.run(closing)
}

// run installs, off the window's thread.
func (c *Controller) run(closing bool) {
	failure := c.install(closing)
	c.mu.Lock()
	c.running = false
	c.mu.Unlock()
	if failure != nil {
		c.update(func() { c.State, c.Failure = Failed, failure })
		return
	}
	opened := c.sys.OpenSpace(c.Dir)
	c.update(func() {
		c.State, c.Fraction, c.Doing = Done, 1, DoingDone
		if opened != nil {
			// Installed, but not started: say so, and close as usual.
			c.Doing = "Buka Space dari menu Start"
		}
	})
	c.after(DoneHold, func() { c.update(c.Quit) })
}

func (c *Controller) install(closing bool) *Failure {
	path, cleanup, err := c.sys.Extract()
	if err != nil {
		f := BrokenFailure
		return &f
	}
	defer cleanup()
	stat := func(name string) Stat { return c.sys.Stat(c.Dir, name) }
	progress := NewProgress(c.Payload.Files, stat, closing, c.now())
	type result struct {
		code int
		err  error
	}
	exited := make(chan result, 1)
	go func() {
		code, err := c.sys.RunInstaller(path, c.Dir)
		exited <- result{code, err}
	}()
	ticks, stop := c.tick(Tick)
	defer stop()
	for {
		select {
		case r := <-exited:
			return ExitFailure(r.code, r.err)
		case now := <-ticks:
			f, doing := progress.Step(stat, now)
			c.update(func() { c.Fraction, c.Doing = f, doing })
		}
	}
}
