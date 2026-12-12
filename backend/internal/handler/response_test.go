package handler

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/imageproc"
	"eventer-map-backend/internal/middleware"
	"eventer-map-backend/internal/service"
	"eventer-map-backend/internal/store"

	"github.com/google/uuid"
)

func TestRespondServiceError(t *testing.T) {
	cases := []struct {
		err  error
		code string
	}{
		{service.ErrUserBanned, "USER_BANNED"},
		{service.ErrSelfVoteNotAllowed, "SELF_VOTE_NOT_ALLOWED"},
		{service.ErrCreditVoteClosed, "CREDIT_VOTE_CLOSED"},
		{service.ErrModificationAlreadyResolved, "MODIFICATION_ALREADY_RESOLVED"},
		{service.ErrEntityNotOfficial, "ENTITY_NOT_OFFICIAL"},
		{service.ErrInvalidEventSchedule, "INVALID_EVENT_SCHEDULE"},
		{service.ErrEntityInUse, "ENTITY_IN_USE"},
		{service.ErrNotAttendee, "NOT_ATTENDEE"},
		{service.ErrCannotRecommendOwnThread, "CANNOT_RECOMMEND_OWN_THREAD"},
		{service.ErrNicknameExists, "NICKNAME_EXISTS"},
		{service.ErrInvalidCurrentPassword, "INVALID_CURRENT_PASSWORD"},
		{service.ErrGoogleAccountConflict, "GOOGLE_ACCOUNT_CONFLICT"},
		{imageproc.ErrUnsupportedImage, "INVALID_IMAGE_FORMAT"},
		{imageproc.ErrImageTooLarge, "IMAGE_DIMENSIONS_TOO_LARGE"},
		{fmt.Errorf("delete venue: %w", service.ErrEntityInUse), "ENTITY_IN_USE"},
		{errors.New("boom"), ""},
	}
	for _, tc := range cases {
		t.Run(tc.err.Error(), func(t *testing.T) {
			rec := httptest.NewRecorder()
			respondServiceError(rec, http.StatusConflict, tc.err)
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusConflict || body["code"] != tc.code || body["error"] != tc.err.Error() {
				t.Fatalf("status=%d body=%v, want 409, code %q, error %q", rec.Code, body, tc.code, tc.err)
			}
		})
	}
}

func TestBannedUserGetsUserBannedCode(t *testing.T) {
	bannedID := uuid.New()
	now := time.Now().UTC()
	db := sql.OpenDB(&handlerStubConnector{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if !strings.Contains(query, "FROM users") {
				return &handlerStubRows{}, nil
			}
			return &handlerStubRows{
				cols: []string{
					"id", "email", "display_name", "password_hash", "google_id",
					"is_banned", "created_at", "updated_at", "is_email_verified",
					"last_artist_feed_checked_at", "role", "x_id", "x_username", "experience", "tokens", "token_version", "failed_login_attempts", "login_locked_until", "profile_image_url",
				},
				data: [][]driver.Value{{
					bannedID.String(), "u@example.com", "tester", nil, nil,
					true, now, now, true, now, "USER", nil, nil, int64(0), int64(0), int64(0), int64(0), nil, nil,
				}},
			}, nil
		},
	})
	defer db.Close()

	st := store.New(db)
	mux := http.NewServeMux()
	HandlerFromMux(NewServer(&service.Services{
		Artist: service.NewArtistService(st, nil),
		Venue:  service.NewVenueService(st),
		Event:  service.NewEventService(st),
		Thread: service.NewThreadService(st),
		Credit: service.NewCreditService(st, nil),
	}), mux)
	h := middleware.AuthMiddleware(mux)
	token := signTestAccessToken(t, bannedID)

	id := uuid.NewString()
	jsonReq := func(method, target, body string) *http.Request {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		return req
	}
	event := map[string]string{"title": "Show", "venueId": id, "category": "OTHER", "startTime": "2030-01-01T10:00:00Z", "endTime": "2030-01-01T12:00:00Z"}
	for _, req := range []*http.Request{
		newMultipartRequest(t, http.MethodPost, "/artists", map[string]string{"officialName": "A", "gender": "FEMALE"}),
		jsonReq(http.MethodPost, "/venues", `{"officialName":"Hall","latitude":35.68,"longitude":139.76}`),
		newMultipartRequest(t, http.MethodPost, "/events", event),
		jsonReq(http.MethodPut, "/events/"+id+"/credit", `{"score":1}`),
		jsonReq(http.MethodPost, "/modification-requests", `{"entityType":"VENUE","entityId":"`+id+`","fieldName":"address","newValue":"Tokyo","reason":"moved"}`),
		jsonReq(http.MethodPut, "/modification-requests/"+id+"/trust", `{"score":1}`),
		jsonReq(http.MethodPost, "/events/"+id+"/threads", `{"content":"hi"}`),
		jsonReq(http.MethodPost, "/event-threads/"+id+"/replies", `{"content":"hi"}`),
	} {
		t.Run(req.Method+" "+strings.ReplaceAll(req.URL.Path, id, "{id}"), func(t *testing.T) {
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"code":"USER_BANNED"`) {
				t.Fatalf("got %d %s, want 403 USER_BANNED", rec.Code, rec.Body.String())
			}
		})
	}
}
