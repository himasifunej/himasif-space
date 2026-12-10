package server

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/auth"
	"github.com/himasifunej/himasif-space/internal/id"
)

// acceptNew accepts the last invitation emailed to email with a new
// account, returning the response code and the acceptance.
func (o *org) acceptNew(email, name string) (int, api.InvitationAcceptResponse, string) {
	o.t.Helper()
	token := param(o.t, o.mail.last(o.t, email).Text, "token")
	if c := o.call("POST", "/api/auth/invitations/verify", "", api.InvitationTokenRequest{Token: token}, nil); c != 202 {
		o.t.Fatalf("verify %s = %d", email, c)
	}
	proof := param(o.t, o.mail.last(o.t, email).Text, "verification")
	var acc api.InvitationAcceptResponse
	var er api.ErrorResponse
	req := api.InvitationAcceptRequest{Token: token, VerificationToken: proof, DisplayName: name, Password: "kata-sandi-anggota"}
	c := o.call("POST", "/api/auth/invitations/accept", "", req, &acc)
	if c != 200 {
		o.call("POST", "/api/auth/invitations/accept", "", req, &er)
		return c, acc, er.Error.Code
	}
	return c, acc, ""
}

// login signs a member in and returns the session token.
func (o *org) session(email string) string {
	o.t.Helper()
	code, r, _ := o.login(email, "kata-sandi-anggota")
	if code != 200 {
		o.t.Fatalf("login %s = %d", email, code)
	}
	return r.Token
}

func (o *org) members(token, slug string) map[id.ID]api.Member {
	o.t.Helper()
	var l api.List[api.Member]
	if c := o.call("GET", o.scope(o.period.ID, slug)+"/members", token, nil, &l); c != 200 {
		o.t.Fatalf("members %s = %d", slug, c)
	}
	out := map[id.ID]api.Member{}
	for _, m := range l.Items {
		out[m.UserID] = m
	}
	return out
}

func (o *org) customRoles(slug string) []api.CustomRole {
	o.t.Helper()
	var l api.List[api.CustomRole]
	if c := o.call("GET", o.scope(o.period.ID, slug)+"/roles", o.admin, nil, &l); c != 200 {
		o.t.Fatalf("roles %s = %d", slug, c)
	}
	return l.Items
}

// Design #2 A: the admin invites a kadiv; accepting it follows setKadiv
// (the previous kadiv stays an Anggota); resend keeps the role.
func TestInviteKadivRole(t *testing.T) {
	o := newOrg(t)
	_, oldKadiv := o.kadiv("humas", "lama@himasif.test")
	path := o.scope(o.period.ID, "humas") + "/invitations"
	var inv api.Invitation
	if c := o.call("POST", path, o.admin, api.InviteRequest{NIM: "232410101001", Role: api.RoleKadiv}, &inv); c != 201 {
		t.Fatalf("invite kadiv = %d", c)
	}
	email := api.StudentEmail("232410101001")
	if inv.Role != api.RoleKadiv || inv.Jabatan != "" {
		t.Fatalf("invitation %+v", inv)
	}
	if m := o.mail.last(t, email); !strings.Contains(m.Text, "sebagai Kadiv") {
		t.Fatalf("kadiv email does not say the role:\n%s", m.Text)
	}
	// Resend keeps the role.
	if c := o.call("POST", path+"/"+inv.ID.String()+"/resend", o.admin, nil, &inv); c != 200 || inv.Role != api.RoleKadiv {
		t.Fatalf("resend = %d %+v", c, inv)
	}
	// The link's preview tells the role.
	var pre api.InvitationPreview
	token := param(t, o.mail.last(t, email).Text, "token")
	if c := o.call("POST", "/api/auth/invitations/inspect", "", api.InvitationTokenRequest{Token: token}, &pre); c != 200 || pre.Role != api.RoleKadiv {
		t.Fatalf("inspect = %d %+v", c, pre)
	}
	c, acc, _ := o.acceptNew(email, "Kadiv Baru")
	if c != 200 || acc.Membership.Role != api.RoleKadiv || !slices.Contains(acc.Membership.Capabilities, api.CapInvitationsManage) {
		t.Fatalf("accept kadiv = %d %+v", c, acc.Membership)
	}
	ms := o.members(o.admin, "humas")
	if ms[oldKadiv].Role != api.RoleMember || ms[acc.User.ID].Role != api.RoleKadiv {
		t.Fatalf("after accept: old %q new %q", ms[oldKadiv].Role, ms[acc.User.ID].Role)
	}
	if o.audits("division.kadiv.set") != 2 {
		t.Fatalf("kadiv.set audits = %d; want 2 (setKadiv, invitation)", o.audits("division.kadiv.set"))
	}
	// The new kadiv invites members, as before.
	kTok := o.session(email)
	if c := o.call("POST", path, kTok, api.InviteRequest{Email: "anggota@himasif.test"}, &inv); c != 201 || inv.Role != api.RoleMember {
		t.Fatalf("kadiv invites member = %d %+v", c, inv)
	}
	if c, acc, _ := o.acceptNew("anggota@himasif.test", "Anggota"); c != 200 || acc.Membership.Role != api.RoleMember {
		t.Fatalf("accept member = %d %+v", c, acc.Membership)
	}
}

