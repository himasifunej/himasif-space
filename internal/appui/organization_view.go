package appui

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// organizationTabs are the tabs of Pengaturan organisasi.
var organizationTabs = []struct{ name, icon string }{{"Periode", "calendar"}, {"Kadiv", "users"}, {"Status divisi", "check"}, {"Serah terima", "archive"}, {"Pemantauan", "eye"}}

func (a *App) organizationAdminView(c *ui.Context) {
	if !a.isAdmin() {
		pageBody(c, "Pengaturan organisasi", func() {
			pageNotice(c, "lock", "Tidak punya akses", organizationDeniedText)
		})
		return
	}
	a.ensureOrganization()
	pageBody(c, "Pengaturan organisasi", func() {
		a.periodLine(c)
		muted(c, "Siapkan kepengurusan berikutnya sambil menjaga riwayat periode sebelumnya.")
		tabs := func() {
			for _, tab := range organizationTabs {
				if spaceButton(c.Key(tab.name), tab.name, tab.icon, a.organization.tab == tab.name).Clicked() {
					a.cancelOrganizationConfirmation()
					a.organization.tab = tab.name
				}
			}
		}
		if isMobile(c) {
			// On a phone the tabs wrap: scrolled sideways, Serah terima
			// and Pemantauan were out of sight (demo 1.0.5 #4).
			ui.Row(c.Key("org-tabs")).FillWidth().Gap(6).Wrap().AlignItems(ui.Center).Children(tabs)
		} else {
			ui.ScrollHorizontal(c).FillWidth().Height(46).Shrink(0).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(tabs)
			})
		}
		if a.organization.err != "" {
			pageNotice(c, "alert", "Permintaan belum berhasil", a.organization.err)
		}
		if a.organization.notice != "" {
			pageNotice(c, "check", "Perubahan tersimpan", a.organization.notice)
		}
		if a.organization.loading {
			muted(c, "Memuat data administrasi dari server…")
		}
		if a.organization.busy {
			muted(c, "Menyimpan perubahan ke server…")
		}
		if a.conn != connOnline {
			pageNotice(c, "wifi", "Tidak terhubung", "Data terakhir dapat dibaca. Perubahan administrasi memerlukan koneksi dan belum dikirim ke cloud.")
		}
		if spaceButton(c, "Muat ulang administrasi", "refresh", false).Disabled(a.organization.loading || a.organization.busy).Clicked() {
			a.loadOrganization()
		}
		if cf := a.organization.confirm; cf != nil && cf.action == "close" {
			a.organizationCloseDialog(c)
		} else if cf != nil {
			a.organizationConfirmationView(c)
		}
		switch a.organization.tab {
		case "Kadiv":
			a.organizationKadivView(c)
		case "Pemantauan":
			a.organizationMonitorView(c)
		case "Status divisi":
			a.organizationStatusView(c)
		case "Serah terima":
			a.organizationHandoverView(c)
		default:
			a.organizationPeriodsView(c)
		}
	})
}

func (a *App) organizationPeriodsView(c *ui.Context) {
	if a.periodsErr != "" {
		pageNotice(c, "alert", "Periode belum dapat dimuat", a.periodsErr)
	}
	if p := a.period(); p != nil {
		pageSection(c, "Periode terpilih", "Ganti periode dari pemilih di sidebar untuk mengelola kepengurusan lain.", func() {
			pagePeriodCard(c, *p)
			if warning := periodDateWarning(*p, periodToday()); warning != "" {
				pageNotice(c, "alert", "Periksa tanggal periode", warning)
			}
			switch p.Status {
			case api.PeriodPreparing:
				muted(c, "Aktivasi tidak menutup periode lain. Penutupan periode lama dilakukan terpisah.")
				if spaceButton(c, "Aktifkan periode", "check", true).FillWidth().Disabled(a.organizationWriteBlocked()).Clicked() {
					a.requestOrganizationAction("activate", id.Nil)
				}
			case api.PeriodClosed:
				pageNotice(c, "lock", "Periode ditutup", "Data periode ini hanya dapat dibaca. Periode baru tetap dapat disiapkan melalui formulir di bawah.")
			}
		})
	} else if !a.periodsLoading && a.periodsErr == "" {
		pageEmpty(c, "calendar", "Belum ada periode", "Siapkan periode pertama untuk mulai menyusun kepengurusan.")
	}
	a.organizationPeriodCreate(c)
	a.organizationDangerZone(c)
}

