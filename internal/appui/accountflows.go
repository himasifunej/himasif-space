package appui

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// AccountAPI is optional so a service without account-management endpoints can
// still run the shell. Account actions never report a save without its response.
type AccountAPI interface {
	InspectInvitation(context.Context, api.InvitationTokenRequest) (api.InvitationPreview, error)
	VerifyInvitationEmail(context.Context, api.InvitationTokenRequest) error
	AcceptInvitation(context.Context, api.InvitationAcceptRequest) (api.InvitationAcceptResponse, error)
	RequestRecovery(context.Context, api.RecoveryRequest) error
	ResetPassword(context.Context, api.RecoveryResetRequest) error
	ChangePassword(context.Context, api.PasswordChangeRequest) error
	RequestAdminEmail(context.Context, api.AdminEmailRequest) error
	AdminHandover(context.Context, api.AdminHandoverRequest) error
}

var _ AccountAPI = (*client.Client)(nil)

// Proofs and credentials live only here, never in preferences or token storage.
// seq changes whenever the flow is replaced; gen additionally binds requests to
// the current session. A late response cannot populate another account's form.
type accountFlowState struct {
	seq uint64
	// fieldErr are the new account form's errors by field ("name",
	// "password", "confirm"), each under its field (audit F23).
	fieldErr                    map[string]string
	mode                        string
	active, busy, awaitingLogin bool
	token, verification         string
	preview                     *api.InvitationPreview
	// gone: the server said the invitation link no longer works (revoked,
	// used, expired or replaced by a resend); checking again cannot help.
	gone                                          bool
	err, message                                  string
	link, email, name, password, confirm          string
	owner                                         id.ID
	currentPassword, newPassword, confirmPassword string
	adminEmail, custodian                         string
	handoverConfirm                               bool
	// passwordOpen, handoverOpen: the forms opened in their rows of Akun.
	passwordOpen, handoverOpen bool
}

type accountLink struct{ mode, token, verification string }

var errAccountLink = errors.New("Tautan akun tidak valid. Gunakan tautan undangan, pemulihan, atau serah terima dari email Space.")

// parseAccountLink accepts only recognized fragment routes and their exact
// parameters. It neither navigates to the supplied host nor includes raw input
// in errors, even for malformed or expired proof links.
func parseAccountLink(raw string) (accountLink, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 16384 {
		return accountLink{}, errAccountLink
	}
	fragment := ""
	if strings.HasPrefix(raw, "#") {
		fragment = strings.TrimPrefix(raw, "#")
	} else {
		u, err := url.Parse(raw)
		if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" {
			return accountLink{}, errAccountLink
		}
		fragment = u.Fragment
	}
	u, err := url.Parse(fragment)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Fragment != "" {
		return accountLink{}, errAccountLink
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return accountLink{}, errAccountLink
	}
	valid := func(key string, required bool) bool {
		vs := q[key]
		if len(vs) == 0 {
			return !required
		}
		if len(vs) != 1 || vs[0] == "" || len(vs[0]) > 4096 {
			return false
		}
		for _, r := range vs[0] {
			if unicode.IsSpace(r) || unicode.IsControl(r) {
				return false
			}
		}
		return true
	}
	switch u.Path {
	case "/undangan":
		if !valid("token", true) || !valid("verification", false) {
			return accountLink{}, errAccountLink
		}
		for k := range q {
			if k != "token" && k != "verification" {
				return accountLink{}, errAccountLink
			}
		}
		return accountLink{mode: "invite", token: q.Get("token"), verification: q.Get("verification")}, nil
	case "/pemulihan":
		if len(q) != 1 || !valid("token", true) {
			return accountLink{}, errAccountLink
		}
		return accountLink{mode: "reset", token: q.Get("token")}, nil
	case "/organisasi/serah-terima-admin":
		if len(q) != 1 || !valid("verification", true) {
			return accountLink{}, errAccountLink
		}
		return accountLink{mode: "admin", verification: q.Get("verification")}, nil
	}
	return accountLink{}, errAccountLink
}

// HandleAccountLink consumes a link into transient native state. Web callers
// remove the secret fragment from history before invoking this method.
func (a *App) HandleAccountLink(raw string) error {
	link, err := parseAccountLink(raw)
	if err != nil {
		a.openAccountLink()
		a.account.err = err.Error()
		return err
	}
	a.clearAccountFlow()
	a.account.mode, a.account.token, a.account.verification = link.mode, link.token, link.verification
	a.account.active = true
	return nil
}

