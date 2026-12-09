package store

import (
	"context"
	"errors"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/jackc/pgx/v5"
)

// DivisionSetup derives a division's setup in a period (Siapkan divisi)
// from real state: the kadiv's WhatsApp link, the bot's status, the group
// mapped to the division's own Space, the test message sent there, members
// and open invitations, and an open bot alert. caller's own link fills
// OwnWhatsAppLinked; id.Nil leaves it false (the admin's summary).
func (s *Store) DivisionSetup(ctx context.Context, q Querier, pid, did, caller id.ID) (api.DivisionSetup, error) {
	out := api.DivisionSetup{PeriodID: pid, DivisionID: did}
	if err := q.QueryRow(ctx, `select d.name from period_divisions pd join divisions d on d.id=pd.division_id where pd.period_id=$1 and pd.division_id=$2`, pid, did).Scan(&out.DivisionName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, ErrNotFound
		}
		return out, err
	}
	var kadiv id.ID
	var kadivName string
	err := q.QueryRow(ctx, `select u.id,u.display_name from memberships m join users u on u.id=m.user_id where m.period_id=$1 and m.division_id=$2 and m.role='kadiv' and m.removed_at is null`, pid, did).Scan(&kadiv, &kadivName)
	switch {
	case err == nil:
		out.KadivID, out.KadivName = &kadiv, kadivName
	case !errors.Is(err, pgx.ErrNoRows):
		return out, err
	}
	linked := func(uid id.ID) (bool, error) {
		var ok bool
		err := q.QueryRow(ctx, `select exists(select 1 from wa_identities where period_id=$1 and user_id=$2)`, pid, uid).Scan(&ok)
		return ok, err
	}
	if out.KadivID != nil {
		if out.KadivWhatsAppLinked, err = linked(kadiv); err != nil {
			return out, err
		}
	}
	if caller != id.Nil {
		if out.OwnWhatsAppLinked, err = linked(caller); err != nil {
			return out, err
		}
	}
	var cid id.ID
	err = q.QueryRow(ctx, `select id,status from wa_connections where period_id=$1 and division_id=$2 order by id limit 1`, pid, did).Scan(&cid, &out.BotStatus)
	switch {
	case err == nil:
		out.ConnectionID = &cid
		out.BotConnected = out.BotStatus == "connected"
		var gid id.ID
		var status *string
		err = q.QueryRow(ctx, `select g.id,g.name,g.test_message_sent_at,o.status from wa_groups g join spaces sp on sp.id=g.space_id and sp.kind='division' join space_divisions sd on sd.space_id=sp.id and sd.division_id=$2 left join wa_outbox o on o.id=g.test_message_outbox_id where g.connection_id=$1 order by g.id limit 1`, cid, did).Scan(&gid, &out.GroupName, &out.TestMessageSentAt, &status)
		switch {
		case err == nil:
			out.GroupID = &gid
			if status != nil {
				out.TestMessageStatus = *status
			}
		case !errors.Is(err, pgx.ErrNoRows):
			return out, err
		}
		alerts, err := s.WAAlerts(ctx, q, pid, &did, false)
		if err != nil {
			return out, err
		}
		if len(alerts) > 0 {
			out.Alert = &alerts[0]
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return out, err
	}
	if err := q.QueryRow(ctx, `select count(*) from memberships where period_id=$1 and division_id=$2 and removed_at is null and role<>'kadiv'`, pid, did).Scan(&out.Members); err != nil {
		return out, err
	}
	if err := q.QueryRow(ctx, `select count(*) from invitations where period_id=$1 and division_id=$2 and revoked_at is null and accepted_at is null and expires_at>now()`, pid, did).Scan(&out.PendingInvitations); err != nil {
		return out, err
	}
	out.KadivOnboarded = out.KadivWhatsAppLinked && out.BotConnected && out.GroupID != nil && out.TestMessageSentAt != nil
	return out, nil
}

