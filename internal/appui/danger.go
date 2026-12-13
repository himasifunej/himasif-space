package appui

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// Dangerous actions (canvas 53ef1346e34e, design 9 "Urungkan + dialog
// untuk yang permanen"): a delete that can be taken back happens at once
// in view, with "… dihapus · Urungkan" for undoWindow, and reaches the
// server only when that time is over; a permanent action asks once in
// confirmDialogView, whose red dangerButton is the only red button.

// undoWindow is how long a delete can be taken back.
const undoWindow = 8 * time.Second

// Toast kinds: the look tells a success from a failure (audit F-06).
// Every toast is the one look drawn by App.toasts, at the bottom (audit
// F37), and a result shows for toastTime (audit F-07).
const (
	toastSuccess = "success"
	toastError   = "error"
	toastInfo    = "info"
	toastUndo    = "undo"
)

// toast shows a success on the next frame; with undo, an Urungkan button
// that runs it.
func (a *App) toast(title string, undo func()) { a.toastOf(toastSuccess, title, undo) }

// toastError shows a failure on the next frame: an alert, in the danger
// colour, never a check.
func (a *App) toastError(title string) { a.toastOf(toastError, title, nil) }

// toastTime is how long the result of an action shows.
const toastTime = 5 * time.Second

// toastInfoText shows a note that is neither a success nor a failure, an
// info icon, never a check (audit F36: guidance with a success tick).
func (a *App) toastInfoText(title string) { a.toastOf(toastInfo, title, nil) }

func (a *App) toastOf(kind, title string, undo func()) {
	tt := ui.Toast{Title: title, Type: kind, Timeout: toastTime}
	if undo != nil {
		tt.Action, tt.OnAction = "Urungkan", undo
	}
	a.chrome.toastQueue = append(a.chrome.toastQueue, tt)
}

// pendingDelete is a delete shown done and not yet sent.
type pendingDelete struct {
	// commit sends the delete; it runs off the UI thread.
	commit func(context.Context) error
	// restore puts the thing back in view (Urungkan, or a failed commit).
	restore func()
	// done runs on the UI thread after the server deleted it.
	done func()
	// what names it in a failure: "Lampiran", "Reminder".
	what string
}

// undoState holds the deletes waiting out undoWindow, by key.
type undoState struct {
	pending map[string]*pendingDelete
	// commits counts the deletes sent, for tests.
	commits int
}

// deleteWithUndo hides something at once (the caller already did) and
// shows "title · Urungkan". Urungkan restores it and nothing reaches the
// server; when the toast closes otherwise (its time is over or it is
// closed) the delete is sent, once. A second delete of the same key while
// one waits is ignored.
func (a *App) deleteWithUndo(key, title, detail string, d pendingDelete) {
	if a.undo.pending == nil {
		a.undo.pending = map[string]*pendingDelete{}
	}
	if _, ok := a.undo.pending[key]; ok {
		return
	}
	a.undo.pending[key] = &d
	a.chrome.toastQueue = append(a.chrome.toastQueue, ui.Toast{
		ID: "undo:" + key, Title: title, Description: detail, Type: toastUndo, Timeout: undoWindow,
		Action: "Urungkan", OnAction: func() { a.undoDelete(key) },
		OnClose: func() { a.commitDelete(key) },
	})
}

// deletePending reports whether the delete of key waits for its time.
func (a *App) deletePending(key string) bool {
	_, ok := a.undo.pending[key]
	return ok
}

func (a *App) undoDelete(key string) {
	d, ok := a.undo.pending[key]
	if !ok {
		return
	}
	delete(a.undo.pending, key)
	if d.restore != nil {
		d.restore()
	}
}

// commitDelete sends the delete of key, unless it was undone or sent.
func (a *App) commitDelete(key string) {
	d, ok := a.undo.pending[key]
	if !ok {
		return
	}
	delete(a.undo.pending, key)
	a.undo.commits++
	gen := a.gen
	a.async(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err := d.commit(ctx)
		cancel()
		return func() {
			if gen != a.gen {
				return
			}
			if err != nil {
				if d.restore != nil {
					d.restore()
				}
				a.toastError(d.what + " belum dihapus: " + a.failed(err))
				return
			}
			if d.done != nil {
				d.done()
			}
		}
	})
}

// FlushPendingDeletes sends every delete still waiting, as the window
// closes or the session ends: what was shown deleted is deleted. On the
// desktop it waits for them, up to a few seconds; in the browser it only
// starts them (the page cannot wait on the network from here).
func (a *App) FlushPendingDeletes() {
	if len(a.undo.pending) == 0 {
		return
	}
	commits := a.takePendingDeletes()
	var wg sync.WaitGroup
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	for _, commit := range commits {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = commit(ctx)
		}()
	}
	if runtime.GOOS == "js" {
		go func() { wg.Wait(); cancel() }()
		return
	}
	wg.Wait()
	cancel()
}

// takePendingDeletes empties the waiting deletes and returns their
// commits, for a caller that sends them itself (logout).
func (a *App) takePendingDeletes() []func(context.Context) error {
	out := make([]func(context.Context) error, 0, len(a.undo.pending))
	for key, d := range a.undo.pending {
		out = append(out, d.commit)
		delete(a.undo.pending, key)
		a.undo.commits++
	}
	return out
}

