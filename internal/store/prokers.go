package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/authz"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Prokers, note kinds and visibility, the trash, and the notulen chain
// (1.1, #113, migration 0047).

// ProkerIDPtr is the note's proker ID, if any.
func (n NoteRow) ProkerIDPtr() *id.ID {
	if n.Proker == nil {
		return nil
	}
	return &n.Proker.ID
}

func noteVisibility(v string) string {
	if v == "" {
		return api.NoteVisibilityDivision
	}
	return v
}

// SetNoteMeta stores a note's kind, visibility and proker.
func (s *Store) SetNoteMeta(ctx context.Context, q Querier, nid id.ID, kind, visibility string, proker *id.ID) error {
	_, err := q.Exec(ctx, `update notes set kind = $2, visibility = $3, proker_id = $4 where id = $1`, nid, kind, noteVisibility(visibility), proker)
	return err
}

// NoteFilter narrows PeriodNoteIDs. Kind "none" means notes without a
// kind; Query matches the title and the text of the content.
type NoteFilter struct {
	Kind   string
	Proker *id.ID
	Query  string
	Limit  int
}

// PeriodNoteIDs returns the live notes of a period that match f, most
// recently updated first. The caller checks access to each.
func (s *Store) PeriodNoteIDs(ctx context.Context, q Querier, pid id.ID, f NoteFilter) ([]id.ID, error) {
	sql := `select n.id from notes n where n.period_id = $1 and n.deleted_at is null`
	args := []any{pid}
	if f.Kind != "" {
		kind := f.Kind
		if kind == "none" {
			kind = ""
		}
		args = append(args, kind)
		sql += ` and n.kind = $` + itoa(len(args))
	}
	if f.Proker != nil {
		args = append(args, *f.Proker)
		sql += ` and n.proker_id = $` + itoa(len(args))
	}
	if qs := strings.TrimSpace(f.Query); qs != "" {
		args = append(args, "%"+likeEscape(strings.ToLower(qs))+"%")
		sql += ` and (lower(n.title) like $` + itoa(len(args)) + ` or lower(n.content::text) like $` + itoa(len(args)) + `)`
	}
	sql += ` order by n.updated_at desc, n.id`
	if f.Limit > 0 {
		args = append(args, f.Limit)
		sql += ` limit $` + itoa(len(args))
	}
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[id.ID])
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// TrashedNote is a note in the trash: enough to list and restore it.
type TrashedNote struct {
	ID              id.ID
	SpaceID         id.ID
	PeriodID        id.ID
	OwnerDivisionID id.ID
	Title           string
	Kind            string
	Visibility      string
	CreatedBy       id.ID
	DeletedAt       time.Time
	DeletedBy       *id.ID
}

// TrashedNotes lists the notes of a period in the trash, newest first.
func (s *Store) TrashedNotes(ctx context.Context, q Querier, pid id.ID) ([]TrashedNote, error) {
	rows, err := q.Query(ctx, `select id, space_id, period_id, owner_division_id, title, kind, visibility, created_by, deleted_at, deleted_by
		from notes where period_id = $1 and deleted_at is not null order by deleted_at desc, id limit 200`, pid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TrashedNote, error) {
		var t TrashedNote
		err := r.Scan(&t.ID, &t.SpaceID, &t.PeriodID, &t.OwnerDivisionID, &t.Title, &t.Kind, &t.Visibility, &t.CreatedBy, &t.DeletedAt, &t.DeletedBy)
		return t, err
	})
}

