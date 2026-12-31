package birthday

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
)

var (
	sheetID    = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	sheetPhone = regexp.MustCompile(`^https://wa\.me/(62[0-9]{8,13})$`)
)

// ReadSheet reads formatted values only. The store owns IDs and confirmations.
func ReadSheet(ctx context.Context) ([]api.BirthdayPerson, error) {
	return readSheet(ctx, http.DefaultTransport)
}

func readSheet(ctx context.Context, transport http.RoundTripper) ([]api.BirthdayPerson, error) {
	id := strings.TrimSpace(os.Getenv("SPACE_BIRTHDAY_SHEET_ID"))
	tab := os.Getenv("SPACE_BIRTHDAY_SHEET_TAB")
	if !sheetID.MatchString(id) || strings.TrimSpace(tab) == "" {
		return nil, errors.New("ID atau nama tab Sheets ulang tahun belum valid")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	token, err := sheetToken(ctx, client)
	if err != nil {
		return nil, err
	}
	// Quoted A1 notation selects the entire tab even if a named range exists.
	a1 := "'" + strings.ReplaceAll(tab, "'", "''") + "'"
	endpoint := "https://sheets.googleapis.com/v4/spreadsheets/" + id + "/values/" + url.PathEscape(a1) + "?valueRenderOption=FORMATTED_VALUE"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("permintaan Sheets tidak valid")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	var result struct {
		Values [][]string `json:"values"`
	}
	if err := sheetJSON(client, req, 8<<20, &result); err != nil {
		return nil, err
	}
	return sheetPeople(result.Values)
}

// Never return transport errors, request URLs or Google response bodies.
func sheetJSON(client *http.Client, req *http.Request, limit int64, out any) error {
	resp, err := client.Do(req)
	if err != nil {
		if req.Context().Err() != nil {
			return req.Context().Err()
		}
		return errors.New("gagal menghubungi Google")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("permintaan ke %s gagal (HTTP %d)", req.URL.Host, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(data)) > limit || json.Unmarshal(data, out) != nil {
		return errors.New("respons Google tidak valid atau terlalu besar")
	}
	return nil
}

// Match Hermes rowsdata, including the first occurrence of duplicate headings.
func sheetPeople(rows [][]string) ([]api.BirthdayPerson, error) {
	if len(rows) < 2 {
		return nil, errors.New("baris judul Sheets ulang tahun tidak ditemukan")
	}
	columns := map[string]int{}
	for i, h := range rows[1] {
		h = strings.TrimSpace(h)
		if _, ok := columns[h]; !ok {
			columns[h] = i
		}
	}
	for _, h := range []string{"Nama", "Tanggal (MM-DD)", "WA link", "Validasi", "Status jadwal"} {
		if _, ok := columns[h]; !ok {
			return nil, fmt.Errorf("kolom %s tidak ditemukan", h)
		}
	}
	people := []api.BirthdayPerson{}
	for _, r := range rows[2:] {
		get := func(h string) string {
			i := columns[h]
			if i >= len(r) {
				return ""
			}
			return strings.TrimSpace(r[i])
		}
		status := get("Status jadwal")
		if get("Validasi") != "OK" || (status != "ELIGIBLE" && status != "PENGURUS") {
			continue
		}
		name, date := get("Nama"), get("Tanggal (MM-DD)")
		if _, err := time.Parse("2006-01-02", "2000-"+date); err != nil || name == "" {
			continue
		}
		phone := sheetPhone.FindStringSubmatch(get("WA link"))
		if phone == nil {
			continue
		}
		people = append(people, api.BirthdayPerson{Name: name, Cohort: strings.TrimSpace(r[0]), MonthDay: date, Phone: phone[1], Officer: status == "PENGURUS"})
	}
	return people, nil
}
