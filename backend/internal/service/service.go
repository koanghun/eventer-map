package service

import (
	"context"
	"database/sql"
	"log"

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

// NewServices initializes all domain services with the database repository
func NewServices(repo *repository.Queries, db *sql.DB) *Services {
	// SMTP when configured, otherwise MockMailer (logs to console) for development
	m := mailer.NewFromEnv()

	var uploader storage.Uploader
	if s3Storage, err := storage.NewS3StorageFromEnv(context.Background()); err != nil {
		log.Printf("WARNING: Failed to initialize S3 storage: %v", err)
	} else if s3Storage != nil {
		uploader = s3Storage
	}

	xClient := auth.NewXOAuthClientFromEnv()
	var xProvider xOAuthProvider
	if xClient != nil && xClient.IsConfigured() {
		xProvider = xClient
	}

	var stateStore auth.OAuthStateStore
	store, err := auth.NewOAuthStateStoreFromEnv(context.Background())
	if err != nil {
		log.Printf("WARNING: Failed to initialize OAuth state store: %v", err)
	} else {
		stateStore = store
	}

	return &Services{
		Auth:   NewAuthServiceWithXOAuth(repo, m, xProvider, stateStore),
		Event:  NewEventService(repo, db),
		User:   NewUserService(repo),
		Artist: NewArtistService(repo, db, uploader),
		Venue:  NewVenueService(repo, db),
		Stats:  NewStatsService(repo),
		Thread: NewThreadService(repo, db),
		Credit: NewCreditService(repo, db, uploader),
	}
}

type userLookup interface {
	GetUserByID(ctx context.Context, id uuid.UUID) (repository.User, error)
}

func runInTx(ctx context.Context, db *sql.DB, repo *repository.Queries, fn func(q *repository.Queries) error) error {
	if db == nil {
		return fn(repo)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(repo.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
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
