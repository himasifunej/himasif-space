package appui

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/authz"
)

// What a person may not do is said with who may, and whom to ask (audit
// H-07, F44–F47), in the words of internal/authz, which holds the rules
// the server enforces. A button the viewer cannot use says why on hover;
// a page they cannot open says so instead of "tidak ditemukan".

// deniedText is "Hanya kadiv atau Wakil kadiv (45) divisi ini yang bisa
// <action>. Minta izin ke kadiv divisimu."
func deniedText(capability, action string) string { return authz.Denied(capability, action) }

// noAccessPage is a known page the account may not open: its own title,
// what it is for, who may open it and whom to ask; never a 404.
func (a *App) noAccessPage(c *ui.Context, r *ui.Route, title, text string, extra func()) {
	r.Title(title)
	pageBody(c, title, func() {
		pageNotice(c, "lock", "Tidak punya akses", text)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			if extra != nil {
				extra()
			}
			if spaceButton(c, "Ke Untukku", "arrow", false).Border(1, c.Theme().Border).Clicked() {
				a.router.Replace(PathUntukku)
			}
		})
	})
}

// organizationDeniedText is the Organisasi page for anyone but the admin.
var organizationDeniedText = "Pengelolaan periode, penetapan kadiv, status divisi dan serah terima memakai akun admin organisasi. " + deniedText(api.CapKadivManage, "membuka halaman ini")

// monitoringDeniedText is Pemantauan for anyone without org.monitor.
var monitoringDeniedText = deniedText(api.CapOrgMonitor, "membuka Pemantauan")

// whoMay is "Hanya kadiv atau Wakil kadiv (45) divisi ini".
func whoMay(capability string) string { return authz.Ask(capability) }

// anySpaceCap reports whether the account may do capability in any Space
// it can write in this period.
func (a *App) anySpaceCap(capability string) bool {
	for _, s := range a.access.spaces {
		if !s.ReadOnly && slices.Contains(s.Capabilities, capability) {
			return true
		}
	}
	return false
}
