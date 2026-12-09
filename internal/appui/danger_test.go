package appui

import (
	"context"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// attachmentDeleteAPI counts the attachment deletes that reach the server.
type attachmentDeleteAPI struct {
	*c2NoteAPI
	mu      sync.Mutex
	deletes []id.ID
}

func (f *attachmentDeleteAPI) DeleteNoteAttachment(_ context.Context, _ id.ID, aid id.ID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletes = append(f.deletes, aid)
	return nil
}

func (f *attachmentDeleteAPI) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.deletes) }

// Design 9: deleting an attachment hides it at once with "Lampiran
// dihapus · Urungkan". Urungkan brings it back and nothing reaches the
// server; left alone, the delete is sent once when the toast's time is
// over.
func TestUndoDeleteNoteAttachment(t *testing.T) {
	h := gayaCOpen(t, true, 1440, 900)
	f := &attachmentDeleteAPI{c2NoteAPI: h.app.api.(*c2NoteAPI)}
	h.app.api = f
	at := api.NoteAttachment{ID: id.New(), Name: "rekap-absensi-pleno.xlsx", URL: "https://drive.example/rekap", Status: api.AttachmentReady}
	h.app.notes.note.Attachments = []api.NoteAttachment{at}
	h.tt.Frame()
	label := "Hapus lampiran " + at.Name
	if r, ok := h.tt.Find(label); !ok || r.W == 0 {
		t.Fatalf("no trash button %q in %q", label, h.tt.Texts())
	}

	h.click(label)
	h.tt.Frame()
	if len(h.app.notes.note.Attachments) != 0 {
		t.Fatal("the attachment stayed in view after Hapus")
	}
	h.want("Lampiran dihapus")
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	captureNativeUI(t, h, "lampiran-urungkan-1440")
	h.click("Urungkan")
	h.settle()
	h.tt.Advance(undoWindow + time.Second)
	h.tt.Frame()
	h.settle()
	if n := len(h.app.notes.note.Attachments); n != 1 || f.count() != 0 {
		t.Fatalf("Urungkan: %d attachments, %d server deletes; want 1 and 0", n, f.count())
	}

	h.click(label)
	h.tt.Frame()
	h.tt.Advance(undoWindow / 2)
	h.tt.Frame()
	if f.count() != 0 {
		t.Fatal("the delete reached the server before the toast's time was over")
	}
	h.tt.Advance(undoWindow)
	h.tt.Frame()
	h.settle()
	h.tt.Advance(undoWindow)
	h.tt.Frame()
	h.settle()
	if f.count() != 1 || f.deletes[0] != at.ID || len(h.app.notes.note.Attachments) != 0 {
		t.Fatalf("expired toast: %d server deletes, %d attachments; want 1 and 0", f.count(), len(h.app.notes.note.Attachments))
	}
	h.dontWant("Lampiran dihapus")
}

// A reminder deleted from the app is gone at once; Urungkan keeps it on
// the server; closing the window sends what still waits.
func TestUndoDeleteReminderAndFlushOnClose(t *testing.T) {
	h, f := reminderHarness(t)
	rid := f.items[0].ID
	h.app.openReminder(rid)
	settleReminders(t, h)
	before := f.writeCalls
	h.app.deleteReminder()
	h.tt.Frame()
	if h.app.reminderByID(rid) != nil || f.writeCalls != before {
		t.Fatal("delete did not hide the pengingat at once, or reached the server early")
	}
	h.want("Pengingat dihapus")
	h.tt.SetSize(390, 844)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	captureNativeUI(t, h, "reminder-urungkan-390")
	h.click("Urungkan")
	settleReminders(t, h)
	if h.app.reminderByID(rid) == nil || f.writeCalls != before || len(f.items) != 1 {
		t.Fatal("Urungkan did not restore the pengingat untouched")
	}
	// A reload while a delete waits does not bring it back.
	h.app.openReminder(rid)
	settleReminders(t, h)
	h.app.deleteReminder()
	h.app.loadReminders()
	settleReminders(t, h)
	if h.app.reminderByID(rid) != nil {
		t.Fatal("a reload showed a pengingat whose delete waits")
	}
	if err := h.app.FlushNoteDraft(); err != nil {
		t.Fatal(err)
	}
	if len(f.items) != 0 || f.writeCalls != before+1 || h.app.deletePending(reminderKey(rid)) {
		t.Fatalf("closing the window: %d items, %d writes; want the delete sent once", len(f.items), f.writeCalls-before)
	}
	// The toast closing later sends nothing more.
	h.tt.Advance(undoWindow + time.Second)
	h.tt.Frame()
	settleReminders(t, h)
	if f.writeCalls != before+1 {
		t.Fatal("the delete was sent twice")
	}
}

