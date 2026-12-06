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

func TestArtistServiceClearArtistProfileImage(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	userID := uuid.New()
	artistID := uuid.New()
	const imageURL = "https://cdn.example.com/artists/profiles/reported.png"

	withImage := repository.Artist{
		ID: artistID, OfficialName: "Reported", Gender: "FEMALE", Status: "APPROVED",
		ProfileImageUrl: sql.NullString{String: imageURL, Valid: true},
		CreatedAt:       now, UpdatedAt: now,
	}

	run := func(user repository.User, artist *repository.Artist) ([]string, *fakeArtistImageUploader, error) {
		var execs []string
		db := sql.OpenDB(&stubConnector{
			queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
				switch {
				case strings.Contains(query, "FROM users"):
					return userStubRows(user), nil
				case strings.Contains(query, "FROM artists") && artist != nil:
					return artistStubRows(*artist), nil
				}
				return &stubRows{}, nil
			},
			execFn: func(query string, _ []driver.NamedValue) { execs = append(execs, query) },
		})
		defer db.Close()
		uploader := &fakeArtistImageUploader{}
		err := NewArtistService(store.New(db), uploader).ClearArtistProfileImage(ctx, artistID, userID)
		return execs, uploader, err
	}

	t.Run("admin clears image and deletes S3 object", func(t *testing.T) {
		execs, uploader, err := run(repository.User{ID: userID, Role: "ADMIN"}, &withImage)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(execs) != 1 || !strings.Contains(execs[0], "profile_image_url = NULL") {
			t.Fatalf("expected one clearing UPDATE, got %v", execs)
		}
		if len(uploader.deletedURLs) != 1 || uploader.deletedURLs[0] != imageURL {
			t.Fatalf("expected S3 delete of %q, got %v", imageURL, uploader.deletedURLs)
		}
	})

	t.Run("admin on artist without image is a no-op", func(t *testing.T) {
		noImage := withImage
		noImage.ProfileImageUrl = sql.NullString{}
		execs, uploader, err := run(repository.User{ID: userID, Role: "ADMIN"}, &noImage)
		if err != nil || len(execs) != 0 || len(uploader.deletedURLs) != 0 {
			t.Fatalf("expected no-op, got err=%v execs=%v deleted=%v", err, execs, uploader.deletedURLs)
		}
	})

	t.Run("non-admin is forbidden", func(t *testing.T) {
		execs, uploader, err := run(repository.User{ID: userID, Role: "USER"}, &withImage)
		if !errors.Is(err, ErrForbidden) || len(execs) != 0 || len(uploader.deletedURLs) != 0 {
			t.Fatalf("expected ErrForbidden with no side effects, got err=%v execs=%v", err, execs)
		}
	})

	t.Run("banned admin is rejected", func(t *testing.T) {
		execs, _, err := run(repository.User{ID: userID, Role: "ADMIN", IsBanned: true}, &withImage)
		if !errors.Is(err, ErrUserBanned) || len(execs) != 0 {
			t.Fatalf("expected ErrUserBanned, got err=%v execs=%v", err, execs)
		}
	})

	t.Run("missing artist is not found", func(t *testing.T) {
		_, _, err := run(repository.User{ID: userID, Role: "ADMIN"}, nil)
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})
}
