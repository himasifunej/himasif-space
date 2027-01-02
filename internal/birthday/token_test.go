package birthday

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/id"
)

func TestBirthdayLinkTokenSignAndVerify(t *testing.T) {
	secret := "test-birthday-shared-secret"
	now := time.Date(2026, 11, 2, 7, 10, 0, 0, time.FixedZone("WIB", 7*3600))
	claims := LinkTokenClaims{
		PeriodID:   id.New(),
		DivisionID: id.New(),
		PersonID:   id.New(),
		Date:       "2026-11-02",
	}

	tok, err := SignLinkToken(secret, claims, now)
	if err != nil {
		t.Fatalf("SignLinkToken failed: %v", err)
	}
	if strings.Count(tok, ".") != 1 {
		t.Fatalf("unexpected token format: %q", tok)
	}

	// Decoded payload must not include any phone number or unexpected fields.
	payloadPart, _, _ := strings.Cut(tok, ".")
	rawPayload, err := base64.RawURLEncoding.DecodeString(payloadPart)
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if strings.Contains(strings.ToLower(string(rawPayload)), "phone") {
		t.Fatalf("token payload must not contain phone field: %s", rawPayload)
	}

	got, err := VerifyLinkToken(secret, tok, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("VerifyLinkToken failed: %v", err)
	}
	wantExp := now.Add(LinkTokenTTL).Unix()
	if got.PeriodID != claims.PeriodID || got.DivisionID != claims.DivisionID || got.PersonID != claims.PersonID || got.Date != claims.Date || got.Exp != wantExp {
		t.Fatalf("got claims %+v, want exp=%d", got, wantExp)
	}

	// Still valid 1 second before expiry.
	if _, err := VerifyLinkToken(secret, tok, time.Unix(wantExp-1, 0)); err != nil {
		t.Fatalf("token rejected before exp: %v", err)
	}
	// Expired at exp and after exp.
	for _, at := range []time.Time{time.Unix(wantExp, 0), time.Unix(wantExp+3600, 0)} {
		if _, err := VerifyLinkToken(secret, tok, at); !errors.Is(err, ErrExpiredLinkToken) {
			t.Fatalf("at %v: got err=%v, want ErrExpiredLinkToken", at, err)
		}
	}
}

func TestBirthdayLinkTokenTamperedAndInvalid(t *testing.T) {
	secret := "test-birthday-shared-secret"
	now := time.Date(2026, 11, 2, 7, 10, 0, 0, time.FixedZone("WIB", 7*3600))
	claims := LinkTokenClaims{
		PeriodID:   id.New(),
		DivisionID: id.New(),
		PersonID:   id.New(),
		Date:       "2026-11-02",
	}
	tok, err := SignLinkToken(secret, claims, now)
	if err != nil {
		t.Fatal(err)
	}
	payloadB64, sigB64, _ := strings.Cut(tok, ".")
	tamperedPayload := payloadB64
	if tamperedPayload[0] == 'A' {
		tamperedPayload = "B" + tamperedPayload[1:]
	} else {
		tamperedPayload = "A" + tamperedPayload[1:]
	}
	tamperedSig := sigB64
	if tamperedSig[0] == 'A' {
		tamperedSig = "B" + tamperedSig[1:]
	} else {
		tamperedSig = "A" + tamperedSig[1:]
	}

	for _, tc := range []struct {
		name   string
		secret string
		token  string
	}{
		{"empty secret", "", tok},
		{"wrong secret", "different-secret", tok},
		{"empty token", secret, ""},
		{"no dot", secret, payloadB64},
		{"extra dot", secret, tok + ".extra"},
		{"tampered payload", secret, tamperedPayload + "." + sigB64},
		{"tampered signature", secret, payloadB64 + "." + tamperedSig},
		{"bad base64 sig", secret, payloadB64 + ".***"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := VerifyLinkToken(tc.secret, tc.token, now); !errors.Is(err, ErrInvalidLinkToken) {
				t.Fatalf("got err=%v, want ErrInvalidLinkToken", err)
			}
		})
	}

	// SignLinkToken rejects missing secret, nil IDs, or invalid date.
	if _, err := SignLinkToken("", claims, now); err == nil {
		t.Fatal("accepted empty secret")
	}
	bad := claims
	bad.PersonID = id.Nil
	if _, err := SignLinkToken(secret, bad, now); err == nil {
		t.Fatal("accepted nil personId")
	}
	bad = claims
	bad.Date = "2026-02-30"
	if _, err := SignLinkToken(secret, bad, now); err == nil {
		t.Fatal("accepted invalid date")
	}
}
