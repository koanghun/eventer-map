package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/store"

	"github.com/google/uuid"
)

type fakeEventListRepo struct {
	listEventsCalls               []repository.ListEventsParams
	listEventsByArtistCalls       []repository.ListEventsByArtistParams
	listMyActionEventsCalls       []repository.ListMyActionEventsParams
	listFollowingArtistEventCalls []repository.ListFollowingArtistsEventsForMapParams
	listEventsRows                []repository.ListEventsRow
	listEventsByArtistRows        []repository.ListEventsByArtistRow
	listEventsByVenueCalls        []repository.ListEventsByVenueParams
	listEventsByVenueRows         []repository.ListEventsByVenueRow
	listMyActionRows              []repository.ListMyActionEventsRow
	listFollowingArtistEventRows  []repository.ListFollowingArtistsEventsForMapRow
	err                           error
}

func (f *fakeEventListRepo) ListEventsByVenue(_ context.Context, arg repository.ListEventsByVenueParams) ([]repository.ListEventsByVenueRow, error) {
	f.listEventsByVenueCalls = append(f.listEventsByVenueCalls, arg)
	if f.err != nil {
		return nil, f.err
	}
	return f.listEventsByVenueRows, nil
}

func TestListEventsVenueFilterUsesVenueQueryWithEntityLimit(t *testing.T) {
	ctx := context.Background()
	venueID := uuid.New()
	repo := &fakeEventListRepo{}
	svc := newEventServiceWithListRepo(repo)

	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{VenueID: &venueID, Limit: 500}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repo.listEventsCalls) != 0 || len(repo.listEventsByArtistCalls) != 0 {
		t.Fatalf("expected only ListEventsByVenue, got listEvents=%d byArtist=%d", len(repo.listEventsCalls), len(repo.listEventsByArtistCalls))
	}
	if len(repo.listEventsByVenueCalls) != 1 {
		t.Fatalf("expected 1 ListEventsByVenue call, got %d", len(repo.listEventsByVenueCalls))
	}
	if call := repo.listEventsByVenueCalls[0]; call.VenueID.UUID != venueID || call.Limit != MaxEntityEventLimit+1 {
		t.Fatalf("unexpected query params: %+v", call)
	}

	userID := uuid.New()
	attending := int32(2)
	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{VenueID: &venueID, UserID: &userID, ActionStatus: &attending, Limit: 500}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repo.listMyActionEventsCalls) != 1 || repo.listMyActionEventsCalls[0].Limit != MaxEventLimit+1 {
		t.Fatalf("expected personal filter to keep MaxEventLimit, got %+v", repo.listMyActionEventsCalls)
	}
	if len(repo.listEventsByVenueCalls) != 1 {
		t.Fatalf("expected personal filter not to use ListEventsByVenue")
	}
}

func (f *fakeEventListRepo) ListEventsByArtist(_ context.Context, arg repository.ListEventsByArtistParams) ([]repository.ListEventsByArtistRow, error) {
	f.listEventsByArtistCalls = append(f.listEventsByArtistCalls, arg)
	if f.err != nil {
		return nil, f.err
	}
	return f.listEventsByArtistRows, nil
}

