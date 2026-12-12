package server

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/mail"
	"github.com/himasifunej/himasif-space/internal/store"
)

// What members ask their AI that Space cannot do yet (#112). An AI records
// a short summary with catat_kebutuhan once its member agrees, never the
// chat; Space itself notes tools an AI called that it does not have or
// that failed. The owner and admin read them grouped by pattern, with how
// many people asked: in Pengaturan → Kebutuhan AI and in a weekly email
// (Monday from 07.00 WIB, to the organization admin account).

var needSpaces = regexp.MustCompile(`\s+`)

// needPattern is the key needs are grouped by: lower case, single spaces,
// no surrounding punctuation, at most 80 characters.
func needPattern(s string) string {
	s = strings.ToLower(needSpaces.ReplaceAllString(strings.TrimSpace(s), " "))
	s = strings.Trim(s, " .,;:!?\"'()[]")
	if r := []rune(s); len(r) > 80 {
		s = strings.TrimSpace(string(r[:80]))
	}
	return s
}

func clip(s string, n int) string {
	s = strings.TrimSpace(needSpaces.ReplaceAllString(s, " "))
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// noteAINeed records a need Space noticed itself (an unknown or failed
// tool). The same pattern from one connection is noted once in ten
// minutes, so an AI retrying does not fill the table. A failure to record
// is logged, never answered: the AI gets its answer either way.
func (s *Server) noteAINeed(r *http.Request, p *principal, c *aiCaller, kind, pattern, summary, tool string) {
	ctx := context.WithoutCancel(r.Context())
	pattern, summary = needPattern(pattern), clip(summary, 500)
	if pattern == "" || summary == "" {
		return
	}
	now := s.now()
	_, err := s.store.DB().Exec(ctx, `insert into ai_needs (id, kind, pattern, summary, tool, user_id, connection_id, via, created_at)
		select $1::uuid, $2::text, $3::text, $4::text, $5::text, $6::uuid, $7::uuid, $8::text, $9::timestamptz where not exists (select 1 from ai_needs
			where connection_id = $7::uuid and pattern = $3::text and created_at > $9::timestamptz - interval '10 minutes')`,
		id.New(), kind, pattern, summary, tool, p.User.ID, c.conn.ID, c.conn.Name, now)
	if err != nil {
		s.log.Error("ai.need note", "connection", c.conn.ID.String(), "err", err)
	}
}

// recordAINeed is catat_kebutuhan: a need the member agreed to record.
func (s *Server) recordAINeed(r *http.Request, p *principal, c *aiCaller, summary, pattern string) (string, error) {
	summary = strings.TrimSpace(summary)
	if summary == "" || len([]rune(summary)) > 500 {
		return "", badRequest("ringkasan wajib diisi, paling panjang 500 karakter: apa yang ia butuhkan dari Space, dengan kata-katamu sendiri, tanpa isi chat.")
	}
	if pattern == "" {
		words := strings.Fields(summary)
		if len(words) > 6 {
			words = words[:6]
		}
		pattern = strings.Join(words, " ")
	}
	pattern = needPattern(pattern)
	if pattern == "" {
		return "", badRequest("pola tidak valid: tulis 2–6 kata, mis. \"unggah foto bukti\".")
	}
	if err := s.aiLimit(c, 1); err != nil {
		return "", err
	}
	nid := id.New()
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		if _, err := q.Exec(r.Context(), `insert into ai_needs (id, kind, pattern, summary, user_id, connection_id, via, created_at)
			values ($1, 'request', $2, $3, $4, $5, $6, $7)`, nid, pattern, clip(summary, 500), p.User.ID, c.conn.ID, c.conn.Name, s.now()); err != nil {
			return err
		}
		return s.record(r, q, p, store.AuditEvent{Action: "ai.need", TargetType: "ai_need", TargetID: &nid, After: map[string]any{"pattern": pattern}})
	})
	return pattern, err
}

// aiNeedGroups groups the needs of [from, to), most people first.
func (s *Server) aiNeedGroups(ctx context.Context, q store.Querier, from, to time.Time) ([]api.AINeedGroup, error) {
	out := []api.AINeedGroup{}
	err := each(ctx, q, func(scan func(...any) error) error {
		var g api.AINeedGroup
		if err := scan(&g.Pattern, &g.Kind, &g.Count, &g.People, &g.LastAt, &g.Examples); err != nil {
			return err
		}
		g.LastAt = g.LastAt.UTC()
		out = append(out, g)
		return nil
	}, `select pattern, kind, count(*)::int, count(distinct user_id)::int, max(created_at),
		(array_agg(summary order by created_at desc))[1:3]
		from ai_needs where created_at >= $1 and created_at < $2
		group by pattern, kind order by count(distinct user_id) desc, count(*) desc, max(created_at) desc limit 100`, from, to)
	return out, err
}

// aiNeedsReader reports whether a person may read the needs: the admin
// account (the owner's), and BPH and kadiv, who edit the knowledge page.
func (s *Server) aiNeedsReader(ctx context.Context, q store.Querier, p *principal) (bool, error) {
	if p.admin() {
		return true, nil
	}
	return s.knowledgeEditor(ctx, q, p)
}

