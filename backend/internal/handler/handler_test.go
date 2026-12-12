package handler

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/middleware"
	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/service"
	"eventer-map-backend/internal/store"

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
func (c *handlerStubConn) Begin() (driver.Tx, error) { return &handlerStubTx{}, nil }
func (c *handlerStubConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return &handlerStubTx{}, nil
}
func (c *handlerStubConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}
func (c *handlerStubConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.queryFn != nil {
		return c.queryFn(query, args)
	}
	return &handlerStubRows{}, nil
}

type handlerStubTx struct{}

func (t *handlerStubTx) Commit() error   { return nil }
func (t *handlerStubTx) Rollback() error { return nil }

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

type handlerStubUploader struct {
	calls       int
	contentType string
	payload     []byte
	returnURL   string
	err         error
	deletedURLs []string
}

func (u *handlerStubUploader) UploadArtistProfileImage(_ context.Context, body io.Reader, contentType string) (string, error) {
	u.calls++
	u.contentType = contentType
	data, err := io.ReadAll(body)
	if err != nil {
		return "", err
	}
	u.payload = data
	if u.err != nil {
		return "", u.err
	}
	return u.returnURL, nil
}

func (u *handlerStubUploader) DeleteArtistProfileImageByURL(_ context.Context, imageURL string) error {
	u.deletedURLs = append(u.deletedURLs, imageURL)
	return nil
}

func newMultipartRequest(t *testing.T, method, target string, fields map[string]string) *http.Request {
	t.Helper()
	return newMultipartRequestWithFile(t, method, target, fields, "", "", nil)
}

