package birthday

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
)

const (
	// LinkTokenTTL matches the 72-hour lifetime of private birthday short links.
	LinkTokenTTL = 72 * time.Hour

	// LinkCallbackPath is Space's internal callback endpoint for /u/<key> events.
	LinkCallbackPath = "/api/internal/birthdays/link-event"

	linkTokenDomain = "birthday-link-v1."
	maxLinkTokenLen = 2048
)

var (
	ErrInvalidLinkToken = errors.New("token tautan ulang tahun tidak valid")
	ErrExpiredLinkToken = errors.New("token tautan ulang tahun sudah kedaluwarsa")
)

// LinkTokenClaims carries the HMAC-signed correlation payload for a private
// birthday link. It must never contain phone numbers or contact details.
type LinkTokenClaims struct {
	PeriodID   id.ID  `json:"periodId"`
	DivisionID id.ID  `json:"divisionId"`
	PersonID   id.ID  `json:"personId"`
	Date       string `json:"date"` // YYYY-MM-DD (WIB occurrence date)
	Exp        int64  `json:"exp"`  // Unix timestamp in seconds
}

// SignLinkToken creates a compact HMAC-SHA256 signed callback token.
// When claims.Exp is zero, it defaults to now + LinkTokenTTL (72 hours).
func SignLinkToken(secret string, claims LinkTokenClaims, now time.Time) (string, error) {
	if secret == "" {
		return "", ErrInvalidLinkToken
	}
	if claims.Exp == 0 {
		if now.IsZero() {
			now = time.Now()
		}
		claims.Exp = now.Add(LinkTokenTTL).Unix()
	}
	if err := validateLinkTokenClaims(claims); err != nil {
		return "", err
	}
	raw, err := json.Marshal(claims)
	if err != nil {
		return "", ErrInvalidLinkToken
	}
	payloadB64 := base64.RawURLEncoding.EncodeToString(raw)
	sigB64 := base64.RawURLEncoding.EncodeToString(computeLinkTokenMAC(secret, payloadB64))
	return payloadB64 + "." + sigB64, nil
}

// VerifyLinkToken validates the HMAC-SHA256 signature, claims structure, and
// expiration of a callback token.
func VerifyLinkToken(secret, token string, now time.Time) (LinkTokenClaims, error) {
	if secret == "" || token == "" || len(token) > maxLinkTokenLen {
		return LinkTokenClaims{}, ErrInvalidLinkToken
	}
	payloadB64, sigB64, ok := strings.Cut(token, ".")
	if !ok || payloadB64 == "" || sigB64 == "" || strings.Contains(sigB64, ".") {
		return LinkTokenClaims{}, ErrInvalidLinkToken
	}
	gotSig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil {
		return LinkTokenClaims{}, ErrInvalidLinkToken
	}
	wantSig := computeLinkTokenMAC(secret, payloadB64)
	if !hmac.Equal(gotSig, wantSig) {
		return LinkTokenClaims{}, ErrInvalidLinkToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return LinkTokenClaims{}, ErrInvalidLinkToken
	}
	var claims LinkTokenClaims
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&claims); err != nil {
		return LinkTokenClaims{}, ErrInvalidLinkToken
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return LinkTokenClaims{}, ErrInvalidLinkToken
	}
	if err := validateLinkTokenClaims(claims); err != nil {
		return LinkTokenClaims{}, err
	}
	if now.IsZero() {
		now = time.Now()
	}
	if now.Unix() >= claims.Exp {
		return LinkTokenClaims{}, ErrExpiredLinkToken
	}
	return claims, nil
}

func validateLinkTokenClaims(c LinkTokenClaims) error {
	if c.PeriodID == id.Nil || c.DivisionID == id.Nil || c.PersonID == id.Nil || c.Exp <= 0 {
		return ErrInvalidLinkToken
	}
	if len(c.Date) != len(time.DateOnly) {
		return ErrInvalidLinkToken
	}
	if _, err := time.Parse(time.DateOnly, c.Date); err != nil {
		return ErrInvalidLinkToken
	}
	return nil
}

func computeLinkTokenMAC(secret, payloadB64 string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(linkTokenDomain))
	mac.Write([]byte(payloadB64))
	return mac.Sum(nil)
}
