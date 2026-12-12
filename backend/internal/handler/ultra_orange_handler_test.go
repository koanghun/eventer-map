package handler

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"eventer-map-backend/internal/middleware"
	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/service"
	"eventer-map-backend/internal/store"
)

func TestPostEventsEventIdUltraOrange(t *testing.T) {
	bannedID, activeID, botID := uuid.New(), uuid.New(), uuid.New()
	liveEventID, endedEventID, pendingEventID := uuid.New(), uuid.New(), uuid.New()
	now := time.Now().UTC()

	db := sql.OpenDB(&handlerStubConnector{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM users"):
				isBanned := args[0].Value == bannedID.String()
				role := "USER"
				if args[0].Value == botID.String() {
					role = service.RoleBot
				}
				return &handlerStubRows{
					cols: []string{
						"id", "email", "display_name", "password_hash", "google_id",
						"is_banned", "created_at", "updated_at", "is_email_verified",
						"last_artist_feed_checked_at", "role", "x_id", "x_username", "experience", "tokens", "token_version", "failed_login_attempts", "login_locked_until", "profile_image_url",
					},
					data: [][]driver.Value{{
						args[0].Value, "u@example.com", "tester", nil, nil,
						isBanned, now, now, true, now, role, nil, nil, int64(0), int64(2), int64(0), int64(0), nil, nil,
					}},
				}, nil
			case strings.Contains(query, "FROM mascot_locations"):
				return &handlerStubRows{
					cols: []string{
						"user_id", "event_id", "from_latitude", "from_longitude", "to_latitude", "to_longitude",
						"departed_at", "arrives_at", "thread_posted_at", "ultra_orange_used_at",
					},
					data: [][]driver.Value{{
						botID.String(), liveEventID.String(), 35.0, 139.0, 35.0, 139.0,
						now.Add(-3 * time.Hour), now.Add(-time.Hour), nil, now,
					}},
				}, nil
			case strings.Contains(query, "FOR UPDATE"):
				var end time.Time
				status := "APPROVED"
				switch args[0].Value {
				case liveEventID.String():
					end = now.Add(24 * time.Hour)
				case pendingEventID.String():
					end = now.Add(24 * time.Hour)
					status = "PENDING"
				case endedEventID.String():
					end = now.Add(-time.Hour)
				default:
					return &handlerStubRows{}, nil
				}
				return &handlerStubRows{
					cols: []string{
						"id", "title", "venue_id", "opening_time", "start_time", "end_time",
						"related_links", "rating_sum", "rating_count", "status", "author_id",
						"created_at", "updated_at", "credit_score", "credit_count",
						"high_credit_since", "low_credit_since", "ultra_orange_count", "ultra_orange_expires_at",
						"event_type", "category",
					},
					data: [][]driver.Value{{
						args[0].Value, "Show", nil, nil, end.Add(-2 * time.Hour), end,
						"{}", float64(0), int64(0), status, nil,
						now, now, int64(0), int64(0), nil, nil, int64(0), nil,
						"SINGLE", "OTHER",
					}},
				}, nil
			case strings.Contains(query, "UPDATE events"):
				return &handlerStubRows{
					cols: []string{"ultra_orange_count", "ultra_orange_expires_at"},
					data: [][]driver.Value{{int64(8), now.Add(8 * time.Hour)}},
				}, nil
			}
			return &handlerStubRows{}, nil
		},
	})
	defer db.Close()

	srv := NewServer(&service.Services{Event: service.NewEventService(store.New(db))})
	mux := http.NewServeMux()
	HandlerFromMux(srv, mux)
	h := middleware.AuthMiddleware(mux)

	activeToken := signTestAccessToken(t, activeID)
	bannedToken := signTestAccessToken(t, bannedID)
	botToken := signTestAccessToken(t, botID)

	post := func(token string, eventID uuid.UUID, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/events/"+eventID.String()+"/ultra-orange", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	cases := []struct {
		name     string
		token    string
		eventID  uuid.UUID
		body     string
		wantCode int
		wantErr  string
	}{
		{"unauthenticated", "", liveEventID, `{"amount":1}`, http.StatusUnauthorized, ""},
		{"amount below range", activeToken, liveEventID, `{"amount":0}`, http.StatusBadRequest, ""},
		{"amount above range", activeToken, liveEventID, `{"amount":101}`, http.StatusBadRequest, ""},
		{"malformed body", activeToken, liveEventID, `{`, http.StatusBadRequest, ""},
		{"banned user", bannedToken, liveEventID, `{"amount":1}`, http.StatusForbidden, "USER_BANNED"},
		{"bot over its cap", botToken, liveEventID, `{"amount":6}`, http.StatusBadRequest, ""},
		{"bot away from the event", botToken, pendingEventID, `{"amount":1}`, http.StatusConflict, "MASCOT_NOT_AT_EVENT"},
		{"bot twice in one stay", botToken, liveEventID, `{"amount":1}`, http.StatusTooManyRequests, "BOT_RATE_LIMITED"},
		{"missing event", activeToken, uuid.New(), `{"amount":1}`, http.StatusNotFound, ""},
		{"ended event", activeToken, endedEventID, `{"amount":1}`, http.StatusConflict, "EVENT_ALREADY_ENDED"},
		{"pending event", activeToken, pendingEventID, `{"amount":1}`, http.StatusConflict, "EVENT_NOT_APPROVED"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := post(c.token, c.eventID, c.body)
			if rec.Code != c.wantCode {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, c.wantCode, rec.Body.String())
			}
			if c.wantErr != "" && !strings.Contains(rec.Body.String(), `"code":"`+c.wantErr+`"`) {
				t.Fatalf("body %s missing code %s", rec.Body.String(), c.wantErr)
			}
		})
	}

	t.Run("success returns boost and remaining balance", func(t *testing.T) {
		rec := post(activeToken, liveEventID, `{"amount":5}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
		}
		var got UltraOrangeResult
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got.EventId != liveEventID || got.UltraOrangeCount != 8 || got.RemainingUltraOranges != 2 || got.UltraOrangeExpiresAt.IsZero() {
			t.Fatalf("unexpected response: %+v", got)
		}
	})
}

func TestActiveUltraOrange(t *testing.T) {
	now := time.Now()
	future := sql.NullTime{Time: now.Add(time.Hour), Valid: true}
	past := sql.NullTime{Time: now.Add(-time.Second), Valid: true}

	if c, e := activeUltraOrange(4, future, now); *c != 4 || e == nil || !e.Equal(future.Time) {
		t.Fatalf("active boost: count=%d expires=%v", *c, e)
	}
	for name, exp := range map[string]sql.NullTime{"expired": past, "never boosted": {}} {
		if c, e := activeUltraOrange(4, exp, now); *c != 0 || e != nil {
			t.Fatalf("%s: count=%d expires=%v, want 0/nil", name, *c, e)
		}
	}
}

func TestUserProfileShowsNegativeUltraOrangeBalance(t *testing.T) {
	rec := httptest.NewRecorder()
	respondUserProfile(rec, &repository.User{ID: uuid.New(), DisplayName: "debtor", Role: "USER", Tokens: -5})

	var got UserProfile
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Tokens == nil || *got.Tokens != -5 {
		t.Fatalf("tokens = %v, want -5", got.Tokens)
	}
}