func TestListEventsArtistFilterUsesArtistDrivenQuery(t *testing.T) {
	ctx := context.Background()
	artistID := uuid.New()
	venueID := uuid.New()
	eventIDs := []uuid.UUID{uuid.New(), uuid.New()}
	repo := &fakeEventListRepo{
		listEventsByArtistRows: []repository.ListEventsByArtistRow{
			{ID: eventIDs[0], Title: "Artist Show 1"},
			{ID: eventIDs[1], Title: "Artist Show 2"},
		},
	}
	svc := newEventServiceWithListRepo(repo)

	from := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	rows, hasMore, err := svc.ListEvents(ctx, ListEventsFilter{
		ArtistID:      &artistID,
		VenueID:       &venueID,
		StartTimeFrom: &from,
		Limit:         1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repo.listEventsCalls) != 0 {
		t.Fatalf("expected ListEvents not to be called, got %d calls", len(repo.listEventsCalls))
	}
	if len(repo.listEventsByArtistCalls) != 1 {
		t.Fatalf("expected 1 ListEventsByArtist call, got %d", len(repo.listEventsByArtistCalls))
	}
	call := repo.listEventsByArtistCalls[0]
	if call.ArtistID != artistID || call.VenueID.UUID != venueID || !call.StartTimeFrom.Time.Equal(from) || call.StartTimeTo.Valid || call.Limit != 2 {
		t.Fatalf("unexpected query params: %+v", call)
	}
	if !hasMore || len(rows) != 1 || rows[0].ID != eventIDs[0] {
		t.Fatalf("unexpected result: hasMore=%v rows=%+v", hasMore, rows)
	}
	if len(repo.listEventsByVenueCalls) != 0 {
		t.Fatalf("expected artist+venue filter to use ListEventsByArtist only")
	}

	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{ArtistID: &artistID, Limit: 500}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := repo.listEventsByArtistCalls[1].Limit; got != MaxEntityEventLimit+1 {
		t.Fatalf("expected artist search limit clamped to %d, got %d", MaxEntityEventLimit+1, got)
	}

	nilArtist := uuid.Nil
	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{ArtistID: &nilArtist}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repo.listEventsCalls) != 1 || len(repo.listEventsByArtistCalls) != 2 {
		t.Fatalf("expected nil artist UUID to use ListEvents, got listEvents=%d byArtist=%d", len(repo.listEventsCalls), len(repo.listEventsByArtistCalls))
	}
}

func (f *fakeEventListRepo) ListEvents(_ context.Context, arg repository.ListEventsParams) ([]repository.ListEventsRow, error) {
	f.listEventsCalls = append(f.listEventsCalls, arg)
	if f.err != nil {
		return nil, f.err
	}
	return f.listEventsRows, nil
}

func (f *fakeEventListRepo) ListMyActionEvents(_ context.Context, arg repository.ListMyActionEventsParams) ([]repository.ListMyActionEventsRow, error) {
	f.listMyActionEventsCalls = append(f.listMyActionEventsCalls, arg)
	if f.err != nil {
		return nil, f.err
	}
	return f.listMyActionRows, nil
}

func (f *fakeEventListRepo) ListFollowingArtistsEventsForMap(_ context.Context, arg repository.ListFollowingArtistsEventsForMapParams) ([]repository.ListFollowingArtistsEventsForMapRow, error) {
	f.listFollowingArtistEventCalls = append(f.listFollowingArtistEventCalls, arg)
	if f.err != nil {
		return nil, f.err
	}
	return f.listFollowingArtistEventRows, nil
}

func TestRateEventScoreValidation(t *testing.T) {
	svc := NewEventService(nil)
	ctx := context.Background()
	eventID := uuid.New()
	userID := uuid.New()

	for _, score := range []int32{0, -1, 6, 10} {
		err := svc.RateEvent(ctx, eventID, userID, score)
		if err != ErrInvalidScore {
			t.Errorf("expected ErrInvalidScore for score %d, got %v", score, err)
		}
	}
}

