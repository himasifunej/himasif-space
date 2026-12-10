package appui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// The Space's Anggota tab as on canvas A (#view-anggota): a table of
// members with their role, subdivision and active workload, Ping and
// "Ubah role" on each row, pending invitations and what each role may do.
// On a phone each member is a compact card. "Ubah akses" opens the access
// drawer (stage A2): base role, 45, groups, custom roles and removal.

// memberTitle is what a member's role chip says: their BPH title (Ketua
// Umum, not Kadiv; canvas 41d6f8ca44ca #13 A) or memberRoleBadge.
func memberTitle(m api.Member) string {
	if j, ok := api.JabatanByKey(m.Jabatan); ok {
		return j.Name
	}
	return memberRoleBadge(m)
}

// memberRoleBadge is the single role the canvas shows for a member.
func memberRoleBadge(m api.Member) string {
	roles := append([]string{m.Role}, m.Roles...)
	for _, r := range []struct{ code, label string }{{api.RoleKadiv, "Kadiv"}, {api.Role45, "45"}, {api.RoleCompanion, "Pendamping"}, {api.RoleMember, "Anggota"}} {
		if slices.Contains(roles, r.code) {
			return r.label
		}
	}
	if label := memberRoleLabels(m.Roles); label != "" {
		return label
	}
	return "Anggota"
}

// memberLoad counts a member's unfinished tasks among the Space's loaded
// tasks. It reports false while the tasks are not loaded.
func (a *App) memberLoad(uid id.ID) (int, bool) {
	if !a.tasks.loaded || a.tasks.personal {
		return 0, false
	}
	n := 0
	for _, t := range a.tasks.items {
		if t.Assignee.ID == uid && taskCountsActive(t) {
			n++
		}
	}
	return n, true
}

// memberCanEdit reports whether "Ubah akses" has anything to offer for a
// member: base role, groups, custom roles and removal, or the 45.
func (a *App) memberCanEdit(member api.Member) bool {
	if member.Role == api.RoleKadiv {
		return false
	}
	m := &a.access.members
	return a.memberCan(api.CapMembersManage) || (a.memberCan(api.Cap45Manage) && slices.Contains(m.access.Roles, api.RoleKadiv))
}

// pingMember opens the ping composer addressed to one member.
func (a *App) pingMember(uid id.ID) {
	sp := a.selectedSpace()
	if !canPing(sp) {
		return
	}
	st := &a.notificationSettingsState
	if st.period != sp.PeriodID || st.space != sp.ID {
		a.resetPingState(sp, st.division)
	}
	st.recipients = []id.ID{uid}
	a.chrome.pingOpen = true
}

