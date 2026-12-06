package service

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/store"

	"github.com/google/uuid"
)

type fakeArtistFeedRepo struct {
	checkedRow  repository.GetLastArtistFeedCheckedAtRow
	eventRows   []repository.ListFollowingArtistEventsRow
	unreadCount int64
	listCalls   []repository.ListFollowingArtistEventsParams
	updateCalls []repository.UpdateLastArtistFeedCheckedAtParams
}

func (f *fakeArtistFeedRepo) GetLastArtistFeedCheckedAt(_ context.Context, _ uuid.UUID) (repository.GetLastArtistFeedCheckedAtRow, error) {
	return f.checkedRow, nil
}

func (f *fakeArtistFeedRepo) ListFollowingArtistEvents(_ context.Context, arg repository.ListFollowingArtistEventsParams) ([]repository.ListFollowingArtistEventsRow, error) {
	f.listCalls = append(f.listCalls, arg)
	return f.eventRows, nil
}

func (f *fakeArtistFeedRepo) CountUnreadFollowingArtistEvents(_ context.Context, _ uuid.UUID) (int64, error) {
	return f.unreadCount, nil
}

func (f *fakeArtistFeedRepo) UpdateLastArtistFeedCheckedAt(_ context.Context, arg repository.UpdateLastArtistFeedCheckedAtParams) error {
	f.updateCalls = append(f.updateCalls, arg)
	return nil
}