func TestListEventsMyActionRoutingAndPagination(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	event1 := uuid.New()
	event2 := uuid.New()
	venueID := uuid.New()
	now := time.Now().UTC()

	repo := &fakeEventListRepo{
		listMyActionRows: []repository.ListMyActionEventsRow{
			{
				ID:            event1,
				Title:         "Bookmarked Show 1",
				VenueID:       uuid.NullUUID{UUID: venueID, Valid: true},
				VenueName:     "Tokyo Dome",
				Latitude:      35.7056,
				Longitude:     139.7519,
				StartTime:     now,
				EndTime:       now.Add(2 * time.Hour),
				AttendeeCount: 5,
				Status:        "APPROVED",
			},
			{
				ID:            event2,
				Title:         "Bookmarked Show 2",
				VenueID:       uuid.NullUUID{UUID: venueID, Valid: true},
				VenueName:     "Budokan",
				Latitude:      35.6933,
				Longitude:     139.7498,
				StartTime:     now.Add(24 * time.Hour),
				EndTime:       now.Add(26 * time.Hour),
				AttendeeCount: 12,
				Status:        "APPROVED",
			},
		},
	}

	svc := newEventServiceWithListRepo(repo)
	statusBookmarked := int32(1)
	rows, hasMore, err := svc.ListEvents(ctx, ListEventsFilter{
		UserID:       &userID,
		ActionStatus: &statusBookmarked,
		Limit:        1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repo.listEventsCalls) != 0 {
		t.Fatalf("expected ListEvents not to be called, got %d calls", len(repo.listEventsCalls))
	}
	if len(repo.listMyActionEventsCalls) != 1 {
		t.Fatalf("expected 1 ListMyActionEvents call, got %d", len(repo.listMyActionEventsCalls))
	}
	call := repo.listMyActionEventsCalls[0]
	if call.UserID != userID || call.ActionStatus != 1 || call.Limit != 2 {
		t.Fatalf("unexpected query params: %+v", call)
	}
	if !hasMore || len(rows) != 1 || rows[0].ID != event1 {
		t.Fatalf("unexpected result: hasMore=%v rows=%+v", hasMore, rows)
	}
}

func TestListEventsMyActionRejectsMissingAuthOrInvalidStatus(t *testing.T) {
	ctx := context.Background()
	repo := &fakeEventListRepo{}
	svc := newEventServiceWithListRepo(repo)

	statusBookmarked := int32(1)
	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{
		ActionStatus: &statusBookmarked,
	}); !errors.Is(err, ErrMyActionAuthRequired) {
		t.Fatalf("expected ErrMyActionAuthRequired, got %v", err)
	}

	nilUser := uuid.Nil
	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{
		UserID:       &nilUser,
		ActionStatus: &statusBookmarked,
	}); !errors.Is(err, ErrMyActionAuthRequired) {
		t.Fatalf("expected ErrMyActionAuthRequired for nil UUID, got %v", err)
	}

	userID := uuid.New()
	for _, badStatus := range []int32{0, 3, -1} {
		s := badStatus
		if _, _, err := svc.ListEvents(ctx, ListEventsFilter{
			UserID:       &userID,
			ActionStatus: &s,
		}); !errors.Is(err, ErrInvalidActionStatus) {
			t.Fatalf("expected ErrInvalidActionStatus for %d, got %v", badStatus, err)
		}
	}

	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{
		UserID: &userID,
	}); !errors.Is(err, ErrInvalidActionStatus) {
		t.Fatalf("expected ErrInvalidActionStatus when UserID set without ActionStatus, got %v", err)
	}

	if len(repo.listEventsCalls) != 0 || len(repo.listMyActionEventsCalls) != 0 {
		t.Fatalf("expected no repository calls on validation error")
	}
}

