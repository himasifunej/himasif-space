package appui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// medhumStageCounts counts the contents in each stage; Terposting counts
// this month's only, as the counters do.
func (a *App) medhumStageCounts(c *ui.Context) (counts [5]int, total int) {
	loc := a.medhumZone()
	now := c.Now().In(loc)
	for _, item := range a.medhum.items {
		s, _ := a.medhumStageOf(item)
		if s == medhumPosted {
			if p := item.PublishedAt.In(loc); p.Year() != now.Year() || p.Month() != now.Month() {
				continue
			}
		}
		counts[s]++
		total++
	}
	return counts, total
}

// medhumStageShort are the stages' names on a phone's chips, short
// enough for half its width; the chips' labels keep the whole names.
var medhumStageShort = [...]string{"Konsep", "Desain", "Tinjauan bukti", "Siap posting", "Terposting"}

// medhumFlow is Konten's counters on a phone (#108, option B): one bar
// across the five stages, and under it the stages as chips that filter
// the list, with A's chips.
func (a *App) medhumFlow(c *ui.Context) {
	t := c.Theme()
	counts, total := a.medhumStageCounts(c)
	ui.Column(c.Key("medhum-flow")).FillWidth().Padding(14).Gap(12).Radius(14).Background(t.Surface).Border(1, t.Border).Label("Alur konten").Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Alur konten").FontSize(14).Bold().Grow(1)
			if a.medhum.loaded {
				muted(c, fmt.Sprintf("%d konten", total))
			}
		})
		bar := ui.Row(c.Key("medhum-flow-bar")).FillWidth().Height(10).Radius(5).Gap(2).Clip().Background(t.SurfaceHover)
		bar.Children(func() {
			if !a.medhum.loaded {
				ui.Box(c.Key("sk")).Grow(1).FillHeight().Background(skeletonColor(t)).Opacity(skeletonOpacity(c, 0))
				return
			}
			if total == 0 {
				return
			}
			for s := medhumConcept; s <= medhumPosted; s++ {
				if counts[s] > 0 {
					ui.Box(c.Key(int(s))).Grow(float32(counts[s])).Basis(0).FillHeight().Background(medhumStageColor(t, s))
				}
			}
		})
		ui.Grid(c.Key("medhum-flow-legend")).FillWidth().Columns(2).Gap(6).Children(func() {
			for s := medhumConcept; s <= medhumPosted; s++ {
				on := a.medhum.stageOn && a.medhum.stage == s
				b := ui.ButtonBase(c.Key(int(s))).Label(fmt.Sprintf("%s · %d", medhumStageNames[s], counts[s])).Row().Gap(8).AlignItems(ui.Center).MinHeight(36).Padding(0, 10).Radius(18).MinWidth(0).Border(1, t.Border).TextColor(t.TextMuted).Transition(motionState)
				if on {
					b.Background(accentSoft(t)).BorderColor(t.Accent).TextColor(t.Text)
				}
				b.FocusRing(b.FocusVisible()).Children(func() {
					ui.Box(c).Size(8, 8).Radius(4).Shrink(0).Background(medhumStageColor(t, s))
					ui.Text(c, medhumStageShort[s]).FontSize(12).MaxLines(1).Grow(1).MinWidth(0)
					// A skeleton, never 0, before the contents come.
					if a.medhum.loaded {
						ui.Text(c, fmt.Sprint(counts[s])).FontSize(12).FontWeight(650).FontFeatures("tnum").TextColor(t.Text)
					} else {
						skeletonNumber(c, "n", 12)
					}
				})
				if b.Clicked() {
					if on {
						a.medhum.stageOn = false
					} else {
						a.medhum.stageOn, a.medhum.stage, a.medhum.tab = true, s, medhumTabList
					}
				}
			}
		})
	})
}
