package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/whatsapp"
)

// setupBridge stands in for the bridge: it reports a status, takes sends
// and records them, and has no events.
type setupBridge struct {
	mu     sync.Mutex
	status string
	sent   []whatsapp.SendRequest
}

func (b *setupBridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case strings.HasSuffix(r.URL.Path, "/send"):
		var req whatsapp.SendRequest
		json.NewDecoder(r.Body).Decode(&req)
		b.sent = append(b.sent, req)
		now := time.Now()
		json.NewEncoder(w).Encode(whatsapp.Job{ID: req.ID, Status: "accepted", MessageID: "MSG-" + req.ID.String(), AcceptedAt: &now})
	case strings.HasSuffix(r.URL.Path, "/events"):
		w.Write([]byte("[]"))
	case strings.HasSuffix(r.URL.Path, "/ack"):
		w.Write([]byte("{}"))
	default:
		json.NewEncoder(w).Encode(whatsapp.State{Status: b.status, LastError: "WhatsApp closed the connection (401: logged out)."})
	}
}

func (b *setupBridge) set(status string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.status = status
}

func (b *setupBridge) sends() []whatsapp.SendRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]whatsapp.SendRequest(nil), b.sent...)
}

// newSetupFixture is the Mediatek bot of newWAMediaFixture (connected,
// mapped to the division's group) on a bridge that records sends.
func newSetupFixture(t *testing.T) (*waMediaFixture, *setupBridge) {
	f := newWAMediaFixture(t)
	b := &setupBridge{status: "connected"}
	hs := httptest.NewServer(b)
	t.Cleanup(hs.Close)
	f.srv.wa = whatsapp.New(hs.URL, strings.Repeat("t", 32))
	return f, b
}

// divisionStatus is the admin's Status divisi row of a division.
func (f *waMediaFixture) divisionStatus(slug string) api.DivisionStatus {
	f.t.Helper()
	var list api.DivisionStatusList
	if c := f.call("GET", "/api/periods/"+f.period.ID.String()+"/division-status", f.admin, nil, &list); c != 200 {
		f.t.Fatalf("division-status = %d", c)
	}
	for _, st := range list.Items {
		if st.DivisionSlug == slug {
			return st
		}
	}
	f.t.Fatalf("no %s in division-status", slug)
	return api.DivisionStatus{}
}

func (f *waMediaFixture) setup(tok string) (int, api.DivisionSetup) {
	f.t.Helper()
	var out api.DivisionSetup
	c := f.call("GET", f.scope(f.period.ID, "mediatek")+"/setup", tok, nil, &out)
	return c, out
}

