package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/birthday"
	"github.com/himasifunej/himasif-space/internal/id"
)

func TestBirthdayDefaults(t *testing.T) {
	s := birthday.Defaults()
	if s.Enabled || !s.Tomorrow || !s.Empty || s.AutoSync || s.Time != "07:10" || s.FollowUp != "" || s.Source != "sheets" || len(s.Managers) != 0 {
		t.Fatal("unexpected initial schedule, source or permissions")
	}
	if !strings.Contains(s.Letter, "{nama}") || !strings.Contains(s.GroupText, "{daftar}") {
		t.Fatal("missing birthday template placeholder")
	}
}

type birthdayTransport func(*http.Request) (*http.Response, error)

func (f birthdayTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func birthdayClient(t *testing.T, period, division id.ID, method, body string, status int, response string) *Client {
	t.Helper()
	c := New("https://space.invalid")
	c.HTTP.Transport = birthdayTransport(func(r *http.Request) (*http.Response, error) {
		path := fmt.Sprintf("/api/periods/%s/divisions/%s/birthdays", period, division)
		if r.Method != method || r.URL.RequestURI() != path || r.Header.Get(RequestHeader) != "1" {
			t.Errorf("unexpected request: %s %s or missing app header", r.Method, r.URL.RequestURI())
		}
		if r.Body != nil {
			defer r.Body.Close()
		}
		if body == "" {
			if r.Body != nil && r.Body != http.NoBody {
				t.Error("unexpected GET body")
			}
		} else {
			if r.Body == nil || r.Header.Get("Content-Type") != "application/json" {
				t.Fatal("expected JSON body")
			}
			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			checkBirthdayJSON(t, data, body)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	return c
}

func checkBirthdayJSON(t *testing.T, data []byte, expected string) {
	t.Helper()
	var got, want map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(expected), &want); err != nil {
		t.Fatal(err)
	}
	// UUID is a fixed-size array, so omitempty can still emit the zero ID.
	if want["action"] != nil && want["personId"] == nil && got["personId"] == id.Nil.String() {
		delete(got, "personId")
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %s, want %s", data, expected)
	}
}

func TestBirthdayMonitor(t *testing.T) {
	p, d, person := id.New(), id.New(), id.New()
	row := fmt.Sprintf(`{"id":"%s","name":"Uji","monthDay":"02-29","cohort":"2024","officer":false}`, person)
	// Missing optional fields and unknown additions must both be readable.
	response := fmt.Sprintf(`{"today":"2028-02-29","people":[%s],"future":true}`, row)
	c := birthdayClient(t, p, d, "GET", "", 200, response)
	got, err := c.Birthdays(t.Context(), p, d)
	if err != nil {
		t.Fatal(err)
	}
	if got.Today != "2028-02-29" || len(got.People) != 1 || got.CanEdit || got.CanManage || got.CanConfirm || got.Settings.Enabled {
		t.Fatal("unexpected date, people or permissions")
	}
	data, err := json.Marshal(got.People[0])
	if err != nil {
		t.Fatal(err)
	}
	checkBirthdayJSON(t, data, row)
}

func TestBirthdayActions(t *testing.T) {
	p, d, person, manager := id.New(), id.New(), id.New(), id.New()
	settings := api.BirthdaySettings{
		Enabled: true, AutoSync: true, Time: "08:00", FollowUp: "", Letter: "Halo {nama}",
		GroupText: "{daftar}", Managers: []id.ID{manager}, Source: "space",
	}
	settingsJSON := fmt.Sprintf(`{"enabled":true,"tomorrow":false,"empty":false,"autoSync":true,"time":"08:00","followUp":"",
		"letter":"Halo {nama}","groupText":"{daftar}","managers":["%s"],"source":"space"}`, manager)
	row := api.BirthdayPerson{ID: person, Name: "Uji", Cohort: "2024", MonthDay: "12-31", Phone: "6200000000", Officer: true}
	rowJSON := fmt.Sprintf(`{"id":"%s","name":"Uji","cohort":"2024","monthDay":"12-31","phone":"6200000000","officer":true}`, person)
	response := fmt.Sprintf(`{"settings":%s,"today":"2026-12-31","canEdit":true,"canManage":true,"canConfirm":true,
		"lastSync":"2026-12-30T23:00:00Z","lastSend":"2026-12-31T01:00:00Z",
		"syncCheck":{"checkedAt":"2026-12-31T00:30:00Z","hasChanges":true,"added":1,"sample":["+ Uji (2024)"]},
		"people":[{"id":"%s","name":"Uji","monthDay":"12-31","openedAt":"2026-12-31T01:02:00Z","confirmedBy":"QA","confirmedAt":"2026-12-31T01:05:00Z"}]}`, settingsJSON, person)
	want := api.BirthdayDashboard{
		Settings: settings, Today: "2026-12-31", CanEdit: true, CanManage: true, CanConfirm: true,
		LastSync: "2026-12-30T23:00:00Z", LastSend: "2026-12-31T01:00:00Z",
		SyncCheck: &api.BirthdaySyncCheck{CheckedAt: "2026-12-31T00:30:00Z", HasChanges: true, Added: 1, Sample: []string{"+ Uji (2024)"}},
		People:    []api.BirthdayPerson{{ID: person, Name: "Uji", MonthDay: "12-31", OpenedAt: "2026-12-31T01:02:00Z", ConfirmedBy: "QA", ConfirmedAt: "2026-12-31T01:05:00Z"}},
	}
	for _, tc := range []struct {
		req  api.BirthdayAction
		body string
	}{
		{api.BirthdayAction{Action: "settings", Settings: &settings}, `{"action":"settings","settings":` + settingsJSON + `}`},
		{api.BirthdayAction{Action: "managers", Settings: &settings}, `{"action":"managers","settings":` + settingsJSON + `}`},
		{api.BirthdayAction{Action: "confirm", PersonID: person, Date: "2026-12-31"}, fmt.Sprintf(`{"action":"confirm","personId":"%s","date":"2026-12-31"}`, person)},
		{api.BirthdayAction{Action: "sync"}, `{"action":"sync"}`},
		{api.BirthdayAction{Action: "checkSync"}, `{"action":"checkSync"}`},
		{api.BirthdayAction{Action: "promote"}, `{"action":"promote"}`},
		{api.BirthdayAction{Action: "savePerson", Person: &row}, `{"action":"savePerson","person":` + rowJSON + `}`},
		{api.BirthdayAction{Action: "deletePerson", PersonID: person}, fmt.Sprintf(`{"action":"deletePerson","personId":"%s"}`, person)},
	} {
		t.Run(tc.req.Action, func(t *testing.T) {
			c := birthdayClient(t, p, d, "POST", tc.body, 200, response)
			got, err := c.BirthdayAction(t.Context(), p, d, tc.req)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("unexpected dashboard: %+v", got)
			}
		})
	}
}

func TestBirthdayErrors(t *testing.T) {
	p, d := id.New(), id.New()
	c := birthdayClient(t, p, d, "GET", "", 404, `{"error":{"code":"not_found"}}`)
	_, err := c.Birthdays(t.Context(), p, d)
	var e *Error
	if !errors.As(err, &e) || e.Status != 404 || e.Code != "not_found" {
		t.Errorf("missing endpoint: %v", err)
	}
	c = birthdayClient(t, p, d, "POST", `{"action":"sync"}`, 403, `{"error":{"code":"forbidden","message":"Akses ditolak"}}`)
	_, err = c.BirthdayAction(t.Context(), p, d, api.BirthdayAction{Action: "sync"})
	if !errors.As(err, &e) || e.Status != 403 || e.Code != "forbidden" || e.Message != "Akses ditolak" {
		t.Errorf("denied action: %v", err)
	}
}
