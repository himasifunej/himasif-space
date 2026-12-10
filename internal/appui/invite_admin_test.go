package appui

import (
	"strings"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Demo 1.0.5 #3: one person per title; a taken title cannot be picked.
func TestInviteChoicesMarkTakenTitles(t *testing.T) {
	choices := inviteChoices(true, true, true)
	members := []api.Member{{DisplayName: "Ketum", Role: api.RoleKadiv, Jabatan: api.JabatanKetuaUmum}, {DisplayName: "Sari", Role: api.RoleMember, Jabatan: api.JabatanBendahara}}
	invites := []api.Invitation{
		{Email: "sekre@mail.unej.ac.id", Jabatan: api.JabatanSekretaris, Status: api.InvitationPending},
		{Email: "lama@mail.unej.ac.id", Jabatan: api.JabatanBendahara, Status: api.InvitationExpired},
	}
	got := map[string]string{}
	for _, ch := range markTakenChoices(choices, members, invites) {
		got[ch.key] = ch.taken
	}
	if !strings.Contains(got[api.JabatanKetuaUmum], "Ketum") || !strings.Contains(got[api.JabatanSekretaris], "sekre@") ||
		!strings.Contains(got[api.JabatanBendahara], "Sari") || got[inviteChoiceMember] != "" {
		t.Fatalf("taken: %+v", got)
	}
	// A BPH kadiv without the title leaves Ketua Umum free (replacing).
	free := markTakenChoices(choices, []api.Member{{DisplayName: "Kadiv", Role: api.RoleKadiv}}, invites[1:])
	for _, ch := range free {
		if ch.taken != "" {
			t.Errorf("%s taken by an expired invitation: %q", ch.key, ch.taken)
		}
	}
	if choices[0].taken != "" {
		t.Error("markTakenChoices changed its input")
	}
	if inviteFootText("232410101090") != "Dikirim ke email kampus. Berlaku 7 hari." || strings.Contains(inviteFootText("dosen@unej.ac.id"), "kampus") {
		t.Error("foot text")
	}
}

// Demo 1.0.5 #3: after Kirim undangan the admin sees it was sent, the
// title resets to Anggota, and the invitation waits under Kepengurusan
// with Kirim ulang and Cabut.
func TestOrganizationInviteConfirmsAndListsPending(t *testing.T) {
	h, f := organizationHarness(t)
	a := h.app
	d := a.organization.division
	if d == id.Nil {
		t.Fatal("no division selected")
	}
	a.organization.inviteInput, a.organization.inviteChoice = "232410101090", api.JabatanSekretaris
	a.organizationInvite(api.InviteRequest{NIM: "232410101090", Jabatan: api.JabatanSekretaris})
	settleOrganization(t, h)
	o := &a.organization
	if len(f.inviteRequests) != 1 || f.inviteRequests[0].Jabatan != api.JabatanSekretaris {
		t.Fatalf("requests %+v", f.inviteRequests)
	}
	if o.inviteInput != "" || o.inviteChoice != inviteChoiceMember {
		t.Fatalf("form not reset: %q %q", o.inviteInput, o.inviteChoice)
	}
	if !strings.Contains(o.inviteSent, "Sekretaris") || !strings.Contains(o.inviteSent, api.StudentEmail("232410101090")) {
		t.Fatalf("confirmation %q", o.inviteSent)
	}
	open := organizationOpenInvites(o.invitations)
	if len(open) != 1 || open[0].Jabatan != api.JabatanSekretaris {
		t.Fatalf("pending %+v", o.invitations)
	}
	inv := open[0]
	a.organizationInvitationWrite("dikirim ulang", func(s WorkspaceAPI, p, d id.ID) error {
		_, err := s.ResendInvitation(t.Context(), p, d, inv.ID)
		return err
	})
	settleOrganization(t, h)
	if len(f.resent) != 1 || f.resent[0] != inv.ID || o.inviteSent != "dikirim ulang" {
		t.Fatalf("resend %v %q", f.resent, o.inviteSent)
	}
	a.organizationInvitationWrite("dicabut", func(s WorkspaceAPI, p, d id.ID) error {
		return s.RevokeInvitation(t.Context(), p, d, inv.ID)
	})
	settleOrganization(t, h)
	if len(o.invitations) != 0 {
		t.Fatalf("revoked invitation still listed: %+v", o.invitations)
	}
	// Another division starts with neither the list nor the confirmation.
	a.selectOrganizationDivision(f.divisions[1].ID)
	settleOrganization(t, h)
	if o.inviteSent != "" || o.revoke != nil {
		t.Fatal("division change kept the previous confirmation")
	}
}
