package server

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/auth"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// AI drafts (Space 1.1, note §12.1). An AI never does by itself what
// touches other people: making tasks for them, pinging them, ACCing or
// asking to revise their evidence, or submitting evidence the reviewers
// are told of. Its siapkan_* tools keep a draft instead, with a preview,
// and answer with a link /k/<token>. The member opens it in their own
// Space session (a page session, ai_page_session.go: never the AI's
// token), reads the preview and presses Setuju or Tolak. Only then does the
// server run Space's own handlers as the member, so their rights, the
// Medhum ACC rule and closed periods are checked again at that moment.
//
// Confirming in a chat is deliberately not offered: a message forwarded to
// the AI may carry a forged "yes", and an agent could confirm by itself.
// Pending drafts are also listed in Untukku (GET /api/me/ai-drafts).

const (
	aiDraftTTL = 24 * time.Hour
	// aiDraftMaxPending bounds the drafts one connection keeps waiting.
	aiDraftMaxPending = 20
	aiUploadTTL       = 30 * time.Minute
)

// Draft payloads, as stored. Each is carried out by Space's handler of
// the same action when the member confirms.
type (
	aiDraftTasks struct {
		Rows []aiDraftTaskRow `json:"rows"`
	}
	aiDraftTaskRow struct {
		SpaceID         id.ID         `json:"spaceId"`
		OwnerDivisionID id.ID         `json:"ownerDivisionId"`
		Title           string        `json:"title"`
		Expected        string        `json:"expected"`
		AssigneeID      id.ID         `json:"assigneeId"`
		Deadline        timeutil.Date `json:"deadline"`
	}
	aiDraftPing struct {
		SpaceID    id.ID    `json:"spaceId"`
		Recipients []id.ID  `json:"recipients"`
		Message    string   `json:"message"`
		Channels   []string `json:"channels"`
		TaskID     *id.ID   `json:"taskId,omitempty"`
	}
	aiDraftReview struct {
		TaskID     id.ID  `json:"taskId"`
		EvidenceID id.ID  `json:"evidenceId"`
		Matched    bool   `json:"matched"`
		Reason     string `json:"reason"`
	}
	aiDraftEvidence struct {
		TaskID        id.ID   `json:"taskId"`
		URL           string  `json:"url,omitempty"`
		Note          string  `json:"note,omitempty"`
		AttachmentIDs []id.ID `json:"attachmentIds,omitempty"`
		// WaitsForPhoto: an upload link was made and no photo came yet.
		WaitsForPhoto bool `json:"waitsForPhoto,omitempty"`
	}
)

// aiDraftOut is what an AI is told of the draft it made.
type aiDraftOut struct {
	ID            string            `json:"id"`
	Ringkasan     string            `json:"ringkasan"`
	Tautan        string            `json:"tautanKonfirmasi"`
	BerlakuSampai time.Time         `json:"berlakuSampai"`
	Pratinjau     []api.AIDraftLine `json:"pratinjau"`
	Catatan       string            `json:"catatan"`
}

