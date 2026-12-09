package appui

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Organisasi › Status divisi (canvas 41d6f8ca44ca, design #10 A): one row
// per division of the period with its kadiv, whether the kadiv is set up
// (Kadiv siap, from the kadiv's Siapkan divisi), the WhatsApp bot, its
// group, the test message, members' WhatsApp links and invitations, and
// the next step. Status only: no QR, no number. On a
// phone each division is a short card.

// DivisionStatusAPI reads the admin's status table.
type DivisionStatusAPI interface {
	DivisionStatuses(context.Context, id.ID) (api.DivisionStatusList, error)
}

var _ DivisionStatusAPI = (*client.Client)(nil)

// divisionStatusUIState is the table of a period.
type divisionStatusUIState struct {
	seq             uint64
	period          id.ID
	loaded, loading bool
	err             string
	items           []api.DivisionStatus
	attention       bool // "Perlu perhatian" only
}

func (a *App) divisionStatusService() (DivisionStatusAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(DivisionStatusAPI)
	return s, ok
}

func (a *App) loadDivisionStatus() {
	st := &a.organization.status
	s, ok := a.divisionStatusService()
	if !ok {
		st.err = "Status divisi belum tersedia."
		return
	}
	if !a.isAdmin() || a.periodID == id.Nil || st.loading {
		return
	}
	st.seq++
	gen, seq, p := a.gen, st.seq, a.periodID
	st.period, st.loading, st.err = p, true, ""
	a.async(func() func() {
		list, err := s.DivisionStatuses(context.Background(), p)
		return func() {
			st := &a.organization.status
			if gen != a.gen || seq != st.seq || p != a.periodID {
				return
			}
			st.loading = false
			if err != nil {
				st.err = a.failed(err)
				return
			}
			a.conn = connOnline
			st.items, st.loaded = list.Items, true
		}
	})
}

// divisionBotLabel names the bot's status as the table shows it.
func divisionBotLabel(st api.DivisionStatus) string {
	switch st.BotStatus {
	case "connected":
		return "Terhubung"
	case "needs_pairing", "disconnected":
		return "Perlu pindai ulang"
	case "pairing", "connecting":
		return "Menunggu pindai"
	case api.BotNone, "":
		return "Belum"
	}
	return st.BotStatus
}

// divisionKadivLabel is the Kadiv column: the name, with the title in BPH.
func divisionKadivLabel(st api.DivisionStatus) string {
	switch {
	case st.Kadiv == nil && st.PendingKadivInvite:
		return "Diundang"
	case st.Kadiv == nil:
		return "Belum ada"
	}
	if j, ok := api.JabatanByKey(st.KadivJabatan); ok {
		return st.Kadiv.DisplayName + " · " + j.Name
	}
	return st.Kadiv.DisplayName
}

// divisionKadivReadyLabel is "Kadiv siap": the kadiv finished the
// mandatory steps of Siapkan divisi (KadivOnboarded, the same facts as the
// kadiv's own checklist).
func divisionKadivReadyLabel(st api.DivisionStatus) string {
	switch {
	case st.Kadiv == nil:
		return "—"
	case st.KadivOnboarded:
		return "Siap"
	}
	return "Belum"
}

func divisionTestLabel(st api.DivisionStatus, zone string) string {
	if st.TestMessageSentAt == nil {
		return "Belum"
	}
	return showAt(*st.TestMessageSentAt, zoneOrJakarta(zone), "2 Jan")
}

func zoneOrJakarta(name string) *time.Location {
	if loc, err := time.LoadLocation(name); err == nil && name != "" {
		return loc
	}
	return homeLoc()
}

// divisionInviteLabel is "2 tertunda · 5 diterima".
func divisionInviteLabel(st api.DivisionStatus) string {
	return fmt.Sprintf("%d tertunda · %d diterima", st.InvitationsPending, st.InvitationsAccepted)
}

// divisionNeedsAttention reports whether a division is not set up yet.
func divisionNeedsAttention(st api.DivisionStatus) bool {
	return st.NextStep().Key != api.SetupFinished
}

func (a *App) organizationStatusView(c *ui.Context) {
	st := &a.organization.status
	if st.period != a.periodID {
		*st = divisionStatusUIState{seq: st.seq}
	}
	if !st.loaded && !st.loading && st.err == "" {
		a.loadDivisionStatus()
	}
	t := c.Theme()
	attention := 0
	for _, it := range st.items {
		if divisionNeedsAttention(it) {
			attention++
		}
	}
	title := "Siapkan divisi"
	if p := a.period(); p != nil {
		title += " · periode " + p.Label
	}
	pageSection(c, title, "Status penyiapan tiap divisi: kadiv, bot WhatsApp, grup, pesan uji, dan undangan. Hanya status; QR dan nomor tidak ditampilkan di sini.", func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			if memberChip(c, "Semua", len(st.items), !st.attention).Clicked() {
				st.attention = false
			}
			if memberChip(c, "Perlu perhatian", attention, st.attention).Clicked() {
				st.attention = true
			}
			ui.Box(c).Grow(1)
			if spaceIconButton(c, "Muat ulang status divisi", "refresh").Disabled(st.loading).Clicked() {
				st.loaded = false
				a.loadDivisionStatus()
			}
		})
		if st.err != "" {
			pageNotice(c, "alert", "Status divisi belum dapat dimuat", st.err)
		}
		if st.loading && !st.loaded {
			muted(c, "Memuat status divisi…")
		}
		rows := []api.DivisionStatus{}
		for _, it := range st.items {
			if !st.attention || divisionNeedsAttention(it) {
				rows = append(rows, it)
			}
		}
		if st.loaded && len(rows) == 0 {
			muted(c, "Semua divisi sudah siap.")
		}
		panel := ui.Column(c.Key("division-status")).FillWidth().MinWidth(0).Radius(12).Border(1, t.Border).Background(t.Surface).Label("Status divisi")
		wide := !isMobile(c) && panel.Bounds().W >= 900
		zone := ""
		if p := a.period(); p != nil {
			zone = p.TimeZone
		}
		panel.Children(func() {
			if wide {
				divisionStatusHeader(c)
			}
			for i, it := range rows {
				if wide {
					a.divisionStatusRow(c, it, i > 0, zone)
				} else {
					a.divisionStatusCard(c, it, i > 0, zone)
				}
			}
		})
		if len(rows) > 0 {
			muted(c, "Pesan uji terisi setelah kadiv mengirim pesan uji ke grup dari Siapkan divisi.").FontSize(11)
		}
	})
}

