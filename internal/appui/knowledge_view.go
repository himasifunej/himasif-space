package appui

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Pengaturan → Pengetahuan HIMASIF (#112): the organization's knowledge
// page that every board member reads and connected AIs read over MCP. BPH
// and kadiv edit it and decide what AIs propose; every save is a version.
// Pengaturan → Kebutuhan AI: what members asked their AI that Space cannot
// do yet, grouped, for the admin, BPH and kadiv.

// KnowledgeAPI is what the pages ask the server.
type KnowledgeAPI interface {
	Knowledge(context.Context) (api.Knowledge, error)
	SaveKnowledge(context.Context, api.KnowledgeSave) (api.Knowledge, error)
	KnowledgeVersions(context.Context) ([]api.KnowledgeVersion, error)
	KnowledgeVersion(context.Context, int) (api.KnowledgeVersion, error)
	KnowledgeProposals(context.Context) ([]api.KnowledgeProposal, error)
	DecideKnowledgeProposal(context.Context, id.ID, bool, string) (api.KnowledgeProposal, error)
	AINeeds(context.Context, int) (api.AINeeds, error)
}

var _ KnowledgeAPI = (*client.Client)(nil)

type knowledgeUIState struct {
	loaded, loading, busy bool
	err, notice           string
	page                  api.Knowledge
	proposals             []api.KnowledgeProposal
	versions              []api.KnowledgeVersion
	// editing is the editor open on draft, with a summary of the change.
	editing        bool
	draft, summary string
	// shown is an older version opened from the history.
	shown *api.KnowledgeVersion
	// The needs page.
	needs       api.AINeeds
	needsDays   int
	needsLoaded bool
}

func (a *App) knowledgeService() (KnowledgeAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(KnowledgeAPI)
	return s, ok
}

// canReadAINeeds is whether Kebutuhan AI is offered: the admin account,
// and those who edit the knowledge page (BPH and kadiv).
func (a *App) canReadAINeeds() bool {
	return a.user.Kind == api.AccountOrganizationAdmin || a.knowledge.page.CanEdit
}

// runKnowledge runs op (nil to only load), then reloads the page, its
// proposals (for editors) and history.
func (a *App) runKnowledge(op func(KnowledgeAPI) (string, error)) {
	s, ok := a.knowledgeService()
	st := &a.knowledge
	if !ok {
		st.err = "Layanan Pengetahuan belum tersedia."
		return
	}
	if st.loading || st.busy {
		return
	}
	gen := a.gen
	if op != nil {
		st.busy = true
	} else {
		st.loading = true
	}
	st.err, st.notice = "", ""
	a.async(func() func() {
		ctx := context.Background()
		var notice string
		var err error
		if op != nil {
			notice, err = op(s)
		}
		var page api.Knowledge
		var props []api.KnowledgeProposal
		var versions []api.KnowledgeVersion
		if err == nil {
			page, err = s.Knowledge(ctx)
		}
		if err == nil && page.CanEdit {
			props, err = s.KnowledgeProposals(ctx)
		}
		if err == nil {
			versions, err = s.KnowledgeVersions(ctx)
		}
		return func() {
			if gen != a.gen {
				return
			}
			st.loading, st.busy = false, false
			if err != nil {
				st.err = a.failed(err)
				return
			}
			a.conn = connOnline
			st.page, st.proposals, st.versions, st.loaded, st.notice = page, props, versions, true, notice
		}
	})
}

func (a *App) saveKnowledge(body, summary string) {
	st := &a.knowledge
	if strings.TrimSpace(body) == "" {
		st.err = "Isi Pengetahuan tidak boleh kosong."
		return
	}
	req := api.KnowledgeSave{BaseVersion: st.page.Version, Body: body, Summary: strings.TrimSpace(summary)}
	a.runKnowledge(func(s KnowledgeAPI) (string, error) {
		saved, err := s.SaveKnowledge(context.Background(), req)
		if err != nil {
			return "", err
		}
		a.update(func() { st.editing, st.draft, st.summary, st.shown = false, "", "", nil })
		return fmt.Sprintf("Tersimpan sebagai versi %d.", saved.Version), nil
	})
}

func (a *App) decideKnowledge(p api.KnowledgeProposal, accept bool) {
	a.runKnowledge(func(s KnowledgeAPI) (string, error) {
		if _, err := s.DecideKnowledgeProposal(context.Background(), p.ID, accept, ""); err != nil {
			return "", err
		}
		if accept {
			return "Usulan \"" + p.Section + "\" diterima dan masuk ke Pengetahuan.", nil
		}
		return "Usulan \"" + p.Section + "\" ditolak.", nil
	})
}

func (a *App) showKnowledgeVersion(v int) {
	s, ok := a.knowledgeService()
	if !ok {
		return
	}
	st := &a.knowledge
	gen := a.gen
	a.async(func() func() {
		ver, err := s.KnowledgeVersion(context.Background(), v)
		return func() {
			if gen != a.gen {
				return
			}
			if err != nil {
				st.err = a.failed(err)
				return
			}
			st.shown = &ver
		}
	})
}

// knowledgeMarkdown draws the page's Markdown plainly: headings, bullet
// lists (the dot on the first line) and paragraphs; ** and ` marks are
// dropped.
func knowledgeMarkdown(c *ui.Context, body string) {
	clean := strings.NewReplacer("**", "", "`", "").Replace
	para := []string{}
	flush := func() {
		if len(para) > 0 {
			ui.Text(c, clean(strings.Join(para, " "))).FontSize(14).Selectable()
			para = para[:0]
		}
	}
	for i, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		c := c.Key(fmt.Sprint("l", i))
		switch {
		case t == "":
			flush()
		case strings.HasPrefix(t, "# "):
			flush()
			ui.Text(c, clean(t[2:])).FontSize(22).Bold()
		case strings.HasPrefix(t, "## "):
			flush()
			ui.Text(c, clean(t[3:])).FontSize(17).Bold().Padding(10, 0, 0, 0)
		case strings.HasPrefix(t, "### "):
			flush()
			ui.Text(c, clean(t[4:])).FontSize(15).Bold()
		case strings.HasPrefix(t, "- "), strings.HasPrefix(t, "* "):
			flush()
			indent := float32(len(line)-len(strings.TrimLeft(line, " "))) * 6
			ui.Row(c).FillWidth().MinWidth(0).Gap(8).Padding(0, 0, 0, indent).AlignItems(ui.Start).Children(func() {
				ui.Text(c, "•").FontSize(14).Shrink(0)
				ui.Text(c, clean(t[2:])).FontSize(14).Grow(1).MinWidth(0).Selectable()
			})
		case t == "---":
			flush()
		default:
			para = append(para, t)
		}
	}
	flush()
}

