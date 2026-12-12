package handler

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"eventer-map-backend/internal/middleware"
	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/service"
)

type mascotHandlerStore struct {
	service.Store
	user     repository.User
	event    *repository.Event
	shown    *repository.GetMascotLocationRow
	shownErr error

	mascot    *repository.GetMascotRow
	mascotErr error
}

func (m *mascotHandlerStore) InTx(_ context.Context, fn func(q repository.Querier) error) error {
	return fn(m)
}
func (m *mascotHandlerStore) GetUserByID(context.Context, uuid.UUID) (repository.User, error) {
	return m.user, nil
}
func (m *mascotHandlerStore) GetEvent(context.Context, uuid.UUID) (repository.Event, error) {
	if m.event == nil {
		return repository.Event{}, sql.ErrNoRows
	}
	return *m.event, nil
}
func (m *mascotHandlerStore) GetVenue(context.Context, uuid.UUID) (repository.Venue, error) {
	return repository.Venue{Latitude: 35.6, Longitude: 139.7}, nil
}
func (m *mascotHandlerStore) GetMascotLocationForUpdate(context.Context, uuid.UUID) (repository.MascotLocation, error) {
	return repository.MascotLocation{}, sql.ErrNoRows
}
func (m *mascotHandlerStore) UpsertMascotLocation(context.Context, repository.UpsertMascotLocationParams) error {
	return nil
}
func (m *mascotHandlerStore) GetMascotLocation(context.Context) (repository.GetMascotLocationRow, error) {
	if m.shown == nil {
		return repository.GetMascotLocationRow{}, m.shownErr
	}
	return *m.shown, nil
}

func (m *mascotHandlerStore) GetMascot(context.Context) (repository.GetMascotRow, error) {
	if m.mascotErr != nil {
		return repository.GetMascotRow{}, m.mascotErr
	}
	if m.mascot == nil {
		return repository.GetMascotRow{}, sql.ErrNoRows
	}
	return *m.mascot, nil
}
func (m *mascotHandlerStore) UpsertMascotHeartbeat(context.Context, uuid.UUID) error {
	return nil
}

func serveMascot(st *mascotHandlerStore, req *http.Request) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	HandlerFromMux(NewServer(&service.Services{Mascot: service.NewMascotService(st)}), mux)
	rec := httptest.NewRecorder()
	middleware.AuthMiddleware(mux).ServeHTTP(rec, req)
	return rec
}

func TestGetMascotLocation(t *testing.T) {
	eventID := uuid.New()
	cases := map[string]struct {
		st       mascotHandlerStore
		wantCode int
		want     []string
		not      []string
	}{
		"nothing to show": {mascotHandlerStore{shownErr: sql.ErrNoRows}, http.StatusOK, []string{`{}`}, []string{"location"}},
		"event over":      {mascotHandlerStore{shown: &repository.GetMascotLocationRow{DisplayName: "bot"}}, http.StatusOK, []string{`"displayName":"bot"`}, []string{`"event"`, "profileImageUrl"}},
		"at an event": {mascotHandlerStore{shown: &repository.GetMascotLocationRow{
			ProfileImageUrl: "https://x/a.jpg", EventID: uuid.NullUUID{UUID: eventID, Valid: true}, EventTitle: "Show",
		}}, http.StatusOK, []string{eventID.String(), `"title":"Show"`, "https://x/a.jpg"}, nil},
		"running, no trip yet": {mascotHandlerStore{shownErr: sql.ErrNoRows, mascot: &repository.GetMascotRow{DisplayName: "bot", ProfileImageUrl: "https://x/a.jpg", IsActive: true}},
			http.StatusOK, []string{`"isActive":true`, `"displayName":"bot"`, "https://x/a.jpg"}, []string{"location"}},
		"turned off": {mascotHandlerStore{shownErr: sql.ErrNoRows, mascot: &repository.GetMascotRow{DisplayName: "bot"}},
			http.StatusOK, []string{`"isActive":false`}, []string{"profileImageUrl"}},
		"mascot error keeps the location": {mascotHandlerStore{shown: &repository.GetMascotLocationRow{DisplayName: "bot"}, mascotErr: errors.New("boom")},
			http.StatusOK, []string{`"location":{`}, []string{"boom", `"mascot"`}},
		"database error": {mascotHandlerStore{shownErr: errors.New("boom")}, http.StatusInternalServerError, nil, []string{"boom"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rec := serveMascot(&c.st, httptest.NewRequest(http.MethodGet, "/mascot/location", nil))
			if rec.Code != c.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, c.wantCode)
			}
			for _, w := range c.want {
				if !strings.Contains(rec.Body.String(), w) {
					t.Errorf("body %s lacks %s", rec.Body, w)
				}
			}
			for _, n := range c.not {
				if strings.Contains(rec.Body.String(), n) {
					t.Errorf("body %s has %s", rec.Body, n)
				}
			}
		})
	}
}

