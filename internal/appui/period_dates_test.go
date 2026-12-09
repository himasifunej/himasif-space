package appui

import (
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

func TestPeriodDateWarning(t *testing.T) {
	date := func(y int, m time.Month, d int) timeutil.Date { return timeutil.Date{Year: y, Month: m, Day: d} }
	today := date(2026, 12, 9)
	for _, tc := range []struct {
		name string
		p    api.Period
		want string
	}{
		{"audit F70", api.Period{Status: api.PeriodActive, StartsOn: date(2027, 12, 1), EndsOn: date(2028, 11, 30)},
			"Periode aktif baru mulai 1 Des 2027, setahun lagi. Pastikan tanggalnya benar."},
		{"next board in preparation", api.Period{Status: api.PeriodPreparing, StartsOn: date(2027, 3, 1), EndsOn: date(2028, 2, 28)},
			"Periode ini baru mulai 1 Mar 2027, 2 bulan lagi. Pastikan tanggalnya benar."},
		{"starts within a month", api.Period{Status: api.PeriodPreparing, StartsOn: date(2027, 1, 1), EndsOn: date(2027, 12, 31)}, ""},
		{"running now", api.Period{Status: api.PeriodActive, StartsOn: date(2026, 9, 1), EndsOn: date(2027, 8, 31)}, ""},
		{"ended long ago, still active", api.Period{Status: api.PeriodActive, StartsOn: date(2024, 9, 1), EndsOn: date(2025, 8, 31)},
			"Periode aktif sudah berakhir 31 Agu 2025, setahun lalu. Pastikan tanggalnya benar, atau tutup periode ini setelah serah terima."},
		{"just ended", api.Period{Status: api.PeriodActive, StartsOn: date(2025, 12, 1), EndsOn: date(2026, 11, 30)}, ""},
		{"closed", api.Period{Status: api.PeriodClosed, StartsOn: date(2030, 1, 1), EndsOn: date(2030, 12, 31)}, ""},
		{"years ahead", api.Period{Status: api.PeriodPreparing, StartsOn: date(2029, 1, 1)}, "Periode ini baru mulai 1 Jan 2029, 2 tahun lagi. Pastikan tanggalnya benar."},
		{"weeks ahead", api.Period{Status: api.PeriodPreparing, StartsOn: date(2027, 1, 20)}, "Periode ini baru mulai 20 Jan 2027, 6 minggu lagi. Pastikan tanggalnya benar."},
	} {
		if got := periodDateWarning(tc.p, today); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Organisasi › Periode warns, without blocking, on the selected period, in
// the new period form as the start is typed, and in the activation
// confirmation.
func TestOrganizationPeriodWarnsFarFromToday(t *testing.T) {
	h, f := organizationHarness(t)
	today := periodToday()
	far := today.AddDays(400)
	for i := range h.app.periods {
		if h.app.periods[i].ID == f.periods[2].ID {
			h.app.periods[i].StartsOn, h.app.periods[i].EndsOn = far, far.AddDays(364)
		}
		if h.app.periods[i].ID == h.app.periodID {
			h.app.periods[i].StartsOn, h.app.periods[i].EndsOn = today.AddDays(-30), today.AddDays(300)
		}
	}
	h.app.router.Push(PathOrganisasi)
	h.tt.SetSize(1440, 900)
	h.tt.Frame()
	h.dontWant("Periksa tanggal periode")

	fillOrganizationPeriod(h.app)
	h.app.organization.create.start, h.app.organization.create.end = far.String(), far.AddDays(364).String()
	h.tt.Frame()
	h.want("Periode ini baru mulai " + periodDay(far) + ", setahun lagi. Pastikan tanggalnya benar.")
	h.app.organization.create.start = today.AddDays(3).String()
	h.tt.Frame()
	h.dontWant("Periksa tanggal periode")
	h.app.organization.create = nil

	h.app.changePeriod(f.periods[2].ID)
	settleOrganization(t, h)
	h.app.ensureOrganization()
	settleOrganization(t, h)
	for i := range h.app.periods {
		if h.app.periods[i].ID == f.periods[2].ID {
			h.app.periods[i].StartsOn, h.app.periods[i].EndsOn = far, far.AddDays(364)
		}
	}
	h.tt.Frame()
	h.want("Periode ini baru mulai " + periodDay(far) + ", setahun lagi. Pastikan tanggalnya benar.")
	h.app.requestOrganizationAction("activate", f.periods[2].ID)
	h.tt.Frame()
	h.want("Periode aktif baru mulai " + periodDay(far))
	h.want("Konfirmasi aktivasi")
	captureNativeUI(t, h, "b3-periode-jauh-1440")
}
