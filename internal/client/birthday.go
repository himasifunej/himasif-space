package client

import (
	"context"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

func (c *Client) Birthdays(ctx context.Context, pid, did id.ID) (api.BirthdayDashboard, error) {
	var out api.BirthdayDashboard
	err := c.do(ctx, "GET", divisionPath(pid, did)+"/birthdays", nil, &out)
	return out, err
}
func (c *Client) BirthdayAction(ctx context.Context, pid, did id.ID, req api.BirthdayAction) (api.BirthdayDashboard, error) {
	var out api.BirthdayDashboard
	err := c.do(ctx, "POST", divisionPath(pid, did)+"/birthdays", req, &out)
	return out, err
}
