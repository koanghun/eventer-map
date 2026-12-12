package service

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"

	"github.com/google/uuid"
)

// mascotStore is the part of the store the mascot's trips and threads use.
type mascotStore struct {
	Store
	user    repository.User
	event   *repository.Event
	venue   repository.Venue
	loc     *repository.MascotLocation
	shown   *repository.GetMascotLocationRow
	created int
	mascot  *repository.GetMascotRow
	beats   []uuid.UUID
}

func (m *mascotStore) InTx(_ context.Context, fn func(q repository.Querier) error) error {
	return fn(m)
}
func (m *mascotStore) GetUserByID(context.Context, uuid.UUID) (repository.User, error) {
	return m.user, nil
}
func (m *mascotStore) GetEvent(context.Context, uuid.UUID) (repository.Event, error) {
	if m.event == nil {
		return repository.Event{}, sql.ErrNoRows
	}
	return *m.event, nil
}
func (m *mascotStore) GetVenue(context.Context, uuid.UUID) (repository.Venue, error) {
	return m.venue, nil
}
func (m *mascotStore) GetMascotLocationForUpdate(context.Context, uuid.UUID) (repository.MascotLocation, error) {
	if m.loc == nil {
		return repository.MascotLocation{}, sql.ErrNoRows
	}
	return *m.loc, nil
}
func (m *mascotStore) UpsertMascotLocation(_ context.Context, p repository.UpsertMascotLocationParams) error {
	m.loc = &repository.MascotLocation{
		UserID: p.UserID, EventID: p.EventID, FromLatitude: p.FromLatitude, FromLongitude: p.FromLongitude,
		ToLatitude: p.ToLatitude, ToLongitude: p.ToLongitude, DepartedAt: p.DepartedAt, ArrivesAt: p.ArrivesAt,
	}
	return nil
}
func (m *mascotStore) MarkMascotThreadPosted(context.Context, uuid.UUID) error {
	m.loc.ThreadPostedAt = sql.NullTime{Time: time.Now(), Valid: true}
	return nil
}
func (m *mascotStore) GetMascotLocation(context.Context) (repository.GetMascotLocationRow, error) {
	if m.shown == nil {
		return repository.GetMascotLocationRow{}, sql.ErrNoRows
	}
	return *m.shown, nil
}
func (m *mascotStore) CreateEventThread(_ context.Context, p repository.CreateEventThreadParams) (repository.EventThread, error) {
	m.created++
	return repository.EventThread{ID: uuid.New(), EventID: p.EventID, AuthorID: p.AuthorID, Content: p.Content}, nil
}
func (m *mascotStore) AwardUserPoints(context.Context, repository.AwardUserPointsParams) error {
	return nil
}
func (m *mascotStore) GetEventThreadView(context.Context, repository.GetEventThreadViewParams) (repository.GetEventThreadViewRow, error) {
	return repository.GetEventThreadViewRow{}, nil
}

func (m *mascotStore) GetMascot(context.Context) (repository.GetMascotRow, error) {
	if m.mascot == nil {
		return repository.GetMascotRow{}, sql.ErrNoRows
	}
	return *m.mascot, nil
}
func (m *mascotStore) UpsertMascotHeartbeat(_ context.Context, userID uuid.UUID) error {
	m.beats = append(m.beats, userID)
	return nil
}

func newMascotStore() *mascotStore {
	return &mascotStore{
		user: repository.User{ID: uuid.New(), Role: RoleBot},
		event: &repository.Event{
			ID: uuid.New(), Title: "ライブ", Status: "APPROVED",
			VenueID: uuid.NullUUID{UUID: uuid.New(), Valid: true}, StartTime: time.Now().Add(7 * 24 * time.Hour),
		},
		venue: repository.Venue{Latitude: 34.6937, Longitude: 135.5023}, // Osaka
	}
}

