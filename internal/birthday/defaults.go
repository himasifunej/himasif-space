package birthday

import (
	_ "embed"
	"github.com/himasifunej/himasif-space/internal/api"
)

//go:embed letter.txt
var letter string

func Defaults() api.BirthdaySettings {
	return api.BirthdaySettings{Time: "07:10", Tomorrow: true, Empty: true, Source: "sheets", Letter: letter, GroupText: "🎂 *PENGINGAT ULANG TAHUN*\n_Divisi Kaderisasi HIMASIF_\n\n{daftar}\n\nMohon diucapkan oleh pengurus Kaderisasi."}
}
