package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/auth"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// One-time upload links for a photo of evidence (Space 1.1, note §12.2).
// siapkan_setor_bukti with foto=true makes an evidence draft and a link
// /unggah/<token>, valid thirty minutes for one image of at most 5 MB.
// The bytes come either from the AI (PUT with the raw image, as it holds
// the photo the member sent it) or from the member's browser (the page's
// form). They become an attachment of the task through Space's own upload
// handler, as the member, and are named in the draft. Nothing is submitted
// until the member confirms the draft: the link only carries a file.

const aiUploadMaxBytes = 5 << 20

var aiUploadTypes = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/gif": ".gif"}

// aiNewUploadLink makes the upload link of an evidence draft.
func (s *Server) aiNewUploadLink(ctx context.Context, draftID, userID, taskID id.ID) (string, time.Time, error) {
	token, err := randomToken()
	if err != nil {
		return "", time.Time{}, err
	}
	now := s.now().UTC().Truncate(time.Microsecond)
	l := store.AIUploadLink{DraftID: draftID, UserID: userID, TaskID: taskID, CreatedAt: now, ExpiresAt: now.Add(aiUploadTTL)}
	if err := s.store.CreateAIUploadLink(ctx, s.store.DB(), l, auth.HashToken(token)); err != nil {
		return "", time.Time{}, err
	}
	return s.origin() + "/unggah/" + token, l.ExpiresAt, nil
}

