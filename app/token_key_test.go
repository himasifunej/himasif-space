package main

import (
	"strings"
	"testing"
)

// The stable server keeps the key of 1.1.0 and before, so its saved token
// still reads after the update; every other server has its own (a dev
// build on spacedev no longer clears the stable app's token on a 401).
func TestSecretKeyPerServer(t *testing.T) {
	for _, api := range []string{"https://space.himasif.id", "https://space.himasif.id/", " HTTPS://Space.Himasif.ID ", "https://space.himasif.id?x=1"} {
		if got := secretKeyFor(api); got != "session-token" {
			t.Errorf("%q: %q, want the 1.1.0 key", api, got)
		}
	}
	dev := secretKeyFor("https://spacedev.himasif.id")
	if dev != "session-token@https://spacedev.himasif.id" {
		t.Errorf("spacedev: %q", dev)
	}
	seen := map[string]string{}
	for _, api := range []string{"https://space.himasif.id", "https://spacedev.himasif.id", "https://space.tiyoouw.app",
		"http://localhost:8787", "http://localhost:8788", "http://space.himasif.id", "https://space.himasif.id/v2"} {
		k := secretKeyFor(api)
		if other, ok := seen[k]; ok {
			t.Errorf("%q and %q share %q", api, other, k)
		}
		seen[k] = api
		if k == "" || len(k) > 256 || strings.ContainsRune(k, 0) {
			t.Errorf("%q: key %q is not a valid secret key", api, k)
		}
	}
	if secretKeyFor("https://spacedev.himasif.id/") != dev {
		t.Error("a trailing slash changes the key")
	}
	long := secretKeyFor("https://" + strings.Repeat("a", 300) + ".test")
	if len(long) > 256 || long == secretKeyFor("https://"+strings.Repeat("b", 300)+".test") {
		t.Errorf("long server: %q", long)
	}
}
