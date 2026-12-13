package api

import (
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// List hari-H (#114): a division's checklist for one proker or event, in
// two parts, checked together from phones. Only the division sees it.

const (
	HariHPersiapan = "persiapan"
	HariHPulang    = "pulang"
)

type HariHItem struct {
	ID        id.ID      `json:"id"`
	Section   string     `json:"section"`
	Text      string     `json:"text"`
	Quantity  int        `json:"quantity,omitempty"`
	Owner     *PersonRef `json:"owner,omitempty"`
	OwnerName string     `json:"ownerName,omitempty"`
	PIC       *PersonRef `json:"pic,omitempty"`
	PICName   string     `json:"picName,omitempty"`
	Position  int        `json:"position"`
	CheckedAt *time.Time `json:"checkedAt,omitempty"`
	CheckedBy *PersonRef `json:"checkedBy,omitempty"`
}

type HariHList struct {
	ID         id.ID          `json:"id"`
	PeriodID   id.ID          `json:"periodId"`
	DivisionID id.ID          `json:"divisionId"`
	Title      string         `json:"title"`
	Proker     string         `json:"proker,omitempty"`
	EventOn    *timeutil.Date `json:"eventOn,omitempty"`
	MeetingID  *id.ID         `json:"meetingId,omitempty"`
	CopiedFrom *id.ID         `json:"copiedFrom,omitempty"`
	// NoteID is the list's note of kind list_hari_h (#121): the list is
	// shown and checked inside it. Empty when the division has no Space.
	NoteID    *id.ID    `json:"noteId,omitempty"`
	CreatedBy PersonRef `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	Archived  bool      `json:"archived,omitempty"`
	Total     int       `json:"total"`
	Checked   int       `json:"checked"`
	// Items: only when one list is read.
	Items []HariHItem `json:"items,omitempty"`
}

type HariHListRequest struct {
	Title     string         `json:"title"`
	Proker    string         `json:"proker,omitempty"`
	EventOn   *timeutil.Date `json:"eventOn,omitempty"`
	MeetingID *id.ID         `json:"meetingId,omitempty"`
	// CopyFrom copies the items of an earlier list of the division,
	// unchecked.
	CopyFrom *id.ID             `json:"copyFrom,omitempty"`
	Items    []HariHItemRequest `json:"items,omitempty"`
}

type HariHListUpdate struct {
	Title    *string        `json:"title,omitempty"`
	Proker   *string        `json:"proker,omitempty"`
	EventOn  *timeutil.Date `json:"eventOn,omitempty"`
	Archived *bool          `json:"archived,omitempty"`
}

type HariHItemRequest struct {
	Section   string `json:"section"`
	Text      string `json:"text"`
	Quantity  int    `json:"quantity,omitempty"`
	OwnerID   *id.ID `json:"ownerId,omitempty"`
	OwnerName string `json:"ownerName,omitempty"`
	PICID     *id.ID `json:"picId,omitempty"`
	PICName   string `json:"picName,omitempty"`
}

type HariHItemsRequest struct {
	Items []HariHItemRequest `json:"items"`
}

type HariHCheck struct {
	Checked bool `json:"checked"`
}
