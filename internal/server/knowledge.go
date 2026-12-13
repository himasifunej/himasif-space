package server

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/authz"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// Pengetahuan HIMASIF (#112): one page of the organization's knowledge, as
// Markdown, that every signed-in person reads in Space and connected AIs
// read as the MCP resource himasif://pengetahuan. BPH members and kadiv of
// a period that is not closed edit it; every save is a new version, none
// is ever deleted. An AI proposes a change to one "## " section
// (usulkan_pengetahuan); a BPH member or a kadiv accepts or rejects it.

//go:embed knowledge_seed.md
var knowledgeSeed string

// knowledgeMax bounds the page, as the column does.
const knowledgeMax = 60000

// ensureKnowledge writes the starting text as version 1 when the page has
// none yet. When the newest version is still a starting text Space wrote
// and the starting text has changed since (a new knowledge_seed.md), it
// writes the new one as the next version, once: nobody edited the page,
// so nothing is overwritten. A page BPH, a kadiv or an accepted proposal
// saved (source app or proposal) is never touched. Concurrent callers
// write each once.
func (s *Server) ensureKnowledge(ctx context.Context, q store.Querier) error {
	if _, err := q.Exec(ctx, `insert into knowledge_versions (version, body, summary, source, created_at)
		values (1, $1, 'Isi awal dari Space', 'seed', $2) on conflict do nothing`, knowledgeSeed, s.now()); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `insert into knowledge_versions (version, body, summary, source, created_at)
		select v.version + 1, $1, 'Isi awal diperbarui Space', 'seed', $2
		from (select version, body, source from knowledge_versions order by version desc limit 1) v
		where v.source = 'seed' and v.body <> $1
		on conflict do nothing`, knowledgeSeed, s.now())
	return err
}

// currentKnowledge returns the newest version.
func (s *Server) currentKnowledge(ctx context.Context, q store.Querier) (api.Knowledge, error) {
	if err := s.ensureKnowledge(ctx, q); err != nil {
		return api.Knowledge{}, err
	}
	var k api.Knowledge
	var by *string
	err := q.QueryRow(ctx, `select v.version, v.body, v.summary, v.created_at, u.display_name,
		(select count(*) from knowledge_proposals where status = 'pending')
		from knowledge_versions v left join users u on u.id = v.created_by order by v.version desc limit 1`).
		Scan(&k.Version, &k.Body, &k.Summary, &k.UpdatedAt, &by, &k.Pending)
	if err != nil {
		return k, err
	}
	if by != nil {
		k.UpdatedBy = *by
	}
	k.UpdatedAt = k.UpdatedAt.UTC()
	k.Board, err = runningBoard(ctx, q)
	return k, err
}

// knowledgeEditor reports whether a person may edit the page and decide
// proposals: a member of BPH, or a kadiv or pendamping (authz.LeadRoles,
// PDM-06), in a period that is not closed.
func (s *Server) knowledgeEditor(ctx context.Context, q store.Querier, p *principal) (bool, error) {
	if p.admin() {
		return false, nil
	}
	var ok bool
	err := q.QueryRow(ctx, `select exists(select 1 from memberships m join periods p on p.id = m.period_id
		join divisions d on d.id = m.division_id
		where m.user_id = $1 and m.removed_at is null and p.status <> 'closed' and (m.role = any($3) or d.slug = $2))`,
		p.User.ID, api.DivisionSlugBPH, authz.LeadRoles).Scan(&ok)
	return ok, err
}

const knowledgeEditorsOnly = "Hanya BPH, kadiv, dan pendamping kadiv yang dapat menyunting Pengetahuan HIMASIF."

func (s *Server) getKnowledge(w http.ResponseWriter, r *http.Request, p *principal) error {
	var k api.Knowledge
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		var err error
		if k, err = s.currentKnowledge(r.Context(), q); err != nil {
			return err
		}
		k.CanEdit, err = s.knowledgeEditor(r.Context(), q, p)
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, k)
	return nil
}