func TestDepartMascotStatusCodes(t *testing.T) {
	body := `{"eventId":"` + uuid.NewString() + `"}`
	cases := map[string]struct {
		setup  func(st *mascotHandlerStore)
		body   string
		noAuth bool
		want   int
	}{
		"ok":              {func(*mascotHandlerStore) {}, body, false, http.StatusOK},
		"malformed body":  {func(*mascotHandlerStore) {}, `{`, false, http.StatusBadRequest},
		"pending event":   {func(st *mascotHandlerStore) { st.event.Status = "PENDING" }, body, false, http.StatusBadRequest},
		"unauthenticated": {func(*mascotHandlerStore) {}, body, true, http.StatusUnauthorized},
		"not the bot":     {func(st *mascotHandlerStore) { st.user.Role = "ADMIN" }, body, false, http.StatusForbidden},
		"banned bot":      {func(st *mascotHandlerStore) { st.user.IsBanned = true }, body, false, http.StatusForbidden},
		"missing event":   {func(st *mascotHandlerStore) { st.event = nil }, body, false, http.StatusNotFound},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			st := &mascotHandlerStore{
				user: repository.User{ID: uuid.New(), Role: service.RoleBot},
				event: &repository.Event{ID: uuid.New(), Status: "APPROVED", StartTime: time.Now().Add(48 * time.Hour),
					VenueID: uuid.NullUUID{UUID: uuid.New(), Valid: true}},
			}
			c.setup(st)
			req := httptest.NewRequest(http.MethodPut, "/mascot/destination", strings.NewReader(c.body))
			if !c.noAuth {
				req.Header.Set("Authorization", "Bearer "+signTestAccessToken(t, st.user.ID))
			}
			if rec := serveMascot(st, req); rec.Code != c.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, c.want, rec.Body)
			}
		})
	}
}

func TestSendMascotHeartbeatStatusCodes(t *testing.T) {
	cases := map[string]struct {
		user   repository.User
		noAuth bool
		want   int
	}{
		"ok":              {repository.User{Role: service.RoleBot}, false, http.StatusNoContent},
		"unauthenticated": {repository.User{Role: service.RoleBot}, true, http.StatusUnauthorized},
		"not the bot":     {repository.User{Role: "USER"}, false, http.StatusForbidden},
		"banned bot":      {repository.User{Role: service.RoleBot, IsBanned: true}, false, http.StatusForbidden},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			c.user.ID = uuid.New()
			req := httptest.NewRequest(http.MethodPut, "/mascot/heartbeat", nil)
			if !c.noAuth {
				req.Header.Set("Authorization", "Bearer "+signTestAccessToken(t, c.user.ID))
			}
			if rec := serveMascot(&mascotHandlerStore{user: c.user}, req); rec.Code != c.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, c.want, rec.Body)
			}
		})
	}
}
