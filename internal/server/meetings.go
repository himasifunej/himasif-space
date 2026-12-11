package server

import (
	"errors"
	"fmt"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
	"github.com/jackc/pgx/v5"
	"net/http"
	"net/url"
	"slices"
	"time"
)

func (s *Server) meetingManage(r *http.Request, q store.Querier, p *principal, m api.Meeting) error {
	if p.admin() {
		return errForbidden
	}
	rr := r.Clone(r.Context())
	rr.SetPathValue("periodId", m.PeriodID.String())
	rr.SetPathValue("divisionId", m.OwnerDivisionID.String())
	sc, err := s.loadScope(r.Context(), q, rr, p, store.LockNone)
	if err != nil {
		return err
	}
	if sc.closed() {
		return errPeriodClosed
	}
	if m.OrganizerID == p.User.ID {
		return sc.require(api.CapTasksOwn)
	}
	return sc.require(api.CapTasksManage)
}
func (s *Server) meetingRead(r *http.Request, q store.Querier, p *principal, m *api.Meeting) error {
	view, err := s.spaceView(r.Context(), q, p, m.SpaceID)
	if err != nil {
		return err
	}
	if !slices.Contains(view.Capabilities, api.CapSpaceRead) {
		return errNotFound
	}
	m.CanManage = s.meetingManage(r, q, p, *m) == nil
	if m.CanRunTimer, err = s.canRunMeetingTimer(r, q, p, *m); err != nil {
		return err
	}
	if m.Timer != nil {
		m.Timer.ServerNow = s.now()
	}
	m.Participants, err = s.store.MeetingParticipants(r.Context(), q, m.ID)
	return err
}
func (s *Server) withMeeting(r *http.Request, p *principal, write bool, fn func(store.Querier, *api.Meeting) error) error {
	return s.withMeetingAccounts(r, p, write, nil, fn)
}
func (s *Server) withMeetingAccounts(r *http.Request, p *principal, write bool, extra []id.ID, fn func(store.Querier, *api.Meeting) error) error {
	mid, err := pathID(r, "meetingId")
	if err != nil {
		return err
	}
	peek, err := s.store.Meeting(r.Context(), s.store.DB(), mid, store.LockNone)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	return s.store.Tx(r.Context(), func(q store.Querier) error {
		lock := store.LockShare
		ml := store.LockNone
		if write {
			lock = store.LockUpdate
			ml = store.LockUpdate
		}
		period, err := s.store.Period(r.Context(), q, peek.PeriodID, lock)
		if err != nil {
			return err
		}
		m, err := s.store.Meeting(r.Context(), q, mid, ml)
		if err != nil {
			return err
		}
		if err := s.meetingRead(r, q, p, &m); err != nil {
			return err
		}
		if write {
			if period.Status == api.PeriodClosed {
				return errPeriodClosed
			}
			accounts := append(slices.Clone(extra), p.User.ID)
			for _, participant := range m.Participants {
				accounts = append(accounts, participant.UserID)
			}
			if err := s.lockTaskAccounts(r.Context(), q, accounts); err != nil {
				return err
			}
			if _, err := s.lockedAccount(r, q, p); err != nil {
				return err
			}
			if err := s.meetingManage(r, q, p, m); err != nil {
				return err
			}
		}
		return fn(q, &m)
	})
}

// myMeetingsSpan is the window /my-meetings covers by default: from a day
// ago (today's meetings that began) to eight days ahead (the week).
const myMeetingsBefore, myMeetingsAhead = 24 * time.Hour, 8 * 24 * time.Hour

