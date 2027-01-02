package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/api"
	bday "github.com/himasifunej/himasif-space/internal/birthday"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

func (s *Server) birthdays(w http.ResponseWriter, r *http.Request, p *principal) error {
	ctx := r.Context()
	write := r.Method == http.MethodPost
	var action api.BirthdayAction
	if write {
		if err := readJSON(r, &action); err != nil {
			return err
		}
	}
	var out api.BirthdayDashboard
	err := s.store.Tx(ctx, func(q store.Querier) error {
		sc, err := s.loadScope(ctx, q, r, p, store.LockShare)
		if err != nil {
			return err
		}
		pid, did := sc.period.ID, sc.division.ID
		kader, err := s.kaderisasiDivision(ctx, q)
		if err != nil {
			return err
		}
		// BPH reads only this dashboard through its own Space. Never extend
		// this permission to the rest of Kaderisasi or to mutation routes.
		if sc.division.Slug == "bph" {
			if write || sc.closed() || kader == nil || (sc.member == nil && !sc.admin && !sc.monitor) {
				return errForbidden
			}
			did = kader.ID
			sc = &scope{period: sc.period, division: *kader, monitor: true}
		}
		if kader == nil || kader.ID != did || (!sc.admin && sc.member == nil && !sc.monitor) {
			return errForbidden
		}
		if write && sc.closed() {
			return errPeriodClosed
		}
		if _, err = q.Exec(ctx, `insert into birthday_settings(period_id,division_id,settings)
			values($1,$2,$3) on conflict do nothing`, pid, did, bday.Defaults()); err != nil {
			return err
		}

		now := s.now().In(timeutil.Zone("Asia/Jakarta"))
		if write {
			// Serialize manager changes with settings edits and source promotion.
			var cfg api.BirthdaySettings
			if err = q.QueryRow(ctx, `select settings from birthday_settings
				where period_id=$1 and division_id=$2 for update`, pid, did).Scan(&cfg); err != nil {
				return err
			}
			out = birthdayAccess(sc, cfg, now)
			if err = applyBirthdayAction(ctx, q, pid, did, p.User.ID, out, action, now); err != nil {
				return err
			}
			if err = s.record(r, q, p, sc.audit(store.AuditEvent{Action: "birthday." + action.Action, TargetType: "division", TargetID: &did})); err != nil {
				return err
			}
		}
		return loadBirthdayDashboard(ctx, q, sc, now, &out)
	})
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, out)
	return nil
}

func birthdayAccess(sc *scope, cfg api.BirthdaySettings, now time.Time) api.BirthdayDashboard {
	out := api.BirthdayDashboard{Settings: cfg, Today: now.Format(time.DateOnly)}
	if sc.closed() || sc.monitor {
		return out
	}
	out.CanConfirm = sc.admin || sc.member != nil
	out.CanManage = sc.admin || sc.member != nil && sc.member.Role == api.RoleKadiv
	out.CanEdit = out.CanManage || sc.member != nil && slices.Contains(cfg.Managers, sc.member.UserID)
	return out
}

func birthdaySettingsEdit(old api.BirthdaySettings, next *api.BirthdaySettings) (api.BirthdaySettings, error) {
	if next == nil {
		return old, badRequest("Pengaturan ulang tahun diperlukan.")
	}
	cfg := *next
	if cfg.Time == "" || timeutil.WireClock(cfg.Time) != cfg.Time || timeutil.WireClock(cfg.FollowUp) != cfg.FollowUp {
		return old, badRequest("Gunakan jam WIB dalam format JJ:MM.")
	}
	if cfg.FollowUp != "" && cfg.FollowUp <= cfg.Time {
		return old, badRequest("Jam susulan harus setelah pengingat utama.")
	}
	if len([]rune(cfg.Letter)) > 3800 || len([]rune(cfg.GroupText)) > 1500 {
		return old, badRequest("Surat maksimal 3.800 karakter dan pesan grup 1.500 karakter.")
	}
	if !strings.Contains(cfg.GroupText, "{daftar}") || !strings.Contains(cfg.Letter, "{nama}") {
		return old, badRequest("Pesan grup harus memuat {daftar} dan surat harus memuat {nama}.")
	}
	cfg.Source, cfg.Managers = old.Source, old.Managers
	if old.Source == "space" {
		cfg.AutoSync = false
	}
	return cfg, nil
}

