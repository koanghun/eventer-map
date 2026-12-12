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
	Auth         *AuthService
	Event        *EventService
	User         *UserService
	Artist       *ArtistService
	Venue        *VenueService
	Stats        *StatsService
	Thread       *ThreadService
	Credit       *CreditService
	Notification *NotificationService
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
	UserImages storage.UserImageStore
	XOAuth     XOAuthProvider
	StateStore auth.OAuthStateStore
}

// NewServices initializes all domain services with the given store and adapters.
func NewServices(store Store, deps Deps) *Services {
	user := NewUserService(store)
	user.images = deps.UserImages
	return &Services{
		Auth:   NewAuthServiceWithXOAuth(store, deps.Mailer, deps.XOAuth, deps.StateStore),
		Event:  NewEventService(store),
		User:   user,
		Artist: NewArtistService(store, deps.Uploader),
		Venue:  NewVenueService(store),
		Stats:  NewStatsService(store),
		Thread: NewThreadService(store),
		Credit: NewCreditService(store, deps.Uploader),

		Notification: NewNotificationService(store),
	}
}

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

// RoleBot marks the AI mascot account: it may post but never vote, rate, or boost.
const RoleBot = "BOT"

// BotThreadDailyLimit caps bot thread posts per rolling 24h as a server-side backstop.
const BotThreadDailyLimit = 20

var (
	ErrBotNotAllowed  = errors.New("bot accounts cannot perform this action")
	ErrBotRateLimited = errors.New("bot posting limit reached")
)

// rejectBot blocks governance and ranking signals (votes, ratings, recommendations, boosts) from bots.
func rejectBot(user repository.User) error {
	if user.Role == RoleBot {
		return ErrBotNotAllowed
	}
	return nil
}

// getActiveHumanUser is getActiveUser plus rejectBot.
func getActiveHumanUser(ctx context.Context, repo userLookup, userID uuid.UUID) (repository.User, error) {
	user, err := getActiveUser(ctx, repo, userID)
	if err != nil {
		return repository.User{}, err
	}
	if err := rejectBot(user); err != nil {
		return repository.User{}, err
	}
	return user, nil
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