// Who may invite which role (inviteGrant).
func TestInviteRolePermissions(t *testing.T) {
	o := newOrg(t)
	kTok, _ := o.kadiv("mediatek", "kadiv@himasif.test")
	med := o.scope(o.period.ID, "mediatek") + "/invitations"
	for _, tc := range []struct {
		name  string
		token string
		path  string
		req   api.InviteRequest
		code  int
	}{
		{"kadiv invites a kadiv", kTok, med, api.InviteRequest{Email: "a@himasif.test", Role: api.RoleKadiv}, 403},
		{"kadiv invites into another division", kTok, o.scope(o.period.ID, "humas") + "/invitations", api.InviteRequest{Email: "b@himasif.test"}, 403},
		{"kadiv invites a kadiv into another division", kTok, o.scope(o.period.ID, "humas") + "/invitations", api.InviteRequest{Email: "b@himasif.test", Role: api.RoleKadiv}, 403},
		{"title outside BPH", o.admin, med, api.InviteRequest{Email: "c@himasif.test", Jabatan: api.JabatanSekretaris}, 400},
		{"unknown role", o.admin, med, api.InviteRequest{Email: "d@himasif.test", Role: api.RoleCompanion}, 400},
		{"unknown title", o.admin, o.scope(o.period.ID, "bph") + "/invitations", api.InviteRequest{Email: "e@himasif.test", Jabatan: "wakil"}, 400},
		{"Ketua Umum as member", o.admin, o.scope(o.period.ID, "bph") + "/invitations", api.InviteRequest{Email: "f@himasif.test", Role: api.RoleMember, Jabatan: api.JabatanKetuaUmum}, 400},
	} {
		if c, _ := o.errCode("POST", tc.path, tc.token, tc.req); c != tc.code {
			t.Errorf("%s = %d; want %d", tc.name, c, tc.code)
		}
	}
	// One kadiv invitation waits per division.
	if c := o.call("POST", med, o.admin, api.InviteRequest{Email: "k1@himasif.test", Role: api.RoleKadiv}, nil); c != 201 {
		t.Fatalf("first kadiv invite = %d", c)
	}
	if c, _ := o.errCode("POST", med, o.admin, api.InviteRequest{Email: "k2@himasif.test", Role: api.RoleKadiv}); c != 409 {
		t.Fatalf("second pending kadiv invite = %d; want 409", c)
	}
	// An existing member is made kadiv in Organisasi › Kadiv, not invited.
	o.join(kTok, o.period.ID, "mediatek", "ada@himasif.test", "Ada")
	if c, _ := o.errCode("POST", o.scope(o.period.ID, "mediatek")+"/invitations", o.admin, api.InviteRequest{Email: "ada@himasif.test", Role: api.RoleKadiv}); c != 409 {
		t.Fatalf("kadiv invite of a member = %d; want 409", c)
	}
	// While a 45 is active no kadiv is invited, and none accepted.
	hTok, _ := o.kadiv("humas", "kadivhumas@himasif.test")
	_, w := o.join(hTok, o.period.ID, "humas", "wakil@himasif.test", "Wakil")
	hum := o.scope(o.period.ID, "humas")
	if c := o.call("POST", hum+"/invitations", o.admin, api.InviteRequest{Email: "calon@himasif.test", Role: api.RoleKadiv}, nil); c != 201 {
		t.Fatalf("kadiv invite before the 45 = %d", c)
	}
	if c := o.call("PUT", hum+"/45", hTok, api.Appoint45Request{UserID: w.User.ID}, nil); c != 201 {
		t.Fatalf("appoint 45 = %d", c)
	}
	if c, code := o.errCode("POST", hum+"/invitations", o.admin, api.InviteRequest{Email: "calon2@himasif.test", Role: api.RoleKadiv}); c != 409 || code != api.CodeConflict {
		t.Fatalf("kadiv invite with a 45 = %d %s", c, code)
	}
	if c, _, code := o.acceptNew("calon@himasif.test", "Calon"); c != 409 || code != api.CodeConflict {
		t.Fatalf("accepting a kadiv invite with a 45 = %d %s", c, code)
	}
	// Refused as a whole: no account was created.
	if c, _ := o.errCode("POST", "/api/auth/login", "", api.LoginRequest{Email: "calon@himasif.test", Password: "kata-sandi-anggota"}); c == 200 {
		t.Fatal("refused acceptance left an account")
	}
}

