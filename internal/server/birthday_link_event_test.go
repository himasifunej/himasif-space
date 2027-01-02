package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/birthday"
	"github.com/himasifunej/himasif-space/internal/config"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

func TestBirthdayLinkEventAuthAndValidation(t *testing.T) {
	now := time.Date(2026, 11, 2, 7, 15, 0, 0, timeutil.Zone("Asia/Jakarta"))
	srv := &Server{
		cfg: config.Config{PublicURL: "https://space.himasif.id"},
		log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		now: func() time.Time { return now },
	}
	handler := srv.handlePublic(srv.birthdayLinkEvent)
	post := func(headers map[string]string, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, birthday.LinkCallbackPath, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// 1. Missing env secret -> 503.
	t.Setenv("HIMASIF_BIRTHDAY_TOKEN", "")
	if rec := post(map[string]string{"Authorization": "Bearer anything"}, `{}`); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("empty env secret: got %d, want 503", rec.Code)
	}

	const secret = "callback-shared-secret"
	t.Setenv("HIMASIF_BIRTHDAY_TOKEN", secret)

	validTok, err := birthday.SignLinkToken(secret, birthday.LinkTokenClaims{
		PeriodID:   id.New(),
		DivisionID: id.New(),
		PersonID:   id.New(),
		Date:       "2026-11-02",
	}, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	expiredTok, err := birthday.SignLinkToken(secret, birthday.LinkTokenClaims{
		PeriodID:   id.New(),
		DivisionID: id.New(),
		PersonID:   id.New(),
		Date:       "2026-11-02",
	}, now.Add(-birthday.LinkTokenTTL-time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	// 2. Auth failures -> 401.
	for _, tc := range []struct {
		name    string
		headers map[string]string
	}{
		{"no header", nil},
		{"wrong bearer", map[string]string{"Authorization": "Bearer wrong"}},
		{"wrong x-birthday-token", map[string]string{"X-Birthday-Token": "wrong"}},
		{"non-bearer auth", map[string]string{"Authorization": "Basic " + secret}},
		{"valid bearer but wrong x-header", map[string]string{"Authorization": "Bearer " + secret, "X-Birthday-Token": "wrong"}},
		{"valid x-header but wrong bearer", map[string]string{"Authorization": "Bearer wrong", "X-Birthday-Token": secret}},
	} {
		t.Run("auth/"+tc.name, func(t *testing.T) {
			rec := post(tc.headers, `{"token":"`+validTok+`","event":"opened"}`)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("got %d, want 401 (%s)", rec.Code, rec.Body.String())
			}
		})
	}

	// 3. Valid auth headers pass authenticateBirthdayCallback.
	for _, hdrs := range []map[string]string{
		{"Authorization": "Bearer " + secret},
		{"Authorization": "bearer " + secret},
		{"X-Birthday-Token": secret},
		{"Authorization": "Bearer " + secret, "X-Birthday-Token": secret},
	} {
		req := httptest.NewRequest(http.MethodPost, birthday.LinkCallbackPath, nil)
		for k, v := range hdrs {
			req.Header.Set(k, v)
		}
		if err := authenticateBirthdayCallback(req, secret); err != nil {
			t.Fatalf("rejected valid auth %v: %v", hdrs, err)
		}
	}

	authHdr := map[string]string{"X-Birthday-Token": secret}
	// 4. Invalid body / unknown fields / invalid event -> 400.
	for _, body := range []string{
		`not-json`,
		`{"token":"` + validTok + `","event":"opened","extra":1}`,
		`{"token":"` + validTok + `","event":"clicked"}`,
		`{"token":"` + validTok + `","event":""}`,
		`{"token":"tampered.sig","event":"opened"}`,
	} {
		if rec := post(authHdr, body); rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s: got %d, want 400 (%s)", body, rec.Code, rec.Body.String())
		}
	}

	// 5. Expired token -> 410 Gone with invalid_token code.
	rec := post(authHdr, `{"token":"`+expiredTok+`","event":"opened"}`)
	if rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), api.CodeInvalidToken) {
		t.Fatalf("expired token: got %d %s", rec.Code, rec.Body.String())
	}
}

