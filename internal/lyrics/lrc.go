package lyrics

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// ParseLRC reads LRC: lines of "[mm:ss.xx]text", one or more stamps per
// line. Tags such as [ar:…] and lines without a stamp are skipped;
// [offset:±ms] shifts every stamp (positive: earlier). The lines come in
// the order they are sung.
func ParseLRC(s string) []Line {
	var lines []Line
	offset := time.Duration(0)
	for raw := range strings.Lines(s) {
		raw = strings.TrimSpace(raw)
		var stamps []time.Duration
		for strings.HasPrefix(raw, "[") {
			end := strings.IndexByte(raw, ']')
			if end < 0 {
				break
			}
			tag := raw[1:end]
			if at, ok := stamp(tag); ok {
				stamps = append(stamps, at)
			} else if v, ok := strings.CutPrefix(tag, "offset:"); ok {
				if ms, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
					offset = time.Duration(ms) * time.Millisecond
				}
			}
			raw = raw[end+1:]
		}
		text := strings.TrimSpace(raw)
		for _, at := range stamps {
			lines = append(lines, Line{At: at, Text: text})
		}
	}
	for i := range lines {
		lines[i].At = max(lines[i].At-offset, 0)
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].At < lines[j].At })
	return lines
}

// stamp reads "mm:ss", "mm:ss.xx" or "mm:ss.xxx".
func stamp(tag string) (time.Duration, bool) {
	m, rest, ok := strings.Cut(tag, ":")
	if !ok {
		return 0, false
	}
	min, err := strconv.Atoi(m)
	if err != nil || min < 0 {
		return 0, false
	}
	sec, frac, _ := strings.Cut(rest, ".")
	s, err := strconv.Atoi(sec)
	if err != nil || s < 0 || s >= 60 {
		return 0, false
	}
	at := time.Duration(min)*time.Minute + time.Duration(s)*time.Second
	if frac != "" {
		f, err := strconv.Atoi(frac)
		if err != nil || f < 0 || len(frac) > 3 {
			return 0, false
		}
		for range 3 - len(frac) {
			f *= 10
		}
		at += time.Duration(f) * time.Millisecond
	}
	return at, true
}
