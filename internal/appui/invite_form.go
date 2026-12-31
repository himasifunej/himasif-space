package appui

import (
	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/api"
)

// The invite form with a role (canvas 41d6f8ca44ca, design #2 A): NIM or
// email, then, for who may give more than Anggota, what the invitation
// makes. Outside BPH the admin picks Anggota or Kadiv; in BPH the title
// (Ketua Umum for the admin, Sekretaris and Bendahara for the admin and
// the BPH kadiv, or Anggota BPH). A kadiv of another division sees no
// choice: they invite Anggota, as before. The server checks it all again
// (internal/server/invite_roles.go).

// inviteChoice is one option of the role picker.
type inviteChoice struct {
	key, label, hint string
	// taken says who holds the BPH title or is invited to it already
	// (markTakenChoices); a taken choice cannot be picked.
	taken string
}

// Choice keys: a built-in role, or a BPH title.
const (
	inviteChoiceMember = api.RoleMember
	inviteChoiceKadiv  = api.RoleKadiv
)

// inviteChoices are the options of the picker: none when the caller may
// only invite Anggota. kadiv is kadiv.manage (the admin), roles is
// roles.manage (the admin, a kadiv).
func inviteChoices(bph, kadiv, roles bool) []inviteChoice {
	if !bph {
		if !kadiv {
			return nil
		}
		return []inviteChoice{
			{key: inviteChoiceMember, label: "Anggota", hint: "Onboarding anggota: profil, WhatsApp, tur."},
			{key: inviteChoiceKadiv, label: "Kadiv", hint: "Onboarding kadiv + checklist Siapkan divisi."},
		}
	}
	if !roles {
		return nil
	}
	var out []inviteChoice
	for _, j := range api.Jabatan {
		if j.Role == api.RoleKadiv && !kadiv {
			continue
		}
		out = append(out, inviteChoice{key: j.Key, label: j.Name, hint: j.Summary})
	}
	return append(out, inviteChoice{key: inviteChoiceMember, label: "Anggota BPH", hint: "Seperti Anggota."})
}

// markTakenChoices marks the BPH titles that have a holder already: an
// active member with the title or a pending invitation for it. One title, one person; the
// server refuses a second one too (jabatanTaken).
func markTakenChoices(choices []inviteChoice, members []api.Member, invites []api.Invitation) []inviteChoice {
	out := make([]inviteChoice, len(choices))
	copy(out, choices)
	for i, ch := range out {
		j, ok := api.JabatanByKey(ch.key)
		if !ok {
			continue
		}
		for _, m := range members {
			if m.Jabatan == j.Key {
				out[i].taken = "Sudah dipegang " + m.DisplayName + "."
				break
			}
		}
		if out[i].taken != "" {
			continue
		}
		for _, inv := range invites {
			if inv.Jabatan == j.Key && inv.Status == api.InvitationPending {
				out[i].taken = "Undangan ke " + inv.Email + " masih menunggu."
				break
			}
		}
	}
	return out
}

// inviteRequestFor adds the chosen role to the request of the NIM field.
func inviteRequestFor(req api.InviteRequest, choice string) api.InviteRequest {
	switch {
	case choice == inviteChoiceKadiv:
		req.Role = api.RoleKadiv
	case choice != "" && choice != inviteChoiceMember:
		if _, ok := api.JabatanByKey(choice); ok {
			req.Jabatan = choice
		}
	}
	return req
}

// inviteChoiceMakesKadiv reports whether accepting makes a kadiv.
func inviteChoiceMakesKadiv(choice string) bool {
	if choice == inviteChoiceKadiv {
		return true
	}
	j, ok := api.JabatanByKey(choice)
	return ok && j.Role == api.RoleKadiv
}