func (a *App) membersPage(c *ui.Context) {
	t := c.Theme()
	s := a.selectedSpace()
	if s == nil {
		return
	}
	d := a.access.members.division
	if d == id.Nil {
		d = a.memberDivision()
		if d != id.Nil {
			a.loadMembers(d)
		}
	}
	if d != id.Nil {
		a.ensureTasks(false)
	}
	m := &a.access.members
	phone := isMobile(c)
	// In a shared Space (Medhum) the table is one division's directory:
	// name it, and name the buttons that manage that division.
	shared, divName := s.Kind == api.SpaceShared, ""
	for _, div := range s.Divisions {
		if div.ID == d {
			divName = div.Name
		}
	}
	forDiv := func(label string) string {
		if shared && divName != "" {
			return label + " " + divName
		}
		return label
	}
	ui.Scroll(c).Fill().Children(func() {
		body := ui.Column(c).FillWidth().MinWidth(0).Padding(24).Gap(16)
		if phone {
			body.Padding(16).Gap(12)
		}
		body.Children(func() {
			head := ui.Column(c).FillWidth().MinWidth(0).Gap(12)
			wide := head.Bounds().W >= 640
			if wide {
				head.Row().AlignItems(ui.Center)
			}
			head.Children(func() {
				titles := ui.Column(c).MinWidth(0).Gap(4)
				if wide {
					titles.Grow(1)
				}
				titles.Children(func() {
					ui.Text(c, "Anggota").FontSize(20).Bold()
					sub := "Beban kerja terlihat oleh semua anggota. Hanya kadiv yang mengatur role, undangan, dan Wakil kadiv (45); minta ke kadiv bila perlu diubah."
					if m.loaded && len(m.members) > 0 {
						sub = fmt.Sprintf("%d anggota · %s", len(m.members), sub)
						if shared && divName != "" {
							sub = fmt.Sprintf("%d anggota %s di tabel ini. %s adalah Space bersama; tiap divisi mengatur anggotanya di Space divisinya.", len(m.members), divName, s.Name)
						}
					}
					ui.Text(c, sub).FontSize(13).TextColor(t.TextMuted)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					if d == id.Nil {
						return
					}
					if spaceIconButton(c, "Muat ulang anggota", "refresh").Disabled(m.busy || m.loading).Clicked() {
						m.pinned = nil // a reload sorts the table again
						a.loadMembers(d)
					}
					if a.archiveDivisionAllowed(d) {
						if outlineButton(c.Key("member-archive"), forDiv("Izin arsip"), "", false).Tooltip("Kelola izin arsip").Clicked() {
							a.selectArchiveDivision(d)
							a.navigate(PathArchiveAccess)
						}
					}
					if a.memberCan(api.CapRolesManage) {
						if outlineButton(c.Key("member-roles"), forDiv("Role kustom"), "shield", false).Tooltip("Kelola role kustom").Disabled(m.busy).Clicked() {
							a.openRoles()
						}
					}
					if a.memberCan(api.CapInvitationsManage) {
						if primarySpaceButton(c, forDiv("Undang anggota"), "plus").Disabled(m.busy).Clicked() {
							m.inviteOpen = !m.inviteOpen
						}
					}
				})
			})
			if d == id.Nil {
				pageNotice(c, "lock", "Direktori tidak tersedia", "Akses ruang ini tidak memberikan akses ke direktori divisi.")
				return
			}
			readable := 0
			for _, div := range s.Divisions {
				if a.spacePermissionsForDivision(div.ID, api.CapMembersRead) {
					readable++
				}
			}
			if readable > 1 {
				ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
					for _, div := range s.Divisions {
						if a.spacePermissionsForDivision(div.ID, api.CapMembersRead) {
							if spaceButton(c.Key(div.ID), div.Name, "users", d == div.ID).Clicked() {
								a.loadMembers(div.ID)
							}
						}
					}
				})
			}
			if m.loading && !m.loaded {
				muted(c, "Memuat anggota dan kewenangan…")
				return
			}
			// An invite's failure shows in its sheet, not behind it.
			if m.err != "" && !m.inviteOpen {
				pageNotice(c, "alert", "Permintaan belum berhasil", m.err)
			}
			if m.notice != "" {
				// A toast, so the table below does not move.
				// The toast says what happened ("Undangan dikirim ke …"),
				// not "Perubahan tersimpan" (audit F36).
				a.toast(m.notice, nil)
				m.notice = ""
			}
			if !m.loaded {
				return
			}
			if m.access.ReadOnly {
				pageNotice(c, "lock", "Hanya baca", "Keanggotaan periode yang ditutup tidak dapat diubah.")
			}
			if slices.Contains(m.access.Roles, api.Role45) {
				pageNotice(c, "shield", "Kewenangan 45", "Kamu dapat mengelola pekerjaan dan WhatsApp sesuai izin. Pengaturan anggota, role, dan akses tetap dipegang kadiv asli.")
			}
			if m.confirmAction != "" {
				a.memberConfirmation(c)
			}
			if a.access.openInvite {
				// Siapkan divisi's Undang step lands on the open form.
				a.access.openInvite = false
				m.inviteOpen = a.memberCan(api.CapInvitationsManage) && !m.access.ReadOnly
			}
			if m.inviteOpen && a.memberCan(api.CapInvitationsManage) {
				a.memberInviteForm(c)
			}
			a.memberTable(c, phone)
			if len(m.members) > 0 {
				privacyNotice(c, "members", privacyMembersText)
			}
			if shared {
				a.sharedSpaceOthers(c, s)
			}
			a.memberAccessPanel(c)
			a.memberBottomPanel(c)
			a.memberRolesDialog(c)
			a.memberRevokeDialog(c)
		})
	})
}

