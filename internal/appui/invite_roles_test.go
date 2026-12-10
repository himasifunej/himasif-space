package appui

import (
	"context"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Who sees which role choices (design #2 A).
func TestInviteChoices(t *testing.T) {
	keys := func(cs []inviteChoice) []string {
		out := []string{}
		for _, c := range cs {
			out = append(out, c.key)
		}
		return out
	}
	for _, tc := range []struct {
		name              string
		bph, kadiv, roles bool
		want              []string
	}{
		{"kadiv of a division", false, false, true, []string{}},
		{"admin, a division", false, true, true, []string{api.RoleMember, api.RoleKadiv}},
		{"admin, BPH", true, true, true, []string{api.JabatanKetuaUmum, api.JabatanSekretaris, api.JabatanBendahara, api.RoleMember}},
		{"BPH kadiv", true, false, true, []string{api.JabatanSekretaris, api.JabatanBendahara, api.RoleMember}},
		{"BPH member", true, false, false, []string{}},
	} {
		if got := keys(inviteChoices(tc.bph, tc.kadiv, tc.roles)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v; want %v", tc.name, got, tc.want)
		}
	}
	base := api.InviteRequest{NIM: "232410101090"}
	if r := inviteRequestFor(base, api.RoleKadiv); r.Role != api.RoleKadiv || r.Jabatan != "" {
		t.Fatalf("kadiv %+v", r)
	}
	if r := inviteRequestFor(base, api.JabatanKetuaUmum); r.Role != "" || r.Jabatan != api.JabatanKetuaUmum {
		t.Fatalf("Ketua Umum %+v", r)
	}
	if r := inviteRequestFor(base, api.RoleMember); r.Role != "" || r.Jabatan != "" {
		t.Fatalf("member %+v", r)
	}
	if !inviteChoiceMakesKadiv(api.JabatanKetuaUmum) || inviteChoiceMakesKadiv(api.JabatanSekretaris) {
		t.Fatal("which choices make a kadiv")
	}
}

// inviteRolesFixture records invitations and revocations.
type inviteRolesFixture struct {
	*memberAccessFixture
	mu       sync.Mutex
	invites  []api.InviteRequest
	revoked  []id.ID
	pending  []api.Invitation
	statuses []api.DivisionStatus
}

func (f *inviteRolesFixture) Invite(_ context.Context, _, _ id.ID, r api.InviteRequest) (api.Invitation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.invites = append(f.invites, r)
	return api.Invitation{ID: id.New(), Role: api.RoleMember}, nil
}
func (f *inviteRolesFixture) Invitations(context.Context, id.ID, id.ID) ([]api.Invitation, error) {
	return slices.Clone(f.pending), nil
}
func (f *inviteRolesFixture) RevokeInvitation(_ context.Context, _, _, i id.ID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revoked = append(f.revoked, i)
	return nil
}
func (f *inviteRolesFixture) DivisionStatuses(_ context.Context, p id.ID) (api.DivisionStatusList, error) {
	return api.DivisionStatusList{PeriodID: p, Items: slices.Clone(f.statuses)}, nil
}

// inviteRolesHarness opens the Anggota tab of a BPH division, as the
// admin would see it (kadiv.manage), with a Ketua Umum and a Sekretaris.
func inviteRolesHarness(t *testing.T, w, hgt int, caps []string) (*harness, *inviteRolesFixture) {
	t.Helper()
	hs, base, _, _ := memberAccessHarness(t, w, hgt)
	f := &inviteRolesFixture{memberAccessFixture: base}
	bph := api.Division{ID: id.New(), Slug: api.DivisionSlugBPH, Name: "BPH"}
	ketum, sekre := api.CustomRole{ID: id.New(), Name: "Ketua Umum"}, api.CustomRole{ID: id.New(), Name: "Sekretaris", Capabilities: []string{api.CapNotesManage, api.CapTasksManage}}
	yes, no := true, false
	f.members = []api.Member{
		{UserID: hs.app.user.ID, DisplayName: "Pengurus A", Role: api.RoleKadiv, CustomRoleIDs: []id.ID{ketum.ID}, Jabatan: api.JabatanKetuaUmum, NIM: "232410101001", WhatsAppLinked: &yes},
		{UserID: id.New(), DisplayName: "Pengurus B", Role: api.RoleMember, CustomRoleIDs: []id.ID{sekre.ID}, Jabatan: api.JabatanSekretaris, NIM: "232410101002", WhatsAppLinked: &yes},
		{UserID: id.New(), DisplayName: "Pengurus C", Role: api.RoleMember, NIM: "232410101003", WhatsAppLinked: &no},
	}
	f.roles = []api.CustomRole{ketum, sekre}
	f.pending = []api.Invitation{{ID: id.New(), Email: "232410101009@mail.unej.ac.id", NIM: "232410101009", Status: api.InvitationPending, Role: api.RoleMember, Jabatan: api.JabatanBendahara,
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(7 * 24 * time.Hour)}}
	f.access = api.Access{DivisionID: bph.ID, Roles: []string{api.RoleOrganizationAdmin}, Capabilities: caps, PeriodStatus: api.PeriodActive}
	sp := api.Space{ID: id.New(), PeriodID: hs.app.periodID, Name: "BPH", Kind: api.SpaceDivision, Divisions: []api.Division{bph}, Roles: []api.Access{f.access}, Capabilities: caps}
	f.spaces = []api.Space{sp}
	hs.app.api = f
	hs.app.access.spaces = []api.Space{sp}
	hs.app.selectSpace(sp.ID)
	hs.app.access.members = memberManagementState{division: bph.ID, loaded: true, access: f.access, members: slices.Clone(f.members), roles: slices.Clone(f.roles), invitations: slices.Clone(f.pending)}
	hs.app.tasks = tasksUIState{scope: sp.ID, loaded: true}
	hs.app.router.Push(PathSpaces)
	hs.app.chrome.tab = "Anggota"
	hs.tt.Frame()
	return hs, f
}

var adminDivisionCaps = []string{api.CapSpaceRead, api.CapMembersRead, api.CapInvitationsManage, api.CapMembersManage, api.CapRolesManage, api.CapArchivesManage, api.CapKadivManage}

// The BPH invite form offers the titles; a title held or invited to
// already cannot be picked (hotfix 1.0.6); Ketua Umum warns that the
// current kadiv becomes Anggota; the request carries the title; the
// privacy notice says who sees the NIM.
func TestBPHInviteFormSendsJabatan(t *testing.T) {
	h, f := inviteRolesHarness(t, 1440, 900, adminDivisionCaps)
	h.app.access.members.inviteOpen = true
	h.tt.Frame()
	h.want("Jabatan di BPH")
	for _, label := range []string{
		"Ketua Umum tidak tersedia. Sudah dipegang Pengurus A.",
		"Sekretaris tidak tersedia. Sudah dipegang Pengurus B.",
		"Bendahara tidak tersedia. Undangan ke 232410101009@mail.unej.ac.id masih menunggu.",
		"Undang sebagai Anggota BPH",
	} {
		if _, ok := h.tt.Find(label); !ok {
			t.Fatalf("%s missing", label)
		}
	}
	// The admin took the title from the kadiv: the next Ketua Umum may be
	// invited, replacing them.
	h.app.access.members.members[0].Jabatan = ""
	h.tt.Frame()
	if _, ok := h.tt.Find("Undang sebagai Ketua Umum"); !ok {
		t.Fatal("Ketua Umum not offered once the title is free")
	}
	h.want("Siapa yang bisa melihat")
	h.want(privacyInviteText)
	h.app.access.members.email = "232410101090"
	h.tt.Frame()
	h.click("Undang sebagai Ketua Umum")
	h.want("BPH sudah punya kadiv (Pengurus A). Kalau undangan ini diterima, kadiv lama jadi Anggota, sama seperti Organisasi › Kadiv.")
	h.click("Kirim undangan sebagai Ketua Umum")
	h.settle()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.invites) != 1 || f.invites[0].NIM != "232410101090" || f.invites[0].Jabatan != api.JabatanKetuaUmum {
		t.Fatalf("invites %+v", f.invites)
	}
}

// A kadiv outside BPH sees no role choice; the request stays an Anggota
// one, as before 1.0.4.
func TestKadivInviteFormHasNoRoleChoice(t *testing.T) {
	h, f, _, _ := memberAccessHarness(t, 1440, 900)
	fx := &inviteRolesFixture{memberAccessFixture: f}
	h.app.api = fx
	h.app.access.members.inviteOpen = true
	h.app.access.members.email = "232410101091"
	h.tt.Frame()
	h.dontWant("Role di")
	if _, ok := h.tt.Find("Undang sebagai Kadiv"); ok {
		t.Fatal("kadiv offered a Kadiv invitation")
	}
	h.click("Kirim undangan")
	h.settle()
	if len(fx.invites) != 1 || fx.invites[0].Role != "" || fx.invites[0].Jabatan != "" {
		t.Fatalf("invites %+v", fx.invites)
	}
}

// The table shows the title instead of Kadiv/Anggota; pending invitations
// say their role; Cabut asks in the ConfirmDialog first.
func TestBPHTitlesAndRevokeConfirm(t *testing.T) {
	h, f := inviteRolesHarness(t, 1440, 900, adminDivisionCaps)
	h.want("Ketua Umum")
	h.want("Sekretaris")
	if got := memberTitle(f.members[0]); got != "Ketua Umum" {
		t.Fatalf("Ketua Umum shown as %q", got)
	}
	if got := memberTitle(f.members[2]); got != "Anggota" {
		t.Fatalf("member shown as %q", got)
	}
	h.want(privacyMembersText)
	if _, ok := h.tt.Find("Diundang sebagai Bendahara"); !ok {
		t.Fatal("pending invitation does not say its role")
	}
	// Cabut is in the row's ⋯ menu (rowActions), Kirim ulang shown.
	h.click("Lainnya untuk 232410101009@mail.unej.ac.id")
	h.click("Cabut undangan 232410101009@mail.unej.ac.id")
	h.want("Cabut undangan untuk 232410101009@mail.unej.ac.id?")
	if len(f.revoked) != 0 {
		t.Fatal("revoked before confirming")
	}
	h.click("Batal")
	h.settle()
	if len(f.revoked) != 0 || h.app.access.members.revokeOpen {
		t.Fatal("Batal revoked or left the dialog open")
	}
	h.click("Lainnya untuk 232410101009@mail.unej.ac.id")
	h.click("Cabut undangan 232410101009@mail.unej.ac.id")
	h.click("Cabut undangan")
	h.settle()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.revoked) != 1 || f.revoked[0] != f.pending[0].ID {
		t.Fatalf("revoked %v", f.revoked)
	}
}

