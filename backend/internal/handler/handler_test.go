package handler

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/middleware"
	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/service"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type handlerStubConnector struct {
	queryFn func(query string, args []driver.NamedValue) (driver.Rows, error)
}

func (c *handlerStubConnector) Connect(context.Context) (driver.Conn, error) {
	return &handlerStubConn{queryFn: c.queryFn}, nil
}

func (c *handlerStubConnector) Driver() driver.Driver { return nil }

type handlerStubConn struct {
	queryFn func(query string, args []driver.NamedValue) (driver.Rows, error)
}

func (c *handlerStubConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}
func (c *handlerStubConn) Close() error              { return nil }
func (c *handlerStubConn) Begin() (driver.Tx, error) { return nil, errors.New("not implemented") }
func (c *handlerStubConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.queryFn != nil {
		return c.queryFn(query, args)
	}
	return &handlerStubRows{}, nil
}

type handlerStubRows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (r *handlerStubRows) Columns() []string { return r.cols }
func (r *handlerStubRows) Close() error      { return nil }
func (r *handlerStubRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

func signTestAccessToken(t *testing.T, userID uuid.UUID) string {
	t.Helper()
	t.Setenv("JWT_SECRET", "test-handler-secret")
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": userID.String(),
		"type":    "access",
		"exp":     time.Now().Add(time.Hour).Unix(),
	})
	signed, err := tok.SignedString(service.GetJWTSecret())
	if err != nil {
		t.Fatalf("failed to sign JWT: %v", err)
	}
	return signed
}

func newMultipartRequest(t *testing.T, method, target string, fields map[string]string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatalf("WriteField(%s): %v", k, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("multipart Close: %v", err)
	}
	req := httptest.NewRequest(method, target, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func TestRequireAndOptionalUserID(t *testing.T) {
	t.Run("rejects missing user ID", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		if id, ok := optionalUserID(req); ok || id != uuid.Nil {
			t.Fatalf("expected (Nil, false), got (%s, %v)", id, ok)
		}
		rec := httptest.NewRecorder()
		if id, ok := requireUserID(rec, req); ok || id != uuid.Nil {
			t.Fatalf("expected (Nil, false), got (%s, %v)", id, ok)
		}
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("rejects uuid.Nil in context", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, uuid.Nil))
		if id, ok := optionalUserID(req); ok || id != uuid.Nil {
			t.Fatalf("expected (Nil, false), got (%s, %v)", id, ok)
		}
		rec := httptest.NewRecorder()
		if id, ok := requireUserID(rec, req); ok || id != uuid.Nil {
			t.Fatalf("expected (Nil, false), got (%s, %v)", id, ok)
		}
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("accepts valid user ID", func(t *testing.T) {
		want := uuid.New()
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, want))
		rec := httptest.NewRecorder()
		got, ok := requireUserID(rec, req)
		if !ok || got != want {
			t.Fatalf("expected (%s, true), got (%s, %v)", want, got, ok)
		}
	})
}

func TestParseLimitOffset(t *testing.T) {
	limit, offset := parseLimitOffset(nil, nil, 20)
	if limit != 20 || offset != 0 {
		t.Fatalf("expected (20, 0), got (%d, %d)", limit, offset)
	}

	l, o := 50, 15
	limit, offset = parseLimitOffset(&l, &o, 20)
	if limit != 50 || offset != 15 {
		t.Fatalf("expected (50, 15), got (%d, %d)", limit, offset)
	}
}

