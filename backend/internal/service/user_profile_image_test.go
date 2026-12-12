package service

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image"
	"image/png"
	"io"
	"strings"
	"testing"

	"eventer-map-backend/internal/imageproc"
	"eventer-map-backend/internal/repository"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type fakeUserImageStore struct {
	uploaded  [][]byte
	deleted   []string
	uploadErr error
}

func (f *fakeUserImageStore) UploadUserProfileImage(_ context.Context, body io.Reader) (string, error) {
	if f.uploadErr != nil {
		return "", f.uploadErr
	}
	b, _ := io.ReadAll(body)
	f.uploaded = append(f.uploaded, b)
	return "https://cdn.example.com/users/profiles/new.jpg", nil
}

func (f *fakeUserImageStore) DeleteUserProfileImageByURL(_ context.Context, url string) error {
	f.deleted = append(f.deleted, url)
	return nil
}

type fakeProfileImageRepo struct {
	*fakeUserRepo
	setErr error
}

func (f *fakeProfileImageRepo) SetUserProfileImage(_ context.Context, arg repository.SetUserProfileImageParams) (repository.User, error) {
	if f.setErr != nil {
		return repository.User{}, f.setErr
	}
	u, ok := f.users[arg.ID]
	if !ok {
		return repository.User{}, sql.ErrNoRows
	}
	u.ProfileImageUrl = arg.ProfileImageUrl
	f.users[arg.ID] = u
	return u, nil
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 32, 20))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const oldAvatar = "https://cdn.example.com/users/profiles/old.jpg"