// Audit F-06: a failure routed through a toast has the error kind (alert,
// danger colour), not the success check.
func TestErrorToastKind(t *testing.T) {
	h, f := reminderHarness(t)
	f.writeErr = &client.Error{Status: 500, Code: "internal", Message: "Server sedang sibuk."}
	date := timeutil.Date{Year: 2026, Month: 12, Day: 20}
	h.app.remindBeforeDeadline(api.Task{ID: id.New(), Title: "Poster", DeadlineDate: &date})
	settleReminders(t, h)
	q := h.app.chrome.toastQueue
	if len(q) == 0 || !strings.HasPrefix(q[len(q)-1].Title, "Pengingat belum dibuat") || q[len(q)-1].Type != toastError {
		t.Fatalf("toasts %+v, want an error kind", q)
	}
	h.app.toast("Tersimpan", nil)
	if q := h.app.chrome.toastQueue; q[len(q)-1].Type != toastSuccess {
		t.Fatal("success toast lost its kind")
	}
	h.tt.Frame()
	h.want("Pengingat belum dibuat: Server sedang sibuk.")
}

// Design 9 / audit F09: Tutup periode lives in Zona bahaya, below Buat
// periode, and its dialog keeps the red button disabled until the
// period's label is typed; Batal closes nothing.
func TestTutupPeriodeConfirmDialog(t *testing.T) {
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		h, f := organizationHarness(t)
		h.tt.SetSize(size[0], size[1])
		h.app.router.Replace(PathOrganisasi)
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
		label := h.app.period().Label
		h.want("Zona bahaya")
		buat, _ := h.tt.Find("Buat periode")
		tutup, ok := h.tt.Find("Tutup periode…")
		if !ok || tutup.Y < buat.Y+buat.H+24 {
			t.Fatalf("Tutup periode… %+v not apart below Buat periode %+v", tutup, buat)
		}
		if size[0] < 600 {
			h.tt.Scroll(195, 500, 0, 10000)
			h.tt.Advance(time.Second)
			h.tt.Frame()
		}
		h.click("Tutup periode…")
		h.tt.Frame()
		h.want("Tutup periode " + label + "?")
		h.click("Tutup periode")
		settleOrganization(t, h)
		if f.writeCalls != 0 {
			t.Fatal("the danger button ran before the label was typed")
		}
		h.click("Ketik " + label + " untuk melanjutkan")
		h.tt.Type(label[:len(label)-2])
		h.tt.Frame()
		h.click("Tutup periode")
		settleOrganization(t, h)
		if f.writeCalls != 0 {
			t.Fatal("a partly typed label enabled Tutup periode")
		}
		captureNativeUI(t, h, map[int]string{1440: "tutup-periode-1440", 390: "tutup-periode-390"}[size[0]])
		h.click("Batal")
		h.tt.Frame()
		if f.writeCalls != 0 || h.app.organization.confirm != nil || h.app.period().Status == api.PeriodClosed {
			t.Fatal("Batal did something")
		}
		h.dontWant("Tutup periode " + label + "?")

		h.click("Tutup periode…")
		h.tt.Frame()
		if h.app.organization.confirm.typed != "" {
			t.Fatal("the dialog kept what was typed before")
		}
		h.click("Ketik " + label + " untuk melanjutkan")
		h.tt.Type(label)
		h.tt.Frame()
		h.click("Tutup periode")
		settleOrganization(t, h)
		if f.writeCalls != 1 || f.serverPeriods[h.app.periodID].Status != api.PeriodClosed {
			t.Fatalf("typed label: %d writes, status %s", f.writeCalls, f.serverPeriods[h.app.periodID].Status)
		}
	}
}

// The danger button's text is the theme's background on its red, readable
// on both themes (audit A-04: white on the dark red was 2.21:1).
func TestDangerButtonContrast(t *testing.T) {
	for _, dark := range []bool{true, false} {
		for _, p := range append([]string{""}, paletteKeys()...) {
			th := paletteTheme(dark, Preferences{Palette: p})
			if r := contrastRatio(th.Background, th.Danger); r < 4.5 {
				t.Fatalf("dark=%v palette %q: danger button contrast %.2f:1 < 4.5:1", dark, p, r)
			}
		}
	}
}

func paletteKeys() []string {
	out := []string{}
	for _, p := range spacePalettes {
		out = append(out, p.key)
	}
	return out
}

// contrastRatio is WCAG's contrast of two colours.
func contrastRatio(a, b ui.Color) float64 {
	lum := func(c ui.Color) float64 {
		ch := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.03928 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
	}
	l1, l2 := lum(a), lum(b)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}
