package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/birthday"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
	"github.com/himasifunej/himasif-space/internal/whatsapp"
	"github.com/jackc/pgx/v5"
)

// Set once at startup to birthday.ShortLink when the private provider is available.
var BirthdayShortLink birthday.LinkFunc = birthday.ShortLink

type birthdayTarget struct {
	Period, Division, Connection, Group id.ID
	JID                                 string
	Settings                            api.BirthdaySettings
}

// birthdayTargets joins a birthday setting to exactly the Kaderisasi connection
// and its division-space group in the same period. Queueing also requires the
// connection to be enabled and connected; dispatch checks the same target
// without connectivity so a transient disconnect retries instead of cancelling.
const birthdayTargets = `select b.period_id,b.division_id,c.id,g.id,g.jid,b.settings
 from birthday_settings b
 join periods p on p.id=b.period_id and p.status='active'
 join divisions d on d.id=b.division_id and d.id=coalesce((select kaderisasi_division_id from reflection_settings where id),(select id from divisions where slug in ('kader','kaderisasi') order by slug='kader' desc limit 1))
 join wa_connections c on c.period_id=b.period_id and c.division_id=b.division_id and c.enabled
 join wa_groups g on g.connection_id=c.id and g.period_id=b.period_id
 join spaces sp on sp.id=g.space_id and sp.kind='division' and sp.period_id=b.period_id
 join space_divisions sd on sd.space_id=sp.id and sd.division_id=b.division_id and sd.period_id=b.period_id
 where b.settings @> '{"enabled":true}'`

const birthdayTargetsConnected = birthdayTargets + ` and c.status='connected'`

// Catch up only the most recent slot today. Changing the clock or group
// never creates a second identity for a slot.
func (b birthdayTarget) slot(today time.Time) (string, bool) {
	cfg := b.Settings
	clock := today.Format("15:04")
	valid := func(s string) bool { _, err := time.Parse("15:04", s); return len(s) == 5 && err == nil }
	if !cfg.Enabled || !valid(cfg.Time) || clock < cfg.Time {
		return "", false
	}
	key := "birthday:" + b.Period.String() + ":" + b.Division.String() + ":" + today.Format(time.DateOnly)
	if valid(cfg.FollowUp) && cfg.FollowUp > cfg.Time && clock >= cfg.FollowUp {
		return key + ":followup", true
	}
	return key + ":daily", false
}

func (b birthdayTarget) people(ctx context.Context, q store.Querier, today time.Time, follow bool) ([]api.BirthdayPerson, error) {
	tomorrow := today.AddDate(0, 0, 1)
	rows, err := q.Query(ctx, `select a.id,a.name,a.cohort,a.month_day,a.phone
 from birthday_people a
 where a.period_id=$1 and a.division_id=$2 and a.active and not a.officer
 and a.month_day in ($3,$4)
 and not exists(select 1 from birthday_confirmations f where f.period_id=a.period_id
 and f.division_id=a.division_id and f.person_id=a.id
 and f.birthday=case when a.month_day=$3 then $5::date else $6::date end)
 order by a.month_day=$3 desc,a.name,a.id`, b.Period, b.Division, today.Format("01-02"), tomorrow.Format("01-02"), today.Format(time.DateOnly), tomorrow.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	people, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.BirthdayPerson, error) {
		var p api.BirthdayPerson
		err := row.Scan(&p.ID, &p.Name, &p.Cohort, &p.MonthDay, &p.Phone)
		return p, err
	})
	if err != nil {
		return nil, err
	}
	return birthday.Recipients(b.Settings, today, follow, people), nil
}

// Keep only a fingerprint of the selection alongside the request. The
// bridge receives the SendRequest alone, without a copy of the roster.
type birthdayPayload struct {
	whatsapp.SendRequest
	Snapshot [32]byte `json:"birthdaySnapshot"`
}

func (b birthdayTarget) snapshot(key string, people []api.BirthdayPerson) [32]byte {
	data, _ := json.Marshal([]any{key, b, people})
	return sha256.Sum256(data)
}

