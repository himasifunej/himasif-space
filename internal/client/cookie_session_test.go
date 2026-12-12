package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

type mapStorage struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (s *mapStorage) Read(k string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.m[k]; ok {
		return v, nil
	}
	return nil, errors.New("missing")
}
func (s *mapStorage) Write(k string, v []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[k] = v
	return nil
}
func (s *mapStorage) Delete(k string) error { s.mu.Lock(); delete(s.m, k); s.mu.Unlock(); return nil }

// The web client, whose session is the server's cookie, sends the app's
// header and no bearer; its offline cache knows the browser's session and
// forgets which account it was at Keluar.
func TestCookieSessionClient(t *testing.T) {
	user := api.User{ID: id.New(), Email: "ani@contoh.test"}
	var seen []http.Header
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Clone())
		mu.Unlock()
		switch r.URL.Path {
		case "/api/me":
			json.NewEncoder(w).Encode(user)
		case "/api/auth/logout":
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()
	st := &mapStorage{m: map[string][]byte{}}
	c := New(srv.URL)
	c.CookieSession = true
	c.Offline = NewOfflineRepository(st)
	u, err := c.Me(context.Background())
	if err != nil || u.ID != user.ID {
		t.Fatal(u, err)
	}
	if h := seen[0]; h.Get(RequestHeader) != "1" || h.Get("Authorization") != "" {
		t.Fatalf("headers %v", h)
	}
	c.offlineIdentify(user)
	if ns := c.offlineNamespace(); ns == "" {
		t.Fatal("no offline namespace for the cookie session")
	}
	if err := c.Logout(context.Background()); err != nil {
		t.Fatal(err)
	}
	c2 := New(srv.URL)
	c2.CookieSession = true
	c2.Offline = NewOfflineRepository(st)
	if ns := c2.offlineNamespace(); ns != "" {
		t.Fatalf("signed-out browser still maps to %q", ns)
	}
	// A bearer still goes as before (the desktop).
	d := New(srv.URL)
	d.SetToken("tok")
	d.Me(context.Background())
	if h := seen[len(seen)-1]; h.Get("Authorization") != "Bearer tok" {
		t.Fatalf("desktop headers %v", h)
	}
}
