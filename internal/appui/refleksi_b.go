package appui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Refleksi (#116, canvas option B): the form one question at a time under
// a "Yang membaca jawabanmu" box, and the Kaderisasi recap per division.
// Data and rules are 114's (refleksiUIState, the reflection APIs).

// refleksiReadersBox says who reads the answers, before anything is typed.
func refleksiReadersBox(c *ui.Context, closes string) {
	t := c.Theme()
	ui.Column(c.Key("readers")).FillWidth().MinWidth(0).MaxWidth(620).Padding(16).Gap(10).Radius(11).Background(accentSoft(t)).Border(1, t.Border).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, spaceIcon("eye")).Size(15, 15).TextColor(t.Text)
			ui.Text(c, "Yang membaca jawabanmu").Bold()
		})
		ui.Row(c).Wrap().Gap(6).Children(func() {
			for _, r := range []struct{ icon, label string }{{"users", "Divisi Kaderisasi"}, {"user", "Kadiv divisimu"}, {"globe", "BPH"}} {
				ui.Row(c.Key(r.label)).Height(30).Padding(0, 12).Gap(6).Radius(15).Background(t.Surface).Border(1, t.Border).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, spaceIcon(r.icon)).Size(13, 13).TextColor(t.TextMuted)
					ui.Text(c, r.label).FontSize(13)
				})
			}
		})
		line := "Tidak anonim. Tidak terbaca oleh anggota divisi lain dan admin organisasi."
		if closes != "" {
			line += " Jawaban bisa diubah sampai putaran ditutup " + closes + "."
		}
		muted(c, line).FontSize(12)
	})
}

// refleksiStep is the question a round's form shows.
func (st *refleksiUIState) refleksiStep(round id.ID, n int) int {
	if st.step == nil {
		st.step = map[id.ID]int{}
	}
	i := st.step[round]
	if i < 0 || i >= n {
		i = 0
	}
	return i
}

// refleksiStepper is an open round's form: one question, progress, then
// Berikutnya, and Kirim on the last.
func (a *App) refleksiStepper(c *ui.Context, rd api.ReflectionRound, mine map[string]string, blocked bool) {
	st := &a.refleksi
	t := c.Theme()
	n := len(rd.Questions)
	if n == 0 {
		muted(c, "Putaran ini belum punya pertanyaan.")
		return
	}
	i := st.refleksiStep(rd.ID, n)
	q := rd.Questions[i]
	ui.Column(c.Key("stepper")).FillWidth().MinWidth(0).MaxWidth(620).Gap(14).Children(func() {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			muted(c, fmt.Sprintf("Pertanyaan %d dari %d", i+1, n)).FontSize(13)
			ui.Row(c).FillWidth().Height(5).Radius(3).Background(t.Border).Children(func() {
				ui.Box(c).WidthPercent(float32(i+1) / float32(n) * 100).Height(5).Radius(3).Background(t.Accent)
			})
		})
		ui.Text(c.Key("q"+q.ID), q.Text).FontSize(20).Bold()
		v := st.answer(rd.ID, q.ID, mine[q.ID])
		ui.TextAreaBase(c.Key("a"+q.ID), v).Lines(4, 14).Label(q.Text).Placeholder("Tulis dengan kata-katamu sendiri").FillWidth().MinWidth(0).
			Padding(12).Radius(10).Border(1, t.Border).Background(t.Surface).Disabled(blocked)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if i > 0 {
				if spaceButton(c.Key("prev"), "Kembali", "left", false).Clicked() {
					st.step[rd.ID] = i - 1
				}
			}
			ui.Box(c).Grow(1)
			if answered := refleksiAnswered(st, rd, mine); answered > 0 {
				muted(c, fmt.Sprintf("%d dari %d terjawab", answered, n)).FontSize(12)
			}
			if i < n-1 {
				if primarySpaceButton(c.Key("next"), "Berikutnya", "right").Clicked() {
					st.step[rd.ID] = i + 1
				}
				return
			}
			label := "Kirim refleksi"
			if rd.Mine != nil {
				label = "Simpan perubahan"
			}
			if primarySpaceButton(c.Key("send"), label, "check").Disabled(blocked).Clicked() {
				a.submitRefleksi(rd)
			}
		})
	})
}

func refleksiAnswered(st *refleksiUIState, rd api.ReflectionRound, mine map[string]string) int {
	n := 0
	for _, q := range rd.Questions {
		if strings.TrimSpace(*st.answer(rd.ID, q.ID, mine[q.ID])) != "" {
			n++
		}
	}
	return n
}

// refleksiDivision is one division's line of the recap.
type refleksiDivision struct {
	Name           string
	Done, Pending  []api.ReflectionRecapEntry
	Submitted, All int
}

