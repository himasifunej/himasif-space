package client

import (
	"context"
	"net/http"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// AIConnections lists the AIs the member allowed that are in force
// (Pengaturan → Integrasi, ADR 0004).
func (c *Client) AIConnections(ctx context.Context) ([]api.AIConnection, error) {
	var out api.List[api.AIConnection]
	err := c.do(ctx, http.MethodGet, "/api/me/ai-connections", nil, &out)
	return out.Items, err
}

// CreateAIToken makes a personal token for the member's AI. The token is
// in the answer only: the server keeps its hash.
func (c *Client) CreateAIToken(ctx context.Context, req api.AITokenRequest) (api.AITokenCreated, error) {
	var out api.AITokenCreated
	err := c.do(ctx, http.MethodPost, "/api/me/ai-connections", req, &out)
	return out, err
}

// RevokeAIConnection disconnects one of the member's AIs.
func (c *Client) RevokeAIConnection(ctx context.Context, cid id.ID) error {
	return c.do(ctx, http.MethodDelete, "/api/me/ai-connections/"+cid.String(), nil, nil)
}

// AIScopeFit lists every scope an AI may get, with whether it fits the
// member's roles (GET /api/me/ai-scopes, Space 1.1). An older server
// answers 404.
func (c *Client) AIScopeFit(ctx context.Context) ([]api.AIScopeFit, error) {
	var out api.List[api.AIScopeFit]
	err := c.do(ctx, http.MethodGet, "/api/me/ai-scopes", nil, &out)
	return out.Items, err
}