// TrashedNoteByID loads one note in the trash, locked for update.
func (s *Store) TrashedNoteByID(ctx context.Context, q Querier, nid id.ID) (TrashedNote, error) {
	var t TrashedNote
	err := q.QueryRow(ctx, `select id, space_id, period_id, owner_division_id, title, kind, visibility, created_by, deleted_at, deleted_by
		from notes where id = $1 and deleted_at is not null for update`, nid).
		Scan(&t.ID, &t.SpaceID, &t.PeriodID, &t.OwnerDivisionID, &t.Title, &t.Kind, &t.Visibility, &t.CreatedBy, &t.DeletedAt, &t.DeletedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// RestoreNote takes a note out of the trash.
func (s *Store) RestoreNote(ctx context.Context, q Querier, nid id.ID) error {
	_, err := q.Exec(ctx, `update notes set deleted_at = null, deleted_by = null where id = $1`, nid)
	return err
}

// --- prokers ---

const prokerColumns = `p.id, p.period_id, p.owner_division_id, d.name, p.name, p.chair_id, cu.display_name, p.note_id, p.created_by, u.display_name, p.created_at, p.updated_at,
	(select count(*) from meetings m where m.proker_id = p.id and not m.cancelled)`

const prokerFrom = ` from prokers p join divisions d on d.id = p.owner_division_id join users u on u.id = p.created_by left join users cu on cu.id = p.chair_id`

func scanProker(row pgx.Row) (api.Proker, error) {
	var p api.Proker
	var chairID *id.ID
	var chairName *string
	err := row.Scan(&p.ID, &p.PeriodID, &p.OwnerDivisionID, &p.DivisionName, &p.Name, &chairID, &chairName, &p.NoteID,
		&p.CreatedBy.ID, &p.CreatedBy.DisplayName, &p.CreatedAt, &p.UpdatedAt, &p.Meetings)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	if chairID != nil && chairName != nil {
		p.Chair = &api.PersonRef{ID: *chairID, DisplayName: *chairName}
	}
	return p, err
}

// Proker loads a proker.
func (s *Store) Proker(ctx context.Context, q Querier, pid id.ID) (api.Proker, error) {
	return scanProker(q.QueryRow(ctx, `select `+prokerColumns+prokerFrom+` where p.id = $1`, pid))
}

// Prokers lists the prokers of a period by name.
func (s *Store) Prokers(ctx context.Context, q Querier, period id.ID) ([]api.Proker, error) {
	rows, err := q.Query(ctx, `select `+prokerColumns+prokerFrom+` where p.period_id = $1 order by lower(p.name), p.id`, period)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (api.Proker, error) { return scanProker(r) })
}

// InsertProker inserts a proker; ErrConflict when the period has one of
// that name.
func (s *Store) InsertProker(ctx context.Context, q Querier, p api.Proker) error {
	var chair *id.ID
	if p.Chair != nil {
		chair = &p.Chair.ID
	}
	_, err := q.Exec(ctx, `insert into prokers (id, period_id, owner_division_id, name, chair_id, note_id, created_by, created_at, updated_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, p.ID, p.PeriodID, p.OwnerDivisionID, p.Name, chair, p.NoteID, p.CreatedBy.ID, p.CreatedAt, p.UpdatedAt)
	if isUniqueViolation(err) {
		return ErrConflict
	}
	return err
}

// UpdateProker stores a proker's name, chair and main note.
func (s *Store) UpdateProker(ctx context.Context, q Querier, p api.Proker) error {
	var chair *id.ID
	if p.Chair != nil {
		chair = &p.Chair.ID
	}
	_, err := q.Exec(ctx, `update prokers set name = $2, chair_id = $3, note_id = $4, updated_at = $5 where id = $1`, p.ID, p.Name, chair, p.NoteID, p.UpdatedAt)
	if isUniqueViolation(err) {
		return ErrConflict
	}
	return err
}

// ActivePeriodMember reports whether uid is an active member of a period,
// in any division: a board member ("pengurus").
func (s *Store) ActivePeriodMember(ctx context.Context, q Querier, period, uid id.ID) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `select exists(select 1 from memberships m join users u on u.id = m.user_id
		where m.period_id = $1 and m.user_id = $2 and m.removed_at is null and u.disabled_at is null and u.kind = 'person')`, period, uid).Scan(&ok)
	return ok, err
}

// SetMeetingProker stores a meeting's proker and notulen.
func (s *Store) SetMeetingProker(ctx context.Context, q Querier, mid id.ID, proker, notetaker *id.ID) error {
	_, err := q.Exec(ctx, `update meetings set proker_id = $2, notetaker_id = $3 where id = $1`, mid, proker, notetaker)
	return err
}

// NoteWriters says who besides the owner division may write a note: the
// notulen of the meeting it is the note of, and the chair of its proker.
func (s *Store) NoteWriters(ctx context.Context, q Querier, nid id.ID) (notetaker, chair *id.ID, err error) {
	err = q.QueryRow(ctx, `select
		(select m.notetaker_id from meetings m where m.note_id = n.id and not m.cancelled limit 1),
		(select p.chair_id from prokers p where p.id = n.proker_id)
		from notes n where n.id = $1`, nid).Scan(&notetaker, &chair)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	return notetaker, chair, err
}

// UnfilledMeeting is a meeting whose note is still empty after it ended:
// the notulen chain (H+1 notulen, H+2 ketua proker, H+3 kadiv) is about it.
type UnfilledMeeting struct {
	ID              id.ID
	SpaceID         id.ID
	PeriodID        id.ID
	OwnerDivisionID id.ID
	OrganizerID     id.ID
	Title           string
	TimeZone        string
	EndsAt          time.Time
	NoteID          *id.ID
	Notetaker       *id.ID
	Chair           *id.ID
	Proker          string
}

// UnfilledMeetings lists the meetings of open periods with a proker or a
// notulen that ended between from and to and whose note is missing or
// was never changed after it was made (version 1).
func (s *Store) UnfilledMeetings(ctx context.Context, q Querier, from, to time.Time) ([]UnfilledMeeting, error) {
	rows, err := q.Query(ctx, `select m.id, m.space_id, m.period_id, m.owner_division_id, m.organizer_id, m.title, m.time_zone, m.ends_at, m.note_id, m.notetaker_id, pk.chair_id, coalesce(pk.name, '')
		from meetings m join periods p on p.id = m.period_id
		left join prokers pk on pk.id = m.proker_id
		left join notes n on n.id = m.note_id and n.deleted_at is null
		where not m.cancelled and p.status <> 'closed' and (m.proker_id is not null or m.notetaker_id is not null)
		and m.ends_at >= $1 and m.ends_at < $2 and (n.id is null or n.version = 1)
		order by m.ends_at, m.id`, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (UnfilledMeeting, error) {
		var u UnfilledMeeting
		err := r.Scan(&u.ID, &u.SpaceID, &u.PeriodID, &u.OwnerDivisionID, &u.OrganizerID, &u.Title, &u.TimeZone, &u.EndsAt, &u.NoteID, &u.Notetaker, &u.Chair, &u.Proker)
		return u, err
	})
}

// DivisionLeads lists who leads a division's operations in a period: the
// kadiv and its pendamping (authz.LeadRoles).
func (s *Store) DivisionLeads(ctx context.Context, q Querier, period, division id.ID) ([]id.ID, error) {
	rows, err := q.Query(ctx, `select m.user_id from memberships m join users u on u.id = m.user_id
		where m.period_id = $1 and m.division_id = $2 and m.role = any($3) and m.removed_at is null and u.disabled_at is null order by m.user_id`, period, division, authz.LeadRoles)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[id.ID])
}

// DivisionKadivs lists the active kadiv of a division in a period.
func (s *Store) DivisionKadivs(ctx context.Context, q Querier, period, division id.ID) ([]id.ID, error) {
	rows, err := q.Query(ctx, `select m.user_id from memberships m join users u on u.id = m.user_id
		where m.period_id = $1 and m.division_id = $2 and m.role = 'kadiv' and m.removed_at is null and u.disabled_at is null order by m.user_id`, period, division)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[id.ID])
}
