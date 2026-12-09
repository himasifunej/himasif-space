package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/whatsapp"
)

// Siapkan divisi (1.0.4): the kadiv's setup as the server derives it, the
// test message to the division's group, alerts when a bot drops out, and
// the carry-over of a division's setup into a new period.

// getDivisionSetup is a division's setup: for whoever may manage its bot,
// and for the org admin (status only; no QR, number or session).
func (s *Server) getDivisionSetup(w http.ResponseWriter, r *http.Request, p *principal) error {
	var out api.DivisionSetup
	err := s.store.Tx(r.Context(), func(q store.Querier) error {
		sc, err := s.loadScope(r.Context(), q, r, p, store.LockShare)
		if err != nil {
			return err
		}
		caller := p.User.ID
		if p.admin() {
			caller = id.Nil
		} else if !slices.Contains(sc.caps, api.CapWhatsAppManage) {
			return errForbidden
		}
		out, err = s.store.DivisionSetup(r.Context(), q, sc.period.ID, sc.division.ID, caller)
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// sendWATestMessage queues the fixed test text to a mapped group through
// the division's connection, by the same outbox and worker that carry
// reminders, and records when. Whoever holds whatsapp.manage may; a few
// times per connection in a while (waTestLimit).
func (s *Server) sendWATestMessage(w http.ResponseWriter, r *http.Request, p *principal) error {
	var req api.WATestMessageRequest
	if r.ContentLength != 0 {
		if err := readJSON(r, &req); err != nil {
			return err
		}
	}
	var out api.WATestMessage
	err := s.withWA(r, p, true, func(q store.Querier, sc *scope, c *api.WAConnection) error {
		if !c.Enabled || c.Status != "connected" {
			return conflict("Bot divisi belum terhubung. Hubungkan bot dengan memindai QR dulu.")
		}
		var gid id.ID
		var jid, name string
		var err error
		if req.GroupID != id.Nil {
			err = q.QueryRow(r.Context(), `select id,jid,name from wa_groups where id=$1 and connection_id=$2`, req.GroupID, c.ID).Scan(&gid, &jid, &name)
		} else {
			err = q.QueryRow(r.Context(), `select g.id,g.jid,g.name from wa_groups g join spaces sp on sp.id=g.space_id and sp.kind='division' join space_divisions sd on sd.space_id=sp.id and sd.division_id=$2 where g.connection_id=$1 order by g.id limit 1`, c.ID, c.DivisionID).Scan(&gid, &jid, &name)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return conflict("Pilih grup divisi dulu, lalu kirim pesan uji.")
		}
		if err != nil {
			return err
		}
		// Counted only once the request is otherwise good, so a refused
		// try does not use up the limit.
		if !s.waTestLimit.allow("wa-test:"+c.ID.String(), s.now()) {
			return errRateLimited
		}
		oid := id.New()
		payload, err := json.Marshal(whatsapp.SendRequest{ID: oid, GroupJID: jid, Text: api.SetupTestMessage, Mentions: []string{}})
		if err != nil {
			return err
		}
		now := s.now()
		if _, err := q.Exec(r.Context(), `insert into wa_outbox(id,event_key,connection_id,group_id,source_kind,actor_id,payload,available_at,created_at,updated_at) values($1,$2,$3,$4,'setup_test',$5,$6,$7,$7,$7)`, oid, "setup_test:"+oid.String(), c.ID, gid, p.User.ID, payload, now); err != nil {
			return err
		}
		if _, err := q.Exec(r.Context(), `update wa_groups set test_message_sent_at=$2,test_message_outbox_id=$3 where id=$1`, gid, now, oid); err != nil {
			return err
		}
		out = api.WATestMessage{GroupID: gid, GroupName: name, OutboxID: oid, SentAt: now, Status: "queued"}
		return s.waAudit(r, q, p, *c, "whatsapp.test_message", map[string]any{"groupId": gid, "outboxId": oid})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// listWAAlerts is the bot alerts of a period for the org admin: open ones,
// or all of them with ?all=1.
func (s *Server) listWAAlerts(w http.ResponseWriter, r *http.Request, p *principal) error {
	if !p.admin() {
		return errForbidden
	}
	pid, err := pathID(r, "periodId")
	if err != nil {
		return err
	}
	out, err := s.store.WAAlerts(r.Context(), s.store.DB(), pid, nil, r.URL.Query().Get("all") == "1")
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.WAAlert]{Items: out})
	return nil
}

// waAlertStatuses are the bridge's statuses that need a person: a new scan
// (logged out, banned, replaced) or a look at a failure. A plain
// "disconnected" is retried by the worker on its own.
var waAlertStatuses = []string{"needs_pairing", "failed", "storage_failed"}

// waStatusAlert follows a connection's status as the worker reads it: a
// bot that was connected and drops to a status that needs a person, while
// its division still wants it on, raises an alert and tells the kadiv in
// the app (bell, and on the desktop Ace); connected again resolves it. A
// disconnect or logout by hand turns the bot off first, so it raises none.
func (s *Server) waStatusAlert(ctx context.Context, q store.Querier, c api.WAConnection, period api.Period, status, reason string) error {
	if status == "connected" {
		return s.store.ResolveWAAlerts(ctx, q, c.ID, s.now())
	}
	if !c.Enabled || c.Status != "connected" || period.Status == api.PeriodClosed || !slices.Contains(waAlertStatuses, status) {
		return nil
	}
	aid, err := s.store.RaiseWAAlert(ctx, q, c, status, reason, s.now())
	if err != nil || aid == id.Nil {
		return err
	}
	var division string
	var space id.ID
	if err := q.QueryRow(ctx, `select d.name,sp.id from divisions d join space_divisions sd on sd.division_id=d.id and sd.period_id=$1 join spaces sp on sp.id=sd.space_id and sp.kind='division' where d.id=$2 limit 1`, c.PeriodID, c.DivisionID).Scan(&division, &space); err != nil {
		return err
	}
	rows, err := q.Query(ctx, `select user_id from memberships where period_id=$1 and division_id=$2 and role='kadiv' and removed_at is null`, c.PeriodID, c.DivisionID)
	if err != nil {
		return err
	}
	var kadiv []id.ID
	for rows.Next() {
		var uid id.ID
		if err := rows.Scan(&uid); err != nil {
			rows.Close()
			return err
		}
		kadiv = append(kadiv, uid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(kadiv) == 0 {
		return nil
	}
	title, body := waAlertText(division, status)
	// To the device only: WhatsApp cannot carry news of its own bot.
	return s.enqueue(ctx, q, "wa_alert:"+aid.String(), "ping", aid, 1, &space, title, body, period.TimeZone, s.now(), kadiv, []string{"device"}, deliveryMessage{Args: []string{}, RelatedKind: "whatsapp", RelatedID: c.ID})
}

// waAlertText is the alert's notice: what happened and what to do.
func waAlertText(division, status string) (title, body string) {
	title = "Bot WhatsApp " + division + " terputus"
	body = "Pengingat ke grup berhenti. Buka Bot WhatsApp lalu Pindai ulang QR dengan HP nomor bot."
	if status == "needs_pairing" {
		body = "WhatsApp mengeluarkan bot (keluar, nomor dibatasi/diblokir, atau dipakai di perangkat lain). Pengingat ke grup berhenti sampai kamu Pindai ulang QR di Bot WhatsApp."
	}
	return title, body
}

// carryOverPeriod copies a division's setup from an earlier period into
// this one (store.CarryOverPeriod), for the admin; idempotent.
func (s *Server) carryOverPeriod(w http.ResponseWriter, r *http.Request, p *principal) error {
	if !p.admin() {
		return errForbidden
	}
	pid, err := pathID(r, "periodId")
	if err != nil {
		return err
	}
	var req api.CarryOverRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.FromPeriodID == id.Nil || req.FromPeriodID == pid {
		return badRequest("Pilih periode asal yang lain.")
	}
	var out api.CarryOver
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		to, err := s.store.Period(r.Context(), q, pid, store.LockUpdate)
		if err != nil {
			return notFound(err, errNotFound)
		}
		if to.Status == api.PeriodClosed {
			return errPeriodClosed
		}
		if _, err := s.store.Period(r.Context(), q, req.FromPeriodID, store.LockShare); err != nil {
			return notFound(err, badRequest("Periode asal tidak ditemukan."))
		}
		out, err = s.store.CarryOverPeriod(r.Context(), q, req.FromPeriodID, pid, p.User.ID, s.now())
		if err != nil {
			return err
		}
		return s.record(r, q, p, store.AuditEvent{Action: "period.carry_over", PeriodID: &pid, TargetType: "period", TargetID: &pid, After: out})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// carryOverOnActivate runs the carry-over when a period is activated as
// the successor its predecessor's handover names (Serah terima periode).
func (s *Server) carryOverOnActivate(r *http.Request, q store.Querier, p *principal, pid id.ID) error {
	rows, err := q.Query(r.Context(), `select period_id from period_handovers where successor_period_id=$1 and period_id<>$1 order by updated_at desc`, pid)
	if err != nil {
		return err
	}
	var from []id.ID
	for rows.Next() {
		var f id.ID
		if err := rows.Scan(&f); err != nil {
			rows.Close()
			return err
		}
		from = append(from, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, f := range from {
		out, err := s.store.CarryOverPeriod(r.Context(), q, f, pid, p.User.ID, s.now())
		if err != nil {
			return err
		}
		if err := s.record(r, q, p, store.AuditEvent{Action: "period.carry_over", PeriodID: &pid, TargetType: "period", TargetID: &pid, After: out}); err != nil {
			return err
		}
	}
	return nil
}
