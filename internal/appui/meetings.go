package appui

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

type MeetingsAPI interface {
	SpaceMeetings(context.Context, id.ID) ([]api.Meeting, error)
	CreateMeeting(context.Context, id.ID, api.MeetingRequest) (api.Meeting, error)
	UpdateMeeting(context.Context, id.ID, api.MeetingRequest) (api.Meeting, error)
	RecordAttendance(context.Context, id.ID, id.ID, api.AttendanceRequest) (api.Meeting, error)
	MeetingCandidates(context.Context, id.ID) ([]api.PersonRef, error)
	SpaceNotes(context.Context, id.ID) ([]api.Note, error)
}
type meetingDraft struct {
	id                                                                          id.ID
	version                                                                     int64
	title, description, location, url, date, endDate, start, end, zone, minutes string
	note                                                                        string
	participants                                                                []id.ID
	cancelled                                                                   bool
	kind                                                                        string
	// proker and notetaker (1.1); prokerSet/notetakerSet: chosen in the
	// form, so the request carries them (nil keeps the meeting's).
	proker, notetaker       id.ID
	prokerSet, notetakerSet bool
}
type meetingsState struct {
	space                 id.ID
	items                 []api.Meeting
	members               []api.PersonRef
	notes                 []api.Note
	loaded, loading, busy bool
	err                   string
	draft                 *meetingDraft
	// draftStart is the draft as opened, to tell whether closing loses
	// anything; who filters the participants.
	draftStart    meetingDraft
	who           string
	selected      id.ID
	participant   id.ID
	arrival, note string
	// Rapat A: the detail's sub-tab (Ringkasan · Kehadiran · Notulen), the
	// "Saya diundang" filter, the … menu, the cancel dialog and, on a
	// phone, whether the detail page is open.
	tab                   int
	mine                  bool
	menuOpen, confirmOpen bool
	// confirmID is the meeting the cancel dialog asks about, kept when the
	// default selection changes under it.
	confirmID    id.ID
	mobileDetail bool
	toast        string
	// skew is how far the server's clock is ahead of this device's, from
	// the last shared timer received (stage T2).
	skew time.Duration
	// rowNotes is the message line of each attendance row (saved, or why
	// not), saving the row being saved.
	rowNotes map[id.ID]meetingRowNote
	saving   id.ID
}

// noteSkew reads the server's clock off a meeting's timer received at
// received.
func (s *meetingsState) noteSkew(m api.Meeting, received time.Time) {
	if m.Timer != nil && !m.Timer.ServerNow.IsZero() {
		s.skew = m.Timer.ServerNow.Sub(received)
	}
}

