package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eventer-map-backend/internal/middleware"
	"eventer-map-backend/internal/service"

	"github.com/google/uuid"
)

func TestRespondGoogleOAuthError(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"not configured", fmt.Errorf("wrap: %w", service.ErrGoogleOAuthNotConfigured), http.StatusServiceUnavailable, "GOOGLE_OAUTH_NOT_CONFIGURED"},
		{"audience mismatch", service.ErrGoogleAudienceMismatch, http.StatusUnauthorized, "GOOGLE_TOKEN_AUDIENCE_MISMATCH"},
		{"upstream", service.ErrGoogleUpstream, http.StatusBadGateway, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			if !respondGoogleOAuthError(rec, tc.err) {
				t.Fatal("expected error to be handled")
			}
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if tc.wantCode != "" && !strings.Contains(rec.Body.String(), tc.wantCode) {
				t.Fatalf("body %q missing code %s", rec.Body.String(), tc.wantCode)
			}
		})
	}
	if respondGoogleOAuthError(httptest.NewRecorder(), errors.New("other")) {
		t.Fatal("unrelated error must not be handled")
	}
}

func TestGoogleEndpointsReturn503WhenNotConfigured(t *testing.T) {
	t.Setenv("ENV", "production")
	t.Setenv("GOOGLE_CLIENT_ID", "")
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "")

	srv := NewServer(&service.Services{Auth: &service.AuthService{}, User: &service.UserService{}})
	mux := http.NewServeMux()
	HandlerFromMux(srv, mux)
	h := middleware.AuthMiddleware(mux)

	check := func(t *testing.T, req *http.Request) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503 (body %s)", rec.Code, rec.Body.String())
		}
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if !strings.Contains(rec.Body.String(), "GOOGLE_OAUTH_NOT_CONFIGURED") {
			t.Fatalf("unexpected body %s", rec.Body.String())
		}
	}

	t.Run("POST /auth/google", func(t *testing.T) {
		check(t, httptest.NewRequest(http.MethodPost, "/auth/google", strings.NewReader(`{"idToken":"tok"}`)))
	})
	t.Run("POST /users/me/link-google", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/users/me/link-google", strings.NewReader(`{"idToken":"tok"}`))
		req.Header.Set("Authorization", "Bearer "+signTestAccessToken(t, uuid.New()))
		check(t, req)
	})
}