func TestUserServiceSetProfileImage(t *testing.T) {
	ctx := context.Background()
	id := uuid.New()
	setup := func(u repository.User) (*UserService, *fakeProfileImageRepo, *fakeUserImageStore) {
		u.ID = id
		repo := &fakeProfileImageRepo{fakeUserRepo: newFakeUserRepo(u)}
		images := &fakeUserImageStore{}
		svc := NewUserService(repo)
		svc.images = images
		return svc, repo, images
	}

	t.Run("stores a re-encoded avatar and deletes the previous one", func(t *testing.T) {
		svc, repo, images := setup(repository.User{ProfileImageUrl: sql.NullString{String: oldAvatar, Valid: true}})
		got, err := svc.SetProfileImage(ctx, id, bytes.NewReader(pngBytes(t)))
		if err != nil {
			t.Fatal(err)
		}
		if got.ProfileImageUrl.String != "https://cdn.example.com/users/profiles/new.jpg" || repo.users[id].ProfileImageUrl != got.ProfileImageUrl {
			t.Fatalf("profile image not saved: %+v", got.ProfileImageUrl)
		}
		if len(images.uploaded) != 1 {
			t.Fatalf("uploads = %d, want 1", len(images.uploaded))
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(images.uploaded[0]))
		if err != nil || format != "jpeg" || cfg.Width != imageproc.AvatarSize || cfg.Height != imageproc.AvatarSize {
			t.Fatalf("uploaded %s %dx%d (%v), want %d² JPEG", format, cfg.Width, cfg.Height, err, imageproc.AvatarSize)
		}
		if len(images.deleted) != 1 || images.deleted[0] != oldAvatar {
			t.Fatalf("deleted = %v, want [%s]", images.deleted, oldAvatar)
		}
	})

	t.Run("banned user is rejected before uploading", func(t *testing.T) {
		svc, _, images := setup(repository.User{IsBanned: true})
		if _, err := svc.SetProfileImage(ctx, id, bytes.NewReader(pngBytes(t))); !errors.Is(err, ErrUserBanned) {
			t.Fatalf("err = %v, want ErrUserBanned", err)
		}
		if len(images.uploaded) != 0 {
			t.Fatal("banned user's image was uploaded")
		}
	})

	t.Run("invalid image is rejected", func(t *testing.T) {
		svc, _, images := setup(repository.User{})
		if _, err := svc.SetProfileImage(ctx, id, strings.NewReader("not an image")); !errors.Is(err, imageproc.ErrUnsupportedImage) {
			t.Fatalf("err = %v, want ErrUnsupportedImage", err)
		}
		if len(images.uploaded) != 0 {
			t.Fatal("invalid image was uploaded")
		}
	})

	t.Run("missing storage fails closed", func(t *testing.T) {
		svc, _, _ := setup(repository.User{})
		svc.images = nil
		if _, err := svc.SetProfileImage(ctx, id, bytes.NewReader(pngBytes(t))); !errors.Is(err, ErrImageStorageUnavailable) {
			t.Fatalf("err = %v, want ErrImageStorageUnavailable", err)
		}
	})

	t.Run("unknown user is not found", func(t *testing.T) {
		svc, _, _ := setup(repository.User{})
		if _, err := svc.SetProfileImage(ctx, uuid.New(), bytes.NewReader(pngBytes(t))); !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("DB failure removes the orphaned upload and keeps the old avatar", func(t *testing.T) {
		svc, repo, images := setup(repository.User{ProfileImageUrl: sql.NullString{String: oldAvatar, Valid: true}})
		repo.setErr = errors.New("db down")
		if _, err := svc.SetProfileImage(ctx, id, bytes.NewReader(pngBytes(t))); err == nil {
			t.Fatal("expected error")
		}
		if len(images.deleted) != 1 || images.deleted[0] != "https://cdn.example.com/users/profiles/new.jpg" {
			t.Fatalf("deleted = %v, want only the new upload", images.deleted)
		}
	})
}

func TestUserServiceClearProfileImage(t *testing.T) {
	ctx := context.Background()
	userID, adminID := uuid.New(), uuid.New()
	setup := func(target, actor repository.User) (*UserService, *fakeProfileImageRepo, *fakeUserImageStore) {
		target.ID, actor.ID = userID, adminID
		repo := &fakeProfileImageRepo{fakeUserRepo: newFakeUserRepo(target, actor)}
		images := &fakeUserImageStore{}
		svc := NewUserService(repo)
		svc.images = images
		return svc, repo, images
	}
	withAvatar := repository.User{ProfileImageUrl: sql.NullString{String: oldAvatar, Valid: true}}

	t.Run("own avatar is cleared and its object deleted", func(t *testing.T) {
		svc, repo, images := setup(withAvatar, repository.User{})
		got, err := svc.ClearProfileImage(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		if got.ProfileImageUrl.Valid || repo.users[userID].ProfileImageUrl.Valid {
			t.Fatal("profile image not cleared")
		}
		if len(images.deleted) != 1 || images.deleted[0] != oldAvatar {
			t.Fatalf("deleted = %v", images.deleted)
		}
	})

	t.Run("no avatar is a no-op", func(t *testing.T) {
		svc, _, images := setup(repository.User{}, repository.User{})
		if _, err := svc.ClearProfileImage(ctx, userID); err != nil {
			t.Fatal(err)
		}
		if len(images.deleted) != 0 {
			t.Fatalf("deleted = %v", images.deleted)
		}
	})

	t.Run("banned user cannot clear", func(t *testing.T) {
		banned := withAvatar
		banned.IsBanned = true
		svc, _, _ := setup(banned, repository.User{})
		if _, err := svc.ClearProfileImage(ctx, userID); !errors.Is(err, ErrUserBanned) {
			t.Fatalf("err = %v, want ErrUserBanned", err)
		}
	})

	t.Run("admin takes down another user's avatar", func(t *testing.T) {
		svc, repo, images := setup(withAvatar, repository.User{Role: "ADMIN"})
		if err := svc.AdminClearProfileImage(ctx, adminID, userID); err != nil {
			t.Fatal(err)
		}
		if repo.users[userID].ProfileImageUrl.Valid || len(images.deleted) != 1 {
			t.Fatal("admin takedown did not clear the avatar")
		}
	})

	t.Run("non-admin is forbidden", func(t *testing.T) {
		svc, repo, _ := setup(withAvatar, repository.User{Role: "USER"})
		if err := svc.AdminClearProfileImage(ctx, adminID, userID); !errors.Is(err, ErrForbidden) {
			t.Fatalf("err = %v, want ErrForbidden", err)
		}
		if !repo.users[userID].ProfileImageUrl.Valid {
			t.Fatal("avatar was cleared by a non-admin")
		}
	})

	t.Run("banned admin is rejected", func(t *testing.T) {
		svc, _, _ := setup(withAvatar, repository.User{Role: "ADMIN", IsBanned: true})
		if err := svc.AdminClearProfileImage(ctx, adminID, userID); !errors.Is(err, ErrUserBanned) {
			t.Fatalf("err = %v, want ErrUserBanned", err)
		}
	})

	t.Run("unknown target is not found", func(t *testing.T) {
		svc, _, _ := setup(withAvatar, repository.User{Role: "ADMIN"})
		if err := svc.AdminClearProfileImage(ctx, adminID, uuid.New()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})
}

func TestUserServiceDeleteAccountRemovesAvatar(t *testing.T) {
	id := uuid.New()
	hash, _ := bcrypt.GenerateFromPassword([]byte("Pass1234"), bcrypt.MinCost)
	repo := &fakeProfileImageRepo{fakeUserRepo: newFakeUserRepo(repository.User{
		ID:              id,
		PasswordHash:    sql.NullString{String: string(hash), Valid: true},
		ProfileImageUrl: sql.NullString{String: oldAvatar, Valid: true},
	})}
	images := &fakeUserImageStore{}
	svc := NewUserService(repo)
	svc.images = images

	if err := svc.DeleteAccount(context.Background(), id, "Pass1234", "", ""); err != nil {
		t.Fatal(err)
	}
	if len(images.deleted) != 1 || images.deleted[0] != oldAvatar {
		t.Fatalf("deleted = %v, want [%s]", images.deleted, oldAvatar)
	}
}
