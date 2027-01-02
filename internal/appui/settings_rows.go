package appui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// Canvas A of the device page (Pengaturan › Perangkat ini): the sections
// stacked under the title (a long page starts with a row of them that
// scrolls to one), each a box of rows: a label and its description at the left, a switch
// or a small control at the right, saved as it changes. Narrow, wide
// controls go under their label. The search over every settings page is
// at the top of the settings tabs (settingsFinder), not on this page. The
// desktop's device settings (package main) and the web app's draw with
// these.

// settingsPage is the state of the device page now drawn. Only the UI
// thread touches it.
var settingsPage struct {
	query   string
	narrow  bool
	section string // the section being drawn
	matched bool   // the section's own title matches the query
	first   bool   // the next row is the first of its box
	shown   int    // sections drawn this frame
	// recording is on while a page draws its sections; drawn are their
	// titles, and outline each page's, by its title, as last drawn: the
	// jump row of a long page.
	recording bool
	drawn     []string
	outline   map[string][]string
	// words are the texts of each section's rows, as drawn without a
	// query: a search shows a section when one of them matches.
	words map[string][]string
}

// SettingsNavItem is a section of a device page, for the jump row at the
// top of a long page (settingsJumpRow); Status is no longer drawn.
type SettingsNavItem struct {
	Title, Icon, Status string
}

// settingsMatch reports whether text holds every word of the query.
func settingsMatch(text string) bool {
	q := strings.Fields(strings.ToLower(settingsPage.query))
	text = strings.ToLower(text)
	for _, w := range q {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

func settingsSearching() bool { return strings.TrimSpace(settingsPage.query) != "" }

// settingsJumpMin is how many sections make a settings page long enough
// for the jump row at its top.
const settingsJumpMin = 4

// SettingsLayout draws a device page titled title: one column of its
// sections under the title, as every settings page; the left navigation of
// Pengaturan picks the page, so the page has no column of sections of its
// own (owner, 1.0.1). A long page starts with a row of its sections that
// scrolls to one. nav names the sections for that row; status draws at the
// right of the title, as the saved state; body draws the sections.
func SettingsLayout(c *ui.Context, title, description string, nav []SettingsNavItem, status func(), body func()) {
	w, _ := viewSize(c)
	// A phone gets the 16 px gutters of the HP design; under 1100 px wide
	// controls go under their label, as on the other settings pages.
	settingsPage.narrow = w < 1100
	phone := w < 600
	settingsPage.shown = 0
	if settingsPage.words == nil {
		settingsPage.words = map[string][]string{}
	}
	ui.Scroll(c.Key("settings-body")).Fill().Label("Isi pengaturan").Children(func() {
		page := ui.Column(c).FillWidth().MinWidth(0).MaxWidth(820).Padding(28, 40, 64, 40).Gap(28)
		if phone {
			page.Padding(20, 16, 48, 16).Gap(24)
		}
		page.Children(func() {
			var head ui.Element
			if phone {
				head = ui.Column(c.Key("head")).FillWidth().MinWidth(0).Gap(8)
			} else {
				head = ui.Row(c.Key("head")).FillWidth().MinWidth(0).Gap(12).AlignItems(ui.End)
			}
			head.Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, title).FontSize(22).Bold()
					muted(c, description).FontSize(13)
				})
				if status != nil {
					status()
				}
			})
			var jumps []SettingsNavItem
			if len(nav) > 0 {
				jumps = nav
			} else {
				for _, s := range settingsPage.outline[title] {
					jumps = append(jumps, SettingsNavItem{Title: s})
				}
			}
			settingsJumpRow(c, jumps)
			settingsOutlineBegin()
			body()
			settingsOutlineEnd(title)
			if settingsSearching() && settingsPage.shown == 0 {
				ui.Column(c.Key("settings-none")).FillWidth().Gap(8).Padding(32, 0).AlignItems(ui.Center).Children(func() {
					muted(c, "Tidak ada pengaturan yang cocok dengan \""+strings.TrimSpace(settingsPage.query)+"\".").FontSize(13)
					if outlineButton(c, "Hapus pencarian", "", false).Clicked() {
						settingsPage.query = ""
					}
				})
			}
		})
	})
}

// settingsOutlineBegin starts recording the sections a settings page draws;
// settingsOutlineEnd keeps them as the page's outline, for its jump row
// next frame.
func settingsOutlineBegin() {
	settingsPage.recording, settingsPage.drawn = true, settingsPage.drawn[:0]
}

func settingsOutlineEnd(page string) {
	settingsPage.recording = false
	if settingsSearching() {
		return // a search hides sections: keep the whole outline
	}
	if settingsPage.outline == nil {
		settingsPage.outline = map[string][]string{}
	}
	settingsPage.outline[page] = append(settingsPage.outline[page][:0], settingsPage.drawn...)
}