// organizationDangerZone is the bottom of Periode: Tutup periode, apart
// from Buat periode (audit F09), behind a dialog that asks for the
// period's label.
func (a *App) organizationDangerZone(c *ui.Context) {
	p := a.period()
	if p == nil || p.Status == api.PeriodClosed {
		return
	}
	t := c.Theme()
	ui.Column(c.Key("danger-zone")).FillWidth().MinWidth(0).Margin(12, 0, 0, 0).Radius(12).Border(1, spaceMix(t.Danger, t.Border, .45)).Label("Zona bahaya").Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(12, 16).BorderWidth(0, 0, 1, 0).BorderColor(spaceMix(t.Danger, t.Border, .45)).Children(func() {
			ui.Icon(c, spaceIcon("alert")).Size(16, 16).TextColor(t.Danger)
			ui.Text(c, "Zona bahaya").FontSize(13).FontWeight(600).TextColor(t.Danger)
		})
		ui.Row(c).FillWidth().Wrap().Gap(12).AlignItems(ui.Center).Padding(14, 16).Children(func() {
			ui.Column(c).Grow(1).Basis(240).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, "Tutup periode "+p.Label).FontSize(14).Bold()
				muted(c, "Semua Space periode ini menjadi hanya baca. Tidak bisa dibuka kembali.").FontSize(12)
			})
			if outlineButton(c.Key("close-period"), "Tutup periode…", "archive", false).Disabled(a.organizationWriteBlocked()).Clicked() {
				a.requestOrganizationAction("close", id.Nil)
			}
		})
	})
}

// organizationCloseDialog asks once before Tutup periode: Batal, or type
// the period's label to enable the red button.
func (a *App) organizationCloseDialog(c *ui.Context) {
	cf := a.organization.confirm
	label := a.organizationPeriodName(cf.period)
	ok := confirmDialogView(c, &cf.open, confirmDialog{
		key:         "close-period",
		title:       "Tutup periode " + label + "?",
		body:        "Semua Space periode ini menjadi hanya baca dan periode tidak bisa dibuka kembali. Data dan riwayat tetap tersimpan di Arsip.",
		action:      "Tutup periode",
		confirmText: label,
		typed:       &cf.typed,
		busy:        a.organization.busy,
		blocked:     a.organizationWriteBlocked(),
	})
	if ok {
		a.applyOrganizationConfirmation()
		return
	}
	if !cf.open && !a.organization.busy {
		a.organization.confirm = nil
	}
}

func (a *App) organizationPeriodCreate(c *ui.Context) {
	if a.organization.create == nil {
		if spaceButton(c, "Buat periode", "plus", true).FillWidth().Disabled(a.organizationWriteBlocked() || a.divisionsLoading || a.divisionsErr != "").Clicked() {
			a.beginPeriod()
		}
		if a.divisionsErr != "" {
			pageNotice(c, "alert", "Struktur divisi belum dapat dimuat", a.divisionsErr)
		}
		return
	}
	d := a.organization.create
	pageSection(c, "Periode baru", "Periode dimulai dalam persiapan. Anggota, role dan pekerjaan periode lama tidak disalin otomatis.", func() {
		ui.Column(c).FillWidth().MinWidth(0).Gap(13).Disabled(a.organizationWriteBlocked()).Children(func() {
			taskInput(c, "period-label", "Nama periode *", &d.label)
			taskInput(c, "period-start", "Tanggal mulai *", &d.start)
			taskInput(c, "period-end", "Tanggal selesai *", &d.end)
			muted(c, "Gunakan YYYY-MM-DD untuk kedua tanggal, misalnya 2026-11-01.").FontSize(11)
			if warning := periodDraftWarning(d, periodToday()); warning != "" {
				pageNotice(c, "alert", "Periksa tanggal periode", warning)
			}
			taskInput(c, "period-zone", "Zona waktu periode *", &d.zone)
			muted(c, "Misalnya Asia/Jakarta. Tanggal tanpa jam tetap disimpan sebagai tanggal.").FontSize(11)
			ui.Text(c, "Divisi dalam periode *").FontSize(12).Bold()
			if len(a.divisions) == 0 {
				muted(c, "Struktur divisi belum tersedia. Muat ulang sebelum membuat periode.")
			}
			for _, div := range a.divisions {
				selected := d.divisions[div.ID]
				icon := "plus"
				if selected {
					icon = "check"
				}
				if spaceButton(c.Key(div.ID), div.Name, icon, selected).FillWidth().Clicked() {
					d.divisions[div.ID] = !selected
				}
			}
			muted(c, "Pilih setidaknya satu divisi. Medhum dibuat bila Humas dan Mediatek sama-sama dipilih.").FontSize(11)
		})
		if spaceButton(c, "Simpan periode baru", "check", true).FillWidth().Disabled(a.organizationWriteBlocked()).Clicked() {
			a.savePeriod()
		}
		if spaceButton(c, "Batal membuat periode", "close", false).FillWidth().Disabled(a.organization.busy).Clicked() {
			a.organization.create = nil
		}
	})
}