// isAccountLinkPath tells the routes of the account links: an invitation,
// a recovery or the admin handover. The web keeps the route in the address
// after it consumes the link's secret, but the link only opens the account
// flow: it is never a page of the shell.
func isAccountLinkPath(p string) bool {
	switch p {
	case "/undangan", "/pemulihan", "/organisasi/serah-terima-admin":
		return true
	}
	return false
}

// leaveAccountLinkRoute moves a shell left on an account link's route to
// Untukku, so a member who just joined never lands on "Halaman tidak
// ditemukan". The account flow, if any, stays open above the page.
func (a *App) leaveAccountLinkRoute() {
	if isAccountLinkPath(a.router.Path()) {
		a.router.Replace(PathUntukku)
	}
}

func (a *App) clearAccountFlow() {
	seq := a.account.seq + 1
	a.account = accountFlowState{seq: seq}
	a.hidePasswords()
}

// accountSessionEnded forgets credentials immediately on expiration/switch,
// while preserving a deliberate link for the invitation/admin login step.
func (a *App) accountSessionEnded() {
	a.account.seq++
	a.account.busy = false
	a.account.owner = id.ID{}
	a.account.password, a.account.confirm = "", ""
	a.account.currentPassword, a.account.newPassword, a.account.confirmPassword = "", "", ""
	a.account.name, a.account.email, a.account.link = "", "", ""
	a.account.adminEmail, a.account.custodian = "", ""
	a.account.handoverConfirm = false
}

func (a *App) openRecovery() {
	a.clearAccountFlow()
	a.account.mode, a.account.active, a.account.email = "recovery", true, a.email
}

// openAccountLink is also available in the desktop login, without OS deep links.
func (a *App) openAccountLink() {
	a.clearAccountFlow()
	a.account.mode, a.account.active = "paste", true
}

func (a *App) runAccount(work func(context.Context, AccountAPI) func()) {
	if a.account.busy {
		return
	}
	service, ok := a.api.(AccountAPI)
	if !ok {
		a.account.err = "Layanan akun belum tersedia pada server ini."
		return
	}
	// Pin authentication before leaving the view thread, not when the queued
	// goroutine eventually runs after a logout/account switch.
	if live, ok := a.api.(*client.Client); ok {
		service = live.AccountSession()
	}
	a.account.busy, a.account.err, a.account.message = true, "", ""
	seq, gen := a.account.seq, a.gen
	a.async(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		apply := work(ctx, service)
		return func() {
			if a.account.seq != seq || a.gen != gen {
				return
			}
			a.account.busy = false
			if apply != nil {
				apply()
			}
		}
	})
}

func (a *App) inspectInvitation() {
	req := api.InvitationTokenRequest{Token: a.account.token}
	a.account.gone = false
	a.runAccount(func(ctx context.Context, service AccountAPI) func() {
		preview, err := service.InspectInvitation(ctx, req)
		return func() {
			var ce *client.Error
			if errors.As(err, &ce) && ce.Code == api.CodeInvalidToken {
				a.account.gone, a.account.err = true, ""
				return
			}
			if err != nil {
				a.account.err = errorText(err)
				return
			}
			a.account.gone, a.account.preview = false, &preview
		}
	})
}

func (a *App) verifyInvitation() {
	req := api.InvitationTokenRequest{Token: a.account.token}
	a.runAccount(func(ctx context.Context, service AccountAPI) func() {
		err := service.VerifyInvitationEmail(ctx, req)
		return func() {
			if err != nil {
				a.account.err = errorText(err)
				return
			}
			a.account.message = "Permintaan verifikasi diterima. Buka tautan verifikasi dari email undanganmu, lalu tempel di Space bila memakai desktop."
		}
	})
}

func (a *App) invitationLogin() {
	if a.account.preview == nil {
		return
	}
	a.email = a.account.preview.Email
	a.pauseAccountForLogin("Masuk dengan email undangan untuk menerima keanggotaan.")
}

func (a *App) pauseAccountForLogin(notice string) {
	// Preserve the deliberate account link, never credentials belonging to the
	// previous user. A saved/offline session must be forgotten as well.
	a.account.seq++
	a.account.busy, a.account.active, a.account.awaitingLogin = false, false, true
	a.account.password, a.account.confirm, a.password = "", "", ""
	a.account.currentPassword, a.account.newPassword, a.account.confirmPassword = "", "", ""
	a.account.handoverConfirm = false
	a.toLogin(notice)
	write := a.tokenWrite()
	a.async(func() func() { write(""); return nil })
}

