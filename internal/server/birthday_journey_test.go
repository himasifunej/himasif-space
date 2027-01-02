package server

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/whatsapp"
)

func TestBirthdayHTTPJourney(t *testing.T) {
	o := newReflOrg(t)
	path := o.scope(o.period.ID, "kader") + "/birthdays"
	var d api.BirthdayDashboard
	call := func(actor string, action *api.BirthdayAction, want int) {
		t.Helper()
		d = api.BirthdayDashboard{}
		method := "GET"
		var req any
		if action != nil {
			method = "POST"
			req = *action
		}
		if got := o.call(method, path, actor, req, &d); got != want {
			t.Fatalf("%s action=%v: status %d expected %d", method, action, got, want)
		}
	}
	call(o.admin, nil, 200)
	if !d.CanManage || d.Settings.Enabled {
		t.Fatal("invalid startup state")
	}
	call(o.kader, nil, 200)
	if d.CanEdit || !d.CanConfirm {
		t.Fatal("incorrect member permissions")
	}
	pj, acc := o.join(o.kaderKadiv, o.period.ID, "kader", "pj-ultah@himasif.test", "PJ Uji")
	cfg := d.Settings
	cfg.Managers = []id.ID{acc.User.ID}
	call(o.kaderKadiv, &api.BirthdayAction{Action: "managers", Settings: &cfg}, 200)
	call(pj, &api.BirthdayAction{Action: "settings", Settings: &cfg}, 200)
	ctx := t.Context()
	err := o.st.Tx(ctx, func(q store.Querier) error {
		return syncBirthdayPeople(ctx, q, o.period.ID, o.div["kader"].ID, []api.BirthdayPerson{{Name: "Contoh", Phone: "628000000001", MonthDay: "11-02", Cohort: "2026"}})
	})
	if err != nil {
		t.Fatal(err)
	}

	// Verify checkSync + BPH / non-manager privacy while source == "sheets".
	origRead := birthdayReadSheet
	defer func() { birthdayReadSheet = origRead }()
	birthdayReadSheet = func(context.Context) ([]api.BirthdayPerson, error) {
		return []api.BirthdayPerson{
			{Name: "Contoh", Phone: "628000000001", MonthDay: "11-02", Cohort: "2026"},
			{Name: "Baru Sheets", Phone: "628000000099", MonthDay: "11-05", Cohort: "2026"},
		}, nil
	}
	call(o.kaderKadiv, &api.BirthdayAction{Action: "checkSync"}, 200)
	if d.SyncCheck == nil || !d.SyncCheck.HasChanges || d.SyncCheck.Added != 1 || len(d.People) != 1 {
		t.Fatalf("checkSync did not detect diff non-destructively: %+v people=%d", d.SyncCheck, len(d.People))
	}
	// Ordinary member and PJ (non-manager) must NOT receive SyncCheck and get 403 on checkSync.
	call(o.kader, nil, 200)
	if d.SyncCheck != nil {
		t.Fatalf("non-manager member received SyncCheck: %+v", d.SyncCheck)
	}
	call(o.kader, &api.BirthdayAction{Action: "checkSync"}, 403)
	call(pj, nil, 200)
	if d.SyncCheck != nil {
		t.Fatalf("non-manager PJ received SyncCheck: %+v", d.SyncCheck)
	}
	call(pj, &api.BirthdayAction{Action: "checkSync"}, 403)
	// BPH monitor must NOT receive SyncCheck and gets 403 on checkSync.
	earlyMonitor, _ := o.join(o.admin, o.period.ID, "bph", "monitor-early@himasif.test", "Monitor Awal")
	kaderBasePath := path
	path = o.scope(o.period.ID, "bph") + "/birthdays"
	call(earlyMonitor, nil, 200)
	if d.SyncCheck != nil {
		t.Fatalf("BPH monitor received SyncCheck: %+v", d.SyncCheck)
	}
	call(earlyMonitor, &api.BirthdayAction{Action: "checkSync"}, 403)
	path = kaderBasePath

	call(o.admin, &api.BirthdayAction{Action: "promote"}, 200)
	if len(d.People) != 1 || d.Settings.Source != "space" || d.SyncCheck != nil {
		t.Fatal("missing person or stale syncCheck after promotion")
	}
	cid := id.New()
	_, err = o.st.DB().Exec(ctx, `insert into wa_connections(id,period_id,division_id,display_name,enabled,status,created_by,updated_at) values($1,$2,$3,'Uji',true,'connected',$4,now())`, cid, o.period.ID, o.div["kader"].ID, acc.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = o.st.DB().Exec(ctx, `insert into wa_groups(id,connection_id,space_id,jid,name,period_id) select $1,$2,id,'12345@g.us','Uji',$3 from spaces where period_id=$3 and code='division-kader'`, id.New(), cid, o.period.ID)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Enabled = true
	cfg.FollowUp = "16:00"
	call(pj, &api.BirthdayAction{Action: "settings", Settings: &cfg}, 200)
	original := BirthdayShortLink
	defer func() { BirthdayShortLink = original }()
	issued := 0
	BirthdayShortLink = func(context.Context, string, string) (string, error) {
		issued++
		return "https://himasif.id/u/0123456789abcdef0123456789abcdef", nil
	}
	tick := func() {
		t.Helper()
		if err := o.srv.runBirthdayReminders(ctx); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SPACE_BIRTHDAY_SEND", "")
	tick()
	if issued != 0 {
		t.Fatal("sent while in pilot mode")
	}
	t.Setenv("SPACE_BIRTHDAY_SEND", "1")
	tick()
	tick()
	if issued != 1 {
		t.Fatalf("issued %d", issued)
	}
	var oid id.ID
	var payload []byte
	if err := o.st.DB().QueryRow(ctx, `select id,payload from wa_outbox where source_kind='birthday'`).Scan(&oid, &payload); err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		ok, e := o.srv.birthdayStillDue(ctx, o.st.DB(), oid, payload)
		if e != nil || ok != want {
			t.Fatalf("expected due %t, got %t, %v", want, ok, e)
		}
	}
	check(true)
	bridge := &setupBridge{status: "connected"}
	hs := httptest.NewServer(bridge)
	defer hs.Close()
	o.srv.wa = whatsapp.New(hs.URL, id.New().String())
	if found, e := o.srv.deliverWAConnection(ctx, cid); e != nil || !found {
		t.Fatalf("dispatch failed: %t %v", found, e)
	}
	tick()
	if sends := bridge.sends(); len(sends) != 1 || sends[0].GroupJID != "12345@g.us" || sends[0].ID != oid || issued != 1 {
		t.Fatal("expected one reminder to the test group")
	}
	confirm := &api.BirthdayAction{Action: "confirm", PersonID: d.People[0].ID, Date: d.Today}
	call(o.kader, confirm, 200)
	if len(d.History) != 1 || d.History[0].Status != "accepted" || !d.SendingAllowed {
		t.Fatal("delivery history missing")
	}
	call(pj, confirm, 200)
	check(false)
	o.setNow(reflNow.Add(7 * time.Hour))
	tick()
	if issued != 1 {
		t.Fatal("follow up after confirmation")
	}
	if d.People[0].ConfirmedBy != "Kirana Kader" {
		t.Fatal("confirmation overwritten")
	}
	monitor, b := o.join(o.admin, o.period.ID, "bph", "monitor-bday@himasif.test", "Monitor Uji")
	kaderPath := path
	path = o.scope(o.period.ID, "bph") + "/birthdays"
	call(monitor, nil, 200)
	if len(d.People) == 0 || d.People[0].Phone != "" || d.People[0].Name != "Contoh" || d.People[0].Cohort != "2026" || d.People[0].MonthDay != "11-02" || d.People[0].ID != id.Nil || d.People[0].ConfirmedBy != "" || d.People[0].ConfirmedAt == "" || d.CanManage || d.CanEdit || d.CanConfirm || d.Settings.Letter != "" || d.Settings.Time != "" || len(d.Settings.Managers) != 0 {
		t.Fatal("BPH view exposed contact data, settings or controls")
	}
	call(monitor, confirm, 403)
	call(o.med, nil, 403)
	path = kaderPath
	call(monitor, nil, 403)
	if c := o.call("POST", "/api/periods/"+o.period.ID.String()+"/monitors", o.admin, api.MonitorGrantRequest{UserID: b.User.ID}, nil); c != 201 {
		t.Fatal(c)
	}
	call(monitor, nil, 200)
	if d.People[0].Phone != "" || d.People[0].Name != "Contoh" || d.People[0].ConfirmedBy != "" || len(d.Settings.Managers) != 0 || d.Settings.Letter != "" || d.Settings.Time != "" || d.CanEdit || d.CanConfirm {
		t.Fatal("monitor privacy")
	}
	call(monitor, confirm, 403)
	call(o.med, nil, 403)
}