func (s *Server) runBirthdayReminders(ctx context.Context) error {
	if !s.cfg.OutboundEnabled() || !sendingAllowed() || BirthdayShortLink == nil {
		return nil
	}
	q := s.store.DB()
	rows, err := q.Query(ctx, birthdayTargetsConnected)
	if err != nil {
		return err
	}
	targets, err := pgx.CollectRows(rows, pgx.RowToStructByPos[birthdayTarget])
	if err != nil {
		return err
	}
	now := s.now().In(timeutil.Zone("Asia/Jakarta"))
	for _, b := range targets {
		key, follow := b.slot(now)
		if key == "" {
			continue
		}
		// Two instances must not both issue private links for the same slot.
		// The unique event key still keeps at most one outbox row.
		_, err = s.store.WithSessionLock(ctx, "birthday-queue:"+key, func() error {
			return s.queueBirthdayReminder(ctx, q, b, key, follow, now)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) queueBirthdayReminder(ctx context.Context, q store.Querier, b birthdayTarget, key string, follow bool, now time.Time) error {
	var queued bool
	if err := q.QueryRow(ctx, `select exists(select 1 from wa_outbox where event_key=$1)`, key).Scan(&queued); err != nil {
		return err
	}
	if queued {
		return nil
	}
	if b.Settings.Source == "sheets" {
		if b.Settings.AutoSync {
			// A Sheets outage must never trigger an empty or stale birthday notice.
			err := s.store.Tx(ctx, func(tx store.Querier) error {
				var fresh bool
				if err := tx.QueryRow(ctx, `select coalesce((last_sync at time zone 'Asia/Jakarta')::date=$3::date,false)
 from birthday_settings
 where period_id=$1 and division_id=$2 and coalesce(settings->>'source','sheets')='sheets'
 and coalesce((settings->>'autoSync')::boolean,false)
 for update`, b.Period, b.Division, now.Format(time.DateOnly)).Scan(&fresh); err != nil {
					return err
				}
				if fresh {
					return nil
				}
				return birthdayDataAction(ctx, tx, b.Period, b.Division, api.BirthdayAction{Action: "sync"}, now)
			})
			if err != nil {
				return err
			}
		} else {
			// Manual mode: keep Space data untouched and run a best-effort daily
			// read-only diff check. A Sheets failure never blocks reminder delivery.
			_ = s.store.Tx(ctx, func(tx store.Querier) error {
				var checkedToday bool
				if err := tx.QueryRow(ctx, `select case
 when coalesce(sync_check->>'checkedAt','') <> ''
 then ((sync_check->>'checkedAt')::timestamptz at time zone 'Asia/Jakarta')::date=$3::date
 else false
 end
 from birthday_settings
 where period_id=$1 and division_id=$2 and coalesce(settings->>'source','sheets')='sheets'
 and not coalesce((settings->>'autoSync')::boolean,false)
 for update`, b.Period, b.Division, now.Format(time.DateOnly)).Scan(&checkedToday); err != nil {
					return err
				}
				if checkedToday {
					return nil
				}
				return birthdayDataAction(ctx, tx, b.Period, b.Division, api.BirthdayAction{Action: "checkSync"}, now)
			})
		}
	} else if b.Settings.Source != "space" {
		return nil
	}
	people, err := b.people(ctx, q, now, follow)
	if err != nil {
		return err
	}
	linkCtx := ctx
	if cbURL, secret := s.birthdayCallbackURL(), birthdayCallbackSecret(); cbURL != "" && secret != "" {
		linkCtx = birthday.WithLinkCallback(ctx, birthday.LinkCallbackConfig{
			PeriodID:    b.Period,
			DivisionID:  b.Division,
			CallbackURL: cbURL,
			Secret:      secret,
		})
	}
	body, err := birthday.Message(linkCtx, BirthdayShortLink, b.Settings, now, follow, people)
	if err != nil {
		return err
	}
	if body == "" {
		return nil
	}
	oid := id.New()
	payload, err := json.Marshal(birthdayPayload{whatsapp.SendRequest{ID: oid, GroupJID: b.JID, Text: body, Mentions: []string{}}, b.snapshot(key, people)})
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `insert into wa_outbox(id,event_key,connection_id,group_id,source_kind,payload,available_at,created_at,updated_at)
 values($1,$2,$3,$4,'birthday',$5,$6,$6,$6) on conflict(event_key) do nothing`, oid, key, b.Connection, b.Group, payload, now)
	return err
}

func (s *Server) birthdayStillDue(ctx context.Context, q store.Querier, oid id.ID, payload []byte) (bool, error) {
	var job birthdayPayload
	if !sendingAllowed() || BirthdayShortLink == nil || json.Unmarshal(payload, &job) != nil {
		return false, nil
	}
	rows, err := q.Query(ctx, birthdayTargets+` and exists(select 1 from wa_outbox o where o.id=$1 and o.connection_id=c.id and o.group_id=g.id)`, oid)
	if err != nil {
		return false, err
	}
	b, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[birthdayTarget])
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	now := s.now().In(timeutil.Zone("Asia/Jakarta"))
	key, follow := b.slot(now)
	if key == "" {
		return false, nil
	}
	people, err := b.people(ctx, q, now, follow)
	return err == nil && job.Snapshot == b.snapshot(key, people), err
}