// resumeAccountFlow is called after enterShell. An invitation survives only the
// deliberate invitation login; credential forms never follow another account.
func (a *App) resumeAccountFlow() {
	a.account.password, a.account.confirm = "", ""
	a.account.currentPassword, a.account.newPassword, a.account.confirmPassword = "", "", ""
	a.account.handoverConfirm = false
	if a.account.awaitingLogin {
		a.account.seq++
		a.account.busy, a.account.active, a.account.awaitingLogin = false, true, false
		if a.account.mode == "admin" {
			return
		}
		if a.account.preview != nil && !strings.EqualFold(a.user.Email, a.account.preview.Email) {
			a.account.err = "Akun ini berbeda dari email undangan. Masuk dengan akun yang diundang."
		}
		return
	}
	// A startup link can be pending while a saved session is being confirmed.
	if a.account.active {
		a.account.busy = false
		a.account.seq++
		return
	}
	a.clearAccountFlow()
}

func (a *App) acceptInvitation() {
	p := a.account.preview
	if p == nil {
		return
	}
	req := api.InvitationAcceptRequest{Token: a.account.token}
	newAccount := !p.AccountExists
	if newAccount {
		if a.screen != screenLogin {
			a.account.err = "Keluar dari akun saat ini sebelum membuat akun undangan."
			return
		}
		if a.account.verification == "" {
			a.account.err = "Buka tautan verifikasi email terlebih dahulu."
			return
		}
		// Every field at once, under the field (audit F23).
		if errs := newAccountErrors(a.account.name, a.account.password, a.account.confirm); len(errs) > 0 {
			a.account.fieldErr, a.account.err = errs, ""
			return
		}
		a.account.fieldErr = nil
		req.VerificationToken, req.DisplayName, req.Password = a.account.verification, strings.TrimSpace(a.account.name), a.account.password
	} else if a.screen != screenShell || a.user.Kind != api.AccountPerson || !a.user.EmailVerified || !strings.EqualFold(a.user.Email, p.Email) {
		a.account.err = "Masuk dengan akun pribadi terverifikasi yang diundang."
		return
	}
	email := p.Email
	a.runAccount(func(ctx context.Context, service AccountAPI) func() {
		_, err := service.AcceptInvitation(ctx, req)
		return func() {
			a.account.password, a.account.confirm = "", ""
			if err != nil {
				a.account.err = errorText(err)
				return
			}
			if newAccount {
				// Acceptance returns no session. Use the real login endpoint.
				a.email, a.password = email, req.Password
				a.clearAccountFlow()
				a.login()
				return
			}
			a.clearAccountFlow()
			a.account.message, a.account.mode, a.account.active = "Undangan diterima. Keanggotaanmu sudah tersimpan di server.", "success", true
			a.loadPeriods()
		}
	})
}

// newAccountErrors checks the new account form: a name, a password of
// at least 10 characters, the same password twice.
func newAccountErrors(name, password, confirm string) map[string]string {
	errs := map[string]string{}
	if strings.TrimSpace(name) == "" {
		errs["name"] = "Isi nama lengkapmu."
	}
	if len([]rune(password)) < 10 {
		errs["password"] = "Gunakan kata sandi minimal 10 karakter."
	}
	if confirm != password || confirm == "" {
		errs["confirm"] = "Ketik ulang kata sandi yang sama."
	}
	return errs
}

func (a *App) validateAccountPassword(password, confirm string) bool {
	if len([]rune(password)) < 10 {
		a.account.err = "Gunakan kata sandi minimal 10 karakter."
		return false
	}
	if password != confirm {
		a.account.err = "Konfirmasi kata sandi belum sama."
		return false
	}
	return true
}

func (a *App) requestRecovery() {
	email := strings.TrimSpace(a.account.email)
	if email == "" {
		a.account.err = "Isi alamat email akunmu."
		return
	}
	a.runAccount(func(ctx context.Context, service AccountAPI) func() {
		err := service.RequestRecovery(ctx, api.RecoveryRequest{Email: email})
		return func() {
			if err != nil {
				a.account.err = errorText(err)
				return
			}
			// Exactly the same message regardless of the email's registration.
			a.account.message = "Jika alamat tersebut memiliki akun aktif, tautan pemulihan akan dikirim. Periksa email dan folder spam. Tautan berlaku satu jam."
		}
	})
}

