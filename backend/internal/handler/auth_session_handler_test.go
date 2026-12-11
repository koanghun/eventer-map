package handler

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/middleware"
	"eventer-map-backend/internal/service"
	"eventer-map-backend/internal/store"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func TestAuthSessionEndpoints(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-handler-secret")
	userID := uuid.New()
	now := time.Now().UTC()
	hash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}

	var dbErr error
	tokenVersion := int64(1)
	db := sql.OpenDB(&handlerStubConnector{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if dbErr != nil {
				return nil, dbErr
			}
			if strings.Contains(query, "FROM users") {
				return &handlerStubRows{
					cols: []string{
						"id", "email", "display_name", "password_hash", "google_id",
						"is_banned", "created_at", "updated_at", "is_email_verified",
						"last_artist_feed_checked_at", "role", "x_id", "x_username", "experience", "tokens", "token_version", "failed_login_attempts", "login_locked_until", "profile_image_url",
					},
					data: [][]driver.Value{{
						userID.String(), "u@example.com", "tester", string(hash), nil,
						false, now, now, true, now, "USER", nil, nil, int64(0), int64(0), tokenVersion, int64(0), nil, nil,
					}},
				}, nil
			}
			return &handlerStubRows{}, nil
		},
	})
	repo := store.New(db)
	authSvc := service.NewAuthServiceWithXOAuth(repo, nil, nil, nil)
	mux := http.NewServeMux()
	HandlerFromMux(NewServer(&service.Services{Auth: authSvc, User: service.NewUserService(repo)}), mux)
	h := middleware.AuthMiddleware(mux)

	signRefresh := func(tv int64) string {
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"user_id": userID.String(),
			"type":    "refresh",
			"tv":      tv,
			"exp":     time.Now().Add(time.Hour).Unix(),
		}).SignedString(service.GetJWTSecret())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	do := func(method, path, body, refreshToken string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if refreshToken != "" {
			req.AddCookie(&http.Cookie{Name: "refreshToken", Value: refreshToken})
		}
		if strings.HasPrefix(path, "/users/") {
			req.Header.Set("Authorization", "Bearer "+signTestAccessToken(t, userID))
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	refreshCookie := func(rec *httptest.ResponseRecorder) *http.Cookie {
		for _, c := range rec.Result().Cookies() {
			if c.Name == "refreshToken" {
				return c
			}
		}
		return nil
	}

	t.Run("refresh with current token version returns 200 and a new cookie", func(t *testing.T) {
		rec := do(http.MethodPost, "/auth/refresh", "", signRefresh(1))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if c := refreshCookie(rec); c == nil || c.Value == "" {
			t.Fatal("expected a new refreshToken cookie")
		}
	})

	t.Run("refresh with a revoked token version returns 401", func(t *testing.T) {
		if rec := do(http.MethodPost, "/auth/refresh", "", signRefresh(0)); rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("refresh DB failure returns 500, not 401", func(t *testing.T) {
		dbErr = errors.New("db down")
		defer func() { dbErr = nil }()
		if rec := do(http.MethodPost, "/auth/refresh", "", signRefresh(1)); rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
	})

	t.Run("logout clears the cookie even when revocation fails", func(t *testing.T) {
		dbErr = errors.New("db down")
		defer func() { dbErr = nil }()
		rec := do(http.MethodPost, "/auth/logout", "", signRefresh(1))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
		if c := refreshCookie(rec); c == nil || c.MaxAge >= 0 {
			t.Fatalf("expected an expired refreshToken cookie, got %+v", c)
		}
	})

	t.Run("password change rejects weak passwords with INVALID_PASSWORD", func(t *testing.T) {
		rec := do(http.MethodPut, "/users/me/password", `{"currentPassword":"Secret123","newPassword":"onlyletters"}`, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
		var body map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil || body["code"] != "INVALID_PASSWORD" {
			t.Fatalf("body = %v (err %v), want code INVALID_PASSWORD", body, err)
		}
	})

	t.Run("password change reissues the refresh cookie for this device", func(t *testing.T) {
		rec := do(http.MethodPut, "/users/me/password", `{"currentPassword":"Secret123","newPassword":"NewPass123"}`, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if c := refreshCookie(rec); c == nil || c.Value == "" {
			t.Fatal("expected a reissued refreshToken cookie")
		}
	})
}