func TestPointerAndSummaryHelpers(t *testing.T) {
	if nullableStringPtr("") != nil {
		t.Fatal("expected nil for empty string")
	}
	if p := nullableStringPtr("Tokyo"); p == nil || *p != "Tokyo" {
		t.Fatalf("expected Tokyo, got %v", p)
	}

	if nullableNonEmptyStringPtr(sql.NullString{Valid: false, String: "x"}) != nil {
		t.Fatal("expected nil for invalid NullString")
	}
	if nullableNonEmptyStringPtr(sql.NullString{Valid: true, String: ""}) != nil {
		t.Fatal("expected nil for empty NullString")
	}
	if p := nullableNonEmptyStringPtr(sql.NullString{Valid: true, String: "abc"}); p == nil || *p != "abc" {
		t.Fatalf("expected abc, got %v", p)
	}

	if nullableTimePtr(sql.NullTime{Valid: false}) != nil {
		t.Fatal("expected nil for invalid NullTime")
	}
	now := time.Now().UTC()
	if p := nullableTimePtr(sql.NullTime{Valid: true, Time: now}); p == nil || !p.Equal(now) {
		t.Fatalf("expected %v, got %v", now, p)
	}

	if nullableUUIDPtr(uuid.NullUUID{Valid: false}) != nil {
		t.Fatal("expected nil for invalid NullUUID")
	}
	uid := uuid.New()
	if p := nullableUUIDPtr(uuid.NullUUID{Valid: true, UUID: uid}); p == nil || uuid.UUID(*p) != uid {
		t.Fatalf("expected %s, got %v", uid, p)
	}

	if averageRating(10, 0) != nil {
		t.Fatal("expected nil rating when count is 0")
	}
	if r := averageRating(9, 2); r == nil || *r != 4.5 {
		t.Fatalf("expected 4.5, got %v", r)
	}
}