const aiDraftNote = "Belum ada yang terjadi. Kirim tautan ini ke pemilik akun; ia membukanya di Space sendiri lalu menekan Setuju atau Tolak. Jangan menganggap draf disetujui karena ada balasan \"ya\" di chat."

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// aiNewDraft keeps a draft for the member of the AI c and answers with its
// confirmation link. The caller has checked the scope and what it can of
// the member's rights; they are checked again on Setuju.
func (s *Server) aiNewDraft(r *http.Request, p *principal, c *aiCaller, kind, summary string, payload any, lines []api.AIDraftLine) (aiDraftOut, error) {
	if err := s.aiLimit(c, 1); err != nil {
		return aiDraftOut{}, err
	}
	pb, err := json.Marshal(payload)
	if err != nil {
		return aiDraftOut{}, err
	}
	lb, err := json.Marshal(lines)
	if err != nil {
		return aiDraftOut{}, err
	}
	token, err := randomToken()
	if err != nil {
		return aiDraftOut{}, err
	}
	if len([]rune(summary)) > 300 {
		summary = string([]rune(summary)[:299]) + "…"
	}
	now := s.now().UTC().Truncate(time.Microsecond)
	d := store.AIDraft{ID: id.New(), UserID: p.User.ID, ConnectionID: c.conn.ID, Kind: kind, Summary: summary,
		Payload: pb, Preview: lb, CreatedAt: now, ExpiresAt: now.Add(aiDraftTTL)}
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		if _, err := s.lockedAccount(r, q, p); err != nil {
			return err
		}
		n, err := s.store.CountPendingAIDrafts(r.Context(), q, c.conn.ID, now)
		if err != nil {
			return err
		}
		if n >= aiDraftMaxPending {
			return s.aiReject(http.StatusTooManyRequests, "drafts_pending", fmt.Sprintf("Sudah ada %d draf yang menunggu konfirmasi dari token ini. Minta pemiliknya menyetujui atau menolaknya dulu di Space (Untukku).", n), nil)
		}
		if err := s.store.CreateAIDraft(r.Context(), q, d, auth.HashToken(token)); err != nil {
			return err
		}
		return s.record(r, q, p, store.AuditEvent{Action: "ai.draft_create", TargetType: "ai_draft", TargetID: &d.ID,
			After: map[string]any{"kind": kind, "summary": summary, "items": len(lines)}})
	})
	if err != nil {
		return aiDraftOut{}, err
	}
	return aiDraftOut{ID: d.ID.String(), Ringkasan: summary, Tautan: s.origin() + "/k/" + token,
		BerlakuSampai: d.ExpiresAt, Pratinjau: lines, Catatan: aiDraftNote}, nil
}

// aiDraftResult is the answer of a siapkan_* tool: the preview and the
// link, as text and data.
func aiDraftResult(d aiDraftOut, extra map[string]any) map[string]any {
	var b strings.Builder
	b.WriteString("Draf disiapkan: " + d.Ringkasan + ".\n")
	for _, l := range d.Pratinjau {
		b.WriteString("- " + l.Text)
		if l.Invalid != "" {
			b.WriteString(" [DILEWATI: " + l.Invalid + "]")
		}
		b.WriteString("\n")
	}
	b.WriteString("Tautan konfirmasi (berlaku 24 jam): " + d.Tautan + "\n" + d.Catatan)
	data := map[string]any{"draf": d}
	for k, v := range extra {
		data[k] = v
	}
	res := mcpResult(b.String(), data)
	return res
}

func draftAPI(d store.AIDraft, now time.Time) api.AIDraft {
	out := api.AIDraft{ID: d.ID, Kind: d.Kind, Via: d.ConnectionName, Summary: d.Summary, CreatedAt: d.CreatedAt.UTC(), ExpiresAt: d.ExpiresAt.UTC(), Status: d.Status, Lines: []api.AIDraftLine{}}
	_ = json.Unmarshal(d.Preview, &out.Lines)
	if d.Expired(now) {
		out.Status = "expired"
	}
	return out
}

// Confirming runs Space's handlers as the member, from a page session that
// has no app session behind it: lockedAccount accepts the member whose
// draft it is, and the audit names the draft and the AI that prepared it
// ("dikonfirmasi dari draf Muse").
type aiDraftCtxKey struct{}

type aiDraftCtx struct {
	draft  id.ID
	userID id.ID
	via    string
}

func aiDraftOf(ctx context.Context) *aiDraftCtx {
	d, _ := ctx.Value(aiDraftCtxKey{}).(*aiDraftCtx)
	return d
}

// aiDraftAudit marks an audit event made while confirming a draft.
func aiDraftAudit(ctx context.Context, e *store.AuditEvent) {
	d := aiDraftOf(ctx)
	if d == nil {
		return
	}
	after := map[string]any{}
	if m, ok := e.After.(map[string]any); ok {
		for k, v := range m {
			after[k] = v
		}
	} else if e.After != nil {
		after["value"] = e.After
	}
	after["via"] = d.via
	after["confirmedDraft"] = d.draft.String()
	e.After = after
}