type fakeLinkEventRow struct {
	scan func(dest ...any) error
}

func (r fakeLinkEventRow) Scan(dest ...any) error { return r.scan(dest...) }

type fakeLinkEventQuerier struct {
	store.Querier
	periodFound  bool
	periodStatus string
	personFound  bool
	openedAt     *time.Time
	confirmedAt  *time.Time
	actorID      *id.ID
}

func (f *fakeLinkEventQuerier) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "from periods"):
		return fakeLinkEventRow{scan: func(dest ...any) error {
			if !f.periodFound {
				return pgx.ErrNoRows
			}
			*dest[0].(*string) = f.periodStatus
			return nil
		}}
	case strings.Contains(sql, "from birthday_people"):
		return fakeLinkEventRow{scan: func(dest ...any) error {
			*dest[0].(*bool) = f.personFound
			return nil
		}}
	case strings.Contains(sql, "birthday_link_opens") && strings.Contains(sql, "birthday_confirmations"):
		return fakeLinkEventRow{scan: func(dest ...any) error {
			*dest[0].(**time.Time) = f.openedAt
			*dest[1].(**time.Time) = f.confirmedAt
			return nil
		}}
	default:
		return fakeLinkEventRow{scan: func(...any) error { return errors.New("unexpected query: " + sql) }}
	}
}

func (f *fakeLinkEventQuerier) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	switch {
	case strings.Contains(sql, "insert into birthday_link_opens"):
		if f.openedAt != nil {
			return pgconn.NewCommandTag("INSERT 0 0"), nil
		}
		t := args[4].(time.Time)
		f.openedAt = &t
		return pgconn.NewCommandTag("INSERT 0 1"), nil
	case strings.Contains(sql, "insert into birthday_confirmations"):
		if !strings.Contains(sql, "null,$5") {
			return pgconn.CommandTag{}, errors.New("expected null actor_id for WA link confirmation")
		}
		if f.confirmedAt != nil {
			return pgconn.NewCommandTag("INSERT 0 0"), nil
		}
		t := args[4].(time.Time)
		f.confirmedAt = &t
		f.actorID = nil
		return pgconn.NewCommandTag("INSERT 0 1"), nil
	default:
		return pgconn.CommandTag{}, errors.New("unexpected exec: " + sql)
	}
}

func TestBirthdayLinkEventStateMachineUnit(t *testing.T) {
	ctx := t.Context()
	t1 := time.Date(2026, 11, 2, 7, 15, 0, 0, timeutil.Zone("Asia/Jakarta"))
	t2 := t1.Add(10 * time.Minute)
	t3 := t2.Add(5 * time.Minute)
	claims := birthday.LinkTokenClaims{
		PeriodID:   id.New(),
		DivisionID: id.New(),
		PersonID:   id.New(),
		Date:       "2026-11-02",
		Exp:        t1.Add(birthday.LinkTokenTTL).Unix(),
	}

	// Closed / missing period and missing person rejected.
	q := &fakeLinkEventQuerier{periodFound: false}
	if _, err := applyBirthdayLinkEvent(ctx, q, claims, "opened", t1); !errors.Is(err, errNotFound) {
		t.Fatalf("missing period: got %v", err)
	}
	q = &fakeLinkEventQuerier{periodFound: true, periodStatus: api.PeriodClosed, personFound: true}
	if _, err := applyBirthdayLinkEvent(ctx, q, claims, "opened", t1); !errors.Is(err, errPeriodClosed) {
		t.Fatalf("closed period: got %v", err)
	}
	q = &fakeLinkEventQuerier{periodFound: true, periodStatus: api.PeriodActive, personFound: false}
	if _, err := applyBirthdayLinkEvent(ctx, q, claims, "opened", t1); !errors.Is(err, errNotFound) {
		t.Fatalf("missing/officer person: got %v", err)
	}

	// Stage 1: opened records opened_at ONLY (never confirmed_at).
	q = &fakeLinkEventQuerier{periodFound: true, periodStatus: api.PeriodActive, personFound: true}
	res1, err := applyBirthdayLinkEvent(ctx, q, claims, "opened", t1)
	if err != nil || !res1.Changed || res1.OpenedAt == nil || !res1.OpenedAt.Equal(t1) || res1.ConfirmedAt != nil {
		t.Fatalf("stage 1 opened failed: %+v %v", res1, err)
	}
	// Repeat opened is idempotent and preserves first timestamp.
	res1Dup, err := applyBirthdayLinkEvent(ctx, q, claims, "opened", t2)
	if err != nil || res1Dup.Changed || res1Dup.OpenedAt == nil || !res1Dup.OpenedAt.Equal(t1) || res1Dup.ConfirmedAt != nil {
		t.Fatalf("repeat opened not idempotent: %+v %v", res1Dup, err)
	}

	// Stage 2: confirmed inserts confirmation (actor_id=NULL) while keeping opened_at.
	res2, err := applyBirthdayLinkEvent(ctx, q, claims, "confirmed", t2)
	if err != nil || !res2.Changed || res2.OpenedAt == nil || !res2.OpenedAt.Equal(t1) || res2.ConfirmedAt == nil || !res2.ConfirmedAt.Equal(t2) || q.actorID != nil {
		t.Fatalf("stage 2 confirmed failed: %+v %v", res2, err)
	}
	// Repeat confirmed is idempotent and preserves original confirmed_at.
	res2Dup, err := applyBirthdayLinkEvent(ctx, q, claims, "confirmed", t3)
	if err != nil || res2Dup.Changed || res2Dup.ConfirmedAt == nil || !res2Dup.ConfirmedAt.Equal(t2) {
		t.Fatalf("repeat confirmed not idempotent: %+v %v", res2Dup, err)
	}
}

