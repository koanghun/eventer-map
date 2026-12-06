package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"eventer-map-backend/internal/auth"
	"eventer-map-backend/internal/mailer"
	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/storage"

	"github.com/google/uuid"
)

// Services holds all the domain services
type Services struct {
	Auth   *AuthService
	Event  *EventService
	User   *UserService
	Artist *ArtistService
	Venue  *VenueService
	Stats  *StatsService
	Thread *ThreadService
	Credit *CreditService
}

// Store is the persistence port the domain services depend on.
type Store interface {
	repository.Querier
	InTx(ctx context.Context, fn func(q repository.Querier) error) error
}

// Deps holds the external adapters the services depend on; nil fields disable the feature.
type Deps struct {
	Mailer     mailer.Mailer
	Uploader   storage.Uploader
	XOAuth     XOAuthProvider
	StateStore auth.OAuthStateStore
}

// NewServices initializes all domain services with the given store and adapters.
func NewServices(store Store, deps Deps) *Services {
	return &Services{
		Auth:   NewAuthServiceWithXOAuth(store, deps.Mailer, deps.XOAuth, deps.StateStore),
		Event:  NewEventService(store),
		User:   NewUserService(store),
		Artist: NewArtistService(store, deps.Uploader),
		Venue:  NewVenueService(store),
		Stats:  NewStatsService(store),
		Thread: NewThreadService(store),
		Credit: NewCreditService(store, deps.Uploader),
	}
}

// BotUserID is the mail-ingest bot seeded by migration 000035_add_mail_ingest.
// It creates PENDING entities only, earns no points, and is hidden from follow/block.
var BotUserID = uuid.MustParse("00000000-0000-4000-8000-000000000b07")

// ErrNotFound reports that the requested entity does not exist.
var ErrNotFound = errors.New("not found")

// translateNotFound keeps sql.ErrNoRows behind the service boundary by wrapping it in ErrNotFound.
func translateNotFound(err *error) {
	if errors.Is(*err, sql.ErrNoRows) && !errors.Is(*err, ErrNotFound) {
		*err = fmt.Errorf("%w: %w", ErrNotFound, *err)
	}
}

type userLookup interface {
	GetUserByID(ctx context.Context, id uuid.UUID) (repository.User, error)
}

func getActiveUser(ctx context.Context, repo userLookup, userID uuid.UUID) (repository.User, error) {
	user, err := repo.GetUserByID(ctx, userID)
	if err != nil {
		return repository.User{}, err
	}
	if user.IsBanned {
		return repository.User{}, ErrUserBanned
	}
	return user, nil
}

func initialEntityStatus(user repository.User) string {
	if user.Role == "ADMIN" {
		return "APPROVED"
	}
	return "PENDING"
}

func canMutateEntity(user repository.User, entityStatus string, authorID uuid.NullUUID) error {
	if user.Role == "ADMIN" {
		return nil
	}
	if entityStatus != "PENDING" {
		return ErrForbidden
	}
	if !authorID.Valid || authorID.UUID != user.ID {
		return ErrForbidden
	}
	return nil
}
