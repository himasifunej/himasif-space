package appui

import (
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// The notulen chain's reminders become one card per meeting, its latest,
// for three days; other deliveries and WhatsApp copies are left out.
func TestAceNotulenItems(t *testing.T) {
	now := time.Date(2026, 12, 12, 3, 0, 0, 0, time.UTC)
	mid, sid := id.New(), id.New()
	d := func(title string, at time.Time, ch string, seen bool) api.Delivery {
		out := api.Delivery{ID: id.New(), Title: title, Body: "Catatan rapat \"Eval TM 1 (contoh)\" belum diisi.", RelatedKind: "meeting", RelatedID: &mid, SpaceID: &sid, Channel: ch, AvailableAt: at, Status: "sent"}
		if seen {
			out.SeenAt = &at
		}
		return out
	}
	list := []api.Delivery{
		d("Notulen belum diisi: Eval TM 1 (contoh)", now.Add(-48*time.Hour), "device", true),
		d("Notulen belum diisi: Eval TM 1 (contoh)", now.Add(-time.Hour), "device", false),
		d("Notulen belum diisi: Eval TM 1 (contoh)", now.Add(-time.Hour), "whatsapp", false),
		d("Rapat dimulai 15 menit lagi", now.Add(-time.Hour), "device", false),
		d("Notulen belum diisi: Rapat lama (contoh)", now.Add(-100*time.Hour), "device", false),
	}
	list[4].RelatedID = new(id.ID)
	*list[4].RelatedID = id.New()
	items := aceNotulenItems(list, now)
	if len(items) != 1 {
		t.Fatalf("%d items: %+v", len(items), items)
	}
	it := items[0]
	if it.title != "Eval TM 1 (contoh)" || !it.unread || len(it.deliveries) != 2 || it.space != sid || it.meeting != mid {
		t.Errorf("item %+v", it)
	}
}

// On a phone, Ace's sheet leads with the card and Isi notulen opens the
// meeting in the Rapat tab.
func TestAceNotulenCard(t *testing.T) {
	h, sp := newSpaceTabsHarness(t, &fakePreferences{})
	h.tt.SetSize(390, 844)
	mid := id.New()
	sid := sp.ID
	h.app.deliveries.items = []api.Delivery{{ID: id.New(), Title: "Notulen belum diisi: Eval TM 1 (contoh)", Body: "Catatan rapat \"Eval TM 1 (contoh)\" (proker ITC (contoh)) belum diisi.",
		RelatedKind: "meeting", RelatedID: &mid, SpaceID: &sid, Channel: "device", AvailableAt: time.Now().Add(-time.Hour), Status: "sent"}}
	h.app.tasks.notificationsLoaded = true
	h.app.chrome.notificationsOpen = true
	h.tt.Frame()
	h.tt.Frame()
	h.want("Notulen Eval TM 1 (contoh) belum diisi")
	h.click("Isi notulen")
	if h.app.chrome.tab != "Rapat" || h.app.meetings.selected != mid || h.app.chrome.notificationsOpen {
		t.Errorf("tab %q selected %v open %v", h.app.chrome.tab, h.app.meetings.selected, h.app.chrome.notificationsOpen)
	}
}
