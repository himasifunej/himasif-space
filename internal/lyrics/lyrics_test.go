package lyrics

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Every test talks to a fake LRCLIB (httptest); none calls lrclib.net.

const sample = "[ar:Contoh]\n[00:01.50]Baris satu\n[00:04.00][00:20.25]Reff\n\n[00:09.123]Baris tiga\nbukan baris\n"

func TestParseLRC(t *testing.T) {
	got := ParseLRC(sample)
	want := []Line{{1500 * time.Millisecond, "Baris satu"}, {4 * time.Second, "Reff"}, {9123 * time.Millisecond, "Baris tiga"}, {20250 * time.Millisecond, "Reff"}}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d: %v, want %v", i, got[i], want[i])
		}
	}
	if l := ParseLRC("[offset:500]\n[00:02.00]a"); len(l) != 1 || l[0].At != 1500*time.Millisecond {
		t.Errorf("offset: %v", l)
	}
	if l := ParseLRC("[xx:yy]a\n[01:75.00]b"); len(l) != 0 {
		t.Errorf("bad stamps kept: %v", l)
	}
}

// fake is LRCLIB: /api/get knows one song, /api/search another.
type fake struct {
	*httptest.Server
	mu     sync.Mutex
	hits   []string
	agents []string
	status int // forced status for every request, 0 none
	retry  string
	inFly  atomic.Int32
	maxFly atomic.Int32
	delay  time.Duration
}

func newFake(t *testing.T) *fake {
	f := &fake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := f.inFly.Add(1)
		defer f.inFly.Add(-1)
		for m := f.maxFly.Load(); n > m && !f.maxFly.CompareAndSwap(m, n); m = f.maxFly.Load() {
		}
		time.Sleep(f.delay)
		f.mu.Lock()
		f.hits = append(f.hits, r.URL.Path+"?"+r.URL.RawQuery)
		f.agents = append(f.agents, r.UserAgent())
		status, retry := f.status, f.retry
		f.mu.Unlock()
		if status != 0 {
			if retry != "" {
				w.Header().Set("Retry-After", retry)
			}
			w.WriteHeader(status)
			return
		}
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/get" && q.Get("track_name") == "Lagu" && q.Get("artist_name") == "Penyanyi":
			w.Write([]byte(`{"id":1,"trackName":"Lagu","duration":200,"instrumental":false,"plainLyrics":"x","syncedLyrics":"[00:01.00]Halo\n[00:03.00]Dunia"}`))
		case r.URL.Path == "/api/get" && q.Get("track_name") == "Tanpa Kata":
			w.Write([]byte(`{"id":2,"duration":100,"instrumental":true,"plainLyrics":null,"syncedLyrics":null}`))
		case r.URL.Path == "/api/search" && q.Get("track_name") == "Cari":
			w.Write([]byte(`[{"id":3,"duration":50,"syncedLyrics":"[00:01.00]salah durasi"},{"id":4,"duration":181.4,"syncedLyrics":null},{"id":5,"duration":182,"syncedLyrics":"[00:02.00]ketemu"}]`))
		case r.URL.Path == "/api/search":
			w.Write([]byte(`[]`))
		default:
			w.WriteHeader(404)
			w.Write([]byte(`{"message":"Failed to find specified track","name":"TrackNotFound","statusCode":404}`))
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fake) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.hits...)
}

