package appui

import "github.com/egoist/mygo/ui"

// One look for "nothing here" and one for "could not load" (audit F-08,
// F33, F34): emptyState is a list or page with nothing in it yet, its
// icon in a soft circle, a title, a line on what goes there and at most
// one action; errorState is a load that failed, in the danger colour,
// with Coba lagi. They never stand in for each other.

// emptyState draws the empty look; with action set, a primary button
// labelled actionLabel runs it.
func emptyState(c *ui.Context, icon, title, body string, actionLabel string, action func()) {
	t := c.Theme()
	ui.Column(c.Key("empty-"+title)).FillWidth().MinWidth(0).Padding(28, 12).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(44, 44).Radius(22).Center().Background(accentSoft(t)).Shrink(0).Children(func() {
			ui.Icon(c, spaceIcon(icon)).Size(20, 20).TextColor(t.Accent)
		})
		ui.Text(c, title).FontSize(15).FontWeight(600).TextAlign(ui.Center).MaxWidth(420)
		if body != "" {
			ui.Text(c, body).FontSize(13).LineHeight(1.5).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(420)
		}
		if action != nil && actionLabel != "" {
			ui.Box(c).Height(4)
			if primarySpaceButton(c.Key("empty-action"), actionLabel, "plus").Clicked() {
				action()
			}
		}
	})
}

// errorState draws a failed load: what could not be shown, why, and Coba
// lagi when retry is set; busy disables it while the retry runs.
func errorState(c *ui.Context, title, detail string, busy bool, retry func()) {
	t := c.Theme()
	ui.Column(c.Key("error-"+title)).FillWidth().MinWidth(0).Padding(28, 12).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(44, 44).Radius(22).Center().Background(spaceMix(t.Danger, t.Surface, .85)).Shrink(0).Children(func() {
			ui.Icon(c, spaceIcon("alert")).Size(20, 20).TextColor(t.Danger)
		})
		ui.Text(c, title).FontSize(15).FontWeight(600).TextAlign(ui.Center).MaxWidth(420)
		if detail != "" {
			ui.Text(c, detail).FontSize(13).LineHeight(1.5).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(420).Selectable()
		}
		if retry != nil {
			ui.Box(c).Height(4)
			if spaceButton(c.Key("error-retry"), "Coba lagi", "refresh", false).Border(1, t.Border).Disabled(busy).Clicked() {
				retry()
			}
		}
	})
}

// fieldError is a field's own error, under it: the danger colour and an
// alert icon, so it reads without colour too (audit F23, F24, F-07).
func fieldError(c *ui.Context, msg string) {
	if msg == "" {
		return
	}
	t := c.Theme()
	ui.Row(c.Key("field-error-"+msg)).FillWidth().MinWidth(0).Gap(6).AlignItems(ui.Start).Padding(4, 0, 0, 0).Label(msg).Children(func() {
		ui.Icon(c, spaceIcon("alert")).Size(14, 14).TextColor(t.Danger).Shrink(0).Margin(1, 0, 0, 0)
		ui.Text(c, msg).FontSize(12).LineHeight(1.4).TextColor(t.Danger).Grow(1).MinWidth(0)
	})
}