// settingsJumpRow is the row of a long page's sections at its top: a click
// scrolls to the section and outlines it, as a search result does. A short
// page, or a search, draws none.
func settingsJumpRow(c *ui.Context, items []SettingsNavItem) {
	if len(items) < settingsJumpMin || settingsSearching() {
		return
	}
	t := c.Theme()
	ui.Row(c.Key("settings-jump")).FillWidth().MinWidth(0).Gap(6).Wrap().AlignItems(ui.Center).Label("Langsung ke bagian").Children(func() {
		for _, it := range items {
			b := ui.ButtonBase(c.Key("jump-"+it.Title)).Label("Ke bagian "+it.Title).Row().Gap(6).Height(28).Padding(0, 10).Radius(14).Border(1, t.Border).AlignItems(ui.Center).TextColor(t.TextMuted)
			if b.Hovered() {
				b.Background(t.SurfaceHover).TextColor(t.Text)
			}
			b.FocusRing(b.FocusVisible()).Children(func() {
				if it.Icon != "" {
					ui.Icon(c, spaceIcon(it.Icon)).Size(14, 14).Shrink(0)
				}
				ui.Text(c, it.Title).FontSize(12).MaxLines(1)
			})
			if b.Clicked() {
				settingsPage.query = ""
				RevealSettingsSection(it.Title)
			}
		}
	})
}

// RevealSettingsSection scrolls the open page to the section titled title
// and outlines it for a moment.
func RevealSettingsSection(title string) {
	revealing.title, revealing.asked, revealing.until, revealing.scrolled = title, time.Now(), time.Time{}, false
}

// settingsSectionShown reports whether the section titled title shows with
// the query now typed.
func settingsSectionShown(title string) bool {
	if !settingsSearching() || settingsMatch(title) {
		return true
	}
	for _, w := range settingsPage.words[title] {
		if settingsMatch(w) {
			return true
		}
	}
	return false
}

// SettingSection draws a section titled title: its heading and description
// above a box of the rows fn draws. A search hides it when neither its
// title nor any of its rows matches.
func SettingSection(c *ui.Context, title, description string, fn func()) {
	if !settingsSectionShown(title) {
		return
	}
	t := c.Theme()
	settingsPage.shown++
	if settingsPage.recording {
		settingsPage.drawn = append(settingsPage.drawn, title)
	}
	prev, prevMatched := settingsPage.section, settingsPage.matched
	settingsPage.section, settingsPage.matched, settingsPage.first = title, settingsSearching() && settingsMatch(title), true
	if !settingsSearching() {
		settingsPage.words[title] = settingsPage.words[title][:0]
	}
	ui.Column(c.Key("section-" + title)).FillWidth().MinWidth(0).Gap(10).Children(func() {
		ui.Column(c).FillWidth().MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(15).Bold()
			if description != "" {
				muted(c, description).FontSize(13)
			}
		})
		box := ui.Column(c).FillWidth().MinWidth(0).Radius(12).Background(t.Surface).Border(1, t.Border)
		RevealSection(c, box, title)
		box.Children(fn)
	})
	settingsPage.section, settingsPage.matched = prev, prevMatched
}

// SettingPreview draws a picture at the top of a section's box, as the
// island's preview; a search hides it.
func SettingPreview(c *ui.Context, height float32, fn func()) {
	if settingsSearching() {
		return
	}
	t := c.Theme()
	settingsPage.first = false
	ui.Column(c.Key("preview")).FillWidth().Height(height).Radius(12, 12, 0, 0).Background(t.SurfaceHover).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(fn)
}

// settingsRowShown records the row's text for the search and reports
// whether it shows with the query now typed.
func settingsRowShown(title, description string) bool {
	text := title + " " + description
	if !settingsSearching() {
		settingsPage.words[settingsPage.section] = append(settingsPage.words[settingsPage.section], text)
		return true
	}
	return settingsPage.matched || settingsMatch(text)
}