// refleksiByDivision groups a recap by division: a member of two divisions
// counts in both. Divisions with someone missing come first, then by name.
func refleksiByDivision(rc api.ReflectionRecap) []refleksiDivision {
	by := map[string]*refleksiDivision{}
	for _, e := range rc.People {
		divs := e.Divisions
		if len(divs) == 0 {
			divs = []string{"Tanpa divisi"}
		}
		for _, d := range divs {
			g := by[d]
			if g == nil {
				g = &refleksiDivision{Name: d}
				by[d] = g
			}
			g.All++
			if e.SubmittedAt != nil {
				g.Submitted++
				g.Done = append(g.Done, e)
			} else {
				g.Pending = append(g.Pending, e)
			}
		}
	}
	out := make([]refleksiDivision, 0, len(by))
	for _, g := range by {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		mi, mj := out[i].Submitted < out[i].All, out[j].Submitted < out[j].All
		if mi != mj {
			return mi
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// refleksiRecapView is the recap of a round: the total, a card per
// division, and the people of the chosen one.
func (a *App) refleksiRecapView(c *ui.Context, rd api.ReflectionRound, rc api.ReflectionRecap) {
	st := &a.refleksi
	t := c.Theme()
	w, _ := viewSize(c)
	cols := 3
	switch {
	case w < 700:
		cols = 1
	case w < 1100:
		cols = 2
	}
	ui.Column(c.Key("recap")).FillWidth().MinWidth(0).Gap(12).Children(func() {
		ui.Row(c).FillWidth().Wrap().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.End).Children(func() {
				ui.Text(c, fmt.Sprint(rc.Submitted)).FontSize(30).Bold()
				muted(c, fmt.Sprintf("dari %d pengurus sudah mengisi", rc.Total)).FontSize(13)
			})
			if rc.Total > 0 {
				ui.Row(c).Grow(1).MinWidth(120).Height(6).Radius(3).Background(t.Border).Children(func() {
					ui.Box(c).WidthPercent(float32(rc.Submitted) / float32(rc.Total) * 100).Height(6).Radius(3).Background(t.Accent)
				})
			}
		})
		muted(c, "Pengingat otomatis ke yang belum: saat putaran dibuka dan sehari sebelum ditutup ("+reflectionWhen(rd.ClosesAt)+").").FontSize(12)
		groups := refleksiByDivision(rc)
		if st.recapDivision == nil {
			st.recapDivision = map[id.ID]string{}
		}
		chosen := st.recapDivision[rd.ID]
		for r := 0; r < len(groups); r += cols {
			ui.Row(c.Key(fmt.Sprint("r", r))).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
				for k := r; k < r+cols; k++ {
					if k >= len(groups) {
						ui.Box(c.Key(fmt.Sprint("pad", k))).Grow(1).Basis(0)
						continue
					}
					g := groups[k]
					b := ui.ButtonBase(c.Key("div-" + g.Name)).Label(g.Name).Grow(1).Basis(0).MinWidth(0).Column().Gap(10).Padding(16).Radius(11).Background(t.Surface).AlignItems(ui.Stretch)
					if chosen == g.Name {
						b.Border(1, t.Accent)
					} else {
						b.Border(1, t.Border)
					}
					b.Children(func() {
						ui.Row(c).FillWidth().Children(func() {
							ui.Text(c, g.Name).Bold().Grow(1).MinWidth(0).MaxLines(1)
							ui.Text(c, fmt.Sprintf("%d/%d", g.Submitted, g.All)).Font(FontMono).FontSize(13)
						})
						ui.Row(c).FillWidth().Height(5).Radius(3).Background(t.Border).Children(func() {
							if g.All > 0 {
								ui.Box(c).WidthPercent(float32(g.Submitted) / float32(g.All) * 100).Height(5).Radius(3).Background(t.Accent)
							}
						})
						if n := len(g.Pending); n > 0 {
							muted(c, fmt.Sprintf("%d belum", n)).FontSize(12)
						} else {
							muted(c, "Lengkap").FontSize(12)
						}
					})
					if b.Clicked() {
						if chosen == g.Name {
							st.recapDivision[rd.ID] = ""
						} else {
							st.recapDivision[rd.ID] = g.Name
						}
					}
				}
			})
		}
		for _, g := range groups {
			if g.Name != chosen {
				continue
			}
			ui.Column(c.Key("people")).FillWidth().MinWidth(0).Padding(16).Gap(10).Radius(11).Background(t.Surface).Border(1, t.Border).Children(func() {
				ui.Text(c, fmt.Sprintf("%s · %d dari %d", g.Name, g.Submitted, g.All)).Bold()
				refleksiPeople(c, "SUDAH", g.Done, t.Success)
				refleksiPeople(c, "BELUM", g.Pending, t.TextMuted)
			})
		}
	})
}

func refleksiPeople(c *ui.Context, label string, people []api.ReflectionRecapEntry, color ui.Color) {
	if len(people) == 0 {
		return
	}
	t := c.Theme()
	muted(c.Key(label), label).FontSize(11).FontWeight(600)
	ui.Row(c.Key(label + "-list")).FillWidth().Wrap().Gap(6).Children(func() {
		for _, e := range people {
			tip := ""
			if e.SubmittedAt != nil {
				tip = " · " + reflectionWhen(*e.SubmittedAt)
			}
			ui.Row(c.Key(e.Person.ID.String())).Height(26).Padding(0, 9).Radius(6).Border(1, t.Border).AlignItems(ui.Center).Children(func() {
				ui.Text(c, e.Person.DisplayName+tip).FontSize(12).TextColor(color).MaxLines(1)
			})
		}
	})
}
