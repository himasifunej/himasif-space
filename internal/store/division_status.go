package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// DivisionStatuses returns, by division, the setup facts of every division
// of period pid at now (api.DivisionStatus without the kadiv's title, which
// the server adds). The test message and whether the kadiv is set up come
// from DivisionSetups, the kadiv's own checklist, so both read the same.
// Status only: it never reads a QR, a number or a group ID.
func (s *Store) DivisionStatuses(ctx context.Context, q Querier, pid id.ID, now time.Time) (map[id.ID]*api.DivisionStatus, error) {
	ds, err := s.PeriodDivisions(ctx, q, pid)
	if err != nil {
		return nil, err
	}
	out := map[id.ID]*api.DivisionStatus{}
	for _, d := range ds {
		out[d.ID] = &api.DivisionStatus{DivisionID: d.ID, DivisionName: d.Name, DivisionSlug: d.Slug, BotStatus: api.BotNone}
	}
	get := func(did id.ID) *api.DivisionStatus {
		if st := out[did]; st != nil {
			return st
		}
		st := &api.DivisionStatus{DivisionID: did, BotStatus: api.BotNone}
		out[did] = st
		return st
	}
	// The kadiv, their onboarding marks and their WhatsApp link.
	rows, err := q.Query(ctx, `select m.division_id, m.user_id, u.display_name, coalesce(o.marks, '{}'::jsonb),
			exists(select 1 from wa_identities w where w.period_id = m.period_id and w.user_id = m.user_id)
		from memberships m join users u on u.id = m.user_id
		left join user_onboarding o on o.user_id = m.user_id
		where m.period_id = $1 and m.role = 'kadiv' and m.removed_at is null`, pid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var did, uid id.ID
		var name string
		var raw []byte
		var linked bool
		if err := rows.Scan(&did, &uid, &name, &raw, &linked); err != nil {
			rows.Close()
			return nil, err
		}
		st := get(did)
		st.Kadiv = &api.PersonRef{ID: uid, DisplayName: name}
		st.KadivWhatsAppLinked = linked
		marks := map[string]time.Time{}
		if err := json.Unmarshal(raw, &marks); err != nil {
			rows.Close()
			return nil, err
		}
		if t, ok := marks[api.OnboardWelcome]; ok {
			st.KadivWelcomeAt = &t
		}
		if t, ok := marks[api.OnboardHandover]; ok {
			st.KadivHandoverAt = &t
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// The bot and its groups.
	rows, err = q.Query(ctx, `select c.division_id, c.status, (select count(*) from wa_groups g where g.connection_id = c.id)
		from wa_connections c where c.period_id = $1`, pid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var did id.ID
		var status string
		var groups int
		if err := rows.Scan(&did, &status, &groups); err != nil {
			rows.Close()
			return nil, err
		}
		st := get(did)
		st.BotStatus, st.Groups = status, groups
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Members and their WhatsApp links (in the period, as the Anggota tab).
	rows, err = q.Query(ctx, `select m.division_id, count(*),
			count(*) filter (where exists(select 1 from wa_identities w where w.period_id = m.period_id and w.user_id = m.user_id))
		from memberships m where m.period_id = $1 and m.removed_at is null group by m.division_id`, pid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var did id.ID
		var n, linked int
		if err := rows.Scan(&did, &n, &linked); err != nil {
			rows.Close()
			return nil, err
		}
		st := get(did)
		st.Members, st.MembersWhatsApp = n, linked
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Invitations by status at now.
	rows, err = q.Query(ctx, `select division_id,
			count(*) filter (where accepted_at is null and revoked_at is null and expires_at > $2),
			count(*) filter (where accepted_at is null and revoked_at is null and expires_at <= $2),
			count(*) filter (where accepted_at is not null),
			bool_or(role = 'kadiv' and accepted_at is null and revoked_at is null and expires_at > $2)
		from invitations where period_id = $1 group by division_id`, pid, now)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var did id.ID
		var pending, expired, accepted int
		var kadiv bool
		if err := rows.Scan(&did, &pending, &expired, &accepted, &kadiv); err != nil {
			rows.Close()
			return nil, err
		}
		st := get(did)
		st.InvitationsPending, st.InvitationsExpired, st.InvitationsAccepted, st.PendingKadivInvite = pending, expired, accepted, kadiv
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// The test message and the kadiv's setup, as Siapkan divisi derives them.
	setups, err := s.DivisionSetups(ctx, q, pid)
	if err != nil {
		return nil, err
	}
	for _, d := range setups {
		st := get(d.DivisionID)
		st.TestMessageSentAt, st.KadivOnboarded = d.TestMessageSentAt, d.KadivOnboarded
	}
	return out, nil
}