// divisionStatusColumns are the table's columns after Divisi.
var divisionStatusColumns = []memberColumn{
	{"Kadiv", 160}, {"Kadiv siap", 80}, {"Bot WA", 112}, {"Grup", 44}, {"Pesan uji", 68}, {"WA anggota", 80}, {"Undangan", 140},
}

func divisionStatusHeader(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(40).Padding(0, 16).Gap(12).AlignItems(ui.Center).Background(spaceMix(t.Surface, t.Background, .6)).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		ui.Text(c, "Divisi").FontSize(12).TextColor(faint(t)).Width(96).Shrink(0)
		for _, col := range divisionStatusColumns {
			ui.Text(c.Key(col.label), col.label).FontSize(12).TextColor(faint(t)).Width(col.width).Shrink(0)
		}
		ui.Text(c, "Langkah berikut").FontSize(12).TextColor(faint(t)).Grow(1).MinWidth(0)
	})
}

// divisionStatusText is a cell: done in the success colour, open in the
// muted one, a problem in the warning colour.
func divisionStatusText(c *ui.Context, key, text string, ok, warn bool, width float32) {
	t := c.Theme()
	color := t.TextMuted
	switch {
	case warn:
		color = t.Warning
	case ok:
		color = t.Success
	}
	e := ui.Text(c.Key(key), text).FontSize(12).TextColor(color).MaxLines(1)
	if width > 0 {
		e.Width(width).Shrink(0)
	}
}