// DivisionSetups is every division's setup in a period, for the admin's
// status table: DivisionSetup without a caller, in division order.
func (s *Store) DivisionSetups(ctx context.Context, q Querier, pid id.ID) ([]api.DivisionSetup, error) {
	rows, err := q.Query(ctx, `select pd.division_id from period_divisions pd join divisions d on d.id=pd.division_id where pd.period_id=$1 order by d.name`, pid)
	if err != nil {
		return nil, err
	}
	var dids []id.ID
	for rows.Next() {
		var did id.ID
		if err := rows.Scan(&did); err != nil {
			rows.Close()
			return nil, err
		}
		dids = append(dids, did)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []api.DivisionSetup{}
	for _, did := range dids {
		d, err := s.DivisionSetup(ctx, q, pid, did, id.Nil)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// WAAlerts lists the bot alerts of a period, of one division when did is
// set; open only unless all, newest first.
func (s *Store) WAAlerts(ctx context.Context, q Querier, pid id.ID, did *id.ID, all bool) ([]api.WAAlert, error) {
	rows, err := q.Query(ctx, `select a.id,a.connection_id,a.period_id,a.division_id,d.name,a.status,a.reason,a.raised_at,a.resolved_at from wa_alerts a join divisions d on d.id=a.division_id where a.period_id=$1 and ($2::uuid is null or a.division_id=$2) and ($3 or a.resolved_at is null) order by a.raised_at desc,a.id limit 50`, pid, did, all)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []api.WAAlert{}
	for rows.Next() {
		var a api.WAAlert
		if err := rows.Scan(&a.ID, &a.ConnectionID, &a.PeriodID, &a.DivisionID, &a.DivisionName, &a.Status, &a.Reason, &a.RaisedAt, &a.ResolvedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// RaiseWAAlert opens an alert for a connection unless one is open; it
// reports the new alert's ID, or id.Nil when one was already open.
func (s *Store) RaiseWAAlert(ctx context.Context, q Querier, c api.WAConnection, status, reason string, at time.Time) (id.ID, error) {
	aid := id.New()
	tag, err := q.Exec(ctx, `insert into wa_alerts(id,connection_id,period_id,division_id,status,reason,raised_at) values($1,$2,$3,$4,$5,$6,$7) on conflict do nothing`, aid, c.ID, c.PeriodID, c.DivisionID, status, reason, at)
	if err != nil || tag.RowsAffected() == 0 {
		return id.Nil, err
	}
	return aid, nil
}

// ResolveWAAlerts closes a connection's open alert, if any.
func (s *Store) ResolveWAAlerts(ctx context.Context, q Querier, cid id.ID, at time.Time) error {
	_, err := q.Exec(ctx, `update wa_alerts set resolved_at=$2 where connection_id=$1 and resolved_at is null`, cid, at)
	return err
}

// CarryOverPeriod copies a division's setup from period from into period
// to, for the divisions both have (Pergantian periode). Copied: the bot's
// settings as a new, disconnected connection (name, language, greeting,
// message templates; never its session, number or credentials, so the new
// kadiv scans again), the group mapping of each Space (matched by code),
// custom roles (BPH jabatan included) with their capabilities but no
// holders, note templates, and the reminder schedule. People, tasks, WA
// links of members, custom commands and their media are not copied.
// Running it again copies nothing twice: what the new period already has
// (a bot, a Space's group, a role or template of the same name) is kept.
func (s *Store) CarryOverPeriod(ctx context.Context, q Querier, from, to, actor id.ID, at time.Time) (api.CarryOver, error) {
	out := api.CarryOver{FromPeriodID: from, ToPeriodID: to}
	// copy inserts, for each source row the first query lists, the row the
	// second makes of it ($1 the new ID, $2 the source row's, $3 the new
	// period, $4 the actor, $5 now): new IDs are UUIDv7, as everywhere.
	copyRows := func(list, insert string) (int, error) {
		rows, err := q.Query(ctx, list, from)
		if err != nil {
			return 0, err
		}
		var src []id.ID
		for rows.Next() {
			var sid id.ID
			if err := rows.Scan(&sid); err != nil {
				rows.Close()
				return 0, err
			}
			src = append(src, sid)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return 0, err
		}
		n := 0
		for _, sid := range src {
			tag, err := q.Exec(ctx, insert, id.New(), sid, to, actor, at)
			if err != nil {
				return n, err
			}
			n += int(tag.RowsAffected())
		}
		return n, nil
	}
	var err error
	// Custom roles, by name; the unique index makes it idempotent.
	if out.CustomRoles, err = copyRows(`select id from custom_roles where period_id=$1 order by id`,
		`insert into custom_roles(id,period_id,division_id,name,capabilities,created_at,updated_at)
		select $1,$3,r.division_id,r.name,r.capabilities,$5,$5 from custom_roles r
		join period_divisions pd on pd.period_id=$3 and pd.division_id=r.division_id
		where r.id=$2 and $4::uuid is not null and not exists(select 1 from custom_roles x where x.period_id=$3 and x.division_id=r.division_id and lower(x.name)=lower(r.name))
		on conflict do nothing`); err != nil {
		return out, err
	}
	// Note templates of each Space, by the Space's code and the template's
	// name.
	if out.NoteTemplates, err = copyRows(`select id from note_templates where period_id=$1 order by id`,
		`insert into note_templates(id,space_id,period_id,division_id,name,content,created_by,created_at,updated_at)
		select $1,ns.id,$3,t.division_id,t.name,t.content,$4,$5,$5 from note_templates t
		join spaces os on os.id=t.space_id
		join spaces ns on ns.period_id=$3 and ns.code=os.code
		join period_divisions pd on pd.period_id=$3 and pd.division_id=t.division_id
		where t.id=$2 and not exists(select 1 from note_templates x where x.space_id=ns.id and lower(x.name)=lower(t.name))`); err != nil {
		return out, err
	}
	// The reminder schedule of each division (keyed by division, no ID).
	tag, err := q.Exec(ctx, `insert into notification_policies(period_id,division_id,task_days,local_hour,local_minute,overdue_days)
		select $2,p.division_id,p.task_days,p.local_hour,p.local_minute,p.overdue_days from notification_policies p
		join period_divisions pd on pd.period_id=$2 and pd.division_id=p.division_id
		where p.period_id=$1 on conflict do nothing`, from, to)
	if err != nil {
		return out, err
	}
	out.ReminderPolicies = int(tag.RowsAffected())
	// The bot's settings, as a new connection that is off and disconnected:
	// one per division and period (unique), so a second run adds none.
	if out.WAConnections, err = copyRows(`select id from wa_connections where period_id=$1 order by id`,
		`insert into wa_connections(id,period_id,division_id,display_name,language,greeting,templates,enabled,status,created_by,updated_at)
		select $1,$3,c.division_id,c.display_name,c.language,c.greeting,c.templates,false,'disconnected',$4,$5 from wa_connections c
		join period_divisions pd on pd.period_id=$3 and pd.division_id=c.division_id
		where c.id=$2 on conflict do nothing`); err != nil {
		return out, err
	}
	// The group of each Space, onto the new period's connection of the same
	// division; a Space that already has a group, or a group already served
	// in the new period, is left alone. No test message is carried.
	if out.WAGroups, err = copyRows(`select id from wa_groups where period_id=$1 order by id`,
		`insert into wa_groups(id,connection_id,space_id,period_id,jid,name,commands_enabled)
		select $1,nc.id,ns.id,$3,g.jid,g.name,g.commands_enabled from wa_groups g
		join wa_connections oc on oc.id=g.connection_id
		join spaces os on os.id=g.space_id
		join spaces ns on ns.period_id=$3 and ns.code=os.code
		join wa_connections nc on nc.period_id=$3 and nc.division_id=oc.division_id
		where g.id=$2 and $4::uuid is not null and $5::timestamptz is not null
		  and not exists(select 1 from wa_groups x where x.space_id=ns.id)
		  and not exists(select 1 from wa_groups x where x.period_id=$3 and x.jid=g.jid)
		on conflict do nothing`); err != nil {
		return out, err
	}
	return out, nil
}
