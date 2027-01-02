package server

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

func bdayWIB(y int, mo time.Month, d, hh, mm int) time.Time {
	return time.Date(y, mo, d, hh, mm, 0, 0, timeutil.Zone("Asia/Jakarta"))
}

func birthdayTargetFor(settings api.BirthdaySettings) birthdayTarget {
	return birthdayTarget{Period: id.New(), Division: id.New(), Connection: id.New(), Group: id.New(), JID: "120363000000000000@g.us", Settings: settings}
}

func birthdayDailyKey(b birthdayTarget, day string) string {
	return "birthday:" + b.Period.String() + ":" + b.Division.String() + ":" + day
}

func TestBirthdaySlotBoundaries(t *testing.T) {
	enabled := func() api.BirthdaySettings {
		return api.BirthdaySettings{Enabled: true, Time: "07:10", FollowUp: "16:00", Source: "space"}
	}
	today := "2026-12-31"

	for _, tc := range []struct {
		name     string
		settings func() api.BirthdaySettings
		at       time.Time
		want     string // "" means no slot; otherwise suffix relative to birthdayDailyKey
		follow   bool
	}{
		{"disabled", func() api.BirthdaySettings { c := enabled(); c.Enabled = false; return c }, bdayWIB(2026, 12, 31, 7, 10), "", false},
		{"invalid time", func() api.BirthdaySettings { c := enabled(); c.Time = "24:00"; return c }, bdayWIB(2026, 12, 31, 7, 10), "", false},
		{"blank time", func() api.BirthdaySettings { c := enabled(); c.Time = ""; return c }, bdayWIB(2026, 12, 31, 7, 10), "", false},
		{"midnight before time", enabled, bdayWIB(2026, 12, 31, 0, 0), "", false},
		{"one minute before", enabled, bdayWIB(2026, 12, 31, 7, 9), "", false},
		{"at daily time", enabled, bdayWIB(2026, 12, 31, 7, 10), ":daily", false},
		{"seconds ignored", enabled, time.Date(2026, 12, 31, 7, 10, 59, 0, timeutil.Zone("Asia/Jakarta")), ":daily", false},
		{"just before follow up", enabled, bdayWIB(2026, 12, 31, 15, 59), ":daily", false},
		{"at follow up", enabled, bdayWIB(2026, 12, 31, 16, 0), ":followup", true},
		{"end of day", enabled, bdayWIB(2026, 12, 31, 23, 59), ":followup", true},
		{"no follow up", func() api.BirthdaySettings { c := enabled(); c.FollowUp = ""; return c }, bdayWIB(2026, 12, 31, 23, 59), ":daily", false},
		{"follow up invalid", func() api.BirthdaySettings { c := enabled(); c.FollowUp = "16:60"; return c }, bdayWIB(2026, 12, 31, 23, 59), ":daily", false},
		{"follow up equals daily", func() api.BirthdaySettings { c := enabled(); c.FollowUp = "07:10"; return c }, bdayWIB(2026, 12, 31, 23, 59), ":daily", false},
		{"follow up before daily", func() api.BirthdaySettings { c := enabled(); c.FollowUp = "07:00"; return c }, bdayWIB(2026, 12, 31, 23, 59), ":daily", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := birthdayTargetFor(tc.settings())
			want := ""
			if tc.want != "" {
				want = birthdayDailyKey(b, today) + tc.want
			}
			key, follow := b.slot(tc.at)
			if key != want || follow != tc.follow {
				t.Fatalf("got (%q,%v), want (%q,%v)", key, follow, want, tc.follow)
			}
		})
	}
}