// Organisasi › Status divisi: one row per division with its next step.
func TestOrganizationDivisionStatus(t *testing.T) {
	h, of := organizationHarness(t)
	now := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	kadiv := &api.PersonRef{ID: id.New(), DisplayName: "Pengurus A"}
	statuses := []api.DivisionStatus{
		{DivisionID: id.New(), DivisionName: "BPH", DivisionSlug: "bph", Kadiv: kadiv, KadivJabatan: api.JabatanKetuaUmum, KadivWelcomeAt: &now, KadivOnboarded: true, BotStatus: "connected", Groups: 1, TestMessageSentAt: &now, Members: 5, MembersWhatsApp: 4},
		{DivisionID: id.New(), DivisionName: "Humas", DivisionSlug: "humas", Kadiv: &api.PersonRef{ID: id.New(), DisplayName: "Kadiv Humas"}, BotStatus: "needs_pairing", Members: 8, MembersWhatsApp: 5, InvitationsPending: 1},
		{DivisionID: id.New(), DivisionName: "PSDM", DivisionSlug: "psdm", BotStatus: api.BotNone, PendingKadivInvite: true, InvitationsPending: 1},
		{DivisionID: id.New(), DivisionName: "Litbang", DivisionSlug: "litbang", BotStatus: api.BotNone},
	}
	fx := &statusFixture{organizationFixture: of, statuses: statuses}
	h.app.api = fx
	h.tt.SetSize(1440, 900)
	h.app.router.Replace(PathOrganisasi)
	h.app.organization.tab = "Status divisi"
	h.tt.Frame()
	h.settle()
	h.tt.Frame()
	// Kadiv siap and Pesan uji come from the kadiv's Siapkan divisi
	// (KadivOnboarded, wa_groups.test_message_sent_at).
	for _, s := range []string{"Kadiv siap", "Pesan uji", "Siap", "9 Des", "Pengurus A · Ketua Umum", "Selesai", "Perlu pindai ulang", "Bot terputus: pindai ulang", "Tunggu kadiv menerima undangan", "Belum ada", "4/5", "1 tertunda · 0 diterima"} {
		h.want(s)
	}
	h.dontWant("QR:")
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	captureNativeUI(t, h, "status-divisi-1440")
	if _, ok := h.tt.Find("Tetapkan kadiv Litbang"); !ok {
		t.Fatal("no Tetapkan kadiv for a division without kadiv")
	}
	h.click("Perlu perhatian 3")
	h.tt.Frame()
	h.dontWant("Pengurus A · Ketua Umum")
	h.click("Semua 4")
	h.tt.SetSize(390, 844)
	h.tt.Frame()
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.want("WA 4/5")
	h.want("Kadiv: Pengurus A · Ketua Umum · Kadiv siap: Siap · Bot: Terhubung · Pesan uji: 9 Des · 0 tertunda · 0 diterima")
	h.want("Kadiv: Kadiv Humas · Kadiv siap: Belum · Bot: Perlu pindai ulang · Pesan uji: Belum · 1 tertunda · 0 diterima")
	captureNativeUI(t, h, "status-divisi-390")
}