func (a *App) organizationKadivView(c *ui.Context) {
	if !a.organization.loaded {
		pageEmpty(c, "users", "Data pengurus belum tersedia", "Muat ulang administrasi untuk memilih kadiv dari akun pribadi yang terverifikasi.")
		return
	}
	divisions := a.organizationDivisions()
	if len(divisions) == 0 {
		pageEmpty(c, "users", "Belum ada divisi yang dapat dikelola", "Pilih periode yang struktur divisinya sudah tersedia.")
		return
	}
	pageSection(c, "Divisi periode ini", "Penetapan berlaku untuk divisi dan periode yang dipilih.", func() {
		for _, d := range divisions {
			if spaceButton(c.Key(d.ID), d.Name, "users", a.organization.division == d.ID).FillWidth().Disabled(a.organization.busy).Clicked() {
				a.selectOrganizationDivision(d.ID)
			}
		}
	})
	o := &a.organization
	if o.division == id.Nil {
		return
	}
	if !o.membersLoaded && !o.membersLoading && o.membersErr == "" {
		a.loadOrganizationMembers(o.division)
	}
	pageSection(c, "Kepengurusan "+a.organizationDivisionName(o.division), "Anggota, undangan dan role operasional dapat dikelola dari tab Anggota pada Space divisi.", func() {
		if o.membersLoading {
			muted(c, "Memuat kepengurusan divisi…")
		}
		if o.membersErr != "" {
			pageNotice(c, "alert", "Kepengurusan belum dapat dimuat", o.membersErr)
		}
		if spaceButton(c, "Muat ulang kepengurusan", "refresh", false).FillWidth().Disabled(o.membersLoading || o.busy).Clicked() {
			a.loadOrganizationMembers(o.division)
		}
		if !o.membersLoaded {
			return
		}
		pending := organizationOpenInvites(o.invitations)
		if len(o.members) == 0 && len(pending) == 0 {
			emptyState(c, "users", "Belum ada pengurus", "Divisi ini belum punya anggota atau kadiv. Undang pengurus atau tetapkan kadiv di bawah.", "", nil)
		}
		for _, member := range o.members {
			ui.Column(c.Key(member.UserID)).FillWidth().MinWidth(0).Gap(3).Padding(7, 0).Children(func() {
				ui.Text(c, member.DisplayName).FontSize(13).Bold()
				muted(c, memberTitle(member)).FontSize(11)
			})
		}
		a.organizationInvitations(c, pending)
	})
	if !a.organizationPeriodWritable() {
		pageNotice(c, "lock", "Kepengurusan hanya baca", "Kadiv pada periode yang telah ditutup tidak dapat diganti.")
		return
	}
	a.organizationInviteView(c)
	pageSection(c, "Tetapkan kadiv", "Pilih akun pribadi aktif dengan email terverifikasi. Akun yang belum menjadi anggota akan ditambahkan pada divisi ini.", func() {
		blocked := a.organizationWriteBlocked() || !o.membersLoaded || o.membersLoading
		label := "Pilih akun kadiv"
		if o.kadivUser != id.Nil {
			label = a.organizationUserName(o.kadivUser)
		}
		b := spaceButton(c, label, "user", o.kadivUser != id.Nil).FillWidth().Disabled(blocked)
		if b.Clicked() {
			o.userOpen = !o.userOpen
		}
		popover(c, b, &o.userOpen, 340, func() {
			ui.Text(c, "Akun calon kadiv").Bold()
			count := 0
			ui.Scroll(c).FillWidth().MaxHeight(240).Children(func() {
				ui.Column(c).FillWidth().MinWidth(0).Gap(5).Children(func() {
					for _, u := range o.users {
						if u.Kind != api.AccountPerson || !u.EmailVerified || u.DisabledAt != nil {
							continue
						}
						count++
						choice := ui.ButtonBase(c.Key(u.ID)).Label("Pilih kadiv " + u.DisplayName).Column().AlignItems(ui.Start).FillWidth().MinWidth(0).Padding(10).Gap(4).Radius(7).Disabled(blocked)
						if choice.Hovered() {
							choice.Background(c.Theme().SurfaceHover)
						}
						choice.FocusRing(choice.FocusVisible()).Children(func() {
							ui.Text(c, u.DisplayName).FontSize(13)
							muted(c, u.Email).FontSize(11)
						})
						if choice.Clicked() {
							a.cancelOrganizationConfirmation()
							o.kadivUser, o.userOpen = u.ID, false
						}
					}
				})
			})
			if count == 0 {
				muted(c, "Belum ada akun aktif dan terverifikasi yang dapat dipilih.")
			}
		})
		muted(c, "Kadiv lama tetap menjadi anggota. Akses privat tidak berpindah; jika masih ada 45 aktif, kadiv asli perlu mencopotnya terlebih dahulu.")
		if spaceButton(c, "Tinjau penetapan kadiv", "shield", true).FillWidth().Disabled(blocked || o.kadivUser == id.Nil).Clicked() {
			a.requestOrganizationAction("kadiv", o.kadivUser)
		}
	})
}

