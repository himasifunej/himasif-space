package birthday

import (
	"context"
	"encoding/json"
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
		got, err := makeLink(context.Background(), rt, t.Name(), t.Name(), "628000000000", Defaults().Letter)
		if calls != 1 || (status == 200) != (err == nil) || (status != 200 && got != "") || (status == 200 && !strings.HasPrefix(got, "https://himasif.id/u/")) {
			t.Fatal(status)
		}
	}
}

func TestBirthdayPrivateLinkWithMetaAndCustomURL(t *testing.T) {
	var gotBody map[string]any
	var gotURL string
	rt := testTransport(func(r *http.Request) (*http.Response, error) {
		gotURL = r.URL.String()
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &gotBody); err != nil {
			t.Fatal(err)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"key":"0123456789abcdef0123456789abcdef"}`)),
		}, nil
	})
	meta := LinkMeta{
		RecipientName: "Budi Santoso",
		Cohort:        "2025",
		CallbackURL:   "https://space.himasif.id/api/internal/birthdays/link-event",
		CallbackToken: "signed.token",
	}
	got, err := makeLinkWithMeta(
		context.Background(),
		rt,
		"https://staging.himasif.id/api/shorten-birthday",
		"api-key",
		"shared-token",
		"628123456789",
		"Halo Budi",
		meta,
	)
	if err != nil || got != "https://himasif.id/u/0123456789abcdef0123456789abcdef" {
		t.Fatalf("got (%q, %v)", got, err)
	}
	if gotURL != "https://staging.himasif.id/api/shorten-birthday" {
		t.Fatalf("unexpected URL: %q", gotURL)
	}
	if gotBody["phone"] != "628123456789" || gotBody["letter"] != "Halo Budi" ||
		gotBody["recipient_name"] != "Budi Santoso" || gotBody["cohort"] != "2025" ||
		gotBody["callback_url"] != meta.CallbackURL || gotBody["callback_token"] != meta.CallbackToken {
		t.Fatalf("unexpected payload: %+v", gotBody)
	}

	// Empty metadata omits optional fields for backwards compatibility.
	gotBody = nil
	if _, err := makeLinkWithMeta(context.Background(), rt, "", "api-key", "shared-token", "628123456789", "Halo", LinkMeta{}); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"recipient_name", "cohort", "callback_url", "callback_token"} {
		if _, exists := gotBody[field]; exists {
			t.Fatalf("expected %q to be omitted when empty: %+v", field, gotBody)
		}
	}
}