func (a *App) meetingsService() (MeetingsAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(MeetingsAPI)
	return s, ok
}
func (a *App) ensureMeetings() {
	sid := a.selectedSpaceID()
	if a.meetings.space != sid {
		a.meetings = meetingsState{space: sid}
	}
	if sid != id.Nil && !a.meetings.loaded && !a.meetings.loading && a.meetings.err == "" {
		a.loadMeetings()
	}
}
func (a *App) loadMeetings() {
	svc, ok := a.meetingsService()
	if !ok {
		a.meetings.err = "Layanan rapat belum tersedia."
		return
	}
	sp := a.selectedSpace()
	if sp == nil || a.meetings.loading {
		return
	}
	sid, gen := sp.ID, a.gen
	a.meetings.loading = true
	a.async(func() func() {
		items, err := svc.SpaceMeetings(context.Background(), sid)
		received := time.Now()
		members := []api.PersonRef{}
		var memberErr error
		if !sp.ReadOnly && slices.Contains(sp.Capabilities, api.CapMembersRead) {
			members, memberErr = svc.MeetingCandidates(context.Background(), sid)
		}
		notes := []api.Note{}
		if slices.Contains(sp.Capabilities, api.CapNotesRead) {
			notes, _ = svc.SpaceNotes(context.Background(), sid)
		}
		return func() {
			if gen != a.gen || sid != a.selectedSpaceID() {
				return
			}
			a.meetings.loading = false
			if err != nil {
				a.meetings.err = a.failed(err)
				return
			}
			a.meetings.items = items
			for _, m := range items {
				a.meetings.noteSkew(m, received)
			}
			a.meetings.members = members
			a.meetings.notes = notes
			a.meetings.loaded = true
			a.meetings.err = ""
			if memberErr != nil && !sp.ReadOnly {
				a.meetings.err = "Pilihan peserta belum dapat dimuat: " + a.failed(memberErr)
			}
		}
	})
}
func (a *App) beginMeeting(m *api.Meeting) {
	d := &meetingDraft{zone: "Asia/Jakarta", minutes: "1440,60,15"}
	if p := a.period(); p != nil {
		d.zone = p.TimeZone
	}
	loc := timeutil.Zone(d.zone)
	d.date = time.Now().In(loc).Add(time.Hour).Format(time.DateOnly)
	d.start = timeutil.Clock(time.Now().Add(time.Hour), loc)
	if m != nil {
		d.id = m.ID
		d.version = m.Version
		d.title = m.Title
		d.description = m.Description
		d.location = m.Location
		d.url = m.JoinURL
		d.zone = m.TimeZone
		d.cancelled = m.Cancelled
		d.kind = m.Kind
		loc = timeutil.Zone(d.zone)
		d.date = m.StartsAt.In(loc).Format(time.DateOnly)
		d.start = timeutil.Clock(m.StartsAt, loc)
		if m.EndsAt != nil {
			d.end = timeutil.Clock(*m.EndsAt, loc)
			if endDate := m.EndsAt.In(loc).Format(time.DateOnly); endDate != d.date {
				d.endDate = endDate
			}
		}
		mins := []string{}
		for _, v := range m.ReminderMinutes {
			mins = append(mins, strconv.Itoa(v))
		}
		d.minutes = strings.Join(mins, ",")
		for _, p := range m.Participants {
			d.participants = append(d.participants, p.UserID)
		}
		if m.NoteID != nil {
			d.note = m.NoteID.String()
		}
		if m.Proker != nil {
			d.proker = m.Proker.ID
		}
		if m.Notetaker != nil {
			d.notetaker = m.Notetaker.ID
		}
	}
	a.meetings.draft = d
	a.meetings.draftStart, a.meetings.who = *d, ""
	a.meetings.draftStart.participants = slices.Clone(d.participants)
	a.chrome.appearance = false
	a.chrome.datePickers = nil
}
func (a *App) saveMeeting() {
	d := a.meetings.draft
	if d == nil || a.meetings.busy {
		return
	}
	svc, ok := a.meetingsService()
	if !ok {
		return
	}
	if d.zone == "" {
		d.zone = timeutil.DefaultZoneName
	}
	loc, err := time.LoadLocation(d.zone)
	if err != nil {
		a.meetings.err = "Zona waktu tidak valid."
		return
	}
	start, err := parseDateClock(d.date, d.start, loc)
	if err != nil {
		a.meetings.err = "Pilih tanggal dan isi jam mulai yang valid, 24 jam (contoh 16.30)."
		return
	}
	var end *time.Time
	if strings.TrimSpace(d.end) != "" {
		endDate := d.endDate
		if endDate == "" {
			endDate = d.date
		}
		at, e := parseDateClock(endDate, d.end, loc)
		if e != nil || !at.After(start) {
			a.meetings.err = "Jam selesai harus setelah jam mulai. Untuk rapat lintas hari, pilih tanggal selesai."
			return
		}
		end = &at
	}
	mins := []int{}
	if strings.TrimSpace(d.minutes) != "" {
		for _, part := range strings.Split(d.minutes, ",") {
			v, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil {
				a.meetings.err = "Slot pengingat diisi menit, dipisahkan koma."
				return
			}
			mins = append(mins, v)
		}
	}
	req := api.MeetingRequest{Title: d.title, Description: d.description, Location: d.location, JoinURL: d.url, StartsAt: start, EndsAt: end, TimeZone: d.zone, Participants: slices.Clone(d.participants), ReminderMinutes: mins, Cancelled: d.cancelled, ExpectedVersion: d.version, Kind: d.kind}
	if strings.TrimSpace(d.note) != "" {
		nid, err := id.Parse(strings.TrimSpace(d.note))
		if err != nil {
			a.meetings.err = "ID catatan tidak valid."
			return
		}
		req.NoteID = &nid
	}
	if d.prokerSet {
		pk := d.proker
		req.ProkerID = &pk
	}
	if d.notetakerSet {
		nt := d.notetaker
		req.NotetakerID = &nt
	}
	sid, mid, gen := a.meetings.space, d.id, a.gen
	a.meetings.busy = true
	a.async(func() func() {
		var m api.Meeting
		var err error
		if mid == id.Nil {
			m, err = svc.CreateMeeting(context.Background(), sid, req)
		} else {
			m, err = svc.UpdateMeeting(context.Background(), mid, req)
		}
		return func() {
			if gen != a.gen || sid != a.selectedSpaceID() {
				return
			}
			a.meetings.busy = false
			if err != nil {
				a.meetings.err = a.failed(err)
				return
			}
			a.meetings.selected = m.ID
			a.meetings.draft = nil
			a.loadMeetings()
		}
	})
}

