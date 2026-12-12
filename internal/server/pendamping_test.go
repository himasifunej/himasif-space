package server

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Owner's decision, 12 Dec 2026: a pendamping is the kadiv's equal for a
// division's operations (tasks, deadlines, Ping, reviews, proker, the
// kadiv step of the notulen reminders, AI drafts), a division may have
// more than one, and roles, access, invitations, 45 and the bot stay the
// kadiv's.
func TestPendampingLeadsOperations(t *testing.T) {
	o := newOrg(t)
	now := aiNow
	o.srv.now = func() time.Time { return now }
	kTok, _ := o.kadiv("mediatek", "pd-kadiv@himasif.test")
	med := o.scope(o.period.ID, "mediatek")
	p1Tok, p1 := o.join(kTok, o.period.ID, "mediatek", "pd-satu@himasif.test", "Pendamping Satu")
	p2Tok, p2 := o.join(kTok, o.period.ID, "mediatek", "pd-dua@himasif.test", "Pendamping Dua")
	plainTok, plain := o.join(kTok, o.period.ID, "mediatek", "pd-anggota@himasif.test", "Anggota Biasa")
	companion, member := api.RoleCompanion, api.RoleMember
	makeRole := func(tok string, u id.ID, role *string) int {
		return o.call("PATCH", med+"/members/"+u.String(), tok, api.UpdateMemberRequest{Role: role, Groups: []string{}, CustomRoleIDs: []id.ID{}}, nil)
	}

	// Two pendamping in one division.
	for _, u := range []id.ID{p1.User.ID, p2.User.ID} {
		if c := makeRole(kTok, u, &companion); c != 200 {
			t.Fatalf("make pendamping = %d", c)
		}
	}
	var ms api.List[api.Member]
	if c := o.call("GET", med+"/members", kTok, nil, &ms); c != 200 {
		t.Fatalf("members = %d", c)
	}
	if n := len(slices.DeleteFunc(slices.Clone(ms.Items), func(m api.Member) bool { return m.Role != api.RoleCompanion })); n != 2 {
		t.Fatalf("pendamping in Mediatek = %d, want 2", n)
	}
	leads, err := o.srv.store.DivisionLeads(context.Background(), o.srv.store.DB(), o.period.ID, o.div["mediatek"].ID)
	if err != nil || len(leads) != 3 || !slices.Contains(leads, p1.User.ID) || !slices.Contains(leads, p2.User.ID) {
		t.Fatalf("division leads (notulen kadiv step) = %v %v", leads, err)
	}

	// A pendamping makes a proker and pings, like the kadiv.
	var pk api.Proker
	if c := o.call("POST", "/api/periods/"+o.period.ID.String()+"/prokers", p1Tok, api.ProkerRequest{Name: "Proker Pendamping"}, &pk); c != 201 || !pk.CanManage {
		t.Fatalf("pendamping makes proker = %d %+v", c, pk)
	}
	sid := o.spaceID(p2Tok, "division-mediatek")
	ping := api.PingRequest{Message: "Mohon cek tugasmu, ya.", Recipients: []id.ID{plain.User.ID}, Channels: []string{"device"}}
	if c := o.call("POST", "/api/spaces/"+sid.String()+"/pings", p2Tok, ping, nil); c != 201 && c != 200 {
		t.Fatalf("pendamping pings = %d", c)
	}
	// A plain member does neither.
	if c, _ := o.errCode("POST", "/api/periods/"+o.period.ID.String()+"/prokers", plainTok, api.ProkerRequest{Name: "Proker Anggota", DivisionID: o.div["mediatek"].ID}); c != 403 {
		t.Fatalf("member makes proker = %d", c)
	}

	// Roles, 45 and invitations stay the kadiv's.
	if c, _ := o.errCode("PATCH", med+"/members/"+plain.User.ID.String(), p1Tok, api.UpdateMemberRequest{Role: &companion, Groups: []string{}, CustomRoleIDs: []id.ID{}}); c != 403 {
		t.Fatalf("pendamping changes a role = %d", c)
	}
	if c, _ := o.errCode("PATCH", med+"/members/"+p2.User.ID.String(), p1Tok, api.UpdateMemberRequest{Role: &member, Groups: []string{}, CustomRoleIDs: []id.ID{}}); c != 403 {
		t.Fatalf("pendamping demotes a pendamping = %d", c)
	}
	if c, _ := o.errCode("PUT", med+"/45", p1Tok, api.Appoint45Request{UserID: plain.User.ID}); c != 403 {
		t.Fatalf("pendamping appoints 45 = %d", c)
	}
	if c, _ := o.errCode("POST", med+"/invitations", p1Tok, api.InviteRequest{Email: "pd-baru@himasif.test"}); c != 403 {
		t.Fatalf("pendamping invites = %d", c)
	}
}

