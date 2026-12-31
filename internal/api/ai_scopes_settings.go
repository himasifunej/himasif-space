package api

import "slices"

const (
	ScopeNotificationSettingsRead  = "settings:notifications:read"
	ScopeNotificationSettingsWrite = "settings:notifications:write"
	ScopeBirthdaySettingsRead      = "settings:birthday:read"
	ScopeBirthdaySettingsWrite     = "settings:birthday:write"
)

func init() {
	AIScopeLabel[ScopeNotificationSettingsRead] = "Membaca jadwal Pengingat tugas divisi"
	AIScopeLabel[ScopeNotificationSettingsWrite] = "Menyiapkan perubahan jadwal Pengingat tugas divisi; pemilik menyetujui dulu"
	AIScopeLabel[ScopeBirthdaySettingsRead] = "Membaca pengaturan Ulang Tahun Kaderisasi"
	AIScopeLabel[ScopeBirthdaySettingsWrite] = "Menyiapkan perubahan Ulang Tahun Kaderisasi; pemilik menyetujui dulu"
	for _, scope := range []string{ScopeNotificationSettingsRead, ScopeNotificationSettingsWrite, ScopeBirthdaySettingsRead, ScopeBirthdaySettingsWrite} {
		if !slices.Contains(AIScopesIssued, scope) {
			AIScopesIssued = append(AIScopesIssued, scope)
		}
	}
}
