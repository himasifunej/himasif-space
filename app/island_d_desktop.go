//go:build !js

package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/island"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Pulau Ace, option D (canvas "Pulau Ace — terbuka compact", de3d2b867c70,
// the owner's choice of 13 Dec 2026): at rest as the hide setting says;
// under the pointer one line, as B (stripLine); a click opens A's card,
// 440×148 at most; every notice is one line, its click A's details; the
// "+" opens Aksi cepat, C's row; the music is one line with its lyric and
// a karaoke mic, which opens the lyrics beside the song (lyricsCard).

// islandModeEvery is how often the strip's line is read again.
const islandModeEvery = 5 * time.Second

// stripLine is Ace at rest under the pointer, after its eyes: the time,
// the mode (Senyap, the notices waiting, the next meeting, the day) and
// the "+" of Aksi cepat.
func (p *islandPresenter) stripLine(c *ui.Context, f islandFrame, now time.Time) {
	if now.Sub(p.modeAt) >= islandModeEvery || p.mode == "" {
		p.mode, p.modeAt = p.stripMode(now, f), now
	}
	ui.Row(c).Fill().AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, islandClock(now)).FontSize(13).FontWeight(600).FontFeatures("tnum").Shrink(0)
		ui.Text(c, p.mode).FontSize(13).MaxLines(1).Grow(1).MinWidth(0).TextColor(islandMuted)
		if p.islandPlus(c, 28) {
			p.openActions()
		}
	})
}

// stripMode is the strip's line: what Ace is set to, or what comes.
func (p *islandPresenter) stripMode(now time.Time, f islandFrame) string {
	if on, until := p.d.muted(now); on {
		return "Senyap sampai " + until.In(timeutil.Zone(timeutil.DefaultZoneName)).Format("15.04")
	}
	if f.inbox > 0 {
		return fmt.Sprintf("%d kabar menunggu", f.inbox)
	}
	if p.d.app == nil {
		if p.spikeLive != nil {
			return "Rapat Divisi · 14.00 (contoh)"
		}
		return ""
	}
	if s := p.d.app.IslandToday(now); s != "" {
		return s
	}
	return islandDayLine(p.d.app.IslandDay(now))
}

// islandLyric is a line of synced lyrics: when it is sung, and what.
type islandLyric struct {
	At   time.Duration
	Text string
}

// islandLyricsSource gives a song's synced lyrics, or none. Space has no
// source yet: where lyrics come from (none, the user's own .lrc files, an
// online service such as LRCLIB with the user's consent) is the owner's
// decision, and no outside service is called without it. Until then the
// lyrics card says that the song has none.
type islandLyricsSource interface {
	Lyrics(m islandMedia) []islandLyric
}

// islandNoLyrics is the source while there is none.
type islandNoLyrics struct{}

func (islandNoLyrics) Lyrics(islandMedia) []islandLyric { return nil }

// islandLyricsFrom is the source the island reads.
var islandLyricsFrom islandLyricsSource = islandNoLyrics{}

// lyricsOf is the synced lyrics of m, or none.
func (p *islandPresenter) lyricsOf(m islandMedia) []islandLyric {
	if m.Title == "" {
		return nil
	}
	return islandLyricsFrom.Lyrics(m)
}

// islandLyricAt is the index of the line sung at position at, or -1 before
// the first.
func islandLyricAt(lines []islandLyric, at time.Duration) int {
	i := -1
	for k, l := range lines {
		if l.At > at {
			break
		}
		i = k
	}
	return i
}

// islandMediaLine is the music strip's line: the lyric being sung when
// there are lyrics, else the song and who plays it.
func islandMediaLine(m islandMedia, lines []islandLyric, now time.Time) string {
	if i := islandLyricAt(lines, m.positionAt(now)); i >= 0 && lines[i].Text != "" {
		return lines[i].Text
	}
	if m.Artist != "" {
		return m.Title + " · " + m.Artist
	}
	return m.Title
}

// lyricsCard is the music with its lyrics (520×148): the song, its
// progress and controls, the mic on, at the left; the synced lyrics at the
// right, the line sung bright and the next dimmer; an X back to the strip.
func (p *islandPresenter) lyricsCard(c *ui.Context, m islandMedia, now time.Time, reduced bool) {
	lines := p.lyricsOf(m)
	ui.Row(c).Fill().Gap(16).Children(func() {
		ui.Column(c).Width(196).Shrink(0).FillHeight().Gap(6).Children(func() {
			ui.Row(c).FillWidth().Height(18).Children(func() {
				ui.Box(c).Width(island.EyePair + 10).Shrink(0)
				ui.Text(c, "Lirik").FontSize(12).FontWeight(500).TextColor(islandMuted)
			})
			islandSong(c, m, 36)
			islandProgress(c, m, now)
			ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
				if p.islandMic(c, true, 28) {
					p.lyrics = false // back to the card without lyrics
				}
				ui.Box(c).Grow(1)
				p.mediaControls(c, m)
			})
		})
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Gap(2).Children(func() {
			ui.Row(c).FillWidth().Height(18).Children(func() {
				ui.Box(c).Grow(1)
				if p.islandArrow(c, "Tutup lirik", islandIcons["close"]) {
					p.expander.Reset()
					p.lyrics = false
				}
			})
			if len(lines) == 0 {
				ui.Box(c).Grow(1).FillWidth().Center().Children(func() {
					ui.Text(c, "Lirik belum tersedia untuk lagu ini").FontSize(13).MaxLines(2).TextColor(islandMuted)
				})
				return
			}
			at := islandLyricAt(lines, m.positionAt(now))
			// The line sung, one before it and two after.
			for k := at - 1; k <= at+2; k++ {
				text, color := "", ui.RGBA(islandText.R, islandText.G, islandText.B, .28)
				if k >= 0 && k < len(lines) {
					text = lines[k].Text
				}
				switch k {
				case at:
					color = islandText
				case at + 1:
					color = ui.RGBA(islandText.R, islandText.G, islandText.B, .5)
				}
				ui.Text(c.Key(fmt.Sprint("lyric-", k)), text).FontSize(15).FontWeight(600).MaxLines(1).TextColor(color)
			}
		})
	})
}