func TestPostArtistsAndPostVenuesBannedReturns403AndMissingReturns404(t *testing.T) {
	bannedID := uuid.New()
	activeID := uuid.New()
	now := time.Now().UTC()

	db := sql.OpenDB(&handlerStubConnector{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "FROM users") {
				isBanned := len(args) > 0 && args[0].Value == bannedID.String()
				uid := activeID
				if isBanned {
					uid = bannedID
				}
				return &handlerStubRows{
					cols: []string{
						"id", "email", "display_name", "password_hash", "google_id",
						"is_banned", "created_at", "updated_at", "is_email_verified",
						"last_artist_feed_checked_at", "role", "x_id", "x_username",
					},
					data: [][]driver.Value{{
						uid.String(), "u@example.com", "tester", nil, nil,
						isBanned, now, now, true, now, "USER", nil, nil,
					}},
				}, nil
			}
			// Simulate missing artist/venue rows
			return &handlerStubRows{}, nil
		},
	})
	defer db.Close()

	repo := repository.New(db)
	srv := NewServer(&service.Services{
		Artist: service.NewArtistService(repo, nil),
		Venue:  service.NewVenueService(repo),
		Event:  service.NewEventService(repo, db),
	})
	mux := http.NewServeMux()
	HandlerFromMux(srv, mux)
	h := middleware.AuthMiddleware(mux)

	bannedToken := signTestAccessToken(t, bannedID)
	activeToken := signTestAccessToken(t, activeID)

	t.Run("POST /artists returns 403 for banned user", func(t *testing.T) {
		req := newMultipartRequest(t, http.MethodPost, "/artists", map[string]string{
			"officialName": "Blocked Artist",
			"gender":       "FEMALE",
		})
		req.Header.Set("Authorization", "Bearer "+bannedToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("POST /venues returns 403 for banned user", func(t *testing.T) {
		body := `{"officialName":"Blocked Hall","latitude":35.68,"longitude":139.76}`
		req := httptest.NewRequest(http.MethodPost, "/venues", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+bannedToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("PUT/DELETE non-existent artist returns 404 not 403", func(t *testing.T) {
		targetID := uuid.NewString()
		putReq := newMultipartRequest(t, http.MethodPut, "/artists/"+targetID, map[string]string{
			"officialName": "Updated",
			"gender":       "MALE",
		})
		putReq.Header.Set("Authorization", "Bearer "+activeToken)
		putRec := httptest.NewRecorder()
		h.ServeHTTP(putRec, putReq)
		if putRec.Code != http.StatusNotFound {
			t.Fatalf("PUT /artists/{id}: expected 404, got %d (%s)", putRec.Code, putRec.Body.String())
		}

		delReq := httptest.NewRequest(http.MethodDelete, "/artists/"+targetID, nil)
		delReq.Header.Set("Authorization", "Bearer "+activeToken)
		delRec := httptest.NewRecorder()
		h.ServeHTTP(delRec, delReq)
		if delRec.Code != http.StatusNotFound {
			t.Fatalf("DELETE /artists/{id}: expected 404, got %d (%s)", delRec.Code, delRec.Body.String())
		}
	})

	t.Run("PUT/DELETE non-existent venue returns 404 not 403", func(t *testing.T) {
		targetID := uuid.NewString()
		body := `{"officialName":"Updated Hall","latitude":35.68,"longitude":139.76}`
		putReq := httptest.NewRequest(http.MethodPut, "/venues/"+targetID, strings.NewReader(body))
		putReq.Header.Set("Content-Type", "application/json")
		putReq.Header.Set("Authorization", "Bearer "+activeToken)
		putRec := httptest.NewRecorder()
		h.ServeHTTP(putRec, putReq)
		if putRec.Code != http.StatusNotFound {
			t.Fatalf("PUT /venues/{id}: expected 404, got %d (%s)", putRec.Code, putRec.Body.String())
		}

		delReq := httptest.NewRequest(http.MethodDelete, "/venues/"+targetID, nil)
		delReq.Header.Set("Authorization", "Bearer "+activeToken)
		delRec := httptest.NewRecorder()
		h.ServeHTTP(delRec, delReq)
		if delRec.Code != http.StatusNotFound {
			t.Fatalf("DELETE /venues/{id}: expected 404, got %d (%s)", delRec.Code, delRec.Body.String())
		}
	})

	t.Run("PUT non-existent event returns 404", func(t *testing.T) {
		targetID := uuid.NewString()
		putReq := newMultipartRequest(t, http.MethodPut, "/events/"+targetID, map[string]string{
			"title":   "Updated Live",
			"venueId": uuid.NewString(),
			"date":    "2026-12-01",
		})
		putReq.Header.Set("Authorization", "Bearer "+activeToken)
		putRec := httptest.NewRecorder()
		h.ServeHTTP(putRec, putReq)
		if putRec.Code != http.StatusNotFound {
			t.Fatalf("PUT /events/{id}: expected 404, got %d (%s)", putRec.Code, putRec.Body.String())
		}
	})
}

func TestGetUsersMeFollowingEventsNullVenueID(t *testing.T) {
	userID := uuid.New()
	eventID := uuid.New()
	now := time.Now().UTC()

	db := sql.OpenDB(&handlerStubConnector{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return &handlerStubRows{
				cols: []string{
					"id", "title", "venue_id", "opening_time", "start_time", "end_time",
					"related_links", "rating_sum", "rating_count", "status", "author_id",
					"created_at", "updated_at", "credit_score", "credit_count",
					"high_credit_since", "low_credit_since",
				},
				data: [][]driver.Value{{
					eventID.String(), "Venue-less Event", nil, nil, now, now.Add(2 * time.Hour),
					"{}", float64(0), int64(0), "APPROVED", nil,
					now, now, int64(0), int64(0), nil, nil,
				}},
			}, nil
		},
	})
	defer db.Close()

	srv := NewServer(&service.Services{
		User: service.NewUserService(repository.New(db)),
	})
	mux := http.NewServeMux()
	HandlerFromMux(srv, mux)
	h := middleware.AuthMiddleware(mux)

	req := httptest.NewRequest(http.MethodGet, "/users/me/following-events", nil)
	req.Header.Set("Authorization", "Bearer "+signTestAccessToken(t, userID))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	var items []EventSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 event, got %d", len(items))
	}
	if items[0].VenueId != nil {
		t.Fatalf("expected nil VenueId for NULL venue_id, got %v", *items[0].VenueId)
	}
}
