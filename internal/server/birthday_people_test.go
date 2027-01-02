package server

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/seed"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

type birthdayPeopleLock struct {
	store.Querier // unexpected writes fail the test
	source        string
}

func (l birthdayPeopleLock) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row { return l }
func (l birthdayPeopleLock) Scan(dest ...any) error {
	*dest[0].(*string) = l.source
	*dest[1].(*bool) = false
	return nil
}

type fakeBirthdayRows struct {
	pgx.Rows
	rows [][]any
	idx  int
}

func (f *fakeBirthdayRows) Close()                                       {}
func (f *fakeBirthdayRows) Err() error                                   { return nil }
func (f *fakeBirthdayRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (f *fakeBirthdayRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (f *fakeBirthdayRows) Next() bool {
	if f.idx >= len(f.rows) {
		return false
	}
	f.idx++
	return true
}
func (f *fakeBirthdayRows) Scan(dest ...any) error {
	row := f.rows[f.idx-1]
	for i := range dest {
		switch d := dest[i].(type) {
		case *string:
			*d = row[i].(string)
		case *bool:
			*d = row[i].(bool)
		case *id.ID:
			*d = row[i].(id.ID)
		case *time.Time:
			*d = row[i].(time.Time)
		case **time.Time:
			if row[i] != nil {
				*d = row[i].(*time.Time)
			}
		default:
			return errors.New("unsupported scan dest")
		}
	}
	return nil
}
func (f *fakeBirthdayRows) Values() ([]any, error) { return nil, nil }
func (f *fakeBirthdayRows) RawValues() [][]byte    { return nil }
func (f *fakeBirthdayRows) Conn() *pgx.Conn        { return nil }

type birthdaySyncCheckRecorder struct {
	birthdayPeopleLock
	active []api.BirthdayPerson
	saved  []api.BirthdaySyncCheck
}

func (r *birthdaySyncCheckRecorder) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if !strings.Contains(sql, "from birthday_people") {
		return nil, errors.New("unexpected query: " + sql)
	}
	rows := make([][]any, len(r.active))
	for i, p := range r.active {
		rows[i] = []any{p.Name, p.Cohort, p.MonthDay, p.Phone, p.Officer}
	}
	return &fakeBirthdayRows{rows: rows}, nil
}

func (r *birthdaySyncCheckRecorder) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if !strings.Contains(sql, "update birthday_settings set sync_check=") || strings.Contains(sql, "birthday_people") || strings.Contains(sql, "last_sync") {
		return pgconn.CommandTag{}, errors.New("unexpected write: " + sql)
	}
	check, ok := args[2].(api.BirthdaySyncCheck)
	if !ok {
		return pgconn.CommandTag{}, errors.New("missing BirthdaySyncCheck arg")
	}
	r.saved = append(r.saved, check)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func TestBirthdayPeopleRejectBeforeWriting(t *testing.T) {
	ctx := t.Context()
	pid, did := id.New(), id.New()
	now := time.Date(2026, 11, 2, 7, 10, 0, 0, timeutil.Zone("Asia/Jakarta"))
	p := api.BirthdayPerson{Name: "  Contoh ", Cohort: "2026", MonthDay: "02-29", Phone: "628000000001"}
	if err := validateBirthdayPerson(&p); err != nil || p.Name != "Contoh" {
		t.Fatalf("leap day: %v", err)
	}
	for _, tc := range []struct{ source, action string }{
		{"sheets", "savePerson"}, {"sheets", "deletePerson"}, {"sheets", "promote"},
		{"space", "sync"}, {"space", "checkSync"}, {"space", "promote"}, {"space", "other"},
	} {
		if err := applyBirthdayData(ctx, birthdayPeopleLock{source: tc.source}, pid, did, api.BirthdayAction{Action: tc.action, Person: &p, PersonID: id.New()}, now, nil); err == nil {
			t.Errorf("accepted %s in %s", tc.action, tc.source)
		}
	}
	q := birthdayPeopleLock{source: "sheets"}
	for _, rows := range [][]api.BirthdayPerson{nil, {p, p}, {p, {}}} {
		if err := syncBirthdayPeople(ctx, q, pid, did, rows); err == nil {
			t.Error("accepted invalid sheet")
		}
	}
	err := applyBirthdayData(ctx, q, pid, did, api.BirthdayAction{Action: "sync"}, now, func(context.Context) ([]api.BirthdayPerson, error) { return nil, errors.New("private detail") })
	if err == nil || strings.Contains(err.Error(), "private detail") {
		t.Fatal("reader failure was not sanitized")
	}
	for _, change := range []func(*api.BirthdayPerson){
		func(v *api.BirthdayPerson) { v.Name = " " }, func(v *api.BirthdayPerson) { v.Cohort = "\n" },
		func(v *api.BirthdayPerson) { v.Phone = "0812345678" }, func(v *api.BirthdayPerson) { v.Phone = "6281234a56" },
		func(v *api.BirthdayPerson) { v.MonthDay = "04-31" }, func(v *api.BirthdayPerson) { v.MonthDay = "2-03" },
	} {
		invalid := p
		change(&invalid)
		if err := validateBirthdayPerson(&invalid); err == nil {
			t.Errorf("accepted %+v", invalid)
		}
	}
}

func TestBirthdayDiffPeopleAndNoPhoneLeak(t *testing.T) {
	checkedAt := "2026-11-02T07:10:00+07:00"
	current := []api.BirthdayPerson{
		{Name: "Sama", Cohort: "2025", MonthDay: "01-01", Phone: "628111111111"},
		{Name: "Ubah Nama", Cohort: "2025", MonthDay: "02-02", Phone: "628222222222"},
		{Name: "Ubah Pengurus", Cohort: "2024", MonthDay: "03-03", Phone: "628333333333", Officer: false},
		{Name: "Hapus Satu", Cohort: "2023", MonthDay: "04-04", Phone: "628444444444"},
		{Name: "Hapus Dua", Cohort: "2023", MonthDay: "05-05", Phone: "628555555555"},
	}
	incoming := []api.BirthdayPerson{
		{Name: "Sama", Cohort: "2025", MonthDay: "01-01", Phone: "628111111111"},
		{Name: "Nama Baru", Cohort: "2025", MonthDay: "02-02", Phone: "628222222222"},
		{Name: "Ubah Pengurus", Cohort: "2024", MonthDay: "03-03", Phone: "628333333333", Officer: true},
		{Name: "Tambah Satu", Cohort: "2026", MonthDay: "06-06", Phone: "628666666666"},
		{Name: "Tambah Dua", Cohort: "2026", MonthDay: "07-07", Phone: "628777777777"},
		{Name: "Tambah Tiga", Cohort: "2026", MonthDay: "08-08", Phone: "628888888888"},
	}
	got := diffBirthdayPeople(current, incoming, checkedAt)
	if !got.HasChanges || got.Added != 3 || got.Updated != 2 || got.Removed != 2 || got.CheckedAt != checkedAt || got.Error != "" {
		t.Fatalf("unexpected diff: %+v", got)
	}
	if len(got.Sample) != 5 {
		t.Fatalf("sample len = %d, want 5: %v", len(got.Sample), got.Sample)
	}
	blob, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, phone := range []string{"628111111111", "628222222222", "628333333333", "628444444444", "628555555555", "628666666666", "628777777777", "628888888888", "628"} {
		if strings.Contains(string(blob), phone) {
			t.Fatalf("syncCheck leaked phone %q: %s", phone, blob)
		}
	}
	same := diffBirthdayPeople(current, current, checkedAt)
	if same.HasChanges || same.Added != 0 || same.Updated != 0 || same.Removed != 0 || len(same.Sample) != 0 {
		t.Fatalf("expected no changes, got %+v", same)
	}
}

func TestBirthdayCheckSyncErrorsAndDiffNonDestructive(t *testing.T) {
	ctx := t.Context()
	pid, did := id.New(), id.New()
	now := time.Date(2026, 11, 2, 7, 10, 0, 0, timeutil.Zone("Asia/Jakarta"))
	dup := api.BirthdayPerson{Name: "Duplikat", Cohort: "2026", MonthDay: "02-29", Phone: "628123456789"}

	rec := &birthdaySyncCheckRecorder{
		birthdayPeopleLock: birthdayPeopleLock{source: "sheets"},
		active: []api.BirthdayPerson{
			{Name: "Tetap", Cohort: "2025", MonthDay: "01-01", Phone: "628111111111"},
			{Name: "Lama", Cohort: "2024", MonthDay: "02-02", Phone: "628222222222"},
			{Name: "Dihapus", Cohort: "2023", MonthDay: "03-03", Phone: "628333333333"},
		},
	}
	// Happy-path checkSync: diffs against active birthday_people without mutating birthday_people or last_sync.
	if err := applyBirthdayData(ctx, rec, pid, did, api.BirthdayAction{Action: "checkSync"}, now, func(context.Context) ([]api.BirthdayPerson, error) {
		return []api.BirthdayPerson{
			{Name: "Tetap", Cohort: "2025", MonthDay: "01-01", Phone: "628111111111"},
			{Name: "Diubah", Cohort: "2024", MonthDay: "02-02", Phone: "628222222222"},
			{Name: "Baru", Cohort: "2026", MonthDay: "04-04", Phone: "628444444444"},
		}, nil
	}); err != nil {
		t.Fatalf("checkSync happy path failed: %v", err)
	}
	if len(rec.saved) != 1 || !rec.saved[0].HasChanges || rec.saved[0].Added != 1 || rec.saved[0].Updated != 1 || rec.saved[0].Removed != 1 || rec.saved[0].Error != "" {
		t.Fatalf("unexpected diff saved: %+v", rec.saved)
	}
	for _, s := range rec.saved[0].Sample {
		if strings.Contains(s, "628") {
			t.Fatalf("sample leaked phone: %v", rec.saved[0].Sample)
		}
	}

	if err := applyBirthdayData(ctx, rec, pid, did, api.BirthdayAction{Action: "checkSync"}, now, func(context.Context) ([]api.BirthdayPerson, error) {
		return nil, errors.New("secret-upstream-token")
	}); err != nil {
		t.Fatalf("checkSync reader failure returned error instead of recording SyncCheck.Error: %v", err)
	}
	if len(rec.saved) != 2 || rec.saved[1].Error == "" || rec.saved[1].HasChanges || strings.Contains(rec.saved[1].Error, "secret-upstream-token") {
		t.Fatalf("unexpected reader error check: %+v", rec.saved[1])
	}

	if err := applyBirthdayData(ctx, rec, pid, did, api.BirthdayAction{Action: "checkSync"}, now, func(context.Context) ([]api.BirthdayPerson, error) {
		return []api.BirthdayPerson{dup, dup}, nil
	}); err != nil {
		t.Fatalf("checkSync duplicate phone returned error instead of recording SyncCheck.Error: %v", err)
	}
	if len(rec.saved) != 3 || !strings.Contains(rec.saved[2].Error, "ganda") || rec.saved[2].HasChanges || strings.Contains(rec.saved[2].Error, dup.Phone) {
		t.Fatalf("unexpected duplicate error check: %+v", rec.saved[2])
	}

	if err := applyBirthdayData(ctx, rec, pid, did, api.BirthdayAction{Action: "checkSync"}, now, func(context.Context) ([]api.BirthdayPerson, error) {
		return nil, nil
	}); err != nil {
		t.Fatalf("checkSync empty sheet returned error: %v", err)
	}
	if len(rec.saved) != 4 || !strings.Contains(rec.saved[3].Error, "kosong") || rec.saved[3].HasChanges {
		t.Fatalf("unexpected empty error check: %+v", rec.saved[3])
	}
}

func TestBirthdayPeopleTransition(t *testing.T) {
	ctx := t.Context()
	st := testDB(t)
	if _, err := seed.Run(ctx, st, seed.Options{AdminEmail: adminEmail, AdminPassword: adminPassword}); err != nil {
		t.Fatal(err)
	}
	var pid, did id.ID
	if err := st.DB().QueryRow(ctx, `select period_id,division_id from period_divisions limit 1`).Scan(&pid, &did); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(ctx, `insert into birthday_settings(period_id,division_id,settings)
 values($1,$2,'{"source":"sheets","time":"07:10"}')`, pid, did); err != nil {
		t.Fatal(err)
	}
	a := api.BirthdayPerson{Name: "Satu", Cohort: "2026", MonthDay: "02-29", Phone: "628000000001"}
	b := api.BirthdayPerson{Name: "Dua", Cohort: "2025", MonthDay: "03-01", Phone: "628000000002"}
	c := api.BirthdayPerson{Name: "Tiga", Cohort: "2026", MonthDay: "04-10", Phone: "628000000009"}
	sheet := []api.BirthdayPerson{a, b}
	now := time.Date(2026, 11, 2, 7, 10, 0, 0, timeutil.Zone("Asia/Jakarta"))
	run := func(action api.BirthdayAction) error {
		return st.Tx(ctx, func(q store.Querier) error {
			return applyBirthdayData(ctx, q, pid, did, action, now, func(context.Context) ([]api.BirthdayPerson, error) { return slices.Clone(sheet), nil })
		})
	}
	must := func(action api.BirthdayAction) {
		t.Helper()
		if err := run(action); err != nil {
			t.Fatal(action.Action, err)
		}
	}
	readSyncCheck := func() (*api.BirthdaySyncCheck, *time.Time) {
		t.Helper()
		var raw []byte
		var lastSync *time.Time
		if err := st.DB().QueryRow(ctx, `select sync_check,last_sync from birthday_settings where period_id=$1 and division_id=$2`, pid, did).Scan(&raw, &lastSync); err != nil {
			t.Fatal(err)
		}
		if len(raw) == 0 {
			return nil, lastSync
		}
		var out api.BirthdaySyncCheck
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return &out, lastSync
	}
	lookup := func(p api.BirthdayPerson, active bool) id.ID {
		t.Helper()
		var key id.ID
		if err := st.DB().QueryRow(ctx, `select id from birthday_people where period_id=$1 and division_id=$2
  and phone=$3 and active=$4 and name=$5 and officer=$6`, pid, did, p.Phone, active, p.Name, p.Officer).Scan(&key); err != nil {
			t.Fatal(err)
		}
		return key
	}
	syncAction := api.BirthdayAction{Action: "sync"}
	must(syncAction)
	original := lookup(a, true)
	checkAfterSync, lastSync1 := readSyncCheck()
	if checkAfterSync == nil || checkAfterSync.HasChanges || checkAfterSync.Error != "" || checkAfterSync.CheckedAt == "" || lastSync1 == nil {
		t.Fatalf("sync did not reset sync_check: %+v, lastSync=%v", checkAfterSync, lastSync1)
	}

	// Non-destructive checkSync: detects add/update/remove without modifying birthday_people or last_sync.
	now = now.Add(time.Hour)
	aUpdated := a
	aUpdated.Name = "Satu Ubah"
	sheet = []api.BirthdayPerson{aUpdated, c}
	must(api.BirthdayAction{Action: "checkSync"})
	diffCheck, lastSync2 := readSyncCheck()
	if diffCheck == nil || !diffCheck.HasChanges || diffCheck.Added != 1 || diffCheck.Updated != 1 || diffCheck.Removed != 1 || diffCheck.Error != "" {
		t.Fatalf("unexpected diff check: %+v", diffCheck)
	}
	for _, s := range diffCheck.Sample {
		if strings.Contains(s, "628") {
			t.Fatalf("sample leaked phone: %v", diffCheck.Sample)
		}
	}
	if lastSync2 == nil || !lastSync2.Equal(*lastSync1) {
		t.Fatalf("checkSync modified last_sync: %v vs %v", lastSync2, lastSync1)
	}
	// Original Space data is untouched.
	if lookup(a, true) != original || lookup(b, true) == id.Nil {
		t.Fatal("checkSync mutated birthday_people")
	}

	// Invalid sheet on checkSync records Error without harming birthday_people.
	sheet = []api.BirthdayPerson{a, a}
	must(api.BirthdayAction{Action: "checkSync"})
	errCheck, lastSync3 := readSyncCheck()
	if errCheck == nil || errCheck.Error == "" || errCheck.HasChanges || !lastSync3.Equal(*lastSync1) {
		t.Fatalf("expected error in sync_check without touching last_sync: %+v", errCheck)
	}
	if lookup(a, true) != original {
		t.Fatal("failed checkSync mutated birthday_people")
	}

	// Regular sync applies changes and clears sync_check.
	sheet = []api.BirthdayPerson{b}
	must(syncAction)
	lookup(a, false)
	clearedCheck, _ := readSyncCheck()
	if clearedCheck == nil || clearedCheck.HasChanges || clearedCheck.Error != "" || clearedCheck.Added != 0 || clearedCheck.Updated != 0 || clearedCheck.Removed != 0 || len(clearedCheck.Sample) != 0 {
		t.Fatalf("sync did not clear sync_check: %+v", clearedCheck)
	}

	a.Name, a.Officer = "Baru", true
	sheet = append(sheet, a)
	must(syncAction)
	if lookup(a, true) != original {
		t.Fatal("lost identity after reactivation")
	}
	must(api.BirthdayAction{Action: "promote"})
	promotedCheck, _ := readSyncCheck()
	if promotedCheck != nil {
		t.Fatalf("promote did not clear sync_check to NULL: %+v", promotedCheck)
	}
	if run(syncAction) == nil || run(api.BirthdayAction{Action: "checkSync"}) == nil {
		t.Fatal("sync/checkSync after promotion")
	}
	a.ID = original
	a.Phone = b.Phone
	save := api.BirthdayAction{Action: "savePerson", Person: &a}
	if err := run(save); err == nil || !strings.Contains(err.Error(), api.CodeConflict) {
		t.Fatalf("duplicate: %v", err)
	}
	a.Phone = "628000000003"
	must(save)
	must(api.BirthdayAction{Action: "deletePerson", PersonID: original})
	if lookup(a, false) != original || !errors.Is(run(save), errNotFound) {
		t.Fatal("lost or editable archive")
	}
	a.ID = id.Nil
	must(save)
	if lookup(a, true) == original {
		t.Fatal("reused deleted identity")
	}
}
