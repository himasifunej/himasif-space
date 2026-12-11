package api

import (
	"github.com/himasifunej/himasif-space/internal/id"
	"time"
)

type MeetingParticipant struct {
	UserID           id.ID      `json:"userId"`
	DisplayName      string     `json:"displayName"`
	ArrivedAt        *time.Time `json:"arrivedAt,omitempty"`
	AttendanceStatus string     `json:"attendanceStatus"`
	AttendanceNote   string     `json:"attendanceNote"`
	ConfirmedBy      *id.ID     `json:"confirmedBy,omitempty"`
	// RSVP is the participant's own answer beforehand: "" (none yet),
	// RSVPYes, RSVPLate or RSVPNo, with a reason for the organizer.
	RSVP     string `json:"rsvp,omitempty"`
	RSVPNote string `json:"rsvpNote,omitempty"`
}

// A participant's answer to a meeting.
const (
	RSVPYes  = "yes"
	RSVPLate = "late"
	RSVPNo   = "no"
)

// RSVPRequest is the caller's own answer; Status "" withdraws it.
type RSVPRequest struct {
	Status string `json:"status"`
	Note   string `json:"note,omitempty"`
}

type Meeting struct {
	ID              id.ID      `json:"id"`
	PeriodID        id.ID      `json:"periodId"`
	SpaceID         id.ID      `json:"spaceId"`
	OwnerDivisionID id.ID      `json:"ownerDivisionId"`
	OrganizerID     id.ID      `json:"organizerId"`
	Title           string     `json:"title"`
	Description     string     `json:"description"`
	Location        string     `json:"location"`
	JoinURL         string     `json:"joinUrl"`
	StartsAt        time.Time  `json:"startsAt"`
	EndsAt          *time.Time `json:"endsAt"`
	TimeZone        string     `json:"timeZone"`
	NoteID          *id.ID     `json:"noteId,omitempty"`
	// Kind is the kind of meeting (MTG-06): division, medhum, bph or
	// pengurus. Older servers leave it out.
	Kind            string               `json:"kind,omitempty"`
	Cancelled       bool                 `json:"cancelled"`
	ReminderMinutes []int                `json:"reminderMinutes"`
	Participants    []MeetingParticipant `json:"participants"`
	Version         int64                `json:"version"`
	CreatedAt       time.Time            `json:"createdAt"`
	UpdatedAt       time.Time            `json:"updatedAt"`
	CanManage       bool                 `json:"canManage"`
	// Timer is the shared meeting timer (stage T2), nil while none runs.
	// TimerVersion counts its changes; an action carries it as
	// ExpectedVersion. It is apart from Version, so running the timer
	// never conflicts with editing the meeting.
	Timer        *MeetingTimer `json:"timer,omitempty"`
	TimerVersion int64         `json:"timerVersion"`
	// CanRunTimer: the caller may start and steer the timer (the meeting's
	// manager, or who may edit its note).
	CanRunTimer bool `json:"canRunTimer"`
	// Proker is the proker this meeting or eval belongs to, and Notetaker
	// its notulen, chosen per meeting from anyone of the period (1.1).
	Proker    *ProkerRef `json:"proker,omitempty"`
	Notetaker *PersonRef `json:"notetaker,omitempty"`
}

type MeetingRequest struct {
	Title           string     `json:"title"`
	Description     string     `json:"description"`
	Location        string     `json:"location"`
	JoinURL         string     `json:"joinUrl"`
	StartsAt        time.Time  `json:"startsAt"`
	EndsAt          *time.Time `json:"endsAt"`
	TimeZone        string     `json:"timeZone"`
	NoteID          *id.ID     `json:"noteId,omitempty"`
	Participants    []id.ID    `json:"participants"`
	ReminderMinutes []int      `json:"reminderMinutes"`
	Cancelled       bool       `json:"cancelled"`
	// Kind: empty keeps the meeting's kind (its default on create).
	Kind            string `json:"kind,omitempty"`
	ExpectedVersion int64  `json:"expectedVersion"`
	// ProkerID and NotetakerID (1.1). Nil keeps the meeting's (older
	// clients send neither); the zero ID removes it. A meeting given a
	// proker without a note gets one, linked to the proker.
	ProkerID    *id.ID `json:"prokerId,omitempty"`
	NotetakerID *id.ID `json:"notetakerId,omitempty"`
}

// AttendanceRequest records one participant. ArrivedAt is for present
// only; left out, the server takes when the meeting began (Mulai rapat or
// its scheduled start, the earlier one past) and refuses before either.
type AttendanceRequest struct {
	Status          string     `json:"status"`
	ArrivedAt       *time.Time `json:"arrivedAt,omitempty"`
	Note            string     `json:"note"`
	ExpectedVersion int64      `json:"expectedVersion"`
}

// Kinds of meeting (MTG-06). bph and pengurus are held in the BPH space;
// pengurus also invites the kadiv of every division.
const (
	MeetingDivision = "division"
	MeetingMedhum   = "medhum"
	MeetingBPH      = "bph"
	MeetingPengurus = "pengurus"
)

// MonitorMeeting is one meeting on the cross-division timeline of BPH.
type MonitorMeeting struct {
	ID        id.ID      `json:"id"`
	SpaceID   id.ID      `json:"spaceId"`
	SpaceName string     `json:"spaceName"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	StartsAt  time.Time  `json:"startsAt"`
	EndsAt    *time.Time `json:"endsAt,omitempty"`
	TimeZone  string     `json:"timeZone"`
	Cancelled bool       `json:"cancelled"`
	NoteID    *id.ID     `json:"noteId,omitempty"`
	NoteTitle string     `json:"noteTitle,omitempty"`
}