// listAINeeds is GET /api/ai-needs?days=7 (1 to 90).
func (s *Server) listAINeeds(w http.ResponseWriter, r *http.Request, p *principal) error {
	days := 7
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 90 {
			return badRequest("days harus 1 sampai 90.")
		}
		days = n
	}
	// Up to and including this second.
	to := s.now().UTC().Truncate(time.Second).Add(time.Second)
	out := api.AINeeds{From: to.AddDate(0, 0, -days), To: to}
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		ok, err := s.aiNeedsReader(r.Context(), q, p)
		if err != nil {
			return err
		}
		if !ok {
			return fail(http.StatusForbidden, api.CodeForbidden, "Hanya admin, BPH dan kadiv yang dapat membaca kebutuhan AI.")
		}
		out.Groups, err = s.aiNeedGroups(r.Context(), q, out.From, out.To)
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

var needKindNames = map[string]string{"request": "diminta anggota", "unknown_tool": "alat tidak dikenal", "tool_failed": "alat gagal"}

// needDigestMail is the weekly email of needs.
func needDigestMail(to, base string, from, until time.Time, groups []api.AINeedGroup, loc *time.Location) mail.Message {
	r := digestRange(monitorDigest{From: from, To: until}, loc)
	table := &mail.Table{Head: []string{"Kebutuhan", "Orang", "Kali"}}
	requests, people := 0, 0
	for i, g := range groups {
		if i == 15 {
			break
		}
		table.Rows = append(table.Rows, []string{g.Pattern + " (" + needKindNames[g.Kind] + ")", fmt.Sprint(g.People), fmt.Sprint(g.Count)})
		if g.Kind == "request" {
			requests += g.Count
		}
	}
	for _, g := range groups {
		people = max(people, g.People)
	}
	notes := []string{"Isinya ringkasan yang ditulis AI dengan persetujuan anggota, tanpa nama dan tanpa isi chat."}
	if len(groups) > 15 {
		notes = append(notes, fmt.Sprintf("%d pola lain ada di Space.", len(groups)-15))
	}
	return mail.Letter{
		To:         to,
		Subject:    "Kebutuhan AI · " + r,
		Preheader:  fmt.Sprintf("%d pola kebutuhan, %d permintaan anggota.", len(groups), requests),
		Base:       base,
		Island:     "Yang belum bisa Space lakukan",
		Heading:    "Kebutuhan AI minggu ini",
		Paragraphs: []string{"Hal yang diminta anggota lewat AI-nya tetapi belum bisa dilakukan Space, dan alat yang gagal, untuk " + r + ". Diurutkan dari yang paling banyak orang."},
		Stats:      []mail.Stat{{Value: fmt.Sprint(len(groups)), Label: "pola"}, {Value: fmt.Sprint(requests), Label: "permintaan"}},
		Table:      table,
		Button:     &mail.Button{Label: "Buka Kebutuhan AI", URL: strings.TrimRight(base, "/") + "/"},
		Notes:      notes,
	}.Message()
}

// runAINeedDigests sends last week's needs to the organization admin on
// Monday from 07.00 WIB, once per week (ai_need_digest_runs). A week with
// no needs sends nothing.
func (s *Server) runAINeedDigests(ctx context.Context) error {
	loc := zoneOrWIB("")
	now := s.now()
	from, to, at := digestWeek(now, loc)
	if now.Before(at) || !now.Before(at.Add(24*time.Hour)) {
		return nil
	}
	type admin struct {
		id    id.ID
		email string
	}
	var admins []admin
	if err := each(ctx, s.store.DB(), func(scan func(...any) error) error {
		var a admin
		if err := scan(&a.id, &a.email); err != nil {
			return err
		}
		admins = append(admins, a)
		return nil
	}, `select id, email from users where kind = 'organization_admin' and disabled_at is null and email <> ''`); err != nil {
		return err
	}
	week := from.In(loc).Format(time.DateOnly)
	for _, a := range admins {
		var groups []api.AINeedGroup
		err := s.store.Tx(ctx, func(q store.Querier) error {
			tag, err := q.Exec(ctx, `insert into ai_need_digest_runs (week_start, user_id, created_at) values ($1, $2, $3) on conflict do nothing`, week, a.id, now)
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
			groups, err = s.aiNeedGroups(ctx, q, from, to)
			return err
		})
		if err != nil {
			s.log.Error("ai need digest", "err", err)
			continue
		}
		if len(groups) == 0 {
			continue
		}
		sendErr := s.send(ctx, needDigestMail(a.email, s.cfg.PublicURL, from, to, groups, loc))
		msg, sent := "", (*time.Time)(nil)
		if sendErr != nil {
			msg = sendErr.Error()
		} else {
			t := s.now()
			sent = &t
		}
		if _, err := s.store.DB().Exec(ctx, `update ai_need_digest_runs set email_sent_at = $3, email_error = $4 where week_start = $1 and user_id = $2`,
			week, a.id, sent, msg); err != nil {
			s.log.Error("ai need digest", "err", err)
		}
	}
	return nil
}