func TestMascotTravelTime(t *testing.T) {
	cases := []struct {
		name        string
		lat, lng    float64
		wantAtLeast time.Duration
		wantAtMost  time.Duration
	}{
		{"same place takes the minimum", mascotHomeLat, mascotHomeLng, time.Hour, time.Hour},
		{"across Tokyo takes the minimum", 35.6595, 139.7005, time.Hour, time.Hour},
		{"Osaka is about 400km", 34.6937, 135.5023, 290 * time.Minute, 310 * time.Minute},
		{"Los Angeles takes the maximum", 34.0522, -118.2437, 8 * time.Hour, 8 * time.Hour},
	}
	for _, c := range cases {
		if got := mascotTravelTime(mascotHomeLat, mascotHomeLng, c.lat, c.lng); got < c.wantAtLeast || got > c.wantAtMost {
			t.Errorf("%s: %v, want between %v and %v", c.name, got, c.wantAtLeast, c.wantAtMost)
		}
	}
}

func TestMascotDepartRejections(t *testing.T) {
	arrived := func(ago time.Duration) *repository.MascotLocation {
		return &repository.MascotLocation{ArrivesAt: time.Now().Add(-ago)}
	}
	cases := map[string]struct {
		setup func(m *mascotStore)
		want  error
	}{
		"human":                 {func(m *mascotStore) { m.user.Role = "USER" }, ErrMascotOnly},
		"admin":                 {func(m *mascotStore) { m.user.Role = "ADMIN" }, ErrMascotOnly},
		"banned bot":            {func(m *mascotStore) { m.user.IsBanned = true }, ErrUserBanned},
		"missing event":         {func(m *mascotStore) { m.event = nil }, ErrEventNotFound},
		"pending event":         {func(m *mascotStore) { m.event.Status = "PENDING" }, ErrMascotInvalidDestination},
		"no venue":              {func(m *mascotStore) { m.event.VenueID.Valid = false }, ErrMascotInvalidDestination},
		"starts before arrival": {func(m *mascotStore) { m.event.StartTime = time.Now().Add(2 * time.Hour) }, ErrMascotInvalidDestination},
		"still traveling":       {func(m *mascotStore) { m.loc = arrived(-time.Minute) }, ErrMascotBusy},
		"has not stayed enough": {func(m *mascotStore) { m.loc = arrived(MascotMinStay - time.Minute) }, ErrMascotBusy},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := newMascotStore()
			c.setup(m)
			before := m.loc
			_, err := NewMascotService(m).Depart(context.Background(), m.user.ID, uuid.New())
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if m.loc != before {
				t.Fatal("a refused departure moved the mascot")
			}
		})
	}
}

func TestMascotDepartsFromItsLastStop(t *testing.T) {
	m := newMascotStore()
	ctx := context.Background()
	svc := NewMascotService(m)
	loc, err := svc.Depart(ctx, m.user.ID, m.event.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loc.FromLat != mascotHomeLat || loc.ToLat != m.venue.Latitude || *loc.EventID != m.event.ID {
		t.Fatalf("first trip = %+v, want home to the venue", loc)
	}

	m.loc.ArrivesAt = time.Now().Add(-MascotMinStay)
	m.venue = repository.Venue{Latitude: 35.1815, Longitude: 136.9066} // Nagoya
	if loc, err = svc.Depart(ctx, m.user.ID, m.event.ID); err != nil {
		t.Fatal(err)
	}
	if loc.FromLat != 34.6937 || loc.ToLat != 35.1815 {
		t.Fatalf("second trip = %+v, want Osaka to Nagoya", loc)
	}
}

func TestBotThreadNeedsAStayAndIsOncePerStay(t *testing.T) {
	now := time.Now()
	at := func(eventID uuid.UUID, arrives time.Time) *repository.MascotLocation {
		return &repository.MascotLocation{EventID: uuid.NullUUID{UUID: eventID, Valid: true}, ArrivesAt: arrives}
	}
	cases := map[string]struct {
		setup func(m *mascotStore)
		want  error
	}{
		"never departed":   {func(*mascotStore) {}, ErrMascotNotAtEvent},
		"still traveling":  {func(m *mascotStore) { m.loc = at(m.event.ID, now.Add(time.Minute)) }, ErrMascotNotAtEvent},
		"at another event": {func(m *mascotStore) { m.loc = at(uuid.New(), now.Add(-time.Minute)) }, ErrMascotNotAtEvent},
		"posted in this stay": {func(m *mascotStore) {
			m.loc = at(m.event.ID, now.Add(-time.Hour))
			m.loc.ThreadPostedAt = sql.NullTime{Time: now, Valid: true}
		}, ErrBotRateLimited},
		"banned": {func(m *mascotStore) {
			m.loc = at(m.event.ID, now.Add(-time.Hour))
			m.user.IsBanned = true
		}, ErrUserBanned},
		"arrived":             {func(m *mascotStore) { m.loc = at(m.event.ID, now.Add(-time.Minute)) }, nil},
		"humans need no stay": {func(m *mascotStore) { m.user.Role = "USER" }, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := newMascotStore()
			c.setup(m)
			_, err := NewThreadService(m).CreateThread(context.Background(), m.event.ID, m.user.ID, "ライブ楽しみ！")
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if wrote := m.created == 1; wrote != (c.want == nil) {
				t.Fatalf("threads created = %d with err %v", m.created, err)
			}
		})
	}
}

