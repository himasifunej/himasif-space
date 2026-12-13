package appui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Pengetahuan HIMASIF in option B (1.1, canvas a1b40b292462): what AIs
// propose waits in a panel beside the page on a desktop, and as a stack of
// cards, one at a time, on a phone (from option C). Each shows what it
// changes against the section on the page now.

// knowledgeSection is the text under "## name" in body, up to the next
// "## " heading; "" when the page has no such section.
func knowledgeSection(body, name string) string {
	lines := strings.Split(body, "\n")
	out := []string{}
	in := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "## ") {
			if in {
				break
			}
			in = strings.EqualFold(strings.TrimSpace(t[3:]), strings.TrimSpace(name))
			continue
		}
		if in {
			out = append(out, line)
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// knowledgeDiffLine is a line of a proposal's difference: kept (0), added
// (+1) or removed (-1).
type knowledgeDiffLine struct {
	text string
	op   int
}

// knowledgeDiff compares two texts line by line (longest common
// subsequence), blank lines left out.
func knowledgeDiff(old, neu string) []knowledgeDiffLine {
	split := func(s string) []string {
		out := []string{}
		for _, l := range strings.Split(s, "\n") {
			if t := strings.TrimSpace(l); t != "" {
				out = append(out, t)
			}
		}
		return out
	}
	a, b := split(old), split(neu)
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	out := []knowledgeDiffLine{}
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			out = append(out, knowledgeDiffLine{a[i], 0})
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			out = append(out, knowledgeDiffLine{a[i], -1})
			i++
		default:
			out = append(out, knowledgeDiffLine{b[j], 1})
			j++
		}
	}
	for ; i < len(a); i++ {
		out = append(out, knowledgeDiffLine{a[i], -1})
	}
	for ; j < len(b); j++ {
		out = append(out, knowledgeDiffLine{b[j], 1})
	}
	return out
}

// knowledgeProposalCard is one proposal: its section, source, the change
// against the page, and Setujui / Tolak.
func (a *App) knowledgeProposalCard(c *ui.Context, p api.KnowledgeProposal, blocked bool) {
	t := c.Theme()
	loc := homeLoc()
	clean := strings.NewReplacer("**", "", "`", "").Replace
	ui.Column(c.Key("kp-"+p.ID.String())).FillWidth().MinWidth(0).Gap(8).Padding(14).Radius(10).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(8, 8).Radius(4).Background(t.Accent).Shrink(0)
			kind := "Bagian baru"
			if p.Replaces {
				kind = "Mengubah bagian"
			}
			muted(c, kind).FontSize(11)
		})
		ui.Text(c, p.Section).Bold().MaxLines(2)
		muted(c, fmt.Sprintf("usulan %s · dari %s · %s", firstNonEmpty(p.Via, "AI"), p.ProposedBy, timeutil.DateClock(p.CreatedAt, loc))).FontSize(11)
		if p.Reason != "" {
			muted(c, "Alasan: "+p.Reason).FontSize(11)
		}
		old := ""
		if p.Replaces {
			old = knowledgeSection(a.knowledge.page.Body, p.Section)
		}
		ui.Column(c.Key("diff")).FillWidth().MinWidth(0).Gap(3).Padding(8).Radius(8).Background(t.Background).Border(1, t.Border).Children(func() {
			for i, l := range knowledgeDiff(old, p.Body) {
				row := ui.Row(c.Key(i)).FillWidth().MinWidth(0).Gap(6).Padding(2, 4).Radius(4).AlignItems(ui.Start)
				mark, color := " ", t.TextMuted
				switch l.op {
				case 1:
					mark, color = "+", t.Success
					row.Background(spaceMix(t.Success, t.Surface, .85))
				case -1:
					mark, color = "−", t.Danger
					row.Background(spaceMix(t.Danger, t.Surface, .88))
				}
				row.Children(func() {
					ui.Text(c, mark).FontSize(12).TextColor(color).Width(10).Shrink(0)
					txt := ui.Text(c, clean(l.text)).FontSize(12).Grow(1).MinWidth(0).Selectable()
					if l.op == 0 {
						txt.TextColor(t.TextMuted)
					}
				})
			}
		})
		ui.Row(c).Wrap().Gap(6).Children(func() {
			if primarySpaceButton(c.Key("accept"), "Setujui", "check").Disabled(blocked).Clicked() {
				a.decideKnowledge(p, true)
			}
			if spaceButton(c.Key("reject"), "Tolak", "close", false).Disabled(blocked).Clicked() {
				a.decideKnowledge(p, false)
			}
		})
	})
}

// knowledgeProposalPanel is the desktop's side panel of proposals.
func (a *App) knowledgeProposalPanel(c *ui.Context, blocked bool) {
	st := &a.knowledge
	ui.Column(c.Key("kp-panel")).FillWidth().MinWidth(0).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("Usulan dari AI (%d)", len(st.proposals))).FontSize(15).Bold().Grow(1)
		})
		muted(c, "Belum berlaku sampai disetujui. Setuju menjadi versi baru di riwayat.").FontSize(12)
		for _, p := range st.proposals {
			a.knowledgeProposalCard(c, p, blocked)
		}
	})
}

// knowledgeProposalStack is the phone's stack: one card in front, the
// count of the rest behind it, and Lewati to look at the next.
func (a *App) knowledgeProposalStack(c *ui.Context, blocked bool) {
	t := c.Theme()
	st := &a.knowledge
	n := len(st.proposals)
	if n == 0 {
		return
	}
	idx := st.stackIndex % n
	ui.Column(c.Key("kp-stack")).FillWidth().MinWidth(0).Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("Usulan dari AI · %d dari %d", idx+1, n)).FontSize(15).Bold().Grow(1).MinWidth(0)
			if n > 1 && spaceButton(c.Key("kp-skip"), "Lewati", "right", false).Clicked() {
				st.stackIndex = (idx + 1) % n
			}
		})
		ui.Column(c).FillWidth().MinWidth(0).Children(func() {
			a.knowledgeProposalCard(c, st.proposals[idx], blocked)
			// The cards behind, as edges under the front one.
			for i := 1; i < min(n, 3); i++ {
				inset := float32(10 * i)
				ui.Box(c.Key(fmt.Sprint("edge", i))).FillWidth().Height(6).Padding(0, inset).Children(func() {
					ui.Box(c).FillWidth().FillHeight().Radius(0).Background(spaceMix(t.Border, t.Surface, .4))
				})
			}
		})
	})
}
