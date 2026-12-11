package appui

import (
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// Pengaturan → Integrasi: the AIs a member allowed to work for them (ADR
// 0004, canvas "Space — Sambungkan ke AI", A+Ace). Today a personal token
// the member pastes in their AI's connect page; Izinkan over OAuth follows.

// IntegrationsAPI is what the page asks the server.
type IntegrationsAPI interface {
	AIConnections(context.Context) ([]api.AIConnection, error)
	CreateAIToken(context.Context, api.AITokenRequest) (api.AITokenCreated, error)
	RevokeAIConnection(context.Context, id.ID) error
}

var _ IntegrationsAPI = (*client.Client)(nil)

type integrationsUIState struct {
	loaded, loading, busy bool
	err, notice           string
	conns                 []api.AIConnection
	// The form of a new token.
	name         string
	write, tasks bool
	days         int
	// token is a token just made, shown once until the page is left.
	token     string
	tokenName string
	confirm   id.ID
}

func (a *App) integrationsService() (IntegrationsAPI, bool) {
	if c, ok := a.api.(*client.Client); ok {
		return c.AccountSession(), true
	}
	s, ok := a.api.(IntegrationsAPI)
	return s, ok
}

// runIntegrations loads the connections, then runs op (nil to only load).
func (a *App) runIntegrations(op func(IntegrationsAPI) (string, error)) {
	s, ok := a.integrationsService()
	if !ok {
		a.integrations.err = "Layanan integrasi belum tersedia."
		return
	}
	st := &a.integrations
	if st.loading || st.busy {
		return
	}
	gen := a.gen
	if op != nil {
		st.busy = true
	} else {
		st.loading = true
	}
	st.err, st.notice = "", ""
	a.async(func() func() {
		var notice string
		var err error
		if op != nil {
			notice, err = op(s)
		}
		var conns []api.AIConnection
		if err == nil {
			conns, err = s.AIConnections(context.Background())
		}
		return func() {
			if gen != a.gen {
				return
			}
			st.loading, st.busy = false, false
			if err != nil {
				st.err = a.failed(err)
				return
			}
			a.conn = connOnline
			st.conns, st.loaded, st.notice = conns, true, notice
		}
	})
}

func (a *App) createAIToken() {
	st := &a.integrations
	name := strings.TrimSpace(st.name)
	if name == "" {
		st.err = "Beri nama AI-nya dulu, misalnya Muse."
		return
	}
	scopes := []string{api.ScopeRemindersRead}
	if st.write {
		scopes = append(scopes, api.ScopeRemindersWrite)
	}
	if st.tasks {
		scopes = append(scopes, api.ScopeTasksRead)
	}
	req := api.AITokenRequest{Name: name, Scopes: scopes, Days: st.days}
	a.runIntegrations(func(s IntegrationsAPI) (string, error) {
		made, err := s.CreateAIToken(context.Background(), req)
		if err != nil {
			return "", err
		}
		a.update(func() {
			st.token, st.tokenName, st.name = made.Token, made.Connection.Name, ""
		})
		return "", nil
	})
}

// aiServerURL is the MCP address the member gives their AI.
func (a *App) aiServerURL() string {
	base := strings.TrimRight(a.ServerURL, "/")
	if base == "" {
		base = "https://space.tiyoouw.app"
	}
	return base + "/mcp"
}

var aiScopeLabels = map[string]string{
	api.ScopeRemindersRead:  "baca Pengingat",
	api.ScopeRemindersWrite: "buat dan ubah Pengingat",
	api.ScopeTasksRead:      "baca tugasku",
	api.ScopeTasksWrite:     "ubah tugas",
}

func aiScopesText(scopes []string) string {
	out := []string{}
	for _, s := range scopes {
		if l, ok := aiScopeLabels[s]; ok {
			out = append(out, l)
		} else {
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}

func (a *App) integrationsSettings(c *ui.Context) {
	st := &a.integrations
	if !st.loaded && !st.loading && st.err == "" {
		st.write, st.tasks, st.days = true, true, 90
		a.runIntegrations(nil)
	}
	t := c.Theme()
	settingsBody(c, "Sambungkan ke AI", "AI pribadimu (Muse, ChatGPT, Claude) boleh mengurus Pengingat pribadimu dan membaca tugasmu, atas namamu. Kamu bisa memutusnya kapan saja.", func() {
		if a.user.Kind == api.AccountOrganizationAdmin {
			pageNotice(c, "lock", "Tidak untuk akun admin", "Akun admin bersama tidak dapat disambungkan ke AI. Masuk dengan akun pribadimu.")
			return
		}
		if st.err != "" {
			pageNotice(c, "alert", "Belum berhasil", st.err)
		}
		if st.notice != "" {
			pageNotice(c, "check", "Selesai", st.notice)
		}
		blocked := st.busy || a.conn != connOnline
		if st.token != "" {
			pageSection(c, "Token untuk "+st.tokenName, "Salin sekarang: token ini hanya tampil sekali. Tempel di halaman sambungan AI-mu, jangan di chat.", func() {
				ui.Text(c.Key("ai-token"), st.token).FontSize(13).Selectable().MaxLines(2)
				ui.Row(c).Wrap().Gap(6).Children(func() {
					if primarySpaceButton(c.Key("copy-token"), "Salin token", "link").Clicked() {
						c.WriteClipboard(st.token)
						st.notice = "Token tersalin. Tempel di kolom token AI-mu."
					}
					if spaceButton(c.Key("token-done"), "Sudah kutempel", "check", false).Clicked() {
						st.token, st.tokenName = "", ""
					}
				})
			})
		}
		pageSection(c, "Alamat server MCP", "Isi di AI-mu saat menambah server MCP atau konektor, dengan cara masuk API key atau Bearer token.", func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c.Key("mcp-url"), a.aiServerURL()).FontSize(13).Selectable().Grow(1).MinWidth(0).MaxLines(1)
				if spaceButton(c.Key("copy-url"), "Salin", "link", false).Clicked() {
					c.WriteClipboard(a.aiServerURL())
					st.notice = "Alamat server tersalin."
				}
			})
			muted(c, "Dokumentasi untuk pengembang: "+strings.TrimSuffix(a.aiServerURL(), "/mcp")+"/developers")
		})
		pageSection(c, "Buat token", "Satu token untuk satu AI. Izin bisa dipersempit; AI tidak pernah bisa lebih dari hakmu di Space.", func() {
			ui.Field(c, "Nama AI", func() {
				ui.TextInput(c.Key("ai-name"), &st.name).Placeholder("Muse").Disabled(blocked)
			})
			ui.Text(c, "Izin").Bold()
			muted(c, "Selalu: baca Pengingat pribadimu.")
			ui.Row(c).Wrap().Gap(6).Children(func() {
				if spaceButton(c.Key("scope-write"), "Buat dan ubah Pengingat", "clock", st.write).Disabled(blocked).Clicked() {
					st.write = !st.write
				}
				if spaceButton(c.Key("scope-tasks"), "Baca tugasku", "check", st.tasks).Disabled(blocked).Clicked() {
					st.tasks = !st.tasks
				}
			})
			ui.Text(c, "Berlaku").Bold()
			ui.Row(c).Wrap().Gap(6).Children(func() {
				for _, d := range []struct {
					days  int
					label string
				}{{30, "30 hari"}, {90, "90 hari"}, {365, "1 tahun"}} {
					if spaceButton(c.Key(d.label), d.label, "calendar", st.days == d.days).Disabled(blocked).Clicked() {
						st.days = d.days
					}
				}
			})
			if primarySpaceButton(c.Key("make-token"), "Buat token", "lock").Disabled(blocked).Clicked() {
				a.createAIToken()
			}
		})
		pageSection(c, "Terhubung", "AI yang sedang boleh bekerja untukmu. Token juga berhenti saat kata sandimu diganti.", func() {
			if !st.loaded {
				muted(c, "Memuat…")
				return
			}
			if len(st.conns) == 0 {
				muted(c, "Belum ada AI yang terhubung.")
				return
			}
			loc := homeLoc()
			for _, conn := range st.conns {
				ui.Row(c.Key(conn.ID.String())).FillWidth().AlignItems(ui.Center).Gap(10).Padding(8, 0).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, conn.Name+" · …"+conn.TokenHint).Bold().MaxLines(1)
						line := aiScopesText(conn.Scopes)
						if conn.LastUsedAt != nil {
							line += " · terakhir dipakai " + timeutil.DateClock(*conn.LastUsedAt, loc)
						} else {
							line += " · belum dipakai"
						}
						if conn.ExpiresAt != nil {
							line += " · berlaku hingga " + timeutil.ShortDate(*conn.ExpiresAt, loc)
						}
						muted(c, line).FontSize(12)
					})
					if st.confirm == conn.ID {
						if dangerButton(c.Key("yes"), "Ya, putuskan", "close").Disabled(blocked).Clicked() {
							cid, name := conn.ID, conn.Name
							st.confirm = id.Nil
							a.runIntegrations(func(s IntegrationsAPI) (string, error) {
								return name + " sudah diputus. Ia tidak bisa lagi membaca atau mengubah apa pun.", s.RevokeAIConnection(context.Background(), cid)
							})
						}
						if spaceButton(c.Key("no"), "Batal", "", false).Clicked() {
							st.confirm = id.Nil
						}
					} else if spaceButton(c.Key("revoke"), "Putuskan", "close", false).Disabled(blocked).Clicked() {
						st.confirm = conn.ID
					}
				})
			}
		})
		if slices.ContainsFunc(st.conns, func(c api.AIConnection) bool { return c.LastUsedAt == nil }) {
			muted(c, "Belum dipakai? Coba minta AI-mu: \"ingatkan aku besok jam 9 ketemuan di sekre\".")
		}
	})
}
