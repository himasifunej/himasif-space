package birthday

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
)

func TestBirthdayWeekBoundary(t *testing.T) {
	cfg := Defaults()
	cfg.Enabled = true
	cfg.FollowUp = "16:00"
	start := time.Date(2026, 12, 29, 7, 10, 0, 0, time.FixedZone("WIB", 7*3600))
	for i := 0; i < 7; i++ {
		day := start.AddDate(0, 0, i)
		people := []api.BirthdayPerson{
			{Name: "Hari ini", MonthDay: day.Format("01-02"), Phone: "628000000001"},
			{Name: "Esok", MonthDay: day.AddDate(0, 0, 1).Format("01-02"), Phone: "628000000002"},
			{Name: "Pengurus", MonthDay: day.Format("01-02"), Officer: true},
			{Name: "Sudah", MonthDay: day.Format("01-02"), ConfirmedAt: "done"},
		}
		due := Recipients(cfg, day, false, people)
		if len(due) != 2 || len(Recipients(cfg, day, true, people)) != 1 {
			t.Fatal(day)
		}
		calls := 0
		short := LinkFunc(func(ctx context.Context, phone, letter string) (string, error) {
			if !strings.Contains(letter, due[calls].Name) || strings.Contains(letter, "{nama}") {
				t.Fatal("template")
			}
			calls++
			return "https://himasif.id/u/abcdef0123456789abcdef0123456789", nil
		})
		msg, err := Message(t.Context(), short, cfg, day, false, due)
		if err != nil || calls != 2 || strings.Contains(msg, "628000") || strings.Contains(msg, "{daftar}") {
			t.Fatal("message")
		}
		fail := LinkFunc(func(context.Context, string, string) (string, error) { return "", errors.New("offline") })
		if m, e := Message(t.Context(), fail, cfg, day, false, due); m != "" || e == nil {
			t.Fatal("partial send")
		}
		if m, e := Message(t.Context(), short, cfg, day, true, nil); m != "" || e != nil {
			t.Fatal("empty follow-up")
		}
	}
}
