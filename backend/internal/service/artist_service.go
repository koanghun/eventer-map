package service

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log"
	"strings"
	"time"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/storage"

	"github.com/google/uuid"
)

const (
	DefaultArtistLimit int32 = 15
	MaxArtistLimit     int32 = 50
)

type CreateArtistInput struct {
	OfficialName            string
	Hiragana                *string
	Disambiguation          *string
	Gender                  string
	ProfileImage            io.Reader
	ProfileImageContentType string
	AuthorID                uuid.UUID
}

type artistFeedRepository interface {
	GetLastArtistFeedCheckedAt(ctx context.Context, id uuid.UUID) (repository.GetLastArtistFeedCheckedAtRow, error)
	ListFollowingArtistEvents(ctx context.Context, arg repository.ListFollowingArtistEventsParams) ([]repository.ListFollowingArtistEventsRow, error)
	CountUnreadFollowingArtistEvents(ctx context.Context, userID uuid.UUID) (int64, error)
	UpdateLastArtistFeedCheckedAt(ctx context.Context, arg repository.UpdateLastArtistFeedCheckedAtParams) error
}

type ArtistService struct {
	repo     Store
	feedRepo artistFeedRepository
	uploader storage.Uploader
}

func NewArtistService(repo Store, uploader storage.Uploader) *ArtistService {
	return &ArtistService{repo: repo, feedRepo: repo, uploader: uploader}
}

func newArtistServiceWithFeedRepo(feedRepo artistFeedRepository) *ArtistService {
	return &ArtistService{feedRepo: feedRepo}
}

func (s *ArtistService) ListArtists(ctx context.Context, limit int32, status string, nameKeyword string, cursorID uuid.UUID) ([]repository.Artist, error) {
	if limit <= 0 {
		limit = DefaultArtistLimit
	} else if limit > MaxArtistLimit {
		limit = MaxArtistLimit
	}

	trimmed := strings.TrimSpace(nameKeyword)
	reading := convertRomajiReading(trimmed)

	return s.repo.ListArtists(ctx, repository.ListArtistsParams{
		Limit:          limit,
		Status:         status,
		NameKeyword:    likeEscaper.Replace(trimmed),
		ReadingPrefixA: reading.PrefixA,
		ReadingPrefixB: reading.PrefixB,
		ReadingPattern: reading.Pattern,
		CursorID:       cursorID,
	})
}

func (s *ArtistService) CreateArtist(ctx context.Context, input CreateArtistInput) (*repository.Artist, error) {
	user, err := getActiveHumanUser(ctx, s.repo, input.AuthorID)
	if err != nil {
		return nil, err
	}
	status := initialEntityStatus(user)

	params := repository.CreateArtistParams{
		OfficialName: strings.TrimSpace(input.OfficialName),
		Gender:       input.Gender,
		Status:       status,
		AuthorID:     uuid.NullUUID{UUID: input.AuthorID, Valid: input.AuthorID != uuid.Nil},
	}

	if input.Hiragana != nil && strings.TrimSpace(*input.Hiragana) != "" {
		params.Hiragana = sql.NullString{String: strings.TrimSpace(*input.Hiragana), Valid: true}
	}
	if input.Disambiguation != nil && strings.TrimSpace(*input.Disambiguation) != "" {
		params.Disambiguation = sql.NullString{String: strings.TrimSpace(*input.Disambiguation), Valid: true}
	}

	if input.ProfileImage != nil {
		if s.uploader == nil {
			return nil, errors.New("S3 storage is not configured")
		}
		imageURL, err := s.uploader.UploadArtistProfileImage(ctx, input.ProfileImage, input.ProfileImageContentType)
		if err != nil {
			return nil, err
		}
		params.ProfileImageUrl = sql.NullString{String: imageURL, Valid: true}
	}

	var artist repository.Artist
	if err := s.repo.InTx(ctx, func(q repository.Querier) error {
		var err error
		artist, err = q.CreateArtist(ctx, params)
		if err != nil {
			return err
		}
		return awardPoints(ctx, q, input.AuthorID, PointCreateArtist)
	}); err != nil {
		return nil, err
	}
	return &artist, nil
}

func (s *ArtistService) GetArtist(ctx context.Context, id uuid.UUID) (_ *repository.Artist, retErr error) {
	defer translateNotFound(&retErr)
	artist, err := s.repo.GetArtist(ctx, id)
	if err != nil {
		return nil, err
	}
	return &artist, nil
}

