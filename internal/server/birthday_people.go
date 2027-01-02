package server

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/birthday"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// Set once at startup; tests may override to avoid hitting Google Sheets.
var birthdayReadSheet = birthday.ReadSheet

// The caller authorizes the action and creates the settings row in this transaction.
func birthdayDataAction(ctx context.Context, q store.Querier, pid, did id.ID, action api.BirthdayAction, now time.Time) error {
	return applyBirthdayData(ctx, q, pid, did, action, now, birthdayReadSheet)
}

func applyBirthdayData(ctx context.Context, q store.Querier, pid, did id.ID, a api.BirthdayAction, now time.Time, read func(context.Context) ([]api.BirthdayPerson, error)) error {
	var source string
	var synced bool
	err := q.QueryRow(ctx, `select coalesce(settings->>'source','sheets'),last_sync is not null
 from birthday_settings where period_id=$1 and division_id=$2 for update`, pid, did).Scan(&source, &synced)
	if err != nil {
		return err
	}
	switch a.Action {
	case "sync", "checkSync", "promote":
		if source != "sheets" {
			return conflict("Sumber data ulang tahun sudah beralih ke Space.")
		}
		if a.Action == "promote" {
			if !synced {
				return conflict("Sinkronkan data ulang tahun terlebih dahulu.")
			}
			tag, err := q.Exec(ctx, `update birthday_settings
    set settings=jsonb_set(jsonb_set(settings,'{source}','"space"'),'{autoSync}','false'),
        sync_check=null
    where period_id=$1 and division_id=$2 and exists (
     select 1 from birthday_people where period_id=$1 and division_id=$2 and active)`, pid, did)
			if err == nil && tag.RowsAffected() == 0 {
				return conflict("Belum ada data ulang tahun aktif.")
			}
			return err
		}
		if a.Action == "checkSync" {
			return checkBirthdaySync(ctx, q, pid, did, now, read)
		}
		people, err := read(ctx)
		if err != nil {
			return fail(http.StatusServiceUnavailable, api.CodeUnavailable, "Google Sheets tidak dapat dibaca. Coba lagi nanti.")
		}
		return syncBirthdayPeopleAt(ctx, q, pid, did, people, now)
	case "savePerson", "deletePerson":
		if source != "space" {
			return conflict("Alihkan sumber data ke Space sebelum menyunting daftar ulang tahun.")
		}
		return editBirthdayPerson(ctx, q, pid, did, a)
	default:
		return badRequest("Aksi data ulang tahun tidak dikenal.")
	}
}

var birthdayPhonePattern = regexp.MustCompile(`^62[1-9][0-9]{7,12}$`)

func validateBirthdayPerson(p *api.BirthdayPerson) error {
	p.Name = strings.TrimSpace(p.Name)
	p.Cohort = strings.TrimSpace(p.Cohort)
	p.MonthDay = strings.TrimSpace(p.MonthDay)
	p.Phone = strings.TrimSpace(p.Phone)
	for _, s := range []string{p.Name, p.Cohort} {
		if s == "" || !utf8.ValidString(s) || strings.IndexFunc(s, unicode.IsControl) >= 0 {
			return badRequest("Isi nama dan angkatan dalam satu baris.")
		}
	}
	if !birthdayPhonePattern.MatchString(p.Phone) {
		return badRequest("Gunakan 10–15 digit nomor WhatsApp diawali 62 tanpa nol setelahnya.")
	}
	// A leap year admits February 29 without accepting impossible dates.
	if _, err := time.Parse("2006-01-02", "2000-"+p.MonthDay); err != nil {
		return badRequest("Gunakan tanggal lahir yang valid dalam format MM-DD.")
	}
	return nil
}

