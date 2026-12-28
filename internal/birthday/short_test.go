package birthday

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestPrivateLink(t *testing.T) {
	for _, status := range []int{200, 301, 401, 429} {
		calls := 0
		rt := testTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.Host != "v2.himasif.id" || r.Method != "POST" || r.Header.Get("Authorization") == "" || r.Header.Get("X-API-Key") == "" {
				t.Fatal("wrong request")
			}
			return &http.Response{Header: http.Header{"Location": []string{"https://example.invalid"}}, StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"key":"0123456789abcdef0123456789abcdef"}`))}, nil
		})
		got, err := makeLink(context.Background(), rt, t.Name(), t.Name(), "620000000000", Defaults().Letter)
		if calls != 1 || (status == 200) != (err == nil) || (status != 200 && got != "") || (status == 200 && !strings.HasPrefix(got, "https://himasif.id/u/")) {
			t.Fatal(status)
		}
	}
}