// saveKnowledge is PUT /api/knowledge: a new version over BaseVersion.
func (s *Server) saveKnowledge(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.KnowledgeSave
	if err := readJSON(r, &req); err != nil {
		return err
	}
	body := strings.TrimSpace(strings.ReplaceAll(req.Body, "\r\n", "\n"))
	summary := strings.TrimSpace(req.Summary)
	switch {
	case body == "":
		return badRequest("Isi Pengetahuan tidak boleh kosong.")
	case len(body) > knowledgeMax:
		return badRequest("Isi Pengetahuan terlalu panjang (paling banyak 60.000 karakter).")
	case len([]rune(summary)) > 200:
		return badRequest("Ringkasan perubahan paling panjang 200 karakter.")
	}
	var out api.Knowledge
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx := r.Context()
		ok, err := s.knowledgeEditor(ctx, q, p)
		if err != nil {
			return err
		}
		if !ok {
			return fail(http.StatusForbidden, api.CodeForbidden, knowledgeEditorsOnly)
		}
		if _, err := q.Exec(ctx, `lock table knowledge_versions in exclusive mode`); err != nil {
			return err
		}
		cur, err := s.currentKnowledge(ctx, q)
		if err != nil {
			return err
		}
		if req.BaseVersion != cur.Version {
			return conflict("Pengetahuan sudah diubah orang lain (versi " + strconv.Itoa(cur.Version) + "). Muat ulang, lalu ulangi perubahanmu.")
		}
		if body == strings.TrimSpace(cur.Body) {
			out = cur
			return nil
		}
		v, err := s.addKnowledgeVersion(r, q, p, cur.Version, body, summary, "app", nil)
		if err != nil {
			return err
		}
		out, err = s.currentKnowledge(ctx, q)
		out.Version = v
		return err
	})
	if err != nil {
		return err
	}
	out.CanEdit = true
	writeJSON(w, http.StatusOK, out)
	return nil
}

// addKnowledgeVersion writes version cur+1 and audits it. Call it with the
// table locked.
func (s *Server) addKnowledgeVersion(r *http.Request, q store.Querier, p *principal, cur int, body, summary, source string, proposal *id.ID) (int, error) {
	v := cur + 1
	if _, err := q.Exec(r.Context(), `insert into knowledge_versions (version, body, summary, source, created_by, created_at)
		values ($1, $2, $3, $4, $5, $6)`, v, body, summary, source, p.User.ID, s.now()); err != nil {
		return 0, err
	}
	after := map[string]any{"version": v, "summary": summary, "length": len(body)}
	if proposal != nil {
		after["proposal"] = proposal.String()
	}
	return v, s.record(r, q, p, store.AuditEvent{Action: "knowledge.save", TargetType: "knowledge", After: after})
}

func (s *Server) knowledgeVersions(w http.ResponseWriter, r *http.Request, p *principal) error {
	out := []api.KnowledgeVersion{}
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		if err := s.ensureKnowledge(r.Context(), q); err != nil {
			return err
		}
		return each(r.Context(), q, func(scan func(...any) error) error {
			var v api.KnowledgeVersion
			var by *string
			if err := scan(&v.Version, &v.Summary, &v.Source, &v.CreatedAt, &by); err != nil {
				return err
			}
			if by != nil {
				v.Author = *by
			}
			v.CreatedAt = v.CreatedAt.UTC()
			out = append(out, v)
			return nil
		}, `select v.version, v.summary, v.source, v.created_at, u.display_name from knowledge_versions v
			left join users u on u.id = v.created_by order by v.version desc limit 200`)
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.KnowledgeVersion]{Items: out})
	return nil
}

func (s *Server) knowledgeVersion(w http.ResponseWriter, r *http.Request, p *principal) error {
	n, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || n < 1 {
		return errNotFound
	}
	var v api.KnowledgeVersion
	var by *string
	err = s.store.DB().QueryRow(r.Context(), `select v.version, v.summary, v.source, v.created_at, u.display_name, v.body
		from knowledge_versions v left join users u on u.id = v.created_by where v.version = $1`, n).
		Scan(&v.Version, &v.Summary, &v.Source, &v.CreatedAt, &by, &v.Body)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	if by != nil {
		v.Author = *by
	}
	v.CreatedAt = v.CreatedAt.UTC()
	writeJSON(w, http.StatusOK, v)
	return nil
}

// knowledgeHeading returns the title of a "## " heading line, or "".
func knowledgeHeading(line string) (string, bool) {
	t := strings.TrimSpace(line)
	if strings.HasPrefix(t, "## ") {
		return strings.TrimSpace(t[3:]), true
	}
	return "", false
}

func knowledgeTopHeading(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "# ") || strings.HasPrefix(t, "## ")
}

// knowledgeSections lists the "## " headings of a page.
func knowledgeSections(body string) []string {
	out := []string{}
	for _, l := range strings.Split(body, "\n") {
		if h, ok := knowledgeHeading(l); ok {
			out = append(out, h)
		}
	}
	return out
}

// knowledgeHasSection reports whether body has the "## " section named
// section (ignoring case and spaces).
func knowledgeHasSection(body, section string) bool {
	for _, h := range knowledgeSections(body) {
		if strings.EqualFold(h, strings.TrimSpace(section)) {
			return true
		}
	}
	return false
}

