//go:build !js

package main

import (
	"os"
	"path/filepath"

	"github.com/himasifunej/himasif-space/internal/lyrics"
)

// islandLRCLIB is the lyrics card's source (#139): LRCLIB, asked only when
// the mic opens the card, with the song's title, artist, album and
// duration as the player reports them; what it answers is kept on this
// device (lyrics.Cache). Pengaturan › Notifikasi dan pulau Ace turns it
// off (LyricsFetch).
type islandLRCLIB struct {
	d *desktopDevice
	f *lyrics.Finder
}

// newIslandLRCLIB is d's source, its cache in the user's cache folder
// (%LocalAppData% on Windows), base LRCLIB or a test server.
func newIslandLRCLIB(d *desktopDevice, base string) *islandLRCLIB {
	s := &islandLRCLIB{d: d}
	dir := ""
	if cache, err := os.UserCacheDir(); err == nil {
		dir = filepath.Join(cache, "himasif-space", "lirik")
	}
	s.f = &lyrics.Finder{
		Client: lyrics.New(base, lyrics.Agent(appVersion())),
		Cache:  lyrics.Cache{Dir: dir},
		On:     s.on,
		Changed: func() {
			// A search ended: draw the island again, on its thread.
			if d.win == nil {
				return
			}
			d.win.Update(func() {
				if p := d.island; p != nil && p.win != nil && p.win.IsVisible() {
					p.win.Update(func() {})
				}
			})
		},
	}
	return s
}

func (s *islandLRCLIB) on() bool {
	prefs, ok := s.d.notificationPrefs.Load().(devicePreferences)
	return !ok || prefs.LyricsFetch
}

func islandLyricsQuery(m islandMedia) lyrics.Query {
	return lyrics.Query{Track: m.Title, Artist: m.Artist, Album: m.Album, Duration: m.Duration}
}

func islandLyricsLines(lines []lyrics.Line) []islandLyric {
	out := make([]islandLyric, len(lines))
	for i, l := range lines {
		out[i] = islandLyric{At: l.At, Text: l.Text}
	}
	return out
}

func (s *islandLRCLIB) Lyrics(m islandMedia) []islandLyric {
	return islandLyricsLines(s.f.Lines(islandLyricsQuery(m)))
}

func (s *islandLRCLIB) Ask(m islandMedia) ([]islandLyric, string, string) {
	st, lines := s.f.Ask(islandLyricsQuery(m))
	switch st {
	case lyrics.Found:
		return islandLyricsLines(lines), "", "LRCLIB"
	case lyrics.Searching:
		return nil, "Mencari lirik…", ""
	case lyrics.Off:
		return nil, "Pengambilan lirik dimatikan di Pengaturan", ""
	case lyrics.Instrumental:
		return nil, "Lagu ini instrumental", ""
	case lyrics.Failed:
		return nil, "Lirik belum bisa dimuat. Coba lagi sebentar lagi.", ""
	default:
		return nil, islandLyricsNone, ""
	}
}