func TestListEventsDefaultPathUsesListEventsQuery(t *testing.T) {
	ctx := context.Background()
	repo := &fakeEventListRepo{
		listEventsRows: []repository.ListEventsRow{
			{
				ID:        uuid.New(),
				Title:     "Public Event",
				VenueID:   uuid.NullUUID{UUID: uuid.New(), Valid: true},
				Latitude:  35.68,
				Longitude: 139.76,
			},
		},
	}
	svc := newEventServiceWithListRepo(repo)

	minLat := 35.0
	rows, hasMore, err := svc.ListEvents(ctx, ListEventsFilter{
		MinLat: &minLat,
		Limit:  500, // should clamp to MaxEventLimit (100)
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hasMore || len(rows) != 1 {
		t.Fatalf("unexpected rows: hasMore=%v len=%d", hasMore, len(rows))
	}
	if len(repo.listEventsCalls) != 1 || repo.listEventsCalls[0].Limit != MaxEventLimit+1 {
		t.Fatalf("expected limit clamped to %d, got calls=%+v", MaxEventLimit+1, repo.listEventsCalls)
	}
	if len(repo.listMyActionEventsCalls) != 0 {
		t.Fatalf("expected no ListMyActionEvents calls")
	}
	if len(repo.listFollowingArtistEventCalls) != 0 {
		t.Fatalf("expected no ListFollowingArtistsEventsForMap calls")
	}
}

func TestListEventsFollowingArtistsRoutingAndPagination(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	event1 := uuid.New()
	event2 := uuid.New()
	venueID := uuid.New()
	startFrom := time.Date(2026, 11, 12, 0, 0, 0, 0, time.FixedZone("UTC+9", 9*3600))

	repo := &fakeEventListRepo{
		listFollowingArtistEventRows: []repository.ListFollowingArtistsEventsForMapRow{
			{
				ID:            event1,
				Title:         "Followed Artist Live 1",
				VenueID:       uuid.NullUUID{UUID: venueID, Valid: true},
				VenueName:     "Zepp Haneda",
				Latitude:      35.545,
				Longitude:     139.754,
				StartTime:     startFrom.Add(18 * time.Hour),
				EndTime:       startFrom.Add(20 * time.Hour),
				AttendeeCount: 8,
				Status:        "APPROVED",
			},
			{
				ID:            event2,
				Title:         "Followed Artist Live 2",
				VenueID:       uuid.NullUUID{UUID: venueID, Valid: true},
				VenueName:     "Yokohama Arena",
				Latitude:      35.512,
				Longitude:     139.620,
				StartTime:     startFrom.Add(42 * time.Hour),
				EndTime:       startFrom.Add(44 * time.Hour),
				AttendeeCount: 25,
				Status:        "APPROVED",
			},
		},
	}

	svc := newEventServiceWithListRepo(repo)
	rows, hasMore, err := svc.ListEvents(ctx, ListEventsFilter{
		UserID:           &userID,
		FollowingArtists: true,
		StartTimeFrom:    &startFrom,
		Limit:            1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repo.listEventsCalls) != 0 || len(repo.listMyActionEventsCalls) != 0 {
		t.Fatalf("expected only ListFollowingArtistsEventsForMap to be called")
	}
	if len(repo.listFollowingArtistEventCalls) != 1 {
		t.Fatalf("expected 1 ListFollowingArtistsEventsForMap call, got %d", len(repo.listFollowingArtistEventCalls))
	}
	call := repo.listFollowingArtistEventCalls[0]
	if call.UserID != userID || !call.StartTimeFrom.Valid || call.StartTimeTo.Valid || call.Limit != 2 {
		t.Fatalf("unexpected query params: %+v", call)
	}
	if !hasMore || len(rows) != 1 || rows[0].ID != event1 {
		t.Fatalf("unexpected result: hasMore=%v rows=%+v", hasMore, rows)
	}
}

func TestListEventsFollowingArtistsValidation(t *testing.T) {
	ctx := context.Background()
	repo := &fakeEventListRepo{}
	svc := newEventServiceWithListRepo(repo)

	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{
		FollowingArtists: true,
	}); !errors.Is(err, ErrFollowingArtistsAuthRequired) {
		t.Fatalf("expected ErrFollowingArtistsAuthRequired, got %v", err)
	}

	userID := uuid.New()
	artistID := uuid.New()
	actionStatus := int32(1)

	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{
		UserID:           &userID,
		FollowingArtists: true,
		ArtistID:         &artistID,
	}); !errors.Is(err, ErrConflictingEventFilters) {
		t.Fatalf("expected ErrConflictingEventFilters for artistId conflict, got %v", err)
	}

	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{
		UserID:           &userID,
		FollowingArtists: true,
		ActionStatus:     &actionStatus,
	}); !errors.Is(err, ErrConflictingEventFilters) {
		t.Fatalf("expected ErrConflictingEventFilters for actionStatus conflict, got %v", err)
	}

	if len(repo.listFollowingArtistEventCalls) != 0 {
		t.Fatalf("expected no repo calls on validation errors")
	}

	createdAfter := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{
		FollowingArtists: false,
		CreatedAfter:     &createdAfter,
	}); !errors.Is(err, ErrConflictingEventFilters) {
		t.Fatalf("expected ErrConflictingEventFilters when CreatedAfter is set without FollowingArtists, got %v", err)
	}
}

