package appui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Refleksi periode (#114, form and recap redrawn in #116) and the data
// side of List hari-H. Refleksi: the form of open rounds, opening a round
// and the recap for Kaderisasi/BPH, reading for those who may. Hari-H: a
// division's lists, checked together from a phone, a check without
// connection queued; they show inside their notes and in hari-H mode
// (harih_note.go, harih_mode.go), no longer on a page of their own (#121).

const (
	PathRefleksi = "/refleksi"
	PathHariH    = "/hari-h"
)

// RefleksiHariHAPI is what the two pages ask the server.
type RefleksiHariHAPI interface {
	Reflections(context.Context, id.ID) (api.ReflectionOverview, error)
	OpenReflectionRound(context.Context, id.ID, api.ReflectionRoundRequest) (api.ReflectionRound, error)
	UpdateReflectionRound(context.Context, id.ID, api.ReflectionRoundUpdate) (api.ReflectionRound, error)
	SubmitReflection(context.Context, id.ID, api.ReflectionSubmit) (api.Reflection, error)
	ReflectionRecap(context.Context, id.ID) (api.ReflectionRecap, error)
	RoundReflections(context.Context, id.ID) ([]api.Reflection, error)
	HariHLists(context.Context, id.ID, id.ID) ([]api.HariHList, error)
	CreateHariH(context.Context, id.ID, id.ID, api.HariHListRequest) (api.HariHList, error)
	HariH(context.Context, id.ID) (api.HariHList, error)
	AddHariHItems(context.Context, id.ID, []api.HariHItemRequest) (api.HariHList, error)
	CheckHariHItem(context.Context, id.ID, bool) (api.HariHList, error)
	DeleteHariHItem(context.Context, id.ID) (api.HariHList, error)
}

var _ RefleksiHariHAPI = (*client.Client)(nil)

type refleksiUIState struct {
	loading, busy, loaded bool
	err, notice           string
	period                id.ID
	ov                    api.ReflectionOverview
	answers               map[string]*string
	recap                 map[id.ID]*api.ReflectionRecap
	read                  map[id.ID][]api.Reflection
	newKind               string
	newDays               int
	// step is the question each open round's form shows (#116).
	step map[id.ID]int
	// recapDivision is the division opened in each round's recap.
	recapDivision map[id.ID]string
}

type harihUIState struct {
	loading, busy, loaded bool
	err, notice           string
	period, division      id.ID
	lists                 []api.HariHList
	open                  *api.HariHList
	// pending are checks queued offline, by item.
	pending map[id.ID]bool
}

func (a *App) refleksiService() (RefleksiHariHAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(RefleksiHariHAPI)
	return s, ok
}

// ---- Refleksi ----

func (a *App) runRefleksi(op func(RefleksiHariHAPI) (string, error)) {
	s, ok := a.refleksiService()
	st := &a.refleksi
	if !ok {
		st.err = "Layanan refleksi belum tersedia."
		return
	}
	if st.loading || st.busy {
		return
	}
	period := a.periodID
	gen := a.gen
	if op != nil {
		st.busy = true
	} else {
		st.loading = true
	}
	st.err, st.notice = "", ""
	a.async(func() func() {
		var notice string
		var err error
		if op != nil {
			notice, err = op(s)
		}
		var ov api.ReflectionOverview
		if err == nil {
			ov, err = s.Reflections(context.Background(), period)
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
			st.ov, st.loaded, st.period, st.notice = ov, true, period, notice
		}
	})
}

func (st *refleksiUIState) answer(round id.ID, q string, initial string) *string {
	if st.answers == nil {
		st.answers = map[string]*string{}
	}
	k := round.String() + "/" + q
	if v, ok := st.answers[k]; ok {
		return v
	}
	v := initial
	st.answers[k] = &v
	return &v
}

func reflectionWhen(t time.Time) string { return timeutil.DateClock(t, homeLoc()) }

func (a *App) refleksiView(c *ui.Context) {
	st := &a.refleksi
	if a.periodID != id.Nil && (st.period != a.periodID || !st.loaded) && !st.loading && st.err == "" {
		st.answers, st.recap, st.read = nil, nil, nil
		a.runRefleksi(nil)
	}
	t := c.Theme()
	pageBody(c, "Refleksi periode", func() {
		if a.isAdmin() {
			pageNotice(c, "lock", "Bukan untuk akun admin", "Refleksi diisi dan dibaca pengurus dengan akun pribadi. Atur divisi Kaderisasi lewat Organisasi bila slug divisinya berbeda.")
			return
		}
		if st.err != "" {
			pageNotice(c, "alert", "Belum berhasil", st.err)
		}
		if st.notice != "" {
			pageNotice(c, "check", "Tersimpan", st.notice)
		}
		if !st.loaded {
			muted(c, "Memuat…")
			return
		}
		closes := ""
		for _, rd := range st.ov.Rounds {
			if rd.Open {
				closes = reflectionWhen(rd.ClosesAt)
				break
			}
		}
		refleksiReadersBox(c, closes)
		muted(c.Key("notice"), st.ov.Notice).FontSize(12).MaxWidth(620)
		blocked := st.busy || a.conn != connOnline
		if len(st.ov.Rounds) == 0 {
			pageEmpty(c, "note", "Belum ada putaran refleksi", "Divisi Kaderisasi atau BPH membuka putaran awal (setelah mankep dibagikan) dan akhir periode.")
		}
		for _, rd := range st.ov.Rounds {
			rd := rd
			state := "ditutup " + reflectionWhen(rd.ClosesAt)
			if rd.Open {
				state = "terbuka sampai " + reflectionWhen(rd.ClosesAt)
			} else if time.Now().Before(rd.OpensAt) {
				state = "dibuka " + reflectionWhen(rd.OpensAt)
			}
			if st.ov.CanRead && rd.Expected > 0 {
				state += fmt.Sprintf(" · %d dari %d sudah mengisi", rd.Submitted, rd.Expected)
			}
			pageSection(c.Key(rd.ID.String()), rd.Title, state, func() {
				mine := map[string]string{}
				if rd.Mine != nil {
					for _, an := range rd.Mine.Answers {
						mine[an.QuestionID] = an.Text
					}
				}
				if rd.Open {
					a.refleksiStepper(c, rd, mine, blocked)
				}
				for _, q := range rd.Questions {
					if rd.Open {
						break
					}
					ui.Text(c.Key("q"+q.ID), q.Text).Bold()
					if s := mine[q.ID]; s != "" {
						ui.Text(c.Key("m"+q.ID), s).Selectable()
					} else {
						muted(c, "Tidak dijawab.")
					}
				}
				ui.Row(c).Wrap().Gap(6).Children(func() {
					if st.ov.CanRead {
						if spaceButton(c.Key("recap"), "Rekap sudah/belum", "users", st.recap[rd.ID] != nil).Disabled(blocked).Clicked() {
							a.loadRefleksiRecap(rd.ID)
						}
						if spaceButton(c.Key("read"), "Baca refleksi", "eye", st.read[rd.ID] != nil).Disabled(blocked).Clicked() {
							a.loadRoundReflections(rd.ID)
						}
					}
					if st.ov.CanManage && rd.Open {
						if spaceButton(c.Key("extend"), "Perpanjang 3 hari", "calendar", false).Disabled(blocked).Clicked() {
							later := rd.ClosesAt.Add(72 * time.Hour)
							a.runRefleksi(func(s RefleksiHariHAPI) (string, error) {
								_, err := s.UpdateReflectionRound(context.Background(), rd.ID, api.ReflectionRoundUpdate{ClosesAt: &later})
								return "Tenggat diperpanjang.", err
							})
						}
						if spaceButton(c.Key("close"), "Tutup sekarang", "close", false).Disabled(blocked).Clicked() {
							a.runRefleksi(func(s RefleksiHariHAPI) (string, error) {
								_, err := s.UpdateReflectionRound(context.Background(), rd.ID, api.ReflectionRoundUpdate{CloseNow: true})
								return "Putaran ditutup.", err
							})
						}
					}
				})
				if rc := st.recap[rd.ID]; rc != nil {
					a.refleksiRecapView(c, rd, *rc)
				}
				if list, ok := st.read[rd.ID]; ok {
					if len(list) == 0 {
						muted(c, "Belum ada refleksi yang bisa kamu baca.")
					}
					qtext := map[string]string{}
					for _, q := range rd.Questions {
						qtext[q.ID] = q.Text
					}
					for _, f := range list {
						ui.Column(c.Key("f"+f.ID.String())).FillWidth().Gap(4).Padding(10).Radius(8).Border(1, t.Border).Children(func() {
							ui.Text(c, f.Author.DisplayName+" · "+strings.Join(f.Divisions, ", ")).Bold()
							for _, an := range f.Answers {
								muted(c, qtext[an.QuestionID]).FontSize(12)
								ui.Text(c.Key(an.QuestionID), an.Text).Selectable()
							}
						})
					}
				}
			})
		}
		if st.ov.CanManage {
			pageSection(c, "Buka putaran", "Kaderisasi atau BPH membuka putaran awal (setelah mankep dibagikan) atau akhir periode. Anggota yang belum mengisi diingatkan saat dibuka dan sehari sebelum tenggat.", func() {
				if st.newKind == "" {
					st.newKind, st.newDays = api.ReflectionAwal, 7
				}
				ui.Row(c).Wrap().Gap(6).Children(func() {
					for _, k := range []string{api.ReflectionAwal, api.ReflectionAkhir} {
						if spaceButton(c.Key("kind"+k), "Refleksi "+k, "note", st.newKind == k).Disabled(blocked).Clicked() {
							st.newKind = k
						}
					}
				})
				ui.Row(c).Wrap().Gap(6).Children(func() {
					for _, d := range []int{3, 7, 14} {
						if spaceButton(c.Key(fmt.Sprint("days", d)), fmt.Sprintf("Tenggat %d hari", d), "calendar", st.newDays == d).Disabled(blocked).Clicked() {
							st.newDays = d
						}
					}
				})
				if primarySpaceButton(c.Key("open-round"), "Buka putaran", "send").Disabled(blocked).Clicked() {
					kind, closes, period := st.newKind, time.Now().Add(time.Duration(st.newDays)*24*time.Hour), a.periodID
					a.runRefleksi(func(s RefleksiHariHAPI) (string, error) {
						_, err := s.OpenReflectionRound(context.Background(), period, api.ReflectionRoundRequest{Kind: kind, ClosesAt: closes})
						return "Putaran refleksi " + kind + " dibuka.", err
					})
				}
			})
		}
	})
}

func (a *App) submitRefleksi(rd api.ReflectionRound) {
	st := &a.refleksi
	req := api.ReflectionSubmit{}
	for _, q := range rd.Questions {
		if v := st.answer(rd.ID, q.ID, ""); strings.TrimSpace(*v) != "" {
			req.Answers = append(req.Answers, api.ReflectionAnswer{QuestionID: q.ID, Text: *v})
		}
	}
	if len(req.Answers) == 0 {
		st.err = "Isi setidaknya satu jawaban."
		return
	}
	a.runRefleksi(func(s RefleksiHariHAPI) (string, error) {
		_, err := s.SubmitReflection(context.Background(), rd.ID, req)
		return "Refleksimu tersimpan. Kamu masih bisa mengubahnya sampai tenggat.", err
	})
}

func (a *App) loadRefleksiRecap(rid id.ID) {
	st := &a.refleksi
	if st.recap[rid] != nil {
		delete(st.recap, rid)
		return
	}
	a.runRefleksi(func(s RefleksiHariHAPI) (string, error) {
		rc, err := s.ReflectionRecap(context.Background(), rid)
		if err == nil {
			a.update(func() {
				if st.recap == nil {
					st.recap = map[id.ID]*api.ReflectionRecap{}
				}
				st.recap[rid] = &rc
			})
		}
		return "", err
	})
}

func (a *App) loadRoundReflections(rid id.ID) {
	st := &a.refleksi
	if _, ok := st.read[rid]; ok {
		delete(st.read, rid)
		return
	}
	a.runRefleksi(func(s RefleksiHariHAPI) (string, error) {
		list, err := s.RoundReflections(context.Background(), rid)
		if err == nil {
			a.update(func() {
				if st.read == nil {
					st.read = map[id.ID][]api.Reflection{}
				}
				st.read[rid] = list
			})
		}
		return "", err
	})
}

// ---- Hari-H ----

type harihDivision struct {
	period id.ID
	div    api.Division
}

// harihDivisions are the divisions the member belongs to in the period.
func (a *App) harihDivisions() []harihDivision {
	out := []harihDivision{}
	for _, sp := range a.access.spaces {
		if sp.Kind != api.SpaceDivision || sp.Access != api.AccessMember || sp.PeriodID != a.periodID || len(sp.Divisions) != 1 {
			continue
		}
		out = append(out, harihDivision{period: sp.PeriodID, div: sp.Divisions[0]})
	}
	return out
}

func (a *App) runHariH(op func(RefleksiHariHAPI) (string, error)) {
	s, ok := a.refleksiService()
	st := &a.harih
	if !ok {
		st.err = "Layanan list hari-H belum tersedia."
		return
	}
	if st.loading || st.busy || st.division == id.Nil {
		return
	}
	period, div, gen := st.period, st.division, a.gen
	var open id.ID
	if st.open != nil {
		open = st.open.ID
	}
	if op != nil {
		st.busy = true
	} else {
		st.loading = true
	}
	st.err, st.notice = "", ""
	a.async(func() func() {
		var notice string
		var err error
		if op != nil {
			notice, err = op(s)
		}
		var lists []api.HariHList
		var detail api.HariHList
		if err == nil {
			lists, err = s.HariHLists(context.Background(), period, div)
		}
		if err == nil && open != id.Nil {
			detail, err = s.HariH(context.Background(), open)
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
			st.lists, st.loaded, st.notice = lists, true, notice
			if open != id.Nil && st.open != nil && st.open.ID == open {
				st.open = &detail
				st.pending = nil
			}
		}
	})
}

// harihRealtime reloads the open list when the period changed elsewhere:
// another phone checked an item. The list shows in hari-H mode or in its
// note (#121).
func (a *App) harihRealtime() {
	shown := a.harihMode.on || a.notes.note != nil && a.notes.note.Kind == api.NoteKindListHariH && a.chrome.tab == "Catatan"
	if shown && a.harih.open != nil && a.harih.loaded && !a.harih.busy && !a.harih.loading {
		a.runHariH(nil)
	}
}

func (a *App) toggleHariHItem(it api.HariHItem, checked bool) {
	st := &a.harih
	if a.conn == connOffline {
		// No connection: the check waits on the device, then syncs.
		c := a.offlineClient()
		if c == nil {
			st.err = "Tidak ada koneksi, dan perangkat ini belum bisa menyimpan antrean."
			return
		}
		action := "uncheck"
		if checked {
			action = "check"
		}
		if err := c.QueueOffline(api.OfflineMutation{ID: id.New(), Kind: "harih.check", TargetID: it.ID, Action: action}); err != nil {
			st.err = err.Error()
			return
		}
		if st.pending == nil {
			st.pending = map[id.ID]bool{}
		}
		st.pending[it.ID] = true
		for i := range st.open.Items {
			if st.open.Items[i].ID == it.ID {
				if checked {
					now := time.Now().UTC()
					st.open.Items[i].CheckedAt = &now
					st.open.Items[i].CheckedBy = &api.PersonRef{ID: a.user.ID, DisplayName: a.user.DisplayName}
				} else {
					st.open.Items[i].CheckedAt, st.open.Items[i].CheckedBy = nil, nil
				}
			}
		}
		st.notice = "Luring: centang disimpan di perangkat dan dikirim saat Terhubung."
		return
	}
	a.runHariH(func(s RefleksiHariHAPI) (string, error) {
		_, err := s.CheckHariHItem(context.Background(), it.ID, checked)
		return "", err
	})
}

func harihOwner(it api.HariHItem) string {
	if it.Owner != nil {
		return it.Owner.DisplayName
	}
	return it.OwnerName
}

func harihPIC(it api.HariHItem) string {
	if it.PIC != nil {
		return it.PIC.DisplayName
	}
	return it.PICName
}
