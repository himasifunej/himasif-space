package client

import (
	"context"
	"net/http"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// GetProker reads one proker (1.1).
func (c *Client) GetProker(ctx context.Context, pid id.ID) (api.Proker, error) {
	var out api.Proker
	err := c.do(ctx, http.MethodGet, "/api/prokers/"+pid.String(), nil, &out)
	return out, err
}

// UpdateProker renames a proker or changes its chair (its kadiv only).
func (c *Client) UpdateProker(ctx context.Context, pid id.ID, req api.ProkerRequest) (api.Proker, error) {
	var out api.Proker
	err := c.do(ctx, http.MethodPatch, "/api/prokers/"+pid.String(), req, &out)
	return out, err
}

// NoteTrash lists the deleted notes of a period the caller may restore.
func (c *Client) NoteTrash(ctx context.Context, period id.ID) ([]api.TrashedNote, error) {
	var out api.List[api.TrashedNote]
	err := c.do(ctx, http.MethodGet, "/api/periods/"+period.String()+"/notes/trash", nil, &out)
	return out.Items, err
}

// RestoreNote takes a note out of the trash.
func (c *Client) RestoreNote(ctx context.Context, nid id.ID) (api.Note, error) {
	var out api.Note
	err := c.do(ctx, http.MethodPost, "/api/notes/"+nid.String()+"/restore", nil, &out)
	return out, err
}

// UndoNoteEvent undoes an AI change to a note (note.ai.*), once.
func (c *Client) UndoNoteEvent(ctx context.Context, nid, eid id.ID) (api.Note, error) {
	var out api.NoteUndoResult
	err := c.do(ctx, http.MethodPost, "/api/notes/"+nid.String()+"/events/"+eid.String()+"/undo", nil, &out)
	return out.Note, err
}