func TestArtistServiceGetFollowingArtistsEventFeedAndRead(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	checkedAt := time.Date(2026, 11, 10, 12, 0, 0, 100000000, time.UTC)
	fetchedAt := time.Date(2026, 11, 12, 6, 0, 0, 500000000, time.UTC)

	repo := &fakeArtistFeedRepo{
		checkedRow: repository.GetLastArtistFeedCheckedAtRow{
			LastArtistFeedCheckedAt: checkedAt,
			FetchedAt:               fetchedAt,
		},
		eventRows: []repository.ListFollowingArtistEventsRow{
			{
				ID:                 uuid.New(),
				Title:              "Budokan Live",
				VenueName:          "Nippon Budokan",
				Latitude:           35.6933,
				Longitude:          139.7498,
				StartTime:          fetchedAt.Add(48 * time.Hour),
				EndTime:            fetchedAt.Add(50 * time.Hour),
				CreatedAt:          fetchedAt.Add(-time.Hour),
				Status:             "APPROVED",
				TopArtistName:      "YOASOBI",
				MatchedArtistNames: []string{"YOASOBI"},
			},
		},
		unreadCount: 1,
	}

	svc := newArtistServiceWithFeedRepo(repo)
	res, err := svc.GetFollowingArtistsEventFeed(ctx, userID, true, 100, -5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(repo.listCalls) != 1 {
		t.Fatalf("expected 1 ListFollowingArtistEvents call, got %d", len(repo.listCalls))
	}
	if repo.listCalls[0].Limit != MaxArtistLimit || repo.listCalls[0].Offset != 0 || !repo.listCalls[0].UnreadOnly {
		t.Fatalf("unexpected normalized params: %+v", repo.listCalls[0])
	}
	if res.UnreadCount != 1 || !res.CheckedAt.Equal(checkedAt) || !res.FetchedAt.Equal(fetchedAt) || len(res.Events) != 1 {
		t.Fatalf("unexpected feed response: %+v", res)
	}

	readBefore := time.Date(2026, 11, 12, 15, 0, 0, 0, time.FixedZone("UTC+9", 9*3600))
	if err := svc.UpdateLastArtistFeedCheckedAt(ctx, userID, &readBefore); err != nil {
		t.Fatalf("UpdateLastArtistFeedCheckedAt failed: %v", err)
	}
	if len(repo.updateCalls) != 1 || !repo.updateCalls[0].ReadBefore.Valid || !repo.updateCalls[0].ReadBefore.Time.Equal(readBefore.UTC()) {
		t.Fatalf("unexpected readBefore param: %+v", repo.updateCalls)
	}
}

type fakeArtistImageUploader struct {
	calls       int
	contentType string
	payload     []byte
	returnURL   string
	err         error
	deleteErr   error
	deletedURLs []string
}

func (f *fakeArtistImageUploader) UploadArtistProfileImage(_ context.Context, body io.Reader, contentType string) (string, error) {
	f.calls++
	f.contentType = contentType
	data, err := io.ReadAll(body)
	if err != nil {
		return "", err
	}
	f.payload = data
	if f.err != nil {
		return "", f.err
	}
	return f.returnURL, nil
}

func (f *fakeArtistImageUploader) DeleteArtistProfileImageByURL(_ context.Context, imageURL string) error {
	f.deletedURLs = append(f.deletedURLs, imageURL)
	return f.deleteErr
}

func artistStubRows(a repository.Artist) driver.Rows {
	var hiragana, profileURL, authorID, disambiguation driver.Value
	if a.Hiragana.Valid {
		hiragana = a.Hiragana.String
	}
	if a.ProfileImageUrl.Valid {
		profileURL = a.ProfileImageUrl.String
	}
	if a.AuthorID.Valid {
		authorID = a.AuthorID.UUID.String()
	}
	if a.Disambiguation.Valid {
		disambiguation = a.Disambiguation.String
	}
	return &stubRows{
		cols: []string{
			"id", "official_name", "hiragana", "gender", "profile_image_url",
			"rating_sum", "rating_count", "status", "author_id",
			"created_at", "updated_at", "disambiguation",
			"credit_score", "credit_count", "high_credit_since", "low_credit_since", "normalized_name",
		},
		data: [][]driver.Value{{
			a.ID.String(), a.OfficialName, hiragana, a.Gender, profileURL,
			a.RatingSum, a.RatingCount, a.Status, authorID,
			a.CreatedAt, a.UpdatedAt, disambiguation,
			a.CreditScore, a.CreditCount, nil, nil, a.NormalizedName,
		}},
	}
}

func TestArtistServiceUpdateArtistProfileImageAuthorization(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	adminID := uuid.New()
	authorID := uuid.New()
	artistID := uuid.New()

	adminUser := repository.User{ID: adminID, DisplayName: "admin", Role: "ADMIN"}
	regularAuthor := repository.User{ID: authorID, DisplayName: "author", Role: "USER"}

	newTestDB := func(existing repository.Artist, capturedProfileArg *driver.Value) *sql.DB {
		return sql.OpenDB(&stubConnector{
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				if strings.Contains(query, "FROM users") {
					if len(args) > 0 && args[0].Value == adminID.String() {
						return userStubRows(adminUser), nil
					}
					return userStubRows(regularAuthor), nil
				}
				if strings.Contains(query, "FROM artists") {
					return artistStubRows(existing), nil
				}
				if strings.Contains(query, "UPDATE artists") {
					if capturedProfileArg != nil && len(args) >= 5 {
						*capturedProfileArg = args[4].Value
					}
					updated := existing
					if len(args) >= 1 {
						if s, ok := args[0].Value.(string); ok {
							updated.OfficialName = s
						}
					}
					if len(args) >= 5 {
						if s, ok := args[4].Value.(string); ok {
							updated.ProfileImageUrl = sql.NullString{String: s, Valid: true}
						}
					}
					return artistStubRows(updated), nil
				}
				return &stubRows{}, nil
			},
		})
	}

	t.Run("admin updates artist with profile image", func(t *testing.T) {
		var capturedProfileArg driver.Value
		existing := repository.Artist{
			ID:           artistID,
			OfficialName: "Perfume",
			Gender:       "FEMALE",
			Status:       "APPROVED",
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		db := newTestDB(existing, &capturedProfileArg)
		defer db.Close()

		uploader := &fakeArtistImageUploader{returnURL: "https://cdn.example.com/artists/profiles/new.png"}
		svc := NewArtistService(store.New(db), uploader)

		updated, err := svc.UpdateArtist(ctx, artistID, CreateArtistInput{
			OfficialName:            "Perfume Updated",
			Gender:                  "FEMALE",
			ProfileImage:            bytes.NewReader([]byte("png-bytes")),
			ProfileImageContentType: "image/png",
			AuthorID:                adminID,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if uploader.calls != 1 || uploader.contentType != "image/png" || string(uploader.payload) != "png-bytes" {
			t.Fatalf("unexpected uploader invocation: %+v", uploader)
		}
		if capturedProfileArg != uploader.returnURL {
			t.Fatalf("expected UpdateArtist arg[4]=%q, got %v", uploader.returnURL, capturedProfileArg)
		}
		if !updated.ProfileImageUrl.Valid || updated.ProfileImageUrl.String != uploader.returnURL {
			t.Fatalf("expected ProfileImageUrl %q, got %+v", uploader.returnURL, updated.ProfileImageUrl)
		}
	})

	t.Run("admin update with profile image fails if uploader is nil", func(t *testing.T) {
		existing := repository.Artist{
			ID:           artistID,
			OfficialName: "Perfume",
			Gender:       "FEMALE",
			Status:       "APPROVED",
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		db := newTestDB(existing, nil)
		defer db.Close()

		svc := NewArtistService(store.New(db), nil)
		_, err := svc.UpdateArtist(ctx, artistID, CreateArtistInput{
			OfficialName:            "Perfume Updated",
			Gender:                  "FEMALE",
			ProfileImage:            bytes.NewReader([]byte("png-bytes")),
			ProfileImageContentType: "image/png",
			AuthorID:                adminID,
		})
		if err == nil {
			t.Fatal("expected error when uploader is nil, got nil")
		}
	})

	t.Run("non-admin author can upload profile image when updating pending artist and cleans up old image", func(t *testing.T) {
		var capturedProfileArg driver.Value
		existing := repository.Artist{
			ID:              artistID,
			OfficialName:    "Pending Artist",
			Gender:          "FEMALE",
			Status:          "PENDING",
			ProfileImageUrl: sql.NullString{String: "https://cdn.example.com/artists/profiles/old.png", Valid: true},
			AuthorID:        uuid.NullUUID{UUID: authorID, Valid: true},
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		db := newTestDB(existing, &capturedProfileArg)
		defer db.Close()

		uploader := &fakeArtistImageUploader{returnURL: "https://cdn.example.com/artists/profiles/author-new.png"}
		svc := NewArtistService(store.New(db), uploader)

		updated, err := svc.UpdateArtist(ctx, artistID, CreateArtistInput{
			OfficialName:            "Pending Artist Edited",
			Gender:                  "FEMALE",
			ProfileImage:            bytes.NewReader([]byte("png-bytes")),
			ProfileImageContentType: "image/png",
			AuthorID:                authorID,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if uploader.calls != 1 {
			t.Fatalf("expected 1 uploader call, got %d", uploader.calls)
		}
		if capturedProfileArg != uploader.returnURL {
			t.Fatalf("expected UpdateArtist arg[4]=%q, got %v", uploader.returnURL, capturedProfileArg)
		}
		if !updated.ProfileImageUrl.Valid || updated.ProfileImageUrl.String != uploader.returnURL {
			t.Fatalf("expected ProfileImageUrl %q, got %+v", uploader.returnURL, updated.ProfileImageUrl)
		}
		if len(uploader.deletedURLs) != 1 || uploader.deletedURLs[0] != "https://cdn.example.com/artists/profiles/old.png" {
			t.Fatalf("expected old image cleanup, got %+v", uploader.deletedURLs)
		}
	})

	t.Run("non-admin user cannot directly update approved artist with profile image", func(t *testing.T) {
		existing := repository.Artist{
			ID:           artistID,
			OfficialName: "Approved Artist",
			Gender:       "FEMALE",
			Status:       "APPROVED",
			AuthorID:     uuid.NullUUID{UUID: authorID, Valid: true},
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		db := newTestDB(existing, nil)
		defer db.Close()

		uploader := &fakeArtistImageUploader{returnURL: "https://cdn.example.com/should-not-upload.png"}
		svc := NewArtistService(store.New(db), uploader)

		_, err := svc.UpdateArtist(ctx, artistID, CreateArtistInput{
			OfficialName:            "Approved Artist Edited",
			Gender:                  "FEMALE",
			ProfileImage:            bytes.NewReader([]byte("png-bytes")),
			ProfileImageContentType: "image/png",
			AuthorID:                authorID,
		})
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected ErrForbidden, got %v", err)
		}
		if uploader.calls != 0 {
			t.Fatalf("expected 0 uploader calls, got %d", uploader.calls)
		}
	})

	t.Run("non-admin author can update text fields on pending artist without profile image", func(t *testing.T) {
		var capturedProfileArg driver.Value = "sentinel"
		existing := repository.Artist{
			ID:              artistID,
			OfficialName:    "Pending Artist",
			Gender:          "FEMALE",
			Status:          "PENDING",
			ProfileImageUrl: sql.NullString{String: "https://cdn.example.com/existing.png", Valid: true},
			AuthorID:        uuid.NullUUID{UUID: authorID, Valid: true},
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		db := newTestDB(existing, &capturedProfileArg)
		defer db.Close()

		uploader := &fakeArtistImageUploader{returnURL: "https://cdn.example.com/unused.png"}
		svc := NewArtistService(store.New(db), uploader)

		updated, err := svc.UpdateArtist(ctx, artistID, CreateArtistInput{
			OfficialName: "Pending Artist Renamed",
			Gender:       "FEMALE",
			AuthorID:     authorID,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if uploader.calls != 0 {
			t.Fatalf("expected 0 uploader calls, got %d", uploader.calls)
		}
		if capturedProfileArg != nil {
			t.Fatalf("expected nil profile_image_url param, got %v", capturedProfileArg)
		}
		if updated.ProfileImageUrl.String != "https://cdn.example.com/existing.png" {
			t.Fatalf("expected existing ProfileImageUrl preserved, got %+v", updated.ProfileImageUrl)
		}
	})
}
