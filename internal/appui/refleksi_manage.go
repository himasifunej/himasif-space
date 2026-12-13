package appui

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Refleksi for those who run it, in the look of canvas option B (#116):
// a round's tools under its form (Rekap and Baca as toggles, Perpanjang
// and Tutup for Kaderisasi/BPH) and "Buka putaran" as a form card with a
// choice of round and a tenggat from the one date-and-time field (clock
// with PickTime, #122). The rules stay the server's: who may open, one
// round per kind, a tenggat ahead and at most three months away.

// refleksiMaxRound is the server's longest round (createReflectionRound).
const refleksiMaxRound = 92 * 24 * time.Hour

// refleksiPresetDays are the quick tenggat of the open-round form.
var refleksiPresetDays = []int{3, 7, 14}

// refleksiToggle is a reader's tool of a round: a pill that is on while
// its panel shows, with a check when on.
func refleksiToggle(c *ui.Context, key, label, icon string, on bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Label(label).Row().AlignItems(ui.Center).Justify(ui.Center).Gap(6).Height(34).Padding(0, 14).Radius(17).Border(1, t.Border).Background(t.Surface).TextColor(t.TextMuted).Shrink(0).Transition(motionState)
	if on {
		b.Background(accentSoft(t)).BorderColor(spaceMix(t.Accent, t.Background, .45)).TextColor(t.Accent)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover).TextColor(t.Text)
	}
	touchTarget(c, b)
	b.FocusRing(b.FocusVisible()).Children(func() {
		if on {
			icon = "check"
		}
		ui.Icon(c, spaceIcon(icon)).Size(14, 14).Shrink(0)
		ui.Text(c, label).FontSize(13).MaxLines(1)
	})
	return b
}

// refleksiOutline is a manager's action of a round: an outlined button;
// danger draws it in the danger colour (Tutup sekarang).
func refleksiOutline(c *ui.Context, key, label, icon string, danger bool) ui.Element {
	t := c.Theme()
	fg, line := t.Text, t.Border
	if danger {
		fg, line = t.Danger, spaceMix(t.Danger, t.Surface, .5)
	}
	b := ui.ButtonBase(c.Key(key)).Label(label).Row().AlignItems(ui.Center).Justify(ui.Center).Gap(8).MinHeight(36).Padding(0, 14).Radius(8).Border(1, line).Background(t.Surface).TextColor(fg).Shrink(0).Transition(motionState)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered() && danger:
		b.Background(spaceMix(t.Danger, t.Surface, .9))
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	touchTarget(c, b)
	b.FocusRing(b.FocusVisible()).Children(func() {
		ui.Icon(c, spaceIcon(icon)).Size(16, 16).Shrink(0)
		ui.Text(c, label).FontSize(13).FontWeight(500).MaxLines(1)
	})
	return b
}

// refleksiTools is the strip under a round: Rekap and Baca for those who
// read, Perpanjang and Tutup for those who manage an open round. Nothing
// shows for a member who may do neither.
func (a *App) refleksiTools(c *ui.Context, rd api.ReflectionRound, blocked bool) {
	st := &a.refleksi
	manage := st.ov.CanManage && rd.Open
	if !st.ov.CanRead && !manage {
		return
	}
	t := c.Theme()
	phone := isMobile(c)
	ui.Column(c.Key("tools")).FillWidth().MinWidth(0).Gap(10).Padding(14, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		// On a phone the tools stack full width, one under another.
		wide := func(b ui.Element) ui.Element {
			if phone {
				b.FillWidth()
			}
			return b
		}
		strip := ui.Row(c).FillWidth().MinWidth(0).Wrap().Gap(10).AlignItems(ui.Center)
		group := func(key string) ui.Element {
			g := ui.Row(c.Key(key)).Wrap().Gap(8).AlignItems(ui.Center)
			if phone {
				g = ui.Column(c.Key(key)).FillWidth().Gap(8)
			}
			return g
		}
		if phone {
			strip = ui.Column(c).FillWidth().MinWidth(0).Gap(8)
		}
		strip.Children(func() {
			if st.ov.CanRead {
				group("read-tools").Children(func() {
					if wide(refleksiToggle(c, "recap", "Rekap sudah/belum", "users", st.recap[rd.ID] != nil)).Disabled(blocked).Clicked() {
						a.loadRefleksiRecap(rd.ID)
					}
					if wide(refleksiToggle(c, "read", "Baca refleksi", "eye", st.read[rd.ID] != nil)).Disabled(blocked).Clicked() {
						a.loadRoundReflections(rd.ID)
					}
				})
			}
			if !manage {
				return
			}
			if !phone {
				ui.Box(c).Grow(1)
			}
			group("manage-tools").Children(func() {
				if wide(refleksiOutline(c, "extend", "Perpanjang 3 hari", "calendar", false)).Disabled(blocked).Clicked() {
					later := rd.ClosesAt.Add(72 * time.Hour)
					a.runRefleksi(func(s RefleksiHariHAPI) (string, error) {
						_, err := s.UpdateReflectionRound(context.Background(), rd.ID, api.ReflectionRoundUpdate{ClosesAt: &later})
						return "Tenggat diperpanjang.", err
					})
				}
				if wide(refleksiOutline(c, "close", "Tutup sekarang", "close", true)).Disabled(blocked).Clicked() {
					a.runRefleksi(func(s RefleksiHariHAPI) (string, error) {
						_, err := s.UpdateReflectionRound(context.Background(), rd.ID, api.ReflectionRoundUpdate{CloseNow: true})
						return "Putaran ditutup.", err
					})
				}
			})
		})
		if manage {
			muted(c, "Kelola putaran: tenggat sekarang "+reflectionWhen(rd.ClosesAt)+". Perpanjang menggeser tenggat 3 hari; Tutup sekarang mengakhiri pengisian.").FontSize(12)
		}
	})
}

