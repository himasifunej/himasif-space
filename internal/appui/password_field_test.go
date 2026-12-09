package appui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
)

// passwordField names a password field of a screen and focuses its input
// by clicking it, away from the eye button at its end.
type passwordField struct {
	label string
	focus func(h *harness)
}

// below focuses the input under the field label shown by label.
func below(label string) passwordField {
	return passwordField{label, func(h *harness) {
		h.t.Helper()
		r, ok := h.tt.Find(label)
		if !ok {
			h.t.Fatalf("no field %q in %q", label, h.tt.Texts())
		}
		h.tt.Advance(300 * time.Millisecond)
		h.tt.ClickAt(r.X+24, r.Y+r.H+24)
		h.tt.Frame()
		if active, _ := h.tt.TextInputActive(); !active {
			h.t.Fatalf("clicking under %q focuses no input", label)
		}
	}}
}

// copied is what Copy takes from the field after Select All: nothing
// while the field masks its text, as a password field never copies.
func (h *harness) copied(f passwordField) string {
	h.t.Helper()
	h.tt.SetClipboard("")
	f.focus(h)
	h.tt.Command("selectAll")
	h.tt.Command("copy")
	return h.tt.Clipboard()
}

// toggleWithKeyboard reaches the eye button of the field with Tab from its
// input and presses it with key.
func (h *harness) toggleWithKeyboard(f passwordField, key ui.Key, wantLabel string) {
	h.t.Helper()
	f.focus(h)
	h.tt.Key(0, ui.KeyTab)
	h.tt.Frame()
	if !h.tt.Focused(wantLabel) {
		h.t.Fatalf("Tab from %q does not reach the %q button", f.label, wantLabel)
	}
	h.tt.Key(0, key)
	h.tt.Frame()
}

// checkPasswordToggle types secret in the password field, shows it with
// Space on the eye button and hides it again with Enter: the field masks
// its text exactly while the button offers to show it.
func checkPasswordToggle(t *testing.T, h *harness, f passwordField, secret string) {
	t.Helper()
	f.focus(h)
	h.tt.Type(secret)
	h.tt.Frame()
	if got := h.copied(f); got != "" {
		t.Fatalf("%q is not masked: copy gave %q", f.label, got)
	}
	h.toggleWithKeyboard(f, ui.KeySpace, showPasswordLabel)
	if got := h.copied(f); got != secret {
		t.Fatalf("%q shown gives %q, want %q", f.label, got, secret)
	}
	h.toggleWithKeyboard(f, ui.KeyEnter, hidePasswordLabel)
	if got := h.copied(f); got != "" {
		t.Fatalf("%q hidden again still copies %q", f.label, got)
	}
}

func TestPasswordToggleLogin(t *testing.T) {
	h := newHarness(t, newFake(api.AccountPerson), "")
	h.app.Start()
	h.settle()
	h.want(showPasswordLabel)
	checkPasswordToggle(t, h, below("Kata sandi"), "rahasia")
	// The eye button never submits the form, by mouse or keyboard.
	h.click(showPasswordLabel)
	h.tt.Frame()
	h.want(hidePasswordLabel)
	if !h.app.passwordShown("password") || h.app.busy || len(h.api.logins) != 0 {
		t.Fatalf("eye button: shown %v, busy %v, logins %d", h.app.passwordShown("password"), h.app.busy, len(h.api.logins))
	}
	h.click("Email")
	h.tt.Type("ani@himasif.id")
	h.tt.Frame()
	captureNativeUI(t, h, "password-login-shown")
	h.click(hidePasswordLabel)
	h.tt.Frame()
	captureNativeUI(t, h, "password-login")
	// A password shown at the login is masked again in the session.
	h.click(showPasswordLabel)
	h.click("Masuk")
	h.settle()
	if h.app.screen != screenShell || len(h.api.logins) != 1 {
		t.Fatalf("login with the shown password: screen %d, logins %d", h.app.screen, len(h.api.logins))
	}
	if h.app.passwordShown("password") {
		t.Fatal("the shown password survives the login")
	}
}

func TestPasswordToggleInvitation(t *testing.T) {
	h, _ := accountHarness(t, api.AccountPerson, false)
	if err := h.app.HandleAccountLink("#/undangan?token=invite&verification=proof"); err != nil {
		t.Fatal(err)
	}
	h.app.inspectInvitation()
	h.settle()
	for _, label := range []string{"Kata sandi akun baru", "Ulangi kata sandi akun baru"} {
		checkPasswordToggle(t, h, below(label), "kata-sandi-baru")
	}
	if h.app.account.password != "kata-sandi-baru" || h.app.account.confirm != "kata-sandi-baru" {
		t.Fatalf("typed passwords %q, %q", h.app.account.password, h.app.account.confirm)
	}
}

func TestPasswordToggleReset(t *testing.T) {
	h, _ := accountHarness(t, api.AccountPerson, false)
	if err := h.app.HandleAccountLink("#/pemulihan?token=recovery"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	// "Kata sandi baru" is also the page's heading: its field is reached
	// back from the second one, its eye button between them.
	confirm := below("Ulangi kata sandi baru")
	first := passwordField{"Kata sandi baru", func(h *harness) {
		confirm.focus(h)
		h.tt.Key(ui.Shift, ui.KeyTab)
		h.tt.Key(ui.Shift, ui.KeyTab)
		h.tt.Frame()
	}}
	checkPasswordToggle(t, h, first, "kata-sandi-baru")
	checkPasswordToggle(t, h, confirm, "kata-sandi-baru")
	if h.app.account.password != "kata-sandi-baru" || h.app.account.confirm != "kata-sandi-baru" {
		t.Fatalf("typed passwords %q, %q", h.app.account.password, h.app.account.confirm)
	}
	// Leaving the flow masks the fields again.
	h.click(showPasswordLabel)
	h.tt.Frame()
	h.click("Kembali")
	h.tt.Frame()
	if len(h.app.shownPasswords) != 0 {
		t.Fatalf("leaving the reset flow keeps %v shown", h.app.shownPasswords)
	}
}

func TestPasswordToggleChangePassword(t *testing.T) {
	h, f := accountHarness(t, api.AccountPerson, true)
	h.openSettings("Akun")
	h.click("Ubah…")
	h.tt.Frame()
	labels := []string{"Kata sandi saat ini", "Kata sandi pengganti", "Ulangi kata sandi pengganti"}
	for _, label := range labels {
		checkPasswordToggle(t, h, below(label), "sandi-"+label)
	}
	if len(f.changes) != 0 {
		t.Fatalf("toggling submitted %d changes", len(f.changes))
	}
	h.click(showPasswordLabel)
	h.tt.Frame()
	captureNativeUI(t, h, "password-change")
}
