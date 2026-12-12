package appui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// clockStep is how far the arrows, and Up and Down in the field, move a
// clock: five minutes, landing on a multiple of five (#122).
const clockStep = 5

// formatClockTyping writes a clock as it is typed in 24-hour HH.MM: the
// dot comes by itself after the hours ("1020" → "10.20"), a colon typed by
// habit becomes the dot, a first digit that cannot begin an hour gets its
// zero ("9" → "09", "930" → "09.30"), and the rest is dropped. What is not
// yet a clock stays as typed, for the field to say so.
func formatClockTyping(s string) string {
	s = strings.ReplaceAll(s, ":", ".")
	var hours, minutes strings.Builder
	dotted := false
	for _, r := range s {
		switch {
		case r == '.' && !dotted:
			dotted = true
		case r >= '0' && r <= '9':
			if dotted {
				minutes.WriteRune(r)
			} else {
				hours.WriteRune(r)
			}
		}
	}
	h, m := hours.String(), minutes.String()
	if !dotted {
		d := h
		if len(d) > 0 && (d[0] > '2' || len(d) > 1 && d[0] == '2' && d[1] > '3') {
			d = "0" + d
		}
		if len(d) > 4 {
			d = d[:4]
		}
		if len(d) <= 2 {
			return d
		}
		return d[:2] + "." + d[2:]
	}
	if len(h) > 2 {
		h = h[len(h)-2:]
	}
	if len(m) > 2 {
		m = m[:2]
	}
	if len(h) == 1 && len(m) == 2 {
		h = "0" + h
	}
	if h == "" && m == "" {
		return ""
	}
	return h + "." + m
}

// stepClock moves a clock by clockStep minutes in dir (+1 or -1), to the
// next multiple of five and round midnight; an empty or unreadable clock
// starts at 09.00.
func stepClock(value string, dir int) string {
	h, m, ok := timeutil.ParseClock(value)
	if !ok {
		return timeutil.ClockText(9, 0)
	}
	total := h*60 + m
	if dir > 0 {
		total = (total/clockStep + 1) * clockStep
	} else {
		total = ((total+clockStep-1)/clockStep - 1) * clockStep
	}
	total = (total%(24*60) + 24*60) % (24 * 60)
	return timeutil.ClockText(total/60, total%60)
}

// clockControl is the one control for a time of day (#122): a field typed
// as 10.20, written as HH.MM while typed, with arrows and Up and Down for
// five minutes. Where the platform has its own time picker (the web, by
// PickTime) a button opens it beside the field, and on a phone the field
// is that picker: the iOS wheel or Android's clock. No grid of hours, no
// slider.
func (a *App) clockControl(c *ui.Context, key, label string, value *string) {
	t := c.Theme()
	ui.Column(c.Key(key + "-clock")).FillWidth().MinWidth(0).Gap(4).Children(func() {
		if a.PickTime != nil && isMobile(c) {
			text := *value
			if text == "" {
				text = "Pilih jam"
			}
			b := ui.ButtonBase(c.Key("native")).Label(label+": "+text).FillWidth().Row().Gap(10).AlignItems(ui.Center).MinHeight(48).Padding(0, 12).Radius(9).Background(t.Background).Border(1, t.Border)
			if b.Hovered() {
				b.BorderColor(t.Accent)
			}
			b.FocusRing(b.FocusVisible()).Children(func() {
				ui.Icon(c, spaceIcon("clock")).Size(18, 18).TextColor(t.TextMuted)
				ui.Text(c, text).FontSize(18).FontFeatures("tnum").Grow(1).MinWidth(0)
				ui.Text(c, "Ubah").FontSize(12).TextColor(t.TextMuted)
			})
			if b.Clicked() {
				a.pickTime(value)
			}
			return
		}
		ui.Row(c).FillWidth().MinWidth(0).Height(44).Padding(0, 4, 0, 10).Gap(4).Radius(9).Background(t.Background).Border(1, t.Border).AlignItems(ui.Center).Children(func() {
			if a.PickTime == nil {
				// Where there is a picker its button carries the clock.
				ui.Icon(c, spaceIcon("clock")).Size(16, 16).TextColor(t.TextMuted).Shrink(0)
			}
			in := ui.TextInput(c.Key("typed"), value).Label(label).Placeholder("JJ.MM").Grow(1).MinWidth(0).Background(ui.RGBA(0, 0, 0, 0)).BorderWidth(0)
			in.OnTextKey(func(k ui.TextKey) bool {
				dir := map[ui.Key]int{ui.KeyUp: 1, ui.KeyDown: -1}[k.Key]
				if dir == 0 || k.Mods != 0 {
					return false
				}
				k.SetText(stepClock(k.Text(), dir))
				return true
			})
			if in.Changed() {
				if f := formatClockTyping(*value); f != *value {
					*value = f
				}
			}
			if a.PickTime != nil && spaceIconButton(c, "Pilih "+strings.ToLower(label)+" dari daftar", "clock").Size(32, 32).Clicked() {
				a.pickTime(value)
			}
			for _, dir := range []int{-1, 1} {
				name, icon, tip := "Mundurkan "+strings.ToLower(label)+" 5 menit", "down", "−5 menit"
				if dir > 0 {
					name, icon, tip = "Majukan "+strings.ToLower(label)+" 5 menit", "up", "+5 menit"
				}
				if spaceIconButton(c, name, icon).Tooltip(tip).Size(32, 32).Clicked() {
					*value = stepClock(*value, dir)
				}
			}
		})
		if _, _, ok := timeutil.ParseClock(*value); *value != "" && !ok {
			ui.Text(c, "Tulis jam 24 jam, misalnya 07.30 atau 16.00.").FontSize(11).TextColor(t.Danger)
		}
	})
}

// pickTime opens the platform's own time picker on value, which takes the
// time chosen as HH.MM; one closed without a choice changes nothing.
func (a *App) pickTime(value *string) {
	current := ""
	if h, m, ok := timeutil.ParseClock(*value); ok {
		current = fmt.Sprintf("%02d:%02d", h, m)
	}
	a.PickTime(current, func(clock string) {
		a.update(func() {
			if h, m, ok := timeutil.ParseClock(clock); ok {
				*value = timeutil.ClockText(h, m)
			}
		})
	})
}