// knowledgeRoutes are the routes of #112.
func (s *Server) knowledgeRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/knowledge", s.handle(s.getKnowledge))
	mux.Handle("PUT /api/knowledge", s.handle(s.saveKnowledge))
	mux.Handle("GET /api/knowledge/versions", s.handle(s.knowledgeVersions))
	mux.Handle("GET /api/knowledge/versions/{version}", s.handle(s.knowledgeVersion))
	mux.Handle("GET /api/knowledge/proposals", s.handle(s.knowledgeProposals))
	mux.Handle("POST /api/knowledge/proposals/{proposalId}/accept", s.handle(s.decideKnowledgeProposal(true)))
	mux.Handle("POST /api/knowledge/proposals/{proposalId}/reject", s.handle(s.decideKnowledgeProposal(false)))
	mux.Handle("GET /api/ai-needs", s.handle(s.listAINeeds))

	v1 := "/api/ai/v1"
	mux.Handle("GET "+v1+"/aku", s.aiHandle(s.aiRESTMe))
	mux.Handle("GET "+v1+"/brief", s.aiHandle(s.aiRESTBrief))
	mux.Handle("GET "+v1+"/pengetahuan", s.aiHandle(s.aiRESTKnowledge))
	mux.Handle("POST "+v1+"/pengetahuan/usulan", s.aiHandle(s.aiRESTPropose))
	mux.Handle("POST "+v1+"/kebutuhan", s.aiHandle(s.aiRESTNeed))
}

func (s *Server) aiRESTMe(w http.ResponseWriter, r *http.Request, p *principal, c *aiCaller) error {
	me, err := s.aiAboutMe(r, p, c)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, me)
	return nil
}

func (s *Server) aiRESTKnowledge(w http.ResponseWriter, r *http.Request, p *principal, c *aiCaller) error {
	if err := c.need(api.ScopeKnowledgeRead); err != nil {
		return err
	}
	k, err := s.aiKnowledge(r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"versi": k.Version, "isi": k.Body, "bagian": knowledgeSections(k.Body), "diperbarui": k.UpdatedAt})
	return nil
}

func (s *Server) aiRESTPropose(w http.ResponseWriter, r *http.Request, p *principal, c *aiCaller) error {
	var in aiProposeIn
	if err := aiRead(r, &in); err != nil {
		return err
	}
	out, err := s.aiPropose(r, p, c, in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{"usulan": out})
	return nil
}

func (s *Server) aiRESTNeed(w http.ResponseWriter, r *http.Request, p *principal, c *aiCaller) error {
	var in aiNeedIn
	if err := aiRead(r, &in); err != nil {
		return err
	}
	pattern, err := s.aiNeed(r, p, c, in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{"dicatat": true, "pola": pattern})
	return nil
}

// aiConsent refuses a write the member has not agreed to.
func aiConsent(agreed bool, what string) error {
	if agreed {
		return nil
	}
	return badRequest("Tanyakan dulu ke pengurusmu dan sebutkan siapa yang akan membacanya (" + what + "). Panggil lagi dengan disetujui=true hanya setelah ia setuju.")
}

type aiProposeIn struct {
	Bagian    string `json:"bagian"`
	Isi       string `json:"isi"`
	Alasan    string `json:"alasan"`
	Disetujui bool   `json:"disetujui"`
}

type aiProposeOut struct {
	ID        string `json:"id"`
	Bagian    string `json:"bagian"`
	Mengganti bool   `json:"menggantiBagian"`
	Status    string `json:"status"`
}

func (s *Server) aiPropose(r *http.Request, p *principal, c *aiCaller, in aiProposeIn) (aiProposeOut, error) {
	if err := c.need(api.ScopeKnowledgePropose); err != nil {
		return aiProposeOut{}, err
	}
	if err := aiConsent(in.Disetujui, "usulan dibaca BPH dan para kadiv atas namanya"); err != nil {
		return aiProposeOut{}, err
	}
	if err := s.aiLimit(c, 1); err != nil {
		return aiProposeOut{}, err
	}
	k, err := s.proposeKnowledge(r, p, c, in.Bagian, in.Isi, in.Alasan)
	if err != nil {
		return aiProposeOut{}, err
	}
	return aiProposeOut{ID: k.ID.String(), Bagian: k.Section, Mengganti: k.Replaces, Status: "menunggu keputusan BPH, kadiv, atau pendamping kadiv"}, nil
}

type aiNeedIn struct {
	Ringkasan string `json:"ringkasan"`
	Pola      string `json:"pola"`
	Disetujui bool   `json:"disetujui"`
}

func (s *Server) aiNeed(r *http.Request, p *principal, c *aiCaller, in aiNeedIn) (string, error) {
	if err := aiConsent(in.Disetujui, "ringkasan dibaca admin, BPH dan kadiv tanpa namanya"); err != nil {
		return "", err
	}
	return s.recordAINeed(r, p, c, in.Ringkasan, in.Pola)
}