// Who sees NIMs and WhatsApp numbers, as the server decides it (api.Member
// NIM: members.read, i.e. the division's members, the admin and a BPH
// monitor; api.Invitation: invitations.manage; WALinkStatus.Phone: only
// the account itself, masked).
const (
	privacyInviteText   = "NIM di undangan tertunda terlihat oleh kadiv divisi ini dan admin organisasi. Setelah bergabung, NIM terlihat oleh anggota divisinya, admin organisasi, dan BPH yang memegang izin pemantauan. Nomor WhatsApp tidak pernah ditampilkan ke orang lain."
	privacyMembersText  = "NIM terlihat oleh anggota divisi ini, admin organisasi, dan BPH yang memegang izin pemantauan. Nomor WhatsApp tidak ditampilkan ke siapa pun; yang terlihat hanya Tertaut atau Belum tertaut."
	privacyWhatsAppText = "Nomormu hanya terlihat olehmu, sebagian disamarkan. Anggota, kadiv, dan admin hanya melihat Tertaut atau Belum tertaut. Bot divisi memakai nomor ini untuk mengirim pengingat kepadamu."
)

// privacyNotice is the short "Siapa yang bisa melihat" note.
func privacyNotice(c *ui.Context, key, text string) {
	t := c.Theme()
	ui.Row(c.Key("privacy-" + key)).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Start).Label("Siapa yang bisa melihat").Children(func() {
		ui.Icon(c, spaceIcon("eye")).Size(14, 14).TextColor(t.TextMuted).Shrink(0).Margin(2, 0, 0, 0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, "Siapa yang bisa melihat").FontSize(12).FontWeight(600).TextColor(t.TextMuted)
			ui.Text(c, text).FontSize(12).TextColor(t.TextMuted).LineHeight(1.5)
		})
	})
}

// inviteFormView draws the NIM field, the role picker of choices and the
// send button, and returns the request to send when it was pressed.
// division names the division ("PSDM"); kadiv is its current kadiv's name,
// for the warning that they become Anggota.
func inviteFormView(c *ui.Context, input, choice *string, choices []inviteChoice, division, kadiv string, busy bool) *api.InviteRequest {
	inviteFormFields(c, input, choice, choices, division, kadiv, busy)
	target := inviteTarget(*input)
	var out *api.InviteRequest
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		// Its own line on a phone rather than squeezed beside the button.
		ui.Column(c).Grow(1).Basis(220).MinWidth(0).Children(func() {
			muted(c, inviteFootText(*input)).FontSize(12)
		})
		if primarySpaceButton(c, inviteSubmitLabel(choices, *choice), "send").Disabled(busy || target.req == nil).Clicked() && target.req != nil {
			req := inviteRequestFor(*target.req, *choice)
			out = &req
		}
	})
	return out
}

// inviteFootText is the line beside Kirim undangan: "email kampus" only
// for a NIM, whose address is the student one; a typed email is shown
// above it as it is.
func inviteFootText(input string) string {
	if t := inviteTarget(input); t.email != "" && !api.IsStudentEmail(t.email) {
		return "Dikirim ke email di atas. Berlaku 7 hari."
	}
	return "Dikirim ke email kampus. Berlaku 7 hari."
}

// inviteSubmitLabel is the invite's action: "Kirim undangan", or with
// the role when there is a choice.
func inviteSubmitLabel(choices []inviteChoice, choice string) string {
	if len(choices) > 0 {
		return "Kirim undangan sebagai " + inviteChoiceLabel(choices, choice)
	}
	return "Kirim undangan"
}