// Invitations made before migration 0042 (by a 1.0.3 server, which never
// writes role or jabatan) are accepted as Anggota, exactly as before.
func TestInvitationFromBeforeRolesStaysMember(t *testing.T) {
	o := newOrg(t)
	ctx := context.Background()
	var adminID id.ID
	if err := o.st.DB().QueryRow(ctx, `select id from users where kind = 'organization_admin'`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"bph", "psdm"} {
		email := "lama-" + slug + "@himasif.test"
		token, hash, err := auth.NewToken()
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		// The insert of 1.0.3's CreateInvitation, column for column.
		if _, err := o.st.DB().Exec(ctx, `insert into invitations (id, period_id, division_id, email, token_hash, invited_by, created_at, sent_at, expires_at)
			values ($1, $2, $3, $4, $5, $6, $7, $7, $8)`, id.New(), o.period.ID, o.div[slug].ID, email, hash, adminID, now, now.Add(invitationTTL)); err != nil {
			t.Fatal(err)
		}
		var list api.List[api.Invitation]
		o.call("GET", o.scope(o.period.ID, slug)+"/invitations", o.admin, nil, &list)
		if len(list.Items) != 1 || list.Items[0].Role != api.RoleMember || list.Items[0].Jabatan != "" {
			t.Fatalf("%s: old invitation listed as %+v", slug, list.Items)
		}
		var pre api.InvitationPreview
		if c := o.call("POST", "/api/auth/invitations/inspect", "", api.InvitationTokenRequest{Token: token}, &pre); c != 200 || pre.Role != api.RoleMember {
			t.Fatalf("%s: inspect = %d %+v", slug, c, pre)
		}
		if c := o.call("POST", "/api/auth/invitations/verify", "", api.InvitationTokenRequest{Token: token}, nil); c != 202 {
			t.Fatalf("%s: verify = %d", slug, c)
		}
		proof := param(t, o.mail.last(t, email).Text, "verification")
		var acc api.InvitationAcceptResponse
		if c := o.call("POST", "/api/auth/invitations/accept", "", api.InvitationAcceptRequest{Token: token, VerificationToken: proof, DisplayName: "Lama", Password: "kata-sandi-anggota"}, &acc); c != 200 {
			t.Fatalf("%s: accept = %d", slug, c)
		}
		if acc.Membership.Role != api.RoleMember || acc.Membership.Jabatan != "" || len(acc.Membership.CustomRoleIDs) != 0 {
			t.Fatalf("%s: old invitation made %+v", slug, acc.Membership)
		}
	}
	// No BPH title role appeared for a plain invitation.
	if rs := o.customRoles("bph"); len(rs) != 0 {
		t.Fatalf("custom roles after an old BPH invitation: %+v", rs)
	}
}