func (a *App) organizationHandoverView(c *ui.Context) {
	o := &a.organization
	if !o.loaded || o.handoverDraft == nil {
		pageEmpty(c, "archive", "Checklist belum dapat dimuat", "Muat ulang administrasi untuk membaca atau mengisi serah terima periode ini.")
		return
	}
	d := o.handoverDraft
	blocked := a.organizationWriteBlocked() || !a.organizationPeriodWritable()
	if !a.organizationPeriodWritable() {
		pageNotice(c, "lock", "Checklist hanya baca", "Periode telah ditutup. Catatan serah terima yang tersimpan tetap dapat dibaca.")
	}
	pageSection(c, "Checklist serah terima", "Catat penanggung jawab dan tindak lanjut. Menyimpan checklist tidak menutup periode atau menyalin tugas secara otomatis.", func() {
		if o.handover.UpdatedAt != nil {
			zone := "Asia/Jakarta"
			if p := a.period(); p != nil && p.TimeZone != "" {
				zone = p.TimeZone
			}
			muted(c, "Terakhir disimpan "+taskTimestamp(*o.handover.UpdatedAt, zone)).FontSize(11)
		} else {
			muted(c, "Checklist belum pernah disimpan.").FontSize(11)
		}
		label := "Tanpa periode penerus"
		if d.successor != id.Nil {
			label = a.organizationPeriodName(d.successor)
		}
		ui.Text(c, "Periode penerus (opsional)").FontSize(12).Bold()
		b := spaceButton(c, label, "calendar", d.successor != id.Nil).FillWidth().Disabled(blocked)
		if b.Clicked() {
			o.successorOpen = !o.successorOpen
		}
		popover(c, b, &o.successorOpen, 310, func() {
			if spaceButton(c, "Tanpa periode penerus", "close", d.successor == id.Nil).FillWidth().Disabled(blocked).Clicked() {
				d.successor, o.successorOpen = id.Nil, false
			}
			for _, p := range a.periods {
				if p.ID == o.period || p.Status == api.PeriodClosed {
					continue
				}
				if spaceButton(c.Key(p.ID), p.Label, "calendar", p.ID == d.successor).FillWidth().Disabled(blocked).Clicked() {
					d.successor, o.successorOpen = p.ID, false
				}
			}
		})
		ui.Column(c).FillWidth().MinWidth(0).Gap(14).Disabled(blocked).Children(func() {
			taskLongInput(c, "handover-incoming", "Pengurus dan kadiv baru", &d.incoming)
			taskLongInput(c, "handover-custodian", "Pengelola akun admin organisasi", &d.custodian)
			taskLongInput(c, "handover-bot", "Pengelolaan bot", &d.bot)
			taskLongInput(c, "handover-archive", "Rencana izin arsip", &d.archive)
			taskLongInput(c, "handover-remaining", "Pekerjaan tersisa / alasan tidak ada *", &d.remaining)
		})
		if spaceButton(c, "Simpan checklist serah terima", "check", true).FillWidth().Disabled(blocked || strings.TrimSpace(d.remaining) == "").Clicked() {
			a.saveHandover()
		}
	})
	pageSection(c, "Serah terima akun admin", "Perubahan kata sandi, email dan pengelola akun bersama dilakukan melalui pengaturan akun, terpisah dari checklist periode.", func() {
		if spaceButton(c, "Buka serah terima akun admin", "user", false).FillWidth().Disabled(o.busy).Clicked() {
			a.chrome.settingsTab = "Akun"
			a.chrome.settingsDetail = true
			a.navigate(PathPengaturan)
		}
	})
}

