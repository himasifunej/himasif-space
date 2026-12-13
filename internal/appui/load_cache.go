package appui

import (
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// loadCache keeps what a Space last showed, in memory, so going back to it
// shows that at once and refreshes behind it instead of a skeleton (the
// owner's 1.0.7 report: switching Spaces jumped). It belongs to one
// session: a new login (App.gen) starts it empty.
type loadCache struct {
	gen int
	// tasks are the tasks of a Space, or the account's own (personal).
	tasks map[taskCacheKey][]api.Task
	// people are the people of a Space, for the members chip.
	people map[id.ID][]api.PersonRef
}

type taskCacheKey struct {
	scope    id.ID
	personal bool
}

// cache is the session's load cache, emptied when the session changed.
func (a *App) cache() *loadCache {
	if a.loads.gen != a.gen || a.loads.tasks == nil {
		a.loads = loadCache{gen: a.gen, tasks: map[taskCacheKey][]api.Task{}, people: map[id.ID][]api.PersonRef{}}
	}
	return &a.loads
}