func newMultipartRequestWithFile(t *testing.T, method, target string, fields map[string]string, fileField, fileName string, fileBytes []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatalf("WriteField(%s): %v", k, err)
		}
	}
	if fileField != "" {
		fw, err := w.CreateFormFile(fileField, fileName)
		if err != nil {
			t.Fatalf("CreateFormFile(%s): %v", fileField, err)
		}
		if _, err := fw.Write(fileBytes); err != nil {
			t.Fatalf("Write file bytes: %v", err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("multipart Close: %v", err)
	}
	req := httptest.NewRequest(method, target, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func TestPutArtistsArtistIdProfileImage(t *testing.T) {
	adminID := uuid.New()
	authorID := uuid.New()
	artistID := uuid.New()
	now := time.Now().UTC()
	validPNG := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00, 0x00, 0x00, 0x0d, 'I', 'H', 'D', 'R'}

	newHandler := func(uploader *handlerStubUploader) http.Handler {
		db := sql.OpenDB(&handlerStubConnector{
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				if strings.Contains(query, "FROM users") {
					role := "USER"
					uid := authorID
					if len(args) > 0 && args[0].Value == adminID.String() {
						role = "ADMIN"
						uid = adminID
					}
					return &handlerStubRows{
						cols: []string{
							"id", "email", "display_name", "password_hash", "google_id",
							"is_banned", "created_at", "updated_at", "is_email_verified",
							"last_artist_feed_checked_at", "role", "x_id", "x_username", "experience", "tokens", "token_version", "failed_login_attempts", "login_locked_until", "profile_image_url",
						},
						data: [][]driver.Value{{
							uid.String(), "u@example.com", "tester", nil, nil,
							false, now, now, true, now, role, nil, nil, int64(0), int64(0), int64(0), int64(0), nil, nil,
						}},
					}, nil
				}
				if strings.Contains(query, "FROM artists") {
					return &handlerStubRows{
						cols: []string{
							"id", "official_name", "hiragana", "gender", "profile_image_url",
							"rating_sum", "rating_count", "status", "author_id",
							"created_at", "updated_at", "disambiguation",
							"credit_score", "credit_count", "high_credit_since", "low_credit_since",
						},
						data: [][]driver.Value{{
							artistID.String(), "Perfume", nil, "FEMALE", nil,
							float64(0), int64(0), "PENDING", authorID.String(),
							now, now, nil, int64(0), int64(0), nil, nil,
						}},
					}, nil
				}
				if strings.Contains(query, "UPDATE artists") {
					var profileURL driver.Value
					if len(args) >= 5 {
						profileURL = args[4].Value
					}
					officialName := "Perfume"
					if len(args) >= 1 {
						if s, ok := args[0].Value.(string); ok {
							officialName = s
						}
					}
					return &handlerStubRows{
						cols: []string{
							"id", "official_name", "hiragana", "gender", "profile_image_url",
							"rating_sum", "rating_count", "status", "author_id",
							"created_at", "updated_at", "disambiguation",
							"credit_score", "credit_count", "high_credit_since", "low_credit_since",
						},
						data: [][]driver.Value{{
							artistID.String(), officialName, nil, "FEMALE", profileURL,
							float64(0), int64(0), "PENDING", authorID.String(),
							now, now, nil, int64(0), int64(0), nil, nil,
						}},
					}, nil
				}
				return &handlerStubRows{}, nil
			},
		})
		t.Cleanup(func() { _ = db.Close() })

		srv := NewServer(&service.Services{
			Artist: service.NewArtistService(store.New(db), uploader),
		})
		mux := http.NewServeMux()
		HandlerFromMux(srv, mux)
		return middleware.AuthMiddleware(mux)
	}

	adminToken := signTestAccessToken(t, adminID)
	authorToken := signTestAccessToken(t, authorID)

	t.Run("admin uploads valid PNG and receives updated profileImageUrl", func(t *testing.T) {
		uploader := &handlerStubUploader{returnURL: "https://cdn.example.com/artists/profiles/updated.png"}
		h := newHandler(uploader)

		req := newMultipartRequestWithFile(t, http.MethodPut, "/artists/"+artistID.String(), map[string]string{
			"officialName": "Perfume",
			"gender":       "FEMALE",
		}, "profileImage", "avatar.png", validPNG)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
		}
		if uploader.calls != 1 || uploader.contentType != "image/png" || !bytes.Equal(uploader.payload, validPNG) {
			t.Fatalf("expected full rewound PNG bytes, got calls=%d type=%q len=%d", uploader.calls, uploader.contentType, len(uploader.payload))
		}
		var resp Artist
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if resp.ProfileImageUrl == nil || *resp.ProfileImageUrl != uploader.returnURL {
			t.Fatalf("expected profileImageUrl %q, got %v", uploader.returnURL, resp.ProfileImageUrl)
		}
	})

	t.Run("accepts MIXED and UNKNOWN gender and rejects undefined gender", func(t *testing.T) {
		h := newHandler(&handlerStubUploader{})
		for gender, want := range map[string]int{"MIXED": http.StatusOK, "UNKNOWN": http.StatusOK, "OTHER": http.StatusBadRequest} {
			req := newMultipartRequestWithFile(t, http.MethodPut, "/artists/"+artistID.String(), map[string]string{
				"officialName": "Perfume",
				"gender":       gender,
			}, "", "", nil)
			req.Header.Set("Authorization", "Bearer "+adminToken)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != want {
				t.Fatalf("gender %q: expected %d, got %d (%s)", gender, want, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("rejects invalid image content with 400", func(t *testing.T) {
		uploader := &handlerStubUploader{returnURL: "https://cdn.example.com/unused.png"}
		h := newHandler(uploader)

		req := newMultipartRequestWithFile(t, http.MethodPut, "/artists/"+artistID.String(), map[string]string{
			"officialName": "Perfume",
			"gender":       "FEMALE",
		}, "profileImage", "avatar.png", []byte("not-an-image"))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d (%s)", rec.Code, rec.Body.String())
		}
		if uploader.calls != 0 {
			t.Fatalf("expected 0 uploader calls, got %d", uploader.calls)
		}
	})

	t.Run("rejects disambiguation exceeding 100 runes with 400", func(t *testing.T) {
		uploader := &handlerStubUploader{returnURL: "https://cdn.example.com/unused.png"}
		h := newHandler(uploader)

		req := newMultipartRequestWithFile(t, http.MethodPut, "/artists/"+artistID.String(), map[string]string{
			"officialName":   "Perfume",
			"gender":         "FEMALE",
			"disambiguation": strings.Repeat("あ", 101),
		}, "", "", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("non-admin author uploading profileImage on PENDING artist returns 200", func(t *testing.T) {
		uploader := &handlerStubUploader{returnURL: "https://cdn.example.com/artists/profiles/author.png"}
		h := newHandler(uploader)

		req := newMultipartRequestWithFile(t, http.MethodPut, "/artists/"+artistID.String(), map[string]string{
			"officialName": "Perfume",
			"gender":       "FEMALE",
		}, "profileImage", "avatar.png", validPNG)
		req.Header.Set("Authorization", "Bearer "+authorToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
		}
		if uploader.calls != 1 {
			t.Fatalf("expected 1 uploader call, got %d", uploader.calls)
		}
		var resp Artist
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if resp.ProfileImageUrl == nil || *resp.ProfileImageUrl != uploader.returnURL {
			t.Fatalf("expected profileImageUrl %q, got %v", uploader.returnURL, resp.ProfileImageUrl)
		}
	})
}

func TestCreateArtistProfileImageModificationRequest(t *testing.T) {
	adminID := uuid.New()
	userID := uuid.New()
	artistID := uuid.New()
	now := time.Now().UTC()
	validPNG := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00, 0x00, 0x00, 0x0d, 'I', 'H', 'D', 'R'}

	newHandler := func(artistStatus string, uploader *handlerStubUploader) http.Handler {
		db := sql.OpenDB(&handlerStubConnector{
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				if strings.Contains(query, "FROM users") {
					role := "USER"
					uid := userID
					if len(args) > 0 && args[0].Value == adminID.String() {
						role = "ADMIN"
						uid = adminID
					}
					return &handlerStubRows{
						cols: []string{
							"id", "email", "display_name", "password_hash", "google_id",
							"is_banned", "created_at", "updated_at", "is_email_verified",
							"last_artist_feed_checked_at", "role", "x_id", "x_username", "experience", "tokens", "token_version", "failed_login_attempts", "login_locked_until", "profile_image_url",
						},
						data: [][]driver.Value{{
							uid.String(), "u@example.com", "tester", nil, nil,
							false, now, now, true, now, role, nil, nil, int64(0), int64(0), int64(0), int64(0), nil, nil,
						}},
					}, nil
				}
				if strings.Contains(query, "FROM artists") {
					return &handlerStubRows{
						cols: []string{
							"id", "official_name", "hiragana", "gender", "profile_image_url",
							"rating_sum", "rating_count", "status", "author_id",
							"created_at", "updated_at", "disambiguation",
							"credit_score", "credit_count", "high_credit_since", "low_credit_since",
						},
						data: [][]driver.Value{{
							artistID.String(), "Perfume", nil, "FEMALE", "https://cdn.example.com/artists/profiles/old.png",
							float64(0), int64(0), artistStatus, userID.String(),
							now, now, nil, int64(0), int64(0), nil, nil,
						}},
					}, nil
				}
				if strings.Contains(query, "UPDATE artists") {
					var profileURL driver.Value
					if len(args) >= 5 {
						profileURL = args[4].Value
					}
					return &handlerStubRows{
						cols: []string{
							"id", "official_name", "hiragana", "gender", "profile_image_url",
							"rating_sum", "rating_count", "status", "author_id",
							"created_at", "updated_at", "disambiguation",
							"credit_score", "credit_count", "high_credit_since", "low_credit_since",
						},
						data: [][]driver.Value{{
							artistID.String(), "Perfume", nil, "FEMALE", profileURL,
							float64(0), int64(0), artistStatus, userID.String(),
							now, now, nil, int64(0), int64(0), nil, nil,
						}},
					}, nil
				}
				if strings.Contains(query, "INSERT INTO modification_requests") {
					reqID := uuid.New()
					var proposed []byte
					if len(args) >= 4 {
						if b, ok := args[3].Value.([]byte); ok {
							proposed = b
						}
					}
					reason := ""
					if len(args) >= 5 {
						if s, ok := args[4].Value.(string); ok {
							reason = s
						}
					}
					return &handlerStubRows{
						cols: []string{
							"id", "entity_type", "entity_id", "author_id", "proposed_data",
							"reason", "status", "trust_score", "trust_count",
							"high_trust_since", "low_trust_since", "resolved_at", "created_at", "updated_at",
						},
						data: [][]driver.Value{{
							reqID.String(), "ARTIST", artistID.String(), userID.String(), proposed,
							reason, "PENDING", int64(0), int64(0), nil, nil, nil, now, now,
						}},
					}, nil
				}
				return &handlerStubRows{}, nil
			},
		})
		t.Cleanup(func() { _ = db.Close() })

		srv := NewServer(&service.Services{
			Credit: service.NewCreditService(store.New(db), uploader),
		})
		mux := http.NewServeMux()
		HandlerFromMux(srv, mux)
		return middleware.AuthMiddleware(mux)
	}

	adminToken := signTestAccessToken(t, adminID)
	userToken := signTestAccessToken(t, userID)

	t.Run("regular user uploads valid PNG on APPROVED artist and gets 201 PENDING", func(t *testing.T) {
		uploader := &handlerStubUploader{returnURL: "https://cdn.example.com/artists/profiles/proposed.png"}
		h := newHandler("APPROVED", uploader)

		req := newMultipartRequestWithFile(t, http.MethodPost, "/artists/"+artistID.String()+"/profile-image-requests", map[string]string{
			"reason": "공식 프로필 사진 교체",
		}, "profileImage", "avatar.png", validPNG)
		req.Header.Set("Authorization", "Bearer "+userToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d (%s)", rec.Code, rec.Body.String())
		}
		if uploader.calls != 1 {
			t.Fatalf("expected 1 upload, got %d", uploader.calls)
		}
		var resp ModificationRequest
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if resp.Status != ModificationRequestStatusPENDING {
			t.Fatalf("expected PENDING status, got %s", resp.Status)
		}
		if resp.ProposedData["profileImageUrl"] != uploader.returnURL {
			t.Fatalf("expected proposedData.profileImageUrl=%q, got %+v", uploader.returnURL, resp.ProposedData)
		}
	})

	t.Run("admin uploads valid PNG on APPROVED artist and gets 201 APPLIED immediately", func(t *testing.T) {
		uploader := &handlerStubUploader{returnURL: "https://cdn.example.com/artists/profiles/admin-applied.png"}
		h := newHandler("APPROVED", uploader)

		req := newMultipartRequestWithFile(t, http.MethodPost, "/artists/"+artistID.String()+"/profile-image-requests", map[string]string{
			"reason": "관리자 즉시 반영",
		}, "profileImage", "avatar.png", validPNG)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d (%s)", rec.Code, rec.Body.String())
		}
		var resp ModificationRequest
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if resp.Status != ModificationRequestStatusAPPLIED {
			t.Fatalf("expected APPLIED status, got %s", resp.Status)
		}
		if len(uploader.deletedURLs) != 1 || uploader.deletedURLs[0] != "https://cdn.example.com/artists/profiles/old.png" {
			t.Fatalf("expected old image cleanup, got %+v", uploader.deletedURLs)
		}
	})

	t.Run("missing file or invalid image bytes returns 400", func(t *testing.T) {
		uploader := &handlerStubUploader{returnURL: "https://cdn.example.com/unused.png"}
		h := newHandler("APPROVED", uploader)

		missingReq := newMultipartRequestWithFile(t, http.MethodPost, "/artists/"+artistID.String()+"/profile-image-requests", map[string]string{}, "", "", nil)
		missingReq.Header.Set("Authorization", "Bearer "+userToken)
		missingRec := httptest.NewRecorder()
		h.ServeHTTP(missingRec, missingReq)
		if missingRec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for missing file, got %d", missingRec.Code)
		}

		badReq := newMultipartRequestWithFile(t, http.MethodPost, "/artists/"+artistID.String()+"/profile-image-requests", map[string]string{}, "profileImage", "bad.png", []byte("not-an-image"))
		badReq.Header.Set("Authorization", "Bearer "+userToken)
		badRec := httptest.NewRecorder()
		h.ServeHTTP(badRec, badReq)
		if badRec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid bytes, got %d", badRec.Code)
		}
		if uploader.calls != 0 {
			t.Fatalf("expected 0 upload calls, got %d", uploader.calls)
		}
	})

	t.Run("non-APPROVED artist returns 400 without uploading", func(t *testing.T) {
		uploader := &handlerStubUploader{returnURL: "https://cdn.example.com/unused.png"}
		h := newHandler("PENDING", uploader)

		req := newMultipartRequestWithFile(t, http.MethodPost, "/artists/"+artistID.String()+"/profile-image-requests", map[string]string{}, "profileImage", "avatar.png", validPNG)
		req.Header.Set("Authorization", "Bearer "+userToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d (%s)", rec.Code, rec.Body.String())
		}
		if uploader.calls != 0 {
			t.Fatalf("expected 0 upload calls, got %d", uploader.calls)
		}
	})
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
						"last_artist_feed_checked_at", "role", "x_id", "x_username", "experience", "tokens", "token_version", "failed_login_attempts", "login_locked_until", "profile_image_url",
					},
					data: [][]driver.Value{{
						uid.String(), "u@example.com", "tester", nil, nil,
						isBanned, now, now, true, now, "USER", nil, nil, int64(0), int64(0), int64(0), int64(0), nil, nil,
					}},
				}, nil
			}
			// Simulate missing artist/venue rows
			return &handlerStubRows{}, nil
		},
	})
	defer db.Close()

	srv := NewServer(&service.Services{
		Artist: service.NewArtistService(store.New(db), nil),
		Venue:  service.NewVenueService(store.New(db)),
		Event:  service.NewEventService(store.New(db)),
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

	t.Run("PUT venue without latitude/longitude returns 400 instead of moving it to 0,0", func(t *testing.T) {
		putReq := httptest.NewRequest(http.MethodPut, "/venues/"+uuid.NewString(), strings.NewReader(`{"officialName":"X"}`))
		putReq.Header.Set("Content-Type", "application/json")
		putReq.Header.Set("Authorization", "Bearer "+activeToken)
		putRec := httptest.NewRecorder()
		h.ServeHTTP(putRec, putReq)
		if putRec.Code != http.StatusBadRequest {
			t.Fatalf("PUT /venues/{id} without coordinates: expected 400, got %d (%s)", putRec.Code, putRec.Body.String())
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
					"high_credit_since", "low_credit_since", "ultra_orange_count", "ultra_orange_expires_at",
					"event_type", "category",
				},
				data: [][]driver.Value{{
					eventID.String(), "Venue-less Event", nil, nil, now, now.Add(2 * time.Hour),
					"{}", float64(0), int64(0), "APPROVED", nil,
					now, now, int64(0), int64(0), nil, nil, int64(0), nil,
					"SINGLE", "OTHER",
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

func TestVenueConflictReturns409WithExistingVenue(t *testing.T) {
	userID := uuid.New()
	existingID := uuid.New()
	targetID := uuid.New()
	now := time.Now().UTC()

	venueRow := func(id uuid.UUID, name, status string) *handlerStubRows {
		return &handlerStubRows{
			cols: []string{
				"id", "official_name", "address", "latitude", "longitude",
				"related_links", "capacity", "rating_sum", "rating_count", "status",
				"author_id", "created_at", "updated_at", "credit_score", "credit_count",
				"high_credit_since", "low_credit_since", "normalized_name",
				"english_name", "normalized_english_name",
			},
			data: [][]driver.Value{{
				id.String(), name, "Kanagawa, Yokohama", float64(35.464), float64(139.631),
				"{}", nil, float64(0), int64(0), status,
				userID.String(), now, now, int64(0), int64(0),
				nil, nil, "kアリーナ横浜",
				nil, nil,
			}},
		}
	}

	db := sql.OpenDB(&handlerStubConnector{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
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
			case strings.Contains(query, "GetVenue"):
				return venueRow(targetID, "Draft Hall", "PENDING"), nil
			case strings.Contains(query, "FindDuplicateVenue"):
				return venueRow(existingID, "Ｋアリーナ横浜", "APPROVED"), nil
			default:
				return &handlerStubRows{}, nil
			}
		},
	})
	defer db.Close()

	srv := NewServer(&service.Services{
		Venue: service.NewVenueService(store.New(db)),
	})
	mux := http.NewServeMux()
	HandlerFromMux(srv, mux)
	h := middleware.AuthMiddleware(mux)
	token := signTestAccessToken(t, userID)

	for _, tc := range []struct {
		name   string
		method string
		path   string
	}{
		{"POST /venues duplicate returns 409", http.MethodPost, "/venues"},
		{"PUT /venues/{id} duplicate returns 409", http.MethodPut, "/venues/" + targetID.String()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"officialName":"Kアリーナ横浜","latitude":35.464,"longitude":139.631}`
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusConflict {
				t.Fatalf("expected 409, got %d (%s)", rec.Code, rec.Body.String())
			}
			var resp VenueConflictError
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("failed to decode 409 body: %v", err)
			}
			if resp.Code != "VENUE_ALREADY_EXISTS" {
				t.Fatalf("expected code VENUE_ALREADY_EXISTS, got %q", resp.Code)
			}
			if resp.ExistingVenue.Id == nil || resp.ExistingVenue.Id.String() != existingID.String() {
				t.Fatalf("expected existingVenue.id=%s, got %v", existingID, resp.ExistingVenue.Id)
			}
			if resp.ExistingVenue.OfficialName == nil || *resp.ExistingVenue.OfficialName != "Ｋアリーナ横浜" {
				t.Fatalf("expected existingVenue.officialName=Ｋアリーナ横浜, got %v", resp.ExistingVenue.OfficialName)
			}
		})
	}
}

func TestGetEntityByIDDistinguishesNotFoundFromFailure(t *testing.T) {
	newHandler := func(queryErr error) http.Handler {
		db := sql.OpenDB(&handlerStubConnector{
			queryFn: func(string, []driver.NamedValue) (driver.Rows, error) {
				if queryErr != nil {
					return nil, queryErr
				}
				return &handlerStubRows{}, nil
			},
		})
		t.Cleanup(func() { _ = db.Close() })
		st := store.New(db)
		mux := http.NewServeMux()
		HandlerFromMux(NewServer(&service.Services{
			Event:  service.NewEventService(st),
			Artist: service.NewArtistService(st, nil),
			Venue:  service.NewVenueService(st),
		}), mux)
		return mux
	}

	for _, path := range []string{"/events/", "/artists/", "/venues/"} {
		target := path + uuid.NewString()
		t.Run("missing "+path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newHandler(nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("GET %s: expected 404, got %d (%s)", target, rec.Code, rec.Body.String())
			}
		})
		t.Run("failing "+path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newHandler(errors.New("connection refused")).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("GET %s: expected 500, got %d (%s)", target, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestParseLimitOffsetClamps(t *testing.T) {
	ptr := func(v int) *int { return &v }
	cases := []struct {
		name                  string
		limit, offset         *int
		wantLimit, wantOffset int32
	}{
		{"defaults", nil, nil, 20, 0},
		{"within range", ptr(30), ptr(10), 30, 10},
		{"oversized limit is capped", ptr(1 << 40), nil, maxPageLimit, 0},
		{"non-positive limit falls back to default", ptr(-5), nil, 20, 0},
		{"negative offset becomes zero", nil, ptr(-1), 20, 0},
		{"oversized offset does not overflow", nil, ptr(1 << 40), 20, math.MaxInt32},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			limit, offset := parseLimitOffset(tc.limit, tc.offset, 20)
			if limit != tc.wantLimit || offset != tc.wantOffset {
				t.Fatalf("got (%d, %d), want (%d, %d)", limit, offset, tc.wantLimit, tc.wantOffset)
			}
		})
	}
}

func TestGetUsersMeRecap(t *testing.T) {
	userID := uuid.New()
	eventID := uuid.New()
	venueID := uuid.New()
	artistID := uuid.New()
	start := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)

	db := sql.OpenDB(&handlerStubConnector{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "ListUserAttendedArtistCountsInRange") {
				return &handlerStubRows{
					cols: []string{"id", "official_name", "event_count"},
					data: [][]driver.Value{{artistID.String(), "Artist", int64(1)}},
				}, nil
			}
			return &handlerStubRows{
				cols: []string{"id", "title", "start_time", "venue_id", "venue_name", "venue_address", "venue_latitude", "venue_longitude"},
				data: [][]driver.Value{
					{eventID.String(), "Live", start, venueID.String(), "Budokan", "日本 東京都 千代田区", 35.69, 139.75},
					{uuid.NewString(), "Online", start.Add(24 * time.Hour), nil, nil, nil, nil, nil},
				},
			}, nil
		},
	})
	defer db.Close()

	mux := http.NewServeMux()
	HandlerFromMux(NewServer(&service.Services{User: service.NewUserService(repository.New(db))}), mux)
	h := middleware.AuthMiddleware(mux)

	do := func(target string, authed bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		if authed {
			req.Header.Set("Authorization", "Bearer "+signTestAccessToken(t, userID))
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	if rec := do("/users/me/recap?year=2026", false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}
	if rec := do("/users/me/recap?year=1999", true); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for out-of-range year, got %d", rec.Code)
	}

	rec := do("/users/me/recap?year=2026", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var recap UserRecap
	if err := json.Unmarshal(rec.Body.Bytes(), &recap); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if recap.Year != 2026 || recap.EventCount != 2 || recap.VenueCount != 1 || recap.ArtistCount != 1 || len(recap.MonthlyEventCounts) != 12 {
		t.Fatalf("unexpected recap: %+v", recap)
	}
	if len(recap.TopRegions) != 1 || recap.TopRegions[0].PrefectureCode != 13 {
		t.Fatalf("unexpected regions: %+v", recap.TopRegions)
	}
	first, second := recap.Timeline[0], recap.Timeline[1]
	if first.VenueId == nil || *first.VenueId != venueID || first.Latitude == nil || second.VenueId != nil || second.Latitude != nil {
		t.Fatalf("unexpected timeline: %+v", recap.Timeline)
	}
}