// refleksiKindCard is one choice of round: a radio, its name and when it
// is opened. taken marks a kind the period already has.
func refleksiKindCard(c *ui.Context, kind, title, desc string, on, taken bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("kind-"+kind)).Label(title).Row().MinWidth(0).Gap(12).Padding(12, 14).Radius(10).Border(1, t.Border).Background(t.Surface).AlignItems(ui.Start).Transition(motionState)
	switch {
	case taken:
		b.Disabled(true).Background(t.Background)
	case on:
		b.Background(accentSoft(t)).BorderColor(spaceMix(t.Accent, t.Background, .45))
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.FocusRing(b.FocusVisible()).Children(func() {
		ring := ui.Box(c).Size(18, 18).Radius(9).Border(2, t.Border).Shrink(0).Center().Margin(1, 0, 0, 0)
		if on && !taken {
			ring.BorderColor(t.Accent).Children(func() { ui.Box(c).Size(8, 8).Radius(4).Background(t.Accent) })
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			head := ui.Text(c, title).FontSize(14).FontWeight(600)
			if taken {
				head.TextColor(t.TextMuted)
				desc = "Sudah dibuka di periode ini. Ubah tenggatnya di putaran itu."
			}
			ui.Text(c, desc).FontSize(13).TextColor(t.TextMuted).LineHeight(1.5)
		})
	})
	return b
}

// refleksiDefaults fills the open-round form once: the first kind the
// period does not have yet, and a tenggat 7 days from now.
func (st *refleksiUIState) refleksiDefaults(now time.Time) {
	if st.newKind != "" {
		return
	}
	st.newKind = api.ReflectionAwal
	for _, rd := range st.ov.Rounds {
		if rd.Kind == api.ReflectionAwal {
			st.newKind = api.ReflectionAkhir
		}
	}
	st.newDate, st.newClock = refleksiPreset(now, 7)
}

// refleksiPreset is the tenggat N days from now, at the next five
// minutes, in WIB.
func refleksiPreset(now time.Time, days int) (date, clock string) {
	at := now.In(homeLoc()).Add(time.Duration(days) * 24 * time.Hour)
	m := at.Hour()*60 + at.Minute()
	m = (m + clockStep - 1) / clockStep * clockStep
	at = time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location()).Add(time.Duration(m) * time.Minute)
	return at.Format(time.DateOnly), timeutil.ClockText(at.Hour(), at.Minute())
}

// refleksiCloses is the form's tenggat as an instant in WIB; ok is false
// until both the date and the clock are filled.
func refleksiCloses(date, clock string) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, date)
	h, m, okClock := timeutil.ParseClock(clock)
	if err != nil || !okClock {
		return time.Time{}, false
	}
	return time.Date(d.Year(), d.Month(), d.Day(), h, m, 0, 0, homeLoc()), true
}

// refleksiClosesProblem says why a tenggat cannot be sent, as the server
// would, or "" when it can.
func refleksiClosesProblem(date, clock string, now time.Time) string {
	closes, ok := refleksiCloses(date, clock)
	switch {
	case !ok:
		return "Pilih tanggal dan jam tenggat."
	case !closes.After(now):
		return "Tenggat harus setelah sekarang."
	case closes.Sub(now) > refleksiMaxRound:
		return "Putaran refleksi paling lama 3 bulan."
	}
	return ""
}

