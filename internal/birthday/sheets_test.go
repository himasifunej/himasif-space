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
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
)

func TestSheetPeople(t *testing.T) {
	header := []string{"Angkatan", " Validasi ", "Status jadwal", "WA link", "Tanggal (MM-DD)", "Nama", "Nama"}
	rows := [][]string{nil, header, nil, {"2026", "OK", "ELIGIBLE"},
		{" 2026 ", " OK ", " ELIGIBLE ", " https://wa.me/6200000000 ", " 02-29 ", " A ", "ignored"},
		{"", "OK", "PENGURUS", "https://wa.me/620000000000000", "12-31", "B"}}
	for index, values := range map[int][]string{
		1: {"ok", ""}, 2: {"eligible", "LAIN"}, 3: {"https://wa.me/620000000", "https://wa.me/6200000000000000", "https://wa.me/6200000000/", "https://wa.me/8100000000", "http://wa.me/6200000000"},
		4: {"02-30", "04-31", "2-01", "01-1", "13-01", "00-01", "01-00", "2026-01-01"}, 5: {" "},
	} {
		for _, value := range values {
			row := append([]string(nil), rows[4]...)
			row[index] = value
			rows = append(rows, row)
		}
	}
	want := []api.BirthdayPerson{{Name: "A", Cohort: "2026", MonthDay: "02-29", Phone: "6200000000"}, {Name: "B", MonthDay: "12-31", Phone: "620000000000000", Officer: true}}
	got, err := sheetPeople(rows)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("unexpected parsed people")
	}
	if got, err := sheetPeople(rows[:2]); err != nil || len(got) != 0 {
		t.Fatal("header only")
	}
	for _, bad := range [][][]string{nil, {header}, {nil, header[:5]}} {
		if _, err := sheetPeople(bad); err == nil {
			t.Fatal("accepted missing header")
		}
	}
}

type sheetTransport func(*http.Request) (*http.Response, error)

func (f sheetTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func sheetResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}
}

func TestReadSheetOffline(t *testing.T) {
	t.Setenv("SPACE_BIRTHDAY_SHEET_ID", "fake_id-1")
	t.Setenv("SPACE_BIRTHDAY_SHEET_TAB", "A's / #1")
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]string{"client_email": "test@example.invalid", "private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), "token_uri": "https://example.invalid"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "fixture.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SPACE_GOOGLE_SERVICE_ACCOUNT", path)
	calls := 0
	transport := sheetTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if _, ok := r.Context().Deadline(); !ok {
			t.Fatal("missing timeout")
		}
		switch calls {
		case 1:
			if r.Method != "POST" || r.URL.String() != sheetTokenURL || r.PostFormValue("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
				t.Fatal("unexpected grant")
			}
			parts := strings.Split(r.PostFormValue("assertion"), ".")
			if len(parts) != 3 {
				t.Fatal("invalid JWT")
			}
			claims, _ := base64.RawURLEncoding.DecodeString(parts[1])
			var c struct {
				Scope, Iss, Aud string
				Iat, Exp        int64
			}
			if json.Unmarshal(claims, &c) != nil || c.Scope != "https://www.googleapis.com/auth/spreadsheets.readonly" || c.Aud != sheetTokenURL || c.Iss != "test@example.invalid" || c.Exp-c.Iat != 3600 {
				t.Fatal("invalid claims")
			}
			sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
			digest := sha256.Sum256([]byte(strings.Join(parts[:2], ".")))
			if rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], sig) != nil {
				t.Fatal("bad signature")
			}
			return sheetResponse(200, `{"access_token":"fixture"}`), nil
		case 2:
			if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "sheets.googleapis.com" || r.URL.Path != "/v4/spreadsheets/fake_id-1/values/'A''s / #1'" || r.URL.Query().Get("valueRenderOption") != "FORMATTED_VALUE" || r.Header.Get("Authorization") != "Bearer fixture" {
				t.Fatal("unexpected read")
			}
			return sheetResponse(200, `{"values":[[],["A","Nama","Tanggal (MM-DD)","WA link","Validasi","Status jadwal"],["","B","02-29","https://wa.me/6200000000","OK","PENGURUS"]]}`), nil
		}
		t.Fatal("extra request")
		return nil, nil
	})
	got, err := readSheet(t.Context(), transport)
	if err != nil || calls != 2 || len(got) != 1 || !got[0].Officer {
		t.Fatal("read failed")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := readSheet(ctx, sheetTransport(func(r *http.Request) (*http.Response, error) { return nil, r.Context().Err() })); !errors.Is(err, context.Canceled) {
		t.Fatal("lost cancellation")
	}
}

func TestSheetErrors(t *testing.T) {
	t.Setenv("SPACE_BIRTHDAY_SHEET_ID", "../private")
	t.Setenv("SPACE_BIRTHDAY_SHEET_TAB", "private")
	t.Setenv("SPACE_GOOGLE_SERVICE_ACCOUNT", "")
	if _, err := ReadSheet(t.Context()); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("invalid config")
	}
	for _, status := range []int{0, 200, 403, 429, 500, 302} {
		client := &http.Client{Transport: sheetTransport(func(*http.Request) (*http.Response, error) {
			if status == 0 {
				return nil, errors.New("private")
			}
			return sheetResponse(status, "private"), nil
		})}
		req, _ := http.NewRequestWithContext(t.Context(), "GET", "https://sheets.googleapis.com/private", nil)
		if err := sheetJSON(client, req, 32, new(any)); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("unsafe or missing error")
		}
	}
}
