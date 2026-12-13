package lyrics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Cache keeps what LRCLIB answered on the device, one small file per song,
// so a song is asked once: lyrics for good, "none" for MissFor. It holds at
// most Keep songs, dropping the oldest.
type Cache struct {
	Dir string
}

// MissFor is how long "LRCLIB has none" is kept: songs get lyrics later.
const MissFor = 3 * 24 * time.Hour

// Keep is how many songs the cache holds.
const Keep = 400

type entry struct {
	V     int       `json:"v"`
	At    time.Time `json:"at"`
	Found bool      `json:"found"`
	Result
}

// Key is q's file name: a hash of the song, so the folder does not list
// what was played.
func Key(q Query) string {
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	h := sha256.Sum256([]byte(norm(q.Track) + "\x00" + norm(q.Artist) + "\x00" + norm(q.Album) + "\x00" + strconv.Itoa(seconds(q.Duration))))
	return hex.EncodeToString(h[:16])
}

// Get is what was kept for q: its lyrics (found), or that LRCLIB has none
// (ok, not found); ok is false when nothing is kept or it is stale.
func (c Cache) Get(q Query, now time.Time) (r Result, found, ok bool) {
	if c.Dir == "" {
		return Result{}, false, false
	}
	data, err := os.ReadFile(filepath.Join(c.Dir, Key(q)+".json"))
	if err != nil {
		return Result{}, false, false
	}
	var e entry
	if json.Unmarshal(data, &e) != nil || e.V != 1 {
		return Result{}, false, false
	}
	if !e.Found && now.Sub(e.At) > MissFor {
		return Result{}, false, false
	}
	return e.Result, e.Found, true
}

// Put keeps r for q (found false: LRCLIB has none). Errors are ignored:
// the cache only saves a request.
func (c Cache) Put(q Query, r Result, found bool, now time.Time) {
	if c.Dir == "" {
		return
	}
	if os.MkdirAll(c.Dir, 0o700) != nil {
		return
	}
	data, err := json.Marshal(entry{V: 1, At: now.UTC(), Found: found, Result: r})
	if err != nil {
		return
	}
	f, err := os.CreateTemp(c.Dir, ".lirik-*")
	if err != nil {
		return
	}
	name := f.Name()
	_, werr := f.Write(data)
	if cerr := f.Close(); werr != nil || cerr != nil || os.Rename(name, filepath.Join(c.Dir, Key(q)+".json")) != nil {
		os.Remove(name)
		return
	}
	c.trim()
}

// trim drops the oldest songs past Keep.
func (c Cache) trim() {
	des, err := os.ReadDir(c.Dir)
	if err != nil || len(des) <= Keep {
		return
	}
	type file struct {
		name string
		at   time.Time
	}
	var files []file
	for _, de := range des {
		if !strings.HasSuffix(de.Name(), ".json") {
			continue
		}
		if info, err := de.Info(); err == nil {
			files = append(files, file{de.Name(), info.ModTime()})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].at.Before(files[j].at) })
	for _, f := range files[:max(len(files)-Keep, 0)] {
		os.Remove(filepath.Join(c.Dir, f.name))
	}
}