// dangerButton is the one red button: the action of a ConfirmDialog. Its
// text is the theme's background on the danger colour, readable on both
// themes (8.3:1 dark, 5.7:1 light; audit C-03, A-04), and so is its focus
// ring.
func dangerButton(c *ui.Context, label, icon string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("danger-"+label)).Label(label).Row().AlignItems(ui.Center).Justify(ui.Center).Gap(8).MinHeight(36).Padding(0, 14).Radius(8).Background(t.Danger).TextColor(t.Background).Border(1, t.Danger).Shrink(0).Transition(motionState)
	touchTarget(c, b)
	if b.Hovered() || b.Pressed() {
		b.Background(spaceMix(t.Danger, t.Text, .85))
	}
	// Its ring is the danger colour, not the accent: the keyboard lands
	// on the one action that cannot be undone (MyGo's FocusRingColor).
	b.FocusRingColor(ui.RGBA(t.Danger.R, t.Danger.G, t.Danger.B, .7)).FocusRing(b.FocusVisible()).Children(func() {
		if icon != "" {
			ui.Icon(c, spaceIcon(icon)).Size(16, 16).Shrink(0)
		}
		ui.Text(c, label).FontSize(13).FontWeight(600).MaxLines(1)
	})
	return b
}

// dangerDisabled dims a dangerButton that cannot run yet.
func dangerDisabled(c *ui.Context, b ui.Element, disabled bool) ui.Element {
	if disabled {
		t := c.Theme()
		b.Disabled(true).Background(spaceMix(t.Danger, t.Surface, .45)).BorderColor(spaceMix(t.Danger, t.Surface, .45))
	}
	return b
}

// trashIconButton deletes; × stays "close" (audit C-04).
func trashIconButton(c *ui.Context, label string) ui.Element {
	return spaceIconButton(c, label, "trash")
}

// confirmDialog is a permanent action's one question.
type confirmDialog struct {
	key   string
	title string
	// body says what happens, in one or two sentences.
	body string
	// action is the danger button's verb: "Tutup periode", "Hapus catatan".
	action, icon string
	// confirmText, when set, has to be typed into typed before the action
	// runs (Tutup periode: the period's label).
	confirmText string
	typed       *string
	busy        bool
	// extra draws more under the body (what blocks it, a list).
	extra func()
	// blocked keeps the action from running, with extra saying why.
	blocked bool
	// cancel names the way back when "Batal" would read as the action
	// ("Lanjut mengisi" next to "Buang perubahan").
	cancel string
	// safe makes the action the accent's primary button, not the red
	// one: a confirmation that is not a loss (Tetapkan kadiv, Kirim ping
	// ulang) asks in the same dialog without looking dangerous.
	safe bool
}

// confirmDialogView draws d while *open and reports whether its action
// button was pressed this frame; Batal and Escape close it and do nothing.
// It is the one ConfirmDialog (audit F-02, F-04, F50): "Batal" at the
// left, the verb and its object at the right, never "Ya, …" or
// "Konfirmasi …".
func confirmDialogView(c *ui.Context, open *bool, d confirmDialog) bool {
	t := c.Theme()
	confirmed := false
	ui.DialogBase(c.Key("confirm-"+d.key), open, func(backdrop, panel ui.Element) {
		dialogMotion(backdrop, panel)
		backdrop.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(min(float32(460), mustWidth(c)-32)).Padding(22).Gap(14).Radius(14).Background(t.Surface).Border(1, t.Border).Label(d.title).Children(func() {
			ui.Text(c, d.title).FontSize(17).Bold()
			if d.body != "" {
				ui.Text(c, d.body).FontSize(13).LineHeight(1.5).TextColor(t.TextMuted)
			}
			if d.extra != nil {
				d.extra()
			}
			ready := !d.busy && !d.blocked
			if d.confirmText != "" && d.typed != nil {
				ui.Row(c.Key("confirm-ask")).Gap(4).Wrap().Children(func() {
					ui.Text(c, "Ketik").FontSize(13)
					ui.Text(c, d.confirmText).FontSize(13).Bold()
					ui.Text(c, "untuk melanjutkan").FontSize(13)
				})
				ui.TextInput(c.Key("confirm-typed"), d.typed).Label("Ketik " + d.confirmText + " untuk melanjutkan").Placeholder(d.confirmText).FillWidth().Disabled(d.busy)
				ready = ready && strings.TrimSpace(*d.typed) == d.confirmText
			}
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).AlignItems(ui.Center).Children(func() {
				cancel := d.cancel
				if cancel == "" {
					cancel = "Batal"
				}
				if spaceButton(c.Key("confirm-cancel"), cancel, "", false).Border(1, t.Border).Disabled(d.busy).Clicked() {
					*open = false
				}
				label := d.action
				if d.busy {
					label += "…"
				}
				var b ui.Element
				if d.safe {
					b = primarySpaceButton(c.Key("confirm-action"), d.action, d.icon).Disabled(!ready)
				} else {
					b = dangerDisabled(c, dangerButton(c, d.action, d.icon), !ready)
				}
				if label != d.action {
					b.Tooltip(label)
				}
				if b.Clicked() && ready {
					confirmed = true
				}
			})
		})
	})
	return confirmed
}