// attendance records one participant: status with, for Hadir, the arrival
// typed as "YYYY-MM-DD HH:MM" in the meeting's zone. The answer replaces
// the meeting in the list (attendance does not change its version).
func (a *App) attendance(mid, uid id.ID, version int64, status, arrival, note string) {
	svc, ok := a.meetingsService()
	if !ok || a.meetings.busy {
		return
	}
	req := api.AttendanceRequest{Status: status, Note: note, ExpectedVersion: version}
	// Hadir without a time: the server takes when the meeting began.
	if status == "present" && strings.TrimSpace(arrival) != "" {
		m := slices.IndexFunc(a.meetings.items, func(m api.Meeting) bool { return m.ID == mid })
		if m < 0 {
			return
		}
		at, err := time.ParseInLocation("2006-01-02 15:04", strings.TrimSpace(arrival), meetingLoc(a.meetings.items[m]))
		if err != nil {
			a.meetings.noteRow(uid, "Isi waktu datang: YYYY-MM-DD HH:MM.", true)
			return
		}
		req.ArrivedAt = &at
	}
	gen, sid := a.gen, a.meetings.space
	a.meetings.busy, a.meetings.saving = true, uid
	a.async(func() func() {
		m, err := svc.RecordAttendance(context.Background(), mid, uid, req)
		return func() {
			if gen != a.gen || sid != a.selectedSpaceID() {
				return
			}
			a.meetings.busy, a.meetings.saving = false, id.Nil
			if err != nil {
				// Under the row, not above the list: nothing moves.
				a.meetings.noteRow(uid, "Belum tersimpan: "+a.failed(err), true)
				a.loadMeetings()
				return
			}
			a.meetings.participant = id.Nil
			a.meetings.noteRow(uid, "Tersimpan · "+meetingClock(time.Now().In(meetingLoc(m))), false)
			a.replaceMeeting(m)
		}
	})
}

// replaceMeeting puts a meeting the server sent back in the list.
func (a *App) replaceMeeting(m api.Meeting) {
	for i := range a.meetings.items {
		if a.meetings.items[i].ID == m.ID {
			a.meetings.items[i] = m
			return
		}
	}
	a.loadMeetings()
}

// setMeetingCancelled cancels a meeting or makes it active again, the rest
// of it unchanged.
func (a *App) setMeetingCancelled(m api.Meeting, cancelled bool) {
	svc, ok := a.meetingsService()
	if !ok || a.meetings.busy {
		return
	}
	req := meetingRequestFrom(m)
	req.Cancelled = cancelled
	// The server checks every participant again: one who has left the
	// Space would block the change, and the form cannot remove them.
	if len(a.meetings.members) > 0 {
		req.Participants = slices.DeleteFunc(req.Participants, func(uid id.ID) bool {
			return !slices.ContainsFunc(a.meetings.members, func(p api.PersonRef) bool { return p.ID == uid })
		})
	}
	gen, sid := a.gen, a.meetings.space
	a.meetings.busy, a.meetings.err = true, ""
	a.async(func() func() {
		out, err := svc.UpdateMeeting(context.Background(), m.ID, req)
		return func() {
			if gen != a.gen || sid != a.selectedSpaceID() {
				return
			}
			a.meetings.busy = false
			a.meetings.confirmOpen = false
			if err != nil {
				a.meetings.err = a.failed(err)
				a.loadMeetings()
				return
			}
			if cancelled {
				a.meetings.toast = "Rapat dibatalkan."
			} else {
				a.meetings.toast = "Rapat aktif kembali."
			}
			a.replaceMeeting(out)
		}
	})
}