// knowledgeSection returns the text of a "## " section, without its
// heading, and whether it exists.
func knowledgeSection(body, section string) (string, bool) {
	lines := strings.Split(body, "\n")
	for i, l := range lines {
		if h, ok := knowledgeHeading(l); ok && strings.EqualFold(h, strings.TrimSpace(section)) {
			end := len(lines)
			for j := i + 1; j < len(lines); j++ {
				if knowledgeTopHeading(lines[j]) {
					end = j
					break
				}
			}
			return strings.TrimSpace(strings.Join(lines[i+1:end], "\n")), true
		}
	}
	return "", false
}

// knowledgeApply replaces the "## section" of body with text, or adds the
// section at the end when the page has none of that name.
func knowledgeApply(body, section, text string) string {
	section, text = strings.TrimSpace(section), strings.TrimSpace(text)
	lines := strings.Split(body, "\n")
	for i, l := range lines {
		if h, ok := knowledgeHeading(l); ok && strings.EqualFold(h, section) {
			end := len(lines)
			for j := i + 1; j < len(lines); j++ {
				if knowledgeTopHeading(lines[j]) {
					end = j
					break
				}
			}
			out := append([]string{}, lines[:i+1]...)
			out = append(out, "", text, "")
			out = append(out, lines[end:]...)
			return strings.TrimSpace(strings.Join(out, "\n")) + "\n"
		}
	}
	return strings.TrimSpace(body) + "\n\n## " + section + "\n\n" + text + "\n"
}

const knowledgeProposalColumns = `k.id, k.section, k.body, k.reason, k.status, k.base_version, pu.display_name, k.via, k.created_at,
	du.display_name, k.decided_at, k.decision_note`

func scanKnowledgeProposal(scan func(...any) error) (api.KnowledgeProposal, error) {
	var k api.KnowledgeProposal
	var decidedBy *string
	err := scan(&k.ID, &k.Section, &k.Body, &k.Reason, &k.Status, &k.BaseVersion, &k.ProposedBy, &k.Via, &k.CreatedAt, &decidedBy, &k.DecidedAt, &k.Note)
	if decidedBy != nil {
		k.DecidedBy = *decidedBy
	}
	k.CreatedAt = k.CreatedAt.UTC()
	k.DecidedAt = utcPtr(k.DecidedAt)
	return k, err
}

func (s *Server) knowledgeProposals(w http.ResponseWriter, r *http.Request, p *principal) error {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "pending"
	}
	if status != "pending" && status != "all" {
		return badRequest("status harus pending atau all.")
	}
	out := []api.KnowledgeProposal{}
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		cur, err := s.currentKnowledge(r.Context(), q)
		if err != nil {
			return err
		}
		return each(r.Context(), q, func(scan func(...any) error) error {
			k, err := scanKnowledgeProposal(scan)
			if err != nil {
				return err
			}
			k.Replaces = knowledgeHasSection(cur.Body, k.Section)
			out = append(out, k)
			return nil
		}, `select `+knowledgeProposalColumns+` from knowledge_proposals k join users pu on pu.id = k.proposed_by
			left join users du on du.id = k.decided_by where ($1 = 'all' or k.status = 'pending')
			order by (k.status = 'pending') desc, k.created_at desc limit 100`, status)
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.KnowledgeProposal]{Items: out})
	return nil
}