// uploadPage answers GET, POST and PUT /unggah/{token}.
func (s *Server) uploadPage(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	page := func(status int, state, heading, msg string) {
		if r.Method == http.MethodPut {
			code := api.CodeBadRequest
			if status == http.StatusCreated {
				writeJSON(w, status, map[string]any{"ok": true, "pesan": msg})
				return
			}
			if status == http.StatusNotFound || status == http.StatusGone {
				code = api.CodeNotFound
			}
			writeError(w, status, code, msg)
			return
		}
		pg := aiConfirmPage{Title: "Unggah foto bukti", Island: heading, State: state, Heading: heading, Error: msg}
		if state == "done" {
			pg.Results = []string{msg}
			pg.Draft.Summary = "Foto bukti"
			pg.Draft.Via = "tautan unggah"
		}
		s.renderConfirm(w, status, pg)
	}
	hash := auth.HashToken(token)
	l, err := s.store.AIUploadLinkByToken(r.Context(), s.store.DB(), hash, false)
	if err != nil || len(token) < 20 {
		page(http.StatusNotFound, "gone", "Tautan tidak dikenal", "Tautan unggah ini tidak dikenal Space.")
		return
	}
	now := s.now()
	if l.UsedAt != nil {
		page(http.StatusGone, "gone", "Tautan sudah dipakai", "Tautan unggah hanya untuk satu foto dan sudah dipakai.")
		return
	}
	if !now.Before(l.ExpiresAt) {
		page(http.StatusGone, "gone", "Tautan kedaluwarsa", "Tautan unggah berlaku 30 menit. Minta AI-mu menyiapkannya lagi.")
		return
	}
	d, err := s.store.AIDraft(r.Context(), s.store.DB(), l.DraftID, false)
	if err != nil || d.Status != "pending" || d.Expired(now) {
		page(http.StatusGone, "gone", "Draf tidak menunggu", "Draf setoran untuk foto ini sudah diputuskan atau kedaluwarsa.")
		return
	}
	if r.Method == http.MethodGet {
		s.renderUploadForm(w)
		return
	}
	if s.cfg.AttachmentDir == "" {
		page(http.StatusServiceUnavailable, "gone", "Unggah belum tersedia", "Penyimpanan lampiran Space belum dikonfigurasi, jadi foto tidak bisa diunggah. Setor tautan atau catatan saja.")
		return
	}
	var body io.Reader
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if r.Method == http.MethodPut {
		body = http.MaxBytesReader(w, r.Body, aiUploadMaxBytes)
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, aiUploadMaxBytes+64<<10)
		f, hdr, err := r.FormFile("foto")
		if err != nil {
			page(http.StatusBadRequest, "gone", "Foto belum dipilih", "Pilih satu foto (JPG, PNG atau WebP, paling besar 5 MB).")
			return
		}
		defer f.Close()
		body, name = f, hdr.Filename
	}
	// The type is decided by the bytes, never by the name.
	head := make([]byte, 512)
	n, _ := io.ReadFull(body, head)
	head = head[:n]
	ext, ok := aiUploadTypes[http.DetectContentType(head)]
	if !ok {
		page(http.StatusUnsupportedMediaType, "gone", "Bukan foto", "Hanya foto JPG, PNG, WebP atau GIF yang bisa diunggah lewat tautan ini.")
		return
	}
	name = strings.TrimSuffix(filepath.Base(strings.ReplaceAll(name, "\\", "/")), filepath.Ext(name))
	if name == "" || name == "." || name == "/" || len(name) > 100 {
		name = "foto-bukti"
	}
	name += ext
	u, err := s.store.UserByID(r.Context(), l.UserID)
	if err != nil || u.DisabledAt != nil {
		page(http.StatusGone, "gone", "Akun tidak aktif", "Akun pemilik tautan ini tidak aktif.")
		return
	}
	p := &principal{User: u, monitor: &monitorState{}}
	ctx := context.WithValue(r.Context(), aiDraftCtxKey{}, &aiDraftCtx{draft: d.ID, userID: u.ID, via: d.ConnectionName})
	aid := id.New()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPut, "/?name="+url.QueryEscape(name), io.MultiReader(strings.NewReader(string(head)), body))
	req.SetPathValue("taskId", l.TaskID.String())
	req.SetPathValue("attachmentId", aid.String())
	rec := httptest.NewRecorder()
	if err := s.uploadTaskAttachment(rec, req, p); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			page(http.StatusRequestEntityTooLarge, "gone", "Foto terlalu besar", "Foto paling besar 5 MB.")
			return
		}
		status := http.StatusBadRequest
		var ae *apiError
		if errors.As(err, &ae) {
			status = ae.status
		} else {
			s.log.Error("ai upload", "request_id", requestID(r.Context()), "err", err)
			status = http.StatusInternalServerError
		}
		page(status, "gone", "Unggah gagal", errText(err))
		return
	}
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		if err := s.store.UseAIUploadLink(r.Context(), q, hash, aid, now); err != nil {
			return conflict("Tautan unggah ini baru saja dipakai.")
		}
		d, err := s.store.AIDraft(r.Context(), q, d.ID, true)
		if err != nil || d.Status != "pending" {
			return conflict("Draf setoran untuk foto ini sudah diputuskan.")
		}
		var ev aiDraftEvidence
		if err := json.Unmarshal(d.Payload, &ev); err != nil {
			return err
		}
		ev.AttachmentIDs, ev.WaitsForPhoto = append(ev.AttachmentIDs, aid), false
		var lines []api.AIDraftLine
		_ = json.Unmarshal(d.Preview, &lines)
		for i := range lines {
			if lines[i].Invalid == aiPhotoWaiting {
				lines[i].Invalid = ""
				lines[i].Detail = "Foto: " + name
			}
		}
		pb, _ := json.Marshal(ev)
		lb, _ := json.Marshal(lines)
		return s.store.SetAIDraftPayload(r.Context(), q, d.ID, pb, lb)
	})
	if err != nil {
		page(http.StatusConflict, "gone", "Unggah tidak dicatat", errText(err))
		return
	}
	page(http.StatusCreated, "done", "Foto diterima", "Foto "+name+" masuk ke draf setoran. Kembali ke chat AI-mu: ia menanyakan \"Lanjut?\" sebelum menyetorkannya, atau memberimu tautan Setuju bila kamu memilih menyetujui di Space.")
}

// aiPhotoWaiting marks the preview line of a photo that has not come yet.
const aiPhotoWaiting = "foto belum diunggah lewat tautan unggah"

func (s *Server) renderUploadForm(w http.ResponseWriter) {
	pg := aiConfirmPage{Title: "Unggah foto bukti", Island: "Unggah foto bukti", State: "upload"}
	s.renderConfirm(w, http.StatusOK, pg)
}
