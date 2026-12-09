package api

import (
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
	"time"
)

const (
	TaskTodo      = "todo"
	TaskDoing     = "doing"
	TaskSubmitted = "submitted"
	TaskDone      = "done"
	TaskCancelled = "cancelled"
	MatchNone     = "none"
	MatchPending  = "pending"
	MatchVerified = "verified"
	MatchRejected = "rejected"
)

type PersonRef struct {
	ID          id.ID  `json:"id"`
	DisplayName string `json:"displayName"`
}
type TaskPermissions struct {
	Manage   bool `json:"manage"`
	Progress bool `json:"progress"`
	Comment  bool `json:"comment"`
	Help     bool `json:"help"`
	Review   bool `json:"review"`
	// SelfReview: the reviewer may also approve their own submission, as
	// a kadiv of the task's division or an organization admin may. Others
	// wait for another reviewer. Older servers leave it out (false).
	SelfReview bool `json:"selfReview,omitempty"`
	// ReviewSide: on a Medhum design task, the side the caller reviews
	// from ("humas" or "mediatek"); the shared ACC (PRD MED-10). Empty
	// elsewhere and on older servers.
	ReviewSide string `json:"reviewSide,omitempty"`
	// Forward: the caller may forward this unfinished task to a newer
	// period, where they manage tasks (PER-06). Older servers leave it
	// out (false).
	Forward bool `json:"forward,omitempty"`
}

// SelfApprovedReason is the review reason of a submission its own
// submitter approved, when they give none: the history says so.
const SelfApprovedReason = "Disetujui sendiri"

// Task is one canonical object projected into authorized spaces and jobdesk.
// Exactly one of DeadlineDate/DeadlineAt is present; date-only stays date-only.
type Task struct {
	LocalPending    bool    `json:"-"`
	ID              id.ID   `json:"id"`
	PeriodID        id.ID   `json:"periodId"`
	OwnerDivisionID id.ID   `json:"ownerDivisionId"`
	SpaceIDs        []id.ID `json:"spaceIds"`
	// Numbers is the task's number (#T12) in each of its Spaces, by Space
	// ID. Absent from servers before Tahap 6a.
	Numbers          map[string]int64    `json:"numbers,omitempty"`
	Title            string              `json:"title"`
	Description      string              `json:"description"`
	ExpectedOutput   string              `json:"expectedOutput"`
	Category         string              `json:"category"`
	Assignee         PersonRef           `json:"assignee"`
	Participants     []PersonRef         `json:"participants"`
	PlannedStartDate *timeutil.Date      `json:"plannedStartDate,omitempty"`
	PlannedStartAt   *time.Time          `json:"plannedStartAt,omitempty"`
	DeadlineDate     *timeutil.Date      `json:"deadlineDate,omitempty"`
	DeadlineAt       *time.Time          `json:"deadlineAt,omitempty"`
	PostingDate      *timeutil.Date      `json:"postingDate,omitempty"`
	PostingAt        *time.Time          `json:"postingAt,omitempty"`
	TimeZone         string              `json:"timeZone"`
	Progress         string              `json:"progress"`
	MatchStatus      string              `json:"matchStatus"`
	Version          int64               `json:"version"`
	CreatedBy        PersonRef           `json:"createdBy"`
	CreatedAt        time.Time           `json:"createdAt"`
	UpdatedAt        time.Time           `json:"updatedAt"`
	Permissions      TaskPermissions     `json:"permissions"`
	Evidence         []TaskEvidence      `json:"evidence"`
	Comments         []TaskComment       `json:"comments"`
	Checklist        []TaskChecklistItem `json:"checklist"`
	// Attachments are the task's files, oldest first. Absent from servers
	// before Tahap 6b.
	Attachments  []TaskAttachment  `json:"attachments,omitempty"`
	HelpRequests []TaskHelpRequest `json:"helpRequests"`
	// ForwardedFrom is the task of an older period this one was forwarded
	// from; ForwardedTo the task of a newer period this one was forwarded
	// to (PER-06). The origin keeps its PJ and progress. Absent when not
	// forwarded and from older servers.
	ForwardedFrom *TaskForwardLink `json:"forwardedFrom,omitempty"`
	ForwardedTo   *TaskForwardLink `json:"forwardedTo,omitempty"`
}

