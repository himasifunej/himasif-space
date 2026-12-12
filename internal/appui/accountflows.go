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
	cookie := a.cookieSession() && a.screen == screenShell
	a.toLogin(notice)
	write := a.tokenWrite()
	a.async(func() func() {
		if cookie {
			// The web's previous account lives in the server's cookie:
			// end it there, or a reload would bring it back.
			ctx, cancel := context.WithTimeout(context.Background(), logoutTimeout)
			_ = a.api.Logout(ctx)
			cancel()
		}
		write("")
		return nil
	})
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
			var ce *client.Error
			if errors.As(err, &ce) && ce.Code == api.CodeInvalidToken {
				// Only how it shows: Tautan tidak berlaku lagi.
				a.account.gone, a.account.err = true, ""
				return
			}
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
	line, mood := a.accountIsland()
	a.frontDoor(c, line, mood, func() {
		switch a.account.mode {
		case "paste":
			a.accountPasteView(c)
		case "invite":
			a.invitationView(c)
		case "recovery":
			a.recoveryView(c)
		case "reset":
			a.resetView(c)
		case "admin":
			a.adminProofView(c)
		case "success":
			doorTitle(c, "Keanggotaan tersimpan")
			doorLead(c, "Space divisimu sudah muncul di daftar Space.")
		}
		doorError(c, a.account.err)
		if a.account.message != "" && a.account.mode != "recovery" && a.account.mode != "invite" {
			doorNote(c, "ok", "", a.account.message)
		}
		doorLinks(c, "flow", func() {
			if doorLink(c, "back", "Kembali").Clicked() {
				a.clearAccountFlow()
			}
		})
	})
	return true
}

// accountIsland is what Ace says over the account flows: what is being
// sent or checked, what came back, or what this step asks for.
func (a *App) accountIsland() (string, islandMood) {
	s := &a.account
	if s.busy {
		switch s.mode {
		case "recovery":
			return "Mengirim tautan", moodBusy
		case "reset":
			return "Menyimpan kata sandi", moodBusy
		case "invite":
			switch {
			case s.preview == nil:
				return "Memeriksa undangan", moodBusy
			case s.verification != "":
				return "Membuat akunmu", moodBusy
			}
			return "Mengirim tautan verifikasi", moodBusy
		}
		return "Menghubungi server", moodBusy
	}
	if s.gone {
		if s.mode == "reset" {
			return "Tautan ini sudah tidak berlaku", moodError
		}
		return "Undangan ini sudah tidak berlaku", moodError
	}
	if s.err != "" || len(s.fieldErr) > 0 {
		if s.mode == "paste" {
			return "Tautannya belum bisa dibuka", moodError
		}
		return "Ada yang belum beres", moodError
	}
	switch s.mode {
	case "paste":
		return "Tempel tautan dari emailmu", moodCalm
	case "recovery":
		if s.message != "" {
			return "Cek kotak masuk emailmu", moodCalm
		}
		return "Tenang, aku kirim tautannya", moodCalm
	case "reset":
		return "Buat kata sandi baru", moodCalm
	case "admin":
		return "Serah terima akun admin", moodCalm
	case "success":
		return "Selamat bergabung", moodCalm
	case "invite":
		p := s.preview
		switch {
		case p == nil:
			return "Memeriksa undangan", moodBusy
		case p.AccountExists:
			return "Email ini sudah punya akun", moodCalm
		case s.message != "":
			return "Tautan verifikasi sudah dikirim", moodCalm
		case s.verification != "":
			return "Satu langkah lagi", moodCalm
		case p.DivisionName != "":
			return "Kamu diundang ke " + p.DivisionName, moodCalm
		}
		return "Kamu diundang ke Space", moodCalm
	}
	return "Halo", moodCalm
}

// recoveryView asks for the account's email; the answer is the same
// whether it has an account or not.
func (a *App) recoveryView(c *ui.Context) {
	if a.account.message != "" {
		doorTitle(c, "Cek emailmu")
		doorLead(c, a.account.message)
		doorNote(c, "ok", "Tautan berlaku satu jam", "Belum masuk dalam lima menit? Cek folder Spam atau Promosi.")
		if doorButton(c, "resend", "Kirim ulang", false).Disabled(a.account.busy).Clicked() {
			a.requestRecovery()
		}
		return
	}
	doorTitle(c, "Lupa kata sandi")
	doorLead(c, "Tulis email akunmu. Kalau terdaftar, Space mengirim tautan untuk membuat kata sandi baru.")
	if a.accountInput(c, "Email pemulihan", &a.account.email, false, a.account.busy).Submitted() {
		a.requestRecovery()
	}
	if doorButton(c, "send", "Kirim tautan", true).Disabled(a.account.busy).Clicked() {
		a.requestRecovery()
	}
}

