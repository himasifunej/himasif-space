package api

import (
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
)

func TestDivisionSetupSteps(t *testing.T) {
	now := time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC)
	d := DivisionStatus{BotStatus: BotNone}
	if got := d.NextStep(); got.Key != SetupKadiv || got.Label != "Tetapkan kadiv" {
		t.Fatalf("no kadiv: %+v", got)
	}
	d.PendingKadivInvite = true
	if got := d.NextStep(); got.Label != "Tunggu kadiv menerima undangan" {
		t.Fatalf("pending kadiv: %+v", got)
	}
	d.Kadiv = &PersonRef{ID: id.New(), DisplayName: "Kadiv"}
	if got := d.NextStep(); got.Key != SetupBot || got.Label != "Hubungkan bot divisi (pindai QR)" {
		t.Fatalf("no bot: %+v", got)
	}
	d.BotStatus = "needs_pairing"
	if got := d.NextStep(); got.Label != "Bot terputus: pindai ulang" {
		t.Fatalf("bot lost: %+v", got)
	}
	d.BotStatus = "connected"
	if got := d.NextStep(); got.Key != SetupGroup {
		t.Fatalf("no group: %+v", got)
	}
	d.Groups = 1
	if got := d.NextStep(); got.Key != SetupTest {
		t.Fatalf("no test: %+v", got)
	}
	if done, total := d.SetupProgress(); done != 3 || total != 4 {
		t.Fatalf("progress %d/%d", done, total)
	}
	d.TestMessageSentAt = &now
	// The optional steps (kadiv's WhatsApp, members) do not hold it back.
	if got := d.NextStep(); got.Key != SetupFinished || got.Label != "Selesai" {
		t.Fatalf("finished: %+v", got)
	}
}

func TestJabatan(t *testing.T) {
	roles := []CustomRole{{ID: id.New(), Name: "Desain"}, {ID: id.New(), Name: " sekretaris "}, {ID: id.New(), Name: "Ketua Umum"}}
	if got := JabatanOf(Member{CustomRoleIDs: []id.ID{roles[0].ID}}, roles); got != "" {
		t.Fatalf("plain role read as title %q", got)
	}
	if got := JabatanOf(Member{CustomRoleIDs: []id.ID{roles[1].ID, roles[2].ID}}, roles); got != JabatanKetuaUmum {
		t.Fatalf("title %q; want Ketua Umum first", got)
	}
	if got := InviteRoleLabel(RoleKadiv, ""); got != "Kadiv" {
		t.Fatal(got)
	}
	if got := InviteRoleLabel(RoleMember, JabatanBendahara); got != "Bendahara" {
		t.Fatal(got)
	}
	if got := InviteRoleLabel("", ""); got != "Anggota" {
		t.Fatal(got)
	}
	if j, ok := JabatanByKey(JabatanKetuaUmum); !ok || j.Role != RoleKadiv || !j.Monitor {
		t.Fatalf("Ketua Umum %+v", j)
	}
}