// organizationConfirmationView asks once before Aktifkan periode or
// Tetapkan kadiv, in the one ConfirmDialog over the page, where the click
// was (audit F50); never a card that scrolls the page.
func (a *App) organizationConfirmationView(c *ui.Context) {
	cf := a.organization.confirm
	if cf == nil {
		return
	}
	var title, detail, label string
	switch cf.action {
	case "activate":
		title = "Aktifkan periode " + a.organizationPeriodName(cf.period) + "?"
		detail = "Periode ini menjadi aktif. Periode lain tetap mengikuti statusnya sampai ditutup secara terpisah."
		for _, p := range a.periods {
			if p.ID == cf.period {
				p.Status = api.PeriodActive
				if warning := periodDateWarning(p, periodToday()); warning != "" {
					detail += " " + warning
				}
			}
		}
		label = "Aktifkan periode"
	case "kadiv":
		title = "Tetapkan " + a.organizationUserName(cf.user) + " sebagai kadiv?"
		detail = "Divisi " + a.organizationDivisionName(cf.division) + " · periode " + a.organizationPeriodName(cf.period) + ". Kadiv lama tetap menjadi anggota; pengingat dan objek privatnya tidak diwariskan."
		label = "Tetapkan kadiv"
	default:
		return
	}
	cf.open = true
	if confirmDialogView(c, &cf.open, confirmDialog{
		key: "organization-" + cf.action, title: title, body: detail,
		action: label, icon: "check", safe: true,
		busy: a.organization.busy, blocked: a.organizationWriteBlocked(),
	}) {
		a.applyOrganizationConfirmation()
		return
	}
	if !cf.open {
		a.cancelOrganizationConfirmation()
	}
}

// organizationInviteView is "Undang pengurus" (design #2 A): an
// invitation to the selected division as Anggota or Kadiv, or in BPH with
// a title. For who has no account yet; an account that exists is made
// kadiv below.
func (a *App) organizationInviteView(c *ui.Context) {
	o := &a.organization
	var div api.Division
	for _, d := range a.organizationDivisions() {
		if d.ID == o.division {
			div = d
		}
	}
	kadiv := ""
	for _, m := range o.members {
		if m.Role == api.RoleKadiv {
			kadiv = m.DisplayName
		}
	}
	pageSection(c, "Undang pengurus "+div.Name, "Untuk yang belum punya akun Space. Pilih role yang didapat saat undangan diterima.", func() {
		ui.Column(c.Key("org-invite")).FillWidth().MinWidth(0).Gap(10).Children(func() {
			choices := markTakenChoices(inviteChoices(div.Slug == api.DivisionSlugBPH, true, true), o.members, o.invitations)
			if req := inviteFormView(c, &o.inviteInput, &o.inviteChoice, choices, div.Name, kadiv, a.organizationWriteBlocked()); req != nil {
				a.organizationInvite(*req)
			}
			if o.inviteSent != "" {
				pageNotice(c, "check", "Undangan terkirim", o.inviteSent)
			}
		})
	})
}

