package lyrics

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Status is where a song's lyrics are.
type Status int

const (
	// Unasked: nobody opened its lyrics yet.
	Unasked Status = iota
	// Off: fetching lyrics is turned off in Pengaturan.
	Off
	// Searching: being looked for, on the device or at LRCLIB.
	Searching
	// Found: synced lyrics.
	Found
	// Missing: LRCLIB has no synced lyrics for it.
	Missing
	// Instrumental: the song has no words.
	Instrumental
	// Failed: LRCLIB could not be reached, or asked to wait.
	Failed
)

// RetryAfter is how long a failed search waits before it may be tried
// again, when LRCLIB did not say.
const RetryAfter = 30 * time.Second

// Finder looks for songs' lyrics without holding up whoever asks: Ask
// starts a search in the background and says where it is; Changed is
// called when a search ends, for the island to draw again. Nothing is
// sent anywhere until Ask, and not while On says no.
type Finder struct {
	Client  *Client
	Cache   Cache
	On      func() bool
	Changed func()
	Now     func() time.Time

	mu    sync.Mutex
	songs map[string]*song
}

type song struct {
	status Status
	lines  []Line
	retry  time.Time
}

// keepSongs is how many songs a Finder remembers in memory.
const keepSongs = 200

func (f *Finder) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

// Lines is q's lyrics if they were found, never asking anyone.
func (f *Finder) Lines(q Query) []Line {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s := f.songs[Key(q)]; s != nil && s.status == Found {
		return s.lines
	}
	return nil
}

// Ask is where q's lyrics are, starting a search when none was made (or
// the last one failed and may be tried again). It never waits.
func (f *Finder) Ask(q Query) (Status, []Line) {
	if f.On != nil && !f.On() {
		return Off, nil
	}
	if q.Track == "" {
		return Missing, nil
	}
	k := Key(q)
	f.mu.Lock()
	defer f.mu.Unlock()
	if s := f.songs[k]; s != nil && (s.status != Failed || f.now().Before(s.retry)) {
		return s.status, s.lines
	}
	if f.songs == nil || len(f.songs) >= keepSongs {
		f.songs = map[string]*song{}
	}
	f.songs[k] = &song{status: Searching}
	go f.search(k, q)
	return Searching, nil
}

// search looks on the device, then at LRCLIB, and keeps the answer.
func (f *Finder) search(k string, q Query) {
	s := &song{}
	if r, found, ok := f.Cache.Get(q, f.now()); ok {
		s.status, s.lines = statusOf(r, found)
	} else if f.Client == nil {
		s.status = Missing
	} else {
		r, err := f.Client.Get(context.Background(), q)
		switch {
		case err == nil:
			found := r.Instrumental || len(r.Synced) > 0
			f.Cache.Put(q, r, found, f.now())
			s.status, s.lines = statusOf(r, found)
		case errors.Is(err, ErrNotFound):
			f.Cache.Put(q, Result{}, false, f.now())
			s.status = Missing
		default:
			s.status = Failed
			s.retry = f.now().Add(RetryAfter)
			if at := f.Client.Retry(); at.After(s.retry) {
				s.retry = at
			}
		}
	}
	f.mu.Lock()
	if f.songs != nil {
		f.songs[k] = s
	}
	f.mu.Unlock()
	if f.Changed != nil {
		f.Changed()
	}
}

func statusOf(r Result, found bool) (Status, []Line) {
	switch {
	case r.Instrumental:
		return Instrumental, nil
	case found && len(r.Synced) > 0:
		return Found, r.Synced
	default:
		return Missing, nil
	}
}
