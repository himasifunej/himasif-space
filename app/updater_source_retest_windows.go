//go:build space_update_retest

package main

import (
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/himasifunej/himasif-space/internal/update"
)

// Linker settings for the Windows retest builds. An ordinary build has
// neither this configuration nor its trust roots.
var retestFeedBase, retestTLSCert, retestSigningPublicKey string

func updateSource(client *http.Client) desktopUpdateSource {
	source := desktopUpdateSource{
		feedURL:       func(string) string { return "" },
		keys:          func() []ed25519.PublicKey { return nil },
		forcedChannel: update.ChannelRC,
	}
	base, err := url.Parse(retestFeedBase)
	if err != nil || base.Scheme != "https" || base.User != nil || base.RawQuery != "" ||
		base.Fragment != "" || !strings.HasSuffix(base.Path, "/") {
		return source
	}
	ip, err := netip.ParseAddr(base.Hostname())
	if err != nil || !netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
		return source
	}
	certBytes, err := base64.StdEncoding.DecodeString(retestTLSCert)
	if err != nil {
		return source
	}
	cert, err := x509.ParseCertificate(certBytes)
	if err != nil || cert.VerifyHostname(base.Hostname()) != nil {
		return source
	}
	key, err := base64.StdEncoding.DecodeString(retestSigningPublicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return source
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	client.Transport = &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}}
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return errors.New("update: retest feed must not redirect")
	}
	source.feedURL = func(channel string) string { return base.String() + channel + ".json" }
	source.keys = func() []ed25519.PublicKey { return []ed25519.PublicKey{key} }
	return source
}
