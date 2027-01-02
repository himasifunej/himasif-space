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
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
)

const defaultShortLinkURL = "https://v2.himasif.id/api/shorten-birthday"

var (
	phoneDigits = regexp.MustCompile("^62[1-9][0-9]{7,12}$")
	opaqueKey   = regexp.MustCompile("^[a-f0-9]{32}$")
	errShort    = errors.New("tautan ucapan belum tersedia")
)

// LinkMeta carries optional display and callback tracking metadata sent to the
// private short-link endpoint alongside phone and letter. Older Laravel
// endpoints safely ignore unknown fields.
type LinkMeta struct {
	RecipientName string `json:"recipient_name,omitempty"`
	Cohort        string `json:"cohort,omitempty"`
	CallbackURL   string `json:"callback_url,omitempty"`
	CallbackToken string `json:"callback_token,omitempty"`
}

// LinkCallbackConfig instructs Message to attach signed callback metadata for
// each recipient's private link.
type LinkCallbackConfig struct {
	PeriodID    id.ID
	DivisionID  id.ID
	CallbackURL string
	Secret      string
}

type linkMetaCtxKey struct{}
type linkCallbackCtxKey struct{}

// WithLinkMeta attaches optional short-link metadata to ctx for ShortLink.
func WithLinkMeta(ctx context.Context, meta LinkMeta) context.Context {
	return context.WithValue(ctx, linkMetaCtxKey{}, meta)
}

// LinkMetaFromContext reads optional short-link metadata attached to ctx.
func LinkMetaFromContext(ctx context.Context) (LinkMeta, bool) {
	if ctx == nil {
		return LinkMeta{}, false
	}
	v, ok := ctx.Value(linkMetaCtxKey{}).(LinkMeta)
	return v, ok
}

// WithLinkCallback attaches callback signing configuration to ctx for Message.
func WithLinkCallback(ctx context.Context, cfg LinkCallbackConfig) context.Context {
	return context.WithValue(ctx, linkCallbackCtxKey{}, cfg)
}

// LinkCallbackFromContext reads callback signing configuration from ctx.
func LinkCallbackFromContext(ctx context.Context) (LinkCallbackConfig, bool) {
	if ctx == nil {
		return LinkCallbackConfig{}, false
	}
	v, ok := ctx.Value(linkCallbackCtxKey{}).(LinkCallbackConfig)
	return v, ok
}

type shortLinkPayload struct {
	Phone         string `json:"phone"`
	Letter        string `json:"letter"`
	RecipientName string `json:"recipient_name,omitempty"`
	Cohort        string `json:"cohort,omitempty"`
	CallbackURL   string `json:"callback_url,omitempty"`
	CallbackToken string `json:"callback_token,omitempty"`
}

// ShortLink sends contact details only to the organization's private endpoint.
// A failed request must not fall back to a public target containing a phone number.
func ShortLink(ctx context.Context, phone, letter string) (string, error) {
	meta, _ := LinkMetaFromContext(ctx)
	return ShortLinkWithMeta(ctx, phone, letter, meta)
}

// ShortLinkWithMeta sends phone, letter, and optional tracking/display metadata
// to the organization's private birthday short-link endpoint.
func ShortLinkWithMeta(ctx context.Context, phone, letter string, meta LinkMeta) (string, error) {
	apiURL := strings.TrimSpace(os.Getenv("HIMASIF_BIRTHDAY_API_URL"))
	if apiURL == "" {
		apiURL = defaultShortLinkURL
	}
	return makeLinkWithMeta(
		ctx,
		http.DefaultTransport,
		apiURL,
		os.Getenv("HIMASIF_BIRTHDAY_API_KEY"),
		os.Getenv("HIMASIF_BIRTHDAY_TOKEN"),
		phone,
		letter,
		meta,
	)
}

func makeLink(ctx context.Context, transport http.RoundTripper, key, token, phone, letter string) (string, error) {
	return makeLinkWithMeta(ctx, transport, defaultShortLinkURL, key, token, phone, letter, LinkMeta{})
}

func makeLinkWithMeta(ctx context.Context, transport http.RoundTripper, apiURL, key, token, phone, letter string, meta LinkMeta) (string, error) {
	if apiURL == "" {
		apiURL = defaultShortLinkURL
	}
	if key == "" || token == "" || !phoneDigits.MatchString(phone) || len(letter) == 0 {
		return "", errShort
	}
	payload, err := json.Marshal(shortLinkPayload{
		Phone:         phone,
		Letter:        letter,
		RecipientName: meta.RecipientName,
		Cohort:        meta.Cohort,
		CallbackURL:   meta.CallbackURL,
		CallbackToken: meta.CallbackToken,
	})
	if err != nil {
		return "", errShort
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(payload))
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