func knowledgeAuthor(v api.KnowledgeVersion) string {
	if v.Author == "" {
		return "Space"
	}
	return v.Author
}

func (a *App) knowledgeSettings(c *ui.Context) {
	st := &a.knowledge
	if !st.loaded && !st.loading && st.err == "" {
		a.runKnowledge(nil)
	}
	t := c.Theme()
	loc := homeLoc()
	settingsBody(c, "Pengetahuan HIMASIF", "Yang perlu diketahui pengurus, dan AI yang tersambung ke Space, tentang HIMASIF dan cara kerja di Space. BPH dan kadiv menyuntingnya; AI hanya boleh mengusulkan.", func() {
		if st.err != "" {
			pageNotice(c, "alert", "Belum berhasil", st.err)
		}
		if st.notice != "" {
			pageNotice(c, "check", "Selesai", st.notice)
		}
		if !st.loaded {
			muted(c, "Memuat…")
			return
		}
		blocked := st.busy || a.conn != connOnline
		page := st.page
		if page.CanEdit && len(st.proposals) > 0 {
			pageSection(c, fmt.Sprintf("Usulan dari AI (%d)", len(st.proposals)), "Usulan perubahan dari AI pengurus. Belum berlaku sampai kamu menerimanya.", func() {
				for _, p := range st.proposals {
					ui.Column(c.Key(p.ID.String())).FillWidth().MinWidth(0).Gap(6).Padding(10, 0).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
						kind := "bagian baru"
						if p.Replaces {
							kind = "mengganti bagian"
						}
						ui.Text(c, p.Section).Bold().MaxLines(2)
						muted(c, fmt.Sprintf("%s · dari %s lewat %s · %s", kind, p.ProposedBy, p.Via, timeutil.DateClock(p.CreatedAt, loc))).FontSize(12)
						if p.Reason != "" {
							muted(c, "Alasan: "+p.Reason).FontSize(12)
						}
						ui.Column(c).FillWidth().MinWidth(0).Padding(10).Radius(8).Background(t.Background).Border(1, t.Border).Children(func() {
							knowledgeMarkdown(c, p.Body)
						})
						ui.Row(c).Wrap().Gap(6).Children(func() {
							if primarySpaceButton(c.Key("accept"), "Terima", "check").Disabled(blocked).Clicked() {
								a.decideKnowledge(p, true)
							}
							if spaceButton(c.Key("reject"), "Tolak", "close", false).Disabled(blocked).Clicked() {
								a.decideKnowledge(p, false)
							}
						})
					})
				}
			})
		}
		if st.editing {
			pageSection(c, "Sunting Pengetahuan", "Markdown: # judul, ## bagian (AI mengusulkan per bagian), - daftar. Tandai yang belum pasti dengan (perlu verifikasi).", func() {
				ui.TextArea(c.Key("knowledge-draft"), &st.draft).Label("Isi Pengetahuan HIMASIF").FillWidth().Height(460)
				ui.Field(c, "Ringkasan perubahan", func() {
					ui.TextInput(c.Key("knowledge-summary"), &st.summary).Placeholder("mis. Pengurus 2026/2027").Disabled(blocked)
				})
				ui.Row(c).Wrap().Gap(6).Children(func() {
					if primarySpaceButton(c.Key("save"), "Simpan versi baru", "check").Disabled(blocked).Clicked() {
						a.saveKnowledge(st.draft, st.summary)
					}
					if spaceButton(c.Key("cancel"), "Batal", "", false).Disabled(st.busy).Clicked() {
						st.editing, st.draft, st.summary = false, "", ""
					}
				})
			})
		} else {
			ui.Column(c.Key("knowledge-page")).FillWidth().MinWidth(0).Padding(20).Gap(10).Radius(11).Background(t.Surface).Border(1, t.Border).Children(func() {
				ui.Row(c).FillWidth().MinWidth(0).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
					by := page.UpdatedBy
					if by == "" {
						by = "Space"
					}
					muted(c, fmt.Sprintf("Versi %d · %s · %s", page.Version, by, timeutil.DateClock(page.UpdatedAt, loc))).FontSize(12).Grow(1).MinWidth(0)
					if page.CanEdit && spaceButton(c.Key("edit"), "Sunting", "edit", false).Disabled(blocked).Clicked() {
						st.editing, st.draft, st.summary = true, page.Body, ""
					}
				})
				knowledgeMarkdown(c, page.Body)
			})
		}
		pageSection(c, "Riwayat versi", "Setiap simpanan dan usulan yang diterima menjadi versi baru. Tidak ada yang dihapus.", func() {
			for i, v := range st.versions {
				if i == 20 {
					muted(c, fmt.Sprintf("%d versi lebih lama tidak ditampilkan.", len(st.versions)-20)).FontSize(12)
					break
				}
				ui.Row(c.Key(fmt.Sprint("v", v.Version))).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(10).Padding(6, 0).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						title := fmt.Sprintf("Versi %d", v.Version)
						if v.Summary != "" {
							title += " · " + v.Summary
						}
						ui.Text(c, title).MaxLines(2)
						muted(c, knowledgeAuthor(v)+" · "+timeutil.DateClock(v.CreatedAt, loc)).FontSize(12)
					})
					if v.Version != page.Version && spaceButton(c.Key("show"), "Lihat", "eye", st.shown != nil && st.shown.Version == v.Version).Clicked() {
						a.showKnowledgeVersion(v.Version)
					}
				})
			}
			if sh := st.shown; sh != nil {
				ui.Column(c.Key("shown")).FillWidth().MinWidth(0).Gap(8).Padding(12).Radius(8).Background(t.Background).Border(1, t.Border).Children(func() {
					ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprintf("Versi %d", sh.Version)).Bold().Grow(1)
						if page.CanEdit && spaceButton(c.Key("restore"), "Pulihkan versi ini", "refresh", false).Disabled(blocked).Clicked() {
							a.saveKnowledge(sh.Body, fmt.Sprintf("Memulihkan versi %d", sh.Version))
						}
						if spaceButton(c.Key("close"), "Tutup", "close", false).Clicked() {
							st.shown = nil
						}
					})
					if st.shown != nil {
						knowledgeMarkdown(c, sh.Body)
					}
				})
			}
		})
	})
}