// resetView sets the new password from a recovery link, or says the link
// no longer works.
func (a *App) resetView(c *ui.Context) {
	if a.account.gone {
		doorTitle(c, "Tautan tidak berlaku lagi")
		doorLead(c, "Tautan ini sudah dipakai atau lewat satu jam. Minta tautan baru; yang lama tidak bisa dipakai lagi.")
		if doorButton(c, "renew", "Minta tautan baru", true).Clicked() {
			a.openRecovery()
		}
		return
	}
	doorTitle(c, "Kata sandi baru")
	doorLead(c, "Tautan ini sekali pakai. Setelah tersimpan, semua sesi akunmu berakhir.")
	submit := a.accountInput(c, "Kata sandi baru", &a.account.password, true, a.account.busy).Submitted()
	formHint(c, "Minimal 10 karakter.")
	if a.accountInput(c, "Ulangi kata sandi baru", &a.account.confirm, true, a.account.busy).Submitted() {
		submit = true
	}
	if doorButton(c, "save", "Simpan kata sandi baru", true).Disabled(a.account.busy).Clicked() {
		submit = true
	}
	if submit {
		a.resetAccountPassword()
	}
}

func (a *App) accountInput(c *ui.Context, label string, value *string, password, disabled bool) ui.Element {
	var input ui.Element
	// The front door's inputs are tall; Akun's in settings keep the
	// settings' size.
	tall := a.screen != screenShell || a.account.active
	ui.Field(c, label, func() {
		if password {
			input = a.passwordField(c, label, value, disabled, tall)
			return
		}
		input = ui.TextInput(c.Key(label), value).Disabled(disabled)
		if tall {
			doorInput(c, input)
		}
	})
	return input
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
	doorTitle(c, "Buka tautan dari email")
	doorLead(c, "Tempel tautan undangan, verifikasi email, pemulihan, atau serah terima admin dari email Space. Tautan hanya digunakan selama alur ini.")
	submit := a.accountInput(c, "Tautan dari email", &a.account.link, false, a.account.busy).Submitted()
	if doorButton(c, "open", "Buka tautan", true).Clicked() {
		submit = true
	}
	if submit {
		raw := a.account.link
		a.account.link = ""
		if err := a.HandleAccountLink(raw); err != nil {
			a.account.err = err.Error()
		}
	}
}

