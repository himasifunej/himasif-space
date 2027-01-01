package server

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	bday "github.com/himasifunej/himasif-space/internal/birthday"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

func TestBirthdayAccessRoles(t *testing.T) {
	pj, other := id.New(), id.New()
	cfg := bday.Defaults()
	cfg.Managers = []id.ID{other, pj}
	now := time.Date(2026, 12, 31, 17, 0, 0, 0, time.UTC).In(timeutil.Zone("Asia/Jakarta"))
	for _, tc := range []struct {
		name                  string
		sc                    scope
		manage, edit, confirm bool
	}{
		{"admin", scope{admin: true}, true, true, true},
		{"kadiv", scope{member: &store.Membership{Role: api.RoleKadiv}}, true, true, true},
		{"pj", scope{member: &store.Membership{UserID: pj}}, false, true, true},
		{"member", scope{member: &store.Membership{UserID: id.New()}}, false, false, true},
		{"monitor", scope{monitor: true}, false, false, false},
		{"removed", scope{}, false, false, false},
		{"closed", scope{admin: true, period: api.Period{Status: api.PeriodClosed}}, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := birthdayAccess(&tc.sc, cfg, now)
			if out.Today != "2027-01-01" || out.CanManage != tc.manage || out.CanEdit != tc.edit || out.CanConfirm != tc.confirm {
				t.Fatal("incorrect access or day")
			}
			for action, allowed := range map[string]bool{"settings": tc.edit, "managers": tc.manage, "confirm": tc.confirm, "sync": tc.manage, "promote": tc.manage, "savePerson": tc.manage, "deletePerson": tc.manage} {
				if allowed {
					continue
				}
				if err := applyBirthdayAction(context.Background(), nil, id.Nil, id.Nil, pj, out, api.BirthdayAction{Action: action}, now); err != errForbidden {
					t.Errorf("%s: %v", action, err)
				}
			}
		})
	}
}

func TestBirthdayAccessSettings(t *testing.T) {
	old := bday.Defaults()
	old.Source = "space"
	old.Managers = []id.ID{id.New(), id.New()}
	next := bday.Defaults()
	next.Managers = []id.ID{id.New()}
	next.FollowUp = "18:00"
	next.Enabled = true
	got, err := birthdaySettingsEdit(old, &next)
	if err != nil || got.Source != old.Source || !slices.Equal(got.Managers, old.Managers) || !got.Enabled || got.FollowUp != next.FollowUp {
		t.Fatal("settings did not preserve source and managers", err)
	}
	if _, err = birthdaySettingsEdit(old, nil); err == nil {
		t.Fatal("missing settings")
	}
	for _, change := range []func(*api.BirthdaySettings){
		func(c *api.BirthdaySettings) { c.Time = "24:00" },
		func(c *api.BirthdaySettings) { c.Time = "" },
		func(c *api.BirthdaySettings) { c.Time = "7:10" },
		func(c *api.BirthdaySettings) { c.FollowUp = "07:60" },
		func(c *api.BirthdaySettings) { c.FollowUp = "7:11" },
		func(c *api.BirthdaySettings) { c.FollowUp = c.Time },
		func(c *api.BirthdaySettings) { c.GroupText = "{nama}" },
		func(c *api.BirthdaySettings) { c.Letter = "{daftar}" },
	} {
		c := next
		change(&c)
		if _, err := birthdaySettingsEdit(old, &c); err == nil {
			t.Error("accepted invalid settings")
		}
	}
}

func TestBirthdayAccessInvalidConfirmation(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, timeutil.Zone("Asia/Jakarta"))
	for _, date := range []string{"", "2026-12-31", "2027-02-29", "01-01"} {
		a := api.BirthdayAction{Action: "confirm", PersonID: id.New(), Date: date}
		if err := applyBirthdayAction(context.Background(), nil, id.Nil, id.Nil, id.New(), api.BirthdayDashboard{CanConfirm: true}, a, now); err == nil {
			t.Errorf("accepted %q", date)
		}
	}
}
