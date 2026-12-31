package appui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/birthday"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

func init() {
	birthdaySettingsRenderer = (*App).birthdaySettingsView
}

var birthdayLetterTokens = []waToken{{"{nama}", "Nama", "Nama orang yang berulang tahun."}}
var birthdayGroupTokens = []waToken{{"{daftar}", "Daftar", "Daftar ulang tahun untuk grup Kaderisasi."}}

// Keep only the fields owned by this form. Source and managers may change
// independently while the user edits a template.
type birthdaySettingsDraft struct {
	enabled, tomorrow, empty       bool
	clock, followUp, letter, group string
}

type birthdaySettingsForm struct {
	saved, draft birthdaySettingsDraft
}

func birthdayDraftFrom(s api.BirthdaySettings) birthdaySettingsDraft {
	return birthdaySettingsDraft{
		enabled: s.Enabled, tomorrow: s.Tomorrow, empty: s.Empty,
		clock: s.Time, followUp: s.FollowUp,
		letter: waFriendlyWith(birthdayLetterTokens, s.Letter),
		group:  waFriendlyWith(birthdayGroupTokens, s.GroupText),
	}
}

func (f birthdaySettingsDraft) settings(s api.BirthdaySettings) (api.BirthdaySettings, string) {
	s.Letter = waServerWith(birthdayLetterTokens, f.letter)
	s.GroupText = waServerWith(birthdayGroupTokens, f.group)
	if strings.TrimSpace(s.Letter) == "" {
		s.Letter = birthday.Defaults().Letter
	}
	if strings.TrimSpace(s.GroupText) == "" {
		s.GroupText = birthday.Defaults().GroupText
	}
	h, m, ok := timeutil.ParseClock(f.clock)
	if !ok {
		return s, "Isi jam pengingat dalam format JJ.MM."
	}
	s.Time = fmt.Sprintf("%02d:%02d", h, m)
	s.FollowUp = ""
	if strings.TrimSpace(f.followUp) != "" {
		h, m, ok = timeutil.ParseClock(f.followUp)
		if !ok {
			return s, "Periksa jam tindak lanjut atau pilih Lewati."
		}
		s.FollowUp = fmt.Sprintf("%02d:%02d", h, m)
		if s.FollowUp <= s.Time {
			return s, "Pilih jam tindak lanjut setelah jam pengingat."
		}
	}
	s.Enabled, s.Tomorrow, s.Empty = f.enabled, f.tomorrow, f.empty
	if !strings.Contains(s.Letter, "{nama}") {
		return s, "Sisipkan [Nama] di Birthday Letter."
	}
	if !strings.Contains(s.GroupText, "{daftar}") {
		return s, "Sisipkan [Daftar] di pengingat grup."
	}
	return s, ""
}

func birthdaySettingsSection(c *ui.Context, title, description string, body func()) {
	SettingSection(c, title, description, func() {
		ui.Column(c).FillWidth().MinWidth(0).Padding(14).Gap(10).Children(body)
	})
}

func (a *App) birthdaySettingsView(c *ui.Context, d api.BirthdayDashboard, submit func(api.BirthdayAction)) {
	s := d.Settings
	if !d.CanEdit {
		a.birthdaySettingsState = nil
		pageNotice(c, "lock", "Pengaturan ulang tahun", "Hanya pengelola yang dapat mengubah jadwal dan templat.")
		return
	}
	saved := birthdayDraftFrom(s)
	form, _ := a.birthdaySettingsState.(*birthdaySettingsForm)
	if form == nil || form.saved != saved {
		form = &birthdaySettingsForm{saved: saved, draft: saved}
		a.birthdaySettingsState = form
	}
	f := &form.draft
	SettingsBlock(c, func() {
		if !s.Enabled {
			birthdaySettingsSection(c, "Mulai pengingat ulang tahun", "Siapkan pengingat untuk periode ini.", func() {
				if s.Source == "sheets" {
					muted(c, "1. Sinkronkan Google Sheets dan periksa daftar ulang tahun. Pengurus dikecualikan.")
				} else {
					muted(c, "1. Periksa daftar ulang tahun di Space. Pengurus dikecualikan.")
				}
				muted(c, "2. Di Bot WhatsApp, pilih Hubungkan WhatsApp. Di HP divisi buka Perangkat tertaut, pilih Tautkan perangkat dan pindai QR. Pastikan status Terhubung, pilih grup Kaderisasi, lalu tunjuk petugas di tab PJ.")
				muted(c, "3. Atur jam dan periksa contoh pesan. Setelah jadwal lama berhenti, aktifkan pengingat lalu simpan.")
			})
		}
		SettingSection(c, "Jadwal pengingat", "Semua jam menggunakan WIB.", func() {
			SettingSwitch(c, "Pengingat otomatis", "Kirim pengingat ke grup WhatsApp Kaderisasi.", &f.enabled)
			ui.Column(c).FillWidth().Padding(14).Gap(10).Children(func() {
				a.clockField(c, "birthday-time", "Jam pengingat", &f.clock, true)
				a.clockField(c, "birthday-follow", "Jam tindak lanjut", &f.followUp, false)
				muted(c, "Kosongkan jam tindak lanjut jika tidak perlu mengingatkan lagi saat ucapan belum dikonfirmasi.")
			})
			SettingSwitch(c, "Sertakan besok", "Tampilkan juga yang berulang tahun besok.", &f.tomorrow)
			SettingSwitch(c, "Kabari saat daftar kosong", "Kirim kabar meski tidak ada yang berulang tahun.", &f.empty)
		})
		birthdaySettingsSection(c, "Templat pesan", "Pratinjau memakai nama contoh Rani dan tidak mengirim pesan. Kosongkan teks untuk memakai templat bawaan.", func() {
			a.waTemplateEditor(c, "birthday-letter", "Birthday Letter", &f.letter, birthdayLetterTokens, true, "", nil)
			a.waTemplateEditor(c, "birthday-group", "Pengingat grup", &f.group, birthdayGroupTokens, true, "", nil)
		})
		next, problem := f.settings(s)
		if problem != "" {
			ui.Text(c, problem).FontSize(13).TextColor(c.Theme().Danger)
		}
		ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
			if primarySpaceButton(c, "Simpan pengaturan", "check").Disabled(problem != "" || *f == saved || submit == nil).Clicked() {
				submit(api.BirthdayAction{Action: "settings", Settings: &next})
			}
			if SettingButton(c, "Batalkan perubahan", "").Disabled(*f == saved).Clicked() {
				*f = saved
			}
		})
		if strings.Contains(next.GroupText, "{daftar}") {
			SettingSection(c, "Contoh pengingat grup", "Contoh untuk satu orang hari ini.", func() {
				waBubble(c, strings.ReplaceAll(next.GroupText, "{daftar}", "Hari ini · Rani"), "", false)
			})
		}
		if strings.Contains(next.Letter, "{nama}") {
			birthdaySettingsSection(c, "Contoh Birthday Letter", "Ucapan untuk Rani.", func() {
				ui.Text(c, strings.ReplaceAll(next.Letter, "{nama}", "Rani")).FillWidth().FontSize(14).Selectable()
			})
		}
	})
}
