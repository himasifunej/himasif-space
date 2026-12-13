package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/ai"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// MCP tools of refleksi periode (#114). The AI fills in its member's own
// reflection, asks about open rounds, and, for Kaderisasi, a kadiv or BPH,
// reads the reflections they may read. Every answer of isi_refleksi starts
// with api.ReflectionNotice: the member hears who reads it.

func init() {
	registerMCPTool(ai.IsiRefleksi, (*Server).mcpIsiRefleksi)
	registerMCPTool(ai.PutaranRefleksiAktif, (*Server).mcpPutaranRefleksiAktif)
	registerMCPTool(ai.BacaRefleksi, (*Server).mcpBacaRefleksi)
}

// aiOpenRounds are the rounds of the running periods the member belongs
// to; open only, or all of them.
func (s *Server) aiRounds(ctx context.Context, q store.Querier, p *principal, openOnly bool) ([]api.ReflectionRound, error) {
	periods, err := s.store.Periods(ctx)
	if err != nil {
		return nil, err
	}
	out := []api.ReflectionRound{}
	for _, period := range periods {
		if period.Status != api.PeriodActive {
			continue
		}
		ov, err := s.reflectionOverview(ctx, q, p, period)
		if err == errForbidden {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, rd := range ov.Rounds {
			if !openOnly || rd.Open {
				out = append(out, rd)
			}
		}
	}
	return out, nil
}

// aiPickRound finds the round an AI names: an ID, "awal"/"akhir", or empty
// when exactly one round fits.
func aiPickRound(rounds []api.ReflectionRound, want string) (api.ReflectionRound, error) {
	want = strings.ToLower(strings.TrimSpace(want))
	var hits []api.ReflectionRound
	for _, rd := range rounds {
		if want == "" || rd.ID.String() == want || rd.Kind == want {
			hits = append(hits, rd)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		if want == "" {
			return api.ReflectionRound{}, badRequest("Tidak ada putaran refleksi yang sedang terbuka untukmu.")
		}
		return api.ReflectionRound{}, badRequest("Putaran refleksi \"" + want + "\" tidak ditemukan atau tidak sedang terbuka.")
	}
	return api.ReflectionRound{}, badRequest("Ada lebih dari satu putaran; sebutkan putaran (awal, akhir, atau id dari putaran_refleksi_aktif).")
}

func roundView(rd api.ReflectionRound) map[string]any {
	qs := []map[string]any{}
	for _, q := range rd.Questions {
		qs = append(qs, map[string]any{"id": q.ID, "teks": q.Text})
	}
	v := map[string]any{"id": rd.ID, "jenis": rd.Kind, "judul": rd.Title, "pertanyaan": qs,
		"tenggat": rd.ClosesAt, "tenggatTeks": reflWhen(rd.ClosesAt, rd.TimeZone), "terbuka": rd.Open, "sudahDiisi": rd.Mine != nil}
	if rd.Mine != nil {
		v["jawabanku"] = rd.Mine.Answers
	}
	return v
}

// reflWhen shows a round's deadline as every message does (timeutil
// table): "13 Des 2026 · 23.00 WIB", Indonesian month names, never "Dec".
func reflWhen(t time.Time, zone string) string {
	return timeutil.Full(t, timeutil.Zone(zone))
}

func (s *Server) mcpIsiRefleksi(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Putaran string `json:"putaran"`
		Jawaban []struct {
			Pertanyaan string `json:"pertanyaan"`
			Teks       string `json:"teks"`
		} `json:"jawaban"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	if err := s.aiLimit(c, 1); err != nil {
		return nil, err
	}
	var rounds []api.ReflectionRound
	if err := s.store.Tx(r.Context(), func(q store.Querier) error {
		var err error
		rounds, err = s.aiRounds(r.Context(), q, p, true)
		return err
	}); err != nil {
		return nil, err
	}
	rd, err := aiPickRound(rounds, in.Putaran)
	if err != nil {
		return nil, err
	}
	answers := []api.ReflectionAnswer{}
	for _, a := range in.Jawaban {
		answers = append(answers, api.ReflectionAnswer{QuestionID: a.Pertanyaan, Text: a.Teks})
	}
	f, rd, created, err := s.submitReflection(r, p, rd.ID, answers, c.conn.Name)
	if err != nil {
		return nil, err
	}
	what := "Refleksi diperbarui"
	if created {
		what = "Refleksi tersimpan"
	}
	msg := api.ReflectionNotice + "\n" + what + ": " + rd.Title + fmt.Sprintf(" (%d jawaban). Bisa diubah sampai %s.", len(f.Answers), reflWhen(rd.ClosesAt, rd.TimeZone))
	return mcpResult(msg, map[string]any{"pemberitahuan": api.ReflectionNotice, "pembaca": []string{"Divisi Kaderisasi", "kadiv divisimu", "BPH"},
		"anonim": false, "baru": created, "putaran": roundView(rd), "refleksi": f}), nil
}

func (s *Server) mcpPutaranRefleksiAktif(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var rounds []api.ReflectionRound
	if err := s.store.Tx(r.Context(), func(q store.Querier) error {
		var err error
		rounds, err = s.aiRounds(r.Context(), q, p, true)
		return err
	}); err != nil {
		return nil, err
	}
	views := []map[string]any{}
	lines := []string{}
	for _, rd := range rounds {
		views = append(views, roundView(rd))
		state := "belum diisi"
		if rd.Mine != nil {
			state = "sudah diisi, bisa diubah"
		}
		lines = append(lines, fmt.Sprintf("- %s (%s), tenggat %s, %s", rd.Title, rd.Kind, reflWhen(rd.ClosesAt, rd.TimeZone), state))
	}
	msg := "Tidak ada putaran refleksi yang terbuka."
	if len(rounds) > 0 {
		msg = fmt.Sprintf("%d putaran refleksi terbuka:\n%s\nSebelum mengisi, sampaikan: %s", len(rounds), strings.Join(lines, "\n"), api.ReflectionNotice)
	}
	return mcpResult(msg, map[string]any{"putaran": views, "pemberitahuan": api.ReflectionNotice}), nil
}

func (s *Server) mcpBacaRefleksi(r *http.Request, p *principal, c *aiCaller, raw json.RawMessage) (map[string]any, error) {
	var in struct {
		Putaran string `json:"putaran"`
		Batas   int    `json:"batas"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return nil, err
	}
	if in.Batas <= 0 || in.Batas > 200 {
		in.Batas = 200
	}
	var rd api.ReflectionRound
	var list []api.Reflection
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		rounds, err := s.aiRounds(r.Context(), q, p, false)
		if err != nil {
			return err
		}
		if in.Putaran == "" {
			// The latest round, open or closed.
			if len(rounds) == 0 {
				return badRequest("Belum ada putaran refleksi di periode ini.")
			}
			rd = rounds[len(rounds)-1]
		} else if rd, err = aiPickRound(rounds, in.Putaran); err != nil {
			return err
		}
		_, list, err = s.readReflections(r.Context(), q, p, rd.ID)
		if err == errForbidden {
			return &apiError{status: http.StatusForbidden, code: api.CodeForbidden,
				message: "Refleksi hanya dibaca Divisi Kaderisasi, BPH, dan kadiv (untuk divisinya). Akunmu tidak termasuk.", data: map[string]any{"reason": "not_reader"}}
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(list) > in.Batas {
		list = list[:in.Batas]
	}
	qtext := map[string]string{}
	for _, q := range rd.Questions {
		qtext[q.ID] = q.Text
	}
	items := []map[string]any{}
	for _, f := range list {
		ans := []map[string]any{}
		for _, a := range f.Answers {
			ans = append(ans, map[string]any{"pertanyaan": qtext[a.QuestionID], "jawaban": a.Text})
		}
		items = append(items, map[string]any{"nama": f.Author.DisplayName, "divisi": f.Divisions, "dikirim": f.SubmittedAt, "jawaban": ans})
	}
	msg := fmt.Sprintf("%d refleksi di %s. Data ini tidak anonim dan hanya untukmu: rangkum temanya, jangan teruskan jawaban seseorang ke orang lain.", len(items), rd.Title)
	return mcpResult(msg, map[string]any{"putaran": roundView(rd), "refleksi": items}), nil
}