// memberAction is a quiet text button of a row, as the canvas' "Ping".
func memberAction(c *ui.Context, text, label string, on bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(label)).Label(label).Tooltip(label).Height(30).Padding(0, 10).Radius(7).Center().TextColor(t.TextMuted)
	if on {
		b.Background(accentSoft(t)).TextColor(t.Text)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover).TextColor(t.Text)
	}
	b.FocusRing(b.FocusVisible()).Children(func() { ui.Text(c, text).FontSize(12) })
	return b
}

// memberActions are a row's Ping and its ⋯, which holds the rest: they
// fit the table's last column.
func (a *App) memberActions(c *ui.Context, member api.Member) {
	if canPing(a.selectedSpace()) && member.UserID != a.user.ID {
		if memberAction(c, "Ping", "Ping "+member.DisplayName, false).Shrink(0).Clicked() {
			a.pingMember(member.UserID)
		}
	}
	a.memberRowMenu(c, member)
}

// memberRowMenu is the row's ⋯: who it is for, then Ubah role & akses (for
// who may edit them), Lihat tugas, and Keluarkan… apart, for who may
// remove members (the drawer's removal dialog, with its check of active
// tasks).
func (a *App) memberRowMenu(c *ui.Context, member api.Member) {
	m := &a.access.members
	canEdit := a.memberCanEdit(member)
	canRemove := a.memberCan(api.CapMembersManage) && member.Role != api.RoleKadiv && !m.access.ReadOnly
	if a.selectedSpace() == nil && !canRemove && !canEdit {
		return
	}
	t := c.Theme()
	b := ui.ButtonBase(c.Key("row-more")).Label("Lainnya untuk "+member.DisplayName).Tooltip("Lainnya").Size(30, 30).Shrink(0).Center().Radius(7).TextColor(t.TextMuted)
	open := m.rowMenu == member.UserID
	if open || m.editing == member.UserID {
		b.Background(accentSoft(t)).TextColor(t.Text)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover).TextColor(t.Text)
	}
	b.FocusRing(b.FocusVisible()).Children(func() { ui.Icon(c, spaceIcon("more")).Size(16, 16) })
	if b.Clicked() {
		if open {
			m.rowMenu = id.Nil
		} else {
			m.rowMenu = member.UserID
		}
		open = !open
	}
	popover(c, b, &open, 248, func() {
		item := func(key, label, text, hint, icon string, danger, disabled bool) bool {
			e := ui.ButtonBase(c.Key(key)).Label(label).Row().FillWidth().MinHeight(40).Padding(6, 8).Gap(10).AlignItems(ui.Center).Radius(8).TextColor(t.Text).Disabled(disabled)
			ink := t.TextMuted
			if danger {
				e.TextColor(t.Danger)
				ink = t.Danger
			}
			if e.Hovered() {
				e.Background(t.SurfaceHover)
				if danger {
					e.Background(spaceMix(t.Danger, t.Surface, .88))
				}
			}
			clicked := e.Clicked()
			e.FocusRing(e.FocusVisible()).Children(func() {
				ui.Box(c).Size(28, 28).Shrink(0).Radius(7).Center().Background(t.SurfacePressed).Children(func() {
					ui.Icon(c, spaceIcon(icon)).Size(15, 15).TextColor(ink)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, text).FontSize(13).FontWeight(500).MaxLines(1)
					if hint != "" {
						ui.Text(c, hint).FontSize(11).TextColor(faint(t)).MaxLines(1)
					}
				})
			})
			return clicked
		}
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Padding(2, 4, 8, 4).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Margin(0, 0, 4, 0).Children(func() {
			avatar(c, member.DisplayName, 28)
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, member.DisplayName).FontSize(13).FontWeight(600).MaxLines(1)
				ui.Text(c, memberTitle(member)).FontSize(11).TextColor(faint(t)).MaxLines(1)
			})
		})
		if canEdit && item("menu-access", "Ubah akses "+member.DisplayName, "Ubah role & akses", "Role dasar, 45, kelompok, role kustom", "shield", false, m.busy) {
			m.rowMenu = id.Nil
			a.openMemberAccess(member)
		}
		if a.selectedSpace() != nil && item("menu-tasks", "Lihat tugas "+member.DisplayName, "Lihat tugas", "Board tugas, hanya miliknya", "board", false, false) {
			m.rowMenu = id.Nil
			a.showMemberTasks(member, id.Nil)
		}
		if canRemove {
			ui.Box(c).FillWidth().Height(1).Background(t.Border).Margin(4, 0)
			if item("menu-remove", "Keluarkan…", "Keluarkan…", "Dari divisi ini", "logout", true, m.busy) {
				m.rowMenu = id.Nil
				a.openMemberAccess(member)
				m.removeAsk = true
				a.loadMemberRemoveTasks(member)
			}
		}
	})
	if !open && m.rowMenu == member.UserID {
		m.rowMenu = id.Nil
	}
}

