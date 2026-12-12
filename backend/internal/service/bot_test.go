package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/store"

	"github.com/google/uuid"
)

// botStubDB serves the user row.
// Every other query returns no rows, so anything past the checks under test fails with not-found.
func botStubDB(user repository.User, state *stubTxState) *sql.DB {
	return sql.OpenDB(&stubConnector{
		state: state,
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "FROM users") {
				return userStubRows(user), nil
			}
			return &stubRows{}, nil
		},
	})
}

func TestBotCannotVoteRateRecommendBoostOrCreate(t *testing.T) {
	ctx := context.Background()
	id := uuid.New()
	bot := repository.User{ID: uuid.New(), Role: RoleBot}

	calls := map[string]func(st Store) error{
		"entity credit vote": func(st Store) error {
			_, err := NewCreditService(st, nil).VoteEntityCredit(ctx, "EVENT", id, bot.ID, 1)
			return err
		},
		"modification trust vote": func(st Store) error {
			_, err := NewCreditService(st, nil).VoteModificationRequestTrust(ctx, id, bot.ID, 1)
			return err
		},
		"thread recommendation": func(st Store) error {
			_, err := NewThreadService(st).SetRecommendation(ctx, id, bot.ID, true)
			return err
		},
		"event rating": func(st Store) error {
			return NewEventService(st).RateEvent(ctx, id, bot.ID, 5)
		},
		"event attendance": func(st Store) error {
			return NewEventService(st).PutEventAction(ctx, bot.ID, id, 2)
		},
		"ultra orange": func(st Store) error {
			_, err := NewEventService(st).UseUltraOrange(ctx, bot.ID, id, 1)
			return err
		},
		"create event": func(st Store) error {
			_, err := NewEventService(st).CreateEvent(ctx, CreateEventInput{Title: "x", VenueID: id, AuthorID: bot.ID})
			return err
		},
		"create artist": func(st Store) error {
			_, err := NewArtistService(st, nil).CreateArtist(ctx, CreateArtistInput{OfficialName: "x", AuthorID: bot.ID})
			return err
		},
		"create venue": func(st Store) error {
			_, err := NewVenueService(st).CreateVenue(ctx, CreateVenueInput{OfficialName: "x", AuthorID: bot.ID})
			return err
		},
		"modification request": func(st Store) error {
			_, err := NewCreditService(st, nil).CreateModificationRequest(ctx, CreateModificationRequestInput{EntityID: id, AuthorID: bot.ID})
			return err
		},
		"profile image request": func(st Store) error {
			_, err := NewCreditService(st, nil).CreateArtistProfileImageModificationRequest(ctx, id, bot.ID, strings.NewReader("x"), "image/png", "")
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			state := &stubTxState{}
			db := botStubDB(bot, state)
			defer db.Close()
			if err := call(store.New(db)); !errors.Is(err, ErrBotNotAllowed) {
				t.Fatalf("err = %v, want ErrBotNotAllowed", err)
			}
			if state.committed != 0 {
				t.Fatalf("a rejected bot action committed %d transaction(s)", state.committed)
			}
		})
	}
}

func TestBotMayBookmarkOrClearButNotAttend(t *testing.T) {
	bot := repository.User{ID: uuid.New(), Role: RoleBot}
	for _, status := range []int32{0, 1} {
		state := &stubTxState{}
		db := botStubDB(bot, state)
		err := NewEventService(store.New(db)).PutEventAction(context.Background(), bot.ID, uuid.New(), status)
		db.Close()
		if err != nil {
			t.Fatalf("status %d: err = %v, want nil", status, err)
		}
	}
}

func TestHumanVoteIsNotBlockedAsBot(t *testing.T) {
	state := &stubTxState{}
	db := botStubDB(repository.User{ID: uuid.New()}, state)
	defer db.Close()
	_, err := NewCreditService(store.New(db), nil).VoteEntityCredit(context.Background(), "EVENT", uuid.New(), uuid.New(), 1)
	if errors.Is(err, ErrBotNotAllowed) {
		t.Fatal("human user was rejected as a bot")
	}
}
