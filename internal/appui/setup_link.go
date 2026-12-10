package appui

import (
	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/id"
)

// Tautkan WhatsApp-mu, straight from Siapkan divisi (demo 1.0.5, finding
// 11): the banner's and the checklist's Tautkan open the member's own link
// over the page, with the code already made, instead of Bot WhatsApp where
// the button sat under step 4. It is the same panel as Bot WhatsApp's
// (waOwnLink), so linking works and fails the same way everywhere.

// openSetupLink opens the kadiv's own link over the page.
func (a *App) openSetupLink() {
	sp := a.setupSpace()
	if sp == nil {
		return
	}
	a.selectSpace(sp.ID)
	a.setup.linkOpen, a.setup.linkAsked = true, false
	// Ask for the link status afresh: one read before the bot connected
	// says the bot is not ready, and no code would be made.
	if ws := &a.whatsapp; ws.space == sp.ID && (ws.linkStatus == nil || !ws.linkStatus.Linked) {
		ws.linkStatus, ws.linkStatusFor, ws.linkErr = nil, id.Nil, ""
	}
}

// setupLinkDialog is the open link: it makes the one-time code as soon as
// the status says there is none, then waits for WhatsApp; once linked it
// says so with Ace's cheer.
func (a *App) setupLinkDialog(c *ui.Context) {
	st := &a.setup
	if !st.linkOpen {
		return
	}
	sp := a.setupSpace()
	if sp == nil {
		st.linkOpen = false
		return
	}
	if a.selectedSpaceID() != sp.ID {
		a.selectSpace(sp.ID)
	}
	a.ensureWhatsApp()
	ws := &a.whatsapp
	ls := ws.linkStatus
	linked := ls != nil && ls.Linked && ws.linkStatusFor == ws.division
	if !st.linkAsked && ls != nil && ws.linkStatusFor == ws.division && !ws.linkStatusLoading && !ls.Linked && ls.BotReady && ls.Pending == nil && ws.link == nil && ws.linkErr == "" {
		if cl, ok := a.waClient(); ok {
			st.linkAsked = true
			a.createOwnWALink(cl)
		}
	}
	t := c.Theme()
	w, h := c.Size()
	phone := w < mobileMaxWidth
	now := c.Now()
	open := true
	ui.DialogBase(c.Key("setup-link"), &open, func(backdrop, panel ui.Element) {
		dialogMotion(backdrop, panel)
		backdrop.Background(ui.RGBA(0, 0, 0, .45))
		if phone {
			backdrop.Justify(ui.End)
			panel.Width(w).MaxHeight(h-40).Radius(18, 18, 0, 0)
		} else {
			panel.Width(min(float32(480), w-48)).MaxHeight(h - 120).Radius(16)
		}
		panel.Column().Background(t.Surface).Border(1, t.Border).Label("Tautkan WhatsApp-mu").Children(func() {
			ui.Scroll(c.Key("setup-link-scroll")).Grow(1).MinHeight(0).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(20, 20, 12, 20).Gap(10).Children(func() {
					ui.Text(c, "Tautkan WhatsApp-mu").FontSize(18).Bold()
					muted(c, "Pengingat pribadi dan ping sampai ke WhatsApp-mu lewat bot "+sp.Name+". Ketuk Buka WhatsApp dan kirim kodenya ke chat pribadi bot; status di sini berubah sendiri.").FontSize(13)
					if linked && st.cheer && now.Sub(st.lineAt) < setupCelebrateFor {
						a.aceSaysInCard(c, st.line)
					}
					a.waOwnLink(c)
					privacyNotice(c, "whatsapp", privacyWhatsAppText)
				})
			})
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(12, 20, 16, 20).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
				ui.Box(c).Grow(1)
				if linked {
					if onbPrimary(c, "Selesai", "Selesai", false).Clicked() {
						open = false
					}
				} else if onbSecondary(c, "Tutup tautkan WhatsApp", "Tutup", false).Clicked() {
					open = false
				}
			})
		})
	})
	if !open {
		st.linkOpen, st.linkAsked = false, false
	}
}