// runAs runs a handler of Space's API as p with a JSON body and path
// values, the way the member's app would call it, and returns its answer.
func (s *Server) runAs(ctx context.Context, p *principal, h func(http.ResponseWriter, *http.Request, *principal) error, path map[string]string, body any) ([]byte, error) {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return nil, err
		}
	}
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/", &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range path {
		req.SetPathValue(k, v)
	}
	rec := httptest.NewRecorder()
	if err := h(rec, req, p); err != nil {
		return nil, err
	}
	return rec.Body.Bytes(), nil
}

// errText is what the member reads of a failed item.
func errText(err error) string {
	var ae *apiError
	switch {
	case errors.As(err, &ae):
		return ae.message
	case errors.Is(err, store.ErrNotFound), errors.Is(err, errNotFound):
		return "Data tidak ditemukan (mungkin sudah dihapus atau kamu tidak lagi berhak)."
	}
	return "Space sedang bermasalah."
}

// aiDecideDraft settles the draft d for its owner u: Setuju carries it out
// item by item as u, Tolak only records the refusal. A draft of someone
// else is not found; an expired or settled one cannot be decided.
func (s *Server) aiDecideDraft(r *http.Request, u store.User, did id.ID, action string) (api.AIDraftOutcome, error) {
	if action != "setuju" && action != "tolak" {
		return api.AIDraftOutcome{}, badRequest("Pilih setuju atau tolak.")
	}
	now := s.now().UTC().Truncate(time.Microsecond)
	p := &principal{User: u, monitor: &monitorState{}}
	var d store.AIDraft
	status := map[string]string{"setuju": "confirmed", "tolak": "rejected"}[action]
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		var err error
		d, err = s.store.AIDraft(r.Context(), q, did, true)
		if err != nil || d.UserID != u.ID {
			return errNotFound
		}
		if d.Status != "pending" {
			return conflict("Draf ini sudah " + map[string]string{"confirmed": "disetujui", "rejected": "ditolak"}[d.Status] + ".")
		}
		if d.Expired(now) {
			return fail(http.StatusGone, api.CodeConflict, "Draf ini sudah kedaluwarsa (lebih dari 24 jam). Minta AI-mu menyiapkannya lagi.")
		}
		if d.Kind == "evidence" && action == "setuju" {
			var ev aiDraftEvidence
			if json.Unmarshal(d.Payload, &ev) == nil && ev.URL == "" && ev.Note == "" && len(ev.AttachmentIDs) == 0 {
				return conflict("Foto bukti belum diunggah lewat tautan unggah. Unggah dulu, atau tolak draf ini.")
			}
		}
		// Claimed before it runs, so a second press never runs it twice.
		if err := s.store.DecideAIDraft(r.Context(), q, d.ID, status, map[string]any{"running": action == "setuju"}, now); err != nil {
			return conflict("Draf ini sudah diputuskan.")
		}
		return s.record(r, q, p, store.AuditEvent{Action: "ai.draft_" + map[string]string{"setuju": "confirm", "tolak": "reject"}[action],
			TargetType: "ai_draft", TargetID: &d.ID, After: map[string]any{"kind": d.Kind, "summary": d.Summary, "via": d.ConnectionName}})
	})
	if err != nil {
		return api.AIDraftOutcome{}, err
	}
	d.Status, d.DecidedAt = status, &now
	out := api.AIDraftOutcome{Draft: draftAPI(d, now), Results: []string{}}
	if action == "tolak" {
		return out, nil
	}
	ctx := context.WithValue(r.Context(), aiDraftCtxKey{}, &aiDraftCtx{draft: d.ID, userID: u.ID, via: d.ConnectionName})
	ok := func(msg string) { out.Done++; out.Results = append(out.Results, msg) }
	bad := func(what string, err error) {
		out.Failed++
		out.Results = append(out.Results, what+": gagal, "+errText(err))
		if _, isAPI := err.(*apiError); !isAPI && !errors.Is(err, store.ErrNotFound) && !errors.Is(err, errNotFound) {
			s.log.Error("ai draft", "request_id", requestID(r.Context()), "draft", d.ID, "err", err)
		}
	}
	switch d.Kind {
	case "tasks":
		var pl aiDraftTasks
		if err := json.Unmarshal(d.Payload, &pl); err != nil {
			return out, err
		}
		for _, row := range pl.Rows {
			dl := row.Deadline
			req := api.TaskWriteRequest{OwnerDivisionID: row.OwnerDivisionID, SpaceIDs: []id.ID{row.SpaceID}, Title: row.Title,
				ExpectedOutput: row.Expected, AssigneeID: row.AssigneeID, DeadlineDate: &dl}
			if _, err := s.runAs(ctx, p, s.createTask, map[string]string{"spaceId": row.SpaceID.String()}, req); err != nil {
				bad("\""+row.Title+"\"", err)
				continue
			}
			ok("Tugas dibuat: \"" + row.Title + "\"")
		}
	case "ping":
		var pl aiDraftPing
		if err := json.Unmarshal(d.Payload, &pl); err != nil {
			return out, err
		}
		req := api.PingRequest{Message: pl.Message, Recipients: pl.Recipients, Channels: pl.Channels}
		if pl.TaskID != nil {
			req.SourceKind, req.SourceID = "task", pl.TaskID
		}
		if _, err := s.runAs(ctx, p, s.sendPing, map[string]string{"spaceId": pl.SpaceID.String()}, req); err != nil {
			bad("Ping", err)
		} else {
			ok(fmt.Sprintf("Ping terkirim ke %d orang.", len(pl.Recipients)))
		}
	case "review":
		var pl aiDraftReview
		if err := json.Unmarshal(d.Payload, &pl); err != nil {
			return out, err
		}
		version, err := s.taskVersionNow(ctx, pl.TaskID)
		if err == nil {
			req := api.TaskEvidenceReviewRequest{Matched: pl.Matched, Reason: pl.Reason, ExpectedVersion: version}
			_, err = s.runAs(ctx, p, s.reviewTaskEvidence, map[string]string{"taskId": pl.TaskID.String(), "evidenceId": pl.EvidenceID.String()}, req)
		}
		switch {
		case err != nil:
			bad("Tinjauan", err)
		case pl.Matched:
			ok("Bukti di-ACC.")
		default:
			ok("Revisi diminta.")
		}
	case "evidence":
		var pl aiDraftEvidence
		if err := json.Unmarshal(d.Payload, &pl); err != nil {
			return out, err
		}
		version, err := s.taskVersionNow(ctx, pl.TaskID)
		if err == nil {
			req := api.TaskEvidenceRequest{URL: pl.URL, Note: pl.Note, AttachmentIDs: pl.AttachmentIDs, ExpectedVersion: version}
			_, err = s.runAs(ctx, p, s.submitTaskEvidence, map[string]string{"taskId": pl.TaskID.String()}, req)
		}
		if err != nil {
			bad("Setoran bukti", err)
		} else {
			ok("Bukti disetor; tugas menunggu tinjauan.")
		}
	}
	if err := s.store.SetAIDraftResult(r.Context(), s.store.DB(), d.ID, out); err != nil {
		s.log.Error("ai draft result", "draft", d.ID, "err", err)
	}
	return out, nil
}