// TaskForwardLink names the other end of a forwarded task: "#T4 (periode
// 2026/2027)". SpaceID and Number are its owner division's Space and its
// number there.
type TaskForwardLink struct {
	TaskID      id.ID  `json:"taskId"`
	PeriodID    id.ID  `json:"periodId"`
	PeriodLabel string `json:"periodLabel"`
	SpaceID     id.ID  `json:"spaceId,omitempty"`
	Number      int64  `json:"number,omitempty"`
}

// TaskForwardRequest forwards an unfinished task to a Space of a newer
// period (POST /api/tasks/{taskId}/forward). Title, expected result,
// description and label are copied. OwnerDivisionID is needed only when the
// target is a shared Space; a division Space names its own division. The
// deadline is the origin's unless one is given (one of date or instant).
type TaskForwardRequest struct {
	TargetSpaceID   id.ID          `json:"targetSpaceId"`
	OwnerDivisionID id.ID          `json:"ownerDivisionId,omitempty"`
	AssigneeID      id.ID          `json:"assigneeId"`
	DeadlineDate    *timeutil.Date `json:"deadlineDate,omitempty"`
	DeadlineAt      *time.Time     `json:"deadlineAt,omitempty"`
	Reason          string         `json:"reason,omitempty"`
}

// TaskWriteRequest replaces editable metadata. Owner division is fixed after
// creation. SpaceIDs adds shared spaces; the owner's division space is implicit.
type TaskWriteRequest struct {
	OwnerDivisionID  id.ID          `json:"ownerDivisionId"`
	SpaceIDs         []id.ID        `json:"spaceIds"`
	Title            string         `json:"title"`
	Description      string         `json:"description"`
	ExpectedOutput   string         `json:"expectedOutput"`
	Category         string         `json:"category"`
	AssigneeID       id.ID          `json:"assigneeId"`
	PlannedStartDate *timeutil.Date `json:"plannedStartDate,omitempty"`
	PlannedStartAt   *time.Time     `json:"plannedStartAt,omitempty"`
	DeadlineDate     *timeutil.Date `json:"deadlineDate,omitempty"`
	DeadlineAt       *time.Time     `json:"deadlineAt,omitempty"`
	PostingDate      *timeutil.Date `json:"postingDate,omitempty"`
	PostingAt        *time.Time     `json:"postingAt,omitempty"`
	ExpectedVersion  int64          `json:"expectedVersion,omitempty"`
	Reason           string         `json:"reason,omitempty"`
}

// Move changes canonical progress and ordering. BeforeID must be a readable
// task in the same period/lane. Version conflicts never silently overwrite.
type TaskMoveRequest struct {
	Progress        string `json:"progress"`
	BeforeID        id.ID  `json:"beforeId,omitempty"`
	ExpectedVersion int64  `json:"expectedVersion"`
	Reason          string `json:"reason,omitempty"`
}
type TaskCommentRequest struct {
	Body string `json:"body"`
	// Mentions are the people the comment tags with @: each must be able to
	// see the task, and each is told by Ace and the bell.
	Mentions []id.ID `json:"mentions,omitempty"`
}