func (a *App) resetAccountPassword() {
	if !a.validateAccountPassword(a.account.password, a.account.confirm) {
		return
	}
	req := api.RecoveryResetRequest{Token: a.account.token, Password: a.account.password}
	a.runAccount(func(ctx context.Context, service AccountAPI) func() {
		err := service.ResetPassword(ctx, req)
		return func() {
			a.account.password, a.account.confirm = "", ""
			if err != nil {
				a.account.err = errorText(err)
				return
			}
			a.endAccountSession("Kata sandi berhasil dipulihkan. Semua sesi lama berakhir. Silakan masuk lagi.")
		}
	})
}

func (a *App) endAccountSession(notice string) {
	a.clearAccountFlow()
	a.password = ""
	a.toLogin(notice)
	write := a.tokenWrite()
	a.async(func() func() { write(""); return nil })
}

// accountFlowView returns false when the usual startup/login/shell should draw.
func (a *App) accountFlowView(c *ui.Context) bool {
	if !a.account.active || a.screen == screenStarting || a.busy {
		return false
	}
	if a.account.mode == "invite" && a.account.preview == nil && !a.account.busy && a.account.err == "" && !a.account.gone {
		a.inspectInvitation()
	}
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(32).AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(530).Padding(28).Gap(16).Radius(12).Background(c.Theme().Surface).Border(1, c.Theme().Border).Children(func() {
				brand(c)
				switch a.account.mode {
				case "paste":
					a.accountPasteView(c)
				case "invite":
					a.invitationView(c)
				case "recovery":
					ui.Text(c, "Pulihkan akun").FontSize(21).Bold()
					muted(c, "Masukkan email akun. Respons yang sama diberikan untuk menjaga privasi pemilik email.")
					a.accountInput(c, "Email pemulihan", &a.account.email, false, a.account.busy)
					if spaceButton(c, "Kirim tautan pemulihan", "send", false).Disabled(a.account.busy).Clicked() {
						a.requestRecovery()
					}
				case "reset":
					ui.Text(c, "Kata sandi baru").FontSize(21).Bold()
					muted(c, "Tautan hanya dapat dipakai sekali. Setelah berhasil, seluruh sesi akun akan berakhir.")
					a.accountInput(c, "Kata sandi baru", &a.account.password, true, a.account.busy)
					a.accountInput(c, "Ulangi kata sandi baru", &a.account.confirm, true, a.account.busy)
					if spaceButton(c, "Simpan kata sandi baru", "lock", false).Disabled(a.account.busy).Clicked() {
						a.resetAccountPassword()
					}
				case "admin":
					a.adminProofView(c)
				case "success":
					ui.Text(c, "Keanggotaan tersimpan").FontSize(21).Bold()
				}
				if a.account.busy {
					muted(c, "Menghubungi server…")
				}
				accountMessages(c, a.account.err, a.account.message)
				if spaceButton(c, "Kembali", "arrow", false).Clicked() {
					a.clearAccountFlow()
				}
				muted(c, "Server: "+a.ServerURL)
			})
		})
	})
	return true
}

func (a *App) accountInput(c *ui.Context, label string, value *string, password, disabled bool) {
	ui.Field(c, label, func() {
		if password {
			a.passwordInput(c, label, value, disabled)
			return
		}
		ui.TextInput(c.Key(label), value).Disabled(disabled)
	})
}

func accountMessages(c *ui.Context, err, message string) {
	if err != "" {
		ui.Text(c, err).TextColor(c.Theme().Danger)
	}
	if message != "" {
		ui.Text(c, message).TextColor(c.Theme().Accent)
	}
}

func (a *App) accountPasteView(c *ui.Context) {
	ui.Text(c, "Buka tautan akun").FontSize(21).Bold()
	muted(c, "Tempel tautan undangan, verifikasi email, pemulihan, atau serah terima admin dari email Space. Tautan hanya digunakan selama alur ini.")
	a.accountInput(c, "Tautan dari email", &a.account.link, false, a.account.busy)
	if spaceButton(c, "Buka tautan", "link", false).Clicked() {
		raw := a.account.link
		a.account.link = ""
		if err := a.HandleAccountLink(raw); err != nil {
			a.account.err = err.Error()
		}
	}
}