// taskVersionNow is a task's version as it is now: a draft confirmed later
// applies to the task as it stands, and its handler checks what matters
// (the evidence still waiting, the member still holding the task).
func (s *Server) taskVersionNow(ctx context.Context, tid id.ID) (int64, error) {
	t, err := s.store.Task(ctx, s.store.DB(), tid, store.LockNone)
	if err != nil {
		return 0, errNotFound
	}
	return t.Version, nil
}

// listAIDrafts is GET /api/me/ai-drafts: the member's drafts that wait for
// them, for Untukku and Ace's island.
func (s *Server) listAIDrafts(w http.ResponseWriter, r *http.Request, p *principal) error {
	if err := s.person(p); err != nil {
		return err
	}
	now := s.now()
	ds, err := s.store.PendingAIDrafts(r.Context(), s.store.DB(), p.User.ID, now)
	if err != nil {
		return err
	}
	out := []api.AIDraft{}
	for _, d := range ds {
		out = append(out, draftAPI(d, now))
	}
	writeJSON(w, http.StatusOK, api.List[api.AIDraft]{Items: out})
	return nil
}

// decideAIDraftAPI is POST /api/me/ai-drafts/{draftId}/decide, Setuju or
// Tolak from Untukku. Only with the member's app session: never an AI.
func (s *Server) decideAIDraftAPI(w http.ResponseWriter, r *http.Request, p *principal) error {
	if err := s.person(p); err != nil {
		return err
	}
	did, err := pathID(r, "draftId")
	if err != nil {
		return err
	}
	var req api.AIDraftDecision
	if err := readJSON(r, &req); err != nil {
		return err
	}
	out, err := s.aiDecideDraft(r, p.User, did, req.Action)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

//go:embed ai_confirm.html
var aiConfirmHTML string

var aiConfirmTmpl = template.Must(template.New("k").Parse(aiConfirmHTML))

type aiConfirmPage struct {
	Title, Island, State, Nonce, CSRF, Error, Heading, User, Expires, YesLabel string
	Draft                                                                      api.AIDraft
	Results                                                                    []string
}

func (s *Server) renderConfirm(w http.ResponseWriter, status int, pg aiConfirmPage) {
	nb := make([]byte, 16)
	rand.Read(nb)
	pg.Nonce = base64.RawStdEncoding.EncodeToString(nb)
	if pg.Title == "" {
		pg.Title = "Konfirmasi draf AI"
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'nonce-"+pg.Nonce+"'; script-src 'nonce-"+pg.Nonce+"'; img-src data:; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	w.WriteHeader(status)
	if err := aiConfirmTmpl.Execute(w, pg); err != nil {
		s.log.Error("ai confirm page", "err", err)
	}
}

var draftYesLabel = map[string]string{"tasks": "Setuju, buat tugas", "ping": "Setuju, kirim Ping", "review": "Setuju, kirim tinjauan", "evidence": "Setuju, setor bukti"}

// confirmPage answers GET and POST /k/{token}.
func (s *Server) confirmPage(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	gone := func(status int, heading, msg string) {
		s.renderConfirm(w, status, aiConfirmPage{Island: "Draf tidak tersedia", State: "gone", Heading: heading, Error: msg})
	}
	if len(token) < 20 || len(token) > 100 {
		gone(http.StatusNotFound, "Tautan tidak dikenal", "Tautan konfirmasi ini tidak dikenal Space. Periksa lagi tautannya.")
		return
	}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := r.ParseForm(); err != nil {
			gone(http.StatusBadRequest, "Permintaan tidak valid", "Muat ulang halaman ini lalu coba lagi.")
			return
		}
	}
	u, signed := s.pageUser(r)
	if !signed && s.adoptWebSession(w, r) {
		return
	}
	action := r.PostFormValue("action")
	if r.Method == http.MethodPost && action == "masuk" {
		if !s.checkPageCSRF(r) {
			gone(http.StatusForbidden, "Permintaan tidak valid", "Muat ulang halaman ini lalu coba lagi.")
			return
		}
		lu, msg := s.pageLogin(r, r.PostFormValue("email"), r.PostFormValue("password"))
		if msg != "" {
			s.renderConfirm(w, http.StatusOK, aiConfirmPage{Island: "Menunggu konfirmasimu", State: "signin", CSRF: s.pageCSRF(r), Error: msg})
			return
		}
		if lu.Kind == api.AccountOrganizationAdmin {
			s.renderConfirm(w, http.StatusForbidden, aiConfirmPage{Island: "Menunggu konfirmasimu", State: "signin", CSRF: s.pageCSRF(r), Error: "Akun admin bersama tidak memiliki draf AI. Masuk dengan akun pribadimu."})
			return
		}
		s.setPageSession(w, lu)
		http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
		return
	}
	if !signed {
		s.renderConfirm(w, http.StatusOK, aiConfirmPage{Island: "Menunggu konfirmasimu", State: "signin", CSRF: s.pageCSRF(r)})
		return
	}
	d, err := s.store.AIDraftByLink(r.Context(), s.store.DB(), auth.HashToken(token))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.log.Error("ai confirm page", "request_id", requestID(r.Context()), "err", err)
		gone(http.StatusInternalServerError, "Space sedang bermasalah", "Coba lagi sebentar lagi.")
		return
	}
	if err != nil || d.UserID != u.ID {
		// Someone else's draft says nothing of what it holds.
		gone(http.StatusNotFound, "Draf ini bukan milik akunmu", "Draf AI hanya bisa dibuka dan disetujui pemilik akun yang menyiapkannya. Bila ini drafmu, masuk dengan akun yang benar.")
		return
	}
	now := s.now()
	view := draftAPI(d, now)
	if r.Method == http.MethodPost && (action == "setuju" || action == "tolak") {
		if !s.checkPageCSRF(r) {
			gone(http.StatusForbidden, "Permintaan tidak valid", "Muat ulang halaman ini lalu coba lagi.")
			return
		}
		out, err := s.aiDecideDraft(r, u, d.ID, action)
		if err != nil {
			var ae *apiError
			if errors.As(err, &ae) && ae.status != http.StatusGone && view.Status == "pending" {
				s.renderConfirm(w, ae.status, aiConfirmPage{Island: "Menunggu konfirmasimu", State: "preview", CSRF: s.pageCSRF(r), Draft: view,
					User: u.DisplayName, Expires: timeutil.Format(d.ExpiresAt, timeutil.Zone("Asia/Jakarta"), "Mon 2 Jan 2006 15.04 MST"), YesLabel: draftYesLabel[d.Kind], Error: ae.message})
				return
			}
			gone(http.StatusConflict, "Draf tidak bisa diputuskan", errText(err))
			return
		}
		heading, island := "Draf ditolak", "Ditolak, tidak ada yang berubah"
		if action == "setuju" {
			heading, island = "Selesai", fmt.Sprintf("%d berhasil", out.Done)
			if out.Failed > 0 {
				heading, island = "Sebagian gagal", fmt.Sprintf("%d berhasil, %d gagal", out.Done, out.Failed)
			}
		} else {
			out.Results = []string{"Tidak ada yang dijalankan. AI-mu tidak diberi tahu otomatis."}
		}
		s.renderConfirm(w, http.StatusOK, aiConfirmPage{Island: island, State: "done", Heading: heading, Draft: out.Draft, Results: out.Results})
		return
	}
	switch view.Status {
	case "expired":
		gone(http.StatusGone, "Draf sudah kedaluwarsa", "Draf AI berlaku 24 jam. Minta AI-mu menyiapkannya lagi bila masih perlu.")
		return
	case "confirmed", "rejected":
		var res api.AIDraftOutcome
		_ = json.Unmarshal(d.Result, &res)
		heading := map[string]string{"confirmed": "Draf ini sudah disetujui", "rejected": "Draf ini sudah ditolak"}[view.Status]
		s.renderConfirm(w, http.StatusOK, aiConfirmPage{Island: "Sudah diputuskan", State: "done", Heading: heading, Draft: view, Results: res.Results})
		return
	}
	s.renderConfirm(w, http.StatusOK, aiConfirmPage{Island: "Menunggu konfirmasimu", State: "preview", CSRF: s.pageCSRF(r), Draft: view,
		User: u.DisplayName, Expires: timeutil.Format(d.ExpiresAt, timeutil.Zone("Asia/Jakarta"), "Mon 2 Jan 2006 15.04 MST"), YesLabel: draftYesLabel[d.Kind]})
}

// aiDraftRoutes adds the confirmation page, the upload link and the
// member's draft list.
func (s *Server) aiDraftRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /k/{token}", s.confirmPage)
	mux.HandleFunc("POST /k/{token}", s.confirmPage)
	mux.Handle("GET /api/me/ai-drafts", s.handle(s.listAIDrafts))
	mux.Handle("POST /api/me/ai-drafts/{draftId}/decide", s.handle(s.decideAIDraftAPI))
	mux.HandleFunc("GET /unggah/{token}", s.uploadPage)
	mux.HandleFunc("POST /unggah/{token}", s.uploadPage)
	mux.HandleFunc("PUT /unggah/{token}", s.uploadPage)
}