func (s *ArtistService) FollowArtist(ctx context.Context, userID, artistID uuid.UUID) error {
	return s.repo.FollowArtist(ctx, repository.FollowArtistParams{
		UserID:   userID,
		ArtistID: artistID,
	})
}

func (s *ArtistService) UnfollowArtist(ctx context.Context, userID, artistID uuid.UUID) error {
	return s.repo.UnfollowArtist(ctx, repository.UnfollowArtistParams{
		UserID:   userID,
		ArtistID: artistID,
	})
}

func (s *ArtistService) ListFollowingArtists(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]repository.Artist, error) {
	return s.repo.ListFollowingArtists(ctx, repository.ListFollowingArtistsParams{
		UserID: userID,
		Limit:  limit,
		Offset: offset,
	})
}

func (s *ArtistService) ListArtistFollowers(ctx context.Context, artistID uuid.UUID, limit, offset int32) ([]repository.ListArtistFollowersRow, error) {
	return s.repo.ListArtistFollowers(ctx, repository.ListArtistFollowersParams{
		ArtistID: artistID,
		Limit:    limit,
		Offset:   offset,
	})
}

type FollowingArtistFeedResult struct {
	Events      []repository.ListFollowingArtistEventsRow
	UnreadCount int
	CheckedAt   time.Time
	FetchedAt   time.Time
}

func (s *ArtistService) GetFollowingArtistsEventFeed(ctx context.Context, userID uuid.UUID, unreadOnly bool, limit, offset int32) (*FollowingArtistFeedResult, error) {
	if limit <= 0 {
		limit = 20
	} else if limit > MaxArtistLimit {
		limit = MaxArtistLimit
	}
	if offset < 0 {
		offset = 0
	}

	times, err := s.feedRepo.GetLastArtistFeedCheckedAt(ctx, userID)
	if err != nil {
		return nil, err
	}

	events, err := s.feedRepo.ListFollowingArtistEvents(ctx, repository.ListFollowingArtistEventsParams{
		UserID:     userID,
		UnreadOnly: unreadOnly,
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		return nil, err
	}

	unreadCount, err := s.feedRepo.CountUnreadFollowingArtistEvents(ctx, userID)
	if err != nil {
		return nil, err
	}

	return &FollowingArtistFeedResult{
		Events:      events,
		UnreadCount: int(unreadCount),
		CheckedAt:   times.LastArtistFeedCheckedAt,
		FetchedAt:   times.FetchedAt,
	}, nil
}

func (s *ArtistService) UpdateLastArtistFeedCheckedAt(ctx context.Context, userID uuid.UUID, readBefore *time.Time) error {
	var rb sql.NullTime
	if readBefore != nil {
		rb = sql.NullTime{Time: readBefore.UTC(), Valid: true}
	}
	return s.feedRepo.UpdateLastArtistFeedCheckedAt(ctx, repository.UpdateLastArtistFeedCheckedAtParams{
		ID:         userID,
		ReadBefore: rb,
	})
}

var ErrEntityInUse = errors.New("entity is referenced by existing events")

func (s *ArtistService) UpdateArtist(ctx context.Context, artistID uuid.UUID, input CreateArtistInput) (_ *repository.Artist, retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, input.AuthorID)
	if err != nil {
		return nil, err
	}
	artist, err := s.repo.GetArtist(ctx, artistID)
	if err != nil {
		return nil, err
	}
	if err := canMutateEntity(user, artist.Status, artist.AuthorID); err != nil {
		return nil, err
	}

	params := repository.UpdateArtistParams{
		ID:           artistID,
		OfficialName: sql.NullString{String: strings.TrimSpace(input.OfficialName), Valid: strings.TrimSpace(input.OfficialName) != ""},
		Gender:       sql.NullString{String: input.Gender, Valid: input.Gender != ""},
	}
	if input.Hiragana != nil {
		params.Hiragana = sql.NullString{String: strings.TrimSpace(*input.Hiragana), Valid: true}
	}
	if input.Disambiguation != nil {
		params.Disambiguation = sql.NullString{String: strings.TrimSpace(*input.Disambiguation), Valid: true}
	}
	var uploadedImageURL string
	if input.ProfileImage != nil {
		if s.uploader == nil {
			return nil, errors.New("S3 storage is not configured")
		}
		imageURL, err := s.uploader.UploadArtistProfileImage(ctx, input.ProfileImage, input.ProfileImageContentType)
		if err != nil {
			return nil, err
		}
		uploadedImageURL = imageURL
		params.ProfileImageUrl = sql.NullString{String: imageURL, Valid: true}
	}

	var updated repository.Artist
	err = s.repo.InTx(ctx, func(q repository.Querier) error {
		// 투표·자동 승격과 겹치지 않도록 행을 잠그고, 그 사이 승인됐는지 다시 확인합니다.
		var err error
		if artist, err = q.GetArtistForUpdate(ctx, artistID); err != nil {
			return err
		}
		if err := canMutateEntity(user, artist.Status, artist.AuthorID); err != nil {
			return err
		}
		if updated, err = q.UpdateArtist(ctx, params); err != nil {
			return err
		}
		if !authorEditInvalidatesVotes(user, artist.CreditScore, artistContentChanged(artist, updated)) {
			return nil
		}
		updated.CreditScore, updated.CreditCount = 0, 0
		updated.HighCreditSince, updated.LowCreditSince = sql.NullTime{}, sql.NullTime{}
		return resetCreditVotes(ctx, q, q.ResetArtistCreditVotes, artistID)
	})
	if err != nil {
		if uploadedImageURL != "" && s.uploader != nil {
			if delErr := s.uploader.DeleteArtistProfileImageByURL(ctx, uploadedImageURL); delErr != nil {
				log.Printf("[ArtistService] DeleteArtistProfileImageByURL error (artistID=%s, url=%q): %v", artistID, uploadedImageURL, delErr)
			}
		}
		return nil, err
	}
	if uploadedImageURL != "" && s.uploader != nil && artist.ProfileImageUrl.Valid && artist.ProfileImageUrl.String != "" && artist.ProfileImageUrl.String != uploadedImageURL {
		if delErr := s.uploader.DeleteArtistProfileImageByURL(ctx, artist.ProfileImageUrl.String); delErr != nil {
			log.Printf("[ArtistService] DeleteArtistProfileImageByURL error (artistID=%s, url=%q): %v", artistID, artist.ProfileImageUrl.String, delErr)
		}
	}
	return &updated, nil
}