func (a *App) invitationView(c *ui.Context) {
	ui.Text(c, "Undangan ke Space").FontSize(21).Bold()
	p := a.account.preview
	if p == nil {
		switch {
		case a.account.gone:
			ui.Text(c, "Undangan ini tidak berlaku lagi").FontSize(15).Bold().TextColor(c.Theme().Danger)
			muted(c, "Undangannya sudah dicabut, sudah dipakai, kedaluwarsa, atau diganti oleh undangan yang dikirim ulang. Minta kadiv divisimu mengirim ulang undangan, lalu buka tautan dari email terbaru.")
		case a.account.err != "":
			// The error itself shows below (accountMessages).
			muted(c, "Undangan belum bisa diperiksa.")
			if spaceButton(c, "Periksa lagi", "refresh", false).Disabled(a.account.busy).Clicked() {
				a.inspectInvitation()
			}
		default:
			muted(c, "Memeriksa undangan dan alamat email…")
		}
		return
	}
	// The email names the role or BPH title; so does the page (demo 1.0.5
	// #2).
	info(c, [][2]string{{"Email", p.Email}, {"Divisi", p.DivisionName}, {"Sebagai", api.InviteRoleLabel(p.Role, p.Jabatan)}, {"Periode", p.PeriodLabel}, {"Berlaku sampai", timeutil.Full(p.ExpiresAt, homeLoc())}})
	if p.AccountExists {
		if a.screen != screenShell || !strings.EqualFold(a.user.Email, p.Email) || a.user.Kind != api.AccountPerson {
			muted(c, "Email ini sudah memiliki akun. Masuk dahulu, lalu konfirmasikan undangan ini.")
			if spaceButton(c, "Masuk dengan email undangan", "user", false).Disabled(a.account.busy).Clicked() {
				a.invitationLogin()
			}
		} else if primarySpaceButton(c, "Terima undangan", "check").Disabled(a.account.busy).Clicked() {
			a.acceptInvitation()
		}
		return
	}
	if a.screen != screenLogin {
		muted(c, "Undangan ini untuk akun baru. Akhiri sesi saat ini sebelum melanjutkan.")
		if spaceButton(c, "Lanjut sebagai penerima undangan", "user", false).Clicked() {
			a.invitationLogin()
			a.account.awaitingLogin, a.account.active = false, true
		}
		return
	}
	if a.account.verification == "" {
		muted(c, "Verifikasi kepemilikan email sebelum membuat akun. Tautan undangan saja belum menjadi bukti email.")
		if primarySpaceButton(c, "Kirim verifikasi email", "send").Disabled(a.account.busy).Clicked() {
			a.verifyInvitation()
		}
		// Pasting replaces this flow, including its old proof and credentials.
		if spaceButton(c, "Tempel tautan verifikasi", "link", false).Disabled(a.account.busy).Clicked() {
			a.openAccountLink()
		}
		return
	}
	muted(c, "Bukti email diterima dari tautan. Server akan memeriksa keabsahannya saat akun dibuat.")
	// An error goes as its field is fixed; none appears before the
	// first try.
	if fe := a.account.fieldErr; len(fe) > 0 {
		now := newAccountErrors(a.account.name, a.account.password, a.account.confirm)
		for k := range fe {
			if _, ok := now[k]; !ok {
				delete(fe, k)
			}
		}
	}
	fe := a.account.fieldErr
	a.accountInput(c, "Nama lengkap", &a.account.name, false, a.account.busy)
	fieldError(c, fe["name"])
	a.accountInput(c, "Kata sandi akun baru", &a.account.password, true, a.account.busy)
	if fe["password"] != "" {
		fieldError(c, fe["password"])
	} else {
		formHint(c, "Minimal 10 karakter.")
	}
	a.accountInput(c, "Ulangi kata sandi akun baru", &a.account.confirm, true, a.account.busy)
	fieldError(c, fe["confirm"])
	if primarySpaceButton(c, "Buat akun dan terima undangan", "check").Disabled(a.account.busy).Clicked() {
		a.acceptInvitation()
	}
}

