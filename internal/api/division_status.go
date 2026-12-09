package api

import (
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
)

// DivisionStatus is how far a division of a period is set up (canvas
// 41d6f8ca44ca, design #10 A): its kadiv, the kadiv's onboarding, the
// division's WhatsApp bot, its members and invitations. Status only: no
// QR, no phone number, no group ID. The admin reads every division's
// (GET /api/periods/{p}/division-status); a kadiv, or who holds
// whatsapp.manage, reads their own (GET …/divisions/{d}/setup-status).
type DivisionStatus struct {
	DivisionID   id.ID  `json:"divisionId"`
	DivisionName string `json:"divisionName"`
	DivisionSlug string `json:"divisionSlug"`
	// Kadiv is the division's kadiv, nil while none is assigned.
	Kadiv *PersonRef `json:"kadiv,omitempty"`
	// KadivJabatan is the kadiv's BPH title (Ketua Umum), if any.
	KadivJabatan string `json:"kadivJabatan,omitempty"`
	// KadivWelcomeAt is when the kadiv finished Ace's welcome
	// (OnboardWelcome); KadivHandoverAt when they finished the handover
	// guide (OnboardHandover).
	KadivWelcomeAt  *time.Time `json:"kadivWelcomeAt,omitempty"`
	KadivHandoverAt *time.Time `json:"kadivHandoverAt,omitempty"`
	// KadivWhatsAppLinked tells whether the kadiv linked their WhatsApp in
	// the period.
	KadivWhatsAppLinked bool `json:"kadivWhatsappLinked"`
	// PendingKadivInvite tells whether a kadiv invitation of the division
	// still waits to be accepted.
	PendingKadivInvite bool `json:"pendingKadivInvite"`
	// BotStatus is the status of the division's WhatsApp connection
	// (connected, connecting, pairing, needs_pairing, disconnected), or
	// BotNone when the division has none.
	BotStatus string `json:"botStatus"`
	// Groups counts the division's Spaces mapped to a WhatsApp group.
	Groups int `json:"groups"`
	// TestMessageSentAt is when a test message last went to the division's
	// group. Absent until the server records one (Siapkan divisi, P1b).
	TestMessageSentAt *time.Time `json:"testMessageSentAt,omitempty"`
	// Members counts the active members, kadiv included; MembersWhatsApp
	// those who linked a WhatsApp number in the period.
	Members         int `json:"members"`
	MembersWhatsApp int `json:"membersWhatsapp"`
	// Invitations of the division by status: still waiting, expired
	// without an answer, accepted.
	InvitationsPending  int `json:"invitationsPending"`
	InvitationsExpired  int `json:"invitationsExpired"`
	InvitationsAccepted int `json:"invitationsAccepted"`
}

// BotNone is DivisionStatus.BotStatus of a division without a connection.
const BotNone = "none"

// DivisionStatusList is the admin's table of a period.
type DivisionStatusList struct {
	PeriodID id.ID            `json:"periodId"`
	Items    []DivisionStatus `json:"items"`
}

// Division setup steps, as SetupSteps lists them.
const (
	SetupKadiv    = "kadiv"
	SetupKadivWA  = "kadivWhatsapp"
	SetupBot      = "bot"
	SetupGroup    = "group"
	SetupTest     = "test"
	SetupInvite   = "invite"
	SetupFinished = "done"
)

// SetupStep is one step of setting a division up. Optional steps never
// hold back NextStep.
type SetupStep struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Done     bool   `json:"done"`
	Optional bool   `json:"optional,omitempty"`
}

// BotConnected reports whether the division's bot is connected.
func (d DivisionStatus) BotConnected() bool { return d.BotStatus == "connected" }

// SetupSteps are the steps of the division's setup, in order: a kadiv,
// the bot (QR), its group, a test message, and, optional, the kadiv's own
// WhatsApp and members invited. The kadiv's checklist (Siapkan divisi) and
// the admin's table both read them.
func (d DivisionStatus) SetupSteps() []SetupStep {
	kadiv := "Tetapkan kadiv"
	if d.Kadiv == nil && d.PendingKadivInvite {
		kadiv = "Tunggu kadiv menerima undangan"
	}
	bot := "Hubungkan bot divisi (pindai QR)"
	if d.BotStatus == "needs_pairing" || d.BotStatus == "disconnected" {
		bot = "Bot terputus: pindai ulang"
	}
	return []SetupStep{
		{Key: SetupKadiv, Label: kadiv, Done: d.Kadiv != nil},
		{Key: SetupBot, Label: bot, Done: d.BotConnected()},
		{Key: SetupGroup, Label: "Pilih grup WhatsApp", Done: d.Groups > 0},
		{Key: SetupTest, Label: "Kirim pesan uji", Done: d.TestMessageSentAt != nil},
		// Linking needs the division's bot; it is the kadiv's own step of
		// onboarding, not the division's, so it never holds NextStep back.
		{Key: SetupKadivWA, Label: "Kadiv menautkan WhatsApp-nya", Done: d.Kadiv != nil && d.KadivWhatsAppLinked, Optional: true},
		{Key: SetupInvite, Label: "Undang anggota", Done: d.Members > 1 || d.InvitationsPending+d.InvitationsAccepted > 0, Optional: true},
	}
}

// NextStep is the first required step not done, or SetupFinished
// ("Selesai") when every required one is.
func (d DivisionStatus) NextStep() SetupStep {
	for _, s := range d.SetupSteps() {
		if !s.Done && !s.Optional {
			return s
		}
	}
	return SetupStep{Key: SetupFinished, Label: "Selesai", Done: true}
}

// SetupProgress counts the required steps done and all required steps.
func (d DivisionStatus) SetupProgress() (done, total int) {
	for _, s := range d.SetupSteps() {
		if s.Optional {
			continue
		}
		total++
		if s.Done {
			done++
		}
	}
	return done, total
}