// Design #13 A: BPH titles as custom roles; Ketua Umum is the BPH kadiv
// with org.monitor.
func TestBPHJabatanInvitations(t *testing.T) {
	o := newOrg(t)
	bph := o.scope(o.period.ID, "bph")
	var inv api.Invitation
	if c := o.call("POST", bph+"/invitations", o.admin, api.InviteRequest{Email: "ketum@himasif.test", Jabatan: api.JabatanKetuaUmum}, &inv); c != 201 {
		t.Fatalf("invite Ketua Umum = %d", c)
	}
	if inv.Role != api.RoleKadiv || inv.Jabatan != api.JabatanKetuaUmum {
		t.Fatalf("Ketua Umum invitation %+v", inv)
	}
	if !strings.Contains(o.mail.last(t, "ketum@himasif.test").Text, "sebagai Ketua Umum") {
		t.Fatal("email does not name the title")
	}
	c, acc, _ := o.acceptNew("ketum@himasif.test", "Ketua")
	if c != 200 || acc.Membership.Role != api.RoleKadiv || acc.Membership.Jabatan != api.JabatanKetuaUmum {
		t.Fatalf("accept Ketua Umum = %d %+v", c, acc.Membership)
	}
	if ok, err := o.st.MonitorActive(context.Background(), o.st.DB(), o.period.ID, acc.User.ID); err != nil || !ok {
		t.Fatalf("Ketua Umum holds no org.monitor: %v %v", ok, err)
	}
	names := []string{}
	for _, r := range o.customRoles("bph") {
		names = append(names, r.Name)
		if j, _ := api.JabatanByRoleName(r.Name); j.Key == api.JabatanSekretaris && !slices.Equal(r.Capabilities, []string{api.CapNotesManage, api.CapTasksManage}) {
			t.Errorf("Sekretaris capabilities %v", r.Capabilities)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"Bendahara", "Ketua Umum", "Sekretaris"}) {
		t.Fatalf("BPH roles %v", names)
	}

	// The Ketua Umum (BPH kadiv) invites a Sekretaris, not a Ketua Umum.
	kTok := o.session("ketum@himasif.test")
	if c, _ := o.errCode("POST", bph+"/invitations", kTok, api.InviteRequest{Email: "x@himasif.test", Jabatan: api.JabatanKetuaUmum}); c != 403 {
		t.Fatalf("kadiv invites Ketua Umum = %d; want 403", c)
	}
	if c := o.call("POST", bph+"/invitations", kTok, api.InviteRequest{Email: "sekre@himasif.test", Jabatan: api.JabatanSekretaris}, &inv); c != 201 || inv.Role != api.RoleMember {
		t.Fatalf("kadiv invites Sekretaris = %d %+v", c, inv)
	}
	c, sek, _ := o.acceptNew("sekre@himasif.test", "Sekretaris A")
	if c != 200 || sek.Membership.Role != api.RoleMember || sek.Membership.Jabatan != api.JabatanSekretaris || !slices.Contains(sek.Membership.Capabilities, api.CapTasksManage) {
		t.Fatalf("accept Sekretaris = %d %+v", c, sek.Membership)
	}
	if ok, _ := o.st.MonitorActive(context.Background(), o.st.DB(), o.period.ID, sek.User.ID); ok {
		t.Fatal("Sekretaris got org.monitor")
	}
	// The member table shows the titles.
	ms := o.members(kTok, "bph")
	if ms[acc.User.ID].Jabatan != api.JabatanKetuaUmum || ms[sek.User.ID].Jabatan != api.JabatanSekretaris {
		t.Fatalf("titles in the directory: %+v / %+v", ms[acc.User.ID], ms[sek.User.ID])
	}
	// A member of BPH cannot ensure roles; the kadiv may, idempotently.
	sTok := o.session("sekre@himasif.test")
	if c, _ := o.errCode("POST", bph+"/roles/jabatan", sTok, nil); c != 403 {
		t.Fatalf("member ensures titles = %d", c)
	}
	creates := o.audits("role.create")
	for range 2 {
		var l api.List[api.CustomRole]
		if c := o.call("POST", bph+"/roles/jabatan", kTok, nil, &l); c != 200 || len(l.Items) != 3 {
			t.Fatalf("ensure = %d %+v", c, l)
		}
	}
	if o.audits("role.create") != creates {
		t.Fatal("ensuring existing titles created roles again")
	}
	if c, _ := o.errCode("POST", o.scope(o.period.ID, "humas")+"/roles/jabatan", o.admin, nil); c != 400 {
		t.Fatalf("ensure outside BPH = %d", c)
	}
}

