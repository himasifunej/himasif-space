package appui

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// assertSheet checks the create/edit sheet whose body is labelled
// "Isi <title>": beside the page at the right edge, 560 px, on a desktop;
// the whole width on a phone (audit F-01, F25).
func assertSheet(t *testing.T, h *harness, title string, w int) {
	t.Helper()
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	r, ok := h.tt.Find("Isi " + lowerFirst(title))
	if !ok {
		t.Fatalf("%d: no sheet %q in %q", w, title, h.tt.Texts())
	}
	if w < mobileMaxWidth {
		if r.X > 1 || r.W < float32(w)-1 {
			t.Fatalf("%d: sheet %q at %+v, not the whole screen", w, title, r)
		}
		return
	}
	if r.W < 540 || r.W > 561 || r.X+r.W < float32(w)-1 {
		t.Fatalf("%d: sheet %q at %+v, want 560 px at the right edge", w, title, r)
	}
}

// Reminder baru opens in the sheet; an empty title is said under the
// field; Ctrl+Enter creates; Batal closes.
func TestReminderOpensInSheet(t *testing.T) {
	for _, w := range []int{1440, 390} {
		h, f := reminderHarness(t)
		h.tt.SetSize(w, 844)
		h.app.router.Replace(PathReminder)
		h.app.beginReminder()
		h.app.reminders.draft.date = "2099-11-02"
		assertSheet(t, h, "Pengingat baru", w)
		h.want("Buat pengingat")
		captureNativeUI(t, h, map[int]string{1440: "sheet-reminder-1440", 390: "sheet-reminder-390"}[w])
		h.click("Buat pengingat")
		h.tt.Frame()
		h.want("Isi dulu mau diingatkan soal apa.")
		if len(f.createRequests) != 0 {
			t.Fatal("an empty title was sent")
		}
		h.click("Judul pengingat")
		h.tt.Type("Bawa proyektor")
		h.tt.Frame()
		h.dontWant("Isi dulu mau diingatkan soal apa.")
		h.tt.Key(ui.Ctrl, ui.KeyEnter)
		settleReminders(t, h)
		h.tt.Frame()
		if len(f.createRequests) != 1 || f.createRequests[0].Title != "Bawa proyektor" || h.app.reminders.dialog {
			t.Fatalf("%d: Ctrl+Enter did not create: %+v", w, f.createRequests)
		}
		// Once the closing sheet is gone, a new one: Batal closes it.
		h.tt.Advance(time.Second)
		h.tt.Frame()
		h.app.beginReminder()
		assertSheet(t, h, "Pengingat baru", w)
		h.click("Batal")
		h.tt.Frame()
		if h.app.reminders.dialog {
			t.Fatal("Batal kept the sheet")
		}
	}
}

// A changed reminder asks before Esc drops it.
func TestReminderSheetAsksBeforeDropping(t *testing.T) {
	h, _ := reminderHarness(t)
	h.tt.SetSize(1440, 900)
	h.app.router.Replace(PathReminder)
	h.app.beginReminder()
	assertSheet(t, h, "Pengingat baru", 1440)
	h.click("Judul pengingat")
	h.tt.Type("Rapat")
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Frame()
	h.want("Buang isian pengingat yang belum disimpan?")
	h.click("Lanjut mengisi")
	h.tt.Frame()
	if !h.app.reminders.dialog || h.app.reminders.draft.title != "Rapat" {
		t.Fatal("Lanjut mengisi lost the reminder")
	}
}

type sheetInviteFixture struct {
	*memberAccessFixture
	mu      sync.Mutex
	invites []api.InviteRequest
}

func (f *sheetInviteFixture) Invite(_ context.Context, _, _ id.ID, r api.InviteRequest) (api.Invitation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.invites = append(f.invites, r)
	return api.Invitation{ID: id.New(), Role: api.RoleMember}, nil
}

