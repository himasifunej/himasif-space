// Package lyrics finds a song's time-synced lyrics for the lyrics card of
// pulau Ace (#139), from LRCLIB (lrclib.net), and keeps what it found on
// the device.
//
// Only the song is sent: its title, artist, album and duration, as the
// player reports them. No account, no API key, nothing about the user. The
// client names itself in User-Agent, as LRCLIB asks, waits as long as a
// 429's Retry-After says, and sends one request at a time. Its sources and
// terms: docs/operations/lirik.md.
package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// BaseURL is LRCLIB's address.
const BaseURL = "https://lrclib.net"

// Timeout is how long one request may take.
const Timeout = 5 * time.Second

// maxBody is the most a response may hold: a song's lyrics are a few KB.
const maxBody = 1 << 20

// Query is a song as the player reports it.
type Query struct {
	Track, Artist, Album string
	// Duration is 0 when unknown (a stream).
	Duration time.Duration
}

// Line is a line of synced lyrics: when it is sung, and what.
type Line struct {
	At   time.Duration `json:"at"`
	Text string        `json:"text"`
}

// Result is what LRCLIB has for a song. Synced is empty when it has only
// plain lyrics or none; Instrumental when the song has no words.
type Result struct {
	Synced       []Line `json:"synced,omitempty"`
	Instrumental bool   `json:"instrumental,omitempty"`
}

var (
	// ErrNotFound: LRCLIB has no such song.
	ErrNotFound = errors.New("lyrics: not found")
	// ErrBusy: LRCLIB asked to wait (429 or 503); try after Retry.
	ErrBusy = errors.New("lyrics: busy")
)

// Client asks LRCLIB. Its zero value is not usable: use New.
type Client struct {
	base  string
	agent string
	http  *http.Client
	now   func() time.Time

	one   sync.Mutex // one request at a time
	mu    sync.Mutex
	until time.Time // no request before, after a 429
}

// New is a client for base (BaseURL, or a test server) naming itself
// agent in User-Agent.
func New(base, agent string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), agent: agent, http: &http.Client{Timeout: Timeout}, now: time.Now}
}

// Agent is the User-Agent of Space version v: the app, its version and its
// project page, as LRCLIB asks; nothing about the user or the device.
func Agent(v string) string {
	if v == "" {
		return "HIMASIF Space (https://github.com/himasifunej/himasif-space)"
	}
	return "HIMASIF Space v" + v + " (https://github.com/himasifunej/himasif-space)"
}

// Retry is when the client asks LRCLIB again after ErrBusy.
func (c *Client) Retry() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.until
}

// Get finds q's synced lyrics: /api/get with the song as reported, then,
// when LRCLIB does not know it so, /api/search by title and artist,
// keeping a result whose duration is within 3 seconds of q's.
func (c *Client) Get(ctx context.Context, q Query) (Result, error) {
	q.Track, q.Artist, q.Album = strings.TrimSpace(q.Track), strings.TrimSpace(q.Artist), strings.TrimSpace(q.Album)
	if q.Track == "" || q.Artist == "" {
		return Result{}, ErrNotFound
	}
	c.one.Lock()
	defer c.one.Unlock()
	v := url.Values{"track_name": {q.Track}, "artist_name": {q.Artist}}
	if q.Album != "" {
		v.Set("album_name", q.Album)
	}
	if s := seconds(q.Duration); s > 0 {
		v.Set("duration", strconv.Itoa(s))
	}
	var got track
	err := c.ask(ctx, "/api/get", v, &got)
	if err == nil {
		return got.result(), nil
	}
	if !errors.Is(err, ErrNotFound) {
		return Result{}, err
	}
	var found []track
	if err := c.ask(ctx, "/api/search", url.Values{"track_name": {q.Track}, "artist_name": {q.Artist}}, &found); err != nil {
		return Result{}, err
	}
	for _, t := range found {
		if q.Duration > 0 && t.Duration > 0 && math.Abs(t.Duration-q.Duration.Seconds()) > 3 {
			continue
		}
		if r := t.result(); r.Instrumental || len(r.Synced) > 0 {
			return r, nil
		}
	}
	return Result{}, ErrNotFound
}

// seconds is d in whole seconds as LRCLIB takes it (1 to 3600), or 0.
func seconds(d time.Duration) int {
	s := int(math.Round(d.Seconds()))
	if s < 1 || s > 3600 {
		return 0
	}
	return s
}

// track is LRCLIB's song, as much of it as Space reads.
type track struct {
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	SyncedLyrics *string `json:"syncedLyrics"`
}

func (t track) result() Result {
	if t.Instrumental {
		return Result{Instrumental: true}
	}
	if t.SyncedLyrics == nil {
		return Result{}
	}
	return Result{Synced: ParseLRC(*t.SyncedLyrics)}
}

// ask GETs path?v into out: ErrNotFound on 404, ErrBusy on 429 or 503
// (holding further requests as Retry-After says, 30 s when it does not).
func (c *Client) ask(ctx context.Context, path string, v url.Values, out any) error {
	c.mu.Lock()
	wait := c.until.After(c.now())
	c.mu.Unlock()
	if wait {
		return ErrBusy
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path+"?"+v.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.agent)
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(out)
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		after := 30 * time.Second
		if s, err := strconv.Atoi(strings.TrimSpace(res.Header.Get("Retry-After"))); err == nil && s >= 0 {
			after = min(time.Duration(s)*time.Second, time.Hour)
		} else if res.StatusCode == http.StatusServiceUnavailable {
			after = time.Second
		}
		c.mu.Lock()
		c.until = c.now().Add(after)
		c.mu.Unlock()
		return ErrBusy
	default:
		return fmt.Errorf("lyrics: LRCLIB answered %d", res.StatusCode)
	}
}