// decideKnowledgeProposal is POST /api/knowledge/proposals/{id}/accept and
// /reject. Accepting applies the section to the page as it is now.
func (s *Server) decideKnowledgeProposal(accept bool) func(http.ResponseWriter, *http.Request, *principal) error {
	return func(w http.ResponseWriter, r *http.Request, p *principal) error {
		pid, err := pathID(r, "proposalId")
		if err != nil {
			return err
		}
		var req api.KnowledgeDecision
		if err := readJSON(r, &req); err != nil {
			return err
		}
		note := strings.TrimSpace(req.Note)
		if len([]rune(note)) > 1000 {
			return badRequest("Catatan keputusan paling panjang 1000 karakter.")
		}
		var out api.KnowledgeProposal
		err = s.store.Tx(r.Context(), func(q store.Querier) error {
			ctx := r.Context()
			ok, err := s.knowledgeEditor(ctx, q, p)
			if err != nil {
				return err
			}
			if !ok {
				return fail(http.StatusForbidden, api.CodeForbidden, "Hanya BPH, kadiv, dan pendamping kadiv yang dapat memutuskan usulan Pengetahuan.")
			}
			if _, err := q.Exec(ctx, `lock table knowledge_versions in exclusive mode`); err != nil {
				return err
			}
			var section, body, status, via string
			err = q.QueryRow(ctx, `select section, body, status, via from knowledge_proposals where id = $1 for update`, pid).Scan(&section, &body, &status, &via)
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound
			}
			if err != nil {
				return err
			}
			if status != "pending" {
				return conflict("Usulan ini sudah diputuskan.")
			}
			now := s.now()
			var version *int
			if accept {
				cur, err := s.currentKnowledge(ctx, q)
				if err != nil {
					return err
				}
				next := knowledgeApply(cur.Body, section, body)
				if len(next) > knowledgeMax {
					return badRequest("Pengetahuan akan terlalu panjang bila usulan ini diterima.")
				}
				summary := "Usulan " + via + ": " + section
				if len([]rune(summary)) > 200 {
					summary = string([]rune(summary)[:200])
				}
				v, err := s.addKnowledgeVersion(r, q, p, cur.Version, next, summary, "proposal", &pid)
				if err != nil {
					return err
				}
				version = &v
			}
			newStatus := "rejected"
			if accept {
				newStatus = "accepted"
			}
			if _, err := q.Exec(ctx, `update knowledge_proposals set status = $2, decided_by = $3, decided_at = $4, decision_note = $5, version = $6 where id = $1`,
				pid, newStatus, p.User.ID, now, note, version); err != nil {
				return err
			}
			if err := s.record(r, q, p, store.AuditEvent{Action: "knowledge.proposal_" + newStatus, TargetType: "knowledge_proposal", TargetID: &pid,
				After: map[string]any{"section": section, "note": note}}); err != nil {
				return err
			}
			return each(ctx, q, func(scan func(...any) error) error {
				var err error
				out, err = scanKnowledgeProposal(scan)
				return err
			}, `select `+knowledgeProposalColumns+` from knowledge_proposals k join users pu on pu.id = k.proposed_by
				left join users du on du.id = k.decided_by where k.id = $1`, pid)
		})
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, out)
		return nil
	}
}

// proposeKnowledge records an AI's proposal for a section.
func (s *Server) proposeKnowledge(r *http.Request, p *principal, c *aiCaller, section, body, reason string) (api.KnowledgeProposal, error) {
	section, body, reason = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(section), "## ")), strings.TrimSpace(body), strings.TrimSpace(reason)
	switch {
	case section == "" || len([]rune(section)) > 120:
		return api.KnowledgeProposal{}, badRequest("bagian wajib diisi: judul bagian (## …) yang diubah atau ditambah, paling panjang 120 karakter.")
	case body == "" || len([]rune(body)) > 8000:
		return api.KnowledgeProposal{}, badRequest("isi wajib diisi, paling panjang 8000 karakter: teks lengkap bagian itu setelah diubah.")
	case len([]rune(reason)) > 1000:
		return api.KnowledgeProposal{}, badRequest("alasan paling panjang 1000 karakter.")
	case strings.Contains(body, "\n# ") || strings.HasPrefix(body, "# "):
		return api.KnowledgeProposal{}, badRequest("isi tidak boleh memuat judul halaman (# …); pakai ### untuk subjudul di dalam bagian.")
	}
	var lines []string
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "## ") {
			l = "#" + strings.TrimSpace(l)
		}
		lines = append(lines, l)
	}
	body = strings.Join(lines, "\n")
	var out api.KnowledgeProposal
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		ctx := r.Context()
		var pending int
		if err := q.QueryRow(ctx, `select count(*) from knowledge_proposals where proposed_by = $1 and status = 'pending'`, p.User.ID).Scan(&pending); err != nil {
			return err
		}
		if pending >= 10 {
			return badRequest("Sudah ada 10 usulan darimu yang menunggu keputusan BPH, kadiv, atau pendamping kadiv. Tunggu sebagian diputuskan dulu.")
		}
		cur, err := s.currentKnowledge(ctx, q)
		if err != nil {
			return err
		}
		out = api.KnowledgeProposal{ID: id.New(), Section: section, Body: body, Reason: reason, Status: "pending",
			BaseVersion: cur.Version, ProposedBy: p.User.DisplayName, Via: c.conn.Name, CreatedAt: s.now().UTC(),
			Replaces: knowledgeHasSection(cur.Body, section)}
		if _, err := q.Exec(ctx, `insert into knowledge_proposals (id, section, body, reason, base_version, proposed_by, connection_id, via, created_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, out.ID, section, body, reason, cur.Version, p.User.ID, c.conn.ID, c.conn.Name, out.CreatedAt); err != nil {
			return err
		}
		return s.record(r, q, p, store.AuditEvent{Action: "knowledge.propose", TargetType: "knowledge_proposal", TargetID: &out.ID,
			After: map[string]any{"section": section, "baseVersion": cur.Version}})
	})
	return out, err
}