// TaskChecklistItem is one step inside a task. Ticking it does not change the
// task's progress or evidence.
type TaskChecklistItem struct {
	ID        id.ID      `json:"id"`
	Body      string     `json:"body"`
	Done      bool       `json:"done"`
	DoneBy    *PersonRef `json:"doneBy,omitempty"`
	DoneAt    *time.Time `json:"doneAt,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
}
type TaskChecklistRequest struct {
	Body *string `json:"body,omitempty"`
	Done *bool   `json:"done,omitempty"`
}
type TaskComment struct {
	ID        id.ID       `json:"id"`
	Author    PersonRef   `json:"author"`
	Body      string      `json:"body"`
	Mentions  []PersonRef `json:"mentions,omitempty"`
	CreatedAt time.Time   `json:"createdAt"`
}

// TaskMentionCandidate is someone a comment on the task can tag: a member
// of a division of one of its Spaces.
type TaskMentionCandidate struct {
	ID          id.ID  `json:"id"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	Division    string `json:"division"`
	// OnTask is the PJ, a participant or whoever gave the task.
	OnTask bool `json:"onTask,omitempty"`
}
type TaskHelpCreateRequest struct {
	Message string `json:"message"`
}
type TaskHelpDecisionRequest struct {
	Approved        bool  `json:"approved"`
	ExpectedVersion int64 `json:"expectedVersion"`
}
type TaskHelpRequest struct {
	ID        id.ID     `json:"id"`
	User      PersonRef `json:"user"`
	Message   string    `json:"message"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}
type TaskEvidenceRequest struct {
	URL  string `json:"url"`
	Note string `json:"note"`
	// AttachmentIDs are files the submitter uploaded to the task for this
	// submission (0.4.5): a link, a note or files, any of them.
	AttachmentIDs   []id.ID `json:"attachmentIds,omitempty"`
	ExpectedVersion int64   `json:"expectedVersion"`
}

// TaskEvidenceWithdrawRequest takes back a submission before it is
// reviewed (1.0.5, "Tarik kembali"); the server answers with the task.
type TaskEvidenceWithdrawRequest struct {
	ExpectedVersion int64 `json:"expectedVersion"`
}
type TaskEvidenceReviewRequest struct {
	Matched         bool   `json:"matched"`
	Reason          string `json:"reason"`
	ExpectedVersion int64  `json:"expectedVersion"`
}
type TaskEvidence struct {
	ID           id.ID      `json:"id"`
	SubmittedBy  PersonRef  `json:"submittedBy"`
	URL          string     `json:"url"`
	Note         string     `json:"note"`
	MatchStatus  string     `json:"matchStatus"`
	SubmittedAt  time.Time  `json:"submittedAt"`
	RecordedAt   time.Time  `json:"recordedAt"`
	ReviewedAt   *time.Time `json:"reviewedAt,omitempty"`
	ReviewedBy   *PersonRef `json:"reviewedBy,omitempty"`
	ReviewReason string     `json:"reviewReason,omitempty"`
	// ReviewSide is the side a Medhum design task was reviewed from
	// ("humas" or "mediatek", PRD MED-13); empty for other tasks and on
	// servers before 1.0.0-rc.2.
	ReviewSide string `json:"reviewSide,omitempty"`
	// Files are the task's attachments uploaded as this submission's proof.
	// Absent from servers before 0.4.5.
	Files []TaskAttachment `json:"files,omitempty"`
}
type TaskEvent struct {
	ID        id.ID     `json:"id"`
	Actor     PersonRef `json:"actor"`
	Action    string    `json:"action"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"createdAt"`
	Before    any       `json:"before,omitempty"`
	After     any       `json:"after,omitempty"`
}
type Notification struct {
	ID        id.ID      `json:"id"`
	TaskID    id.ID      `json:"taskId"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"createdAt"`
	ReadAt    *time.Time `json:"readAt,omitempty"`
}

// TaskFilter is a projection filter; it never grants access to a task.
type TaskFilter struct {
	AssigneeID id.ID
	Progress   string
	DueBefore  *timeutil.Date
}

// TaskAttachment is a file attached to a task (Tahap 6b). URL is the
// download path; the file itself is never public.
type TaskAttachment struct {
	ID          id.ID     `json:"id"`
	Name        string    `json:"name"`
	ContentType string    `json:"contentType"`
	SizeBytes   int64     `json:"sizeBytes"`
	URL         string    `json:"url"`
	AddedBy     PersonRef `json:"addedBy"`
	CreatedAt   time.Time `json:"createdAt"`
}
