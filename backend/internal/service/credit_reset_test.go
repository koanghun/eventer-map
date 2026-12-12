package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/store"

	"github.com/google/uuid"
)

// pendingEntity drives the same edit/vote scenarios against each entity type.
type pendingEntity struct {
	kind string // "Event", "Artist" or "Venue", as used in query names
	// rows renders the entity as the named query would return it.
	rows func(name, status string, score int32) driver.Rows
	// edit saves the entity with the given name and returns the score in the response.
	edit func(db *sql.DB, editorID uuid.UUID, name string) (int32, error)
}

func pendingEntities(authorID, entityID uuid.UUID) []pendingEntity {
	author := uuid.NullUUID{UUID: authorID, Valid: true}
	start := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	return []pendingEntity{
		{
			kind: "Event",
			rows: func(name, status string, score int32) driver.Rows {
				return &stubRows{
					cols: []string{
						"id", "title", "venue_id", "opening_time", "start_time", "end_time",
						"related_links", "rating_sum", "rating_count", "status", "author_id",
						"created_at", "updated_at", "credit_score", "credit_count",
						"high_credit_since", "low_credit_since", "ultra_orange_count", "ultra_orange_expires_at",
						"event_type", "category",
					},
					data: [][]driver.Value{{
						entityID.String(), name, nil, nil, start, start.Add(time.Hour),
						"{}", float64(0), int64(0), status, authorID.String(),
						start, start, int64(score), int64(5), nil, nil, int64(0), nil,
						EventTypeSingle, "OTHER",
					}},
				}
			},
			edit: func(db *sql.DB, editorID uuid.UUID, name string) (int32, error) {
				_, err := NewEventService(store.New(db)).UpdateEvent(context.Background(), entityID, CreateEventInput{
					Title: name, StartTime: start, EndTime: start.Add(time.Hour), AuthorID: editorID,
					Category: "OTHER", EventType: EventTypeSingle,
				})
				return 0, err
			},
		},
		{
			kind: "Artist",
			rows: func(name, status string, score int32) driver.Rows {
				return artistStubRows(repository.Artist{
					ID: entityID, OfficialName: name, Gender: "UNKNOWN", Status: status, AuthorID: author, CreditScore: score, CreditCount: 5,
				})
			},
			edit: func(db *sql.DB, editorID uuid.UUID, name string) (int32, error) {
				a, err := NewArtistService(store.New(db), nil).UpdateArtist(context.Background(), entityID, CreateArtistInput{
					OfficialName: name, AuthorID: editorID,
				})
				if err != nil {
					return 0, err
				}
				return a.CreditScore, nil
			},
		},
		{
			kind: "Venue",
			rows: func(name, status string, score int32) driver.Rows {
				return venueStubRow(repository.Venue{
					ID: entityID, OfficialName: name, Address: "Tokyo", Status: status, AuthorID: author, CreditScore: score, CreditCount: 5,
				})
			},
			edit: func(db *sql.DB, editorID uuid.UUID, name string) (int32, error) {
				v, err := NewVenueService(store.New(db)).UpdateVenue(context.Background(), entityID, CreateVenueInput{
					OfficialName: name, Address: "Tokyo", AuthorID: editorID,
				})
				if err != nil {
					return 0, err
				}
				return v.CreditScore, nil
			},
		},
	}
}

