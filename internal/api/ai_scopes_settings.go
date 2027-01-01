package api

import "slices"

const (
	ScopeNotificationSettingsRead  = "settings:notifications:read"
	ScopeNotificationSettingsWrite = "settings:notifications:write"
	ScopeBirthdaySettingsRead      = "settings:birthday:read"
	ScopeBirthdaySettingsWrite     = "settings:birthday:write"
	ScopeWATemplatesRead           = "settings:whatsapp_templates:read"
	ScopeWATemplatesWrite          = "settings:whatsapp_templates:write"
)

func init() {
	AIScopeLabel[ScopeNotificationSettingsRead] = "Membaca jadwal Pengingat tugas divisi"
	AIScopeLabel[ScopeNotificationSettingsWrite] = "Menyiapkan perubahan jadwal Pengingat tugas divisi; pemilik menyetujui dulu"
	AIScopeLabel[ScopeBirthdaySettingsRead] = "Membaca pengaturan Ulang Tahun Kaderisasi"
	AIScopeLabel[ScopeBirthdaySettingsWrite] = "Menyiapkan perubahan Ulang Tahun Kaderisasi; pemilik menyetujui dulu"
	AIScopeLabel[ScopeWATemplatesRead] = "Membaca nama, sapaan, bahasa, dan templat pesan bot WhatsApp divisi"
	AIScopeLabel[ScopeWATemplatesWrite] = "Menyiapkan perubahan templat pesan bot WhatsApp divisi; pemilik menyetujui dulu"
	for _, scope := range []string{ScopeNotificationSettingsRead, ScopeNotificationSettingsWrite, ScopeBirthdaySettingsRead, ScopeBirthdaySettingsWrite, ScopeWATemplatesRead, ScopeWATemplatesWrite} {
		if !slices.Contains(AIScopesIssued, scope) {
			AIScopesIssued = append(AIScopesIssued, scope)
		}
	}
}
