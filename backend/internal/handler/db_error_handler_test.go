package handler

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/middleware"
	"eventer-map-backend/internal/service"
	"eventer-map-backend/internal/store"

	"github.com/google/uuid"
)

// A DB failure must surface as a generic 500, not as a reason that blames the user.
func TestDBErrorsAreNotReportedAsUserErrors(t *testing.T) {
	userID, eventID := uuid.New(), uuid.New()
	now := time.Now().UTC()
	var failOn string
	db := sql.OpenDB(&handlerStubConnector{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if failOn != "" && strings.Contains(query, failOn) {
				return nil, errors.New("pq: secret detail")
			}
			switch {
			case strings.Contains(query, "FROM verification_tokens") && failOn != "":
				return &handlerStubRows{
					cols: []string{"email", "code", "expires_at", "attempts", "send_count", "send_window_started_at"},
					data: [][]driver.Value{{"u@example.com", "123456", now.Add(time.Minute), int64(0), int64(1), now}},
				}, nil
			case strings.Contains(query, "FROM users"):
				return &handlerStubRows{
					cols: []string{
						"id", "email", "display_name", "password_hash", "google_id",
						"is_banned", "created_at", "updated_at", "is_email_verified",
						"last_artist_feed_checked_at", "role", "x_id", "x_username", "experience", "tokens", "token_version", "failed_login_attempts", "login_locked_until", "profile_image_url",
					},
					data: [][]driver.Value{{
						userID.String(), "u@example.com", "tester", nil, nil,
						false, now, now, true, now, "USER", nil, nil, int64(0), int64(0), int64(0), int64(0), nil, nil,
					}},
				}, nil
			case strings.Contains(query, "FROM events"):
				return &handlerStubRows{
					cols: []string{
						"id", "title", "venue_id", "opening_time", "start_time", "end_time",
						"related_links", "rating_sum", "rating_count", "status", "author_id",
						"created_at", "updated_at", "credit_score", "credit_count",
						"high_credit_since", "low_credit_since", "ultra_orange_count", "ultra_orange_expires_at",
						"event_type", "category",
					},
					data: [][]driver.Value{{
						eventID.String(), "Show", nil, nil, now, now,
						"{}", float64(0), int64(0), "APPROVED", nil,
						now, now, int64(0), int64(0), nil, nil, int64(0), nil,
						"SINGLE", "OTHER",
					}},
				}, nil
			}
			return &handlerStubRows{}, nil
		},
	})
	defer db.Close()

	st := store.New(db)
	mux := http.NewServeMux()
	HandlerFromMux(NewServer(&service.Services{
		Auth:  service.NewAuthServiceWithXOAuth(st, nil, nil, nil),
		Event: service.NewEventService(st),
	}), mux)
	h := middleware.AuthMiddleware(mux)
	token := signTestAccessToken(t, userID)

	verify, verifyBody := "/auth/signup/verify", `{"email":"u@example.com","code":"123456"}`
	rate, rateBody := "/events/"+eventID.String()+"/rate", `{"score":5}`
	for _, tc := range []struct {
		name, path, body, failOn string
		status                   int
		want                     string
	}{
		{"verify without a pending code", verify, verifyBody, "", http.StatusBadRequest, `"code":"INVALID_VERIFY_CODE"`},
		{"verify when the code lookup fails", verify, verifyBody, "FROM verification_tokens", http.StatusInternalServerError, "Failed to verify email"},
		{"verify when a later query fails", verify, verifyBody, "FROM users", http.StatusInternalServerError, "Failed to verify email"},
		{"rate without attending", rate, rateBody, "", http.StatusForbidden, `"code":"NOT_ATTENDEE"`},
		{"rate when the attendance lookup fails", rate, rateBody, "FROM event_user_actions", http.StatusInternalServerError, "Failed to rate event"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			failOn = tc.failOn
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			if tc.path == rate {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			body := rec.Body.String()
			if rec.Code != tc.status || !strings.Contains(body, tc.want) || strings.Contains(body, "secret detail") {
				t.Fatalf("got %d %s, want %d containing %q", rec.Code, body, tc.status, tc.want)
			}
		})
	}
}
