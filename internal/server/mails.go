package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/mail"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Lifetimes of the tokens sent by email. Invitations last seven days from
// each sending (ADR 0001, OPEN-10); proofs and recovery one hour.
const (
	invitationTTL = 7 * 24 * time.Hour
	proofTTL      = time.Hour
	recoveryTTL   = time.Hour
)

// Pages of the app that email links open. The router of the app keeps its
// page in the URL's fragment, so the token never reaches a server log.
const (
	pageInvitation    = "/#/undangan"
	pageRecovery      = "/#/pemulihan"
	pageAdminHandover = "/#/organisasi/serah-terima-admin"
)

var errMailThrottled = fail(http.StatusTooManyRequests, api.CodeRateLimited, "Terlalu banyak email terkirim dalam semenit terakhir. Coba lagi sebentar lagi.")

// errMailRejected: the mail provider refused the address for good. In the
// Amazon SES sandbox this is also what an unverified recipient gets.
func errMailRejected(to string) error {
	msg := "Server email menolak alamat " + to + ". Periksa alamatnya, lalu coba lagi."
	if api.IsStudentEmail(to) {
		msg = "Server email menolak alamat " + to + ". Periksa NIM-nya, lalu coba lagi."
	}
	return fail(http.StatusUnprocessableEntity, api.CodeBadRequest, msg)
}

func (s *Server) link(page string, params url.Values) string {
	return s.cfg.PublicURL + page + "?" + params.Encode()
}

// send sends m, bounded in time. A failure is logged without the body,
// which holds a link that acts as a credential.
func (s *Server) send(ctx context.Context, m mail.Message) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	err := s.mailer.Send(ctx, m)
	if err == nil {
		return nil
	}
	s.log.Error("mail: send", "to", m.To, "subject", m.Subject, "err", err)
	var rejected *mail.RejectedError
	switch {
	case errors.Is(err, mail.ErrThrottled):
		return errMailThrottled
	case errors.As(err, &rejected):
		return errMailRejected(m.To)
	}
	return errMailFailed
}

// wib is how an email shows an instant: "16 Des 2026 · 08.52 WIB", as
// every notification does (timeutil.Full).
func wib(t time.Time) string {
	return timeutil.Full(t, timeutil.Zone(timeutil.DefaultZoneName))
}

// invitationMail is the invitation's email. as names what accepting makes
// ("Kadiv", "Ketua Umum"); "" for a member.
func invitationMail(s *Server, to, division, period, as, token string, expires time.Time) mail.Message {
	heading := fmt.Sprintf("Kamu diundang ke divisi %s", division)
	body := fmt.Sprintf("Kamu diundang bergabung ke divisi %s HIMASIF periode %s di Space, ruang kerja pengurus untuk tugas, rapat dan catatan.", division, period)
	role := "Anggota"
	if as != "" {
		role = as
		heading = fmt.Sprintf("Kamu diundang sebagai %s %s", as, division)
		body = fmt.Sprintf("Kamu diundang bergabung ke divisi %s HIMASIF periode %s di Space sebagai %s. Space adalah ruang kerja pengurus untuk tugas, rapat dan catatan.", division, period, as)
	}
	return mail.Letter{
		To:         to,
		Subject:    fmt.Sprintf("Undangan Space — %s %s", division, period),
		Preheader:  fmt.Sprintf("Bergabung ke divisi %s HIMASIF periode %s.", division, period),
		Base:       s.cfg.PublicURL,
		Island:     fmt.Sprintf("Kamu diundang ke %s", division),
		Heading:    heading,
		Paragraphs: []string{body},
		Facts: []mail.Fact{
			{Label: "Divisi", Value: division},
			{Label: "Sebagai", Value: role},
			{Label: "Periode", Value: period},
			{Label: "Berlaku sampai", Value: wib(expires)},
		},
		Button: &mail.Button{Label: "Terima undangan", URL: s.link(pageInvitation, url.Values{"token": {token}})},
		Notes: []string{
			fmt.Sprintf("Undangan ini hanya untuk %s. Tautannya boleh dibagikan lewat WhatsApp, tetapi akun baru tetap harus memverifikasi email ini.", to),
			"Tidak merasa diundang? Abaikan email ini.",
		},
	}.Message()
}

func proofMail(s *Server, to, invitationToken, proof string) mail.Message {
	return mail.Letter{
		To:         to,
		Subject:    "Verifikasi email untuk akun Space",
		Preheader:  "Satu langkah lagi untuk membuat akun Space.",
		Base:       s.cfg.PublicURL,
		Island:     "Satu langkah lagi",
		Heading:    "Verifikasi emailmu",
		Paragraphs: []string{"Satu langkah lagi untuk membuat akun Space. Tekan tombol ini dari perangkat tempat kamu membuka undangan."},
		Button:     &mail.Button{Label: "Verifikasi email", URL: s.link(pageInvitation, url.Values{"token": {invitationToken}, "verification": {proof}})},
		Notes:      []string{"Tautan berlaku satu jam dan hanya sekali pakai.", "Tidak memintanya? Abaikan email ini."},
	}.Message()
}

func recoveryMail(s *Server, to, token string) mail.Message {
	return mail.Letter{
		To:         to,
		Subject:    "Pemulihan akun Space",
		Preheader:  "Atur ulang kata sandi akun Space.",
		Base:       s.cfg.PublicURL,
		Island:     "Kata sandi baru, yuk",
		Heading:    "Atur ulang kata sandi",
		Paragraphs: []string{"Ada permintaan membuat kata sandi baru untuk akun Space dengan email ini."},
		Facts: []mail.Fact{
			{Label: "Diminta", Value: wib(s.now())},
			{Label: "Akun", Value: to},
		},
		Button: &mail.Button{Label: "Buat kata sandi baru", URL: s.link(pageRecovery, url.Values{"token": {token}})},
		Notes: []string{
			"Tautan berlaku satu jam dan hanya sekali pakai. Setelah kata sandi diganti, semua sesi akunmu berakhir.",
			"Tidak memintanya? Abaikan email ini; kata sandimu tidak berubah.",
		},
	}.Message()
}

func adminEmailMail(s *Server, to, proof string) mail.Message {
	return mail.Letter{
		To:         to,
		Subject:    "Verifikasi email pemulihan admin organisasi Space",
		Preheader:  "Selesaikan serah terima admin organisasi.",
		Base:       s.cfg.PublicURL,
		Island:     "Serah terima admin",
		Heading:    "Verifikasi email pemulihan admin",
		Paragraphs: []string{"Email ini diajukan sebagai email pemulihan akun admin organisasi HIMASIF di Space. Tekan tombol ini untuk menyelesaikan serah terima admin."},
		Button:     &mail.Button{Label: "Verifikasi email", URL: s.link(pageAdminHandover, url.Values{"verification": {proof}})},
		Notes:      []string{"Tautan berlaku satu jam dan hanya sekali pakai.", "Tidak terlibat serah terima admin? Abaikan email ini."},
	}.Message()
}