var needKindLabels = map[string]string{"request": "diminta anggota", "unknown_tool": "alat tidak dikenal", "tool_failed": "alat gagal"}

func (a *App) loadAINeeds(days int) {
	s, ok := a.knowledgeService()
	st := &a.knowledge
	if !ok || st.loading {
		return
	}
	gen := a.gen
	st.needsDays, st.loading, st.err = days, true, ""
	a.async(func() func() {
		needs, err := s.AINeeds(context.Background(), days)
		return func() {
			if gen != a.gen {
				return
			}
			st.loading = false
			if err != nil {
				st.err = a.failed(err)
				return
			}
			st.needs, st.needsLoaded = needs, true
		}
	})
}

func (a *App) aiNeedsSettings(c *ui.Context) {
	st := &a.knowledge
	if !st.needsLoaded && !st.loading && st.err == "" {
		a.loadAINeeds(7)
	}
	t := c.Theme()
	loc := homeLoc()
	settingsBody(c, "Kebutuhan AI", "Yang diminta anggota lewat AI-nya tetapi belum bisa dilakukan Space, dan alat yang gagal dipanggil AI. Dikelompokkan per pola, tanpa nama. Ringkasannya dikirim tiap Senin 07.00 WIB ke email admin.", func() {
		if st.err != "" {
			pageNotice(c, "alert", "Belum berhasil", st.err)
		}
		ui.Row(c).Wrap().Gap(6).Children(func() {
			for _, d := range []int{7, 30, 90} {
				if spaceButton(c.Key(fmt.Sprint("d", d)), fmt.Sprintf("%d hari", d), "calendar", st.needsDays == d).Disabled(st.loading).Clicked() {
					a.loadAINeeds(d)
				}
			}
		})
		if !st.needsLoaded {
			muted(c, "Memuat…")
			return
		}
		if len(st.needs.Groups) == 0 {
			pageEmpty(c, "spark", "Belum ada kebutuhan", "Belum ada yang dicatat AI pada rentang ini.")
			return
		}
		pageSection(c, fmt.Sprintf("%d pola", len(st.needs.Groups)), "Urut dari yang diminta paling banyak orang.", func() {
			for i, g := range st.needs.Groups {
				ui.Column(c.Key(fmt.Sprint("g", i))).FillWidth().MinWidth(0).Gap(4).Padding(8, 0).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Row(c).FillWidth().MinWidth(0).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, g.Pattern).Bold().Grow(1).MinWidth(0).MaxLines(2)
						muted(c, needKindLabels[g.Kind]).FontSize(12)
					})
					muted(c, fmt.Sprintf("%d orang · %d kali · terakhir %s", g.People, g.Count, timeutil.DateClock(g.LastAt, loc))).FontSize(12)
					for j, ex := range g.Examples {
						ui.Text(c.Key(fmt.Sprint("e", j)), "“"+ex+"”").FontSize(13).MaxLines(3).Selectable()
					}
				})
			}
		})
	})
}
