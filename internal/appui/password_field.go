package appui

import "github.com/egoist/mygo/ui"

// Labels of the eye button in every password field.
const (
	showPasswordLabel = "Tampilkan kata sandi"
	hidePasswordLabel = "Sembunyikan kata sandi"
)

// passwordShown reports whether the password field key shows its text.
func (a *App) passwordShown(key string) bool { return a.shownPasswords[key] }

// togglePassword shows or hides the text of the password field key.
func (a *App) togglePassword(key string) {
	if a.shownPasswords == nil {
		a.shownPasswords = map[string]bool{}
	}
	a.shownPasswords[key] = !a.shownPasswords[key]
}

// hidePasswords masks every password field again, as when a session starts
// or ends: a password shown once is never shown to the next person.
func (a *App) hidePasswords() { clear(a.shownPasswords) }

// passwordInput is a password text input with an eye button at its end,
// inside the field's border, which shows or hides the text. The button is
// an ordinary button after the input in the tab order: Space or Enter on
// it toggles, and it never submits the form the input belongs to. It
// returns the input, for Submitted.
func (a *App) passwordInput(c *ui.Context, key string, value *string, disabled bool) ui.Element {
	return a.passwordField(c, key, value, disabled, false)
}

// passwordField is passwordInput; tall is the front door's, 44 high in
// its well.
func (a *App) passwordField(c *ui.Context, key string, value *string, disabled, tall bool) ui.Element {
	t := c.Theme()
	shown := a.passwordShown(key)
	var input ui.Element
	box := ui.Row(c.Key(key+"-password")).FillWidth().AlignItems(ui.Center).PaddingEnd(3).Radius(t.Radius).Background(t.Surface).Border(1, t.Border)
	if tall {
		box.MinHeight(44).Radius(10).Background(doorInputBg(t)).PaddingEnd(4)
	}
	box.Children(func() {
		// The text stops before the button: a long password scrolls
		// within the input rather than under the eye.
		input = ui.TextInputBase(c.Key(key), value).Grow(1).MinWidth(0).Padding(t.Space(1.5), t.Space(2.5)).Disabled(disabled)
		if !shown {
			input.Password()
		}
		label, icon := showPasswordLabel, "eye"
		if shown {
			label, icon = hidePasswordLabel, "eye-off"
		}
		b := ui.ButtonBase(c.Key(key+"-eye")).Label(label).Tooltip(label).Size(30, 28).Shrink(0).Center().Radius(6).TextColor(t.TextMuted).Transition(motionState)
		if tall {
			b.Size(36, 36).Radius(8)
			touchTarget(c, b)
		}
		switch {
		case b.Pressed():
			b.Background(t.SurfacePressed).TextColor(t.Text)
		case b.Hovered():
			b.Background(t.SurfaceHover).TextColor(t.Text)
		}
		b.FocusRing(b.FocusVisible())
		b.Children(func() { ui.Icon(c, spaceIcon(icon)).Size(18, 18) })
		if b.Clicked() {
			a.togglePassword(key)
		}
	})
	// The field's border, as TextInput draws its own.
	switch {
	case input.Focused():
		box.Border(1, t.Accent)
	case box.Hovered():
		box.Border(1, t.Border.Mix(t.Text, 0.25))
	}
	return input
}