// PDM-06 (12 Dec 2026): a pendamping edits Pengetahuan HIMASIF like a
// kadiv and receives a BPH monitor's Ping, and the monitor dashboard lists
// them; sharing a note publicly and configuring SOP stay the kadiv's.
func TestPendampingKnowledgeAndMonitorPing(t *testing.T) {
	o := newMonitorOrg(t)
	med := o.scope(o.period.ID, "mediatek")
	pTok, pAcc := o.join(o.kadiv, o.period.ID, "mediatek", "pd6-pendamping@himasif.test", "Pendamping Enam")
	companion := api.RoleCompanion
	if c := o.call("PATCH", med+"/members/"+pAcc.User.ID.String(), o.kadiv, api.UpdateMemberRequest{Role: &companion, Groups: []string{}, CustomRoleIDs: []id.ID{}}, nil); c != 200 {
		t.Fatalf("make pendamping = %d", c)
	}

	// Pengetahuan HIMASIF: the pendamping may edit; a plain member may not.
	var k api.Knowledge
	if c := o.call("GET", "/api/knowledge", pTok, nil, &k); c != 200 || !k.CanEdit {
		t.Fatalf("pendamping knowledge = %d canEdit %v", c, k.CanEdit)
	}
	save := api.KnowledgeSave{BaseVersion: k.Version, Body: k.Body + "\nBaris dari pendamping.", Summary: "uji pendamping"}
	if c, _ := o.errCode("PUT", "/api/knowledge", o.member, save); c != 403 {
		t.Fatalf("member saves knowledge = %d", c)
	}
	var saved api.Knowledge
	if c := o.call("PUT", "/api/knowledge", pTok, save, &saved); c != 200 || saved.Version != k.Version+1 {
		t.Fatalf("pendamping saves knowledge = %d v%d", c, saved.Version)
	}

	// A BPH monitor sees and pings the pendamping, not a plain member.
	o.grant()
	var ov api.MonitorOverview
	if c := o.call("GET", "/api/periods/"+o.period.ID.String()+"/monitor", o.bph, nil, &ov); c != 200 {
		t.Fatalf("overview = %d", c)
	}
	sid := o.spaces["division-mediatek"]
	listed := false
	for _, s := range ov.Spaces {
		if s.SpaceID == sid {
			listed = slices.ContainsFunc(s.Kadiv, func(p api.PersonRef) bool { return p.ID == pAcc.User.ID })
		}
	}
	if !listed {
		t.Fatal("the monitor dashboard does not list the pendamping to ping")
	}
	ping := func(to id.ID) api.PingRequest {
		return api.PingRequest{Message: "Mohon cek progres divisi.", Recipients: []id.ID{to}, Channels: []string{"device"}}
	}
	if c := o.call("POST", "/api/spaces/"+sid.String()+"/pings", o.bph, ping(pAcc.User.ID), nil); c != 201 && c != 200 {
		t.Fatalf("monitor pings pendamping = %d", c)
	}
	if c, _ := o.errCode("POST", "/api/spaces/"+sid.String()+"/pings", o.bph, ping(o.memberID)); c != 403 {
		t.Fatalf("monitor pings a member = %d", c)
	}

	// Still the kadiv's: sharing someone's note publicly, configuring SOP.
	if c, _ := o.errCode("POST", "/api/notes/"+o.note.ID.String()+"/public-link", pTok, nil); c != 403 {
		t.Fatalf("pendamping shares the kadiv's note publicly = %d", c)
	}
	sop := "/api/periods/" + o.period.ID.String() + "/divisions/" + o.div["mediatek"].ID.String() + "/sop/policy"
	if c, _ := o.errCode("PUT", sop, pTok, api.SOPPolicyRequest{}); c != 403 {
		t.Fatalf("pendamping configures SOP = %d", c)
	}
}
