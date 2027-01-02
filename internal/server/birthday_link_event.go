package server

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/birthday"
	"github.com/himasifunej/himasif-space/internal/store"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

const birthdayConfirmedViaWALabel = "Anggota Kaderisasi (via WA)"

type birthdayLinkEventRequest struct {
	Token string `json:"token"`
	Event string `json:"event"`
}

type birthdayLinkEventResponse struct {
	OK          bool   `json:"ok"`
	OpenedAt    string `json:"openedAt,omitempty"`
	ConfirmedAt string `json:"confirmedAt,omitempty"`
}

type birthdayLinkEventResult struct {
	OpenedAt    *time.Time
	ConfirmedAt *time.Time
	Changed     bool
}

func birthdayCallbackSecret() string {
	return strings.TrimSpace(os.Getenv("HIMASIF_BIRTHDAY_TOKEN"))
}

func (s *Server) birthdayCallbackURL() string {
	base := strings.TrimRight(strings.TrimSpace(s.cfg.PublicURL), "/")
	if base == "" {
		return ""
	}
	return base + birthday.LinkCallbackPath
}

func constantTimeTokenEqual(got, want string) bool {
	return len(got) > 0 && len(want) > 0 && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func authenticateBirthdayCallback(r *http.Request, expected string) error {
	if expected == "" {
		return fail(http.StatusServiceUnavailable, api.CodeUnavailable, "Callback tautan ulang tahun belum dikonfigurasi.")
	}
	xTok := strings.TrimSpace(r.Header.Get("X-Birthday-Token"))
	rawAuth := strings.TrimSpace(r.Header.Get("Authorization"))
	var bearerTok string
	if rawAuth != "" {
		scheme, rest, ok := strings.Cut(rawAuth, " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") {
			return fail(http.StatusUnauthorized, api.CodeUnauthenticated, "Autentikasi callback tidak valid.")
		}
		bearerTok = strings.TrimSpace(rest)
		if !constantTimeTokenEqual(bearerTok, expected) {
			return fail(http.StatusUnauthorized, api.CodeUnauthenticated, "Autentikasi callback tidak valid.")
		}
	}
	if xTok != "" && !constantTimeTokenEqual(xTok, expected) {
		return fail(http.StatusUnauthorized, api.CodeUnauthenticated, "Autentikasi callback tidak valid.")
	}
	if xTok == "" && bearerTok == "" {
		return fail(http.StatusUnauthorized, api.CodeUnauthenticated, "Autentikasi callback tidak valid.")
	}
	return nil
}

func (s *Server) birthdayLinkEvent(w http.ResponseWriter, r *http.Request) error {
	secret := birthdayCallbackSecret()
	if err := authenticateBirthdayCallback(r, secret); err != nil {
		return err
	}
	var req birthdayLinkEventRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Event != "opened" && req.Event != "confirmed" {
		return badRequest("Event tautan ulang tahun harus opened atau confirmed.")
	}
	now := s.now().In(timeutil.Zone("Asia/Jakarta"))
	claims, err := birthday.VerifyLinkToken(secret, req.Token, now)
	if err != nil {
		if errors.Is(err, birthday.ErrExpiredLinkToken) {
			return fail(http.StatusGone, api.CodeInvalidToken, "Token tautan ulang tahun sudah kedaluwarsa.")
		}
		return fail(http.StatusBadRequest, api.CodeInvalidToken, "Token tautan ulang tahun tidak valid.")
	}

	var res birthdayLinkEventResult
	err = s.store.Tx(r.Context(), func(q store.Querier) error {
		var txErr error
		res, txErr = applyBirthdayLinkEvent(r.Context(), q, claims, req.Event, now)
		if txErr != nil {
			return txErr
		}
		if res.Changed {
			pid, did := claims.PeriodID, claims.DivisionID
			return s.record(r, q, nil, store.AuditEvent{
				ActorKind:  "system",
				Action:     "birthday.link_" + req.Event,
				Source:     "wa",
				PeriodID:   &pid,
				ScopeType:  "division",
				ScopeID:    &did,
				TargetType: "division",
				TargetID:   &did,
				OccurredAt: now,
			})
		}
		return nil
	})
	if err != nil {
		return err
	}
	if res.Changed {
		s.realtime.publish(claims.PeriodID)
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, birthdayLinkEventResponse{
		OK:          true,
		OpenedAt:    birthdayTimestamp(res.OpenedAt),
		ConfirmedAt: birthdayTimestamp(res.ConfirmedAt),
	})
	return nil
}

func applyBirthdayLinkEvent(ctx context.Context, q store.Querier, claims birthday.LinkTokenClaims, event string, now time.Time) (birthdayLinkEventResult, error) {
	if event != "opened" && event != "confirmed" {
		return birthdayLinkEventResult{}, badRequest("Event tautan ulang tahun harus opened atau confirmed.")
	}
	bdayDate, err := time.Parse(time.DateOnly, claims.Date)
	if err != nil {
		return birthdayLinkEventResult{}, fail(http.StatusBadRequest, api.CodeInvalidToken, "Token tautan ulang tahun tidak valid.")
	}

	var periodStatus string
	err = q.QueryRow(ctx, `select status from periods where id=$1 for share`, claims.PeriodID).Scan(&periodStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return birthdayLinkEventResult{}, errNotFound
	}
	if err != nil {
		return birthdayLinkEventResult{}, err
	}
	if periodStatus != api.PeriodActive {
		return birthdayLinkEventResult{}, errPeriodClosed
	}

	var found bool
	err = q.QueryRow(ctx, `select exists(
		select 1 from birthday_people
		where period_id=$1 and division_id=$2 and id=$3
			and active and not officer and month_day=$4
	)`, claims.PeriodID, claims.DivisionID, claims.PersonID, bdayDate.Format("01-02")).Scan(&found)
	if err != nil {
		return birthdayLinkEventResult{}, err
	}
	if !found {
		return birthdayLinkEventResult{}, errNotFound
	}

	var changed bool
	switch event {
	case "opened":
		tag, execErr := q.Exec(ctx, `insert into birthday_link_opens(period_id,division_id,person_id,birthday,opened_at)
			values($1,$2,$3,$4,$5)
			on conflict(period_id,division_id,person_id,birthday) do nothing`,
			claims.PeriodID, claims.DivisionID, claims.PersonID, bdayDate, now)
		if execErr != nil {
			return birthdayLinkEventResult{}, execErr
		}
		changed = tag.RowsAffected() > 0
	case "confirmed":
		tag, execErr := q.Exec(ctx, `insert into birthday_confirmations(period_id,division_id,person_id,birthday,actor_id,confirmed_at)
			values($1,$2,$3,$4,null,$5)
			on conflict(period_id,division_id,person_id,birthday) do nothing`,
			claims.PeriodID, claims.DivisionID, claims.PersonID, bdayDate, now)
		if execErr != nil {
			return birthdayLinkEventResult{}, execErr
		}
		changed = tag.RowsAffected() > 0
	}

	var openedAt, confirmedAt *time.Time
	err = q.QueryRow(ctx, `select
		(select opened_at from birthday_link_opens where period_id=$1 and division_id=$2 and person_id=$3 and birthday=$4),
		(select confirmed_at from birthday_confirmations where period_id=$1 and division_id=$2 and person_id=$3 and birthday=$4)`,
		claims.PeriodID, claims.DivisionID, claims.PersonID, bdayDate).Scan(&openedAt, &confirmedAt)
	if err != nil {
		return birthdayLinkEventResult{}, err
	}
	return birthdayLinkEventResult{
		OpenedAt:    openedAt,
		ConfirmedAt: confirmedAt,
		Changed:     changed,
	}, nil
}
