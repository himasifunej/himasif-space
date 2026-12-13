package client

import (
	"context"
	"net/http"
	"net/url"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// SetNoteMeta changes a note's kind, visibility or proker (1.1).
func (c *Client) SetNoteMeta(ctx context.Context, nid id.ID, req api.NoteMetaRequest) (api.Note, error) {
	var out api.Note
	err := c.do(ctx, http.MethodPut, "/api/notes/"+nid.String()+"/meta", req, &out)
	return out, err
}

// ListProkers lists the prokers of a period (1.1).
func (c *Client) ListProkers(ctx context.Context, period id.ID) ([]api.Proker, error) {
	var out api.List[api.Proker]
	err := c.do(ctx, http.MethodGet, "/api/periods/"+period.String()+"/prokers", nil, &out)
	return out.Items, err
}

// CreateProker makes a proker and its main note (kadiv only).
func (c *Client) CreateProker(ctx context.Context, period id.ID, req api.ProkerRequest) (api.Proker, error) {
	var out api.Proker
	err := c.do(ctx, http.MethodPost, "/api/periods/"+period.String()+"/prokers", req, &out)
	return out, err
}

// PeriodNotes lists the notes of a period the caller may read, by kind
// ("none" for no kind), proker and text; empty filters are left out.
func (c *Client) PeriodNotes(ctx context.Context, period id.ID, kind string, proker *id.ID, q string) ([]api.Note, error) {
	path := "/api/periods/" + period.String() + "/notes"
	sep := "?"
	add := func(k, v string) {
		path += sep + k + "=" + url.QueryEscape(v)
		sep = "&"
	}
	if kind != "" {
		add("kind", kind)
	}
	if proker != nil {
		add("proker", proker.String())
	}
	if q != "" {
		add("q", q)
	}
	var out api.List[api.Note]
	err := c.do(ctx, http.MethodGet, path, nil, &out)
	return out.Items, err
}
