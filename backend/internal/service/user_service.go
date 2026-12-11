package service

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"log"

	"eventer-map-backend/internal/imageproc"
	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/storage"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type userRepository interface {
	ListUserEventActions(ctx context.Context, userID uuid.UUID) ([]repository.ListUserEventActionsRow, error)
	ListUserAttendedEventsInRange(ctx context.Context, arg repository.ListUserAttendedEventsInRangeParams) ([]repository.ListUserAttendedEventsInRangeRow, error)
	ListUserAttendedArtistCountsInRange(ctx context.Context, arg repository.ListUserAttendedArtistCountsInRangeParams) ([]repository.ListUserAttendedArtistCountsInRangeRow, error)
	CheckBlockExists(ctx context.Context, arg repository.CheckBlockExistsParams) (bool, error)
	FollowUser(ctx context.Context, arg repository.FollowUserParams) error
	UnfollowUser(ctx context.Context, arg repository.UnfollowUserParams) error
	BlockUser(ctx context.Context, arg repository.BlockUserParams) error
	DeleteMutualFollows(ctx context.Context, arg repository.DeleteMutualFollowsParams) error
	UnblockUser(ctx context.Context, arg repository.UnblockUserParams) error
	ListFollowing(ctx context.Context, arg repository.ListFollowingParams) ([]repository.ListFollowingRow, error)
	ListFollowers(ctx context.Context, arg repository.ListFollowersParams) ([]repository.ListFollowersRow, error)
	ListFollowingEvents(ctx context.Context, arg repository.ListFollowingEventsParams) ([]repository.Event, error)
	CheckNicknameExists(ctx context.Context, displayName string) (bool, error)
	UpdateUserProfile(ctx context.Context, arg repository.UpdateUserProfileParams) (repository.User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (repository.User, error)
	DeleteVerificationToken(ctx context.Context, email string) error
	DeleteUser(ctx context.Context, id uuid.UUID) error
	UpdateUserPassword(ctx context.Context, arg repository.UpdateUserPasswordParams) error
	SetUserProfileImage(ctx context.Context, arg repository.SetUserProfileImageParams) (repository.User, error)
}

type UserService struct {
	repo   userRepository
	images storage.UserImageStore
}

func NewUserService(repo userRepository) *UserService {
	return &UserService{repo: repo}
}
func (s *UserService) ListUserEventActions(ctx context.Context, userID uuid.UUID) ([]repository.ListUserEventActionsRow, error) {
	return s.repo.ListUserEventActions(ctx, userID)
}

func (s *UserService) FollowUser(ctx context.Context, followerID, followeeID uuid.UUID) error {
	if followerID == followeeID {
		return nil // Cannot follow self, handled mostly at handler but safe to ignore or error
	}

	// Check if blocked
	exists, err := s.repo.CheckBlockExists(ctx, repository.CheckBlockExistsParams{
		BlockerID: followerID,
		BlockedID: followeeID,
	})
	if err != nil {
		return err
	}
	if exists {
		return ErrUserBlocked
	}

	return s.repo.FollowUser(ctx, repository.FollowUserParams{
		FollowerID: followerID,
		FolloweeID: followeeID,
	})
}

func (s *UserService) UnfollowUser(ctx context.Context, followerID, followeeID uuid.UUID) error {
	return s.repo.UnfollowUser(ctx, repository.UnfollowUserParams{
		FollowerID: followerID,
		FolloweeID: followeeID,
	})
}

func (s *UserService) BlockUser(ctx context.Context, blockerID, blockedID uuid.UUID) error {
	if blockerID == blockedID {
		return nil
	}
	// Insert block
	if err := s.repo.BlockUser(ctx, repository.BlockUserParams{
		BlockerID: blockerID,
		BlockedID: blockedID,
	}); err != nil {
		return err
	}
	// Delete mutual follows
	return s.repo.DeleteMutualFollows(ctx, repository.DeleteMutualFollowsParams{
		FollowerID: blockerID,
		FolloweeID: blockedID,
	})
}

