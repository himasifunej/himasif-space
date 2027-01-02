// Package server is Space's HTTP API, and serves the web app beside it.
//
// Authorization is decided here, on the server, for every client: desktop,
// web, the WhatsApp bridge and later mobile. Hiding a button in a client is
// never the only check (PRD ACC-10, ARC-05).
package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/birthday"
	"github.com/himasifunej/himasif-space/internal/config"
	"github.com/himasifunej/himasif-space/internal/integrations"
	"github.com/himasifunej/himasif-space/internal/mail"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/whatsapp"
)

// Version is the server's version, set at build time with
// -ldflags "-X github.com/himasifunej/himasif-space/internal/server.Version=…".
var Version = "dev"
var SourceRevision = "unknown"
var SourceDigest = "unknown"
var BuiltAt = "unknown"

func BuildInfo() api.BuildInfo {
	return api.BuildInfo{Version: Version, Revision: SourceRevision, SourceDigest: SourceDigest, BuiltAt: BuiltAt}
}

// maxBodyBytes bounds request bodies.
const maxBodyBytes = 1 << 20

// Server handles the API.
type Server struct {
	// installer is the newest Windows installer, for /unduh/windows.
	installer installerCache
	workers   workerRegistry
	realtime  realtimeHub
	cfg       config.Config
	sources   *integrations.Sources
	store     *store.Store
	mailer    mail.Mailer
	log       *slog.Logger
	now       func() time.Time

	// clientIPs finds the client address behind the proxy, for the limits.
	clientIPs  clientIPs
	loginLimit *limiter
	// mailLimit bounds the emails sent to one address; publicLimit the
	// requests of one client address to the public account endpoints.
	mailLimit   *limiter
	publicLimit *limiter
	// noteViewLimit bounds the public note views of one address: the page
	// polls every 20 s, so it is wider than publicLimit.
	noteViewLimit *limiter

	// bg tracks work that outlives its request: recovery emails.
	bg               sync.WaitGroup
	wa               *whatsapp.Client
	waTransportSlots chan struct{}
	// sns verifies Amazon SES bounce reports (mail_ses.go).
	sns *snsClient
	// waDMLimit bounds the link codes one WhatsApp chat may send the bot.
	waDMLimit *limiter
	// waTestLimit bounds the test messages a division's bot sends to its
	// group (Siapkan divisi).
	waTestLimit *limiter
	// The limits of AI connections (ai_access.go): calls and writes a
	// minute, writes a day, and failed tokens of one address.
	aiCallLimit, aiWriteLimit, aiDayLimit, aiAuthLimit *limiter
	// OAuth (ai_oauth.go): client registrations and token requests of
	// one address.
	oauthRegLimit, oauthTokenLimit *limiter
}

// New returns a server.
func New(cfg config.Config, st *store.Store, mailer mail.Mailer, log *slog.Logger) *Server {
	result := &Server{
		wa:               whatsapp.New(cfg.WABridgeURL, cfg.WABridgeToken),
		waTransportSlots: make(chan struct{}, 2),
		cfg:              cfg,
		sources:          integrations.New(),
		store:            st,
		mailer:           mailer,
		log:              log,
		now:              time.Now,
		clientIPs:        newClientIPs(cfg),
		// Ten attempts per email and per address in a quarter of an hour.
		loginLimit:    newLimiter(10, 15*time.Minute),
		mailLimit:     newLimiter(5, 15*time.Minute),
		publicLimit:   newLimiter(30, 15*time.Minute),
		noteViewLimit: newLimiter(300, 15*time.Minute),
		sns:           newSNSClient(),
		waDMLimit:     newLimiter(5, 15*time.Minute),
		waTestLimit:   newLimiter(3, 10*time.Minute),
	}
	result.aiCallLimit, result.aiWriteLimit, result.aiDayLimit, result.aiAuthLimit = aiLimits()
	result.oauthRegLimit, result.oauthTokenLimit = newLimiter(10, time.Hour), newLimiter(60, time.Minute)
	result.initWorkers()
	result.configureRuntime()
	return result
}

// Wait waits for the work started by requests that outlives them, as
// sending a recovery email, for a graceful shutdown.
func (s *Server) Wait() { s.bg.Wait() }

