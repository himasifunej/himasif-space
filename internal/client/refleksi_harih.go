package client

import (
	"context"
	"net/http"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Refleksi periode and the hari-H list (#114).

func (c *Client) Reflections(ctx context.Context, periodID id.ID) (api.ReflectionOverview, error) {
	var out api.ReflectionOverview
	err := c.do(ctx, http.MethodGet, "/api/periods/"+periodID.String()+"/reflections", nil, &out)
	return out, err
}

func (c *Client) OpenReflectionRound(ctx context.Context, periodID id.ID, req api.ReflectionRoundRequest) (api.ReflectionRound, error) {
	var out api.ReflectionRound
	err := c.do(ctx, http.MethodPost, "/api/periods/"+periodID.String()+"/reflection-rounds", req, &out)
	return out, err
}

func (c *Client) UpdateReflectionRound(ctx context.Context, roundID id.ID, req api.ReflectionRoundUpdate) (api.ReflectionRound, error) {
	var out api.ReflectionRound
	err := c.do(ctx, http.MethodPatch, "/api/reflection-rounds/"+roundID.String(), req, &out)
	return out, err
}

func (c *Client) SubmitReflection(ctx context.Context, roundID id.ID, req api.ReflectionSubmit) (api.Reflection, error) {
	var out api.Reflection
	err := c.do(ctx, http.MethodPut, "/api/reflection-rounds/"+roundID.String()+"/mine", req, &out)
	return out, err
}

func (c *Client) ReflectionRecap(ctx context.Context, roundID id.ID) (api.ReflectionRecap, error) {
	var out api.ReflectionRecap
	err := c.do(ctx, http.MethodGet, "/api/reflection-rounds/"+roundID.String()+"/recap", nil, &out)
	return out, err
}

func (c *Client) RoundReflections(ctx context.Context, roundID id.ID) ([]api.Reflection, error) {
	var out api.List[api.Reflection]
	err := c.do(ctx, http.MethodGet, "/api/reflection-rounds/"+roundID.String()+"/reflections", nil, &out)
	return out.Items, err
}

func (c *Client) HariHLists(ctx context.Context, periodID, divisionID id.ID) ([]api.HariHList, error) {
	var out api.List[api.HariHList]
	err := c.do(ctx, http.MethodGet, "/api/periods/"+periodID.String()+"/divisions/"+divisionID.String()+"/harih", nil, &out)
	return out.Items, err
}

func (c *Client) CreateHariH(ctx context.Context, periodID, divisionID id.ID, req api.HariHListRequest) (api.HariHList, error) {
	var out api.HariHList
	err := c.do(ctx, http.MethodPost, "/api/periods/"+periodID.String()+"/divisions/"+divisionID.String()+"/harih", req, &out)
	return out, err
}

func (c *Client) HariH(ctx context.Context, listID id.ID) (api.HariHList, error) {
	var out api.HariHList
	err := c.do(ctx, http.MethodGet, "/api/harih/"+listID.String(), nil, &out)
	return out, err
}

func (c *Client) AddHariHItems(ctx context.Context, listID id.ID, items []api.HariHItemRequest) (api.HariHList, error) {
	var out api.HariHList
	err := c.do(ctx, http.MethodPost, "/api/harih/"+listID.String()+"/items", api.HariHItemsRequest{Items: items}, &out)
	return out, err
}

func (c *Client) CheckHariHItem(ctx context.Context, itemID id.ID, checked bool) (api.HariHList, error) {
	var out api.HariHList
	err := c.do(ctx, http.MethodPost, "/api/harih-items/"+itemID.String()+"/check", api.HariHCheck{Checked: checked}, &out)
	return out, err
}

func (c *Client) DeleteHariHItem(ctx context.Context, itemID id.ID) (api.HariHList, error) {
	var out api.HariHList
	err := c.do(ctx, http.MethodDelete, "/api/harih-items/"+itemID.String(), nil, &out)
	return out, err
}