// The test message: only who manages the bot may send it; it goes through
// the outbox to the bridge as a group message, is recorded on the group,
// and is limited to a few per connection.
func TestWATestMessageEndpoint(t *testing.T) {
	f, bridge := newSetupFixture(t)
	ctx := context.Background()
	path := f.connectionPath + "/test-message"

	// Before: the setup says no test yet; members and admins may not send.
	c, before := f.setup(f.kadivTok)
	if c != 200 || before.TestMessageSentAt != nil || !before.BotConnected || before.GroupID == nil || before.GroupID.String() != f.gid.String() || before.KadivOnboarded {
		t.Fatalf("setup before = %d %+v", c, before)
	}
	if !before.OwnWhatsAppLinked || !before.KadivWhatsAppLinked {
		t.Fatalf("kadiv's own link not seen: %+v", before)
	}
	if st := f.divisionStatus("mediatek"); st.TestMessageSentAt != nil || st.KadivOnboarded {
		t.Fatalf("admin status before the test message %+v", st)
	}
	f.wantStatus(403, "POST", path, f.member, nil)
	f.wantStatus(403, "POST", path, f.admin, nil)
	f.wantStatus(403, "GET", f.scope(f.period.ID, "mediatek")+"/setup", f.member, nil)

	var sent api.WATestMessage
	if c := f.call("POST", path, f.kadivTok, nil, &sent); c != 200 || sent.GroupID != f.gid || sent.Status != "queued" {
		t.Fatalf("test message = %d %+v", c, sent)
	}
	var source, status string
	var group id.ID
	if err := f.st.DB().QueryRow(ctx, `select source_kind,status,group_id from wa_outbox where id=$1`, sent.OutboxID).Scan(&source, &status, &group); err != nil || source != "setup_test" || status != "queued" || group != f.gid {
		t.Fatalf("outbox %q %q %v: %v", source, status, group, err)
	}
	// The worker carries it like a reminder.
	if found, err := f.srv.deliverWAConnection(ctx, f.cid); err != nil || !found {
		t.Fatalf("deliver: %v %v", found, err)
	}
	sends := bridge.sends()
	if len(sends) != 1 || sends[0].GroupJID != f.groupJID || sends[0].Text != api.SetupTestMessage || sends[0].ID != sent.OutboxID {
		t.Fatalf("bridge sends %+v", sends)
	}
	c, after := f.setup(f.kadivTok)
	if c != 200 || after.TestMessageSentAt == nil || after.TestMessageStatus != "accepted" || !after.KadivOnboarded {
		t.Fatalf("setup after = %d %+v", c, after)
	}
	// The admin reads the same status, without a caller's own link.
	if c, adm := f.setup(f.admin); c != 200 || adm.TestMessageSentAt == nil || adm.OwnWhatsAppLinked || !adm.KadivOnboarded {
		t.Fatalf("admin setup = %d %+v", c, adm)
	}
	// Organisasi › Status divisi reports the same: Pesan uji and Kadiv siap.
	if st := f.divisionStatus("mediatek"); st.TestMessageSentAt == nil || !st.TestMessageSentAt.Equal(*after.TestMessageSentAt) || !st.KadivOnboarded || st.NextStep().Key != api.SetupFinished {
		t.Fatalf("admin status after the test message %+v (next %+v)", st, st.NextStep())
	}

	// Rate limit: three per connection in ten minutes.
	f.wantStatus(200, "POST", path, f.kadivTok, nil)
	f.wantStatus(200, "POST", path, f.kadivTok, nil)
	f.wantStatus(429, "POST", path, f.kadivTok, nil)

	// Mapping another group clears the test: it belongs to its group.
	if _, err := f.st.DB().Exec(ctx, `insert into wa_groups(id,connection_id,space_id,period_id,jid,name,commands_enabled) values($1,$2,$3,$4,$5,'Grup lain',true) on conflict(space_id) do update set jid=excluded.jid,name=excluded.name,commands_enabled=excluded.commands_enabled,test_message_sent_at=case when wa_groups.jid=excluded.jid then wa_groups.test_message_sent_at end,test_message_outbox_id=case when wa_groups.jid=excluded.jid then wa_groups.test_message_outbox_id end`, id.New(), f.cid, f.spaces["division-mediatek"], f.period.ID, "120363000000000077@g.us"); err != nil {
		t.Fatal(err)
	}
	if _, s := f.setup(f.kadivTok); s.TestMessageSentAt != nil || s.KadivOnboarded {
		t.Fatalf("test kept after the group changed: %+v", s)
	}

	// A bot that is not connected sends nothing.
	if _, err := f.st.DB().Exec(ctx, `update wa_connections set status='needs_pairing' where id=$1`, f.cid); err != nil {
		t.Fatal(err)
	}
	f.srv.waTestLimit = newLimiter(3, 10*time.Minute)
	f.wantStatus(409, "POST", path, f.kadivTok, nil)
}