// organizationOpenInvites are the invitations still to be accepted:
// pending or expired (expired ones can be sent again).
func organizationOpenInvites(all []api.Invitation) []api.Invitation {
	var out []api.Invitation
	for _, inv := range all {
		if inv.Status == api.InvitationPending || inv.Status == api.InvitationExpired {
			out = append(out, inv)
		}
	}
	return out
}

// organizationInvitations is Kepengurusan's "Undangan tertunda": who was
// invited as what, until when, with Kirim ulang and Cabut (the API of the
// Anggota tab, for the admin who holds invitations.manage everywhere).
func (a *App) organizationInvitations(c *ui.Context, open []api.Invitation) {
	o := &a.organization
	t := c.Theme()
	if len(open) == 0 {
		return
	}
	writable := a.organizationPeriodWritable()
	ui.Text(c, fmt.Sprintf("Undangan tertunda · %d", len(open))).FontSize(12).FontWeight(600).Margin(8, 0, 0, 0)
	for _, inv := range open {
		inv := inv
		ui.Column(c.Key("inv-"+inv.ID.String())).FillWidth().MinWidth(0).Gap(4).Padding(7, 0).Children(func() {
			ui.Row(c).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, inv.Email).FontSize(13).Bold().MaxLines(1).MinWidth(0).Shrink(1).Selectable()
				role := invitationRoleLabel(inv)
				ui.Row(c.Key("role")).Height(22).Padding(0, 8).Radius(6).AlignItems(ui.Center).Background(t.SurfacePressed).Shrink(0).Label("Diundang sebagai " + role).Children(func() {
					ui.Text(c, role).FontSize(12).TextColor(t.TextMuted).MaxLines(1)
				})
			})
			if inv.BouncedAt != nil {
				reason := inv.BounceReason
				if reason == "" {
					reason = "Email tidak sampai."
				}
				ui.Text(c, "Tidak terkirim · "+reason).FontSize(11).TextColor(t.Danger).MaxLines(2)
			} else {
				muted(c, inviteStatus(inv, a.homeZone())).FontSize(11)
			}
			if !writable {
				return
			}
			ui.Row(c).Gap(4).Wrap().Children(func() {
				blocked := a.organizationWriteBlocked()
				if memberAction(c, "Kirim ulang", "Kirim ulang "+inv.Email+" sebagai "+invitationRoleLabel(inv), false).Disabled(blocked).Clicked() {
					a.organizationInvitationWrite("Undangan ke "+inv.Email+" dikirim ulang. Tautan sebelumnya tidak berlaku.", func(s WorkspaceAPI, p, d id.ID) error {
						_, err := s.ResendInvitation(context.Background(), p, d, inv.ID)
						return err
					})
				}
				if memberAction(c, "Cabut", "Cabut undangan "+inv.Email, false).Disabled(blocked).Clicked() {
					o.revoke = &inv
				}
			})
		})
	}
	if inv := o.revoke; inv != nil {
		open := true
		body := "Tautan di email " + inv.Email + " tidak bisa dipakai lagi. Undangan sebagai " + invitationRoleLabel(*inv) + " ini hilang dari Undangan tertunda; untuk mengundang lagi, buat undangan baru."
		if confirmDialogView(c, &open, confirmDialog{key: "org-revoke-invite", title: "Cabut undangan untuk " + inv.Email + "?", body: body, action: "Cabut undangan", busy: o.busy}) {
			target, email := inv.ID, inv.Email
			o.revoke = nil
			a.organizationInvitationWrite("Undangan ke "+email+" dicabut.", func(s WorkspaceAPI, p, d id.ID) error {
				return s.RevokeInvitation(context.Background(), p, d, target)
			})
		} else if !open {
			o.revoke = nil
		}
	}
}