// The ensure step on an empty BPH creates the three roles once, keeps a
// role the kadiv already made under a title's name, and the ops call
// (PUT …/jabatan) gives an existing BPH kadiv Ketua Umum idempotently.
func TestBPHJabatanEnsureAndSet(t *testing.T) {
	o := newOrg(t)
	bph := o.scope(o.period.ID, "bph")
	// A role named like a title, with other capabilities, is kept.
	var own api.CustomRole
	if c := o.call("POST", bph+"/roles", o.admin, api.RoleRequest{Name: "sekretaris", Capabilities: []string{api.CapPingSend}}, &own); c != 201 {
		t.Fatalf("role = %d", c)
	}
	var l api.List[api.CustomRole]
	if c := o.call("POST", bph+"/roles/jabatan", o.admin, nil, &l); c != 200 || len(l.Items) != 3 {
		t.Fatalf("ensure = %d %+v", c, l.Items)
	}
	for _, r := range l.Items {
		if r.ID == own.ID && !slices.Equal(r.Capabilities, []string{api.CapPingSend}) {
			t.Fatalf("existing role changed: %+v", r)
		}
	}
	kTok, kid := o.kadiv("bph", "kadivbph@himasif.test")
	_, m := o.join(kTok, o.period.ID, "bph", "bendahara@himasif.test", "Bendahara A")
	path := func(u id.ID) string { return bph + "/members/" + u.String() + "/jabatan" }
	// Ketua Umum is the admin's, twice changes nothing more.
	if c, _ := o.errCode("PUT", path(kid), kTok, api.SetJabatanRequest{Jabatan: api.JabatanKetuaUmum}); c != 403 {
		t.Fatalf("kadiv gives Ketua Umum = %d", c)
	}
	for range 2 {
		var got api.Member
		if c := o.call("PUT", path(kid), o.admin, api.SetJabatanRequest{Jabatan: api.JabatanKetuaUmum}, &got); c != 200 || got.Jabatan != api.JabatanKetuaUmum || got.Role != api.RoleKadiv {
			t.Fatalf("set Ketua Umum = %d %+v", c, got)
		}
	}
	if n := o.audits("monitor.grant"); n != 1 {
		t.Fatalf("monitor grants = %d; want 1", n)
	}
	if c, _ := o.errCode("PUT", path(m.User.ID), o.admin, api.SetJabatanRequest{Jabatan: api.JabatanKetuaUmum}); c != 409 {
		t.Fatalf("Ketua Umum for a non-kadiv = %d", c)
	}
	if c, _ := o.errCode("PUT", path(kid), o.admin, api.SetJabatanRequest{Jabatan: api.JabatanBendahara}); c != 409 {
		t.Fatalf("Bendahara for the kadiv = %d", c)
	}
	var got api.Member
	if c := o.call("PUT", path(m.User.ID), kTok, api.SetJabatanRequest{Jabatan: api.JabatanBendahara}, &got); c != 200 || got.Jabatan != api.JabatanBendahara {
		t.Fatalf("kadiv gives Bendahara = %d %+v", c, got)
	}
	got = api.Member{}
	if c := o.call("PUT", path(m.User.ID), kTok, api.SetJabatanRequest{Jabatan: ""}, &got); c != 200 || got.Jabatan != "" {
		t.Fatalf("take Bendahara away = %d %+v", c, got)
	}
	// Outside BPH there are no titles.
	if c, _ := o.errCode("PUT", o.scope(o.period.ID, "humas")+"/members/"+kid.String()+"/jabatan", o.admin, api.SetJabatanRequest{Jabatan: api.JabatanSekretaris}); c != 400 && c != 404 {
		t.Fatalf("title outside BPH = %d", c)
	}
	// A new BPH kadiv: the previous one is no longer Ketua Umum.
	var nk api.Member
	if c := o.call("PUT", bph+"/kadiv", o.admin, api.SetKadivRequest{UserID: m.User.ID}, &nk); c != 200 {
		t.Fatalf("new BPH kadiv = %d", c)
	}
	if ms := o.members(o.admin, "bph"); ms[kid].Role != api.RoleMember || ms[kid].Jabatan != "" {
		t.Fatalf("previous Ketua Umum after a new kadiv: %+v", ms[kid])
	}
}