// A connected bot that WhatsApp logs out raises one alert and tells the
// kadiv in the app only; it resolves once connected again. Turning the bot
// off by hand raises none.
func TestWADisconnectAlert(t *testing.T) {
	f, bridge := newSetupFixture(t)
	ctx := context.Background()
	alerts := func() (open, all int) {
		f.st.DB().QueryRow(ctx, `select count(*) filter(where resolved_at is null),count(*) from wa_alerts where connection_id=$1`, f.cid).Scan(&open, &all)
		return
	}
	bridge.set("needs_pairing")
	if err := f.srv.pollWAConnection(ctx, f.cid); err != nil {
		t.Fatal(err)
	}
	if open, all := alerts(); open != 1 || all != 1 {
		t.Fatalf("alerts open %d all %d", open, all)
	}
	var channels []string
	rows, err := f.st.DB().Query(ctx, `select r.channel from delivery_recipients r join delivery_events e on e.id=r.event_id where e.event_key like 'wa_alert:%' and r.recipient_id=$1`, f.kadivID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var ch string
		rows.Scan(&ch)
		channels = append(channels, ch)
	}
	rows.Close()
	if len(channels) != 1 || channels[0] != "device" {
		t.Fatalf("kadiv told by %v", channels)
	}
	var title, related string
	if err := f.st.DB().QueryRow(ctx, `select title,related_kind from delivery_events where event_key like 'wa_alert:%'`).Scan(&title, &related); err != nil || title != "Bot WhatsApp "+f.div["mediatek"].Name+" terputus" || related != "whatsapp" {
		t.Fatalf("notice %q %q: %v", title, related, err)
	}
	var queued int
	f.st.DB().QueryRow(ctx, `select count(*) from wa_outbox where connection_id=$1`, f.cid).Scan(&queued)
	if queued != 0 {
		t.Fatalf("%d WhatsApp messages queued about the bot's own outage", queued)
	}
	// The kadiv's setup shows it; the admin lists it.
	if _, s := f.setup(f.kadivTok); s.Alert == nil || s.Alert.Status != "needs_pairing" || s.BotConnected {
		t.Fatalf("setup alert %+v", s)
	}
	var list api.List[api.WAAlert]
	if c := f.call("GET", "/api/periods/"+f.period.ID.String()+"/whatsapp-alerts", f.admin, nil, &list); c != 200 || len(list.Items) != 1 || list.Items[0].DivisionName != f.div["mediatek"].Name {
		t.Fatalf("admin alerts = %d %+v", c, list.Items)
	}
	f.wantStatus(403, "GET", "/api/periods/"+f.period.ID.String()+"/whatsapp-alerts", f.kadivTok, nil)

	// Polled again while still out: no second alert or notice.
	if err := f.srv.pollWAConnection(ctx, f.cid); err != nil {
		t.Fatal(err)
	}
	if open, all := alerts(); open != 1 || all != 1 {
		t.Fatalf("again: open %d all %d", open, all)
	}
	// Scanned again: resolved.
	bridge.set("connected")
	if err := f.srv.pollWAConnection(ctx, f.cid); err != nil {
		t.Fatal(err)
	}
	if open, all := alerts(); open != 0 || all != 1 {
		t.Fatalf("resolved: open %d all %d", open, all)
	}
	// Disconnected by hand (enabled off), then logged out: no alert.
	if _, err := f.st.DB().Exec(ctx, `update wa_connections set enabled=false where id=$1`, f.cid); err != nil {
		t.Fatal(err)
	}
	bridge.set("needs_pairing")
	if err := f.srv.pollWAConnection(ctx, f.cid); err != nil {
		t.Fatal(err)
	}
	if open, all := alerts(); open != 0 || all != 1 {
		t.Fatalf("manual: open %d all %d", open, all)
	}
}

