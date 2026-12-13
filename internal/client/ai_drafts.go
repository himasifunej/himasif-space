package client

import (
	"context"
	"net/http"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// AIDrafts lists what the member's AI prepared that waits for their Setuju
// or Tolak (Space 1.1). Servers before 1.1 answer 404.
func (c *Client) AIDrafts(ctx context.Context) ([]api.AIDraft, error) {
	var out api.List[api.AIDraft]
	err := c.do(ctx, http.MethodGet, "/api/me/ai-drafts", nil, &out)
	return out.Items, err
}

// DecideAIDraft settles a draft: action "setuju" carries it out as the
// member, "tolak" drops it.
func (c *Client) DecideAIDraft(ctx context.Context, did id.ID, action string) (api.AIDraftOutcome, error) {
	var out api.AIDraftOutcome
	err := c.do(ctx, http.MethodPost, "/api/me/ai-drafts/"+did.String()+"/decide", api.AIDraftDecision{Action: action}, &out)
	return out, err
}

// AIActions lists what the member's AIs did in the last 6 hours and was
// not undone (#125, Untukku). Servers before it answer 404.
func (c *Client) AIActions(ctx context.Context) ([]api.AIAction, error) {
	var out api.List[api.AIAction]
	err := c.do(ctx, http.MethodGet, "/api/me/ai-actions", nil, &out)
	return out.Items, err
}

// AIConnectionActions is one connection's Riwayat: its last 100 actions.
func (c *Client) AIConnectionActions(ctx context.Context, cid id.ID) ([]api.AIAction, error) {
	var out api.List[api.AIAction]
	err := c.do(ctx, http.MethodGet, "/api/me/ai-connections/"+cid.String()+"/actions", nil, &out)
	return out.Items, err
}

// UndoAIAction is Batalkan of one action.
func (c *Client) UndoAIAction(ctx context.Context, aid id.ID) (api.AIActionUndo, error) {
	var out api.AIActionUndo
	err := c.do(ctx, http.MethodPost, "/api/me/ai-actions/"+aid.String()+"/undo", nil, &out)
	return out, err
}

// UpdateAIConnection changes a connection, today "Selalu minta
// persetujuanku di Space".
func (c *Client) UpdateAIConnection(ctx context.Context, cid id.ID, req api.AIConnectionUpdate) (api.AIConnection, error) {
	var out api.AIConnection
	err := c.do(ctx, http.MethodPatch, "/api/me/ai-connections/"+cid.String(), req, &out)
	return out, err
}