// refleksiOpenRoundForm is "Buka putaran" for Kaderisasi and BPH: which
// round, its tenggat, then the button.
func (a *App) refleksiOpenRoundForm(c *ui.Context, blocked bool) {
	st := &a.refleksi
	t := c.Theme()
	now := c.Now()
	st.refleksiDefaults(now)
	taken := map[string]bool{}
	for _, rd := range st.ov.Rounds {
		taken[rd.Kind] = true
	}
	// A kind just opened gives way to the other one, if it is still free.
	if other := refleksiOtherKind(st.newKind); taken[st.newKind] && !taken[other] {
		st.newKind = other
	}
	phone := isMobile(c)
	pad := float32(20)
	if phone {
		pad = 16
	}
	section := ui.Column(c.Key("open-round-card")).FillWidth().MinWidth(0).Padding(pad).Gap(16).Radius(11).Background(t.Surface).Border(1, t.Border)
	RevealSection(c, section, "Putaran baru")
	section.Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(12).AlignItems(ui.Start).Children(func() {
			ui.Box(c).Size(36, 36).Radius(10).Background(accentSoft(t)).Center().Shrink(0).Children(func() {
				ui.Icon(c, spaceIcon("send")).Size(17, 17).TextColor(t.Accent)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, "Putaran baru").FontSize(15).Bold()
				muted(c, "Kaderisasi atau BPH membuka putaran awal (setelah mankep dibagikan) atau akhir periode. Anggota yang belum mengisi diingatkan saat dibuka dan sehari sebelum tenggat.").FontSize(13)
			})
		})
		ui.Column(c.Key("kind")).FillWidth().MinWidth(0).Gap(8).Children(func() {
			fieldLabel(c, "Putaran", true)
			kinds := func() {
				for _, k := range []struct{ kind, title, desc string }{
					{api.ReflectionAwal, "Refleksi awal", "Setelah mankep dibagikan."},
					{api.ReflectionAkhir, "Refleksi akhir", "Menjelang tutup periode."},
				} {
					card := refleksiKindCard(c, k.kind, k.title, k.desc, st.newKind == k.kind, taken[k.kind])
					if phone {
						card.FillWidth()
					} else {
						card.Grow(1).Basis(0)
					}
					if card.Disabled(blocked || taken[k.kind]).Clicked() {
						st.newKind = k.kind
					}
				}
			}
			if phone {
				ui.Column(c).FillWidth().Gap(8).Children(kinds)
			} else {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Stretch).Children(kinds)
			}
		})
		ui.Column(c.Key("closes")).FillWidth().MinWidth(0).MaxWidth(520).Gap(8).Children(func() {
			a.whenField(c, "refleksi-closes", "Tenggat", &st.newDate, &st.newClock, true)
			ui.Row(c).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
				muted(c, "Cepat:").FontSize(12)
				for _, d := range refleksiPresetDays {
					date, clock := refleksiPreset(now, d)
					on := st.newDate == date && st.newClock == clock
					if refleksiToggle(c, fmt.Sprint("preset", d), fmt.Sprintf("%d hari", d), "calendar", on).Disabled(blocked).Clicked() {
						st.newDate, st.newClock = date, clock
					}
				}
			})
		})
		problem := refleksiClosesProblem(st.newDate, st.newClock, now)
		if taken[st.newKind] {
			problem = "Putaran awal dan akhir periode ini sudah dibuka."
		}
		ui.Row(c.Key("submit")).FillWidth().MinWidth(0).Wrap().Gap(12).AlignItems(ui.Center).Padding(14, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
			ui.Column(c).Grow(1).Basis(240).MinWidth(0).Gap(2).Children(func() {
				if problem != "" {
					ui.Text(c, problem).FontSize(12).TextColor(t.Danger)
					return
				}
				ui.Text(c, refleksiKindTitle(st.newKind)+" · tutup "+whenText(st.newDate, st.newClock)+" WIB").FontSize(13).FontWeight(500).MaxLines(2)
				muted(c, "Pertanyaan bawaan disalin saat putaran dibuka.").FontSize(12)
			})
			b := primarySpaceButton(c.Key("open-round"), "Buka putaran", "send").Justify(ui.Center).Disabled(blocked || problem != "")
			if phone {
				b.FillWidth()
			}
			if b.Clicked() {
				closes, _ := refleksiCloses(st.newDate, st.newClock)
				kind, period := st.newKind, a.periodID
				a.runRefleksi(func(s RefleksiHariHAPI) (string, error) {
					_, err := s.OpenReflectionRound(context.Background(), period, api.ReflectionRoundRequest{Kind: kind, ClosesAt: closes})
					return "Putaran refleksi " + kind + " dibuka.", err
				})
			}
		})
	})
}

func refleksiOtherKind(kind string) string {
	if kind == api.ReflectionAwal {
		return api.ReflectionAkhir
	}
	return api.ReflectionAwal
}

func refleksiKindTitle(kind string) string {
	if kind == api.ReflectionAkhir {
		return "Refleksi akhir"
	}
	return "Refleksi awal"
}
