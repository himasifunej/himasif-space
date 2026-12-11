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
