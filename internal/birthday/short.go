package birthday

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"time"
)

var (
	phoneDigits = regexp.MustCompile("^62[1-9][0-9]{7,12}$")
	opaqueKey   = regexp.MustCompile("^[a-f0-9]{32}$")
	errShort    = errors.New("tautan ucapan belum tersedia")
)

// ShortLink sends contact details only to the organization's private endpoint.
// A failed request must not fall back to a public target containing a phone number.
func ShortLink(ctx context.Context, phone, letter string) (string, error) {
	return makeLink(ctx, http.DefaultTransport, os.Getenv("HIMASIF_BIRTHDAY_API_KEY"), os.Getenv("HIMASIF_BIRTHDAY_TOKEN"), phone, letter)
}

func makeLink(ctx context.Context, transport http.RoundTripper, key, token, phone, letter string) (string, error) {
	if key == "" || token == "" || !phoneDigits.MatchString(phone) || len(letter) == 0 {
		return "", errShort
	}
	payload, err := json.Marshal(map[string]string{"phone": phone, "letter": letter})
	if err != nil {
		return "", errShort
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://v2.himasif.id/api/shorten-birthday", bytes.NewReader(payload))
	if err != nil {
		return "", errShort
	}
	req.Header.Set("X-API-Key", key)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return "", errShort
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", errShort
	}
	var body struct {
		Key string `json:"key"`
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 1025))
	if err != nil || len(data) > 1024 || json.Unmarshal(data, &body) != nil || !opaqueKey.MatchString(body.Key) {
		return "", errShort
	}
	return "https://himasif.id/u/" + body.Key, nil
}