// Handler returns the server's routes, wrapped in its middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /api/realtime", s.handle(s.streamChanges))
	mux.Handle("GET /api/operations", s.handle(s.systemOperations))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/birthdays", s.handle(s.birthdays))
	mux.Handle("POST /api/periods/{periodId}/divisions/{divisionId}/birthdays", s.handle(s.birthdays))
	mux.Handle("POST "+birthday.LinkCallbackPath, s.handlePublic(s.birthdayLinkEvent))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/operations", s.handle(s.divisionOperations))
	mux.Handle("POST /api/spaces/{spaceId}/emergency-snapshots", s.handle(s.createEmergencySnapshot))
	mux.Handle("GET /api/emergency-snapshots/{snapshotId}/csv", s.handle(s.downloadEmergencySnapshot))
	mux.Handle("POST /api/emergency-reconciliation/{action}", s.handle(s.reconcileEmergency))

	mux.Handle("GET /api/periods/{periodId}/sop-scopes", s.handle(s.sopScopes))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/policy", s.handle(s.sopPolicy))
	mux.Handle("PUT /api/periods/{periodId}/divisions/{divisionId}/sop/policy", s.handle(s.sopPolicy))
	mux.Handle("POST /api/periods/{periodId}/divisions/{divisionId}/sop/bot-agreement", s.handle(s.sopBotAgreement))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/evaluators", s.handle(s.sopEvaluatorGrants))
	mux.Handle("POST /api/periods/{periodId}/divisions/{divisionId}/sop/evaluators", s.handle(s.sopEvaluatorGrants))
	mux.Handle("POST /api/periods/{periodId}/divisions/{divisionId}/sop/evaluators/{grantId}/revoke", s.handle(s.revokeSOPEvaluator))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/contexts/{contentId}", s.handle(s.sopContext))
	mux.Handle("PUT /api/periods/{periodId}/divisions/{divisionId}/sop/contexts/{contentId}", s.handle(s.sopContext))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/findings", s.handle(s.sopFindings))
	mux.Handle("POST /api/periods/{periodId}/divisions/{divisionId}/sop/findings", s.handle(s.manualSOPFinding))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/findings/{findingId}", s.handle(s.sopFinding))
	mux.Handle("POST /api/periods/{periodId}/divisions/{divisionId}/sop/findings/{findingId}/decision", s.handle(s.sopDecision))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/findings/{findingId}/transfer-preview", s.handle(s.sopTransferPreview))
	mux.Handle("POST /api/periods/{periodId}/divisions/{divisionId}/sop/findings/{findingId}/transfer", s.handle(s.sopTransferFinding))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/findings/{findingId}/history", s.handle(s.sopFindingHistory))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/report", s.handle(s.sopReport))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/summary", s.handle(s.sopSummary))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/deliveries", s.handle(s.sopDeliveries))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/schedule-readiness", s.handle(s.sopReadiness))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/deliveries/{runId}", s.handle(s.sopDelivery))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/people", s.handle(s.sopPeople))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/contents", s.handle(s.sopContents))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/sop/evaluator-candidates", s.handle(s.sopEvaluatorCandidates))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/whatsapp", s.handle(s.listWA))
	mux.Handle("POST /api/periods/{periodId}/divisions/{divisionId}/whatsapp", s.handle(s.createWA))
	mux.Handle("POST /api/periods/{periodId}/divisions/{divisionId}/whatsapp-link", s.handle(s.createWALink))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/whatsapp-link", s.handle(s.waLinkStatus))
	mux.Handle("DELETE /api/periods/{periodId}/divisions/{divisionId}/whatsapp-link", s.handle(s.unlinkWA))
	mux.Handle("POST /api/periods/{periodId}/divisions/{divisionId}/whatsapp/preview", s.handle(s.previewWA))
	mux.Handle("PUT /api/whatsapp/{connectionId}", s.handle(s.updateWA))
	mux.Handle("GET /api/whatsapp/{connectionId}/state", s.handle(s.waSession))
	mux.Handle("POST /api/whatsapp/{connectionId}/action", s.handle(s.waAction))
	mux.Handle("GET /api/whatsapp/{connectionId}/available-groups", s.handle(s.waAvailableGroups))
	mux.Handle("PUT /api/whatsapp/{connectionId}/groups", s.handle(s.saveWAGroup))
	mux.Handle("GET /api/whatsapp/{connectionId}/commands", s.handle(s.listWACommands))
	mux.Handle("PUT /api/whatsapp/{connectionId}/commands/{commandId}", s.handle(s.saveWACommand))
	mux.Handle("DELETE /api/whatsapp/{connectionId}/commands/{commandId}", s.handle(s.deleteWACommand))
	mux.Handle("GET /api/whatsapp/{connectionId}/outbox", s.handle(s.waOutbox))
	mux.Handle("POST /api/whatsapp/{connectionId}/test-message", s.handle(s.sendWATestMessage))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/setup", s.handle(s.getDivisionSetup))
	mux.Handle("GET /api/periods/{periodId}/whatsapp-alerts", s.handle(s.listWAAlerts))
	mux.Handle("POST /api/periods/{periodId}/carry-over", s.handle(s.carryOverPeriod))
	mux.Handle("GET /api/spaces/{spaceId}/wa-parser-policy", s.handle(s.waParserPolicy))
	mux.Handle("PUT /api/spaces/{spaceId}/wa-parser-policy", s.handle(s.waParserPolicy))
	mux.Handle("POST /api/spaces/{spaceId}/wa-broadcast-preview", s.handle(s.waBroadcastPreview))
	mux.Handle("GET /api/spaces/{spaceId}/wa-content-inbox", s.handle(s.waContentInbox))
	mux.Handle("POST /api/spaces/{spaceId}/wa-content-inbox/{itemId}/decision", s.handle(s.waContentDecision))
	mux.Handle("GET /api/spaces/{spaceId}/wa-content-inbox/{itemId}/history", s.handle(s.waContentHistory))
	mux.Handle("GET /api/spaces/{spaceId}/medhum-policy", s.handle(s.medhumPolicy))
	mux.Handle("PATCH /api/spaces/{spaceId}/medhum-policy", s.handle(s.medhumPolicy))
	mux.Handle("GET /api/connectors/{connectorId}/events", s.handle(s.connectorEvents))
	mux.Handle("POST /api/connectors/{connectorId}/mirror", s.handle(s.mirrorConnector))
	mux.Handle("POST /api/connectors/{connectorId}/items/{itemId}/decision", s.handle(s.decideConnectorItem))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/connectors", s.handle(s.listConnectors))
	mux.Handle("POST /api/periods/{periodId}/divisions/{divisionId}/connectors", s.handle(s.createConnector))
	mux.Handle("PUT /api/connectors/{connectorId}", s.handle(s.updateConnector))
	mux.Handle("POST /api/connectors/{connectorId}/fetch", s.handle(s.fetchConnector))
	mux.Handle("GET /api/connectors/{connectorId}/items", s.handle(s.connectorItems))
	mux.Handle("GET /api/connectors/{connectorId}/runs", s.handle(s.connectorRuns))
	mux.Handle("PUT /api/connectors/{connectorId}/people", s.handle(s.connectorPeople))
	mux.Handle("GET /api/spaces/{spaceId}/contents", s.handle(s.listMedhum))
	mux.Handle("POST /api/spaces/{spaceId}/contents", s.handle(s.createMedhum))
	mux.Handle("GET /api/contents/{contentId}", s.handle(s.getMedhum))
	mux.Handle("PATCH /api/contents/{contentId}", s.handle(s.updateMedhum))
	mux.Handle("GET /api/spaces/{spaceId}/meeting-candidates", s.handle(s.meetingCandidates))
	mux.Handle("POST /api/sync", s.handle(s.syncOffline))
	mux.Handle("GET /api/periods/{periodId}/divisions/{divisionId}/notification-policy", s.handle(s.divisionNotificationPolicy))
	mux.Handle("PUT /api/periods/{periodId}/divisions/{divisionId}/notification-policy", s.handle(s.divisionNotificationPolicy))
	mux.Handle("GET /api/tasks/{taskId}/notification-policy", s.handle(s.taskNotificationPolicy))
	mux.Handle("PUT /api/tasks/{taskId}/notification-policy", s.handle(s.taskNotificationPolicy))
	mux.Handle("DELETE /api/tasks/{taskId}/notification-policy", s.handle(s.taskNotificationPolicy))
	mux.Handle("GET /api/deliveries", s.handle(s.listDeliveries))
	mux.Handle("POST /api/deliveries/{deliveryId}/response", s.handle(s.respondDelivery))
	mux.Handle("POST /api/spaces/{spaceId}/pings", s.handle(s.sendPing))
	mux.Handle("GET /api/spaces/{spaceId}/pings", s.handle(s.listPings))
	mux.Handle("GET /api/spaces/{spaceId}/meetings", s.handle(s.listMeetings))
	mux.Handle("GET /api/periods/{periodId}/my-meetings", s.handle(s.listMyMeetings))
	mux.Handle("POST /api/spaces/{spaceId}/meetings", s.handle(s.createMeeting))
	mux.Handle("GET /api/meetings/{meetingId}", s.handle(s.getMeeting))
	mux.Handle("PUT /api/meetings/{meetingId}", s.handle(s.updateMeeting))
	mux.Handle("PUT /api/meetings/{meetingId}/attendance/{userId}", s.handle(s.recordAttendance))
	mux.Handle("PUT /api/meetings/{meetingId}/rsvp", s.handle(s.meetingRSVP))
	mux.Handle("POST /api/meetings/{meetingId}/timer", s.handle(s.meetingTimerAction))
	mux.Handle("POST /api/notes/{noteId}/wa-summary", s.handle(s.noteWASummary))
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("POST /api/mail/ses-events", s.sesEvents)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.Handle("POST /api/auth/logout", s.authed(s.logout))
	mux.HandleFunc("POST /api/auth/web-session", s.webSessionFromBearer)
	mux.HandleFunc("GET /masuk", s.loginPageGet)
	mux.HandleFunc("POST /masuk", s.loginPagePost)
	mux.HandleFunc("GET /halaman/font/{file}", pageFont)
	mux.HandleFunc("GET /halaman/ikon/{file}", spaceIcon)
	mux.HandleFunc("GET /favicon.ico", spaceIcon)
	mux.HandleFunc("GET /apple-touch-icon.png", spaceIcon)
	mux.Handle("GET /api/me", s.authed(s.me))
	mux.Handle("GET /api/periods", s.authed(s.periods))
	mux.Handle("GET /api/divisions", s.authed(s.divisions))

	// Accounts (Sesi 1B).
	mux.Handle("POST /api/auth/invitations/inspect", s.handlePublic(s.inspectInvitation))
	mux.Handle("POST /api/auth/invitations/verify", s.handlePublic(s.verifyInvitationEmail))
	mux.Handle("POST /api/auth/invitations/accept", s.handlePublic(s.acceptInvitation))
	mux.Handle("POST /api/auth/recovery", s.handlePublic(s.requestRecovery))
	mux.Handle("POST /api/auth/recovery/reset", s.handlePublic(s.resetPassword))
	mux.Handle("POST /api/auth/password", s.handle(s.changePassword))
	mux.Handle("POST /api/auth/admin-email", s.handle(s.requestAdminEmail))
	mux.Handle("POST /api/auth/admin-handover", s.handle(s.adminHandover))
	mux.Handle("GET /api/users", s.handle(s.listPeople))
	mux.Handle("POST /api/users/{userId}/disable", s.handle(s.disableUser))
	mux.Handle("POST /api/users/{userId}/enable", s.handle(s.enableUser))

	// Periods and handover.
	mux.Handle("POST /api/periods", s.handle(s.createPeriod))
	mux.Handle("POST /api/periods/{periodId}/activate", s.handle(s.activatePeriod))
	mux.Handle("POST /api/periods/{periodId}/close", s.handle(s.closePeriod))
	mux.Handle("PUT /api/periods/{periodId}/jargon", s.handle(s.setPeriodJargon))
	mux.Handle("GET /api/periods/{periodId}/monitors", s.handle(s.listMonitorGrants))
	mux.Handle("POST /api/periods/{periodId}/monitors", s.handle(s.grantMonitor))
	mux.Handle("DELETE /api/periods/{periodId}/monitors/{grantId}", s.handle(s.revokeMonitor))
	mux.Handle("GET /api/periods/{periodId}/monitors/audit", s.handle(s.monitorAudit))
	mux.Handle("GET /api/periods/{periodId}/monitor", s.handle(s.monitorOverview))
	mux.Handle("GET /api/periods/{periodId}/monitor/meetings", s.handle(s.monitorMeetings))
	mux.Handle("GET /api/periods/{periodId}/division-status", s.handle(s.listDivisionStatus))
	mux.Handle("GET /api/periods/{periodId}/handover", s.handle(s.getHandover))
	mux.Handle("GET /api/periods/{periodId}/remaining-tasks", s.handle(s.remainingTasks))
	mux.Handle("PUT /api/periods/{periodId}/handover", s.handle(s.putHandover))

	// Spaces and the access of a division (Sesi 1C).
	mux.Handle("GET /api/periods/{periodId}/spaces", s.handle(s.periodSpaces))
	mux.Handle("GET /api/spaces/{spaceId}", s.handle(s.getSpace))
	const div = "/api/periods/{periodId}/divisions/{divisionId}"
	mux.Handle("GET "+div+"/access", s.handle(s.divisionAccess))
	mux.Handle("GET "+div+"/members", s.handle(s.listMembers))
	mux.Handle("PATCH "+div+"/members/{userId}", s.handle(s.updateMember))
	mux.Handle("DELETE "+div+"/members/{userId}", s.handle(s.removeMember))
	mux.Handle("GET "+div+"/members/{userId}/active-tasks", s.handle(s.memberActiveTasks))
	mux.Handle("PUT "+div+"/kadiv", s.handle(s.setKadiv))
	mux.Handle("GET "+div+"/invitations", s.handle(s.listInvitations))
	mux.Handle("POST "+div+"/invitations", s.handle(s.invite))
	mux.Handle("POST "+div+"/invitations/{invitationId}/resend", s.handle(s.resendInvitation))
	mux.Handle("DELETE "+div+"/invitations/{invitationId}", s.handle(s.revokeInvitation))
	mux.Handle("GET "+div+"/roles", s.handle(s.listRoles))
	mux.Handle("POST "+div+"/roles", s.handle(s.saveRole))
	mux.Handle("PUT "+div+"/roles/{roleId}", s.handle(s.saveRole))
	mux.Handle("DELETE "+div+"/roles/{roleId}", s.handle(s.deleteRole))
	mux.Handle("POST "+div+"/roles/jabatan", s.handle(s.ensureJabatan))
	mux.Handle("PUT "+div+"/members/{userId}/jabatan", s.handle(s.setJabatan))
	mux.Handle("PUT "+div+"/45", s.handle(s.appoint45))
	mux.Handle("DELETE "+div+"/45", s.handle(s.remove45))
	mux.Handle("GET "+div+"/archives", s.handle(s.listArchives))
	mux.Handle("GET "+div+"/archives/targets", s.handle(s.listArchiveTargets))
	mux.Handle("POST "+div+"/archives", s.handle(s.grantArchive))
	mux.Handle("DELETE "+div+"/archives/{grantId}", s.handle(s.revokeArchive))
	// Canonical tasks and in-app delivery (Sesi 2A).
	mux.Handle("GET /api/spaces/{spaceId}/tasks", s.handle(s.listSpaceTasks))
	mux.Handle("POST /api/spaces/{spaceId}/tasks", s.handle(s.createTask))
	mux.Handle("GET /api/periods/{periodId}/tasks/mine", s.handle(s.listMyTasks))
	mux.Handle("GET /api/tasks/{taskId}", s.handle(s.getTask))
	mux.Handle("PATCH /api/tasks/{taskId}", s.handle(s.updateTask))
	mux.Handle("POST /api/tasks/{taskId}/forward", s.handle(s.forwardTask))
	mux.Handle("POST /api/tasks/{taskId}/move", s.handle(s.moveTask))
	mux.Handle("POST /api/tasks/{taskId}/comments", s.handle(s.addTaskComment))
	mux.Handle("GET /api/tasks/{taskId}/mention-candidates", s.handle(s.taskMentionCandidates))
	mux.Handle("POST /api/tasks/{taskId}/checklist", s.handle(s.taskChecklist))
	mux.Handle("PATCH /api/tasks/{taskId}/checklist/{itemId}", s.handle(s.taskChecklist))
	mux.Handle("DELETE /api/tasks/{taskId}/checklist/{itemId}", s.handle(s.taskChecklist))
	mux.Handle("PUT /api/tasks/{taskId}/attachments/{attachmentId}/file", s.handle(s.uploadTaskAttachment))
	mux.Handle("GET /api/tasks/{taskId}/attachments/{attachmentId}/file", s.handle(s.downloadTaskAttachment))
	mux.Handle("DELETE /api/tasks/{taskId}/attachments/{attachmentId}", s.handle(s.removeTaskAttachment))
	mux.Handle("POST /api/tasks/{taskId}/help", s.handle(s.offerTaskHelp))
	mux.Handle("POST /api/tasks/{taskId}/help/{helpId}/decide", s.handle(s.decideTaskHelp))
	mux.Handle("POST /api/tasks/{taskId}/evidence", s.handle(s.submitTaskEvidence))
	mux.Handle("POST /api/tasks/{taskId}/evidence/{evidenceId}/review", s.handle(s.reviewTaskEvidence))
	mux.Handle("POST /api/tasks/{taskId}/evidence/{evidenceId}/withdraw", s.handle(s.withdrawTaskEvidence))
	mux.Handle("GET /api/tasks/{taskId}/history", s.handle(s.taskHistory))
	mux.Handle("GET /api/notifications", s.handle(s.listTaskNotifications))
	mux.Handle("POST /api/notifications/{notificationId}/read", s.handle(s.readTaskNotification))

	// Personal reminders (Sesi 2A, PRD §8). Owned by the account, private by
	// default; recipients read only. No division scope: ownership decides.
	mux.Handle("GET /api/reminders", s.handle(s.listReminders))
	mux.Handle("POST /api/reminders", s.handle(s.createReminder))
	mux.Handle("GET /api/reminders/preferences", s.handle(s.getReminderPreferences))
	mux.Handle("PUT /api/reminders/preferences", s.handle(s.putReminderPreferences))
	mux.Handle("GET /api/me/ui-preferences", s.handle(s.getUIPreferences))
	mux.Handle("PUT /api/me/ui-preferences", s.handle(s.putUIPreferences))
	mux.Handle("GET /api/me/monitor-digest", s.handle(s.monitorDigestSettings))
	mux.Handle("PUT /api/me/monitor-digest", s.handle(s.monitorDigestSettings))
	mux.Handle("GET /api/me/onboarding", s.handle(s.getOnboarding))
	mux.Handle("POST /api/me/onboarding", s.handle(s.markOnboarding))
	mux.Handle("PUT /api/me/profile", s.handle(s.updateProfile))
	mux.Handle("GET /api/guides", s.handle(s.listGuides))
	mux.Handle("GET /api/reminders/{reminderId}", s.handle(s.getReminder))
	mux.Handle("PUT /api/reminders/{reminderId}", s.handle(s.updateReminder))
	mux.Handle("DELETE /api/reminders/{reminderId}", s.handle(s.deleteReminder))
	mux.Handle("POST /api/reminders/{reminderId}/complete", s.handle(s.completeReminder))
	mux.Handle("PUT /api/reminders/{reminderId}/sharing", s.handle(s.setReminderSharing))
	mux.Handle("GET /api/reminders/{reminderId}/recipients", s.handle(s.listReminderRecipients))
	mux.Handle("POST /api/reminders/{reminderId}/recipients", s.handle(s.shareReminder))
	mux.Handle("DELETE /api/reminders/{reminderId}/recipients/{recipientId}", s.handle(s.unshareReminder))
	mux.Handle("GET /api/reminders/{reminderId}/history", s.handle(s.reminderHistory))

	// Notes and templates (Sesi 2B, PRD §14). Space-scoped; notes.read to
	// read, notes.manage to write; one active editor with a lock.
	mux.Handle("GET /api/spaces/{spaceId}/notes", s.handle(s.listSpaceNotes))
	mux.Handle("POST /api/spaces/{spaceId}/notes", s.handle(s.createNote))
	mux.Handle("GET /api/spaces/{spaceId}/note-templates", s.handle(s.listNoteTemplates))
	mux.Handle("POST /api/spaces/{spaceId}/note-templates", s.handle(s.createNoteTemplate))
	mux.Handle("PUT /api/note-templates/{templateId}", s.handle(s.updateNoteTemplate))
	mux.Handle("DELETE /api/note-templates/{templateId}", s.handle(s.deleteNoteTemplate))
	mux.Handle("GET /api/notes/{noteId}", s.handle(s.getNote))
	mux.Handle("PUT /api/notes/{noteId}", s.handle(s.updateNote))
	mux.Handle("DELETE /api/notes/{noteId}", s.handle(s.deleteNote))
	mux.Handle("GET /api/notes/{noteId}/history", s.handle(s.noteHistory))
	mux.Handle("POST /api/notes/{noteId}/lock", s.handle(s.acquireNoteLock))
	mux.Handle("POST /api/notes/{noteId}/lock/takeover", s.handle(s.takeoverNoteLock))
	mux.Handle("DELETE /api/notes/{noteId}/lock", s.handle(s.releaseNoteLock))
	mux.Handle("GET /api/notes/{noteId}/draft", s.handle(s.getNoteDraft))
	mux.Handle("PUT /api/notes/{noteId}/draft", s.handle(s.saveNoteDraft))
	mux.Handle("DELETE /api/notes/{noteId}/draft", s.handle(s.deleteNoteDraft))
	mux.Handle("GET /api/notes/{noteId}/drafts", s.handle(s.listNoteDrafts))
	mux.Handle("DELETE /api/notes/{noteId}/drafts/{draftId}", s.handle(s.deleteNoteRecoveryDraft))
	mux.Handle("POST /api/notes/{noteId}/comments", s.handle(s.addNoteComment))
	mux.Handle("POST /api/notes/{noteId}/attachments", s.handle(s.addNoteAttachment))
	mux.Handle("PUT /api/notes/{noteId}/attachments/{attachmentId}/file", s.handle(s.uploadNoteAttachment))
	mux.Handle("GET /api/notes/{noteId}/attachments/{attachmentId}/file", s.handle(s.downloadNoteAttachment))
	mux.Handle("DELETE /api/notes/{noteId}/attachments/{attachmentId}", s.handle(s.deleteNoteAttachment))
	mux.Handle("GET /api/notes/{noteId}/links", s.handle(s.listNoteLinks))
	mux.Handle("POST /api/notes/{noteId}/public-link", s.handle(s.createNotePublicLink))
	mux.Handle("DELETE /api/notes/{noteId}/public-link", s.handle(s.revokeNotePublicLink))
	mux.Handle("PUT /api/notes/{noteId}/tags", s.handle(s.setNoteTags))
	// Catatan berjenis, proker, sampah and undo of AI changes (1.1, #113).
	mux.Handle("PUT /api/notes/{noteId}/meta", s.handle(s.setNoteMeta))
	mux.Handle("POST /api/notes/{noteId}/restore", s.handle(s.restoreNote))
	mux.Handle("POST /api/notes/{noteId}/events/{eventId}/undo", s.handle(s.undoNoteEvent))
	mux.Handle("GET /api/periods/{periodId}/notes", s.handle(s.listPeriodNotes))
	mux.Handle("GET /api/periods/{periodId}/notes/trash", s.handle(s.listNoteTrash))
	mux.Handle("GET /api/periods/{periodId}/prokers", s.handle(s.listProkers))
	mux.Handle("POST /api/periods/{periodId}/prokers", s.handle(s.createProker))
	mux.Handle("GET /api/prokers/{prokerId}", s.handle(s.getProker))
	mux.Handle("PATCH /api/prokers/{prokerId}", s.handle(s.updateProker))
	// Public links (C6): no sign-in, read-only, never indexed.
	mux.HandleFunc("GET /api/public/notes/{token}", s.getPublicNoteJSON)
	mux.HandleFunc("GET /n/{token}", s.getPublicNotePage)
	// Card links from WhatsApp (0.4.6) and the web's Unduh.
	mux.HandleFunc("GET /t/{id}", s.openCard("tugas"))
	mux.HandleFunc("GET /r/{id}", s.openCard("rapat"))
	mux.HandleFunc("GET /unduh/windows", s.downloadWindows)
	// The emails' images (mail.Letter), loaded by mail clients from Space
	// itself; they change only with a release, so they are cached long.
	mux.Handle("GET "+mail.AssetPath, mailAssets())
	mux.Handle("POST /api/notes/{noteId}/links", s.handle(s.addNoteLink))
	mux.Handle("DELETE /api/notes/{noteId}/links/{linkId}", s.handle(s.deleteNoteLink))

	// AI agents working for a member (ADR 0004): /mcp, /api/ai/v1, the
	// member's AI connections and the developer docs.
	s.aiRoutes(mux)
	s.aiDraftRoutes(mux)
	s.aiActionRoutes(mux)
	// Pengetahuan HIMASIF and the needs AIs record (#112).
	s.knowledgeRoutes(mux)
	// Refleksi periode and list hari-H (#114).
	s.reflectionRoutes(mux)
	s.harihRoutes(mux)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, api.CodeNotFound, "Alamat API tidak dikenal.")
	})
	// The landing page and the docs (#136); "/" is still the web app for
	// a browser signed in to it.
	var app http.Handler
	if s.cfg.WebDir != "" {
		app = webApp(s.cfg.WebDir)
		mux.Handle("/", app)
	}
	s.siteRoutes(mux, app)
	return s.middleware(s.runtimeHandler(mux))
}