func (a *App) adminProofView(c *ui.Context) {
	ui.Text(c, "Verifikasi email admin").FontSize(21).Bold()
	if a.screen != screenShell {
		muted(c, "Masuk dengan akun admin organisasi untuk melanjutkan serah terima. Bukti email disimpan hanya selama alur ini.")
		if spaceButton(c, "Masuk sebagai admin", "shield", false).Clicked() {
			a.email = ""
			a.pauseAccountForLogin("Masuk dengan akun admin organisasi untuk melanjutkan serah terima.")
		}
		return
	}
	if !a.isAdmin() {
		muted(c, "Tautan ini hanya dapat digunakan oleh akun admin organisasi.")
		if spaceButton(c, "Ganti ke akun admin", "shield", false).Clicked() {
			a.email = ""
			a.pauseAccountForLogin("Masuk dengan akun admin organisasi untuk melanjutkan serah terima.")
		}
		return
	}
	muted(c, "Bukti email siap diperiksa. Isi kembali email baru dan kredensial pada formulir serah terima.")
	if spaceButton(c, "Ke pengaturan akun admin", "settings", false).Clicked() {
		a.account.active, a.account.owner = false, a.user.ID
		a.chrome.settingsTab = "Akun"
		a.chrome.settingsDetail = true
		a.router.Push(PathPengaturan)
	}
}

// accountCredentialsView renders the authenticated account operations inside the
// existing settings page, using the same custom controls as the rest of Space.
func (a *App) accountCredentialsView(c *ui.Context) {
	if a.screen != screenShell {
		return
	}
	if a.account.owner != a.user.ID {
		proof := ""
		if a.account.mode == "admin" && a.isAdmin() {
			proof = a.account.verification
		}
		a.clearAccountFlow()
		a.account.owner, a.account.verification = a.user.ID, proof
	}
	t := c.Theme()
	SettingSection(c, "Keamanan akun", "Perubahan kata sandi mengakhiri sesi di perangkat lain; sesi ini tetap aktif.", func() {
		open := a.account.passwordOpen || a.account.handoverOpen
		SettingRow(c, "Kata sandi", "Minimal 10 karakter.", func() {
			label := "Ubah…"
			if open {
				label = "Tutup"
			}
			if SettingButton(c, label, "lock").Disabled(a.account.busy || a.account.handoverOpen).Clicked() {
				a.account.passwordOpen = !a.account.passwordOpen
			}
		})
		if !open {
			return
		}
		settingsRowBody(c, "password", func() {
			ui.Row(c).FillWidth().Gap(12).Wrap().Children(func() {
				for _, f := range []struct {
					label string
					value *string
				}{{"Kata sandi saat ini", &a.account.currentPassword}, {"Kata sandi pengganti", &a.account.newPassword}, {"Ulangi kata sandi pengganti", &a.account.confirmPassword}} {
					ui.Column(c.Key(f.label)).Grow(1).Basis(0).MinWidth(180).Children(func() { a.accountInput(c, f.label, f.value, true, a.account.busy) })
				}
			})
			if !a.account.handoverOpen && primarySpaceButton(c, "Ubah kata sandi", "lock").Disabled(a.account.busy).Clicked() {
				a.changeAccountPassword()
			}
		})
	})
	if a.isAdmin() {
		SettingSection(c, "Serah terima akun admin", "Akun bersama tetap satu. Kata sandi baru wajib; email pemulihan baru memerlukan bukti email. Semua sesi berakhir setelah serah terima.", func() {
			SettingRow(c, "Serahkan ke pengelola baru", "Memakai kata sandi saat ini dan kata sandi pengganti di Keamanan akun.", func() {
				label := "Mulai serah terima"
				if a.account.handoverOpen {
					label = "Tutup"
				}
				if SettingButton(c, label, "shield").Disabled(a.account.busy).Clicked() {
					a.account.handoverOpen, a.account.handoverConfirm = !a.account.handoverOpen, false
				}
			})
			if !a.account.handoverOpen {
				return
			}
			settingsRowBody(c, "handover", func() {
				a.accountInput(c, "Pengelola baru", &a.account.custodian, false, a.account.busy)
				a.accountInput(c, "Email pemulihan baru (opsional)", &a.account.adminEmail, false, a.account.busy)
				if a.account.verification != "" {
					muted(c, "Bukti email dimuat dari tautan. Keabsahan dan kesesuaian alamat tetap diperiksa server.").FontSize(13)
				}
				ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
					if SettingButton(c, "Kirim bukti email admin", "mail").Disabled(a.account.busy).Clicked() {
						a.requestAdminEmail()
					}
					if SettingButton(c, "Tempel tautan bukti email", "link").Disabled(a.account.busy).Clicked() {
						a.openAccountLink()
					}
					if !a.account.handoverConfirm && SettingButton(c, "Tinjau serah terima", "shield").Disabled(a.account.busy).Clicked() {
						a.prepareAdminHandover()
					}
				})
				if a.account.handoverConfirm {
					pageNotice(c, "alert", "Konfirmasi serah terima", "Pengelola: "+a.account.custodian+". Semua perangkat, termasuk perangkat ini, akan keluar. Pastikan pengelola baru sudah menerima kredensial melalui jalur yang aman.")
					ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
						if SettingButton(c, "Konfirmasi dan akhiri semua sesi", "check").Disabled(a.account.busy).TextColor(t.Danger).Clicked() {
							a.submitAdminHandover()
						}
						if SettingButton(c, "Batal serah terima", "close").Disabled(a.account.busy).Clicked() {
							a.account.handoverConfirm = false
						}
					})
				}
			})
		})
	}
	if a.account.busy {
		muted(c, "Menyimpan ke server…")
	}
	accountMessages(c, a.account.err, a.account.message)
}