func applyBirthdayAction(ctx context.Context, q store.Querier, pid, did, actor id.ID, out api.BirthdayDashboard, a api.BirthdayAction, now time.Time) error {
	cfg := out.Settings
	switch a.Action {
	case "sync", "checkSync", "promote", "savePerson", "deletePerson":
		if !out.CanManage {
			return errForbidden
		}
		return birthdayDataAction(ctx, q, pid, did, a, now)
	case "managers":
		if !out.CanManage {
			return errForbidden
		}
		if a.Settings == nil || a.Settings.Managers == nil {
			return badRequest("Daftar PJ diperlukan.")
		}
		var count int
		if err := q.QueryRow(ctx, `select count(distinct m.user_id) from memberships m join users u on u.id=m.user_id
				where m.period_id=$1 and m.division_id=$2 and m.removed_at is null and u.disabled_at is null
				and m.user_id=any($3::uuid[])`, pid, did, a.Settings.Managers).Scan(&count); err != nil {
			return err
		}
		if count != len(a.Settings.Managers) {
			return badRequest("Pilih anggota aktif Kaderisasi tanpa duplikat.")
		}
		cfg.Managers = a.Settings.Managers
	case "settings":
		if !out.CanEdit {
			return errForbidden
		}
		var err error
		cfg, err = birthdaySettingsEdit(cfg, a.Settings)
		if err != nil {
			return err
		}
	case "confirm":
		if !out.CanConfirm {
			return errForbidden
		}
		date, err := time.Parse(time.DateOnly, a.Date)
		if err != nil || a.Date != now.Format(time.DateOnly) || a.PersonID == id.Nil {
			return badRequest("Konfirmasi hanya berlaku untuk ulang tahun hari ini.")
		}
		var found bool
		err = q.QueryRow(ctx, `with person as (
				select id from birthday_people where period_id=$1 and division_id=$2 and id=$3 and active and not officer and month_day=$4
			), confirmed as (
				insert into birthday_confirmations(period_id,division_id,person_id,birthday,actor_id,confirmed_at)
				select $1,$2,id,$5,$6,$7 from person on conflict do nothing
			) select exists(select 1 from person)`, pid, did, a.PersonID, date.Format("01-02"), date, actor, now).Scan(&found)
		if err != nil {
			return err
		}
		if !found {
			return errNotFound
		}
		return nil
	default:
		return badRequest("Tindakan ulang tahun tidak dikenal.")
	}
	_, err := q.Exec(ctx, `update birthday_settings set settings=$3 where period_id=$1 and division_id=$2`, pid, did, cfg)
	return err
}

func loadBirthdayDashboard(ctx context.Context, q store.Querier, sc *scope, now time.Time, out *api.BirthdayDashboard) error {
	pid, did := sc.period.ID, sc.division.ID
	var cfg api.BirthdaySettings
	var syncAt, sendAt *time.Time
	var syncCheckRaw []byte
	prefix := "birthday:" + pid.String() + ":" + did.String() + ":"
	err := q.QueryRow(ctx, `select settings,last_sync,sync_check,
		(select max(updated_at) from wa_outbox where event_key like $3 and status in ('accepted','delivered','read'))
		from birthday_settings where period_id=$1 and division_id=$2`, pid, did, prefix+"%").Scan(&cfg, &syncAt, &syncCheckRaw, &sendAt)
	if err != nil {
		return err
	}
	*out = birthdayAccess(sc, cfg, now)
	if sc.monitor {
		out.Settings = api.BirthdaySettings{Source: cfg.Source, Enabled: cfg.Enabled}
	}
	if out.CanManage && cfg.Source == "sheets" && len(syncCheckRaw) > 0 {
		var check api.BirthdaySyncCheck
		if json.Unmarshal(syncCheckRaw, &check) == nil {
			out.SyncCheck = &check
		}
	}
	out.SendingAllowed = sendingAllowed()
	history, err := q.Query(ctx, `select updated_at,status,right(event_key,9)=':followup' from wa_outbox where source_kind='birthday' and event_key like $1 order by updated_at desc limit 30`, prefix+"%")
	if err != nil {
		return err
	}
	out.History, err = pgx.CollectRows(history, func(row pgx.CollectableRow) (api.BirthdayDelivery, error) {
		var at time.Time
		var item api.BirthdayDelivery
		err := row.Scan(&at, &item.Status, &item.FollowUp)
		item.At = birthdayTimestamp(&at)
		return item, err
	})
	if err != nil {
		return err
	}
	out.LastSync, out.LastSend = birthdayTimestamp(syncAt), birthdayTimestamp(sendAt)
	rows, err := q.Query(ctx, `select b.id,b.name,b.cohort,b.month_day,case when $3 then '' else b.phone end,b.officer,
		case
			when $3 then ''
			when c.confirmed_at is not null and c.actor_id is null then '`+birthdayConfirmedViaWALabel+`'
			else coalesce(u.display_name,'')
		end,
		c.confirmed_at,
		o.opened_at
		from birthday_people b left join birthday_confirmations c
		on (c.period_id,c.division_id,c.person_id)=(b.period_id,b.division_id,b.id)
		and to_char(c.birthday,'YYYY-MM-DD')=$4::text||'-'||b.month_day
		left join birthday_link_opens o
		on (o.period_id,o.division_id,o.person_id)=(b.period_id,b.division_id,b.id)
		and to_char(o.birthday,'YYYY-MM-DD')=$4::text||'-'||b.month_day
		left join users u on u.id=c.actor_id
		where b.period_id=$1 and b.division_id=$2 and b.active
		order by b.month_day,lower(b.name),b.id`, pid, did, sc.monitor, out.Today[:4])
	if err != nil {
		return err
	}
	out.People, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (api.BirthdayPerson, error) {
		var person api.BirthdayPerson
		var confirmedAt, openedAt *time.Time
		err := r.Scan(&person.ID, &person.Name, &person.Cohort, &person.MonthDay, &person.Phone, &person.Officer, &person.ConfirmedBy, &confirmedAt, &openedAt)
		if sc.monitor {
			// BPH sees the same birthday cards as Kaderisasi without contact
			// data, confirmer identity, person IDs or mutable settings.
			person = api.BirthdayPerson{Name: person.Name, Cohort: person.Cohort, MonthDay: person.MonthDay, Officer: person.Officer}
		}
		person.OpenedAt = birthdayTimestamp(openedAt)
		person.ConfirmedAt = birthdayTimestamp(confirmedAt)
		return person, err
	})
	return err
}

func sendingAllowed() bool { return os.Getenv("SPACE_BIRTHDAY_SEND") == "1" }

func birthdayTimestamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.In(timeutil.Zone("Asia/Jakarta")).Format(time.RFC3339)
}