func (a *App) invitationView(c *ui.Context) {
	p := a.account.preview
	if p == nil {
		switch {
		case a.account.gone:
			doorTitle(c, "Undangan ke Space")
			doorNote(c, "warn", "Undangan ini tidak berlaku lagi", "Undangannya sudah dicabut, sudah dipakai, kedaluwarsa, atau diganti oleh undangan yang dikirim ulang. Minta kadiv divisimu mengirim ulang undangan, lalu buka tautan dari email terbaru.")
		case a.account.err != "":
			// The error itself shows below (doorError).
			doorTitle(c, "Undangan ke Space")
			doorLead(c, "Undangan belum bisa diperiksa.")
			if doorButton(c, "recheck", "Periksa lagi", true).Disabled(a.account.busy).Clicked() {
				a.inspectInvitation()
			}
		default:
			doorTitle(c, "Undangan ke Space")
			doorLead(c, "Memeriksa undangan dan alamat email…")
		}
		return
	}
	facts := func() {
		// The email names the role or BPH title; so does the page (demo
		// 1.0.5 #2).
		doorFacts(c, [][2]string{{"Email", p.Email}, {"Divisi", p.DivisionName}, {"Sebagai", api.InviteRoleLabel(p.Role, p.Jabatan)}, {"Periode", p.PeriodLabel}, {"Berlaku sampai", timeutil.Full(p.ExpiresAt, homeLoc())}})
	}
	if p.AccountExists {
		doorTitle(c, "Undangan ke Space")
		if a.screen != screenShell || !strings.EqualFold(a.user.Email, p.Email) || a.user.Kind != api.AccountPerson {
			doorLead(c, "Email ini sudah memiliki akun. Masuk dahulu, lalu konfirmasikan undangan ini.")
			facts()
			if doorButton(c, "invite-login", "Masuk dengan email undangan", true).Disabled(a.account.busy).Clicked() {
				a.invitationLogin()
			}
		} else {
			facts()
			if doorButton(c, "accept", "Terima undangan", true).Disabled(a.account.busy).Clicked() {
				a.acceptInvitation()
			}
		}
		return
	}
	if a.screen != screenLogin {
		doorTitle(c, "Undangan ke Space")
		doorLead(c, "Undangan ini untuk akun baru. Akhiri sesi saat ini sebelum melanjutkan.")
		facts()
		if doorButton(c, "as-invitee", "Lanjut sebagai penerima undangan", true).Clicked() {
			a.invitationLogin()
			a.account.awaitingLogin, a.account.active = false, true
		}
		return
	}
	if a.account.verification == "" {
		doorTitle(c, "Undangan ke Space")
		if a.account.message != "" {
			doorNote(c, "ok", "Cek emailmu", a.account.message)
		} else {
			doorLead(c, "Kamu diundang bergabung ke "+p.DivisionName+" di Space.")
			facts()
			doorFine(c, "Verifikasi kepemilikan email sebelum membuat akun. Tautan undangan saja belum menjadi bukti email.")
		}
		label := "Kirim verifikasi email"
		if a.account.message != "" {
			label = "Kirim ulang verifikasi"
		}
		if doorButton(c, "verify", label, a.account.message == "").Disabled(a.account.busy).Clicked() {
			a.verifyInvitation()
		}
		// Pasting replaces this flow, including its old proof and credentials.
		doorLinks(c, "proof", func() {
			if doorLink(c, "paste-proof", "Tempel tautan verifikasi").Disabled(a.account.busy).Clicked() {
				a.openAccountLink()
			}
		})
		return
	}
	doorTitle(c, "Undangan ke Space")
	doorLead(c, "Email terverifikasi. Buat akunmu untuk bergabung ke "+p.DivisionName+", periode "+p.PeriodLabel+".")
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
	submit := a.accountInput(c, "Nama lengkap", &a.account.name, false, a.account.busy).Submitted()
	fieldError(c, fe["name"])
	if a.accountInput(c, "Kata sandi akun baru", &a.account.password, true, a.account.busy).Submitted() {
		submit = true
	}
	if fe["password"] != "" {
		fieldError(c, fe["password"])
	} else {
		formHint(c, "Minimal 10 karakter.")
	}
	if a.accountInput(c, "Ulangi kata sandi akun baru", &a.account.confirm, true, a.account.busy).Submitted() {
		submit = true
	}
	fieldError(c, fe["confirm"])
	if doorButton(c, "create", "Buat akun dan terima undangan", true).Disabled(a.account.busy).Clicked() {
		submit = true
	}
	if submit {
		a.acceptInvitation()
	}
}

func (a *App) adminProofView(c *ui.Context) {
	doorTitle(c, "Verifikasi email admin")
	if a.screen != screenShell {
		doorLead(c, "Masuk dengan akun admin organisasi untuk melanjutkan serah terima. Bukti email disimpan hanya selama alur ini.")
		if doorButton(c, "admin-login", "Masuk sebagai admin", true).Clicked() {
			a.email = ""
			a.pauseAccountForLogin("Masuk dengan akun admin organisasi untuk melanjutkan serah terima.")
		}
		return
	}
	if !a.isAdmin() {
		doorLead(c, "Tautan ini hanya dapat digunakan oleh akun admin organisasi.")
		if doorButton(c, "admin-switch", "Ganti ke akun admin", true).Clicked() {
			a.email = ""
			a.pauseAccountForLogin("Masuk dengan akun admin organisasi untuk melanjutkan serah terima.")
		}
		return
	}
	doorLead(c, "Bukti email siap diperiksa. Isi kembali email baru dan kredensial pada formulir serah terima.")
	if doorButton(c, "admin-settings", "Ke pengaturan akun admin", true).Clicked() {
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
