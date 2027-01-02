package birthday

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

type Shortener interface {
	ShortLink(context.Context, string, string) (string, error)
}

type LinkFunc func(context.Context, string, string) (string, error)

var errPrivateLink = errors.New("birthday link unavailable")

func (f LinkFunc) ShortLink(ctx context.Context, phone, letter string) (string, error) {
	if f == nil {
		return "", errPrivateLink
	}
	return f(ctx, phone, letter)
}

// Recipients receives active records with confirmations for the occurrence
// being considered, never a confirmation carried over from a previous year.
func Recipients(cfg api.BirthdaySettings, today time.Time, follow bool, people []api.BirthdayPerson) []api.BirthdayPerson {
	var out []api.BirthdayPerson
	for _, p := range people {
		if p.Officer || p.ConfirmedAt != "" {
			continue
		}
		if p.MonthDay == today.Format("01-02") || (!follow && cfg.Tomorrow && p.MonthDay == today.AddDate(0, 0, 1).Format("01-02")) {
			out = append(out, p)
		}
	}
	return out
}

// Message returns no partial message if any private link fails.
func Message(ctx context.Context, links Shortener, cfg api.BirthdaySettings, today time.Time, follow bool, people []api.BirthdayPerson) (string, error) {
	if !cfg.Enabled || (follow && cfg.FollowUp == "") || (len(people) == 0 && (follow || !cfg.Empty)) {
		return "", nil
	}
	if links == nil || !strings.Contains(cfg.GroupText, "{daftar}") || strings.TrimSpace(cfg.Letter) == "" {
		return "", errPrivateLink
	}
	cb, hasCB := LinkCallbackFromContext(ctx)
	todayMD := today.Format("01-02")
	var lines []string
	for _, p := range people {
		if p.Phone == "" || strings.TrimSpace(p.Name) == "" {
			return "", errPrivateLink
		}
		letter := strings.ReplaceAll(cfg.Letter, "{nama}", p.Name)
		meta := LinkMeta{
			RecipientName: strings.TrimSpace(p.Name),
			Cohort:        strings.TrimSpace(p.Cohort),
		}
		if hasCB && cb.PeriodID != id.Nil && cb.DivisionID != id.Nil && p.ID != id.Nil && cb.CallbackURL != "" && cb.Secret != "" {
			occDate := today.Format(time.DateOnly)
			if p.MonthDay != todayMD {
				occDate = today.AddDate(0, 0, 1).Format(time.DateOnly)
			}
			tok, err := SignLinkToken(cb.Secret, LinkTokenClaims{
				PeriodID:   cb.PeriodID,
				DivisionID: cb.DivisionID,
				PersonID:   p.ID,
				Date:       occDate,
			}, today)
			if err != nil {
				return "", errPrivateLink
			}
			meta.CallbackURL = cb.CallbackURL
			meta.CallbackToken = tok
		}
		link, err := links.ShortLink(WithLinkMeta(ctx, meta), p.Phone, letter)
		if err != nil || !privateURL(link, p.Phone) {
			return "", errPrivateLink
		}
		label := "Hari ini"
		if follow {
			label = "Belum dikonfirmasi"
		} else if p.MonthDay != todayMD {
			label = "Besok"
		}
		name := p.Name
		if p.Cohort != "" {
			name += " (" + p.Cohort + ")"
		}
		lines = append(lines, label+" • "+name+"\n"+link)
	}
	if len(lines) == 0 {
		line := "Tidak ada yang berulang tahun hari ini"
		if cfg.Tomorrow {
			line += " atau besok"
		}
		lines = append(lines, line+".")
	}
	return strings.ReplaceAll(cfg.GroupText, "{daftar}", strings.Join(lines, "\n\n")), nil
}

func privateURL(link, phone string) bool {
	u, err := url.Parse(link)
	return err == nil && u.Scheme == "https" && u.Host == "himasif.id" && u.User == nil &&
		u.RawQuery == "" && u.Fragment == "" && strings.HasPrefix(u.Path, "/u/") && opaqueKey.MatchString(strings.TrimPrefix(u.Path, "/u/")) && u.EscapedPath() == u.Path &&
		!strings.Contains(link, phone)
}