func TestListEventsFollowingArtistsCreatedAfterPassThrough(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	createdAfter := time.Date(2026, 11, 10, 15, 30, 0, 123456000, time.FixedZone("UTC+9", 9*3600))

	repo := &fakeEventListRepo{}
	svc := newEventServiceWithListRepo(repo)

	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{
		UserID:           &userID,
		FollowingArtists: true,
		CreatedAfter:     &createdAfter,
		Limit:            50,
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(repo.listFollowingArtistEventCalls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(repo.listFollowingArtistEventCalls))
	}
	call := repo.listFollowingArtistEventCalls[0]
	if !call.CreatedAfter.Valid || !call.CreatedAfter.Time.Equal(createdAfter.UTC()) {
		t.Fatalf("expected CreatedAfter=%v, got %+v", createdAfter.UTC(), call.CreatedAfter)
	}
}

func TestListEventsClampsOversizedViewportBounds(t *testing.T) {
	ctx := context.Background()
	repo := &fakeEventListRepo{}
	svc := newEventServiceWithListRepo(repo)

	minLat, maxLat := 10.0, 62.0   // span = 52 > MaxViewportLatSpan (28)
	minLng, maxLng := 100.0, 176.0 // span = 76 > MaxViewportLngSpan (36)
	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{
		MinLat: &minLat,
		MaxLat: &maxLat,
		MinLng: &minLng,
		MaxLng: &maxLng,
		Limit:  30,
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(repo.listEventsCalls) != 1 {
		t.Fatalf("expected 1 ListEvents call, got %d", len(repo.listEventsCalls))
	}
	call := repo.listEventsCalls[0]
	if !call.MinLat.Valid || !call.MaxLat.Valid || !call.MinLng.Valid || !call.MaxLng.Valid {
		t.Fatalf("expected valid clamped bounds, got %+v", call)
	}
	latSpan := call.MaxLat.Float64 - call.MinLat.Float64
	lngSpan := call.MaxLng.Float64 - call.MinLng.Float64
	if math.Abs(latSpan-MaxViewportLatSpan) > 1e-9 {
		t.Fatalf("expected latSpan=%v, got %v (min=%v, max=%v)", MaxViewportLatSpan, latSpan, call.MinLat.Float64, call.MaxLat.Float64)
	}
	if math.Abs(lngSpan-MaxViewportLngSpan) > 1e-9 {
		t.Fatalf("expected lngSpan=%v, got %v (min=%v, max=%v)", MaxViewportLngSpan, lngSpan, call.MinLng.Float64, call.MaxLng.Float64)
	}
	// Center should be preserved: (10+62)/2 = 36, (100+176)/2 = 138
	if math.Abs((call.MinLat.Float64+call.MaxLat.Float64)/2-36.0) > 1e-9 {
		t.Fatalf("expected centered lat 36.0, got [%v, %v]", call.MinLat.Float64, call.MaxLat.Float64)
	}
	if math.Abs((call.MinLng.Float64+call.MaxLng.Float64)/2-138.0) > 1e-9 {
		t.Fatalf("expected centered lng 138.0, got [%v, %v]", call.MinLng.Float64, call.MaxLng.Float64)
	}

	// Normal Japan-wide bounds within span limits should pass through untouched
	jpMinLat, jpMaxLat := 24.0, 46.0   // span = 22 <= 28
	jpMinLng, jpMaxLng := 122.0, 154.0 // span = 32 <= 36
	if _, _, err := svc.ListEvents(ctx, ListEventsFilter{
		MinLat: &jpMinLat,
		MaxLat: &jpMaxLat,
		MinLng: &jpMinLng,
		MaxLng: &jpMaxLng,
		Limit:  30,
	}); err != nil {
		t.Fatalf("unexpected error on Japan bounds: %v", err)
	}
	jpCall := repo.listEventsCalls[1]
	if jpCall.MinLat.Float64 != jpMinLat || jpCall.MaxLat.Float64 != jpMaxLat ||
		jpCall.MinLng.Float64 != jpMinLng || jpCall.MaxLng.Float64 != jpMaxLng {
		t.Fatalf("expected Japan-wide bounds preserved, got %+v", jpCall)
	}
}

func TestUpdateEventRejectsEventTypeChange(t *testing.T) {
	admin := repository.User{ID: uuid.New(), DisplayName: "admin", Role: "ADMIN"}
	eventID := uuid.New()
	start := time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)
	var updated bool
	db := sql.OpenDB(&stubConnector{
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM users"):
				return userStubRows(admin), nil
			case strings.Contains(query, "UPDATE events"):
				updated = true
			case strings.Contains(query, "FROM events"):
				return typedEventStubRows(eventID, EventTypePeriod, start, start.Add(24*24*time.Hour), "APPROVED"), nil
			}
			return &stubRows{}, nil
		},
	})
	defer db.Close()

	svc := NewEventService(store.New(db))
	_, err := svc.UpdateEvent(context.Background(), eventID, CreateEventInput{
		Title:     "Now a single event",
		VenueID:   uuid.New(),
		StartTime: start,
		EndTime:   start.Add(2 * time.Hour),
		AuthorID:  admin.ID,
		EventType: EventTypeSingle,
	})
	if !errors.Is(err, ErrEventTypeImmutable) {
		t.Fatalf("err = %v, want ErrEventTypeImmutable", err)
	}
	if updated {
		t.Fatal("event must not be updated when eventType changes")
	}
}