func (s *UserService) UnblockUser(ctx context.Context, blockerID, blockedID uuid.UUID) error {
	return s.repo.UnblockUser(ctx, repository.UnblockUserParams{
		BlockerID: blockerID,
		BlockedID: blockedID,
	})
}

func (s *UserService) ListFollowing(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]repository.ListFollowingRow, error) {
	return s.repo.ListFollowing(ctx, repository.ListFollowingParams{
		FollowerID: userID,
		Limit:      limit,
		Offset:     offset,
	})
}

func (s *UserService) ListFollowers(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]repository.ListFollowersRow, error) {
	return s.repo.ListFollowers(ctx, repository.ListFollowersParams{
		FolloweeID: userID,
		Limit:      limit,
		Offset:     offset,
	})
}

func (s *UserService) ListFollowingEvents(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]repository.Event, error) {
	return s.repo.ListFollowingEvents(ctx, repository.ListFollowingEventsParams{
		FollowerID: userID,
		Limit:      limit,
		Offset:     offset,
	})
}

func (s *UserService) UpdateProfile(ctx context.Context, userID uuid.UUID, displayName string) (repository.User, error) {
	// Optional: Check if nickname already exists
	exists, err := s.repo.CheckNicknameExists(ctx, displayName)
	if err != nil {
		return repository.User{}, err
	}
	if exists {
		return repository.User{}, ErrNicknameExists // Reusing error from auth service or define one here. Actually it's better to return a specific error.
	}

	return s.repo.UpdateUserProfile(ctx, repository.UpdateUserProfileParams{
		ID:          userID,
		DisplayName: displayName,
	})
}

var (
	// ErrInvalidCurrentPassword is returned when the supplied password does not match.
	ErrInvalidCurrentPassword = errors.New("invalid current password")
	// ErrReauthRequired is returned when a passwordless account has not re-authenticated.
	ErrReauthRequired = errors.New("re-authentication required")
	// ErrEmailRequiredForPassword is returned when an email-less account attempts to set a password.
	ErrEmailRequiredForPassword = errors.New("email is required to set a password")
	// ErrUserBlocked is returned when a follow attempt is rejected due to a block relationship.
	ErrUserBlocked = errors.New("user is blocked")
)

// DeleteAccount permanently removes the user after verifying their identity:
//   - accounts with a password must supply it;
//   - passwordless social accounts must supply a matching verified Google or X ID.
//
// Related rows follow the FK policy (SET NULL for authored content, CASCADE for personal data).
func (s *UserService) DeleteAccount(ctx context.Context, userID uuid.UUID, currentPassword, verifiedGoogleID, verifiedXID string) error {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}

	switch {
	case user.PasswordHash.Valid:
		if currentPassword == "" {
			return ErrInvalidCurrentPassword
		}
		if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash.String), []byte(currentPassword)); err != nil {
			return ErrInvalidCurrentPassword
		}
	case user.GoogleID.Valid && user.XID.Valid:
		googleMatch := verifiedGoogleID != "" && verifiedGoogleID == user.GoogleID.String
		xMatch := verifiedXID != "" && verifiedXID == user.XID.String
		if !googleMatch && !xMatch {
			return ErrReauthRequired
		}
	case user.GoogleID.Valid:
		if verifiedGoogleID == "" || verifiedGoogleID != user.GoogleID.String {
			return ErrReauthRequired
		}
	case user.XID.Valid:
		if verifiedXID == "" || verifiedXID != user.XID.String {
			return ErrReauthRequired
		}
	default:
		return ErrReauthRequired
	}

	if user.Email.Valid {
		// Best effort: drop any pending verification code for this email.
		_ = s.repo.DeleteVerificationToken(ctx, user.Email.String)
	}

	if err := s.repo.DeleteUser(ctx, userID); err != nil {
		return err
	}
	s.deleteProfileImageObject(ctx, userID, user.ProfileImageUrl)
	return nil
}