func validateBirthdaySheet(people []api.BirthdayPerson) ([]api.BirthdayPerson, error) {
	if len(people) == 0 {
		return nil, badRequest("Daftar ulang tahun di Google Sheets kosong.")
	}
	out := slices.Clone(people)
	seen := make(map[string]bool, len(out))
	for i := range out {
		p := &out[i]
		if err := validateBirthdayPerson(p); err != nil {
			return nil, err
		}
		if seen[p.Phone] {
			return nil, badRequest("Ada nomor WhatsApp ganda di Google Sheets.")
		}
		seen[p.Phone] = true
		// Sheet rows carry no trusted identities or confirmations.
		p.ID = id.Nil
		p.OpenedAt, p.ConfirmedAt, p.ConfirmedBy = "", "", ""
	}
	return out, nil
}

func syncBirthdayPeople(ctx context.Context, q store.Querier, pid, did id.ID, people []api.BirthdayPerson) error {
	return syncBirthdayPeopleAt(ctx, q, pid, did, people, time.Now())
}

func syncBirthdayPeopleAt(ctx context.Context, q store.Querier, pid, did id.ID, people []api.BirthdayPerson, now time.Time) error {
	validated, err := validateBirthdaySheet(people)
	if err != nil {
		return err
	}
	phones := make([]string, len(validated))
	for i := range validated {
		validated[i].ID = id.New()
		phones[i] = validated[i].Phone
	}
	// Until promotion there is one identity per phone, including archived rows.
	_, err = q.Exec(ctx, `insert into birthday_people(period_id,division_id,id,name,cohort,month_day,phone,officer)
 select $1,$2,coalesce(old.id,p.id),p.name,p.cohort,p."monthDay",p.phone,p.officer
 from jsonb_to_recordset($3::jsonb) as p(id uuid,name text,cohort text,"monthDay" text,phone text,officer boolean)
 left join birthday_people old on old.period_id=$1 and old.division_id=$2 and old.phone=p.phone
 on conflict(period_id,division_id,id) do update set name=excluded.name,cohort=excluded.cohort,
 month_day=excluded.month_day,officer=excluded.officer,active=true`, pid, did, validated)
	if err != nil {
		return err
	}
	if _, err = q.Exec(ctx, `update birthday_people set active=false
 where period_id=$1 and division_id=$2 and active and phone<>all($3::text[])`, pid, did, phones); err != nil {
		return err
	}
	if now.IsZero() {
		now = time.Now()
	}
	checked := api.BirthdaySyncCheck{
		CheckedAt:  birthdayTimestamp(&now),
		HasChanges: false,
	}
	_, err = q.Exec(ctx, `update birthday_settings set last_sync=$3, sync_check=$4 where period_id=$1 and division_id=$2`, pid, did, now.UTC(), checked)
	return err
}

const maxSyncCheckSample = 5

func syncCheckErrorMessage(err error) string {
	var appErr *apiError
	if errors.As(err, &appErr) && appErr.message != "" {
		return appErr.message
	}
	return "Google Sheets tidak dapat dibaca. Coba lagi nanti."
}

func checkBirthdaySync(ctx context.Context, q store.Querier, pid, did id.ID, now time.Time, read func(context.Context) ([]api.BirthdayPerson, error)) error {
	if now.IsZero() {
		now = time.Now()
	}
	checkedAt := birthdayTimestamp(&now)
	save := func(res api.BirthdaySyncCheck) error {
		_, err := q.Exec(ctx, `update birthday_settings set sync_check=$3 where period_id=$1 and division_id=$2`, pid, did, res)
		return err
	}
	people, err := read(ctx)
	if err != nil {
		return save(api.BirthdaySyncCheck{CheckedAt: checkedAt, Error: "Google Sheets tidak dapat dibaca. Coba lagi nanti."})
	}
	incoming, err := validateBirthdaySheet(people)
	if err != nil {
		return save(api.BirthdaySyncCheck{CheckedAt: checkedAt, Error: syncCheckErrorMessage(err)})
	}
	rows, err := q.Query(ctx, `select name,cohort,month_day,phone,officer
 from birthday_people where period_id=$1 and division_id=$2 and active`, pid, did)
	if err != nil {
		return err
	}
	current, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (api.BirthdayPerson, error) {
		var p api.BirthdayPerson
		err := r.Scan(&p.Name, &p.Cohort, &p.MonthDay, &p.Phone, &p.Officer)
		return p, err
	})
	if err != nil {
		return err
	}
	return save(diffBirthdayPeople(current, incoming, checkedAt))
}