// Design #10 A: the admin's status table; a kadiv reads their own division
// as Siapkan divisi (…/setup), the one source of the kadiv's setup.
func TestDivisionStatus(t *testing.T) {
	o := newOrg(t)
	kTok, kid := o.kadiv("humas", "kadivhumas@himasif.test")
	mTok, _ := o.join(kTok, o.period.ID, "humas", "anggota@himasif.test", "Anggota")
	o.call("POST", o.scope(o.period.ID, "humas")+"/invitations", kTok, api.InviteRequest{Email: "nanti@himasif.test"}, nil)
	o.call("POST", o.scope(o.period.ID, "psdm")+"/invitations", o.admin, api.InviteRequest{Email: "kadivpsdm@himasif.test", Role: api.RoleKadiv}, nil)
	statusPath := "/api/periods/" + o.period.ID.String() + "/division-status"

	var list api.DivisionStatusList
	if c := o.call("GET", statusPath, o.admin, nil, &list); c != 200 || len(list.Items) != len(o.div) {
		t.Fatalf("status = %d, %d items; want %d", c, len(list.Items), len(o.div))
	}
	by := map[string]api.DivisionStatus{}
	for _, st := range list.Items {
		by[st.DivisionSlug] = st
	}
	h := by["humas"]
	if h.Kadiv == nil || h.Kadiv.ID != kid || h.Members != 2 || h.InvitationsPending != 1 || h.InvitationsAccepted != 2 || h.BotStatus != api.BotNone || h.TestMessageSentAt != nil {
		t.Fatalf("humas status %+v", h)
	}
	if h.NextStep().Key != api.SetupBot {
		t.Fatalf("humas next step %+v", h.NextStep())
	}
	p := by["psdm"]
	if p.Kadiv != nil || !p.PendingKadivInvite || p.NextStep().Label != "Tunggu kadiv menerima undangan" {
		t.Fatalf("psdm status %+v", p)
	}
	// Admin only.
	for _, tok := range []string{kTok, mTok} {
		if c, _ := o.errCode("GET", statusPath, tok, nil); c != 403 {
			t.Fatalf("person reads the admin table = %d", c)
		}
	}
	// A kadiv reads their own division's setup, not another's; a member
	// none. The old per-division setup-status route is gone.
	var own api.DivisionSetup
	if c := o.call("GET", o.scope(o.period.ID, "humas")+"/setup", kTok, nil, &own); c != 200 || own.DivisionID != o.div["humas"].ID || own.Members != 1 || own.KadivOnboarded != h.KadivOnboarded {
		t.Fatalf("kadiv own setup = %d %+v", c, own)
	}
	if c, _ := o.errCode("GET", o.scope(o.period.ID, "humas")+"/setup-status", kTok, nil); c != 404 && c != 405 {
		t.Fatalf("setup-status still served = %d", c)
	}
	if c, _ := o.errCode("GET", o.scope(o.period.ID, "psdm")+"/setup", kTok, nil); c != 403 {
		t.Fatalf("kadiv reads another division = %d", c)
	}
	if c, _ := o.errCode("GET", o.scope(o.period.ID, "humas")+"/setup", mTok, nil); c != 403 {
		t.Fatalf("member reads setup status = %d", c)
	}
	// A BPH monitor does not read it through org.monitor either.
	bTok, bid := o.kadiv("bph", "kadivbph@himasif.test")
	if c := o.call("PUT", o.scope(o.period.ID, "bph")+"/members/"+bid.String()+"/jabatan", o.admin, api.SetJabatanRequest{Jabatan: api.JabatanKetuaUmum}, nil); c != 200 {
		t.Fatalf("Ketua Umum = %d", c)
	}
	if c, _ := o.errCode("GET", o.scope(o.period.ID, "humas")+"/setup", bTok, nil); c != 403 {
		t.Fatalf("monitor reads setup status = %d", c)
	}
	o.call("GET", statusPath, o.admin, nil, &list)
	for _, st := range list.Items {
		if st.DivisionSlug == "bph" && st.KadivJabatan != api.JabatanKetuaUmum {
			t.Fatalf("BPH row %+v", st)
		}
	}
}