func TestClientGet(t *testing.T) {
	f := newFake(t)
	c := New(f.URL, Agent("1.0.8"))
	r, err := c.Get(context.Background(), Query{Track: "Lagu", Artist: "Penyanyi", Album: "Album", Duration: 200400 * time.Millisecond})
	if err != nil || len(r.Synced) != 2 || r.Synced[1].Text != "Dunia" {
		t.Fatalf("got %v %v", r, err)
	}
	hit := f.requests()[0]
	for _, want := range []string{"track_name=Lagu", "artist_name=Penyanyi", "album_name=Album", "duration=200"} {
		if !strings.Contains(hit, want) {
			t.Errorf("request %q has no %q", hit, want)
		}
	}
	if a := f.agents[0]; a != "HIMASIF Space v1.0.8 (https://github.com/himasifunej/himasif-space)" {
		t.Errorf("User-Agent %q", a)
	}
	// Only the song: four fields, nothing else.
	if n := strings.Count(hit, "="); n != 4 {
		t.Errorf("request %q sends %d fields", hit, n)
	}
	if r, err := c.Get(context.Background(), Query{Track: "Tanpa Kata", Artist: "X"}); err != nil || !r.Instrumental {
		t.Errorf("instrumental: %v %v", r, err)
	}
	// Not known as reported: the search, by duration.
	if r, err := c.Get(context.Background(), Query{Track: "Cari", Artist: "X", Duration: 180 * time.Second}); err != nil || len(r.Synced) != 1 || r.Synced[0].Text != "ketemu" {
		t.Errorf("search: %v %v", r, err)
	}
	if _, err := c.Get(context.Background(), Query{Track: "Tidak Ada", Artist: "X"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	if _, err := c.Get(context.Background(), Query{Track: "Tanpa artis"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("no artist: %v", err)
	}
}

func TestClientHonoursRetryAfter(t *testing.T) {
	f := newFake(t)
	f.status, f.retry = 429, "120"
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	c := New(f.URL, Agent(""))
	c.now = func() time.Time { return now }
	if _, err := c.Get(context.Background(), Query{Track: "Lagu", Artist: "Penyanyi"}); !errors.Is(err, ErrBusy) {
		t.Fatalf("429: %v", err)
	}
	if got := c.Retry(); !got.Equal(now.Add(2 * time.Minute)) {
		t.Errorf("retry at %v", got)
	}
	f.status = 0
	now = now.Add(time.Minute)
	if _, err := c.Get(context.Background(), Query{Track: "Lagu", Artist: "Penyanyi"}); !errors.Is(err, ErrBusy) {
		t.Errorf("asked before Retry-After: %v", err)
	}
	if n := len(f.requests()); n != 1 {
		t.Errorf("%d requests while waiting", n)
	}
	now = now.Add(2 * time.Minute)
	if _, err := c.Get(context.Background(), Query{Track: "Lagu", Artist: "Penyanyi"}); err != nil {
		t.Errorf("after Retry-After: %v", err)
	}
}

func TestClientTimesOut(t *testing.T) {
	f := newFake(t)
	f.delay = 300 * time.Millisecond
	c := New(f.URL, Agent(""))
	c.http.Timeout = 50 * time.Millisecond
	start := time.Now()
	if _, err := c.Get(context.Background(), Query{Track: "Lagu", Artist: "Penyanyi"}); err == nil {
		t.Fatal("no timeout")
	}
	if d := time.Since(start); d > 250*time.Millisecond {
		t.Errorf("waited %v", d)
	}
}

func TestCache(t *testing.T) {
	c := Cache{Dir: t.TempDir()}
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	q := Query{Track: "Lagu", Artist: "Penyanyi", Duration: 200 * time.Second}
	if _, _, ok := c.Get(q, now); ok {
		t.Fatal("empty cache has it")
	}
	c.Put(q, Result{Synced: []Line{{time.Second, "Halo"}}}, true, now)
	// The same song, spelt with other spaces and case.
	if r, found, ok := c.Get(Query{Track: " lagu ", Artist: "PENYANYI", Duration: 200400 * time.Millisecond}, now.Add(365*24*time.Hour)); !ok || !found || r.Synced[0].Text != "Halo" {
		t.Errorf("found: %v %v %v", r, found, ok)
	}
	miss := Query{Track: "Tidak", Artist: "Ada"}
	c.Put(miss, Result{}, false, now)
	if _, found, ok := c.Get(miss, now.Add(time.Hour)); !ok || found {
		t.Errorf("miss: %v %v", found, ok)
	}
	if _, _, ok := c.Get(miss, now.Add(MissFor+time.Hour)); ok {
		t.Error("stale miss kept")
	}
	// The folder does not list what was played.
	des, _ := os.ReadDir(c.Dir)
	for _, de := range des {
		if strings.Contains(strings.ToLower(de.Name()), "lagu") {
			t.Errorf("file %q names the song", de.Name())
		}
	}
	for i := range Keep + 5 {
		c.Put(Query{Track: "t" + string(rune('a'+i%26)) + strings.Repeat("x", i), Artist: "a"}, Result{}, false, now)
	}
	des, _ = os.ReadDir(c.Dir)
	if n := len(des); n > Keep {
		t.Errorf("%d files kept", n)
	}
}

func TestFinder(t *testing.T) {
	f := newFake(t)
	f.delay = 20 * time.Millisecond
	changed := make(chan struct{}, 8)
	on := true
	var mu sync.Mutex
	fd := &Finder{Client: New(f.URL, Agent("")), Cache: Cache{Dir: t.TempDir()}, On: func() bool { mu.Lock(); defer mu.Unlock(); return on }, Changed: func() { changed <- struct{}{} }}
	q := Query{Track: "Lagu", Artist: "Penyanyi", Duration: 200 * time.Second}
	if l := fd.Lines(q); l != nil {
		t.Fatal("lines before asking")
	}
	if n := len(f.requests()); n != 0 {
		t.Fatalf("%d requests before Ask", n)
	}
	start := time.Now()
	st, _ := fd.Ask(q)
	if st != Searching || time.Since(start) > 10*time.Millisecond {
		t.Fatalf("Ask %v took %v", st, time.Since(start))
	}
	// Asked again every frame while searching: one request.
	for range 50 {
		fd.Ask(q)
	}
	<-changed
	if st, lines := fd.Ask(q); st != Found || len(lines) != 2 || len(fd.Lines(q)) != 2 {
		t.Fatalf("after search: %v %v", st, lines)
	}
	if n := len(f.requests()); n != 1 {
		t.Errorf("%d requests", n)
	}
	// Another Finder (Space opened again) reads the device's cache.
	fd2 := &Finder{Client: New(f.URL, Agent("")), Cache: fd.Cache, Changed: fd.Changed}
	fd2.Ask(q)
	<-changed
	if st, _ := fd2.Ask(q); st != Found || len(f.requests()) != 1 {
		t.Errorf("cache: %v, %d requests", st, len(f.requests()))
	}
	// Missing.
	fd.Ask(Query{Track: "Tidak Ada", Artist: "X"})
	<-changed
	if st, _ := fd.Ask(Query{Track: "Tidak Ada", Artist: "X"}); st != Missing {
		t.Errorf("missing: %v", st)
	}
	// Turned off: nothing sent.
	mu.Lock()
	on = false
	mu.Unlock()
	before := len(f.requests())
	if st, _ := fd.Ask(Query{Track: "Baru", Artist: "X"}); st != Off {
		t.Errorf("off: %v", st)
	}
	if len(f.requests()) != before {
		t.Error("asked LRCLIB while off")
	}
	if f.maxFly.Load() > 1 {
		t.Errorf("%d requests at once", f.maxFly.Load())
	}
}

func TestFinderFailsAndRetries(t *testing.T) {
	f := newFake(t)
	f.status = 500
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	changed := make(chan struct{}, 4)
	fd := &Finder{Client: New(f.URL, Agent("")), Cache: Cache{Dir: t.TempDir()}, Changed: func() { changed <- struct{}{} }, Now: func() time.Time { mu.Lock(); defer mu.Unlock(); return now }}
	q := Query{Track: "Lagu", Artist: "Penyanyi"}
	fd.Ask(q)
	<-changed
	if st, _ := fd.Ask(q); st != Failed {
		t.Fatalf("failed: %v", st)
	}
	if n := len(f.requests()); n != 1 {
		t.Errorf("%d requests", n)
	}
	f.mu.Lock()
	f.status = 0
	f.mu.Unlock()
	mu.Lock()
	now = now.Add(RetryAfter + time.Second)
	mu.Unlock()
	if st, _ := fd.Ask(q); st != Searching {
		t.Errorf("retry: %v", st)
	}
	<-changed
	if st, _ := fd.Ask(q); st != Found {
		t.Errorf("after retry: %v", st)
	}
	// A failure is not kept on the device.
	if _, _, ok := (Cache{Dir: t.TempDir()}).Get(q, now); ok {
		t.Error("cache")
	}
}