// ErrImageStorageUnavailable reports that no media bucket is configured for avatars.
var ErrImageStorageUnavailable = errors.New("profile image storage is not configured")

// SetProfileImage re-encodes the upload into a square avatar, stores it and replaces
// the user's previous avatar (whose object is then deleted best-effort).
func (s *UserService) SetProfileImage(ctx context.Context, userID uuid.UUID, body io.Reader) (_ repository.User, retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, userID)
	if err != nil {
		return repository.User{}, err
	}
	if s.images == nil {
		return repository.User{}, ErrImageStorageUnavailable
	}
	avatar, err := imageproc.Avatar(body)
	if err != nil {
		return repository.User{}, err
	}
	url, err := s.images.UploadUserProfileImage(ctx, bytes.NewReader(avatar))
	if err != nil {
		return repository.User{}, err
	}
	updated, err := s.repo.SetUserProfileImage(ctx, repository.SetUserProfileImageParams{
		ID:              userID,
		ProfileImageUrl: sql.NullString{String: url, Valid: true},
	})
	if err != nil {
		s.deleteProfileImageObject(ctx, userID, sql.NullString{String: url, Valid: true})
		return repository.User{}, err
	}
	s.deleteProfileImageObject(ctx, userID, user.ProfileImageUrl)
	return updated, nil
}

// ClearProfileImage removes the user's own avatar; it succeeds when there is none.
func (s *UserService) ClearProfileImage(ctx context.Context, userID uuid.UUID) (_ repository.User, retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, userID)
	if err != nil {
		return repository.User{}, err
	}
	return s.clearProfileImage(ctx, user)
}

// AdminClearProfileImage lets an admin take down another user's avatar (e.g. on a report).
func (s *UserService) AdminClearProfileImage(ctx context.Context, adminID, targetID uuid.UUID) (retErr error) {
	defer translateNotFound(&retErr)
	admin, err := getActiveUser(ctx, s.repo, adminID)
	if err != nil {
		return err
	}
	if admin.Role != "ADMIN" {
		return ErrForbidden
	}
	target, err := s.repo.GetUserByID(ctx, targetID)
	if err != nil {
		return err
	}
	_, err = s.clearProfileImage(ctx, target)
	return err
}

func (s *UserService) clearProfileImage(ctx context.Context, user repository.User) (repository.User, error) {
	if !user.ProfileImageUrl.Valid {
		return user, nil
	}
	updated, err := s.repo.SetUserProfileImage(ctx, repository.SetUserProfileImageParams{ID: user.ID})
	if err != nil {
		return repository.User{}, err
	}
	s.deleteProfileImageObject(ctx, user.ID, user.ProfileImageUrl)
	return updated, nil
}

func (s *UserService) deleteProfileImageObject(ctx context.Context, userID uuid.UUID, url sql.NullString) {
	if s.images == nil || !url.Valid || url.String == "" {
		return
	}
	if err := s.images.DeleteUserProfileImageByURL(ctx, url.String); err != nil {
		log.Printf("[UserService] DeleteUserProfileImageByURL error (userID=%s, url=%q): %v", userID, url.String, err)
	}
}

func (s *UserService) UpdatePassword(ctx context.Context, userID uuid.UUID, currentPassword, newPassword string) error {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if !user.Email.Valid {
		return ErrEmailRequiredForPassword
	}
	if err := validatePassword(newPassword); err != nil {
		return err
	}

	if user.PasswordHash.Valid {
		if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash.String), []byte(currentPassword)); err != nil {
			return ErrInvalidCurrentPassword
		}
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	// Also bumps token_version, revoking refresh tokens issued with the old password.
	return s.repo.UpdateUserPassword(ctx, repository.UpdateUserPasswordParams{
		ID:           userID,
		PasswordHash: sql.NullString{String: string(newHash), Valid: true},
	})
}