type fakeBirthdayDashboardPeopleQuerier struct {
	fakeBirthdayDashboardQuerier
	peopleRows [][]any
}

func (f fakeBirthdayDashboardPeopleQuerier) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "from birthday_people") {
		return &fakeBirthdayRows{rows: f.peopleRows}, nil
	}
	return &fakeBirthdayRows{}, nil
}

func TestBirthdayDashboardOpenedAtAndBPHPrivacyUnit(t *testing.T) {
	now := time.Date(2026, 11, 2, 8, 0, 0, 0, timeutil.Zone("Asia/Jakarta"))
	opened := time.Date(2026, 11, 2, 7, 20, 0, 0, timeutil.Zone("Asia/Jakarta"))
	confirmed := time.Date(2026, 11, 2, 7, 25, 0, 0, timeutil.Zone("Asia/Jakarta"))
	pid := id.New()

	q := fakeBirthdayDashboardPeopleQuerier{
		fakeBirthdayDashboardQuerier: fakeBirthdayDashboardQuerier{cfg: birthday.Defaults()},
		peopleRows: [][]any{
			{pid, "Citra", "2025", "11-02", "628123456789", false, birthdayConfirmedViaWALabel, &confirmed, &opened},
		},
	}

	// Kaderisasi member receives full fields including OpenedAt and ConfirmedBy ("Anggota Kaderisasi (via WA)").
	var kaderOut api.BirthdayDashboard
	if err := loadBirthdayDashboard(t.Context(), q, &scope{member: &store.Membership{UserID: id.New()}}, now, &kaderOut); err != nil {
		t.Fatal(err)
	}
	if len(kaderOut.People) != 1 {
		t.Fatalf("expected 1 person, got %d", len(kaderOut.People))
	}
	kp := kaderOut.People[0]
	if kp.ID != pid || kp.Phone != "628123456789" || kp.OpenedAt != birthdayTimestamp(&opened) || kp.ConfirmedAt != birthdayTimestamp(&confirmed) || kp.ConfirmedBy != birthdayConfirmedViaWALabel {
		t.Fatalf("unexpected kader person: %+v", kp)
	}

	// BPH monitor receives OpenedAt and ConfirmedAt timestamps ONLY; zero phone, ID, or confirmer.
	var bphOut api.BirthdayDashboard
	if err := loadBirthdayDashboard(t.Context(), q, &scope{monitor: true}, now, &bphOut); err != nil {
		t.Fatal(err)
	}
	bp := bphOut.People[0]
	if bp.ID != id.Nil || bp.Phone != "" || bp.ConfirmedBy != "" || bp.Name != "Citra" || bp.Cohort != "2025" || bp.MonthDay != "11-02" || bp.OpenedAt != birthdayTimestamp(&opened) || bp.ConfirmedAt != birthdayTimestamp(&confirmed) {
		t.Fatalf("BPH privacy violation or missing timestamps: %+v", bp)
	}
}

