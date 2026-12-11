package api

import (
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
)

// Kinds of note (1.1, owner's decision of 11 Dec 2026). A note without a
// kind is "". More kinds may be added; a client shows an unknown kind by
// its value. Refleksi and List hari-H are filled by their own features
// (#114), which make notes of these kinds through the same table.
const (
	NoteKindNone      = ""
	NoteKindPribadi   = "pribadi"
	NoteKindProker    = "proker"
	NoteKindRapat     = "rapat"
	NoteKindListHariH = "list_hari_h"
	NoteKindRefleksi  = "refleksi"
)

// NoteKinds are the kinds this build knows, in the order a picker shows.
var NoteKinds = []string{NoteKindPribadi, NoteKindProker, NoteKindRapat, NoteKindListHariH, NoteKindRefleksi}

// NoteKindLabel is the Indonesian name of a kind.
func NoteKindLabel(kind string) string {
	switch kind {
	case NoteKindPribadi:
		return "Pribadi"
	case NoteKindProker:
		return "Proker"
	case NoteKindRapat:
		return "Rapat/Notulensi"
	case NoteKindListHariH:
		return "List hari-H"
	case NoteKindRefleksi:
		return "Refleksi"
	case NoteKindNone:
		return "Tanpa jenis"
	}
	return kind
}

// ValidNoteKind reports whether kind is a kind this build knows ("" too).
func ValidNoteKind(kind string) bool {
	if kind == NoteKindNone {
		return true
	}
	for _, k := range NoteKinds {
		if k == kind {
			return true
		}
	}
	return false
}

// Who may read a note. Division is what every note was before 1.1 ("Hanya
// divisi ini": the Space's members). "Publik lewat tautan" is a separate
// link (NotePublicLink), not a visibility.
const (
	NoteVisibilityPrivate  = "private"
	NoteVisibilityDivision = "division"
	NoteVisibilityPengurus = "pengurus"
)

// NoteVisibilities in the order a picker shows.
var NoteVisibilities = []string{NoteVisibilityPrivate, NoteVisibilityDivision, NoteVisibilityPengurus}

// NoteVisibilityLabel is the Indonesian name of a visibility.
func NoteVisibilityLabel(v string) string {
	switch v {
	case NoteVisibilityPrivate:
		return "Pribadi"
	case NoteVisibilityDivision, "":
		return "Hanya divisi ini"
	case NoteVisibilityPengurus:
		return "Semua pengurus"
	}
	return v
}

// ValidNoteVisibility reports whether v is a known visibility.
func ValidNoteVisibility(v string) bool {
	return v == NoteVisibilityPrivate || v == NoteVisibilityDivision || v == NoteVisibilityPengurus
}

// BlockSource marks a block an AI wrote (1.1). Kind is "ai"; Name is the
// AI connection's name ("Muse"); At is when it was written. An AI never
// overwrites what people wrote: it adds blocks with a source.
type BlockSource struct {
	Kind         string    `json:"kind"`
	Name         string    `json:"name"`
	ConnectionID *id.ID    `json:"connectionId,omitempty"`
	At           time.Time `json:"at"`
}

// BlockSourceAI is BlockSource.Kind for an AI.
const BlockSourceAI = "ai"

// NoteMetaRequest changes a note's kind, visibility and proker
// (PUT /api/notes/{id}/meta). A nil field keeps the value; ClearProker
// removes the proker.
type NoteMetaRequest struct {
	Kind        *string `json:"kind,omitempty"`
	Visibility  *string `json:"visibility,omitempty"`
	ProkerID    *id.ID  `json:"prokerId,omitempty"`
	ClearProker bool    `json:"clearProker,omitempty"`
}

// ProkerRef names a proker on a note or a meeting.
type ProkerRef struct {
	ID   id.ID  `json:"id"`
	Name string `json:"name"`
}

// Proker is a program kerja of a period (1.1). It is made by the kadiv of
// its organising division; its main note (NoteID) is made with it. Every
// meeting or eval of the proker has a note of its own (Meeting.ProkerID).
type Proker struct {
	ID              id.ID      `json:"id"`
	PeriodID        id.ID      `json:"periodId"`
	OwnerDivisionID id.ID      `json:"ownerDivisionId"`
	DivisionName    string     `json:"divisionName"`
	Name            string     `json:"name"`
	Chair           *PersonRef `json:"chair,omitempty"`
	NoteID          *id.ID     `json:"noteId,omitempty"`
	CreatedBy       PersonRef  `json:"createdBy"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	// Meetings is how many meetings and evals the proker has.
	Meetings int `json:"meetings"`
	// CanManage: the caller may rename it and change its chair.
	CanManage bool `json:"canManage"`
}

// ProkerRequest makes or changes a proker. DivisionID is the organising
// division (on create; the caller must be its kadiv). Visibility is the
// main note's (default pengurus).
type ProkerRequest struct {
	Name       string `json:"name"`
	DivisionID id.ID  `json:"divisionId,omitempty"`
	ChairID    *id.ID `json:"chairId,omitempty"`
	Visibility string `json:"visibility,omitempty"`
}

// NoteUndoResult answers undoing an AI change to a note.
type NoteUndoResult struct {
	Note Note `json:"note"`
}

// TrashedNote is a deleted note as GET /api/periods/{p}/notes/trash lists
// it (the same fields the server writes).
type TrashedNote struct {
	ID         id.ID     `json:"id"`
	SpaceID    id.ID     `json:"spaceId"`
	Title      string    `json:"title"`
	Kind       string    `json:"kind,omitempty"`
	Visibility string    `json:"visibility"`
	DeletedAt  time.Time `json:"deletedAt"`
	CanRestore bool      `json:"canRestore"`
}