// Hotfix 1.0.6 (demo 1.0.5 #3): a BPH title has one person. A second
// invitation for it is refused while one waits or someone holds it,
// resending the waiting one still works, and the caller's own title comes
// back in the spaces' access so the app names it (#18).
func TestBPHJabatanOneHolder(t *testing.T) {
	o := newOrg(t)
	bph := o.scope(o.period.ID, "bph")
	invite := func(email, jabatan string) (int, api.Invitation) {
		var inv api.Invitation
		c := o.call("POST", bph+"/invitations", o.admin, api.InviteRequest{Email: email, Jabatan: jabatan}, &inv)
		return c, inv
	}
	c, first := invite("sekre1@himasif.test", api.JabatanSekretaris)
	if c != 201 {
		t.Fatalf("first Sekretaris = %d", c)
	}
	if c, code := o.errCode("POST", bph+"/invitations", o.admin, api.InviteRequest{Email: "sekre2@himasif.test", Jabatan: api.JabatanSekretaris}); c != 409 || code != api.CodeConflict {
		t.Fatalf("second Sekretaris while one waits = %d %s", c, code)
	}
	if c := o.call("POST", bph+"/invitations/"+first.ID.String()+"/resend", o.admin, nil, nil); c != 200 {
		t.Fatalf("resend the waiting Sekretaris = %d", c)
	}
	// Other titles and plain members are unaffected.
	if c, _ := invite("benda@himasif.test", api.JabatanBendahara); c != 201 {
		t.Fatalf("Bendahara = %d", c)
	}
	if c, _ := invite("anggota@himasif.test", ""); c != 201 {
		t.Fatalf("Anggota BPH = %d", c)
	}
	// Revoked, the title is free again; accepted, it is held.
	if c := o.call("DELETE", bph+"/invitations/"+first.ID.String(), o.admin, nil, nil); c != 204 && c != 200 {
		t.Fatalf("revoke = %d", c)
	}
	if c, _ := invite("sekre2@himasif.test", api.JabatanSekretaris); c != 201 {
		t.Fatalf("Sekretaris after revoke = %d", c)
	}
	c, sek, _ := o.acceptNew("sekre2@himasif.test", "Sekretaris Dua")
	if c != 200 || sek.Membership.Jabatan != api.JabatanSekretaris {
		t.Fatalf("accept = %d %+v", c, sek.Membership)
	}
	if c, _ := o.errCode("POST", bph+"/invitations", o.admin, api.InviteRequest{Email: "sekre3@himasif.test", Jabatan: api.JabatanSekretaris}); c != 409 {
		t.Fatalf("Sekretaris while held = %d", c)
	}
	// Ketua Umum: one waiting, then one held (the BPH kadiv).
	if c, _ := invite("ketum1@himasif.test", api.JabatanKetuaUmum); c != 201 {
		t.Fatalf("Ketua Umum = %d", c)
	}
	if c, _ := o.errCode("POST", bph+"/invitations", o.admin, api.InviteRequest{Email: "ketum2@himasif.test", Jabatan: api.JabatanKetuaUmum}); c != 409 {
		t.Fatalf("second Ketua Umum while one waits = %d", c)
	}
	c, ketum, _ := o.acceptNew("ketum1@himasif.test", "Ketum Satu")
	if c != 200 || ketum.Membership.Jabatan != api.JabatanKetuaUmum {
		t.Fatalf("accept Ketua Umum = %d %+v", c, ketum.Membership)
	}
	if c, _ := o.errCode("POST", bph+"/invitations", o.admin, api.InviteRequest{Email: "ketum2@himasif.test", Jabatan: api.JabatanKetuaUmum}); c != 409 {
		t.Fatalf("second Ketua Umum while held = %d", c)
	}

	// The spaces and the division access carry the caller's title.
	for _, tc := range []struct {
		email, want string
	}{{"ketum1@himasif.test", api.JabatanKetuaUmum}, {"sekre2@himasif.test", api.JabatanSekretaris}} {
		tok := o.session(tc.email)
		var spaces api.List[api.Space]
		if c := o.call("GET", "/api/periods/"+o.period.ID.String()+"/spaces", tok, nil, &spaces); c != 200 {
			t.Fatalf("spaces = %d", c)
		}
		got := ""
		for _, s := range spaces.Items {
			for _, r := range s.Roles {
				if r.DivisionID == o.div["bph"].ID {
					got = r.Jabatan
				}
			}
		}
		if got != tc.want {
			t.Errorf("%s spaces jabatan = %q, want %q", tc.email, got, tc.want)
		}
		var ac api.Access
		if c := o.call("GET", bph+"/access", tok, nil, &ac); c != 200 || ac.Jabatan != tc.want {
			t.Errorf("%s access = %d %q", tc.email, c, ac.Jabatan)
		}
	}
}

