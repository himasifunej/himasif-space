package client

import (
	"context"
	"net/http"
	"strconv"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Knowledge returns Pengetahuan HIMASIF as it is now.
func (c *Client) Knowledge(ctx context.Context) (api.Knowledge, error) {
	var out api.Knowledge
	err := c.do(ctx, http.MethodGet, "/api/knowledge", nil, &out)
	return out, err
}

// SaveKnowledge saves a new version over req.BaseVersion.
func (c *Client) SaveKnowledge(ctx context.Context, req api.KnowledgeSave) (api.Knowledge, error) {
	var out api.Knowledge
	err := c.do(ctx, http.MethodPut, "/api/knowledge", req, &out)
	return out, err
}

// KnowledgeVersions lists the saved versions, newest first.
func (c *Client) KnowledgeVersions(ctx context.Context) ([]api.KnowledgeVersion, error) {
	var out api.List[api.KnowledgeVersion]
	err := c.do(ctx, http.MethodGet, "/api/knowledge/versions", nil, &out)
	return out.Items, err
}

// KnowledgeVersion returns one version with its text.
func (c *Client) KnowledgeVersion(ctx context.Context, v int) (api.KnowledgeVersion, error) {
	var out api.KnowledgeVersion
	err := c.do(ctx, http.MethodGet, "/api/knowledge/versions/"+strconv.Itoa(v), nil, &out)
	return out, err
}

// KnowledgeProposals lists the AI proposals waiting for a decision.
func (c *Client) KnowledgeProposals(ctx context.Context) ([]api.KnowledgeProposal, error) {
	var out api.List[api.KnowledgeProposal]
	err := c.do(ctx, http.MethodGet, "/api/knowledge/proposals", nil, &out)
	return out.Items, err
}

// DecideKnowledgeProposal accepts or rejects a proposal.
func (c *Client) DecideKnowledgeProposal(ctx context.Context, pid id.ID, accept bool, note string) (api.KnowledgeProposal, error) {
	action := "reject"
	if accept {
		action = "accept"
	}
	var out api.KnowledgeProposal
	err := c.do(ctx, http.MethodPost, "/api/knowledge/proposals/"+pid.String()+"/"+action, api.KnowledgeDecision{Note: note}, &out)
	return out, err
}

// AINeeds returns what members asked their AI that Space cannot do yet,
// over the last days days.
func (c *Client) AINeeds(ctx context.Context, days int) (api.AINeeds, error) {
	var out api.AINeeds
	err := c.do(ctx, http.MethodGet, "/api/ai-needs?days="+strconv.Itoa(days), nil, &out)
	return out, err
}