type ctxKey int

const (
	requestIDKey ctxKey = iota
	// clientIPKey holds the client address the middleware resolved
	// (clientIPs in auth.go), for the rate limits.
	clientIPKey
)

// requestID returns the identity of the request, for the log and audit.
func requestID(ctx context.Context) string {
	v, _ := ctx.Value(requestIDKey).(string)
	return v
}

// middleware adds a request ID, security headers, a body limit, recovery
// from panics and an access log.
func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		b := make([]byte, 8)
		rand.Read(b)
		rid := hex.EncodeToString(b)
		ctx := context.WithValue(r.Context(), requestIDKey, rid)
		ctx = context.WithValue(ctx, clientIPKey, s.clientIPs.resolve(r))
		r = r.WithContext(ctx)

		h := w.Header()
		h.Set("X-Request-Id", rid)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		if r.Body != nil {
			limit := int64(maxBodyBytes)
			if attachmentUploadPath(r) {
				limit = s.attachmentLimit()
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if p := recover(); p != nil {
				s.log.Error("panic", "request_id", rid, "panic", p, "stack", string(debug.Stack()))
				if !rec.wrote {
					writeError(rec, http.StatusInternalServerError, api.CodeInternal, "Terjadi kesalahan di server.")
				}
			}
			// The query is left out: it may carry tokens of links.
			s.log.Info("request", "request_id", rid, "method", r.Method, "path", r.URL.Path,
				"status", rec.status, "duration_ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(rec, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *statusRecorder) WriteHeader(code int) {
	if !r.wrote {
		r.status, r.wrote = code, true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	r.wrote = true
	return r.ResponseWriter.Write(b)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	h := api.Health{Build: BuildInfo(), Status: "ok", Database: "ok", Version: Version, Time: s.now().UTC()}
	status := http.StatusOK
	if err := s.store.Ping(ctx); err != nil {
		s.log.Warn("health: database", "err", err)
		h.Status, h.Database = "degraded", "unavailable"
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, h)
}

func (s *Server) periods(w http.ResponseWriter, r *http.Request, p *principal) {
	ps, err := s.store.Periods(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	mine, err := s.store.MemberPeriodIDs(r.Context(), p.User.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	monitors, err := s.store.MonitorPeriodIDs(r.Context(), s.store.DB(), p.User.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	for i := range ps {
		ps[i].Member = mine[ps[i].ID]
		ps[i].Monitor = monitors[ps[i].ID] && !p.admin()
	}
	writeJSON(w, http.StatusOK, api.List[api.Period]{Items: nonNil(ps)})
}

func (s *Server) divisions(w http.ResponseWriter, r *http.Request, _ *principal) {
	ds, err := s.store.Divisions(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.List[api.Division]{Items: nonNil(ds)})
}

func nonNil[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

// internal logs an unexpected error and answers without its details.
func (s *Server) internal(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("internal error", "request_id", requestID(r.Context()), "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, api.CodeInternal, "Terjadi kesalahan di server.")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, api.ErrorResponse{Error: api.Error{Code: code, Message: message}})
}

// decode reads a JSON body into v, rejecting unknown fields and trailing
// data. It writes the error response itself and reports false on failure.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := readJSON(r, v); err != nil {
		var ae *apiError
		if errors.As(err, &ae) {
			writeError(w, ae.status, ae.code, ae.message)
		} else {
			writeError(w, http.StatusBadRequest, api.CodeBadRequest, "Isi permintaan tidak valid.")
		}
		return false
	}
	return true
}

// webApp serves the built web app (mygo build -platform web). The
// WebAssembly is named by its content and wasm_exec.js by the version the
// page names (?v=, patch_web_index.py), so both are cached for good; the
// page that names them is revalidated each time, so a release shows at the
// next visit. Every file has an ETag for revalidation.
func webApp(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p := r.URL.Path
		name := filepath.Join(dir, filepath.FromSlash(filepath.Clean("/"+p)))
		switch {
		case p == "/" || p == "/index.html":
			w.Header().Set("Cache-Control", "no-cache")
		case strings.HasSuffix(p, ".webmanifest"):
			// The PWA's manifest: revalidated as the page is.
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "application/manifest+json")
		case strings.HasSuffix(p, ".wasm"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			w.Header().Set("Content-Type", "application/wasm")
			w.Header().Add("Vary", "Accept-Encoding")
			// The app's WebAssembly is some 33 MB, 8 MB gzipped: serve
			// the copy the build compresses beside it, brotli first.
			for _, enc := range [...]struct{ name, ext string }{{"br", ".br"}, {"gzip", ".gz"}} {
				if !acceptsEncoding(r, enc.name) {
					continue
				}
				f, err := os.Open(name + enc.ext)
				if err != nil {
					continue
				}
				defer f.Close()
				if st, err := f.Stat(); err == nil && !st.IsDir() {
					w.Header().Set("Content-Encoding", enc.name)
					w.Header().Set("ETag", webETag(st, enc.name))
					http.ServeContent(w, r, "", st.ModTime(), f)
					return
				}
			}
		case r.URL.Query().Get("v") != "":
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		default:
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		// The router of the app keeps its pages in the URL's fragment, so
		// any other path that is not a file is the page itself.
		st, err := os.Stat(name)
		if err != nil {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
			w.Header().Set("Cache-Control", "no-cache")
			st, err = os.Stat(filepath.Join(dir, "index.html"))
		} else if st.IsDir() {
			st, err = os.Stat(filepath.Join(name, "index.html"))
		}
		if err == nil {
			w.Header().Set("ETag", webETag(st, ""))
		}
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			// The app's page: never in search results (the landing is).
			w.Header().Set("X-Robots-Tag", "noindex")
		}
		files.ServeHTTP(w, r)
	})
}

// webETag names a file's version by its size and time, and the encoding
// of a compressed copy: a new build changes both.
func webETag(st os.FileInfo, encoding string) string {
	tag := strconv.FormatInt(st.Size(), 36) + "-" + strconv.FormatInt(st.ModTime().UnixNano(), 36)
	if encoding != "" {
		tag += "-" + encoding
	}
	return `"` + tag + `"`
}

// acceptsEncoding reports whether the client takes responses in encoding:
// it names it in Accept-Encoding without refusing it with q=0.
func acceptsEncoding(r *http.Request, encoding string) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		enc, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(enc), encoding) {
			continue
		}
		q := strings.TrimSpace(params)
		if v, ok := strings.CutPrefix(q, "q="); ok {
			return strings.Trim(v, "0.") != "" // q=0, q=0.0 and q=0.000 refuse it
		}
		return true
	}
	return false
}

// mailAssets serves the emails' images from the binary.
func mailAssets() http.Handler {
	files := http.StripPrefix(strings.TrimSuffix(mail.AssetPath, "/"), http.FileServerFS(mail.Assets()))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=604800")
		files.ServeHTTP(w, r)
	})
}
