package server

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/seed"
	"github.com/himasifunej/himasif-space/internal/store"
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

func TestBirthdayPeopleRejectBeforeWriting(t *testing.T) {
	ctx := t.Context()
	pid, did := id.New(), id.New()
	p := api.BirthdayPerson{Name: "  Contoh ", Cohort: "2026", MonthDay: "02-29", Phone: "628000000001"}
	if err := validateBirthdayPerson(&p); err != nil || p.Name != "Contoh" {
		t.Fatalf("leap day: %v", err)
	}
	for _, tc := range []struct{ source, action string }{
		{"sheets", "savePerson"}, {"sheets", "deletePerson"}, {"sheets", "promote"},
		{"space", "sync"}, {"space", "promote"}, {"space", "other"},
	} {
		if err := applyBirthdayData(ctx, birthdayPeopleLock{source: tc.source}, pid, did, api.BirthdayAction{Action: tc.action, Person: &p, PersonID: id.New()}, nil); err == nil {
			t.Errorf("accepted %s in %s", tc.action, tc.source)
		}
	}
	q := birthdayPeopleLock{source: "sheets"}
	for _, rows := range [][]api.BirthdayPerson{nil, {p, p}, {p, {}}} {
		if err := syncBirthdayPeople(ctx, q, pid, did, rows); err == nil {
			t.Error("accepted invalid sheet")
		}
	}
	err := applyBirthdayData(ctx, q, pid, did, api.BirthdayAction{Action: "sync"}, func(context.Context) ([]api.BirthdayPerson, error) { return nil, errors.New("private detail") })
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
	sheet := []api.BirthdayPerson{a, b}
	run := func(action api.BirthdayAction) error {
		return st.Tx(ctx, func(q store.Querier) error {
			return applyBirthdayData(ctx, q, pid, did, action, func(context.Context) ([]api.BirthdayPerson, error) { return slices.Clone(sheet), nil })
		})
	}
	must := func(action api.BirthdayAction) {
		t.Helper()
		if err := run(action); err != nil {
			t.Fatal(action.Action, err)
		}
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
	sheet = []api.BirthdayPerson{b}
	must(syncAction)
	lookup(a, false)
	a.Name, a.Officer = "Baru", true
	sheet = append(sheet, a)
	must(syncAction)
	if lookup(a, true) != original {
		t.Fatal("lost identity after reactivation")
	}
	must(api.BirthdayAction{Action: "promote"})
	if run(syncAction) == nil {
		t.Fatal("sync after promotion")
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