// inviteFormFields are the invite form's fields without its button, for
// a sheet whose foot sends it: the NIM or email with where it goes (or
// what is wrong with it) under it, the role, and who sees the NIM.
func inviteFormFields(c *ui.Context, input, choice *string, choices []inviteChoice, division, kadiv string, busy bool) {
	t := c.Theme()
	// Anggota until another role is picked, and again when the title
	// picked is taken meanwhile.
	if len(choices) > 0 && (!inviteChoiceValid(choices, *choice) || inviteChoiceTaken(choices, *choice) != "") {
		*choice = inviteChoiceMember
	}
	target := inviteTarget(*input)
	ui.TextInput(c.Key("invite-email"), input).Label("NIM atau email").Placeholder("Ketik NIM di sini… (mis. 232410101090)").FillWidth().MinWidth(0).Disabled(busy)
	switch {
	case target.problem != "":
		fieldError(c, target.problem)
	case target.email != "":
		ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
			ui.Icon(c, spaceIcon("send")).Size(14, 14).TextColor(t.TextMuted).Shrink(0)
			muted(c, "Dikirim ke").FontSize(12).Shrink(0)
			ui.Text(c, target.email).FontSize(12).FontWeight(600).MaxLines(1).MinWidth(0).Selectable()
		})
		if target.warning != "" {
			ui.Text(c, target.warning).FontSize(12).TextColor(t.Warning)
		}
	}
	if len(choices) > 0 {
		title := "Role di " + division
		if division == "BPH" {
			title = "Jabatan di BPH"
		}
		ui.Text(c, title).FontSize(12).FontWeight(600)
		ui.Column(c.Key("invite-roles")).FillWidth().MinWidth(0).Gap(6).Label(title).Children(func() {
			for _, ch := range choices {
				on := *choice == ch.key
				taken := ch.taken != ""
				label := "Undang sebagai " + ch.label
				if taken {
					label = ch.label + " tidak tersedia. " + ch.taken
				}
				b := ui.ButtonBase(c.Key("invite-role-"+ch.key)).Label(label).Row().FillWidth().MinWidth(0).MinHeight(44).Padding(8, 12).Gap(10).AlignItems(ui.Center).Radius(8).Border(1, t.Border).Disabled(busy || taken)
				switch {
				case taken:
					b.Opacity(.6)
				case on:
					b.Background(accentSoft(t)).BorderColor(spaceMix(t.Accent, t.Background, .45))
				case b.Hovered():
					b.Background(t.SurfaceHover)
				}
				if b.Clicked() && !taken {
					*choice = ch.key
				}
				b.FocusRing(b.FocusVisible()).Children(func() {
					ring := ui.Box(c).Size(16, 16).Radius(8).Border(1, t.TextMuted).Shrink(0).Center()
					if on {
						ring.BorderColor(t.Accent).Children(func() { ui.Box(c).Size(8, 8).Radius(4).Background(t.Accent) })
					}
					ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						ui.Text(c, ch.label).FontSize(13).FontWeight(600).MaxLines(1)
						if taken {
							ui.Text(c, ch.taken).FontSize(12).TextColor(t.Warning).MaxLines(3)
						} else {
							ui.Text(c, ch.hint).FontSize(12).TextColor(t.TextMuted).MaxLines(2)
						}
					})
				})
			}
		})
		if inviteChoiceMakesKadiv(*choice) && kadiv != "" {
			ui.Text(c, division+" sudah punya kadiv ("+kadiv+"). Kalau undangan ini diterima, kadiv lama jadi Anggota, sama seperti Organisasi › Kadiv.").FontSize(12).TextColor(t.Warning).LineHeight(1.5)
		}
	}
	privacyNotice(c, "invite", privacyInviteText)
}

func inviteChoiceValid(choices []inviteChoice, key string) bool {
	for _, ch := range choices {
		if ch.key == key {
			return true
		}
	}
	return false
}

func inviteChoiceTaken(choices []inviteChoice, key string) string {
	for _, ch := range choices {
		if ch.key == key {
			return ch.taken
		}
	}
	return ""
}

func inviteChoiceLabel(choices []inviteChoice, key string) string {
	for _, ch := range choices {
		if ch.key == key {
			return ch.label
		}
	}
	return "Anggota"
}

// invitationRoleLabel is the role an invitation shows in Undangan
// tertunda: "Kadiv", "Ketua Umum", "Anggota".
func invitationRoleLabel(inv api.Invitation) string {
	return api.InviteRoleLabel(inv.Role, inv.Jabatan)
}
