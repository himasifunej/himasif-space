package appui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Refleksi periode and List hari-H (#114): minimal, working pages so the
// features can be tried on spacedev before the UX Notes canvas is chosen.
// Refleksi: the form of open rounds, opening a round and the recap for
// Kaderisasi/BPH, reading for those who may. Hari-H: a division's lists,
// checked together from a phone; a check without connection is queued.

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
}

type harihUIState struct {
	loading, busy, loaded bool
	err, notice           string
	period, division      id.ID
	lists                 []api.HariHList
	open                  *api.HariHList
	// New list form.
	title, proker string
	copyFrom      id.ID
	// New item form.
	itemText, itemQty, itemOwner, itemPIC, itemSection string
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
		pageNotice(c, "eye", "Siapa yang membaca", st.ov.Notice)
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
				for _, q := range rd.Questions {
					ui.Text(c.Key("q"+q.ID), q.Text).Bold()
					if rd.Open {
						v := st.answer(rd.ID, q.ID, mine[q.ID])
						ui.TextAreaBase(c.Key("a"+q.ID), v).Lines(3, 12).Label(q.Text).Placeholder("Tulis dengan kata-katamu sendiri").FillWidth().MinWidth(0).
							Padding(8).Radius(8).Border(1, t.Border).Disabled(blocked)
					} else if s := mine[q.ID]; s != "" {
						ui.Text(c.Key("m"+q.ID), s).Selectable()
					} else {
						muted(c, "Tidak dijawab.")
					}
				}
				ui.Row(c).Wrap().Gap(6).Children(func() {
					if rd.Open {
						label := "Kirim refleksi"
						if rd.Mine != nil {
							label = "Simpan perubahan"
						}
						if primarySpaceButton(c.Key("send"), label, "check").Disabled(blocked).Clicked() {
							a.submitRefleksi(rd)
						}
					}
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
					ui.Text(c.Key("rc-head"), fmt.Sprintf("Rekap: %d dari %d sudah mengisi", rc.Submitted, rc.Total)).Bold()
					for _, e := range rc.People {
						line := e.Person.DisplayName + " · " + strings.Join(e.Divisions, ", ") + " · "
						if e.SubmittedAt != nil {
							line += "sudah, " + reflectionWhen(*e.SubmittedAt)
						} else {
							line += "belum"
						}
						ui.Text(c.Key("rc"+e.Person.ID.String()), line).FontSize(13)
					}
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
// another phone checked an item.
func (a *App) harihRealtime() {
	if a.router.Path() == PathHariH && a.harih.loaded && !a.harih.busy && !a.harih.loading {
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

func (a *App) harihView(c *ui.Context) {
	st := &a.harih
	divs := a.harihDivisions()
	if st.period != a.periodID {
		*st = harihUIState{period: a.periodID}
	}
	if st.division == id.Nil && len(divs) > 0 {
		st.division = divs[0].div.ID
	}
	if st.division != id.Nil && !st.loaded && !st.loading && st.err == "" {
		a.runHariH(nil)
	}
	t := c.Theme()
	pageBody(c, "List hari-H", func() {
		if len(divs) == 0 {
			pageEmpty(c, "check", "Belum ada divisi", "List hari-H dibuat dan dicentang oleh anggota divisi. Akunmu belum menjadi anggota divisi di periode ini.")
			return
		}
		if st.err != "" {
			pageNotice(c, "alert", "Belum berhasil", st.err)
		}
		if st.notice != "" {
			pageNotice(c, "check", "Catatan", st.notice)
		}
		online := a.conn == connOnline
		blocked := st.busy || !online
		if len(divs) > 1 {
			ui.Row(c).Wrap().Gap(6).Children(func() {
				for _, d := range divs {
					if spaceButton(c.Key("div"+d.div.ID.String()), d.div.Name, "grid", st.division == d.div.ID).Clicked() && st.division != d.div.ID {
						st.division, st.loaded, st.open, st.lists = d.div.ID, false, nil, nil
					}
				}
			})
		}
		if st.open != nil {
			a.harihListView(c, blocked)
			return
		}
		pageSection(c, "List divisi", "Hanya anggota divisi ini yang melihat dan mencentang.", func() {
			if !st.loaded {
				muted(c, "Memuat…")
				return
			}
			if len(st.lists) == 0 {
				muted(c, "Belum ada list hari-H.")
			}
			for _, l := range st.lists {
				l := l
				detail := fmt.Sprintf("%d dari %d dicentang", l.Checked, l.Total)
				if l.Proker != "" {
					detail = l.Proker + " · " + detail
				}
				if l.EventOn != nil {
					detail += " · " + l.EventOn.String()
				}
				b := ui.ButtonBase(c.Key(l.ID.String())).Label(l.Title).FillWidth().Column().Gap(2).Padding(10).Radius(8).Border(1, t.Border).AlignItems(ui.Start)
				b.Children(func() {
					ui.Text(c, l.Title).Bold()
					muted(c, detail).FontSize(12)
				})
				if b.Clicked() {
					st.open = &l
					st.loaded = false
				}
			}
		})
		pageSection(c, "Buat list", "Bagian Persiapan dan Beres-beres pulang. Bisa menyalin item dari acara sebelumnya.", func() {
			ui.Field(c, "Judul", func() {
				ui.TextInput(c.Key("h-title"), &st.title).Placeholder("Hari-H Makrab").Disabled(blocked)
			})
			ui.Field(c, "Proker atau acara", func() {
				ui.TextInput(c.Key("h-proker"), &st.proker).Placeholder("Makrab").Disabled(blocked)
			})
			if len(st.lists) > 0 {
				muted(c, "Salin dari list sebelumnya (opsional):")
				ui.Row(c).Wrap().Gap(6).Children(func() {
					for _, l := range st.lists {
						if spaceButton(c.Key("copy"+l.ID.String()), l.Title, "note", st.copyFrom == l.ID).Disabled(blocked).Clicked() {
							if st.copyFrom == l.ID {
								st.copyFrom = id.Nil
							} else {
								st.copyFrom = l.ID
							}
						}
					}
				})
			}
			if primarySpaceButton(c.Key("h-create"), "Buat list", "check").Disabled(blocked).Clicked() {
				req := api.HariHListRequest{Title: st.title, Proker: st.proker}
				if st.copyFrom != id.Nil {
					cp := st.copyFrom
					req.CopyFrom = &cp
				}
				period, div := st.period, st.division
				a.runHariH(func(s RefleksiHariHAPI) (string, error) {
					l, err := s.CreateHariH(context.Background(), period, div, req)
					if err == nil {
						a.update(func() { st.open, st.title, st.proker, st.copyFrom = &l, "", "", id.Nil })
					}
					return "List dibuat.", err
				})
			}
		})
	})
}

func (a *App) harihListView(c *ui.Context, blocked bool) {
	st := &a.harih
	l := st.open
	t := c.Theme()
	ui.Row(c).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
		if spaceButton(c.Key("back"), "Semua list", "arrow-left", false).Clicked() {
			st.open = nil
		}
		if primarySpaceButton(c.Key("mode"), "Mode hari-H", "check").Clicked() {
			a.harihMode = harihModeState{on: true, section: api.HariHPersiapan}
		}
		checked := 0
		for _, it := range l.Items {
			if it.CheckedAt != nil {
				checked++
			}
		}
		ui.Text(c, fmt.Sprintf("%s · %d dari %d dicentang", l.Title, checked, len(l.Items))).Bold()
	})
	for _, sec := range []struct{ key, name string }{{api.HariHPersiapan, "Persiapan"}, {api.HariHPulang, "Beres-beres pulang"}} {
		pageSection(c.Key(sec.key), sec.name, "", func() {
			n := 0
			for _, it := range l.Items {
				if it.Section != sec.key {
					continue
				}
				n++
				it := it
				ui.Row(c.Key(it.ID.String())).FillWidth().AlignItems(ui.Center).Gap(8).Padding(6, 0).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					on := it.CheckedAt != nil
					label := it.Text
					if it.Quantity > 0 {
						label += " ×" + strconv.Itoa(it.Quantity)
					}
					if ui.Checkbox(c, &on, label).Disabled(st.busy).Changed() {
						a.toggleHariHItem(it, on)
					}
					parts := []string{}
					if o := harihOwner(it); o != "" {
						parts = append(parts, "punya "+o)
					}
					if p := harihPIC(it); p != "" {
						parts = append(parts, "dibawa "+p)
					}
					if it.CheckedBy != nil && it.CheckedAt != nil {
						parts = append(parts, "✓ "+it.CheckedBy.DisplayName+" "+timeutil.DateClock(*it.CheckedAt, homeLoc()))
					}
					if st.pending[it.ID] {
						parts = append(parts, "menunggu sinkron")
					}
					if len(parts) > 0 {
						muted(c, strings.Join(parts, " · ")).FontSize(12).Grow(1).MinWidth(0)
					}
				})
			}
			if n == 0 {
				muted(c, "Belum ada item.")
			}
		})
	}
	pageSection(c, "Tambah item", "", func() {
		if st.itemSection == "" {
			st.itemSection = api.HariHPersiapan
		}
		ui.Row(c).Wrap().Gap(6).Children(func() {
			for _, s := range []struct{ key, name string }{{api.HariHPersiapan, "Persiapan"}, {api.HariHPulang, "Pulang"}} {
				if spaceButton(c.Key("sec"+s.key), s.name, "check", st.itemSection == s.key).Clicked() {
					st.itemSection = s.key
				}
			}
		})
		ui.Field(c, "Barang atau tugas", func() { ui.TextInput(c.Key("i-text"), &st.itemText).Placeholder("Kabel roll").Disabled(blocked) })
		ui.Field(c, "Jumlah", func() { ui.TextInput(c.Key("i-qty"), &st.itemQty).Placeholder("1").Disabled(blocked) })
		ui.Field(c, "Milik siapa", func() { ui.TextInput(c.Key("i-owner"), &st.itemOwner).Placeholder("Bagas").Disabled(blocked) })
		ui.Field(c, "PJ atau pembawa", func() { ui.TextInput(c.Key("i-pic"), &st.itemPIC).Placeholder("Mira").Disabled(blocked) })
		if primarySpaceButton(c.Key("i-add"), "Tambah", "check").Disabled(blocked).Clicked() {
			qty, _ := strconv.Atoi(strings.TrimSpace(st.itemQty))
			item := api.HariHItemRequest{Section: st.itemSection, Text: st.itemText, Quantity: qty, OwnerName: st.itemOwner, PICName: st.itemPIC}
			lid := l.ID
			a.runHariH(func(s RefleksiHariHAPI) (string, error) {
				_, err := s.AddHariHItems(context.Background(), lid, []api.HariHItemRequest{item})
				if err == nil {
					a.update(func() { st.itemText, st.itemQty, st.itemOwner, st.itemPIC = "", "", "", "" })
				}
				return "", err
			})
		}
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
