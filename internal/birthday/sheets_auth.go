package birthday

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const sheetTokenURL = "https://oauth2.googleapis.com/token"

func sheetToken(ctx context.Context, client *http.Client) (string, error) {
	path := os.Getenv("SPACE_GOOGLE_SERVICE_ACCOUNT")
	if path == "" {
		return "", errors.New("akun layanan Google belum diatur")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("berkas akun layanan Google tidak dapat dibaca")
	}
	assertion, err := sheetAssertion(data, time.Now().Unix())
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sheetTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", errors.New("permintaan autentikasi Google tidak valid")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var result struct {
		Token string `json:"access_token"`
	}
	if err := sheetJSON(client, req, 64<<10, &result); err != nil {
		return "", err
	}
	if result.Token == "" {
		return "", errors.New("autentikasi Google gagal")
	}
	return result.Token, nil
}

// The shared Sheets adapter requests write access. Restrict this grant to reads.
func sheetAssertion(data []byte, now int64) (string, error) {
	invalid := errors.New("format akun layanan Google tidak valid")
	var cred struct {
		Email string `json:"client_email"`
		Key   string `json:"private_key"`
	}
	if json.Unmarshal(data, &cred) != nil || cred.Email == "" {
		return "", invalid
	}
	block, _ := pem.Decode([]byte(cred.Key))
	if block == nil {
		return "", invalid
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := parsed.(*rsa.PrivateKey)
	if err != nil || !ok {
		return "", invalid
	}
	claims, err := json.Marshal(map[string]any{
		"iss": cred.Email, "scope": "https://www.googleapis.com/auth/spreadsheets.readonly",
		"aud": sheetTokenURL, "iat": now, "exp": now + 3600,
	})
	if err != nil {
		return "", invalid
	}
	encode := base64.RawURLEncoding.EncodeToString
	unsigned := encode([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + encode(claims)
	digest := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", invalid
	}
	return unsigned + "." + encode(sig), nil
}
