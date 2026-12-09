package api

import (
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
)

// Siapkan divisi (1.0.4): the kadiv's setup of a division in a period, as
// the server derives it from real state, never from clicks. Ace, the banner
// and the checklist show it; the admin's status table reads the same.

// Setup steps, in the order Ace suggests them; any order is allowed.
const (
	SetupStepOwnWA   = "wa-sendiri"
	SetupStepBot     = "bot"
	SetupStepGroup   = "grup"
	SetupStepTest    = "pesan-uji"
	SetupStepInvite  = "undang"
	SetupTestMessage = "Pesan uji dari Space: bot divisi sudah terhubung ke grup ini. Pengingat tugas dan rapat akan dikirim ke sini. Tidak perlu dibalas."
)

// DivisionSetup is a division's setup in a period
// (GET /api/periods/{periodId}/divisions/{divisionId}/setup). The kadiv,
// or whoever holds whatsapp.manage there, and the org admin may read it;
// it carries no QR, number or session.
type DivisionSetup struct {
	PeriodID     id.ID  `json:"periodId"`
	DivisionID   id.ID  `json:"divisionId"`
	DivisionName string `json:"divisionName"`
	// KadivID is the division's kadiv now, if any; KadivWhatsAppLinked
	// tells whether that kadiv linked a WhatsApp number in the period.
	KadivID             *id.ID `json:"kadivId,omitempty"`
	KadivName           string `json:"kadivName,omitempty"`
	KadivWhatsAppLinked bool   `json:"kadivWhatsappLinked"`
	// OwnWhatsAppLinked is the caller's own link (step 1 for a kadiv).
	OwnWhatsAppLinked bool `json:"ownWhatsappLinked"`
	// ConnectionID is the division's bot, if made. BotStatus is the
	// bridge's last reported status (connected, pairing, needs_pairing…).
	ConnectionID *id.ID `json:"connectionId,omitempty"`
	BotStatus    string `json:"botStatus"`
	BotConnected bool   `json:"botConnected"`
	// GroupName is the WhatsApp group mapped to the division's own Space.
	GroupID   *id.ID `json:"groupId,omitempty"`
	GroupName string `json:"groupName,omitempty"`
	// TestMessageSentAt is when the test message to that group was queued;
	// TestMessageStatus is its delivery (queued, accepted, delivered…).
	TestMessageSentAt *time.Time `json:"testMessageSentAt,omitempty"`
	TestMessageStatus string     `json:"testMessageStatus,omitempty"`
	// Members are the division's active members besides the kadiv;
	// PendingInvitations the invitations still open.
	Members            int `json:"members"`
	PendingInvitations int `json:"pendingInvitations"`
	// Alert is the open bot alert (disconnected, banned), if any.
	Alert *WAAlert `json:"alert,omitempty"`
	// KadivOnboarded: the mandatory steps are done (kadiv's own WhatsApp,
	// bot connected, group chosen, test message sent). Inviting members is
	// optional.
	KadivOnboarded bool `json:"kadivOnboarded"`
}

// Done reports whether a setup step is done, by its key.
func (d DivisionSetup) Done(step string) bool {
	switch step {
	case SetupStepOwnWA:
		return d.OwnWhatsAppLinked
	case SetupStepBot:
		return d.BotConnected
	case SetupStepGroup:
		return d.GroupID != nil
	case SetupStepTest:
		return d.TestMessageSentAt != nil
	case SetupStepInvite:
		return d.Members > 0 || d.PendingInvitations > 0
	}
	return false
}

// Mandatory reports whether the steps a kadiv must do are done; the same
// as KadivOnboarded, but for the caller's own WhatsApp.
func (d DivisionSetup) Mandatory() bool {
	return d.OwnWhatsAppLinked && d.BotConnected && d.GroupID != nil && d.TestMessageSentAt != nil
}

// WATestMessageRequest asks the bot to send the fixed test text
// (SetupTestMessage) to a mapped group; GroupID empty uses the group of the
// division's own Space.
type WATestMessageRequest struct {
	GroupID id.ID `json:"groupId"`
}

// WATestMessage is the test message queued.
type WATestMessage struct {
	GroupID   id.ID     `json:"groupId"`
	GroupName string    `json:"groupName"`
	OutboxID  id.ID     `json:"outboxId"`
	SentAt    time.Time `json:"sentAt"`
	Status    string    `json:"status"`
}

// WAAlert is a division's bot that dropped out: Status is what the bridge
// reported (needs_pairing after a logout, ban or replaced session; failed),
// Reason its words. Open until the bot is connected again.
type WAAlert struct {
	ID           id.ID      `json:"id"`
	ConnectionID id.ID      `json:"connectionId"`
	PeriodID     id.ID      `json:"periodId"`
	DivisionID   id.ID      `json:"divisionId"`
	DivisionName string     `json:"divisionName"`
	Status       string     `json:"status"`
	Reason       string     `json:"reason"`
	RaisedAt     time.Time  `json:"raisedAt"`
	ResolvedAt   *time.Time `json:"resolvedAt,omitempty"`
}

// CarryOverRequest copies a division's setup from an earlier period into
// this one (POST /api/periods/{periodId}/carry-over), admin only.
type CarryOverRequest struct {
	FromPeriodID id.ID `json:"fromPeriodId"`
}

// CarryOver says what a carry-over copied; run again, it copies nothing
// twice (all zero).
type CarryOver struct {
	FromPeriodID     id.ID `json:"fromPeriodId"`
	ToPeriodID       id.ID `json:"toPeriodId"`
	WAConnections    int   `json:"waConnections"`
	WAGroups         int   `json:"waGroups"`
	CustomRoles      int   `json:"customRoles"`
	NoteTemplates    int   `json:"noteTemplates"`
	ReminderPolicies int   `json:"reminderPolicies"`
}