// meetingDirty is whether the draft differs from the meeting as opened.
func (a *App) meetingDirty() bool {
	d, o := a.meetings.draft, a.meetings.draftStart
	if d == nil {
		return false
	}
	p := slices.Clone(d.participants)
	q := slices.Clone(o.participants)
	slices.SortFunc(p, func(x, y id.ID) int { return strings.Compare(x.String(), y.String()) })
	slices.SortFunc(q, func(x, y id.ID) int { return strings.Compare(x.String(), y.String()) })
	d2 := *d
	d2.participants, o.participants = nil, nil
	return !reflect.DeepEqual(d2, o) || !slices.Equal(p, q)
}

// meetingSheet is Rapat baru / Ubah rapat in the side sheet.
func (a *App) meetingSheet(c *ui.Context) {
	d := a.meetings.draft
	title, submit, where := "Rapat baru", "Buat rapat", ""
	if sp := a.selectedSpace(); sp != nil {
		where = sp.Name
	}
	if d.id != id.Nil {
		title, submit = "Ubah rapat", "Simpan rapat"
		if d.title != "" {
			where += " · " + d.title
		}
	}
	state := fmt.Sprintf("%d peserta dipilih", len(d.participants))
	if a.conn != connOnline {
		state = "Rapat hanya bisa disimpan saat tersambung."
	}
	a.sideSheet(c, formSheet{
		key: "meeting-sheet", title: title, context: where,
		dirty: a.meetingDirty(), discard: "Buang perubahan rapat yang belum disimpan?",
		busy: a.meetings.busy, state: state, err: a.meetings.err,
		submit: submit, icon: "check", blocked: a.conn != connOnline || strings.TrimSpace(d.title) == "",
		onSubmit: a.saveMeeting,
		onClose:  func() { a.meetings.draft, a.meetings.err = nil, "" },
	}, func() { a.meetingForm(c) })
}

