package appui

import (
	"fmt"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// periodDateSlack is how far a period may start after today, or have
// ended before it, before Organisasi › Periode asks to check its dates.
const periodDateSlack = 31

// periodDateWarning warns, without blocking, when a period's dates are far
// from today: an active period that starts a year from now is most likely
// a mistyped year (audit F70: "2027/2028" active since 1 Des 2027 on 9 Des
// 2026). "" when the dates look right or the period is closed.
func periodDateWarning(p api.Period, today timeutil.Date) string {
	if p.Status == api.PeriodClosed || p.StartsOn.IsZero() {
		return ""
	}
	who := "Periode ini"
	if p.Status == api.PeriodActive {
		who = "Periode aktif"
	}
	if days := periodDaysBetween(today, p.StartsOn); days > periodDateSlack {
		return fmt.Sprintf("%s baru mulai %s, %s lagi. Pastikan tanggalnya benar.", who, periodDay(p.StartsOn), periodSpan(days))
	}
	if !p.EndsOn.IsZero() {
		if days := periodDaysBetween(p.EndsOn, today); days > periodDateSlack {
			return fmt.Sprintf("%s sudah berakhir %s, %s lalu. Pastikan tanggalnya benar, atau tutup periode ini setelah serah terima.", who, periodDay(p.EndsOn), periodSpan(days))
		}
	}
	return ""
}

// periodDraftWarning is periodDateWarning for the dates typed in the new
// period form, once the start parses.
func periodDraftWarning(d *periodDraft, today timeutil.Date) string {
	start, err := timeutil.ParseDate(strings.TrimSpace(d.start))
	if err != nil {
		return ""
	}
	end, _ := timeutil.ParseDate(strings.TrimSpace(d.end))
	return periodDateWarning(api.Period{StartsOn: start, EndsOn: end, Status: api.PeriodPreparing}, today)
}

// periodToday is today in the space's zone (WIB), not the device's.
func periodToday() timeutil.Date { return timeutil.DateOf(time.Now().In(homeLoc())) }

func periodDaysBetween(from, to timeutil.Date) int {
	a := time.Date(from.Year, from.Month, from.Day, 0, 0, 0, 0, time.UTC)
	b := time.Date(to.Year, to.Month, to.Day, 0, 0, 0, 0, time.UTC)
	return int(b.Sub(a).Hours() / 24)
}

// periodDay is "1 Des 2027".
func periodDay(d timeutil.Date) string {
	return showAt(time.Date(d.Year, d.Month, d.Day, 12, 0, 0, 0, time.UTC), time.UTC, "2 Jan 2006")
}

// periodSpan says a number of days the way a person does: "3 minggu",
// "5 bulan", "setahun", "2 tahun".
func periodSpan(days int) string {
	switch {
	case days < 14:
		return fmt.Sprintf("%d hari", days)
	case days < 60:
		return fmt.Sprintf("%d minggu", days/7)
	case days < 330:
		return fmt.Sprintf("%d bulan", days/30)
	}
	// Eleven months and more read as years, rounded: "setahun" for
	// 1 Des 2027 seen on 9 Des 2026.
	if years := (days + 182) / 365; years > 1 {
		return fmt.Sprintf("%d tahun", years)
	}
	return "setahun"
}