func TestBotPostsAgainOnlyAfterTheNextTrip(t *testing.T) {
	m := newMascotStore()
	ctx := context.Background()
	travel := NewMascotService(m)
	post := func() error {
		_, err := NewThreadService(m).CreateThread(ctx, m.event.ID, m.user.ID, "ライブ楽しみ！")
		return err
	}
	if _, err := travel.Depart(ctx, m.user.ID, m.event.ID); err != nil {
		t.Fatal(err)
	}
	m.loc.ArrivesAt = time.Now().Add(-MascotMinStay)
	if err := post(); err != nil {
		t.Fatal(err)
	}
	if err := post(); !errors.Is(err, ErrBotRateLimited) {
		t.Fatalf("second thread in one stay: %v", err)
	}
	if _, err := travel.Depart(ctx, m.user.ID, m.event.ID); err != nil {
		t.Fatal(err)
	}
	m.loc.ArrivesAt = time.Now().Add(-time.Minute)
	if err := post(); err != nil {
		t.Fatalf("thread after the next trip: %v", err)
	}
}

func TestMascotLocation(t *testing.T) {
	m := newMascotStore()
	svc := NewMascotService(m)
	if loc, err := svc.Location(context.Background()); loc != nil || err != nil {
		t.Fatalf("never departed: %+v, %v", loc, err)
	}
	m.shown = &repository.GetMascotLocationRow{ToLatitude: 35, DisplayName: "bot"}
	if loc, err := svc.Location(context.Background()); err != nil || loc.EventID != nil || loc.ToLat != 35 || loc.DisplayName != "bot" {
		t.Fatalf("event over: %+v, %v", loc, err)
	}
	id := uuid.New()
	m.shown.EventID, m.shown.EventTitle = uuid.NullUUID{UUID: id, Valid: true}, "ライブ"
	if loc, err := svc.Location(context.Background()); err != nil || loc.EventID == nil || *loc.EventID != id || loc.EventTitle != "ライブ" {
		t.Fatalf("at an event: %+v, %v", loc, err)
	}
}

func TestMascotHeartbeatIsForTheBotOnly(t *testing.T) {
	cases := map[string]struct {
		setup func(m *mascotStore)
		want  error
	}{
		"bot":        {func(*mascotStore) {}, nil},
		"human":      {func(m *mascotStore) { m.user.Role = "USER" }, ErrMascotOnly},
		"admin":      {func(m *mascotStore) { m.user.Role = "ADMIN" }, ErrMascotOnly},
		"banned bot": {func(m *mascotStore) { m.user.IsBanned = true }, ErrUserBanned},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := newMascotStore()
			c.setup(m)
			if err := NewMascotService(m).Heartbeat(context.Background(), m.user.ID); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if recorded := len(m.beats) == 1 && m.beats[0] == m.user.ID; recorded != (c.want == nil) {
				t.Fatalf("heartbeats = %v", m.beats)
			}
		})
	}
}