func TestBirthdayLinkTrackingDBJourney(t *testing.T) {
	o, pid, did := setupBirthdaySchedulerOrg(t, false)
	ctx := t.Context()
	const secret = "db-test-birthday-token"
	t.Setenv("SPACE_BIRTHDAY_SEND", "1")
	t.Setenv("HIMASIF_BIRTHDAY_TOKEN", secret)
	o.srv.cfg.PublicURL = "https://space.himasif.id"

	origRead, origShort := birthdayReadSheet, BirthdayShortLink
	defer func() {
		birthdayReadSheet = origRead
		BirthdayShortLink = origShort
	}()

	person := api.BirthdayPerson{Name: "Dina Ultah", Cohort: "2025", MonthDay: "11-02", Phone: "628123450001"}
	officer := api.BirthdayPerson{Name: "Eko Pengurus", Cohort: "2024", MonthDay: "11-02", Phone: "628123450002", Officer: true}
	if err := o.st.Tx(ctx, func(q store.Querier) error {
		return syncBirthdayPeopleAt(ctx, q, pid, did, []api.BirthdayPerson{person, officer}, reflNow.AddDate(0, 0, -1))
	}); err != nil {
		t.Fatal(err)
	}
	birthdayReadSheet = func(context.Context) ([]api.BirthdayPerson, error) {
		return []api.BirthdayPerson{person, officer}, nil
	}

	var captured []birthday.LinkMeta
	BirthdayShortLink = func(callCtx context.Context, _, _ string) (string, error) {
		meta, ok := birthday.LinkMetaFromContext(callCtx)
		if !ok {
			t.Fatal("missing LinkMeta in scheduler ShortLink call")
		}
		captured = append(captured, meta)
		return "https://himasif.id/u/0123456789abcdef0123456789abcdef", nil
	}

	if err := o.srv.runBirthdayReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(captured) != 1 {
		t.Fatalf("captured %d links, want 1", len(captured))
	}
	meta := captured[0]
	if meta.RecipientName != "Dina Ultah" || meta.Cohort != "2025" || meta.CallbackURL != "https://space.himasif.id"+birthday.LinkCallbackPath || meta.CallbackToken == "" {
		t.Fatalf("unexpected LinkMeta: %+v", meta)
	}
	payloadB64, _, _ := strings.Cut(meta.CallbackToken, ".")
	rawPayload, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawPayload), person.Phone) {
		t.Fatalf("token leaked phone: %s", rawPayload)
	}

	// Subscribe to realtime hub for this period to verify broadcasts.
	o.srv.realtime.setReady(true)
	sub, unsub, ok := o.srv.realtime.subscribe(pid, id.New())
	if !ok {
		t.Fatal("failed to subscribe realtime")
	}
	defer unsub()
	drainRealtime := func() {
		for {
			select {
			case <-sub.change:
			default:
				return
			}
		}
	}
	expectRealtime := func(stage string) {
		t.Helper()
		select {
		case <-sub.change:
		case <-time.After(time.Second):
			t.Fatalf("%s: expected realtime change broadcast", stage)
		}
	}
	drainRealtime()

	handler := o.srv.Handler()
	callCallback := func(headers map[string]string, body any, out any) int {
		t.Helper()
		var buf bytes.Buffer
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, birthday.LinkCallbackPath, &buf)
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if out != nil && rec.Code == http.StatusOK {
			if err := json.NewDecoder(rec.Body).Decode(out); err != nil {
				t.Fatal(err)
			}
		}
		return rec.Code
	}

	// Wrong auth -> 401.
	if code := callCallback(map[string]string{"Authorization": "Bearer wrong"}, birthdayLinkEventRequest{Token: meta.CallbackToken, Event: "opened"}, nil); code != http.StatusUnauthorized {
		t.Fatalf("wrong auth: got %d, want 401", code)
	}

	// Stage 1: opened via X-Birthday-Token -> 200, sets OpenedAt only, triggers realtime.
	var cbRes birthdayLinkEventResponse
	if code := callCallback(map[string]string{"X-Birthday-Token": secret}, birthdayLinkEventRequest{Token: meta.CallbackToken, Event: "opened"}, &cbRes); code != http.StatusOK {
		t.Fatalf("opened callback: got %d", code)
	}
	if !cbRes.OK || cbRes.OpenedAt == "" || cbRes.ConfirmedAt != "" {
		t.Fatalf("unexpected opened response: %+v", cbRes)
	}
	expectRealtime("opened")

	// Idempotent second opened call returns same OpenedAt.
	o.setNow(reflNow.Add(15 * time.Minute))
	var cbResDup birthdayLinkEventResponse
	if code := callCallback(map[string]string{"Authorization": "Bearer " + secret}, birthdayLinkEventRequest{Token: meta.CallbackToken, Event: "opened"}, &cbResDup); code != http.StatusOK {
		t.Fatalf("repeat opened callback: got %d", code)
	}
	if cbResDup.OpenedAt != cbRes.OpenedAt || cbResDup.ConfirmedAt != "" {
		t.Fatalf("repeat opened changed state: %+v vs %+v", cbResDup, cbRes)
	}

	// Follow-up at 16:00 MUST STILL SEND because opened does NOT stop follow-up!
	o.setNow(reflNow.Add(7 * time.Hour))
	if err := o.srv.runBirthdayReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(captured) != 2 {
		t.Fatalf("opened link wrongly blocked follow-up: captured=%d, want 2", len(captured))
	}

	// Grab follow-up outbox row and verify birthdayStillDue is true before confirmation.
	var followOID id.ID
	var followPayload []byte
	if err := o.st.DB().QueryRow(ctx, `select id,payload from wa_outbox where event_key like '%:followup'`).Scan(&followOID, &followPayload); err != nil {
		t.Fatal(err)
	}
	if due, err := o.srv.birthdayStillDue(ctx, o.st.DB(), followOID, followPayload); err != nil || !due {
		t.Fatalf("expected follow-up still due after opened-only: due=%v err=%v", due, err)
	}

	// Stage 2: confirmed via Authorization Bearer -> 200, sets ConfirmedAt, blocks follow-up, triggers realtime.
	drainRealtime()
	var confirmRes birthdayLinkEventResponse
	if code := callCallback(map[string]string{"Authorization": "Bearer " + secret}, birthdayLinkEventRequest{Token: meta.CallbackToken, Event: "confirmed"}, &confirmRes); code != http.StatusOK {
		t.Fatalf("confirmed callback: got %d", code)
	}
	if !confirmRes.OK || confirmRes.OpenedAt != cbRes.OpenedAt || confirmRes.ConfirmedAt == "" {
		t.Fatalf("unexpected confirmed response: %+v", confirmRes)
	}
	expectRealtime("confirmed")

	// Repeat confirmed is idempotent.
	o.setNow(reflNow.Add(8 * time.Hour))
	var confirmDup birthdayLinkEventResponse
	if code := callCallback(map[string]string{"X-Birthday-Token": secret}, birthdayLinkEventRequest{Token: meta.CallbackToken, Event: "confirmed"}, &confirmDup); code != http.StatusOK {
		t.Fatalf("repeat confirmed: got %d", code)
	}
	if confirmDup.ConfirmedAt != confirmRes.ConfirmedAt || confirmDup.OpenedAt != cbRes.OpenedAt {
		t.Fatalf("repeat confirmed changed state: %+v vs %+v", confirmDup, confirmRes)
	}

	// Now birthdayStillDue MUST be false (follow-up stopped!).
	if due, err := o.srv.birthdayStillDue(ctx, o.st.DB(), followOID, followPayload); err != nil || due {
		t.Fatalf("expected follow-up stopped after confirmed: due=%v err=%v", due, err)
	}

	// Verify Kaderisasi dashboard shows OpenedAt, ConfirmedAt, and ConfirmedBy = "Anggota Kaderisasi (via WA)".
	var kaderDash api.BirthdayDashboard
	if code := o.call("GET", o.scope(pid, "kader")+"/birthdays", o.kader, nil, &kaderDash); code != http.StatusOK {
		t.Fatalf("kader dashboard: %d", code)
	}
	var foundKader *api.BirthdayPerson
	for i := range kaderDash.People {
		if kaderDash.People[i].Name == "Dina Ultah" {
			foundKader = &kaderDash.People[i]
		}
	}
	if foundKader == nil || foundKader.OpenedAt != cbRes.OpenedAt || foundKader.ConfirmedAt != confirmRes.ConfirmedAt || foundKader.ConfirmedBy != birthdayConfirmedViaWALabel {
		t.Fatalf("unexpected kader person after WA link confirmation: %+v", foundKader)
	}

	// Verify BPH dashboard shows OpenedAt and ConfirmedAt ONLY (zero phone, ID, confirmer).
	monitor, _ := o.join(o.admin, pid, "bph", "monitor-link@himasif.test", "Monitor Link")
	var bphDash api.BirthdayDashboard
	if code := o.call("GET", o.scope(pid, "bph")+"/birthdays", monitor, nil, &bphDash); code != http.StatusOK {
		t.Fatalf("bph dashboard: %d", code)
	}
	var foundBPH *api.BirthdayPerson
	for i := range bphDash.People {
		if bphDash.People[i].Name == "Dina Ultah" {
			foundBPH = &bphDash.People[i]
		}
	}
	if foundBPH == nil || foundBPH.ID != id.Nil || foundBPH.Phone != "" || foundBPH.ConfirmedBy != "" || foundBPH.OpenedAt != cbRes.OpenedAt || foundBPH.ConfirmedAt != confirmRes.ConfirmedAt {
		t.Fatalf("BPH dashboard privacy or timestamp mismatch: %+v", foundBPH)
	}

	// Officer cannot be confirmed via link token -> 404.
	var officerID id.ID
	if err := o.st.DB().QueryRow(ctx, `select id from birthday_people where period_id=$1 and division_id=$2 and officer`, pid, did).Scan(&officerID); err != nil {
		t.Fatal(err)
	}
	officerTok, err := birthday.SignLinkToken(secret, birthday.LinkTokenClaims{
		PeriodID:   pid,
		DivisionID: did,
		PersonID:   officerID,
		Date:       "2026-11-02",
	}, reflNow)
	if err != nil {
		t.Fatal(err)
	}
	if code := callCallback(map[string]string{"X-Birthday-Token": secret}, birthdayLinkEventRequest{Token: officerTok, Event: "opened"}, nil); code != http.StatusNotFound {
		t.Fatalf("officer token: got %d, want 404", code)
	}

	// Mismatched month_day token -> 404.
	var personID id.ID
	if err := o.st.DB().QueryRow(ctx, `select id from birthday_people where period_id=$1 and division_id=$2 and not officer`, pid, did).Scan(&personID); err != nil {
		t.Fatal(err)
	}
	wrongDateTok, err := birthday.SignLinkToken(secret, birthday.LinkTokenClaims{
		PeriodID:   pid,
		DivisionID: did,
		PersonID:   personID,
		Date:       "2026-11-03",
	}, reflNow)
	if err != nil {
		t.Fatal(err)
	}
	if code := callCallback(map[string]string{"X-Birthday-Token": secret}, birthdayLinkEventRequest{Token: wrongDateTok, Event: "opened"}, nil); code != http.StatusNotFound {
		t.Fatalf("wrong month_day token: got %d, want 404", code)
	}

	// Closed period -> 409 Conflict (period_closed).
	if _, err := o.st.DB().Exec(ctx, `update periods set status=$2, closed_at=now() where id=$1`, pid, api.PeriodClosed); err != nil {
		t.Fatal(err)
	}
	if code := callCallback(map[string]string{"X-Birthday-Token": secret}, birthdayLinkEventRequest{Token: meta.CallbackToken, Event: "opened"}, nil); code != http.StatusConflict {
		t.Fatalf("closed period: got %d, want 409", code)
	}
}