func (s *ArtistService) DeleteArtist(ctx context.Context, artistID, userID uuid.UUID) (retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, userID)
	if err != nil {
		return err
	}
	artist, err := s.repo.GetArtist(ctx, artistID)
	if err != nil {
		return err
	}
	if err := canMutateEntity(user, artist.Status, artist.AuthorID); err != nil {
		return err
	}
	inUse, err := s.repo.CheckArtistInEvent(ctx, artistID)
	if err != nil {
		return err
	}
	if inUse {
		return ErrEntityInUse
	}
	return s.repo.InTx(ctx, func(q repository.Querier) error {
		deleted, err := q.DeleteArtist(ctx, artistID)
		if err != nil {
			return err
		}
		// 승인된 아티스트는 관리자가 삭제해도 작성 포인트를 회수하지 않습니다.
		if deleted.Status != "PENDING" {
			return nil
		}
		return revokeAuthorPoints(ctx, q, PointCreateArtist, deleted.AuthorID)
	})
}

// ClearArtistProfileImage lets an admin take down a profile image (e.g. on a rights complaint)
// regardless of artist status, then deletes the S3 object best-effort.
func (s *ArtistService) ClearArtistProfileImage(ctx context.Context, artistID, userID uuid.UUID) (retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, userID)
	if err != nil {
		return err
	}
	if user.Role != "ADMIN" {
		return ErrForbidden
	}
	artist, err := s.repo.GetArtist(ctx, artistID)
	if err != nil {
		return err
	}
	if !artist.ProfileImageUrl.Valid || artist.ProfileImageUrl.String == "" {
		return nil
	}
	if err := s.repo.ClearArtistProfileImage(ctx, artistID); err != nil {
		return err
	}
	if s.uploader != nil {
		if delErr := s.uploader.DeleteArtistProfileImageByURL(ctx, artist.ProfileImageUrl.String); delErr != nil {
			log.Printf("[ArtistService] DeleteArtistProfileImageByURL error (artistID=%s, url=%q): %v", artistID, artist.ProfileImageUrl.String, delErr)
		}
	}
	return nil
}

func (s *ArtistService) ApproveArtist(ctx context.Context, artistID, userID uuid.UUID) (_ *repository.Artist, retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, userID)
	if err != nil {
		return nil, err
	}
	if user.Role != "ADMIN" {
		return nil, ErrForbidden
	}
	approved, err := s.repo.ApproveArtist(ctx, artistID)
	if err != nil {
		return nil, err
	}
	return &approved, nil
}
