package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// What an AI does with a member's personal reminders, the same for the MCP
// tools and /api/ai/v1. The fields are Indonesian, as the member speaks to
// the AI: judul, waktu, catatan, daftar.
//
// waktu is one of:
//   - empty: a reminder with no time, kept until it is done
//     ("edit video wisuda");
//   - a date, 2026-12-14: due that day, notified at 06.00;
//   - a date and time, 2026-12-14T09:00 (in zona, Asia/Jakarta by default)
//     or with an offset, 2026-12-14T09:00:00+07:00: notified at that time.

// aiMaxBatch bounds the reminders one buat_pengingat_banyak makes.
const aiMaxBatch = 20

// aiTwinWindow is how far back a reminder sent again counts as the same.
const aiTwinWindow = 24 * time.Hour

type aiReminderIn struct {
	Judul   string `json:"judul"`
	Waktu   string `json:"waktu,omitempty"`
	Catatan string `json:"catatan,omitempty"`
	Daftar  string `json:"daftar,omitempty"`
	Zona    string `json:"zona,omitempty"`
	// Kunci is the AI's idempotency key: the same key sent again answers
	// the first reminder instead of making a second.
	Kunci string `json:"kunci,omitempty"`
}

type aiReminderOut struct {
	ID         string `json:"id"`
	Judul      string `json:"judul"`
	JenisWaktu string `json:"jenisWaktu"` // tanggal, jam or tanpa
	Waktu      string `json:"waktu,omitempty"`
	WaktuTeks  string `json:"waktuTeks"`
	Zona       string `json:"zona"`
	Catatan    string `json:"catatan,omitempty"`
	Daftar     string `json:"daftar,omitempty"`
	Selesai    bool   `json:"selesai"`
	Terlambat  bool   `json:"terlambat,omitempty"`
	Duplikat   bool   `json:"duplikat,omitempty"`
}

// aiReminderID is the ID an AI sees: P- and the reminder's UUID, so a
// later call knows it names a reminder and not a task (T-).
func aiReminderID(rid id.ID) string { return "P-" + rid.String() }

func parseAIReminderID(s string) (id.ID, error) {
	rid, err := id.Parse(strings.TrimPrefix(strings.TrimSpace(s), "P-"))
	if err != nil {
		return id.Nil, badRequest("ID pengingat tidak dikenal. Pakai id dari daftar_pengingat, misalnya P-0193….")
	}
	return rid, nil
}

var errAIWaktu = badRequest("Format waktu tidak dikenal. Pakai 2026-12-14 (tanggal), 2026-12-14T09:00 (tanggal dan jam, WIB bila zona kosong), atau kosongkan untuk pengingat tanpa waktu.")

// aiDue reads waktu into a reminder request's due fields.
func aiDue(waktu, zona string, req *api.ReminderRequest) error {
	if zona == "" {
		zona = timeutil.DefaultZoneName
	}
	req.TimeZone = zona
	waktu = strings.TrimSpace(waktu)
	if waktu == "" {
		req.DueKind = api.DueNone
		return nil
	}
	if d, err := timeutil.ParseDate(waktu); err == nil {
		req.DueKind, req.DueOn = api.DueDate, &d
		return nil
	}
	if t, err := time.Parse(time.RFC3339, waktu); err == nil {
		req.DueKind, req.DueAt = api.DueInstant, &t
		return nil
	}
	loc, err := timeutil.LoadZone(zona)
	if err != nil {
		return badRequest("Zona waktu tidak dikenal.")
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, waktu, loc); err == nil {
			req.DueKind, req.DueAt = api.DueInstant, &t
			return nil
		}
	}
	return errAIWaktu
}