// Undang anggota is the sheet, no longer a panel above the table: a wrong
// NIM is said under the field and Kirim undangan stays off; a good one
// sends and closes the sheet with a toast saying where it went.
func TestInviteOpensInSheet(t *testing.T) {
	for _, w := range []int{1440, 390} {
		h, base, _, _ := memberAccessHarness(t, w, 900)
		f := &sheetInviteFixture{memberAccessFixture: base}
		h.app.api = f
		h.app.access.members.inviteOpen = true
		assertSheet(t, h, "Undang anggota", w)
		h.click("NIM atau email")
		h.tt.Type("12ab")
		h.tt.Frame()
		h.want("NIM hanya berisi angka, 8 sampai 20 digit. Untuk alamat lain, ketik email lengkap.")
		h.click("Kirim undangan")
		h.settle()
		if len(f.invites) != 0 {
			t.Fatal("a wrong NIM was sent")
		}
		h.app.access.members.email = "232410101090"
		h.tt.Frame()
		captureNativeUI(t, h, map[int]string{1440: "sheet-undang-1440", 390: "sheet-undang-390"}[w])
		h.click("Kirim undangan")
		h.settle()
		h.settle()
		h.tt.Frame()
		if len(f.invites) != 1 || f.invites[0].NIM != "232410101090" || h.app.access.members.inviteOpen {
			t.Fatalf("%d: invites %+v, open %v", w, f.invites, h.app.access.members.inviteOpen)
		}
		h.want("Undangan dikirim ke " + api.StudentEmail("232410101090") + ".")
	}
}

// Role kustom is the sheet: the list, then a role's form whose save is in
// the sheet's foot; Batal on the form goes back to the list.
func TestRolesOpenInSheet(t *testing.T) {
	for _, w := range []int{1440, 390} {
		h, _, _, _ := memberAccessHarness(t, w, 900)
		h.app.openRoles()
		assertSheet(t, h, "Role kustom", w)
		h.want("Editor web")
		h.click("Buat role baru")
		assertSheet(t, h, "Role baru", w)
		h.want("Beri nama role dulu")
		captureNativeUI(t, h, map[int]string{1440: "sheet-role-1440", 390: "sheet-role-390"}[w])
		h.click("Batal")
		h.tt.Frame()
		m := &h.app.access.members
		if !m.roleDialog.open || m.roleDialog.editing {
			t.Fatalf("Batal on the form: %+v", m.roleDialog)
		}
		h.click("Tutup role kustom")
		h.tt.Frame()
		if m.roleDialog.open {
			t.Fatal("close kept the sheet")
		}
	}
}

// Profil is the sheet; a too-short name is said under the field.
func TestProfileOpensInSheet(t *testing.T) {
	h, f := onbHarness(t, api.RoleMember, api.OnboardWelcome, api.OnboardTasks, api.OnboardTour)
	h.tt.SetSize(1440, 900)
	h.app.onb.profileOpen, h.app.onb.profileName = true, h.app.user.DisplayName
	assertSheet(t, h, "Ubah profil", 1440)
	h.app.onb.profileName = "A"
	h.click("Simpan profil")
	h.tt.Frame()
	h.want("Nama tampilan 2 sampai 80 huruf.")
	if len(f.profile) != 0 {
		t.Fatal("a short name was sent")
	}
	captureNativeUI(t, h, "sheet-profil-1440")
	h.click("Batal")
	h.tt.Frame()
	if h.app.onb.profileOpen {
		t.Fatal("Batal kept the sheet")
	}
}

// Catatan baru is the sheet with Buat catatan in its foot, in view
// however many templates there are (audit F25).
func TestNoteCreateOpensInSheet(t *testing.T) {
	for _, w := range []int{1440, 390} {
		h, _ := c2Harness(t, true)
		h.tt.SetSize(w, 844)
		h.app.router.Push(PathSpaces)
		h.app.chrome.tab = "Catatan"
		h.app.notes.selected, h.app.notes.note = id.Nil, nil
		h.app.notes.templates = []api.NoteTemplate{{Kind: api.TemplateMeeting, Name: "Notulen rapat divisi", Builtin: true}, {Kind: api.TemplateEvaluation, Name: "Evaluasi", Builtin: true}, {Kind: api.TemplateBrief, Name: "Rapat singkat", Builtin: true}, {Kind: api.TemplateFree, Name: "Kosong", Builtin: true}}
		h.app.beginNote()
		h.app.notes.templateKind = api.TemplateEvaluation
		assertSheet(t, h, "Catatan baru", w)
		// The foot (Batal, then Buat catatan) is in view.
		r, ok := h.tt.Find("Batal")
		if !ok || r.Y+r.H > 844 {
			t.Fatalf("%d: the foot is out of view: %+v", w, r)
		}
		captureNativeUI(t, h, map[int]string{1440: "sheet-catatan-1440", 390: "sheet-catatan-390"}[w])
		h.tt.Key(ui.Ctrl, ui.KeyEnter)
		h.tt.Frame()
		h.want("Isi judul catatan, maksimal 200 karakter.")
		h.click("Batal")
		h.tt.Frame()
		if h.app.notes.createOpen {
			t.Fatal("Batal kept the sheet")
		}
	}
}
