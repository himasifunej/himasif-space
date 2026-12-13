package server

import (
	"context"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/client"
)

// #133: an AI connected or disconnected outside Space (OAuth in ChatGPT,
// Putuskan on another device) wakes that member's streams with "ai", and
// nobody else's; an AI merely using Space (last_used_at) wakes no one.
func TestRealtimeAIConnectionEvents(t *testing.T) {
	o := newTaskOrg(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); o.srv.RunRealtime(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	deadline := time.Now().Add(5 * time.Second)
	for {
		o.srv.realtime.mu.Lock()
		ready := o.srv.realtime.ready
		o.srv.realtime.mu.Unlock()
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("listener never became ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	watch := func(token string) chan string {
		events := make(chan string, 16)
		c := client.New(o.url)
		c.SetToken(token)
		go func() {
			_ = c.WatchChanges(ctx, o.period.ID, [16]byte{}, func(event string) {
				if event != "heartbeat" {
					events <- event
				}
			})
		}()
		select {
		case e := <-events:
			if e != "ready" {
				t.Fatalf("first event %q", e)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("stream not flushed")
		}
		return events
	}
	expect := func(events chan string, want string) {
		t.Helper()
		select {
		case e := <-events:
			if e != want {
				t.Fatalf("event %q, want %q", e, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no %q event", want)
		}
	}
	quiet := func(events chan string, who string) {
		t.Helper()
		select {
		case e := <-events:
			t.Fatalf("%s heard %q", who, e)
		case <-time.After(200 * time.Millisecond):
		}
	}
	mine, theirs := watch(o.member), watch(o.peer)

	made := o.aiToken(o.member, "ChatGPT", api.ScopeRemindersRead)
	expect(mine, "ai")
	quiet(theirs, "another member")

	if _, err := o.st.DB().Exec(ctx, `update ai_connections set last_used_at=now() where id=$1`, made.Connection.ID); err != nil {
		t.Fatal(err)
	}
	quiet(mine, "a used connection")

	if c := o.call("DELETE", "/api/me/ai-connections/"+made.Connection.ID.String(), o.member, nil, nil); c != 204 && c != 200 {
		t.Fatalf("revoke %d", c)
	}
	expect(mine, "ai")
	quiet(theirs, "another member")
}
