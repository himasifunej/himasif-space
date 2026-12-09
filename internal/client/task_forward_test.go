package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

func TestForwardTaskAndRemainingTasks(t *testing.T) {
	tid, pid, sid, uid, nid := id.New(), id.New(), id.New(), id.New(), id.New()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/tasks/" + tid.String() + "/forward":
			var req api.TaskForwardRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TargetSpaceID != sid || req.AssigneeID != uid {
				t.Errorf("forward body %+v %v", req, err)
			}
			writeJSON(w, 201, api.Task{ID: nid, ForwardedFrom: &api.TaskForwardLink{TaskID: tid, PeriodLabel: "2025/2026"}})
		case "GET /api/periods/" + pid.String() + "/remaining-tasks":
			writeJSON(w, 200, api.List[api.Task]{Items: []api.Task{{ID: tid, ForwardedTo: &api.TaskForwardLink{TaskID: nid}}}})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	c := New(server.URL)
	c.SetToken("task-session")
	got, err := c.ForwardTask(context.Background(), tid, api.TaskForwardRequest{TargetSpaceID: sid, AssigneeID: uid})
	if err != nil || got.ID != nid || got.ForwardedFrom == nil || got.ForwardedFrom.TaskID != tid {
		t.Fatalf("forward = %+v %v", got, err)
	}
	rest, err := c.RemainingTasks(context.Background(), pid)
	if err != nil || len(rest) != 1 || rest[0].ForwardedTo == nil || rest[0].ForwardedTo.TaskID != nid {
		t.Fatalf("remaining = %+v %v", rest, err)
	}
}