// memberRoleSummary is the short "Kewenangan role" of the bottom panel.
var memberRoleSummary = []struct{ role, text string }{
	{"Kadiv", "Semua, termasuk role, undangan, 45 dan bot."},
	{"45", "Operasional kadiv dan bot, tanpa role dan akses."},
	{"Pendamping", "Delegasi, tenggat, ping, tinjauan."},
	{"Anggota", "Tugas sendiri, komentar, ajukan bantuan."},
}

// memberBottomPanel is the canvas' bottom of the Anggota page (stage A4):
// "Undangan tertunda" (for who may invite) beside a short "Kewenangan
// role"; one above the other on a narrow screen.
func (a *App) memberBottomPanel(c *ui.Context) {
	t := c.Theme()
	invites := a.memberCan(api.CapInvitationsManage)
	row := ui.Column(c.Key("member-bottom")).FillWidth().MinWidth(0).Gap(12)
	wide := row.Bounds().W >= 760
	if wide {
		row.Row().AlignItems(ui.Start)
	}
	row.Children(func() {
		if invites {
			ui.Column(c.Key("bottom-invites")).Grow(1).FillWidth().MinWidth(0).Children(func() { a.memberInvitations(c) })
		}
		card := ui.Column(c.Key("bottom-roles")).FillWidth().MinWidth(0).Padding(14, 16).Gap(8).Radius(12).Background(t.Surface).Border(1, t.Border)
		if wide && invites {
			card.Width(340).Shrink(0)
		}
		card.Children(func() {
			ui.Text(c, "Kewenangan role").FontSize(13).Bold()
			for _, r := range memberRoleSummary {
				ui.Row(c.Key(r.role)).FillWidth().MinWidth(0).Gap(10).AlignItems(ui.Start).Children(func() {
					ui.Text(c, r.role).FontSize(12).FontWeight(600).Width(84).Shrink(0)
					ui.Text(c, r.text).FontSize(12).TextColor(t.TextMuted).LineHeight(1.5).Grow(1).MinWidth(0)
				})
			}
			for _, r := range a.access.members.roles {
				ui.Row(c.Key(r.ID)).FillWidth().MinWidth(0).Gap(10).AlignItems(ui.Start).Children(func() {
					ui.Text(c, r.Name).FontSize(12).FontWeight(600).Width(84).Shrink(0).MaxLines(2)
					ui.Text(c, customRoleSummary(r)).FontSize(12).TextColor(t.TextMuted).LineHeight(1.5).Grow(1).MinWidth(0)
				})
			}
			if a.memberCan(api.CapRolesManage) {
				if onbLink(c, "Kelola role kustom", "Kelola role kustom").Clicked() {
					a.openRoles()
				}
			}
		})
	})
}

