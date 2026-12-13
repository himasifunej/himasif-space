package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
)

// legacySecretKey is where every desktop build up to 1.1.1 kept its
// session token, whatever its server. The stable server keeps it, so a
// token 1.1.0 saved still signs in after the update, and 1.1.0 reads the
// one this build saves.
const legacySecretKey = "session-token"

// stableAPIURL is the stable instance's API (ADR 0003): its token stays
// under legacySecretKey.
const stableAPIURL = "https://space.himasif.id"

// secretKeyFor is the credential store's key of the session token for
// the server at api. Builds for other servers (a dev build on spacedev, a
// local one) keep theirs apart, so a 401 from one no longer clears the
// other's token (owner's report, 1.1.2: a dev build signed the stable app
// out).
func secretKeyFor(api string) string {
	base := strings.TrimRight(strings.TrimSpace(api), "/")
	if u, err := url.Parse(base); err == nil && u.Host != "" {
		u.Scheme, u.Host = strings.ToLower(u.Scheme), strings.ToLower(u.Host)
		u.RawQuery, u.Fragment, u.User = "", "", nil
		base = strings.TrimRight(u.String(), "/")
	}
	if base == stableAPIURL {
		return legacySecretKey
	}
	key := legacySecretKey + "@" + base
	if len(key) > 200 || strings.ContainsRune(key, 0) {
		sum := sha256.Sum256([]byte(base))
		key = legacySecretKey + "@" + hex.EncodeToString(sum[:16])
	}
	return key
}
