package handler

import (
	"database/sql"
	"database/sql/driver"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"eventer-map-backend/internal/middleware"
	"eventer-map-backend/internal/service"
	"eventer-map-backend/internal/store"
)

// Every bot restriction must surface as its documented status and error code, not a generic 403/500.
func TestBotRestrictionsMapToErrorCodes(t *testing.T) {
	botID, arrivedAt, elsewhere := uuid.New(), uuid.New(), uuid.New()
	now := time.Now().UTC()

	db := sql.OpenDB(&handlerStubConnector{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM users"):
				return &handlerStubRows{
					cols: []string{
						"id", "email", "display_name", "password_hash", "google_id",
						"is_banned", "created_at", "updated_at", "is_email_verified",
						"last_artist_feed_checked_at", "role", "x_id", "x_username", "experience", "tokens", "token_version", "failed_login_attempts", "login_locked_until", "profile_image_url",
					},
					data: [][]driver.Value{{
						args[0].Value, "bot@example.com", "bot", nil, nil,
						false, now, now, true, now, service.RoleBot, nil, nil, int64(0), int64(0), int64(0), int64(0), nil, nil,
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
						args[0].Value, "Show", uuid.NewString(), nil, now, now.Add(48 * time.Hour),
						"{}", float64(0), int64(0), "APPROVED", nil,
						now, now, int64(0), int64(0), nil, nil, int64(0), nil,
						"SINGLE", "LIVE",
					}},
				}, nil
			case strings.Contains(query, "FROM venues"):
				return &handlerStubRows{
					cols: []string{
						"id", "official_name", "address", "latitude", "longitude",
						"related_links", "capacity", "rating_sum", "rating_count", "status",
						"author_id", "created_at", "updated_at", "credit_score", "credit_count",
						"high_credit_since", "low_credit_since", "normalized_name",
						"english_name", "normalized_english_name",
					},
					data: [][]driver.Value{{
						args[0].Value, "Hall", "Tokyo", 35.6, 139.7,
						"{}", nil, float64(0), int64(0), "APPROVED",
						nil, now, now, int64(0), int64(0),
						nil, nil, "hall", nil, nil,
					}},
				}, nil
			case strings.Contains(query, "FROM mascot_locations"):
				return &handlerStubRows{
					cols: []string{"user_id", "event_id", "from_latitude", "from_longitude", "to_latitude", "to_longitude", "departed_at", "arrives_at", "thread_posted_at", "ultra_orange_used_at"},
					data: [][]driver.Value{{botID.String(), arrivedAt.String(), 35.6, 139.7, 35.7, 139.8, now.Add(-2 * time.Hour), now.Add(-time.Minute), now, nil}},
				}, nil
			case strings.Contains(query, "COUNT(*)::int FROM event_thread_replies"):
				return &handlerStubRows{cols: []string{"count"}, data: [][]driver.Value{{int64(service.BotReplyDailyLimit)}}}, nil
			}
			return &handlerStubRows{}, nil
		},
	})
	defer db.Close()

	st := store.New(db)
	srv := NewServer(&service.Services{
		Event:  service.NewEventService(st),
		Thread: service.NewThreadService(st),
		Credit: service.NewCreditService(st, nil),
		Artist: service.NewArtistService(st, nil),
		Venue:  service.NewVenueService(st),
		Mascot: service.NewMascotService(st),
	})
	mux := http.NewServeMux()
	HandlerFromMux(srv, mux)
	h := middleware.AuthMiddleware(mux)
	token := signTestAccessToken(t, botID)
	id := uuid.New().String()

	form := func(fields ...string) string {
		var b strings.Builder
		for i := 0; i+1 < len(fields); i += 2 {
			b.WriteString("--B\r\nContent-Disposition: form-data; name=\"" + fields[i] + "\"\r\n\r\n" + fields[i+1] + "\r\n")
		}
		return b.String() + "--B--\r\n"
	}
	const multipartType = "multipart/form-data; boundary=B"

	cases := []struct {
		name, method, path, body string
		wantCode                 int
		wantErr                  string
		contentType              string
	}{
		{"create event", http.MethodPost, "/events", form("title", "ライブ", "venueId", id, "date", "2026-12-20"), http.StatusForbidden, "BOT_NOT_ALLOWED", multipartType},
		{"create artist", http.MethodPost, "/artists", form("officialName", "バンド", "gender", "UNKNOWN"), http.StatusForbidden, "BOT_NOT_ALLOWED", multipartType},
		{"create venue", http.MethodPost, "/venues", `{"officialName":"会場","latitude":35.6,"longitude":139.7}`, http.StatusForbidden, "BOT_NOT_ALLOWED", ""},
		{"modification request", http.MethodPost, "/modification-requests", `{"entityType":"EVENT","entityId":"` + id + `","proposedData":{"title":"x"}}`, http.StatusForbidden, "BOT_NOT_ALLOWED", ""},
		{"entity credit vote", http.MethodPut, "/events/" + id + "/credit", `{"score":1}`, http.StatusForbidden, "BOT_NOT_ALLOWED", ""},
		{"modification trust vote", http.MethodPut, "/modification-requests/" + id + "/trust", `{"score":1}`, http.StatusForbidden, "BOT_NOT_ALLOWED", ""},
		{"thread recommend", http.MethodPut, "/event-threads/" + id + "/recommend", ``, http.StatusForbidden, "BOT_NOT_ALLOWED", ""},
		{"event rating", http.MethodPost, "/events/" + id + "/rate", `{"score":5}`, http.StatusForbidden, "BOT_NOT_ALLOWED", ""},
		{"attend", http.MethodPut, "/events/" + id + "/action", `{"status":2}`, http.StatusForbidden, "BOT_NOT_ALLOWED", ""},
		{"thread before arriving", http.MethodPost, "/events/" + elsewhere.String() + "/threads", `{"content":"行きたい！"}`, http.StatusConflict, "MASCOT_NOT_AT_EVENT", ""},
		{"leaving too soon", http.MethodPut, "/mascot/destination", `{"eventId":"` + elsewhere.String() + `"}`, http.StatusConflict, "MASCOT_BUSY", ""},
		{"second thread in one stay", http.MethodPost, "/events/" + arrivedAt.String() + "/threads", `{"content":"行きたい！"}`, http.StatusTooManyRequests, "BOT_RATE_LIMITED", ""},
		{"reply over daily limit", http.MethodPost, "/event-threads/" + id + "/replies", `{"content":"ありがとう！"}`, http.StatusTooManyRequests, "BOT_RATE_LIMITED", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
			ct := c.contentType
			if ct == "" {
				ct = "application/json"
			}
			req.Header.Set("Content-Type", ct)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != c.wantCode {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, c.wantCode, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), `"code":"`+c.wantErr+`"`) {
				t.Fatalf("body %s missing code %s", rec.Body.String(), c.wantErr)
			}
		})
	}
}