// settingRow is a row of the box: the label and its description, then the
// control; stack puts the control under the label on a narrow page. It
// reports a click on the label, which a switch row takes as a toggle.
func settingRow(c *ui.Context, title, description string, stack bool, control func()) (labelClicked bool) {
	t := c.Theme()
	var row ui.Element
	stacked := stack && settingsPage.narrow
	if stacked {
		row = ui.Column(c.Key("row-"+title)).FillWidth().MinWidth(0).Padding(14, 16).Gap(10)
	} else if !stack {
		// Compact controls (switches) stay pinned to the right edge of the row
		// regardless of card width while keeping copy readable up to 600 px.
		row = ui.Row(c.Key("row-"+title)).FillWidth().MinWidth(0).Padding(14, 16).Gap(16).AlignItems(ui.Center).Justify(ui.SpaceBetween)
	} else {
		// The label starts from 180 px and takes what the control leaves;
		// a control too wide to sit beside that goes under the label
		// instead of squeezing it to a letter a line, and wraps when it
		// is wider than the row.
		row = ui.Row(c.Key("row-"+title)).FillWidth().MinWidth(0).Padding(14, 16).Gap(16).AlignItems(ui.Center).Justify(ui.SpaceBetween).Wrap()
	}
	if !settingsPage.first {
		row.BorderWidth(1, 0, 0, 0).BorderColor(t.Border)
	}
	settingsPage.first = false
	row.Children(func() {
		label := ui.Column(c.Key("label")).MinWidth(0).MaxWidth(600).Gap(2)
		if stacked {
			// In a column Basis is a height: 180 px of blank under the
			// label on a phone (1.0.1).
			label.FillWidth()
		} else if !stack {
			label.Grow(1).Basis(0)
		} else {
			label.Grow(1).Basis(180)
		}
		labelClicked = label.Clicked()
		label.Children(func() {
			ui.Text(c, title).FontSize(14).FontWeight(500)
			if description != "" {
				muted(c, description).FontSize(13)
			}
		})
		controls := ui.Row(c).Gap(10).AlignItems(ui.Center)
		if stacked {
			// Under the label the controls take the row's width: a
			// wrapping row sized to its content was as tall as with one
			// control a line, a blank under the label on a phone (1.0.1).
			controls.FillWidth().MinWidth(0).Wrap()
		} else if !stack {
			controls.Shrink(0)
		} else {
			controls.Wrap()
		}
		controls.Children(control)
	})
	return labelClicked
}

// SettingRow is a row with a control of its own: a choice, a slider,
// buttons. On a narrow page the control goes under the label.
func SettingRow(c *ui.Context, title, description string, control func()) {
	if !settingsRowShown(title, description) {
		return
	}
	settingRow(c, title, description, true, control)
}

// SettingSwitch is a row with a switch for *on; it reports whether the
// switch changed it this frame, for the caller to save and apply.
func SettingSwitch(c *ui.Context, title, description string, on *bool) bool {
	if !settingsRowShown(title, description) {
		return false
	}
	changed := false
	if settingRow(c, title, description, false, func() {
		changed = ui.Switch(c.Key("switch"), on).Label(title).Changed()
	}) && !changed {
		*on, changed = !*on, true
	}
	return changed
}

// SettingButton is a bordered button for a row's control.
func SettingButton(c *ui.Context, label, icon string) ui.Element {
	return outlineButton(c.Key("btn-"+label), label, icon, false)
}

// Segmented is the canvas' segmented control; it returns the option
// clicked this frame, or -1.
func Segmented(c *ui.Context, label string, options []string, selected int) int {
	return segmented(c, label, options, selected)
}

// SettingsSaved shows that the page saves as it changes: "Tersimpan
// otomatis" until a first change, then the time of the last.
func SettingsSaved(c *ui.Context, at time.Time) {
	t := c.Theme()
	text := "Tersimpan otomatis"
	if !at.IsZero() {
		text = "Tersimpan · " + showAt(at, homeLoc(), "15.04")
	}
	ui.Row(c.Key("saved")).Shrink(0).Gap(6).AlignItems(ui.Center).Label(text).Children(func() {
		ui.Column(c).Size(8, 8).Radius(4).Background(t.Success)
		ui.Text(c, text).FontSize(12).TextColor(t.TextMuted).MaxLines(1)
	})
}

// SettingsNote is a line under the sections; a search hides it.
func SettingsNote(c *ui.Context, text string) {
	if settingsSearching() {
		return
	}
	muted(c, text).FontSize(13)
}

// SettingsBlock draws sections of the device page's kind (SettingSection)
// outside it, as the app's updates in Status layanan: the page's search
// does not hide them.
func SettingsBlock(c *ui.Context, fn func()) {
	query, narrow := settingsPage.query, settingsPage.narrow
	settingsPage.query = ""
	w, _ := viewSize(c)
	settingsPage.narrow = w < 1100
	if settingsPage.words == nil {
		settingsPage.words = map[string][]string{}
	}
	fn()
	settingsPage.query, settingsPage.narrow = query, narrow
}

// settingsApart draws setting rows outside a settings page (the
// onboarding): no search hides them, and what they say is not kept for it.
func settingsApart(fn func()) {
	query, section := settingsPage.query, settingsPage.section
	settingsPage.query, settingsPage.section = "", "\x00apart"
	if settingsPage.words == nil {
		settingsPage.words = map[string][]string{}
	}
	fn()
	delete(settingsPage.words, "\x00apart")
	settingsPage.query, settingsPage.section = query, section
}