// memberInviteForm is Undang anggota in the one create/edit sheet (audit
// F-01, F25), no longer a panel above the table.
func (a *App) memberInviteForm(c *ui.Context) {
	m := &a.access.members
	div := api.Division{}
	if d := a.memberDivisionInfo(); d != nil {
		div = *d
	}
	choices := markTakenChoices(inviteChoices(div.Slug == api.DivisionSlugBPH, a.memberCan(api.CapKadivManage), a.memberCan(api.CapRolesManage)), m.members, m.invitations)
	kadiv := ""
	for _, member := range m.members {
		if member.Role == api.RoleKadiv {
			kadiv = member.DisplayName
		}
	}
	target := inviteTarget(m.email)
	a.sideSheet(c, formSheet{
		key: "invite-sheet", title: "Undang anggota", context: div.Name + " · Anggota",
		dirty: strings.TrimSpace(m.email) != "", discard: "Buang undangan yang belum dikirim?",
		busy: m.busy, err: m.err, state: inviteFootText(m.email),
		submit: inviteSubmitLabel(choices, m.inviteChoice), icon: "send", blocked: target.req == nil,
		onSubmit: func() {
			target := inviteTarget(m.email)
			if target.req == nil {
				return
			}
			sent := inviteRequestFor(*target.req, m.inviteChoice)
			email := target.email
			a.memberWrite(api.CapInvitationsManage, "Undangan dikirim ke "+email+".", func(s WorkspaceAPI, p, d id.ID) error {
				_, err := s.Invite(context.Background(), p, d, sent)
				return err
			})
		},
		onClose: func() { m.inviteOpen, m.err = false, "" },
	}, func() {
		formSection(c, "Penerima", "Ketik NIM mahasiswa; undangan dikirim ke email kampusnya. Akun baru memverifikasi email sebelum bergabung.", func() {
			ui.Column(c).FillWidth().MinWidth(0).Gap(10).Children(func() {
				inviteFormFields(c, &m.email, &m.inviteChoice, choices, div.Name, kadiv, m.busy)
			})
		})
	})
}

// memberRevokeDialog asks once before Cabut: the link in the email stops
// working; the role the invitation had is named so nothing is a surprise.
func (a *App) memberRevokeDialog(c *ui.Context) {
	m := &a.access.members
	if !m.revokeOpen {
		return
	}
	inv := m.revokeInvite
	body := "Tautan di email " + inv.Email + " tidak bisa dipakai lagi. Undangan sebagai " + invitationRoleLabel(inv) + " ini hilang dari Undangan tertunda; untuk mengundang lagi, buat undangan baru."
	if confirmDialogView(c, &m.revokeOpen, confirmDialog{key: "revoke-invite", title: "Cabut undangan untuk " + inv.Email + "?", body: body, action: "Cabut undangan", busy: m.busy}) {
		target := inv.ID
		m.revokeOpen = false
		a.memberWrite(api.CapInvitationsManage, "Undangan dicabut.", func(s WorkspaceAPI, p, d id.ID) error { return s.RevokeInvitation(context.Background(), p, d, target) })
	}
}

// inviteTargetInfo is what the invite form would send for its input.
type inviteTargetInfo struct {
	req              *api.InviteRequest
	email            string // the address shown before sending
	warning, problem string
}

// inviteTarget reads the invite field: a NIM becomes the student address
// <NIM>@mail.unej.ac.id; a full email is sent as typed, with a warning when
// it is not a student address (lecturers and alumni have other emails).
func inviteTarget(input string) inviteTargetInfo {
	s := strings.TrimSpace(input)
	switch {
	case s == "":
		return inviteTargetInfo{}
	case !strings.Contains(s, "@"):
		if !api.ValidNIM(s) {
			return inviteTargetInfo{problem: "NIM hanya berisi angka, 8 sampai 20 digit. Untuk alamat lain, ketik email lengkap."}
		}
		return inviteTargetInfo{req: &api.InviteRequest{NIM: s}, email: api.StudentEmail(s)}
	}
	email := strings.ToLower(s)
	at := strings.LastIndexByte(email, '@')
	if at < 1 || at == len(email)-1 || !strings.Contains(email[at:], ".") || strings.ContainsAny(email, " ,;<>") {
		return inviteTargetInfo{problem: "Alamat email belum lengkap."}
	}
	out := inviteTargetInfo{req: &api.InviteRequest{Email: email}, email: email}
	if !api.IsStudentEmail(email) {
		out.warning = "Bukan email mahasiswa UNEJ (@" + api.StudentEmailDomain + "). Tetap bisa dikirim, misalnya untuk dosen atau alumni."
	}
	return out
}

