package birthday

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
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

func TestBirthdayOpenedDoesNotBlockFollowUp(t *testing.T) {
	cfg := Defaults()
	cfg.Enabled = true
	cfg.FollowUp = "16:00"
	day := time.Date(2026, 11, 2, 16, 0, 0, 0, time.FixedZone("WIB", 7*3600))
	people := []api.BirthdayPerson{
		{ID: id.New(), Name: "Baru Dibuka", MonthDay: "11-02", Phone: "628111111111", OpenedAt: "2026-11-02T08:00:00+07:00"},
		{ID: id.New(), Name: "Sudah Konfirmasi", MonthDay: "11-02", Phone: "628222222222", OpenedAt: "2026-11-02T08:00:00+07:00", ConfirmedAt: "2026-11-02T08:05:00+07:00"},
	}
	daily := Recipients(cfg, day, false, people)
	follow := Recipients(cfg, day, true, people)
	if len(daily) != 1 || daily[0].Name != "Baru Dibuka" || len(follow) != 1 || follow[0].Name != "Baru Dibuka" {
		t.Fatalf("opened-only person must still receive follow-up: daily=%+v follow=%+v", daily, follow)
	}
}

func TestBirthdayMessageAttachesSignedCallbackMeta(t *testing.T) {
	cfg := Defaults()
	cfg.Enabled = true
	cfg.Tomorrow = true
	// Year boundary: Dec 31 daily reminder includes Jan 1 next year!
	day := time.Date(2026, 12, 31, 7, 10, 0, 0, time.FixedZone("WIB", 7*3600))
	pid, did := id.New(), id.New()
	secret := "callback-secret-key"
	cbURL := "https://space.himasif.id" + LinkCallbackPath
	people := []api.BirthdayPerson{
		{ID: id.New(), Name: "Ayu Hari Ini", Cohort: "2025", MonthDay: "12-31", Phone: "628111111111"},
		{ID: id.New(), Name: "Bima Besok", Cohort: "2026", MonthDay: "01-01", Phone: "628222222222"},
	}

	var metas []LinkMeta
	short := LinkFunc(func(ctx context.Context, phone, letter string) (string, error) {
		meta, ok := LinkMetaFromContext(ctx)
		if !ok {
			t.Fatal("missing LinkMeta in context")
		}
		metas = append(metas, meta)
		return "https://himasif.id/u/abcdef0123456789abcdef0123456789", nil
	})
	ctx := WithLinkCallback(t.Context(), LinkCallbackConfig{
		PeriodID:    pid,
		DivisionID:  did,
		CallbackURL: cbURL,
		Secret:      secret,
	})
	msg, err := Message(ctx, short, cfg, day, false, people)
	if err != nil || msg == "" || len(metas) != 2 {
		t.Fatalf("unexpected result: err=%v metas=%d", err, len(metas))
	}

	wantDates := []string{"2026-12-31", "2027-01-01"}
	for i, m := range metas {
		if m.RecipientName != people[i].Name || m.Cohort != people[i].Cohort || m.CallbackURL != cbURL || m.CallbackToken == "" {
			t.Fatalf("meta[%d] = %+v", i, m)
		}
		payloadB64, _, _ := strings.Cut(m.CallbackToken, ".")
		raw, err := base64.RawURLEncoding.DecodeString(payloadB64)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), people[i].Phone) || strings.Contains(string(raw), "628") {
			t.Fatalf("callback_token leaked phone: %s", raw)
		}
		claims, err := VerifyLinkToken(secret, m.CallbackToken, day.Add(time.Hour))
		if err != nil {
			t.Fatalf("verify meta[%d] token: %v", i, err)
		}
		if claims.PeriodID != pid || claims.DivisionID != did || claims.PersonID != people[i].ID || claims.Date != wantDates[i] {
			t.Fatalf("claims[%d] = %+v, want date %s", i, claims, wantDates[i])
		}
	}
}
