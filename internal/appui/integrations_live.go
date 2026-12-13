package appui

import (
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Integrasi kept fresh (#133). An AI is mostly connected outside Space:
// the member adds Space to ChatGPT or Claude and presses Izinkan on the
// page the AI opens, or ends a connection from another device. The list
// used to load once, so it kept showing what it had until Hubungkan AI
// was opened. Now it is asked for again:
//
//   - when the server says one of the member's AIs connected or
//     disconnected (the realtime stream's "ai" event, from a trigger on
//     ai_connections), on every device of the member;
//   - when Pengaturan → Integrasi is opened again, and when the window or
//     tab comes back to the front (Refocused);
//   - with the other data when the stream is down and the app polls.
//
// An AI that connected or disconnected elsewhere is told by Ace, from the
// island, or in a toast where there is none (the web).

// aiFreshAfter is how recent a connection must be to be told as new when
// no list was loaded before the server's word came.
const aiFreshAfter = 2 * time.Minute

// aiRefocusEvery is how long after a list the window's return asks again.
const aiRefocusEvery = 10 * time.Second

// tickIntegrations runs each frame: remember whether the page was drawn
// since the last frame, and ask for the list when it is stale.
func (a *App) tickIntegrations() {
	st := &a.integrations
	st.onPage, st.shown = st.shown, false
	if !st.stale || st.loading || st.busy || a.isAdmin() {
		return
	}
	if _, ok := a.integrationsService(); !ok {
		st.stale = false
		return
	}
	st.stale = false
	a.runIntegrations(nil)
}

// integrationsShown is called by the page each frame: opened again (not
// drawn the frame before) with a list already loaded, it asks again.
func (a *App) integrationsShown() {
	st := &a.integrations
	if !st.onPage && st.loaded {
		st.stale = true
	}
	st.shown = true
}

// aiHeard marks the list stale on the server's word that an AI of the
// member connected or disconnected.
func (a *App) aiHeard() {
	a.integrations.stale, a.integrations.heard = true, true
}

// Refocused is called by the platform when the window (desktop) or the
// tab (web) comes back to the front: the list is asked for again, at
// most every aiRefocusEvery, in case the stream missed a change.
func (a *App) Refocused() {
	st := &a.integrations
	if st.loaded && time.Since(st.loadedAt) >= aiRefocusEvery {
		st.stale = true
	}
}

// aiConnectionsChanged compares a new list with the last one and has Ace
// tell what changed elsewhere. refresh is false when the list follows a
// change made here (a key made, Putuskan), which says so itself; while
// Hubungkan AI is open its own step says Terhubung.
func (a *App) aiConnectionsChanged(conns []api.AIConnection, refresh bool) {
	st := &a.integrations
	now := time.Now()
	prev, had, heard := st.seen, st.seenSet, st.heard
	st.seen, st.seenSet, st.heard, st.loadedAt = make(map[id.ID]api.AIConnection, len(conns)), true, false, now
	for _, c := range conns {
		st.seen[c.ID] = c
	}
	if !refresh {
		return
	}
	var added, removed []string
	for _, c := range conns {
		if _, ok := prev[c.ID]; ok {
			continue
		}
		// Without a list before, only the server's word and a recent
		// connection say it is new, not merely not seen yet.
		if had || heard && now.Sub(c.CreatedAt) < aiFreshAfter {
			added = append(added, c.Name)
		}
	}
	for cid, c := range prev {
		if _, ok := st.seen[cid]; ok {
			continue
		}
		// One that ran out of time is not "diputus".
		if c.ExpiresAt != nil && !c.ExpiresAt.After(now) {
			continue
		}
		removed = append(removed, c.Name)
	}
	if !st.open {
		for _, name := range added {
			a.aiAnnounce(name+" terhubung ke Space", AceFaceHappy, true)
		}
	}
	for _, name := range removed {
		a.aiAnnounce(name+" diputus dari Space", "", false)
	}
}

// aiAnnounce has Ace say line from the island, or shows it in a toast
// where there is no island to say it.
func (a *App) aiAnnounce(line, face string, good bool) {
	if a.Ace != nil && a.Ace.Say(line, face) {
		return
	}
	if good {
		a.toast(line, nil)
	} else {
		a.toastInfoText(line)
	}
}
