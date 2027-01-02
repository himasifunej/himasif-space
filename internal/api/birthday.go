package api

import "github.com/himasifunej/himasif-space/internal/id"

// BirthdaySettings is scoped to a division and board period. Dates and clocks use WIB.
type BirthdaySettings struct {
	Enabled   bool    `json:"enabled"`
	Tomorrow  bool    `json:"tomorrow"`
	Empty     bool    `json:"empty"`
	AutoSync  bool    `json:"autoSync"`
	Time      string  `json:"time"`
	FollowUp  string  `json:"followUp"` // empty disables the follow-up
	Letter    string  `json:"letter"`
	GroupText string  `json:"groupText"`
	Managers  []id.ID `json:"managers"`
	Source    string  `json:"source"` // sheets or space
}

// BirthdaySyncCheck summarizes non-destructive Google Sheets diff detection.
// Sample entries must never include phone numbers.
type BirthdaySyncCheck struct {
	CheckedAt  string   `json:"checkedAt,omitempty"`
	HasChanges bool     `json:"hasChanges"`
	Added      int      `json:"added,omitempty"`
	Updated    int      `json:"updated,omitempty"`
	Removed    int      `json:"removed,omitempty"`
	Sample     []string `json:"sample,omitempty"`
	Error      string   `json:"error,omitempty"`
}

// BirthdayPerson is a birthday entry. Monitors (BPH) receive name, cohort,
// month-day, officer flag, link-opened time and confirmation time only; phone,
// ID, confirmer identity and greeting settings stay private to Kaderisasi.
type BirthdayPerson struct {
	ID          id.ID  `json:"id"`
	Name        string `json:"name"`
	Cohort      string `json:"cohort"`
	MonthDay    string `json:"monthDay"`        // MM-DD
	Phone       string `json:"phone,omitempty"` // digits with country code; never for monitors
	Officer     bool   `json:"officer"`         // excluded from Kaderisasi
	OpenedAt    string `json:"openedAt,omitempty"`
	ConfirmedBy string `json:"confirmedBy,omitempty"`
	ConfirmedAt string `json:"confirmedAt,omitempty"`
}
type BirthdayDelivery struct {
	At       string `json:"at"`
	Status   string `json:"status"`
	FollowUp bool   `json:"followUp"`
}
type BirthdayDashboard struct {
	History        []BirthdayDelivery `json:"history,omitempty"`
	SendingAllowed bool               `json:"sendingAllowed"`
	Settings       BirthdaySettings   `json:"settings"`
	People         []BirthdayPerson   `json:"people"`
	Today          string             `json:"today"` // YYYY-MM-DD
	CanEdit        bool               `json:"canEdit"`
	CanManage      bool               `json:"canManage"`
	CanConfirm     bool               `json:"canConfirm"`
	LastSync       string             `json:"lastSync"`
	LastSend       string             `json:"lastSend"`
	SyncCheck      *BirthdaySyncCheck `json:"syncCheck,omitempty"`
}
type BirthdayAction struct {
	Action   string            `json:"action"` // settings, managers, confirm, sync, checkSync, promote, savePerson, deletePerson
	Settings *BirthdaySettings `json:"settings,omitempty"`
	PersonID id.ID             `json:"personId,omitempty"`
	Person   *BirthdayPerson   `json:"person,omitempty"`
	Date     string            `json:"date,omitempty"`
}