func TestAuthorEditResetsCreditVotes(t *testing.T) {
	author := repository.User{ID: uuid.New(), Role: "USER"}
	admin := repository.User{ID: uuid.New(), Role: "ADMIN"}
	voterID := uuid.New()

	cases := []struct {
		name         string
		editor       repository.User
		newName      string
		score        int32
		lockedStatus string
		wantReset    bool
		wantErr      error
	}{
		{name: "author edit discards a positive score", editor: author, newName: "B", score: 5, lockedStatus: "PENDING", wantReset: true},
		{name: "saving without changes keeps votes", editor: author, newName: "A", score: 5, lockedStatus: "PENDING"},
		{name: "author edit cannot clear a negative score", editor: author, newName: "B", score: -5, lockedStatus: "PENDING"},
		{name: "admin edit keeps votes", editor: admin, newName: "B", score: 5, lockedStatus: "PENDING"},
		{name: "author cannot edit once approved meanwhile", editor: author, newName: "B", score: 5, lockedStatus: "APPROVED", wantErr: ErrForbidden},
	}
	for _, e := range pendingEntities(author.ID, uuid.New()) {
		for _, c := range cases {
			t.Run(e.kind+"/"+c.name, func(t *testing.T) {
				var calls []pointCall
				var reset, updated bool
				db := newPointStubDB(&calls, &stubTxState{}, func(query string, _ []driver.NamedValue) (driver.Rows, error) {
					switch {
					case strings.Contains(query, "name: GetUserByID"):
						return userStubRows(c.editor), nil
					case strings.Contains(query, "name: Get"+e.kind+" :one"):
						return e.rows("A", "PENDING", c.score), nil
					case strings.Contains(query, "name: Get"+e.kind+"ForUpdate"):
						return e.rows("A", c.lockedStatus, c.score), nil
					case strings.Contains(query, "name: Update"+e.kind+" :one"):
						updated = true
						return e.rows(c.newName, "PENDING", c.score), nil
					case strings.Contains(query, "name: Reset"+e.kind+"CreditVotes"):
						reset = true
						return &stubRows{cols: []string{"user_id"}, data: [][]driver.Value{{voterID.String()}}}, nil
					}
					return &stubRows{}, nil
				})
				defer db.Close()

				score, err := e.edit(db, c.editor.ID, c.newName)
				if !errors.Is(err, c.wantErr) {
					t.Fatalf("err = %v, want %v", err, c.wantErr)
				}
				if updated != (c.wantErr == nil) {
					t.Fatalf("updated = %v with err %v", updated, err)
				}
				if reset != c.wantReset {
					t.Fatalf("reset = %v, want %v", reset, c.wantReset)
				}
				if !c.wantReset {
					if len(calls) != 0 {
						t.Fatalf("no points may move, got %+v", calls)
					}
					return
				}
				if score != 0 {
					t.Fatalf("response must show the reset score, got %d", score)
				}
				expectSinglePointCall(t, calls, revokeCall(PointVoteCredit, voterID))
			})
		}
	}
}

// The entity row must be locked before the vote is written, or concurrent votes and edits drift the score.
func TestCreditVoteLocksEntityFirst(t *testing.T) {
	voter := repository.User{ID: uuid.New(), Role: "USER"}
	entityID := uuid.New()
	for _, e := range pendingEntities(uuid.New(), entityID) {
		t.Run(e.kind, func(t *testing.T) {
			var log queryLog
			db := sql.OpenDB(&stubConnector{execFn: log.exec, queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
				log.add(query)
				switch {
				case strings.Contains(query, "name: GetUserByID"):
					return userStubRows(voter), nil
				case strings.Contains(query, "name: Get"+e.kind):
					return e.rows("A", "PENDING", 0), nil
				case strings.Contains(query, "name: Upsert"+e.kind+"CreditVote"):
					return &stubRows{cols: []string{"inserted"}, data: [][]driver.Value{{true}}}, nil
				case strings.Contains(query, "name: Recalculate"+e.kind+"Credit"):
					return artistCreditStubRows(entityID, "PENDING"), nil
				}
				return &stubRows{}, nil
			}})
			defer db.Close()
			svc := NewCreditService(store.New(db), nil)
			svc.lastLifecycleRun.Store(time.Now().UnixNano())
			if _, err := svc.VoteEntityCredit(context.Background(), strings.ToUpper(e.kind), entityID, voter.ID, 1); err != nil {
				t.Fatal(err)
			}
			log.expectOrder(t, "Get"+e.kind+"ForUpdate", "Upsert"+e.kind+"CreditVote", "Recalculate"+e.kind+"Credit", "AwardUserPoints")
		})
	}
}