func (s *Server) aiReminderOut(rm store.Reminder) aiReminderOut {
	loc := timeutil.Zone(rm.TimeZone)
	out := aiReminderOut{
		ID: aiReminderID(rm.ID), Judul: rm.Title, Zona: rm.TimeZone, Catatan: rm.Notes, Daftar: rm.List,
		Selesai: rm.CompletedAt != nil,
	}
	now := s.now().In(loc)
	switch rm.DueKind {
	case api.DueDate:
		out.JenisWaktu, out.Waktu = "tanggal", rm.DueOn.String()
		day := rm.DueOn.At(12, 0, loc)
		out.WaktuTeks = timeutil.Format(day, loc, "Mon 2 Jan 2006")
		out.Terlambat = !out.Selesai && rm.DueOn.String() < now.Format("2006-01-02")
	case api.DueInstant:
		out.JenisWaktu, out.Waktu = "jam", rm.DueAt.In(loc).Format(time.RFC3339)
		out.WaktuTeks = timeutil.Format(*rm.DueAt, loc, "Mon 2 Jan 2006 15.04 MST")
		out.Terlambat = !out.Selesai && rm.DueAt.Before(now)
	default:
		out.JenisWaktu, out.WaktuTeks = "tanpa", "tanpa waktu"
	}
	return out
}

// aiRequestHash is the hash of a request kept with its idempotency key, to
// tell a request sent again from another one reusing the key.
func aiRequestHash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// aiCreateReminder makes one reminder for the member. A request sent again
// (the same kunci, or with no kunci the same title, time and list within a
// day) answers the reminder already made, marked duplikat.
func (s *Server) aiCreateReminder(r *http.Request, p *principal, c *aiCaller, in aiReminderIn) (aiReminderOut, error) {
	if err := c.need(api.ScopeRemindersWrite); err != nil {
		return aiReminderOut{}, err
	}
	if err := s.person(p); err != nil {
		return aiReminderOut{}, err
	}
	key := strings.TrimSpace(in.Kunci)
	if len(key) > 200 {
		return aiReminderOut{}, badRequest("Kunci paling panjang 200 karakter.")
	}
	in.Kunci = ""
	hash := aiRequestHash(in)
	ctx := r.Context()
	if key != "" {
		out, found, err := s.aiKept(r, c, key, hash)
		if err != nil || found {
			return out, err
		}
	}
	req := api.ReminderRequest{Title: in.Judul, Notes: in.Catatan, List: &in.Daftar}
	if err := aiDue(in.Waktu, in.Zona, &req); err != nil {
		return aiReminderOut{}, err
	}
	content, err := reminderContent(req)
	if err != nil {
		return aiReminderOut{}, err
	}
	if err := s.aiLimit(c, 1); err != nil {
		return aiReminderOut{}, err
	}
	var out aiReminderOut
	err = s.reminderWrite(r, p, id.Nil, func(q store.Querier) error {
		now := s.now().UTC()
		twin, err := s.store.RecentTwinReminder(ctx, q, p.User.ID, content, now.Add(-aiTwinWindow))
		if err == nil {
			out = s.aiReminderOut(twin)
			out.Duplikat = true
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		} else {
			def, err := s.store.ReminderDefaultShare(ctx, q, p.User.ID)
			if err != nil {
				return err
			}
			content.ID, content.OwnerID, content.Shared = id.New(), p.User.ID, def
			content.CreatedAt, content.UpdatedAt = now, now
			if err := s.store.CreateReminder(ctx, q, content); err != nil {
				return err
			}
			if err := s.recordReminder(r, q, p, "reminder.create", content.ID, nil, reminderState(content)); err != nil {
				return err
			}
			out = s.aiReminderOut(content)
		}
		if key == "" {
			return nil
		}
		kept := out
		kept.Duplikat = false
		return s.store.SaveAIRequest(ctx, q, c.conn.ID, key, hash, kept, now)
	})
	return out, err
}

