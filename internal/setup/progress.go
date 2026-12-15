package setup

import (
	"math"
	"time"
)

// Stat is what the progress needs to know of a file in Space's folder.
type Stat struct {
	Exists bool
	Size   int64
	Mod    time.Time
}

// The share of the bar before the NSIS installer writes files (taking it
// out of the program, closing Space) and after (registering space://,
// shortcuts): the files themselves fill the rest.
const (
	shareBefore = .05
	shareAfter  = .08
	progressCap = .95
	// afterHalf is how long the part after the files takes to fill half
	// of what is left of its share: it is never known when NSIS is done
	// until it exits.
	afterHalf = 900 * time.Millisecond
)

// What the window says the installer is doing.
const (
	DoingPrepare  = "Menyiapkan pemasangan"
	DoingClose    = "Menutup Space"
	DoingFiles    = "Mengekstrak berkas"
	DoingRegister = "Mendaftarkan tautan space://"
	DoingShortcut = "Membuat pintasan"
	DoingDone     = "Selesai"
)

// Progress follows the NSIS installer by the files it writes into Space's
// folder, against the sizes in payload.json. A file there from an earlier
// version counts only once it changed (NSIS truncates it, then writes it),
// so installing over Space starts from nothing as a first install does.
// The fraction never goes back.
type Progress struct {
	files   []FileSize
	base    []Stat
	changed []bool
	closing bool
	started time.Time
	last    time.Time
	written time.Time // when every file had its size
	shown   float64
}

// NewProgress starts following the files as stat finds them now. closing
// tells that Space is running and the installer closes it first.
func NewProgress(files []FileSize, stat func(name string) Stat, closing bool, now time.Time) *Progress {
	p := &Progress{files: files, base: make([]Stat, len(files)), changed: make([]bool, len(files)), closing: closing, started: now, last: now}
	for i, f := range files {
		p.base[i] = stat(f.Name)
	}
	return p
}

// Step reads the files again and returns how far the install is, from 0
// to 95% (Done says 100%), and what the installer is doing.
func (p *Progress) Step(stat func(name string) Stat, now time.Time) (float64, string) {
	var total, done int64
	for i, f := range p.files {
		total += f.Bytes
		s := stat(f.Name)
		if !p.changed[i] && !sameStat(s, p.base[i]) {
			p.changed[i] = true
		}
		if p.changed[i] && s.Exists {
			done += min(s.Size, f.Bytes)
		}
	}
	files := 1.0
	if total > 0 {
		files = float64(done) / float64(total)
	}
	var f float64
	doing := DoingFiles
	switch {
	case done == 0:
		doing = DoingPrepare
		if p.closing {
			doing = DoingClose
		}
	case files < 1:
		f = shareBefore + (1-shareBefore-shareAfter)*files
	default:
		if p.written.IsZero() {
			p.written = now
		}
		since := now.Sub(p.written)
		f = 1 - shareAfter*math.Pow(.5, float64(since)/float64(afterHalf))
		doing = DoingRegister
		if since > afterHalf {
			doing = DoingShortcut
		}
	}
	// NSIS can spend seconds closing Space or write a whole file between
	// samples. Advance while waiting and ease large changes in file size.
	elapsed := max(0, now.Sub(p.started).Seconds())
	waiting := progressCap * (1 - math.Exp(-elapsed/7))
	step := .9 * max(0, now.Sub(p.last).Seconds())
	if now.After(p.last) {
		p.last = now
	}
	p.shown = max(p.shown, min(progressCap, max(f, waiting), p.shown+step))
	return p.shown, doing
}

func sameStat(a, b Stat) bool {
	return a.Exists == b.Exists && a.Size == b.Size && a.Mod.Equal(b.Mod)
}

// Cells is how many of n cells a fraction fills.
func Cells(fraction float64, n int) int {
	return min(n, max(0, int(math.Round(fraction*float64(n)))))
}
