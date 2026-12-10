package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/whatsapp"
)

// The first link of an account through a group queues one test message to
// that number in a private chat, after the reply; linking again sends no
// second one. A code sent in a private chat gets one reply only, which
// already says pings arrive there (demo 1.0.5 #17).
func TestWALinkHelloOnce(t *testing.T) {
	o := newTaskOrg(t)
	ctx := context.Background()
	scope := o.scope(o.period.ID, "mediatek")
	cid := id.New()
	if _, err := o.st.DB().Exec(ctx, `insert into wa_connections(id,period_id,division_id,display_name,enabled,status,account_jid,created_by,updated_at) values($1,$2,$3,'Bot Mediatek',true,'connected','6281111111111@s.whatsapp.net',$4,now())`,
		cid, o.period.ID, o.div["mediatek"].ID, o.memberID); err != nil {
		t.Fatal(err)
	}
	code := func() string {
		var l api.WALinkChallenge
		if c := o.call("POST", scope+"/whatsapp-link", o.member, nil, &l); c != 201 {
			t.Fatalf("code = %d", c)
		}
		return l.Code
	}
	hellos := func() []whatsapp.SendRequest {
		t.Helper()
		rows, err := o.st.DB().Query(ctx, `select payload from wa_outbox where event_key=$1 and source_kind='link_dm' and group_id is null and available_at > created_at`, "link-hello:"+o.memberID.String())
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []whatsapp.SendRequest
		for rows.Next() {
			var raw []byte
			var r whatsapp.SendRequest
			if err := rows.Scan(&raw); err != nil {
				t.Fatal(err)
			}
			json.Unmarshal(raw, &r)
			out = append(out, r)
		}
		return out
	}
	phone := "6282222222222@s.whatsapp.net"
	gid := id.New()
	gjid := "120363000000000002@g.us"
	if _, err := o.st.DB().Exec(ctx, `insert into wa_groups(id,connection_id,space_id,period_id,jid,name,commands_enabled) values($1,$2,$3,$4,$5,'Grup Mediatek',true)`,
		gid, cid, o.spaces["division-mediatek"], o.period.ID, gjid); err != nil {
		t.Fatal(err)
	}
	if _, state, _ := waTestInbound(t, o, cid, &gid, gjid, phone, "!link "+code()); state != "applied" {
		t.Fatalf("link state %s", state)
	}
	h := hellos()
	if len(h) != 1 || h[0].ToJID != phone || h[0].Text != waLinkHelloText || h[0].GroupJID != "" {
		t.Fatalf("hello %+v", h)
	}
	var on api.Onboarding
	o.call("GET", "/api/me/onboarding", o.member, nil, &on)
	if !on.Done(api.OnboardWAHello) {
		t.Fatal("hello not recorded")
	}
	// Clients cannot set or clear the server's mark.
	if c, _ := o.errCode("POST", "/api/me/onboarding", o.member, api.OnboardingMark{Key: api.OnboardWAHello, Clear: true}); c != 400 {
		t.Fatalf("client cleared waHello: %d", c)
	}
	// Unlink, link again: no second test message.
	if c := o.call("DELETE", scope+"/whatsapp-link", o.member, nil, nil); c != 204 && c != 200 {
		t.Fatalf("unlink = %d", c)
	}
	if _, state, _ := waTestInbound(t, o, cid, nil, "", phone, code()); state != "applied" {
		t.Fatalf("relink state %s", state)
	}
	if len(hellos()) != 1 {
		t.Fatal("second hello queued")
	}
}

// A first link in a private chat is confirmed by its one reply: no test
// message follows, and the mark is still set so a later group link sends
// none either.
func TestWALinkDirectOneConfirmation(t *testing.T) {
	o := newTaskOrg(t)
	ctx := context.Background()
	scope := o.scope(o.period.ID, "mediatek")
	cid := id.New()
	if _, err := o.st.DB().Exec(ctx, `insert into wa_connections(id,period_id,division_id,display_name,enabled,status,account_jid,created_by,updated_at) values($1,$2,$3,'Bot Mediatek',true,'connected','6281111111111@s.whatsapp.net',$4,now())`,
		cid, o.period.ID, o.div["mediatek"].ID, o.memberID); err != nil {
		t.Fatal(err)
	}
	var l api.WALinkChallenge
	if c := o.call("POST", scope+"/whatsapp-link", o.member, nil, &l); c != 201 {
		t.Fatalf("code = %d", c)
	}
	phone := "6283333333333@s.whatsapp.net"
	_, state, reply := waTestInbound(t, o, cid, nil, "", phone, l.Code)
	if state != "applied" || !strings.HasPrefix(reply, "Tertaut ✓") || !strings.Contains(reply, "ping dan pengingat dari Space di sini") {
		t.Fatalf("direct link state=%s reply=%q", state, reply)
	}
	var n int
	if err := o.st.DB().QueryRow(ctx, `select count(*) from wa_outbox where event_key like 'link-hello:%'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d private test messages queued after a direct link", n)
	}
	var on api.Onboarding
	o.call("GET", "/api/me/onboarding", o.member, nil, &on)
	if !on.Done(api.OnboardWAHello) {
		t.Fatal("hello mark not set")
	}
}