// One person per BPH title in Anggota › Ubah akses too (PATCH member with
// the title's custom role, and PUT …/jabatan): refused with 409 while
// another member holds it or an invitation for it waits, as for an
// invitation; keeping one's own title, or a plain role, still saves.
func TestBPHJabatanOneHolderInUbahAkses(t *testing.T) {
	o := newOrg(t)
	bph := o.scope(o.period.ID, "bph")
	kTok, _ := o.kadiv("bph", "kadivbph@himasif.test")
	var l api.List[api.CustomRole]
	if c := o.call("POST", bph+"/roles/jabatan", o.admin, nil, &l); c != 200 || len(l.Items) != 3 {
		t.Fatalf("ensure = %d", c)
	}
	roleOf := map[string]id.ID{}
	for _, r := range l.Items {
		if j, ok := api.JabatanByRoleName(r.Name); ok {
			roleOf[j.Key] = r.ID
		}
	}
	_, a := o.join(kTok, o.period.ID, "bph", "satu@himasif.test", "Anggota Satu")
	_, b := o.join(kTok, o.period.ID, "bph", "dua@himasif.test", "Anggota Dua")
	role := api.RoleMember
	patch := func(u id.ID, roles ...id.ID) (int, string) {
		return o.errCode("PATCH", bph+"/members/"+u.String(), o.admin, api.UpdateMemberRequest{Role: &role, Groups: []string{}, CustomRoleIDs: append([]id.ID{}, roles...)})
	}
	if c, _ := patch(a.User.ID, roleOf[api.JabatanSekretaris]); c != 200 {
		t.Fatalf("first Sekretaris = %d", c)
	}
	// Saving the holder again (own title kept) is fine.
	if c, _ := patch(a.User.ID, roleOf[api.JabatanSekretaris]); c != 200 {
		t.Fatalf("Sekretaris saved again = %d", c)
	}
	if c, code := patch(b.User.ID, roleOf[api.JabatanSekretaris]); c != 409 || code != api.CodeConflict {
		t.Fatalf("second Sekretaris in Ubah akses = %d %s; want 409", c, code)
	}
	jab := func(u id.ID, key string) int {
		c, _ := o.errCode("PUT", bph+"/members/"+u.String()+"/jabatan", o.admin, api.SetJabatanRequest{Jabatan: key})
		return c
	}
	if c := jab(b.User.ID, api.JabatanSekretaris); c != 409 {
		t.Fatalf("second Sekretaris by PUT jabatan = %d; want 409", c)
	}
	// A waiting Bendahara invitation holds the title too.
	if c := o.call("POST", bph+"/invitations", o.admin, api.InviteRequest{Email: "benda@himasif.test", Jabatan: api.JabatanBendahara}, nil); c != 201 {
		t.Fatalf("Bendahara invite = %d", c)
	}
	if c, _ := patch(b.User.ID, roleOf[api.JabatanBendahara]); c != 409 {
		t.Fatalf("Bendahara while invited = %d; want 409", c)
	}
	// Free again once the holder lets go.
	if c, _ := patch(a.User.ID); c != 200 {
		t.Fatalf("Sekretaris taken away = %d", c)
	}
	if c, _ := patch(b.User.ID, roleOf[api.JabatanSekretaris]); c != 200 {
		t.Fatalf("Sekretaris after release = %d", c)
	}
}
