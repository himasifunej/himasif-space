package appui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Audit F24: saving an empty Tugas baru marks every wrong field at once,
// each under its field, nothing on the board behind the sheet; a fixed
// field loses its error as it is fixed.
func TestTaskFormMarksEveryFieldAtOnce(t *testing.T) {
	for _, w := range []int{1440, 390} {
		h, draft := drawerHarness(t, nil)
		h.tt.SetSize(w, 900)
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
		h.tt.Key(ui.Ctrl, ui.KeyEnter)
		h.tt.Frame()
		for _, s := range []string{"Isi judul tugas.", "Isi hasil yang diharapkan.", "Pilih PJ utama.", "Tenggat di Jadwal: tanggal wajib diisi.", "Periksa 4 kolom yang ditandai."} {
			h.want(s)
		}
		h.dontWant("Isi judul, hasil yang diharapkan, dan penanggung jawab utama.")
		if h.app.tasks.err != "" {
			t.Fatalf("a form error reached the board: %q", h.app.tasks.err)
		}
		captureNativeUI(t, h, map[int]string{1440: "inline-tugas-1440", 390: "inline-tugas-390"}[w])
		h.click("Judul tugas *")
		h.tt.Type("Poster")
		h.tt.Frame()
		h.dontWant("Isi judul tugas.")
		h.want("Periksa 3 kolom yang ditandai.")
		if draft.title != "Poster" {
			t.Fatalf("title %q", draft.title)
		}
		draft.output, draft.assignee, draft.deadline = "Poster di Drive", id.New(), "2026-12-20"
		h.tt.Frame()
		for _, s := range []string{"Isi hasil yang diharapkan.", "Pilih PJ utama.", "Tenggat di Jadwal: tanggal wajib diisi.", "kolom yang ditandai"} {
			h.dontWant(s)
		}
	}
}

// Audit F48: Buat tugas with only one Space open for tasks goes straight
// to Tugas baru there, without "Pilih Space tugas".
func TestCreateTaskSkipsPickerWithOneSpace(t *testing.T) {
	h := newChromeHarness(t, nil)
	h.tt.SetSize(1440, 900)
	d := h.api.divisions[0]
	caps := []string{api.CapSpaceRead, api.CapMembersRead, api.CapTasksManage}
	sp := api.Space{ID: id.New(), PeriodID: h.app.periodID, Name: d.Name, Kind: api.SpaceDivision, Divisions: []api.Division{d}, Roles: []api.Access{{DivisionID: d.ID, Roles: []string{api.RoleKadiv}, Capabilities: caps}}, Capabilities: caps}
	other := api.Space{ID: id.New(), PeriodID: h.app.periodID, Name: "Lain", Kind: api.SpaceDivision, Divisions: []api.Division{h.api.divisions[1]}, Roles: []api.Access{{DivisionID: h.api.divisions[1].ID, Roles: []string{api.RoleMember}, Capabilities: []string{api.CapSpaceRead}}}}
	h.app.access.spaces = []api.Space{other, sp}
	h.app.selectSpace(other.ID)
	h.app.router.Push(PathUntukku)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.click("Buat tugas")
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.dontWant("Pilih Space tugas")
	if h.app.tasks.draft == nil || h.app.selectedSpaceID() != sp.ID || h.app.chrome.tab != "Board tugas" {
		t.Fatalf("draft %v, space %v, tab %q", h.app.tasks.draft != nil, h.app.selectedSpaceID(), h.app.chrome.tab)
	}
}

// Audit F23: the new account of an invitation says every wrong field at
// once, under it; "Minimal 10 karakter" shows before submitting; an error
// goes as its field is fixed.
func TestInvitationAccountErrorsUnderFields(t *testing.T) {
	h, _ := accountHarness(t, api.AccountPerson, false)
	h.tt.SetSize(390, 844)
	if err := h.app.HandleAccountLink("#/undangan?token=invite&verification=proof"); err != nil {
		t.Fatal(err)
	}
	h.app.inspectInvitation()
	h.settle()
	h.want("Minimal 10 karakter.")
	h.app.account.password = "pendek"
	h.click("Buat akun dan terima undangan")
	h.tt.Frame()
	for _, s := range []string{"Isi nama lengkapmu.", "Gunakan kata sandi minimal 10 karakter.", "Ketik ulang kata sandi yang sama."} {
		h.want(s)
	}
	if h.app.account.err != "" {
		t.Fatalf("a field error also showed below the button: %q", h.app.account.err)
	}
	// Under its field: the name's error is just below the name.
	name, _ := h.tt.Find("Nama lengkap")
	nameErr, _ := h.tt.Find("Isi nama lengkapmu.")
	pass, _ := h.tt.Find("Kata sandi akun baru")
	if !(nameErr.Y > name.Y && nameErr.Y < pass.Y) {
		t.Fatalf("name error at %+v, not between %+v and %+v", nameErr, name, pass)
	}
	captureNativeUI(t, h, "inline-undangan-390")
	h.app.account.name = "Ani Wulandari"
	h.tt.Frame()
	h.dontWant("Isi nama lengkapmu.")
	h.want("Gunakan kata sandi minimal 10 karakter.")
}