// listMyMeetings is "Untukku"'s meetings: those of the period the caller
// organizes or attends, in every Space they may still read, between from
// and to (RFC 3339; default a day ago to eight days ahead, at most 31
// days). A meeting in a Space no longer readable is left out.
func (s *Server) listMyMeetings(w http.ResponseWriter, r *http.Request, p *principal) error {
	pid, err := pathID(r, "periodId")
	if err != nil {
		return err
	}
	now := s.now()
	from, to := now.Add(-myMeetingsBefore), now.Add(myMeetingsAhead)
	for name, at := range map[string]*time.Time{"from": &from, "to": &to} {
		if v := r.URL.Query().Get(name); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return badRequest("Waktu " + name + " harus RFC 3339.")
			}
			*at = t
		}
	}
	if !to.After(from) || to.Sub(from) > 31*24*time.Hour {
		return badRequest("Rentang rapat paling lama 31 hari.")
	}
	out := []api.Meeting{}
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		if _, err := s.store.Period(r.Context(), q, pid, store.LockShare); err != nil {
			return err
		}
		ms, err := s.store.MyMeetings(r.Context(), q, pid, p.User.ID, from, to)
		if err != nil {
			return err
		}
		for _, m := range ms {
			err := s.meetingRead(r, q, p, &m)
			if errors.Is(err, errNotFound) || errors.Is(err, errForbidden) {
				continue
			}
			if err != nil {
				return err
			}
			out = append(out, m)
		}
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Meeting]{Items: out})
	return nil
}

