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
	"github.com/lib/pq"

	"eventer-map-backend/internal/middleware"
	"eventer-map-backend/internal/service"
	"eventer-map-backend/internal/store"
)

// Report errors must surface as their documented status and error code.
func TestReportErrorsMapToStatusAndCode(t *testing.T) {
	me, other := uuid.New(), uuid.New()
	now := time.Now().UTC()
	type world struct {
		role         string
		threadAuthor uuid.UUID
		duplicate    bool
		reports24h   int64
	}
	serve := func(w world, method, path, body string) *httptest.ResponseRecorder {
		db := sql.OpenDB(&handlerStubConnector{
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				switch {
				case strings.Contains(query, "role = 'ADMIN' AND is_banned"):
					return &handlerStubRows{cols: []string{"id"}, data: [][]driver.Value{{uuid.NewString()}}}, nil
				case strings.Contains(query, "FROM users"):
					return &handlerStubRows{
						cols: []string{
							"id", "email", "display_name", "password_hash", "google_id",
							"is_banned", "created_at", "updated_at", "is_email_verified",
							"last_artist_feed_checked_at", "role", "x_id", "x_username", "experience", "tokens", "token_version", "failed_login_attempts", "login_locked_until", "profile_image_url",
						},
						data: [][]driver.Value{{
							me.String(), "me@example.com", "me", nil, nil,
							false, now, now, true, now, w.role, nil, nil, int64(0), int64(0), int64(0), int64(0), nil, nil,
						}},
					}, nil
				case strings.Contains(query, "COUNT(*)::int FROM content_reports"):
					return &handlerStubRows{cols: []string{"count"}, data: [][]driver.Value{{w.reports24h}}}, nil
				case strings.Contains(query, "INSERT INTO content_reports"):
					if w.duplicate {
						return nil, &pq.Error{Code: "23505", Constraint: "uq_content_reports_thread"}
					}
					return &handlerStubRows{
						cols: []string{"id", "reporter_id", "target_kind", "thread_id", "reply_id", "target_author_id", "target_content",
							"reason", "note", "status", "resolved_by", "resolved_at", "created_at"},
						data: [][]driver.Value{{uuid.NewString(), me.String(), "THREAD", uuid.NewString(), nil, other.String(), "body",
							"SPAM", "", "OPEN", nil, nil, now}},
					}, nil
				case strings.Contains(query, "FROM event_threads"):
					return &handlerStubRows{
						cols: []string{"id", "event_id", "author_id", "content", "recommend_count", "created_at", "updated_at"},
						data: [][]driver.Value{{uuid.NewString(), uuid.NewString(), w.threadAuthor.String(), "body", int64(0), now, now}},
					}, nil
				}
				return &handlerStubRows{}, nil
			},
		})
		defer db.Close()
		mux := http.NewServeMux()
		HandlerFromMux(NewServer(&service.Services{Thread: service.NewThreadService(store.New(db))}), mux)
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+signTestAccessToken(t, me))
		rec := httptest.NewRecorder()
		middleware.AuthMiddleware(mux).ServeHTTP(rec, req)
		return rec
	}

	thread := "/event-threads/" + uuid.NewString() + "/reports"
	cases := []struct {
		name         string
		w            world
		method, path string
		body         string
		wantStatus   int
		wantCode     string
	}{
		{"own post", world{threadAuthor: me}, http.MethodPost, thread, `{"reason":"SPAM"}`, http.StatusBadRequest, "CANNOT_REPORT_OWN_POST"},
		{"duplicate", world{threadAuthor: other, duplicate: true}, http.MethodPost, thread, `{"reason":"SPAM"}`, http.StatusConflict, "ALREADY_REPORTED"},
		{"bot over cap", world{role: service.RoleBot, threadAuthor: other, reports24h: service.BotReportDailyLimit}, http.MethodPost, thread, `{"reason":"SPAM"}`, http.StatusTooManyRequests, "BOT_RATE_LIMITED"},
		{"unknown reason", world{threadAuthor: other}, http.MethodPost, thread, `{"reason":"RUDE"}`, http.StatusBadRequest, ""},
		{"list by a user", world{}, http.MethodGet, "/content-reports", ``, http.StatusForbidden, ""},
		{"dismiss by a user", world{}, http.MethodPost, "/content-reports/" + uuid.NewString() + "/dismiss", ``, http.StatusForbidden, ""},
		{"filed", world{threadAuthor: other}, http.MethodPost, thread, `{"reason":"SPAM","note":"宣伝"}`, http.StatusNoContent, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := serve(c.w, c.method, c.path, c.body)
			if rec.Code != c.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, c.wantStatus, rec.Body.String())
			}
			if c.wantCode != "" && !strings.Contains(rec.Body.String(), `"code":"`+c.wantCode+`"`) {
				t.Fatalf("body %s missing code %s", rec.Body.String(), c.wantCode)
			}
		})
	}
}
