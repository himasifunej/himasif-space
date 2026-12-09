package client

import (
	"context"
	"net/http"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// EnsureJabatanRoles creates BPH's title roles (Ketua Umum, Sekretaris,
// Bendahara) that are missing and returns BPH's custom roles.
func (c *Client) EnsureJabatanRoles(ctx context.Context, p, bph id.ID) ([]api.CustomRole, error) {
	var r api.List[api.CustomRole]
	err := c.do(ctx, http.MethodPost, divisionPath(p, bph)+"/roles/jabatan", nil, &r)
	return r.Items, err
}

// SetJabatan gives a BPH member a title, or "" to take it away.
func (c *Client) SetJabatan(ctx context.Context, p, bph, u id.ID, jabatan string) (api.Member, error) {
	var r api.Member
	err := c.do(ctx, http.MethodPut, divisionPath(p, bph)+"/members/"+u.String()+"/jabatan", api.SetJabatanRequest{Jabatan: jabatan}, &r)
	return r, err
}

// DivisionStatuses is the admin's table of how far each division of a
// period is set up.
func (c *Client) DivisionStatuses(ctx context.Context, p id.ID) (api.DivisionStatusList, error) {
	var r api.DivisionStatusList
	err := c.do(ctx, http.MethodGet, periodPath(p)+"/division-status", nil, &r)
	return r, err
}

// DivisionSetupStatus is one division's setup status, for its kadiv.
func (c *Client) DivisionSetupStatus(ctx context.Context, p, d id.ID) (api.DivisionStatus, error) {
	var r api.DivisionStatus
	err := c.do(ctx, http.MethodGet, divisionPath(p, d)+"/setup-status", nil, &r)
	return r, err
}