func (a *App) meetingForm(c *ui.Context) {
	d := a.meetings.draft
	t := c.Theme()
	formSection(c, "Rapat", "Yang dibaca peserta di undangan.", func() {
		taskInputHint(c, "meeting-title", "Judul rapat *", "Contoh: Rapat koordinasi showcase", &d.title)
		a.meetingKindField(c, d)
		taskLongInput(c, "meeting-description", "Tujuan atau agenda", &d.description)
	})
	formSection(c, "Waktu", "Zona "+d.zone+". Jam selesai boleh kosong: rapat berlangsung sampai selesai.", func() {
		a.whenField(c, "meeting-when", "Mulai rapat", &d.date, &d.start, true)
		formPair(c, func() {
			a.clockField(c, "meeting-end", "Jam selesai", &d.end, false)
		}, func() {
			if d.end != "" {
				a.dateField(c, "meeting-end-date", "Tanggal selesai (jika beda hari)", &d.endDate, false, false)
			}
		})
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			fieldLabel(c, "Pengingat", false)
			ui.Row(c).Wrap().Gap(6).Children(func() {
				for _, slot := range []struct{ label, value string }{{"1 hari sebelum", "1440"}, {"1 jam sebelum", "60"}, {"15 menit sebelum", "15"}} {
					parts := strings.Split(d.minutes, ",")
					chosen := slices.Contains(parts, slot.value)
					if spaceButton(c, slot.label, "bell", chosen).Clicked() {
						if chosen {
							parts = slices.DeleteFunc(parts, func(v string) bool { return v == slot.value })
						} else {
							parts = append(parts, slot.value)
						}
						parts = slices.DeleteFunc(parts, func(v string) bool { return v == "" })
						d.minutes = strings.Join(parts, ",")
					}
				}
			})
		})
		taskInput(c, "meeting-zone", "Zona waktu", &d.zone)
	})
	formSection(c, "Tempat", "Isi salah satu, atau keduanya untuk rapat hybrid.", func() {
		formPair(c, func() {
			taskInputHint(c, "meeting-location", "Lokasi", "Contoh: Sekre HIMASIF", &d.location)
		}, func() {
			taskInputHint(c, "meeting-url", "Tautan rapat", "https://…", &d.url)
		})
	})
	formSection(c, fmt.Sprintf("Peserta · %d dari %d", len(d.participants), len(a.meetings.members)), "Yang dipilih mendapat undangan dan menjawab Kehadiranmu.", func() {
		if len(a.meetings.members) > 6 {
			ui.TextInput(c.Key("meeting-who"), &a.meetings.who).Label("Cari peserta").Placeholder("Cari anggota…").Search().FillWidth()
		}
		ui.Column(c.Key("meeting-people")).FillWidth().Radius(8).Border(1, t.Border).Children(func() {
			first := true
			q := strings.ToLower(strings.TrimSpace(a.meetings.who))
			for _, m := range a.meetings.members {
				if q != "" && !strings.Contains(strings.ToLower(m.DisplayName), q) {
					continue
				}
				chosen := slices.Contains(d.participants, m.ID)
				b := ui.ButtonBase(c.Key(m.ID)).Label("Peserta "+m.DisplayName).Row().FillWidth().Gap(10).Padding(8, 10).AlignItems(ui.Center)
				if !first {
					b.BorderWidth(1, 0, 0, 0).BorderColor(t.Border)
				}
				first = false
				if b.Hovered() {
					b.Background(t.SurfaceHover)
				}
				b.FocusRing(b.FocusVisible()).Children(func() {
					avatar(c, m.DisplayName, 24)
					ui.Text(c, m.DisplayName).FontSize(13).Grow(1).MinWidth(0).MaxLines(1)
					box := ui.Box(c).Size(16, 16).Radius(4).Border(1, t.Border).Shrink(0).Center()
					if chosen {
						box.Background(t.Accent).BorderColor(t.Accent).Children(func() {
							ui.Icon(c, spaceIcon("check")).Size(12, 12).TextColor(t.AccentText)
						})
					}
				})
				if b.Clicked() {
					if chosen {
						d.participants = slices.DeleteFunc(d.participants, func(u id.ID) bool { return u == m.ID })
					} else {
						d.participants = append(d.participants, m.ID)
					}
				}
			}
		})
		ui.Row(c).Gap(8).Children(func() {
			if spaceButton(c, "Pilih semua", "", false).Clicked() {
				d.participants = d.participants[:0]
				for _, m := range a.meetings.members {
					d.participants = append(d.participants, m.ID)
				}
			}
			if spaceButton(c, "Kosongkan", "", false).Disabled(len(d.participants) == 0).Clicked() {
				d.participants = nil
			}
		})
	})
	a.meetingProkerSection(c, d)
	formSection(c, "Notulen", "Catatan rapat yang terhubung ke undangan.", func() {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			if spaceButton(c, "Tanpa notulen terkait", "note", d.note == "").FillWidth().Clicked() {
				d.note = ""
			}
			for _, note := range a.meetings.notes {
				note := note
				if spaceButton(c, note.Title, "note", d.note == note.ID.String()).FillWidth().Clicked() {
					d.note = note.ID.String()
				}
			}
			if spaceButton(c, "Buat notulen di Catatan", "plus", false).Clicked() {
				a.chrome.tab = "Catatan"
				a.ensureNotes()
				a.beginNote()
				a.notes.templateKind = api.TemplateMeeting
				a.notes.newTitle = "Notulen · " + d.title
			}
		})
	})
	if d.id != id.Nil {
		ui.Row(c.Key("meeting-cancel")).FillWidth().MinWidth(0).Gap(12).Padding(20, 0, 0, 0).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				title, hint := "Batalkan rapat", "Ditandai dibatalkan saat disimpan; peserta diberi tahu. Bisa diaktifkan lagi."
				if d.cancelled {
					title, hint = "Rapat akan dibatalkan", "Simpan untuk membatalkan, atau aktifkan lagi di sini."
				}
				fieldLabel(c, title, false)
				formHint(c, hint)
			})
			label := "Batalkan rapat"
			if d.cancelled {
				label = "Aktifkan lagi"
			}
			b := spaceButton(c, label, "", false).Shrink(0)
			if !d.cancelled {
				b.TextColor(t.Danger)
			}
			if b.Clicked() {
				d.cancelled = !d.cancelled
			}
		})
	}
}
