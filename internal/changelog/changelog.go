// Package changelog is every version's notes, newest first: the one
// source of the app's "Yang baru" (Pengaturan › Tentang, read offline),
// the notes publish_update.py signs into the update manifest, and the
// releases the site lists on the landing and /docs/baru. It depends on
// nothing, so the server reads it without the UI.
package changelog

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed changelog.json
var changelogJSON []byte

// Notes is what a version brought, in a few short lines.
type Notes struct {
	Version string   `json:"version"`
	Date    string   `json:"date"` // YYYY-MM-DD
	Title   string   `json:"title"`
	Notes   []string `json:"notes"`
}

// All is the notes of every version, newest first.
var All = func() []Notes {
	var out []Notes
	if err := json.Unmarshal(changelogJSON, &out); err != nil {
		panic("changelog: changelog.json: " + err.Error())
	}
	return out
}()

// For returns the notes of version, a release candidate's being its
// release's (0.4.5-rc2 is 0.4.5).
func For(version string) (Notes, bool) {
	base, _, _ := strings.Cut(strings.TrimPrefix(version, "v"), "-")
	for _, r := range All {
		if r.Version == base {
			return r, true
		}
	}
	return Notes{}, false
}

var months = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

// ShortDate is the date as the site writes it, "13 Des 2026"; a date it
// cannot read comes back as it is.
func (n Notes) ShortDate() string {
	y, rest, ok1 := strings.Cut(n.Date, "-")
	m, d, ok2 := strings.Cut(rest, "-")
	if !ok1 || !ok2 || len(m) != 2 || m < "01" || m > "12" {
		return n.Date
	}
	return strings.TrimLeft(d, "0") + " " + months[(int(m[0]-'0')*10+int(m[1]-'0'))-1] + " " + y
}