func (a *App) changeAccountPassword() {
	if a.account.currentPassword == "" {
		a.account.err = "Isi kata sandi saat ini."
		return
	}
	if !a.validateAccountPassword(a.account.newPassword, a.account.confirmPassword) {
		return
	}
	req := api.PasswordChangeRequest{CurrentPassword: a.account.currentPassword, Password: a.account.newPassword}
	a.runAccount(func(ctx context.Context, s AccountAPI) func() {
		err := s.ChangePassword(ctx, req)
		return func() {
			a.account.currentPassword, a.account.newPassword, a.account.confirmPassword = "", "", ""
			if err != nil {
				a.account.err = errorText(err)
				return
			}
			a.account.message = "Kata sandi berhasil diubah. Sesi pada perangkat lain telah berakhir."
		}
	})
}

func (a *App) requestAdminEmail() {
	if !a.isAdmin() {
		return
	}
	if a.account.currentPassword == "" || strings.TrimSpace(a.account.adminEmail) == "" {
		a.account.err = "Isi kata sandi saat ini dan email pemulihan baru."
		return
	}
	req := api.AdminEmailRequest{CurrentPassword: a.account.currentPassword, Email: strings.TrimSpace(a.account.adminEmail)}
	a.runAccount(func(ctx context.Context, s AccountAPI) func() {
		err := s.RequestAdminEmail(ctx, req)
		return func() {
			a.account.currentPassword = ""
			if err != nil {
				a.account.err = errorText(err)
				return
			}
			a.account.verification = ""
			a.account.message = "Permintaan bukti email diterima. Buka tautan di email baru sebelum mengonfirmasi serah terima."
		}
	})
}

func (a *App) prepareAdminHandover() bool {
	if !a.isAdmin() {
		return false
	}
	if strings.TrimSpace(a.account.custodian) == "" || a.account.currentPassword == "" {
		a.account.err = "Isi pengelola baru dan kata sandi saat ini."
		return false
	}
	if !a.validateAccountPassword(a.account.newPassword, a.account.confirmPassword) {
		return false
	}
	if strings.TrimSpace(a.account.adminEmail) != "" && a.account.verification == "" {
		a.account.err = "Buka tautan bukti untuk email pemulihan baru terlebih dahulu."
		return false
	}
	a.account.handoverConfirm, a.account.err = true, ""
	return true
}

func (a *App) submitAdminHandover() {
	if !a.account.handoverConfirm || !a.prepareAdminHandover() {
		return
	}
	req := api.AdminHandoverRequest{CurrentPassword: a.account.currentPassword, Password: a.account.newPassword, Email: strings.TrimSpace(a.account.adminEmail), VerificationToken: a.account.verification, Custodian: strings.TrimSpace(a.account.custodian)}
	if req.Email == "" {
		req.VerificationToken = ""
	}
	a.runAccount(func(ctx context.Context, s AccountAPI) func() {
		err := s.AdminHandover(ctx, req)
		return func() {
			a.account.currentPassword, a.account.newPassword, a.account.confirmPassword = "", "", ""
			a.account.handoverConfirm = false
			if err != nil {
				a.account.err = errorText(err)
				return
			}
			a.endAccountSession("Serah terima admin berhasil. Semua sesi telah berakhir. Pengelola baru dapat masuk dengan kredensial yang baru.")
		}
	})
}
