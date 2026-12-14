package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBootstrapperURLBesideTheNSISInstaller(t *testing.T) {
	nsis := "https://github.com/himasifunej/himasif-space/releases/download/v1.2.0/space-setup-1.2.0-amd64.exe"
	if got := bootstrapperURL(nsis, "1.2.0"); got != "https://github.com/himasifunej/himasif-space/releases/download/v1.2.0/Pasang-Space-1.2.0.exe" {
		t.Errorf("bootstrapperURL = %q", got)
	}
	for _, c := range [][2]string{{nsis, "1.2.1"}, {"https://example.com/setup.exe", "1.2.0"}, {nsis, ""}} {
		if got := bootstrapperURL(c[0], c[1]); got != "" {
			t.Errorf("bootstrapperURL(%q, %q) = %q; only the release's own name", c[0], c[1], got)
		}
	}
}

// /unduh/windows gives installer C where the release has it, and the NSIS
// installer of an older release that has none.
func TestDownloadPrefersInstallerC(t *testing.T) {
	has := map[string]bool{"/v1.2.0/Pasang-Space-1.2.0.exe": true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || !has[r.URL.Path] {
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	nsis := srv.URL + "/v1.2.0/space-setup-1.2.0-amd64.exe"
	if got := preferBootstrapper(ctx, srv.Client(), nsis, "1.2.0"); got != srv.URL+"/v1.2.0/Pasang-Space-1.2.0.exe" {
		t.Errorf("a release with installer C gives %q", got)
	}
	old := srv.URL + "/v1.1.2/space-setup-1.1.2-amd64.exe"
	if got := preferBootstrapper(ctx, srv.Client(), old, "1.1.2"); got != old {
		t.Errorf("a release without it gives %q", got)
	}
	srv.Close()
	if got := preferBootstrapper(ctx, srv.Client(), nsis, "1.2.0"); got != nsis {
		t.Errorf("GitHub not answering gives %q; the NSIS installer still downloads", got)
	}
}