func TestListEventsPassesCategoriesToEveryQuery(t *testing.T) {
	ctx := context.Background()
	categories := []string{"LIVE", "EXHIBITION"}
	userID := uuid.New()
	artistID := uuid.New()
	venueID := uuid.New()
	attending := int32(2)

	repo := &fakeEventListRepo{}
	svc := newEventServiceWithListRepo(repo)
	filters := []ListEventsFilter{
		{Categories: categories},
		{Categories: categories, ArtistID: &artistID},
		{Categories: categories, VenueID: &venueID},
		{Categories: categories, UserID: &userID, ActionStatus: &attending},
		{Categories: categories, UserID: &userID, FollowingArtists: true},
	}
	for _, f := range filters {
		if _, _, err := svc.ListEvents(ctx, f); err != nil {
			t.Fatalf("ListEvents(%+v): %v", f, err)
		}
	}

	got := [][]string{
		repo.listEventsCalls[0].Categories,
		repo.listEventsByArtistCalls[0].Categories,
		repo.listEventsByVenueCalls[0].Categories,
		repo.listMyActionEventsCalls[0].Categories,
		repo.listFollowingArtistEventCalls[0].Categories,
	}
	for i, c := range got {
		if len(c) != 2 || c[0] != "LIVE" || c[1] != "EXHIBITION" {
			t.Fatalf("query %d: categories = %v", i, c)
		}
	}
}

func TestIsValidEventCategory(t *testing.T) {
	for _, c := range []string{"LIVE", "EXHIBITION", "POPUP_STORE", "FAN_MEETING", "TALK_SHOW", "FESTIVAL", "READING", "MUSICAL", "PLAY", "OTHER"} {
		if !IsValidEventCategory(c) {
			t.Fatalf("%s should be valid", c)
		}
	}
	for _, c := range []string{"", "live", "GAME"} {
		if IsValidEventCategory(c) {
			t.Fatalf("%q should be invalid", c)
		}
	}
}
