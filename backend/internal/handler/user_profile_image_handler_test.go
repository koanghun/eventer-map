package handler

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"image"
	"image/png"
	"mime/multipart"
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

func TestPutUsersMeProfileImageRejectsBadUploads(t *testing.T) {
	srv := NewServer(&service.Services{})
	cases := []struct {
		name string
		file []byte
		code string
	}{
		{"missing file", nil, ""},
		{"not a JPG or PNG", []byte("GIF89a...."), "INVALID_IMAGE_FORMAT"},
		{"over 5MB", make([]byte, maxArtistProfileImageSize+1), "IMAGE_TOO_LARGE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := multipart.NewWriter(&buf)
			if tc.file != nil {
				part, _ := w.CreateFormFile("profileImage", "a.gif")
				_, _ = part.Write(tc.file)
			}
			_ = w.Close()
			req := httptest.NewRequest(http.MethodPut, "/users/me/profile-image", &buf)
			req.Header.Set("Content-Type", w.FormDataContentType())
			req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, uuid.New()))
			rec := httptest.NewRecorder()

			srv.PutUsersMeProfileImage(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
			}
			if tc.code != "" && !strings.Contains(rec.Body.String(), `"code":"`+tc.code+`"`) {
				t.Fatalf("body %s missing code %s", rec.Body.String(), tc.code)
			}
		})
	}
}

type stubUser struct {
	role   string
	avatar any // nil or string
}

// serveProfileImage routes one authenticated request through a stub DB holding users.
func serveProfileImage(t *testing.T, me uuid.UUID, users map[uuid.UUID]stubUser, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	now := time.Now().UTC()
	db := sql.OpenDB(&handlerStubConnector{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if !strings.Contains(query, "FROM users") && !strings.Contains(query, "UPDATE users") {
				return &handlerStubRows{}, nil
			}
			// SetUserProfileImage binds the URL first, so find the id among the args.
			var id uuid.UUID
			for _, a := range args {
				if v, isStr := a.Value.(string); isStr {
					if parsed, err := uuid.Parse(v); err == nil {
						id = parsed
						break
					}
				}
			}
			u, ok := users[id]
			rows := &handlerStubRows{cols: []string{
				"id", "email", "display_name", "password_hash", "google_id",
				"is_banned", "created_at", "updated_at", "is_email_verified",
				"last_artist_feed_checked_at", "role", "x_id", "x_username", "experience", "tokens", "token_version", "failed_login_attempts", "login_locked_until", "profile_image_url",
			}}
			if ok {
				rows.data = [][]driver.Value{{
					id.String(), nil, "u", nil, nil,
					false, now, now, true, now, u.role, nil, nil, int64(0), int64(0), int64(0), int64(0), nil, u.avatar,
				}}
			}
			return rows, nil
		},
	})
	t.Cleanup(func() { _ = db.Close() })
	mux := http.NewServeMux()
	HandlerFromMux(NewServer(&service.Services{User: service.NewUserService(store.New(db))}), mux)
	req.Header.Set("Authorization", "Bearer "+signTestAccessToken(t, me))
	rec := httptest.NewRecorder()
	middleware.AuthMiddleware(mux).ServeHTTP(rec, req)
	return rec
}

func TestPutUsersMeProfileImageWithoutStorageIs503(t *testing.T) {
	me := uuid.New()
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, _ := w.CreateFormFile("profileImage", "me.png")
	_, _ = part.Write(img.Bytes())
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPut, "/users/me/profile-image", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())

	rec := serveProfileImage(t, me, map[uuid.UUID]stubUser{me: {role: "USER"}}, req)

	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "PROFILE_IMAGE_STORAGE_UNAVAILABLE") {
		t.Fatalf("got %d %s, want 503 PROFILE_IMAGE_STORAGE_UNAVAILABLE", rec.Code, rec.Body.String())
	}
}

func TestDeleteUserProfileImageStatuses(t *testing.T) {
	admin, user, target := uuid.New(), uuid.New(), uuid.New()
	avatar := "https://cdn.example.com/users/profiles/a.jpg"
	cases := []struct {
		name   string
		me     uuid.UUID
		target uuid.UUID
		avatar any
		want   int
	}{
		{"admin removes an avatar", admin, target, avatar, http.StatusNoContent},
		{"admin on a user without avatar", admin, target, nil, http.StatusNoContent},
		{"non-admin is forbidden", user, target, avatar, http.StatusForbidden},
		{"unknown user", admin, uuid.New(), nil, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			users := map[uuid.UUID]stubUser{
				admin:  {role: "ADMIN"},
				user:   {role: "USER"},
				target: {role: "USER", avatar: tc.avatar},
			}
			req := httptest.NewRequest(http.MethodDelete, "/users/"+tc.target.String()+"/profile-image", nil)
			if rec := serveProfileImage(t, tc.me, users, req); rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}