func TestBirthdaySlotIdentityStablePerDay(t *testing.T) {
	cfg := api.BirthdaySettings{Enabled: true, Time: "07:10", FollowUp: "16:00", Source: "space"}
	b := birthdayTargetFor(cfg)
	today := bdayWIB(2026, 12, 31, 7, 10)

	key1, _ := b.slot(today)
	key2, _ := b.slot(today.Add(3 * time.Hour))
	if key1 != key2 {
		t.Fatalf("daily key changed within the same day: %q vs %q", key1, key2)
	}
	keyTomorrow, _ := b.slot(today.AddDate(0, 0, 1))
	if keyTomorrow == key1 {
		t.Fatal("next day reused the previous slot key")
	}

	// Changing only the group/JID or connection does not create a second key.
	other := b
	other.JID = "120363000000000001@g.us"
	other.Group, other.Connection = id.New(), id.New()
	if k, _ := other.slot(today); k != key1 {
		t.Fatalf("group change altered slot key: %q vs %q", k, key1)
	}

	followKey, _ := b.slot(bdayWIB(2026, 12, 31, 16, 0))
	if followKey != birthdayDailyKey(b, "2026-12-31")+":followup" {
		t.Fatalf("follow-up key unexpected: %q", followKey)
	}
}

func TestBirthdaySnapshotSensitivity(t *testing.T) {
	cfg := api.BirthdaySettings{Enabled: true, Time: "07:10", FollowUp: "16:00", Source: "space"}
	b := birthdayTargetFor(cfg)
	key := birthdayDailyKey(b, "2026-12-31") + ":daily"
	people := []api.BirthdayPerson{{ID: id.New(), Name: "Contoh", Cohort: "2026", MonthDay: "12-31", Phone: "628000000001"}}

	base := b.snapshot(key, people)
	if base != b.snapshot(key, people) {
		t.Fatal("snapshot is not deterministic")
	}
	if base == b.snapshot(key+":followup", people) {
		t.Fatal("follow-up slot shares the daily snapshot")
	}
	if base == b.snapshot(key, []api.BirthdayPerson{{ID: people[0].ID, Name: "Lain", Cohort: "2026", MonthDay: "12-31", Phone: "628000000001"}}) {
		t.Fatal("different person does not change the snapshot")
	}
	if base == b.snapshot(key, nil) {
		t.Fatal("empty roster shares the populated snapshot")
	}
	changed := b
	changed.JID = "120363000000000001@g.us"
	if base == changed.snapshot(key, people) {
		t.Fatal("group remap does not change the snapshot")
	}
	changed = b
	changed.Settings.Time = "07:11"
	if base == changed.snapshot(key, people) {
		t.Fatal("settings edit does not change the snapshot")
	}
	changed = b
	changed.Settings.AutoSync = true
	if base == changed.snapshot(key, people) {
		t.Fatal("autoSync edit does not change the snapshot")
	}
}