func (s *Server) listMeetings(w http.ResponseWriter, r *http.Request, p *principal) error {
	sid, err := pathID(r, "spaceId")
	if err != nil {
		return err
	}
	out := []api.Meeting{}
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		sp, err := s.store.SpaceByID(r.Context(), q, sid)
		if err != nil {
			return err
		}
		if _, err := s.store.Period(r.Context(), q, sp.PeriodID, store.LockShare); err != nil {
			return err
		}
		if _, err := s.spaceView(r.Context(), q, p, sid); err != nil {
			return err
		}
		ms, err := s.store.Meetings(r.Context(), q, sid)
		if err != nil {
			return err
		}
		for _, m := range ms {
			if err := s.meetingRead(r, q, p, &m); err != nil {
				return err
			}
			out = append(out, m)
		}
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Meeting]{Items: out})
	return nil
}
func (s *Server) getMeeting(w http.ResponseWriter, r *http.Request, p *principal) error {
	var out api.Meeting
	err := s.withMeeting(r, p, false, func(q store.Querier, m *api.Meeting) error { out = *m; return nil })
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
func validateMeeting(req *api.MeetingRequest) error {
	var err error
	req.Title, err = text(req.Title, "judul rapat", 1, 240)
	if err != nil {
		return err
	}
	req.Description, err = text(req.Description, "tujuan rapat", 0, 10000)
	if err != nil {
		return err
	}
	req.Location, err = text(req.Location, "lokasi", 0, 1000)
	if err != nil {
		return err
	}
	if req.JoinURL != "" {
		u, e := url.Parse(req.JoinURL)
		if e != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || len(req.JoinURL) > 2000 {
			return badRequest("Tautan rapat harus berupa URL HTTP/HTTPS.")
		}
	}
	if req.StartsAt.IsZero() || (req.EndsAt != nil && !req.EndsAt.After(req.StartsAt)) {
		return badRequest("Isi waktu mulai dan selesai rapat yang valid.")
	}
	if req.TimeZone == "" {
		req.TimeZone = "Asia/Jakarta"
	}
	if _, err := time.LoadLocation(req.TimeZone); err != nil {
		return badRequest("Zona waktu tidak valid.")
	}
	switch req.Kind {
	case "", api.MeetingDivision, api.MeetingMedhum, api.MeetingBPH, api.MeetingPengurus:
	default:
		return badRequest("Jenis rapat tidak dikenal.")
	}
	if len(req.Participants) > 500 {
		return badRequest("Maksimal 500 peserta.")
	}
	if req.ReminderMinutes == nil {
		req.ReminderMinutes = []int{1440, 60, 15}
	}
	if len(req.ReminderMinutes) > 12 {
		return badRequest("Maksimal 12 slot pengingat.")
	}
	for _, v := range req.ReminderMinutes {
		if v < 0 || v > 43200 {
			return badRequest("Slot pengingat harus antara 0 dan 43200 menit.")
		}
	}
	slices.Sort(req.ReminderMinutes)
	req.ReminderMinutes = slices.Compact(req.ReminderMinutes)
	return nil
}
func (s *Server) fillMeeting(r *http.Request, q store.Querier, p *principal, m *api.Meeting, req api.MeetingRequest, create bool) error {
	if !create && m.Version != req.ExpectedVersion {
		return conflict("Rapat telah berubah. Muat ulang sebelum menyimpan.")
	}
	kind, err := s.meetingKind(r, q, *m, req.Kind, create)
	if err != nil {
		return err
	}
	// Every participant must currently be able to open this space; a Rapat
	// pengurus may also invite the kadiv of any division of the period
	// (MTG-06). No invitation to a meeting grants membership or access to
	// its notes.
	participants := []id.ID{}
	for _, uid := range req.Participants {
		if slices.Contains(participants, uid) {
			continue
		}
		var valid bool
		err := q.QueryRow(r.Context(), `select exists(select 1 from memberships mm join space_divisions sd on sd.period_id=mm.period_id and sd.division_id=mm.division_id join users u on u.id=mm.user_id where sd.space_id=$1 and mm.user_id=$2 and mm.removed_at is null and u.disabled_at is null and u.kind='person')
			or ($3 and exists(select 1 from memberships mm join users u on u.id=mm.user_id where mm.period_id=$4 and mm.user_id=$2 and mm.role='kadiv' and mm.removed_at is null and u.disabled_at is null))`,
			m.SpaceID, uid, kind == api.MeetingPengurus, m.PeriodID).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			if kind == api.MeetingPengurus {
				return badRequest("Peserta rapat pengurus harus anggota BPH atau kadiv periode ini.")
			}
			return badRequest("Peserta harus merupakan anggota aktif ruang rapat.")
		}
		participants = append(participants, uid)
	}
	if req.NoteID != nil {
		n, err := s.store.Note(r.Context(), q, *req.NoteID, store.LockNone)
		if err != nil {
			return errNotFound
		}
		if n.SpaceID != m.SpaceID {
			return badRequest("Notulensi harus berada pada Space rapat yang sama.")
		}
		var linked bool
		if err := q.QueryRow(r.Context(), `select exists(select 1 from meetings where note_id=$1 and id<>$2)`, *req.NoteID, m.ID).Scan(&linked); err != nil {
			return err
		}
		if linked {
			return conflict("Catatan ini sudah menjadi notulen rapat lain.")
		}
		period, err := s.store.Period(r.Context(), q, m.PeriodID, store.LockNone)
		if err != nil {
			return err
		}
		if err := s.noteAccess(r.Context(), q, p, period, &n); err != nil {
			return err
		}
	}
	before := *m
	oldParticipants := slices.Clone(m.Participants)
	m.Title = req.Title
	m.Description = req.Description
	m.Location = req.Location
	m.JoinURL = req.JoinURL
	m.StartsAt = req.StartsAt.UTC()
	m.EndsAt = nil
	if req.EndsAt != nil {
		end := req.EndsAt.UTC()
		m.EndsAt = &end
	}
	m.TimeZone = req.TimeZone
	m.NoteID = req.NoteID
	m.ReminderMinutes = req.ReminderMinutes
	m.Cancelled = req.Cancelled
	m.Kind = kind
	m.UpdatedAt = s.now().UTC()
	m.Version++
	if err := s.store.SaveMeeting(r.Context(), q, *m, participants, create); err != nil {
		return err
	}
	if err := s.applyMeetingProker(r, q, p, m, req); err != nil {
		return err
	}
	if !create {
		if _, err := q.Exec(r.Context(), `update delivery_events set cancelled_at=$2 where source_kind='meeting' and source_id=$1 and cancelled_at is null`, m.ID, s.now()); err != nil {
			return err
		}
		if _, err := q.Exec(r.Context(), `update delivery_recipients d set status='cancelled' from delivery_events e where d.event_id=e.id and e.source_kind='meeting' and e.source_id=$1 and d.status='queued'`, m.ID); err != nil {
			return err
		}
	}
	if err := s.record(r, q, p, store.AuditEvent{Action: "meeting.saved", TargetType: "meeting", TargetID: &m.ID, PeriodID: &m.PeriodID, Before: before, After: *m}); err != nil {
		return err
	}
	notify := slices.Clone(participants)
	for _, person := range oldParticipants {
		if !slices.Contains(notify, person.UserID) {
			notify = append(notify, person.UserID)
		}
	}
	messageKey := "meeting.created"
	title := "Rapat baru: " + m.Title
	if !create {
		title = "Perubahan rapat: " + m.Title
		messageKey = "meeting.changed"
	}
	if m.Cancelled {
		title = "Rapat dibatalkan: " + m.Title
		messageKey = "meeting.cancelled"
	}
	eventID := id.New()
	if err := s.enqueue(r.Context(), q, "meeting-change:"+eventID.String(), "ping", eventID, m.Version, &m.SpaceID, title, meetingWhen(m.StartsAt.In(zoneOrWIB(m.TimeZone))), m.TimeZone, s.now(), notify, []string{"device", "whatsapp"}, deliveryMessage{Key: messageKey, Args: []string{m.Title, meetingWhen(m.StartsAt.In(zoneOrWIB(m.TimeZone)))}, RelatedKind: "meeting", RelatedID: m.ID}); err != nil {
		return err
	}
	return s.meetingRead(r, q, p, m)
}
func (s *Server) createMeeting(w http.ResponseWriter, r *http.Request, p *principal) error {
	if p.admin() {
		return errForbidden
	}
	var req api.MeetingRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := validateMeeting(&req); err != nil {
		return err
	}
	sid, err := pathID(r, "spaceId")
	if err != nil {
		return err
	}
	var out api.Meeting
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		sp, err := s.store.SpaceByID(r.Context(), q, sid)
		if err != nil {
			return err
		}
		period, err := s.store.Period(r.Context(), q, sp.PeriodID, store.LockUpdate)
		if err != nil {
			return err
		}
		if period.Status == api.PeriodClosed {
			return errPeriodClosed
		}
		if err := s.lockTaskAccounts(r.Context(), q, append(slices.Clone(req.Participants), p.User.ID)); err != nil {
			return err
		}
		if _, err := s.lockedAccount(r, q, p); err != nil {
			return err
		}
		view, err := s.spaceView(r.Context(), q, p, sid)
		if err != nil {
			return err
		}
		for _, role := range view.Roles {
			if slices.Contains(role.Capabilities, api.CapTasksManage) {
				out.OwnerDivisionID = role.DivisionID
				break
			}
		}
		if out.OwnerDivisionID == id.Nil {
			return errForbidden
		}
		out.ID = id.New()
		out.SpaceID = sid
		out.PeriodID = sp.PeriodID
		out.OrganizerID = p.User.ID
		out.CreatedAt = s.now().UTC()
		return s.fillMeeting(r, q, p, &out, req, true)
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}
func (s *Server) updateMeeting(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.MeetingRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := validateMeeting(&req); err != nil {
		return err
	}
	var out api.Meeting
	err := s.withMeetingAccounts(r, p, true, req.Participants, func(q store.Querier, m *api.Meeting) error {
		if err := s.fillMeeting(r, q, p, m, req, false); err != nil {
			return err
		}
		out = *m
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
func (s *Server) recordAttendance(w http.ResponseWriter, r *http.Request, p *principal) error {
	uid, err := pathID(r, "userId")
	if err != nil {
		return err
	}
	var req api.AttendanceRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if !slices.Contains([]string{"unrecorded", "present", "excused", "absent"}, req.Status) {
		return badRequest("Status kehadiran tidak valid.")
	}
	if req.Status != "present" && req.ArrivedAt != nil {
		return badRequest("Waktu datang hanya untuk peserta hadir.")
	}
	if req.Status == "present" && req.ArrivedAt != nil && req.ArrivedAt.After(s.now()) {
		return badRequest("Isi waktu datang aktual yang sudah terjadi.")
	}
	req.Note, err = text(req.Note, "catatan kehadiran", 0, 2000)
	if err != nil {
		return err
	}
	var out api.Meeting
	err = s.withMeeting(r, p, true, func(q store.Querier, m *api.Meeting) error {
		if m.OrganizerID != p.User.ID {
			return errForbidden
		}
		if m.Version != req.ExpectedVersion {
			return conflict("Rapat telah berubah. Muat ulang sebelum mencatat kehadiran.")
		}
		if req.Status == "present" && req.ArrivedAt == nil {
			// Hadir without a time: the meeting's start, once it has
			// started by the button (the shared timer) or by the clock.
			at, ok := meetingBegan(*m, s.now())
			if !ok {
				return conflict("Hadir bisa dicatat setelah rapat dimulai: tekan Mulai rapat, atau tunggu pukul " + m.StartsAt.In(zoneOrWIB(m.TimeZone)).Format("15.04") + ".")
			}
			req.ArrivedAt = &at
		}
		before := api.MeetingParticipant{}
		for _, person := range m.Participants {
			if person.UserID == uid {
				before = person
			}
		}
		tag, err := q.Exec(r.Context(), `update meeting_participants set arrived_at=$3,attendance_note=$4,attendance_status=$5,confirmed_by=$6 where meeting_id=$1 and user_id=$2`, m.ID, uid, req.ArrivedAt, req.Note, req.Status, p.User.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNotFound
		}
		// Attendance does not change schedule version or invalidate reminder slots.
		if err := s.record(r, q, p, store.AuditEvent{Action: "meeting.attendance", TargetType: "meeting", TargetID: &m.ID, PeriodID: &m.PeriodID, Before: before, After: map[string]any{"userId": uid, "attendance": req}}); err != nil {
			return err
		}
		if err := s.meetingRead(r, q, p, m); err != nil {
			return err
		}
		out = *m
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// meetingBegan is when the meeting began at now: the earlier of its
// scheduled start and the shared timer's start (Mulai rapat) among those
// already past; false while neither is.
func meetingBegan(m api.Meeting, now time.Time) (time.Time, bool) {
	var at time.Time
	if !m.StartsAt.After(now) {
		at = m.StartsAt
	}
	if m.Timer != nil && !m.Timer.StartedAt.After(now) && (at.IsZero() || m.Timer.StartedAt.Before(at)) {
		at = m.Timer.StartedAt
	}
	return at.UTC(), !at.IsZero()
}

// meetingRSVP keeps the caller's own answer to a meeting they are invited
// to: Hadir, Datang terlambat or Tidak bisa hadir, with a reason the
// organizer sees. It never touches the attendance the organizer records.
func (s *Server) meetingRSVP(w http.ResponseWriter, r *http.Request, p *principal) error {
	if p.admin() {
		return errForbidden
	}
	var req api.RSVPRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if !slices.Contains([]string{"", api.RSVPYes, api.RSVPLate, api.RSVPNo}, req.Status) {
		return badRequest("Jawaban kehadiran tidak valid.")
	}
	note, err := text(req.Note, "alasan", 0, 300)
	if err != nil {
		return err
	}
	if req.Status == "" || req.Status == api.RSVPYes {
		note = ""
	}
	var out api.Meeting
	err = s.withMeeting(r, p, false, func(q store.Querier, m *api.Meeting) error {
		period, err := s.store.Period(r.Context(), q, m.PeriodID, store.LockShare)
		if err != nil {
			return err
		}
		if period.Status == api.PeriodClosed {
			return errPeriodClosed
		}
		if m.Cancelled {
			return conflict("Rapat ini dibatalkan.")
		}
		ok, err := s.store.SetMeetingRSVP(r.Context(), q, m.ID, p.User.ID, req.Status, note, s.now().UTC())
		if err != nil {
			return err
		}
		if !ok {
			return errForbidden
		}
		if err := s.record(r, q, p, store.AuditEvent{Action: "meeting.rsvp", TargetType: "meeting", TargetID: &m.ID, PeriodID: &m.PeriodID, After: map[string]any{"rsvp": req.Status, "note": note}}); err != nil {
			return err
		}
		if err := s.meetingRead(r, q, p, m); err != nil {
			return err
		}
		out = *m
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// zoneOrWIB is the zone a space's times are shown in: its own, else WIB
// (Asia/Jakarta), never UTC.
func zoneOrWIB(zone string) *time.Location { return timeutil.Zone(zone) }

// MeetingCandidates exposes only names and stable account IDs within this
// shared space, without opening another division's private member directory.
func (s *Server) meetingCandidates(w http.ResponseWriter, r *http.Request, p *principal) error {
	sid, err := pathID(r, "spaceId")
	if err != nil {
		return err
	}
	out := []api.PersonRef{}
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		sp, err := s.store.SpaceByID(r.Context(), q, sid)
		if err != nil {
			return err
		}
		if _, err := s.store.Period(r.Context(), q, sp.PeriodID, store.LockShare); err != nil {
			return err
		}
		view, err := s.spaceView(r.Context(), q, p, sid)
		if err != nil {
			return err
		}
		if !slices.Contains(view.Capabilities, api.CapMembersRead) {
			return errForbidden
		}
		// BPH's space also offers every division's kadiv, for a Rapat
		// pengurus (MTG-06); other kinds still take members only. With
		// ?scope=space (the header's member chip, Beban kerja) it lists the
		// space's own members only, so it agrees with the Anggota tab.
		bph := sp.Kind == api.SpaceDivision && r.URL.Query().Get("scope") != "space" &&
			slices.ContainsFunc(sp.Divisions, func(d api.Division) bool { return d.Slug == "bph" })
		rows, err := q.Query(r.Context(), `select u.id,u.display_name from users u where u.disabled_at is null and u.kind='person' and (
				exists(select 1 from space_divisions sd join memberships m on m.period_id=sd.period_id and m.division_id=sd.division_id where sd.space_id=$1 and m.user_id=u.id and m.removed_at is null)
				or ($2 and exists(select 1 from memberships m where m.period_id=$3 and m.user_id=u.id and m.role='kadiv' and m.removed_at is null)))
			order by u.display_name,u.id`, sid, bph, sp.PeriodID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var person api.PersonRef
			if err := rows.Scan(&person.ID, &person.DisplayName); err != nil {
				return err
			}
			out = append(out, person)
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.PersonRef]{Items: out})
	return nil
}

// meetingWhen is a meeting's time as notices and messages write it, the
// app's Indonesian form: "5 Des 2026 · 08.00 WIB".
func meetingWhen(t time.Time) string {
	return fmt.Sprintf("%d %s %d · %02d.%02d %s", t.Day(), waMonths[t.Month()-1], t.Year(), t.Hour(), t.Minute(), t.Format("MST"))
}

// meetingKind returns the kind a meeting saves with: asked is the request's,
// empty keeping the meeting's own (or the space's default on create). A
// Rapat BPH or Rapat pengurus is held only in BPH's space; Medhum's are its
// shared space's (MTG-06).
func (s *Server) meetingKind(r *http.Request, q store.Querier, m api.Meeting, asked string, create bool) (string, error) {
	sp, err := s.store.SpaceByID(r.Context(), q, m.SpaceID)
	if err != nil {
		return "", err
	}
	bph := sp.Kind == api.SpaceDivision && slices.ContainsFunc(sp.Divisions, func(d api.Division) bool { return d.Slug == "bph" })
	kind := asked
	if kind == "" && !create && m.Kind != "" {
		kind = m.Kind
	}
	if kind == "" {
		kind = api.MeetingDivision
		if sp.Kind == api.SpaceShared {
			kind = api.MeetingMedhum
		}
	}
	switch {
	case (kind == api.MeetingBPH || kind == api.MeetingPengurus) && !bph:
		return "", badRequest("Rapat BPH dan rapat pengurus dibuat di Space BPH.")
	case kind == api.MeetingMedhum && sp.Kind != api.SpaceShared:
		return "", badRequest("Rapat Medhum dibuat di Space Medhum.")
	case kind == api.MeetingDivision && sp.Kind == api.SpaceShared:
		return "", badRequest("Rapat divisi dibuat di Space divisinya.")
	}
	return kind, nil
}