// aiKept answers a request whose idempotency key was seen before.
func (s *Server) aiKept(r *http.Request, c *aiCaller, key, hash string) (aiReminderOut, bool, error) {
	var out aiReminderOut
	kept, response, err := s.store.AIRequest(r.Context(), s.store.DB(), c.conn.ID, key)
	if errors.Is(err, store.ErrNotFound) {
		return out, false, nil
	}
	if err != nil {
		return out, false, err
	}
	if kept != hash {
		return out, false, conflict("Kunci ini sudah dipakai untuk permintaan lain. Pakai kunci baru untuk pengingat yang berbeda.")
	}
	if err := json.Unmarshal(response, &out); err != nil {
		return out, false, err
	}
	out.Duplikat = true
	return out, true, nil
}

type aiBatchItem struct {
	OK        bool           `json:"ok"`
	Pengingat *aiReminderOut `json:"pengingat,omitempty"`
	Galat     string         `json:"galat,omitempty"`
}

// aiCreateReminders makes up to aiMaxBatch reminders, each on its own: one
// that fails (a wrong time) does not stop the others.
func (s *Server) aiCreateReminders(r *http.Request, p *principal, c *aiCaller, items []aiReminderIn) ([]aiBatchItem, error) {
	if err := c.need(api.ScopeRemindersWrite); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, badRequest("Kirim paling tidak satu pengingat.")
	}
	if len(items) > aiMaxBatch {
		return nil, badRequest("Paling banyak 20 pengingat sekali kirim.")
	}
	out := make([]aiBatchItem, 0, len(items))
	for _, in := range items {
		rm, err := s.aiCreateReminder(r, p, c, in)
		if err != nil {
			var ae *apiError
			if !errors.As(err, &ae) {
				return nil, err
			}
			if ae.status == http.StatusTooManyRequests {
				return nil, err
			}
			out = append(out, aiBatchItem{Galat: ae.message})
			continue
		}
		out = append(out, aiBatchItem{OK: true, Pengingat: &rm})
	}
	return out, nil
}

// aiReminderFilter is what daftar_pengingat asks for.
type aiReminderFilter struct {
	// Rentang: akan_datang (the default: not done and not yet past, and
	// those with no time), hari_ini, terlambat (past and not done),
	// tanpa_waktu, selesai, semua.
	Rentang string `json:"rentang,omitempty"`
	// Sampai bounds akan_datang and semua to a last day, 2026-12-21.
	Sampai string `json:"sampai,omitempty"`
	Daftar string `json:"daftar,omitempty"`
	Batas  int    `json:"batas,omitempty"`
}

// aiListReminders lists the member's own reminders as filter asks: what a
// daily summary of the AI reads.
func (s *Server) aiListReminders(r *http.Request, p *principal, c *aiCaller, f aiReminderFilter) ([]aiReminderOut, error) {
	if err := c.need(api.ScopeRemindersRead); err != nil {
		return nil, err
	}
	if err := s.person(p); err != nil {
		return nil, err
	}
	if f.Rentang == "" {
		f.Rentang = "akan_datang"
	}
	switch f.Rentang {
	case "akan_datang", "hari_ini", "terlambat", "tanpa_waktu", "selesai", "semua":
	default:
		return nil, badRequest("rentang harus akan_datang, hari_ini, terlambat, tanpa_waktu, selesai atau semua.")
	}
	var until string
	if f.Sampai != "" {
		d, err := timeutil.ParseDate(f.Sampai)
		if err != nil {
			return nil, badRequest("sampai harus tanggal, misalnya 2026-12-21.")
		}
		until = d.String()
	}
	if f.Batas <= 0 || f.Batas > 100 {
		f.Batas = 50
	}
	all, err := s.store.OwnedReminders(r.Context(), s.store.DB(), p.User.ID)
	if err != nil {
		return nil, err
	}
	out := []aiReminderOut{}
	for _, rm := range all {
		o := s.aiReminderOut(rm)
		if f.Daftar != "" && !strings.EqualFold(o.Daftar, strings.TrimSpace(f.Daftar)) {
			continue
		}
		today := s.now().In(timeutil.Zone(rm.TimeZone)).Format("2006-01-02")
		day := ""
		if o.Waktu != "" {
			day = o.Waktu[:10]
		}
		keep := false
		switch f.Rentang {
		case "akan_datang":
			keep = !o.Selesai && (day == "" || !o.Terlambat && day >= today)
		case "hari_ini":
			keep = !o.Selesai && day == today
		case "terlambat":
			keep = o.Terlambat
		case "tanpa_waktu":
			keep = !o.Selesai && day == ""
		case "selesai":
			keep = o.Selesai
		case "semua":
			keep = true
		}
		if keep && until != "" && day != "" && day > until {
			keep = false
		}
		if keep {
			out = append(out, o)
		}
		if len(out) == f.Batas {
			break
		}
	}
	return out, nil
}