func setupBirthdaySchedulerOrg(t *testing.T, autoSync bool) (*reflOrg, id.ID, id.ID) {
	t.Helper()
	o := newReflOrg(t)
	ctx := t.Context()
	pid, did := o.period.ID, o.div["kader"].ID
	_, acc := o.join(o.kaderKadiv, pid, "kader", "wa-sched@himasif.test", "Sched Uji")
	cid := id.New()
	if _, err := o.st.DB().Exec(ctx, `insert into wa_connections(id,period_id,division_id,display_name,enabled,status,created_by,updated_at) values($1,$2,$3,'Uji',true,'connected',$4,now())`, cid, pid, did, acc.User.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := o.st.DB().Exec(ctx, `insert into wa_groups(id,connection_id,space_id,jid,name,period_id) select $1,$2,id,'12345@g.us','Uji',$3 from spaces where period_id=$3 and code='division-kader'`, id.New(), cid, pid); err != nil {
		t.Fatal(err)
	}
	cfg := api.BirthdaySettings{
		Enabled:   true,
		Tomorrow:  true,
		Empty:     true,
		AutoSync:  autoSync,
		Time:      "07:10",
		FollowUp:  "16:00",
		Letter:    "Halo {nama}",
		GroupText: "Ultah:\n{daftar}",
		Source:    "sheets",
	}
	if _, err := o.st.DB().Exec(ctx, `insert into birthday_settings(period_id,division_id,settings) values($1,$2,$3) on conflict(period_id,division_id) do update set settings=excluded.settings`, pid, did, cfg); err != nil {
		t.Fatal(err)
	}
	return o, pid, did
}

func TestBirthdaySchedulerAutoSyncFalse(t *testing.T) {
	o, pid, did := setupBirthdaySchedulerOrg(t, false)
	ctx := t.Context()
	t.Setenv("SPACE_BIRTHDAY_SEND", "1")

	origRead, origShort := birthdayReadSheet, BirthdayShortLink
	defer func() {
		birthdayReadSheet = origRead
		BirthdayShortLink = origShort
	}()

	// Seed Space with person A (birthday on reflNow = 11-02 and next day 11-03).
	yesterday := reflNow.AddDate(0, 0, -1)
	personA := api.BirthdayPerson{Name: "Space Stabil", Cohort: "2025", MonthDay: "11-02", Phone: "628111111111"}
	personNext := api.BirthdayPerson{Name: "Space Besok", Cohort: "2025", MonthDay: "11-03", Phone: "628111111119"}
	if err := o.st.Tx(ctx, func(q store.Querier) error {
		return syncBirthdayPeopleAt(ctx, q, pid, did, []api.BirthdayPerson{personA, personNext}, yesterday)
	}); err != nil {
		t.Fatal(err)
	}
	var initialLastSync time.Time
	if err := o.st.DB().QueryRow(ctx, `select last_sync from birthday_settings where period_id=$1 and division_id=$2`, pid, did).Scan(&initialLastSync); err != nil {
		t.Fatal(err)
	}

	// Sheets now has different data (personA removed, personB added).
	sheetCalls := 0
	var sheetErr error
	sheetData := []api.BirthdayPerson{
		personNext,
		{Name: "Sheets Baru", Cohort: "2026", MonthDay: "11-02", Phone: "628222222222"},
	}
	birthdayReadSheet = func(context.Context) ([]api.BirthdayPerson, error) {
		sheetCalls++
		if sheetErr != nil {
			return nil, sheetErr
		}
		return slices.Clone(sheetData), nil
	}
	var linkedPhones []string
	BirthdayShortLink = func(_ context.Context, phone, _ string) (string, error) {
		linkedPhones = append(linkedPhones, phone)
		return "https://himasif.id/u/0123456789abcdef0123456789abcdef", nil
	}

	if err := o.srv.runBirthdayReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if sheetCalls != 1 {
		t.Fatalf("sheetCalls = %d, want 1", sheetCalls)
	}
	// Space birthday_people must NOT be overwritten and last_sync must NOT change.
	var names []string
	rows, err := o.st.DB().Query(ctx, `select name from birthday_people where period_id=$1 and division_id=$2 and active order by name`, pid, did)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	if !slices.Equal(names, []string{"Space Besok", "Space Stabil"}) {
		t.Fatalf("AutoSync=false overwrote birthday_people: %v", names)
	}
	var lastSyncAfter time.Time
	var syncCheckRaw []byte
	if err := o.st.DB().QueryRow(ctx, `select last_sync,sync_check from birthday_settings where period_id=$1 and division_id=$2`, pid, did).Scan(&lastSyncAfter, &syncCheckRaw); err != nil {
		t.Fatal(err)
	}
	if !lastSyncAfter.Equal(initialLastSync) {
		t.Fatalf("AutoSync=false changed last_sync: %v vs %v", lastSyncAfter, initialLastSync)
	}
	var sc api.BirthdaySyncCheck
	if err := json.Unmarshal(syncCheckRaw, &sc); err != nil {
		t.Fatal(err)
	}
	if !sc.HasChanges || sc.Added != 1 || sc.Removed != 1 || sc.Error != "" {
		t.Fatalf("unexpected sync_check: %+v", sc)
	}
	for _, s := range sc.Sample {
		if strings.Contains(s, "628") {
			t.Fatalf("sync_check sample leaked phone: %v", sc.Sample)
		}
	}
	// Reminder used Space data (personA + personNext), never Sheets Baru.
	if slices.Contains(linkedPhones, "628222222222") || !slices.Contains(linkedPhones, personA.Phone) {
		t.Fatalf("reminder used wrong roster: %v", linkedPhones)
	}

	// Follow-up slot on the same day must NOT call Sheets again.
	o.setNow(reflNow.Add(7 * time.Hour))
	if err := o.srv.runBirthdayReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if sheetCalls != 1 {
		t.Fatalf("same-day follow-up re-checked Sheets: sheetCalls=%d", sheetCalls)
	}

	// Next day with Sheets down: check records error, but reminder delivery is NOT blocked!
	o.setNow(reflNow.AddDate(0, 0, 1))
	sheetErr = errors.New("sheets outage")
	if err := o.srv.runBirthdayReminders(ctx); err != nil {
		t.Fatalf("AutoSync=false blocked reminder on Sheets outage: %v", err)
	}
	if sheetCalls != 2 {
		t.Fatalf("expected next-day check, sheetCalls=%d", sheetCalls)
	}
	if err := o.st.DB().QueryRow(ctx, `select sync_check from birthday_settings where period_id=$1 and division_id=$2`, pid, did).Scan(&syncCheckRaw); err != nil {
		t.Fatal(err)
	}
	sc = api.BirthdaySyncCheck{}
	if err := json.Unmarshal(syncCheckRaw, &sc); err != nil {
		t.Fatal(err)
	}
	if sc.Error == "" || sc.HasChanges {
		t.Fatalf("expected recorded checkSync error: %+v", sc)
	}
	var outboxCount int
	if err := o.st.DB().QueryRow(ctx, `select count(*) from wa_outbox where source_kind='birthday' and event_key like $1`, "%:2026-11-03:daily").Scan(&outboxCount); err != nil {
		t.Fatal(err)
	}
	if outboxCount != 1 {
		t.Fatalf("expected next-day reminder despite Sheets error, got %d", outboxCount)
	}
}

func TestBirthdaySchedulerAutoSyncTrue(t *testing.T) {
	o, pid, did := setupBirthdaySchedulerOrg(t, true)
	ctx := t.Context()
	t.Setenv("SPACE_BIRTHDAY_SEND", "1")

	origRead, origShort := birthdayReadSheet, BirthdayShortLink
	defer func() {
		birthdayReadSheet = origRead
		BirthdayShortLink = origShort
	}()

	yesterday := reflNow.AddDate(0, 0, -1)
	if err := o.st.Tx(ctx, func(q store.Querier) error {
		return syncBirthdayPeopleAt(ctx, q, pid, did, []api.BirthdayPerson{{Name: "Data Lama", Cohort: "2025", MonthDay: "11-02", Phone: "628111111111"}}, yesterday)
	}); err != nil {
		t.Fatal(err)
	}

	// 1. When Sheets fails under AutoSync=true, scheduler fails safe and queues nothing.
	birthdayReadSheet = func(context.Context) ([]api.BirthdayPerson, error) {
		return nil, errors.New("sheets down")
	}
	var linkedPhones []string
	BirthdayShortLink = func(_ context.Context, phone, _ string) (string, error) {
		linkedPhones = append(linkedPhones, phone)
		return "https://himasif.id/u/0123456789abcdef0123456789abcdef", nil
	}
	if err := o.srv.runBirthdayReminders(ctx); err == nil {
		t.Fatal("AutoSync=true did not fail safe on Sheets error")
	}
	if len(linkedPhones) != 0 {
		t.Fatalf("AutoSync=true sent stale data on Sheets error: %v", linkedPhones)
	}

	// 2. When Sheets succeeds under AutoSync=true, scheduler syncs data and sends updated roster.
	birthdayReadSheet = func(context.Context) ([]api.BirthdayPerson, error) {
		return []api.BirthdayPerson{{Name: "Data Terbaru", Cohort: "2026", MonthDay: "11-02", Phone: "628333333333"}}, nil
	}
	if err := o.srv.runBirthdayReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(linkedPhones, []string{"628333333333"}) {
		t.Fatalf("AutoSync=true did not send synced roster: %v", linkedPhones)
	}
	var syncCheckRaw []byte
	if err := o.st.DB().QueryRow(ctx, `select sync_check from birthday_settings where period_id=$1 and division_id=$2`, pid, did).Scan(&syncCheckRaw); err != nil {
		t.Fatal(err)
	}
	var sc api.BirthdaySyncCheck
	if err := json.Unmarshal(syncCheckRaw, &sc); err != nil {
		t.Fatal(err)
	}
	if sc.HasChanges || sc.Error != "" || sc.CheckedAt == "" {
		t.Fatalf("AutoSync=true did not reset sync_check: %+v", sc)
	}
}