func (a *App) divisionStatusRow(c *ui.Context, st api.DivisionStatus, border bool, zone string) {
	t := c.Theme()
	row := ui.Row(c.Key(st.DivisionID)).FillWidth().MinHeight(52).Padding(8, 16).Gap(12).AlignItems(ui.Center)
	if border {
		row.BorderWidth(1, 0, 0, 0).BorderColor(t.Border)
	}
	row.Children(func() {
		ui.Text(c, st.DivisionName).FontSize(13).FontWeight(600).Width(96).Shrink(0).MaxLines(1)
		w := divisionStatusColumns
		divisionStatusText(c, "kadiv", divisionKadivLabel(st), st.Kadiv != nil, st.Kadiv == nil && !st.PendingKadivInvite, w[0].width)
		divisionStatusText(c, "ready", divisionKadivReadyLabel(st), st.KadivOnboarded, false, w[1].width)
		divisionStatusText(c, "bot", divisionBotLabel(st), st.BotConnected(), st.BotStatus == "needs_pairing" || st.BotStatus == "disconnected", w[2].width)
		divisionStatusText(c, "group", map[bool]string{true: "Ya", false: "Belum"}[st.Groups > 0], st.Groups > 0, false, w[3].width)
		divisionStatusText(c, "test", divisionTestLabel(st, zone), st.TestMessageSentAt != nil, false, w[4].width)
		divisionStatusText(c, "wa", fmt.Sprintf("%d/%d", st.MembersWhatsApp, st.Members), st.Members > 0 && st.MembersWhatsApp == st.Members, false, w[5].width)
		divisionStatusText(c, "invites", divisionInviteLabel(st), false, st.InvitationsExpired > 0, w[6].width)
		a.divisionNextStep(c, st)
	})
}

func (a *App) divisionStatusCard(c *ui.Context, st api.DivisionStatus, border bool, zone string) {
	t := c.Theme()
	card := ui.Column(c.Key(st.DivisionID)).FillWidth().MinWidth(0).Padding(12, 14).Gap(6)
	if border {
		card.BorderWidth(1, 0, 0, 0).BorderColor(t.Border)
	}
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, st.DivisionName).FontSize(14).FontWeight(600).Grow(1).MinWidth(0).MaxLines(1)
			ui.Text(c, fmt.Sprintf("WA %d/%d", st.MembersWhatsApp, st.Members)).FontSize(12).Font(FontMono).TextColor(t.TextMuted)
		})
		muted(c, "Kadiv: "+divisionKadivLabel(st)+" · Kadiv siap: "+divisionKadivReadyLabel(st)+" · Bot: "+divisionBotLabel(st)+" · Pesan uji: "+divisionTestLabel(st, zone)+" · "+divisionInviteLabel(st)).FontSize(12)
		a.divisionNextStep(c, st)
	})
}

// divisionNextStep is the next step; "Tetapkan kadiv" opens Organisasi ›
// Kadiv on the division.
func (a *App) divisionNextStep(c *ui.Context, st api.DivisionStatus) {
	t := c.Theme()
	next := st.NextStep()
	ui.Row(c.Key("next")).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
		icon, color := "clock", t.Warning
		if next.Key == api.SetupFinished {
			icon, color = "check", t.Success
		}
		ui.Icon(c, spaceIcon(icon)).Size(14, 14).TextColor(color).Shrink(0)
		if next.Key != api.SetupKadiv || st.PendingKadivInvite {
			ui.Text(c, next.Label).FontSize(12).MaxLines(2).Grow(1).MinWidth(0)
		} else {
			if memberAction(c, "Tetapkan kadiv", "Tetapkan kadiv "+st.DivisionName, false).Border(1, t.Border).Shrink(0).Clicked() {
				a.organization.tab = "Kadiv"
				a.selectOrganizationDivision(st.DivisionID)
			}
		}
	})
}