// aiChangeReminder changes one of the member's reminders in a write
// transaction, records it under action and answers it.
func (s *Server) aiChangeReminder(r *http.Request, p *principal, c *aiCaller, ref, action string, change func(*store.Reminder, store.Querier) error) (aiReminderOut, error) {
	if err := c.need(api.ScopeRemindersWrite); err != nil {
		return aiReminderOut{}, err
	}
	if err := s.person(p); err != nil {
		return aiReminderOut{}, err
	}
	rid, err := parseAIReminderID(ref)
	if err != nil {
		return aiReminderOut{}, err
	}
	if err := s.aiLimit(c, 1); err != nil {
		return aiReminderOut{}, err
	}
	var out aiReminderOut
	err = s.reminderWrite(r, p, id.Nil, func(q store.Querier) error {
		rm, err := s.ownedReminder(r.Context(), q, rid, p)
		if err != nil {
			return err
		}
		before := reminderState(rm)
		if err := change(&rm, q); err != nil {
			return err
		}
		if action != "" {
			if err := s.recordReminder(r, q, p, action, rid, before, reminderState(rm)); err != nil {
				return err
			}
		}
		out = s.aiReminderOut(rm)
		return nil
	})
	return out, err
}

// aiCompleteReminder marks a reminder done, or not done again.
func (s *Server) aiCompleteReminder(r *http.Request, p *principal, c *aiCaller, ref string, done bool) (aiReminderOut, error) {
	action := "reminder.reopen"
	if done {
		action = "reminder.complete"
	}
	return s.aiChangeReminder(r, p, c, ref, action, func(rm *store.Reminder, q store.Querier) error {
		if (rm.CompletedAt != nil) == done {
			return nil
		}
		now := s.now().UTC()
		if err := s.store.SetReminderCompleted(r.Context(), q, rm.ID, done, now); err != nil {
			return err
		}
		rm.CompletedAt, rm.UpdatedAt = nil, now
		if done {
			rm.CompletedAt = &now
		}
		return nil
	})
}

// aiRescheduleReminder gives a reminder another time, or none.
func (s *Server) aiRescheduleReminder(r *http.Request, p *principal, c *aiCaller, ref, waktu, zona string) (aiReminderOut, error) {
	return s.aiChangeReminder(r, p, c, ref, "reminder.update", func(rm *store.Reminder, q store.Querier) error {
		if zona == "" {
			zona = rm.TimeZone
		}
		req := api.ReminderRequest{Title: rm.Title, Notes: rm.Notes}
		if err := aiDue(waktu, zona, &req); err != nil {
			return err
		}
		content, err := reminderContent(req)
		if err != nil {
			return err
		}
		now := s.now().UTC()
		rm.DueKind, rm.DueOn, rm.DueAt, rm.TimeZone = content.DueKind, content.DueOn, content.DueAt, content.TimeZone
		if err := s.store.UpdateReminderContent(r.Context(), q, *rm, now); err != nil {
			return err
		}
		rm.UpdatedAt = now
		return nil
	})
}