func diffBirthdayPeople(current, incoming []api.BirthdayPerson, checkedAt string) api.BirthdaySyncCheck {
	curByPhone := make(map[string]api.BirthdayPerson, len(current))
	for _, p := range current {
		curByPhone[p.Phone] = p
	}
	inByPhone := make(map[string]api.BirthdayPerson, len(incoming))
	var added, updated, removed []api.BirthdayPerson
	for _, p := range incoming {
		inByPhone[p.Phone] = p
		old, ok := curByPhone[p.Phone]
		if !ok {
			added = append(added, p)
			continue
		}
		if old.Name != p.Name || old.Cohort != p.Cohort || old.MonthDay != p.MonthDay || old.Officer != p.Officer {
			updated = append(updated, p)
		}
	}
	for _, p := range current {
		if _, ok := inByPhone[p.Phone]; !ok {
			removed = append(removed, p)
		}
	}
	sortPeople := func(list []api.BirthdayPerson) {
		slices.SortFunc(list, func(a, b api.BirthdayPerson) int {
			if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
				return c
			}
			if c := strings.Compare(a.Name, b.Name); c != 0 {
				return c
			}
			if c := strings.Compare(a.Cohort, b.Cohort); c != 0 {
				return c
			}
			return strings.Compare(a.MonthDay, b.MonthDay)
		})
	}
	sortPeople(added)
	sortPeople(updated)
	sortPeople(removed)

	var sample []string
	push := func(s string) {
		if len(sample) < maxSyncCheckSample {
			sample = append(sample, s)
		}
	}
	for _, p := range added {
		label := "+ " + p.Name
		if p.Cohort != "" {
			label += " (" + p.Cohort + ")"
		}
		push(label)
	}
	for _, p := range updated {
		push("~ " + p.Name)
	}
	for _, p := range removed {
		push("- " + p.Name)
	}
	return api.BirthdaySyncCheck{
		CheckedAt:  checkedAt,
		HasChanges: len(added) > 0 || len(updated) > 0 || len(removed) > 0,
		Added:      len(added),
		Updated:    len(updated),
		Removed:    len(removed),
		Sample:     sample,
	}
}

func editBirthdayPerson(ctx context.Context, q store.Querier, pid, did id.ID, a api.BirthdayAction) error {
	var tag pgconn.CommandTag
	var err error
	if a.Action == "deletePerson" {
		if a.PersonID == id.Nil {
			return badRequest("Pilih orang yang akan dihapus.")
		}
		tag, err = q.Exec(ctx, `update birthday_people set active=false
   where period_id=$1 and division_id=$2 and id=$3 and active`, pid, did, a.PersonID)
	} else {
		if a.Person == nil {
			return badRequest("Isi data ulang tahun.")
		}
		p := *a.Person
		if err := validateBirthdayPerson(&p); err != nil {
			return err
		}
		if a.PersonID != id.Nil {
			if p.ID != id.Nil && a.PersonID != p.ID {
				return badRequest("ID orang tidak cocok.")
			}
			p.ID = a.PersonID
		}
		if p.ID == id.Nil {
			tag, err = q.Exec(ctx, `insert into birthday_people(period_id,division_id,id,name,cohort,month_day,phone,officer)
    values($1,$2,$3,$4,$5,$6,$7,$8)`, pid, did, id.New(), p.Name, p.Cohort, p.MonthDay, p.Phone, p.Officer)
		} else {
			tag, err = q.Exec(ctx, `update birthday_people set name=$4,cohort=$5,month_day=$6,phone=$7,officer=$8
    where period_id=$1 and division_id=$2 and id=$3 and active`, pid, did, p.ID, p.Name, p.Cohort, p.MonthDay, p.Phone, p.Officer)
		}
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "birthday_active_phone" {
		return conflict("Nomor WhatsApp sudah digunakan.")
	}
	if err == nil && tag.RowsAffected() == 0 {
		return errNotFound
	}
	return err
}
