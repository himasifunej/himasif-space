package api

import (
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
)

// Refleksi periode (#114, owner's decisions of 11 Dec 2026). Twice a period
// Kaderisasi or BPH opens a round (awal, after the mankep is shared; akhir)
// with a deadline and fixed questions. A reflection carries the member's
// name: Kaderisasi, BPH and the kadiv of the member's division read it.
// The member reads and changes their own while the round is open.

const (
	ReflectionAwal  = "awal"
	ReflectionAkhir = "akhir"
)

type ReflectionQuestion struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type ReflectionAnswer struct {
	QuestionID string `json:"questionId"`
	Text       string `json:"text"`
}

type ReflectionRound struct {
	ID        id.ID                `json:"id"`
	PeriodID  id.ID                `json:"periodId"`
	Kind      string               `json:"kind"`
	Title     string               `json:"title"`
	Questions []ReflectionQuestion `json:"questions"`
	OpensAt   time.Time            `json:"opensAt"`
	ClosesAt  time.Time            `json:"closesAt"`
	TimeZone  string               `json:"timeZone"`
	// Open: now is between OpensAt and ClosesAt.
	Open      bool      `json:"open"`
	CreatedBy PersonRef `json:"createdBy"`
	// Submitted and Expected count reflections and the members expected to
	// fill one; only for those who may see the recap.
	Submitted int `json:"submitted,omitempty"`
	Expected  int `json:"expected,omitempty"`
	// Mine is the caller's own reflection, if any.
	Mine *Reflection `json:"mine,omitempty"`
}

type Reflection struct {
	ID          id.ID              `json:"id"`
	RoundID     id.ID              `json:"roundId"`
	Author      PersonRef          `json:"author"`
	Divisions   []string           `json:"divisions"`
	Answers     []ReflectionAnswer `json:"answers"`
	Via         string             `json:"via,omitempty"`
	SubmittedAt time.Time          `json:"submittedAt"`
	UpdatedAt   time.Time          `json:"updatedAt"`
	// Editable: the caller wrote it and the round is open.
	Editable bool `json:"editable"`
}

// ReflectionOverview is GET /api/periods/{periodId}/reflections: what the
// caller sees of refleksi in the period.
type ReflectionOverview struct {
	Kaderisasi *Division `json:"kaderisasi,omitempty"`
	// CanManage: opens and changes rounds (Kaderisasi, BPH).
	CanManage bool `json:"canManage"`
	// CanRead: reads reflections of others (Kaderisasi, BPH, a kadiv).
	CanRead bool              `json:"canRead"`
	Rounds  []ReflectionRound `json:"rounds"`
	// Notice says who reads a reflection; shown above the form.
	Notice string `json:"notice"`
}

type ReflectionRoundRequest struct {
	Kind      string               `json:"kind"`
	Title     string               `json:"title,omitempty"`
	Questions []ReflectionQuestion `json:"questions,omitempty"`
	OpensAt   *time.Time           `json:"opensAt,omitempty"`
	ClosesAt  time.Time            `json:"closesAt"`
}

type ReflectionRoundUpdate struct {
	Title     *string               `json:"title,omitempty"`
	Questions *[]ReflectionQuestion `json:"questions,omitempty"`
	ClosesAt  *time.Time            `json:"closesAt,omitempty"`
	// CloseNow ends the round now.
	CloseNow bool `json:"closeNow,omitempty"`
}

type ReflectionSubmit struct {
	Answers []ReflectionAnswer `json:"answers"`
}

// ReflectionRecap is who has and has not filled a round, for Kaderisasi and
// BPH (every member of the period) and a kadiv (their division).
type ReflectionRecap struct {
	Round     ReflectionRound        `json:"round"`
	People    []ReflectionRecapEntry `json:"people"`
	Submitted int                    `json:"submitted"`
	Total     int                    `json:"total"`
}

type ReflectionRecapEntry struct {
	Person       PersonRef  `json:"person"`
	Divisions    []string   `json:"divisions"`
	SubmittedAt  *time.Time `json:"submittedAt,omitempty"`
	ReflectionID *id.ID     `json:"reflectionId,omitempty"`
}

// ReflectionSettings: which division is Kaderisasi, and the questions a
// new round starts with. Kaderisasi is set by the organization admin;
// the questions by Kaderisasi and BPH.
type ReflectionSettings struct {
	KaderisasiDivisionID *id.ID               `json:"kaderisasiDivisionId,omitempty"`
	Kaderisasi           *Division            `json:"kaderisasi,omitempty"`
	QuestionsAwal        []ReflectionQuestion `json:"questionsAwal"`
	QuestionsAkhir       []ReflectionQuestion `json:"questionsAkhir"`
}

type ReflectionSettingsUpdate struct {
	// KaderisasiDivisionID: the admin only; Nil clears it (back to the slug).
	KaderisasiDivisionID *id.ID                `json:"kaderisasiDivisionId,omitempty"`
	QuestionsAwal        *[]ReflectionQuestion `json:"questionsAwal,omitempty"`
	QuestionsAkhir       *[]ReflectionQuestion `json:"questionsAkhir,omitempty"`
}

// ReflectionNotice is said wherever a reflection is filled: in the form and
// in every answer of the AI tool isi_refleksi.
const ReflectionNotice = "Jawabanmu masuk ke Refleksi HIMASIF Space, tidak anonim, dan bisa dibaca Divisi Kaderisasi, kadiv divisimu, dan BPH."

// DefaultReflectionQuestions are the questions of a round when Kaderisasi
// has set none.
var DefaultReflectionQuestions = map[string][]ReflectionQuestion{
	ReflectionAwal: {
		{ID: "q1", Text: "Apa yang kamu rasakan atau khawatirkan dengan mankep-mu?"},
		{ID: "q2", Text: "Bagian mana yang paling kamu nantikan?"},
		{ID: "q3", Text: "Dukungan apa yang kamu butuhkan dari pengurus lain?"},
	},
	ReflectionAkhir: {
		{ID: "q1", Text: "Beban terberatmu periode ini di mana?"},
		{ID: "q2", Text: "Apa yang seharusnya berbeda?"},
		{ID: "q3", Text: "Apa yang ingin kamu sampaikan untuk pengurus berikutnya?"},
	},
}