// Points lock user rows, so they must move only after every entity row is written (see PointAction).
func TestPointsMoveAfterEntityWrites(t *testing.T) {
	ctx := context.Background()
	user := repository.User{ID: uuid.New(), Role: "USER"}
	eventID, venueID, artistID := uuid.New(), uuid.New(), uuid.New()
	venue := repository.Venue{ID: venueID, OfficialName: "Hall", Status: "APPROVED"}
	req := repository.ModificationRequest{
		ID: uuid.New(), EntityType: "VENUE", EntityID: venueID,
		AuthorID:     uuid.NullUUID{UUID: uuid.New(), Valid: true},
		ProposedData: []byte(`{"address":"Tokyo"}`),
		Status:       "PENDING", TrustScore: 5, TrustCount: 5,
	}

	cases := []struct {
		name  string
		run   func(db *sql.DB) error
		order []string
	}{
		{
			name:  "rating removal",
			run:   func(db *sql.DB) error { return NewEventService(store.New(db)).DeleteEventRating(ctx, eventID, user.ID) },
			order: []string{"UpdateEventRating", "RecalculateEventArtistsRatingFromEvents", "RevokeUserPoints"},
		},
		{
			name:  "event deletion",
			run:   func(db *sql.DB) error { return NewEventService(store.New(db)).DeleteEvent(ctx, eventID, user.ID) },
			order: []string{"LockMascotLocationsByEvent", "DeleteEvent", "RecalculateArtistRatingFromEvents", "RevokeUserPoints"},
		},
		{
			name: "trust vote that applies the request",
			run: func(db *sql.DB) error {
				svc := NewCreditService(store.New(db), nil)
				svc.lastLifecycleRun.Store(time.Now().UnixNano())
				_, err := svc.VoteModificationRequestTrust(ctx, req.ID, user.ID, 1)
				return err
			},
			order: []string{"UpsertModificationRequestVote", "UpdateVenue", "DeleteModificationRequest", "AwardUserPoints"},
		},
	}
	event := pendingEntities(user.ID, eventID)[0]
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var log queryLog
			db := sql.OpenDB(&stubConnector{execFn: log.exec, queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
				log.add(query)
				switch {
				case strings.Contains(query, "name: GetUserByID"):
					return userStubRows(user), nil
				case strings.Contains(query, "name: GetEvent :one"):
					return event.rows("A", "PENDING", 0), nil
				case strings.Contains(query, "name: GetArtistsForEvent"):
					return artistStubRows(repository.Artist{ID: artistID, OfficialName: "A", Gender: "UNKNOWN", Status: "APPROVED"}), nil
				case strings.Contains(query, "name: DeleteUserEventRating"):
					return &stubRows{cols: []string{"score"}, data: [][]driver.Value{{int64(5)}}}, nil
				case strings.Contains(query, "name: DeleteEvent :one"):
					return &stubRows{cols: []string{"status", "author_id"}, data: [][]driver.Value{{"PENDING", user.ID.String()}}}, nil
				case strings.Contains(query, "name: GetModificationRequest :one"):
					return modificationRequestStubRows(req, true), nil
				case strings.Contains(query, "name: RecalculateModificationRequestTrust"):
					return modificationRequestStubRows(req, false), nil
				case strings.Contains(query, "name: GetEntityCreditScore"):
					return &stubRows{cols: []string{"credit_score"}, data: [][]driver.Value{{int64(0)}}}, nil
				case strings.Contains(query, "name: UpsertModificationRequestVote"):
					return &stubRows{cols: []string{"inserted"}, data: [][]driver.Value{{true}}}, nil
				case strings.Contains(query, "name: GetVenue :one"), strings.Contains(query, "name: UpdateVenue"):
					return venueStubRow(venue), nil
				}
				return &stubRows{}, nil
			}})
			defer db.Close()
			if err := c.run(db); err != nil {
				t.Fatal(err)
			}
			log.expectOrder(t, c.order...)
		})
	}
}

// queryLog records the names of executed sqlc queries in order.
type queryLog struct{ names []string }

func (l *queryLog) add(query string) {
	_, rest, _ := strings.Cut(query, "name: ")
	name, _, _ := strings.Cut(rest, " ")
	l.names = append(l.names, name)
}

func (l *queryLog) exec(query string, _ []driver.NamedValue) { l.add(query) }

func (l *queryLog) expectOrder(t *testing.T, want ...string) {
	t.Helper()
	last := -1
	for _, name := range want {
		i := slices.Index(l.names, name)
		if i <= last {
			t.Fatalf("want order %v, got queries %v", want, l.names)
		}
		last = i
	}
}