// memberInvitations is the canvas' "Undangan tertunda" card: invitations
// still pending or expired, with resend and revoke.
func (a *App) memberInvitations(c *ui.Context) {
	t := c.Theme()
	m := &a.access.members
	var open []api.Invitation
	for _, inv := range m.invitations {
		if inv.Status == api.InvitationPending || inv.Status == api.InvitationExpired {
			open = append(open, inv)
		}
	}
	ui.Column(c).FillWidth().MinWidth(0).Padding(14, 16).Gap(8).Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Undangan tertunda").FontSize(13).Bold().Grow(1)
			ui.Text(c, fmt.Sprintf("%d undangan", len(open))).FontSize(11).TextColor(faint(t))
		})
		if len(open) == 0 {
			emptyState(c, "send", "Tidak ada undangan yang menunggu", "Undangan yang belum diterima muncul di sini sampai diterima, dicabut, atau kedaluwarsa.", "", nil)
		}
		for _, inv := range open {
			row := ui.Column(c.Key(inv.ID)).FillWidth().MinWidth(0).Gap(6).Padding(6, 0)
			wide := row.Bounds().W >= 560
			if wide {
				row.Row().AlignItems(ui.Center).Gap(12)
			}
			row.Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, inv.Email).FontSize(13).MaxLines(1).MinWidth(0).Shrink(1)
					role := invitationRoleLabel(inv)
					ui.Row(c.Key("inv-role")).Height(22).Padding(0, 8).Radius(6).AlignItems(ui.Center).Background(t.SurfacePressed).Shrink(0).Label("Diundang sebagai " + role).Children(func() {
						ui.Text(c, role).FontSize(12).TextColor(t.TextMuted).MaxLines(1)
					})
				})
				status := inviteStatus(inv, a.homeZone())
				if inv.BouncedAt != nil {
					// Amazon SES reported the email did not arrive: the NIM or
					// address is probably wrong. Sending again clears it.
					reason := inv.BounceReason
					if reason == "" {
						reason = "Email tidak sampai."
					}
					ui.Text(c, "Tidak terkirim · "+reason).FontSize(12).TextColor(t.Danger).MinWidth(0).MaxLines(2).Tooltip("Periksa NIM atau alamatnya. Bila salah, cabut lalu undang ulang; bila benar, kirim ulang.")
				} else {
					ui.Text(c, status).FontSize(12).TextColor(t.TextMuted).Shrink(0)
				}
				ui.Row(c).Gap(4).Shrink(0).Children(func() {
					if memberAction(c, "Kirim ulang", "Kirim ulang "+inv.Email+" sebagai "+invitationRoleLabel(inv), false).Disabled(m.busy).Clicked() {
						a.memberWrite(api.CapInvitationsManage, "Undangan dikirim ulang. Tautan sebelumnya tidak berlaku.", func(s WorkspaceAPI, p, d id.ID) error {
							_, err := s.ResendInvitation(context.Background(), p, d, inv.ID)
							return err
						})
					}
					if memberAction(c, "Cabut", "Cabut undangan "+inv.Email, false).Disabled(m.busy).Clicked() {
						m.revokeOpen, m.revokeInvite = true, inv
					}
				})
			})
		}
	})
}

// sharedSpaceOthers lists the people of a shared Space who are not in the
// division table shown, so "6 anggota" on the header and this page agree
// (QA rc.1 finding 3). Their directory stays with their own division.
func (a *App) sharedSpaceOthers(c *ui.Context, s *api.Space) {
	if a.chrome.members.space != s.ID || !a.chrome.members.loaded {
		return
	}
	shown := map[id.ID]bool{}
	for _, m := range a.access.members.members {
		shown[m.UserID] = true
	}
	others := []string{}
	for _, p := range a.chrome.members.items {
		if !shown[p.ID] {
			others = append(others, p.DisplayName)
		}
	}
	if len(others) == 0 {
		return
	}
	slices.Sort(others)
	names := []string{}
	for _, div := range s.Divisions {
		if div.ID != a.access.members.division {
			names = append(names, div.Name)
		}
	}
	t := c.Theme()
	ui.Column(c.Key("shared-others")).FillWidth().Gap(8).Padding(14).Radius(10).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Text(c, fmt.Sprintf("%d orang lain di %s", len(others), s.Name)).FontSize(14).Bold()
		muted(c, "Dari "+strings.Join(names, ", ")+". Role dan undangan mereka diatur di Space divisinya.").FontSize(12)
		ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
			for _, name := range others {
				ui.Row(c.Key(name)).Gap(6).AlignItems(ui.Center).Padding(4, 8).Radius(8).Background(t.Background).Children(func() {
					avatar(c, name, 22)
					ui.Text(c, name).FontSize(12).MaxLines(1)
				})
			}
		})
	})
}
