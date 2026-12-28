package server

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/birthday"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// The caller authorizes the action and creates the settings row in this transaction.
func birthdayDataAction(ctx context.Context, q store.Querier, pid, did id.ID, action api.BirthdayAction) error {
	return applyBirthdayData(ctx, q, pid, did, action, birthday.ReadSheet)
}

func applyBirthdayData(ctx context.Context, q store.Querier, pid, did id.ID, a api.BirthdayAction, read func(context.Context) ([]api.BirthdayPerson, error)) error {
	var source string
	var synced bool
	err := q.QueryRow(ctx, `select coalesce(settings->>'source','sheets'),last_sync is not null
 from birthday_settings where period_id=$1 and division_id=$2 for update`, pid, did).Scan(&source, &synced)
	if err != nil {
		return err
	}
	switch a.Action {
	case "sync", "promote":
		if source != "sheets" {
			return conflict("Sumber data ulang tahun sudah beralih ke Space.")
		}
		if a.Action == "promote" {
			if !synced {
				return conflict("Sinkronkan data ulang tahun terlebih dahulu.")
			}
			tag, err := q.Exec(ctx, `update birthday_settings set settings=jsonb_set(settings,'{source}','"space"')
    where period_id=$1 and division_id=$2 and exists (
     select 1 from birthday_people where period_id=$1 and division_id=$2 and active)`, pid, did)
			if err == nil && tag.RowsAffected() == 0 {
				return conflict("Belum ada data ulang tahun aktif.")
			}
			return err
		}
		people, err := read(ctx)
		if err != nil {
			return fail(http.StatusServiceUnavailable, api.CodeUnavailable, "Google Sheets tidak dapat dibaca. Coba lagi nanti.")
		}
		return syncBirthdayPeople(ctx, q, pid, did, people)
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

func syncBirthdayPeople(ctx context.Context, q store.Querier, pid, did id.ID, people []api.BirthdayPerson) error {
	if len(people) == 0 {
		return badRequest("Daftar ulang tahun di Google Sheets kosong.")
	}
	seen := make(map[string]bool, len(people))
	phones := make([]string, 0, len(people))
	for i := range people {
		p := &people[i]
		if err := validateBirthdayPerson(p); err != nil {
			return err
		}
		if seen[p.Phone] {
			return badRequest("Ada nomor WhatsApp ganda di Google Sheets.")
		}
		seen[p.Phone] = true
		phones = append(phones, p.Phone)
		// Sheet rows carry no trusted identities or confirmations.
		p.ID = id.New()
		p.ConfirmedAt, p.ConfirmedBy = "", ""
	}
	// Until promotion there is one identity per phone, including archived rows.
	_, err := q.Exec(ctx, `insert into birthday_people(period_id,division_id,id,name,cohort,month_day,phone,officer)
 select $1,$2,coalesce(old.id,p.id),p.name,p.cohort,p."monthDay",p.phone,p.officer
 from jsonb_to_recordset($3::jsonb) as p(id uuid,name text,cohort text,"monthDay" text,phone text,officer boolean)
 left join birthday_people old on old.period_id=$1 and old.division_id=$2 and old.phone=p.phone
 on conflict(period_id,division_id,id) do update set name=excluded.name,cohort=excluded.cohort,
 month_day=excluded.month_day,officer=excluded.officer,active=true`, pid, did, people)
	if err != nil {
		return err
	}
	if _, err = q.Exec(ctx, `update birthday_people set active=false
 where period_id=$1 and division_id=$2 and active and phone<>all($3::text[])`, pid, did, phones); err != nil {
		return err
	}
	_, err = q.Exec(ctx, `update birthday_settings set last_sync=clock_timestamp() where period_id=$1 and division_id=$2`, pid, did)
	return err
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
