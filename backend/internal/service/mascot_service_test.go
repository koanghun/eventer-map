package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/store"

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
	boosted int32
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

func (m *mascotStore) MarkMascotUltraOrangeUsed(context.Context, uuid.UUID) error {
	m.loc.UltraOrangeUsedAt = sql.NullTime{Time: time.Now(), Valid: true}
	return nil
}
func (m *mascotStore) GetEventForUpdate(ctx context.Context, id uuid.UUID) (repository.Event, error) {
	return m.GetEvent(ctx, id)
}
func (m *mascotStore) SpendUserTokens(_ context.Context, p repository.SpendUserTokensParams) (int64, error) {
	if m.user.Tokens < p.Amount {
		return 0, nil
	}
	m.user.Tokens -= p.Amount
	return 1, nil
}
func (m *mascotStore) AddEventUltraOrange(_ context.Context, p repository.AddEventUltraOrangeParams) (repository.AddEventUltraOrangeRow, error) {
	m.boosted += p.Amount
	return repository.AddEventUltraOrangeRow{UltraOrangeCount: m.boosted}, nil
}

func newMascotStore() *mascotStore {
	return &mascotStore{
		user: repository.User{ID: uuid.New(), Role: RoleBot},
		event: &repository.Event{
			ID: uuid.New(), Title: "ライブ", Status: "APPROVED",
			VenueID: uuid.NullUUID{UUID: uuid.New(), Valid: true}, StartTime: time.Now().Add(7 * 24 * time.Hour),
			EndTime: time.Now().Add(7*24*time.Hour + 2*time.Hour),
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

func TestBotUltraOrangeNeedsAStayAndIsLimited(t *testing.T) {
	now := time.Now()
	cases := map[string]struct {
		setup  func(m *mascotStore)
		amount int32
		want   error
	}{
		"arrived":          {func(*mascotStore) {}, 5, nil},
		"over the bot cap": {func(*mascotStore) {}, 6, ErrInvalidUltraOrangeAmount},
		"never departed":   {func(m *mascotStore) { m.loc = nil }, 1, ErrMascotNotAtEvent},
		"still traveling":  {func(m *mascotStore) { m.loc.ArrivesAt = now.Add(time.Minute) }, 1, ErrMascotNotAtEvent},
		"at another event": {func(m *mascotStore) { m.loc.EventID.UUID = uuid.New() }, 1, ErrMascotNotAtEvent},
		"used in this stay": {func(m *mascotStore) {
			m.loc.UltraOrangeUsedAt = sql.NullTime{Time: now, Valid: true}
		}, 1, ErrBotRateLimited},
		"balance too low":     {func(m *mascotStore) { m.user.Tokens = 4 }, 5, ErrInsufficientUltraOrange},
		"in debt":             {func(m *mascotStore) { m.user.Tokens = -5 }, 1, ErrInsufficientUltraOrange},
		"event over":          {func(m *mascotStore) { m.event.EndTime = now.Add(-time.Minute) }, 1, ErrEventAlreadyEnded},
		"banned":              {func(m *mascotStore) { m.user.IsBanned = true }, 1, ErrUserBanned},
		"humans need no stay": {func(m *mascotStore) { m.user.Role, m.loc = "USER", nil }, 10, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := newMascotStore()
			m.user.Tokens = 10
			m.loc = &repository.MascotLocation{EventID: uuid.NullUUID{UUID: m.event.ID, Valid: true}, ArrivesAt: now.Add(-time.Minute)}
			c.setup(m)
			balance := m.user.Tokens
			_, err := NewEventService(m).UseUltraOrange(context.Background(), m.user.ID, m.event.ID, c.amount)
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			spent := c.amount
			if c.want != nil {
				spent = 0
			}
			if m.boosted != spent || m.user.Tokens != balance-spent {
				t.Fatalf("boosted %d, balance %d -> %d, want %d spent", m.boosted, balance, m.user.Tokens, spent)
			}
		})
	}
}

func TestBotUltraOrangeAndThreadAreSeparateAndResetByTheNextTrip(t *testing.T) {
	m := newMascotStore()
	m.user.Tokens = 10
	ctx := context.Background()
	arrive := func() {
		if _, err := NewMascotService(m).Depart(ctx, m.user.ID, m.event.ID); err != nil {
			t.Fatal(err)
		}
		m.loc.ArrivesAt = time.Now().Add(-MascotMinStay)
	}
	cheer := func() error {
		_, err := NewEventService(m).UseUltraOrange(ctx, m.user.ID, m.event.ID, 1)
		return err
	}
	arrive()
	if err := cheer(); err != nil {
		t.Fatal(err)
	}
	if err := cheer(); !errors.Is(err, ErrBotRateLimited) {
		t.Fatalf("second use in one stay: %v", err)
	}
	if _, err := NewThreadService(m).CreateThread(ctx, m.event.ID, m.user.ID, "ライブ楽しみ！"); err != nil {
		t.Fatalf("thread after cheering: %v", err)
	}
	arrive()
	if err := cheer(); err != nil {
		t.Fatalf("after the next trip: %v", err)
	}
}

// The fake store above cannot see SQL, so these check the parts of the rules that live in it.
func TestMascotSQLGuardsTheStay(t *testing.T) {
	bot := repository.User{ID: uuid.New(), Role: RoleBot}
	eventID := uuid.New()
	now := time.Now()
	var queries []string
	tokens := int64(0) // rows SpendUserTokens changes
	state := &stubTxState{}
	db := sql.OpenDB(&stubConnector{
		state: state,
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			queries = append(queries, query)
			switch {
			case strings.Contains(query, "FROM users"):
				return userStubRows(bot), nil
			case strings.Contains(query, "FROM mascot_locations"):
				return &stubRows{
					cols: []string{
						"user_id", "event_id", "from_latitude", "from_longitude", "to_latitude", "to_longitude",
						"departed_at", "arrives_at", "thread_posted_at", "ultra_orange_used_at",
					},
					data: [][]driver.Value{{
						bot.ID.String(), eventID.String(), 35.0, 139.0, 35.0, 139.0, now.Add(-3 * time.Hour), now.Add(-time.Hour), nil, nil,
					}},
				}, nil
			case strings.Contains(query, "FROM events"):
				return eventStubRows(eventID, now.Add(48*time.Hour), "APPROVED"), nil
			}
			return &stubRows{}, nil
		},
		execFn:         func(query string, _ []driver.NamedValue) { queries = append(queries, query) },
		rowsAffectedFn: func(string) int64 { return tokens },
	})
	defer db.Close()
	// With one connection, a statement that slips out of the transaction waits for it until the deadline.
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	find := func(name string) (int, string) {
		t.Helper()
		for i, q := range queries {
			if strings.Contains(q, "name: "+name+" ") {
				return i, q
			}
		}
		t.Fatalf("%s was not run", name)
		return 0, ""
	}

	if _, err := NewEventService(store.New(db)).UseUltraOrange(ctx, bot.ID, eventID, 5); !errors.Is(err, ErrInsufficientUltraOrange) {
		t.Fatalf("err = %v, want ErrInsufficientUltraOrange", err)
	}
	lock, q := find("GetMascotLocationForUpdate")
	if !strings.Contains(q, "FOR UPDATE") {
		t.Errorf("the stay is read without a lock:\n%s", q)
	}
	find("MarkMascotUltraOrangeUsed")
	if event, _ := find("GetEventForUpdate"); lock > event {
		t.Error("the event is locked before the mascot's location")
	}
	if state.committed != 0 || state.rolledBack != 1 {
		t.Errorf("a failed use must give the stay's chance back: %+v", *state)
	}

	if err := store.New(db).UpsertMascotLocation(ctx, repository.UpsertMascotLocationParams{UserID: bot.ID}); err != nil {
		t.Fatal(err)
	}
	_, q = find("UpsertMascotLocation")
	for _, reset := range []string{"thread_posted_at = NULL", "ultra_orange_used_at = NULL"} {
		if !strings.Contains(q, reset) {
			t.Errorf("a new trip does not reset %s", reset)
		}
	}
}
