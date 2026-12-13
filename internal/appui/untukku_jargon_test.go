package appui

import (
	"context"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

type jargonFake struct {
	*myMeetingsFake
	set   []string
	marks []string
}

func (f *jargonFake) SetPeriodJargon(_ context.Context, pid id.ID, jargon string) (api.Period, error) {
	f.set = append(f.set, jargon)
	return api.Period{ID: pid, Label: "2026/2027", Status: api.PeriodActive, Jargon: jargon}, nil
}

func (f *jargonFake) Onboarding(context.Context, id.ID) (api.Onboarding, error) {
	return api.Onboarding{Marks: map[string]time.Time{}}, nil
}

func (f *jargonFake) MarkOnboarding(_ context.Context, m api.OnboardingMark) (api.Onboarding, error) {
	f.marks = append(f.marks, m.Key)
	return api.Onboarding{Marks: map[string]time.Time{m.Key: time.Now()}}, nil
}

func (f *jargonFake) UpdateProfile(context.Context, api.ProfileUpdate) (api.User, error) {
	return api.User{}, nil
}

// jargonFixture is Untukku for a member of BPH in a period whose nama
// jargon is empty.
func jargonFixture(t *testing.T) (*harness, *jargonFake) {
	t.Helper()
	h, mf, _ := untukFixture(t)
	f := &jargonFake{myMeetingsFake: mf}
	h.app.api = f
	bph := api.Division{ID: id.New(), Slug: api.DivisionSlugBPH, Name: "Badan Pengurus Harian"}
	h.app.access.spaces = append(h.app.access.spaces, api.Space{ID: id.New(), PeriodID: h.app.periodID, Name: "BPH", Kind: api.SpaceDivision,
		Divisions: []api.Division{bph}, Access: api.AccessMember})
	p := h.app.period()
	p.Label, p.Status, p.Jargon = "2026/2027", api.PeriodActive, ""
	h.app.onb.loaded, h.app.onb.user, h.app.onb.data = true, h.app.user.ID, api.Onboarding{Marks: map[string]time.Time{}}
	h.tt.Frame()
	return h, f
}

// #132: while the period has no nama jargon, Untukku asks BPH for it;
// saving names the board, and Pengetahuan is read again.
func TestUntukkuJargonPrompt(t *testing.T) {
	h, f := jargonFixture(t)
	h.want("Nama jargon kepengurusan")
	h.want("BPH 2026/2027")
	h.want("Akan tertulis: HIMASIF 2026/2027")
	shot(t, h, "untukku-jargon")
	h.app.untuk.jargon.draft = "Astra Viva  Viva Fortis"
	h.tt.Frame()
	h.want("Akan tertulis: HIMASIF Astra Viva Viva Fortis 2026/2027")
	h.click("Simpan nama jargon")
	h.settle()
	h.tt.Frame()
	if len(f.set) != 1 || f.set[0] != "Astra Viva Viva Fortis" {
		t.Fatalf("set %v", f.set)
	}
	if h.app.period().Jargon != "Astra Viva Viva Fortis" {
		t.Fatalf("period %+v", h.app.period())
	}
	h.dontWant("Nama jargon kepengurusan")
}

// "Nanti saja" hides the prompt and records when; it comes back after
// jargonLaterFor. Members outside BPH are never asked.
func TestUntukkuJargonLater(t *testing.T) {
	h, f := jargonFixture(t)
	h.click("Nanti saja: tanyakan lagi beberapa hari lagi")
	h.settle()
	h.tt.Frame()
	if len(f.marks) != 1 || f.marks[0] != api.OnboardJargonLater {
		t.Fatalf("marks %v", f.marks)
	}
	h.dontWant("Nama jargon kepengurusan")

	now := h.tt.Now()
	h.app.untuk.jargon.later = false
	h.app.onb.data.Marks[api.OnboardJargonLater] = now.Add(-jargonLaterFor + time.Hour)
	if h.app.jargonPromptDue(now) {
		t.Fatal("prompt back too early")
	}
	h.app.onb.data.Marks[api.OnboardJargonLater] = now.Add(-jargonLaterFor - time.Hour)
	if !h.app.jargonPromptDue(now) {
		t.Fatal("prompt not back")
	}
	h.app.access.spaces = h.app.access.spaces[:len(h.app.access.spaces)-1]
	if h.app.jargonPromptDue(now) {
		t.Fatal("asked outside BPH")
	}
}