func TestArtistContentChanged(t *testing.T) {
	base := repository.Artist{OfficialName: "A", Gender: "UNKNOWN"}
	blank := base
	blank.Hiragana, blank.Disambiguation = sql.NullString{Valid: true}, sql.NullString{Valid: true}
	if artistContentChanged(base, blank) {
		t.Fatal("NULL and empty text must be equal")
	}
	text := sql.NullString{String: "x", Valid: true}
	for name, edit := range map[string]func(*repository.Artist){
		"name":           func(a *repository.Artist) { a.OfficialName = "B" },
		"hiragana":       func(a *repository.Artist) { a.Hiragana = text },
		"disambiguation": func(a *repository.Artist) { a.Disambiguation = text },
		"gender":         func(a *repository.Artist) { a.Gender = "MIXED" },
		"image":          func(a *repository.Artist) { a.ProfileImageUrl = text },
	} {
		after := base
		edit(&after)
		if !artistContentChanged(base, after) {
			t.Errorf("%s change not detected", name)
		}
	}
}

func TestVenueContentChanged(t *testing.T) {
	base := repository.Venue{OfficialName: "A", Address: "Tokyo", Latitude: 35, Longitude: 139}
	blank := base
	blank.EnglishName, blank.RelatedLinks = sql.NullString{Valid: true}, []string{}
	if venueContentChanged(base, blank) {
		t.Fatal("NULL and empty values must be equal")
	}
	for name, edit := range map[string]func(*repository.Venue){
		"name":         func(v *repository.Venue) { v.OfficialName = "B" },
		"english name": func(v *repository.Venue) { v.EnglishName = sql.NullString{String: "B", Valid: true} },
		"address":      func(v *repository.Venue) { v.Address = "Osaka" },
		"latitude":     func(v *repository.Venue) { v.Latitude = 36 },
		"longitude":    func(v *repository.Venue) { v.Longitude = 140 },
		"links":        func(v *repository.Venue) { v.RelatedLinks = []string{"https://example.com"} },
		"capacity":     func(v *repository.Venue) { v.Capacity = sql.NullInt32{Int32: 10, Valid: true} },
	} {
		after := base
		edit(&after)
		if !venueContentChanged(base, after) {
			t.Errorf("%s change not detected", name)
		}
	}
}

func TestEventContentChanged(t *testing.T) {
	a1, a2 := uuid.New(), uuid.New()
	start := time.Date(2026, 12, 20, 18, 0, 0, 0, time.FixedZone("JST", 9*3600))
	base := repository.Event{Title: "Show", StartTime: start, EndTime: start.Add(time.Hour), Category: "OTHER"}
	artists := []repository.Artist{{ID: a1}, {ID: a2}}

	same := base
	same.StartTime = start.UTC()
	same.RelatedLinks = []string{}
	if eventContentChanged(base, same, artists, []uuid.UUID{a2, a1, a1, uuid.Nil}) {
		t.Fatal("time zone, artist order and empty links must not count as a change")
	}

	edits := map[string]func(*repository.Event){
		"title":    func(e *repository.Event) { e.Title = "Other" },
		"venue":    func(e *repository.Event) { e.VenueID = uuid.NullUUID{UUID: uuid.New(), Valid: true} },
		"opening":  func(e *repository.Event) { e.OpeningTime = sql.NullTime{Time: start, Valid: true} },
		"start":    func(e *repository.Event) { e.StartTime = start.Add(time.Minute) },
		"end":      func(e *repository.Event) { e.EndTime = start.Add(2 * time.Hour) },
		"links":    func(e *repository.Event) { e.RelatedLinks = []string{"https://example.com"} },
		"category": func(e *repository.Event) { e.Category = "LIVE" },
	}
	for name, edit := range edits {
		after := base
		edit(&after)
		if !eventContentChanged(base, after, artists, []uuid.UUID{a1, a2}) {
			t.Errorf("%s change not detected", name)
		}
	}
	for name, ids := range map[string][]uuid.UUID{"removed": {a1}, "replaced": {a1, uuid.New()}, "added": {a1, a2, uuid.New()}} {
		if !eventContentChanged(base, base, artists, ids) {
			t.Errorf("artist %s not detected", name)
		}
	}
}