// Activating the successor named in the handover carries the division
// setup over: bot settings without a session, group mapping, custom roles,
// note templates and the reminder schedule; again copies nothing twice.
func TestPeriodCarryOver(t *testing.T) {
	f, _ := newSetupFixture(t)
	ctx := context.Background()
	p1 := f.period
	mediatek := f.div["mediatek"].ID
	db := f.st.DB()
	if _, err := db.Exec(ctx, `update wa_connections set templates='{"reminder":"Halo {body}"}',greeting='Halo tim' where id=$1`, f.cid); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `update wa_groups set test_message_sent_at=now() where id=$1`, f.gid); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `insert into custom_roles(id,period_id,division_id,name,capabilities) values($1,$2,$3,'Admin WhatsApp','{whatsapp.manage}')`, id.New(), p1.ID, mediatek); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `insert into custom_roles(id,period_id,division_id,name,capabilities) values($1,$2,$3,'Sekretaris','{notes.manage}')`, id.New(), p1.ID, f.div["bph"].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `insert into note_templates(id,space_id,period_id,division_id,name,content,created_by,created_at,updated_at) values($1,$2,$3,$4,'Rapat mingguan','{"blocks":[]}',$5,now(),now())`, id.New(), f.spaces["division-mediatek"], p1.ID, mediatek, f.kadivID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `insert into notification_policies(period_id,division_id,task_days,local_hour,local_minute,overdue_days) values($1,$2,'{3,1,0}',7,30,2) on conflict(period_id,division_id) do update set local_hour=7,local_minute=30`, p1.ID, mediatek); err != nil {
		t.Fatal(err)
	}

	var p2 api.Period
	if c := f.call("POST", "/api/periods", f.admin, api.CreatePeriodRequest{Label: "2026/2027", StartsOn: p1.EndsOn.AddDays(1), EndsOn: p1.EndsOn.AddDays(365)}, &p2); c != http.StatusCreated {
		t.Fatalf("create p2 = %d", c)
	}
	f.wantStatus(200, "PUT", "/api/periods/"+p1.ID.String()+"/handover", f.admin, api.HandoverRequest{SuccessorPeriodID: &p2.ID, RemainingWork: "Tidak ada"})
	f.wantStatus(200, "POST", "/api/periods/"+p2.ID.String()+"/activate", f.admin, nil)

	var enabled bool
	var status, account, greeting string
	var templates map[string]string
	var newConn id.ID
	if err := db.QueryRow(ctx, `select id,enabled,status,account_jid,greeting,templates from wa_connections where period_id=$1 and division_id=$2`, p2.ID, mediatek).Scan(&newConn, &enabled, &status, &account, &greeting, &templates); err != nil {
		t.Fatal(err)
	}
	if enabled || status != "disconnected" || account != "" || greeting != "Halo tim" || templates["reminder"] != "Halo {body}" || newConn == f.cid {
		t.Fatalf("connection carried: %v %q %q %q %v", enabled, status, account, greeting, templates)
	}
	var jid string
	var tested *time.Time
	if err := db.QueryRow(ctx, `select g.jid,g.test_message_sent_at from wa_groups g join spaces s on s.id=g.space_id where g.period_id=$1 and s.code='division-mediatek' and g.connection_id=$2`, p2.ID, newConn).Scan(&jid, &tested); err != nil || jid != f.groupJID || tested != nil {
		t.Fatalf("group carried %q %v: %v", jid, tested, err)
	}
	count := func(sql string) int {
		var n int
		if err := db.QueryRow(ctx, sql, p2.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`select count(*) from custom_roles where period_id=$1`); n != 2 {
		t.Fatalf("%d custom roles", n)
	}
	if n := count(`select count(*) from note_templates where period_id=$1`); n != 1 {
		t.Fatalf("%d note templates", n)
	}
	if n := count(`select count(*) from notification_policies where period_id=$1 and local_hour=7 and local_minute=30`); n != 1 {
		t.Fatalf("%d reminder schedules", n)
	}
	if n := count(`select count(*) from wa_identities where period_id=$1`) + count(`select count(*) from memberships where period_id=$1`); n != 0 {
		t.Fatalf("%d links or memberships carried", n)
	}
	// Again, by hand: nothing twice.
	var again api.CarryOver
	if c := f.call("POST", "/api/periods/"+p2.ID.String()+"/carry-over", f.admin, api.CarryOverRequest{FromPeriodID: p1.ID}, &again); c != 200 || again != (api.CarryOver{FromPeriodID: p1.ID, ToPeriodID: p2.ID}) {
		t.Fatalf("again = %d %+v", c, again)
	}
	f.wantStatus(403, "POST", "/api/periods/"+p2.ID.String()+"/carry-over", f.kadivTok, api.CarryOverRequest{FromPeriodID: p1.ID})
	if n := count(`select count(*) from wa_groups where period_id=$1`); n != 1 {
		t.Fatalf("%d groups after again", n)
	}
}