type statusFixture struct {
	*organizationFixture
	statuses []api.DivisionStatus
}

func (f *statusFixture) DivisionStatuses(_ context.Context, p id.ID) (api.DivisionStatusList, error) {
	return api.DivisionStatusList{PeriodID: p, Items: slices.Clone(f.statuses)}, nil
}

// SPACE_UI_CAPTURE_DIR opts into PNGs of the invite form, the BPH table
// and the Cabut dialog at 1440 and 390 px.
func TestInviteRolesNativeCapture(t *testing.T) {
	if os.Getenv("SPACE_UI_CAPTURE_DIR") == "" {
		t.Skip("set SPACE_UI_CAPTURE_DIR for native screenshots")
	}
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		name := map[int]string{1440: "1440", 390: "390"}[size[0]]
		h, f := inviteRolesHarness(t, size[0], size[1], adminDivisionCaps)
		h.app.chrome.preferences.Theme = "light"
		shot := func(what string) {
			h.tt.Frame()
			h.tt.Advance(400 * time.Millisecond)
			h.tt.Frame()
			captureNativeUI(t, h, what+"-"+name)
		}
		shot("anggota-bph-jabatan")
		h.app.access.members.inviteOpen = true
		h.app.access.members.email = "232410101090"
		h.app.access.members.inviteChoice = api.JabatanKetuaUmum
		shot("undang-bph-ketua-umum")
		h.app.access.members.inviteOpen = false
		h.app.access.members.revokeOpen, h.app.access.members.revokeInvite = true, f.pending[0]
		shot("cabut-undangan")

		oh, _ := organizationHarness(t)
		oh.app.chrome.preferences.Theme = "light"
		oh.tt.SetSize(size[0], size[1])
		oh.app.router.Replace(PathOrganisasi)
		oh.app.organization.tab = "Kadiv"
		oh.app.organization.inviteInput = "232410101092"
		oh.app.organization.inviteChoice = api.RoleKadiv
		oh.tt.Frame()
		oh.tt.Advance(400 * time.Millisecond)
		oh.tt.Frame()
		// Scroll until the form's send button is on screen.
		for i := 0; i < 12; i++ {
			if r, ok := oh.tt.Find("Kirim undangan sebagai Kadiv"); ok && r.Y+r.H < float32(size[1]-100) {
				break
			}
			oh.tt.Scroll(float32(size[0]/2), float32(size[1]/2), 0, 200)
			oh.tt.Advance(300 * time.Millisecond)
			oh.tt.Frame()
		}
		captureNativeUI(t, oh, "organisasi-undang-kadiv-"+name)
	}
}
