package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/mailer"
	"eventer-map-backend/internal/repository"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type stubTxState struct {
	begun      int
	committed  int
	rolledBack int
}

type stubConnector struct {
	state   *stubTxState
	queryFn func(query string, args []driver.NamedValue) (driver.Rows, error)
	execFn  func(query string, args []driver.NamedValue)
	// rowsAffectedFn overrides the default of 1 affected row for ExecContext.
	rowsAffectedFn func(query string) int64
}

func (c *stubConnector) Connect(context.Context) (driver.Conn, error) {
	return &stubConn{state: c.state, queryFn: c.queryFn, execFn: c.execFn, rowsAffectedFn: c.rowsAffectedFn}, nil
}

func (c *stubConnector) Driver() driver.Driver { return nil }

type stubConn struct {
	state          *stubTxState
	queryFn        func(query string, args []driver.NamedValue) (driver.Rows, error)
	execFn         func(query string, args []driver.NamedValue)
	rowsAffectedFn func(query string) int64
}

func (c *stubConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not implemented") }
func (c *stubConn) Close() error                        { return nil }
func (c *stubConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *stubConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	if c.state != nil {
		c.state.begun++
	}
	return &stubTx{state: c.state}, nil
}

func (c *stubConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.queryFn != nil {
		return c.queryFn(query, args)
	}
	return &stubRows{}, nil
}

func (c *stubConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if c.execFn != nil {
		c.execFn(query, args)
	}
	if c.rowsAffectedFn != nil {
		return driver.RowsAffected(c.rowsAffectedFn(query)), nil
	}
	return driver.RowsAffected(1), nil
}

type stubTx struct {
	state *stubTxState
}

func (t *stubTx) Commit() error {
	if t.state != nil {
		t.state.committed++
	}
	return nil
}

func (t *stubTx) Rollback() error {
	if t.state != nil {
		t.state.rolledBack++
	}
	return nil
}

type stubRows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (r *stubRows) Columns() []string { return r.cols }
func (r *stubRows) Close() error      { return nil }
func (r *stubRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

func userStubRows(u repository.User) driver.Rows {
	now := time.Now().UTC()
	var email, pw, googleID, xID, xUsername driver.Value
	if u.Email.Valid {
		email = u.Email.String
	}
	if u.PasswordHash.Valid {
		pw = u.PasswordHash.String
	}
	if u.GoogleID.Valid {
		googleID = u.GoogleID.String
	}
	if u.XID.Valid {
		xID = u.XID.String
	}
	if u.XUsername.Valid {
		xUsername = u.XUsername.String
	}
	return &stubRows{
		cols: []string{
			"id", "email", "display_name", "password_hash", "google_id",
			"is_banned", "created_at", "updated_at", "is_email_verified",
			"last_artist_feed_checked_at", "role", "x_id", "x_username", "experience", "tokens", "token_version", "failed_login_attempts", "login_locked_until",
		},
		data: [][]driver.Value{{
			u.ID.String(), email, u.DisplayName, pw, googleID,
			u.IsBanned, now, now, u.IsEmailVerified,
			now, u.Role, xID, xUsername, int64(u.Experience), int64(u.Tokens), int64(u.TokenVersion), int64(0), nil,
		}},
	}
}

func TestCanMutateEntity(t *testing.T) {
	authorID := uuid.New()
	otherID := uuid.New()
	admin := repository.User{ID: otherID, Role: "ADMIN"}
	author := repository.User{ID: authorID, Role: "USER"}
	other := repository.User{ID: otherID, Role: "USER"}

	cases := []struct {
		name     string
		user     repository.User
		status   string
		authorID uuid.NullUUID
		wantErr  error
	}{
		{
			name:     "admin can mutate approved entity owned by someone else",
			user:     admin,
			status:   "APPROVED",
			authorID: uuid.NullUUID{UUID: authorID, Valid: true},
			wantErr:  nil,
		},
		{
			name:     "admin can mutate pending entity with null author",
			user:     admin,
			status:   "PENDING",
			authorID: uuid.NullUUID{Valid: false},
			wantErr:  nil,
		},
		{
			name:     "author can mutate own pending entity",
			user:     author,
			status:   "PENDING",
			authorID: uuid.NullUUID{UUID: authorID, Valid: true},
			wantErr:  nil,
		},
		{
			name:     "non-author cannot mutate pending entity",
			user:     other,
			status:   "PENDING",
			authorID: uuid.NullUUID{UUID: authorID, Valid: true},
			wantErr:  ErrForbidden,
		},
		{
			name:     "regular user cannot mutate pending entity with null author",
			user:     author,
			status:   "PENDING",
			authorID: uuid.NullUUID{Valid: false},
			wantErr:  ErrForbidden,
		},
		{
			name:     "author cannot directly mutate approved entity",
			user:     author,
			status:   "APPROVED",
			authorID: uuid.NullUUID{UUID: authorID, Valid: true},
			wantErr:  ErrForbidden,
		},
		{
			name:     "author cannot mutate rejected entity",
			user:     author,
			status:   "REJECTED",
			authorID: uuid.NullUUID{UUID: authorID, Valid: true},
			wantErr:  ErrForbidden,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := canMutateEntity(tc.user, tc.status, tc.authorID)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestGetActiveUserAndInitialEntityStatus(t *testing.T) {
	ctx := context.Background()
	activeID := uuid.New()
	bannedID := uuid.New()
	adminID := uuid.New()

	repo := newFakeUserRepo(
		repository.User{ID: activeID, Role: "USER", IsBanned: false},
		repository.User{ID: bannedID, Role: "USER", IsBanned: true},
		repository.User{ID: adminID, Role: "ADMIN", IsBanned: false},
	)

	u, err := getActiveUser(ctx, repo, activeID)
	if err != nil || u.ID != activeID {
		t.Fatalf("expected active user, got u=%+v err=%v", u, err)
	}
	if status := initialEntityStatus(u); status != "PENDING" {
		t.Fatalf("expected PENDING for USER, got %s", status)
	}

	adminUser, err := getActiveUser(ctx, repo, adminID)
	if err != nil {
		t.Fatalf("unexpected error for admin: %v", err)
	}
	if status := initialEntityStatus(adminUser); status != "APPROVED" {
		t.Fatalf("expected APPROVED for ADMIN, got %s", status)
	}

	if _, err := getActiveUser(ctx, repo, bannedID); !errors.Is(err, ErrUserBanned) {
		t.Fatalf("expected ErrUserBanned, got %v", err)
	}

	if _, err := getActiveUser(ctx, repo, uuid.New()); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected sql.ErrNoRows for missing user, got %v", err)
	}
}

func TestRunInTx(t *testing.T) {
	ctx := context.Background()

	t.Run("runs directly when db is nil", func(t *testing.T) {
		called := false
		if err := runInTx(ctx, nil, nil, func(_ *repository.Queries) error {
			called = true
			return nil
		}); err != nil || !called {
			t.Fatalf("expected direct call without error, called=%v err=%v", called, err)
		}
	})

	t.Run("commits on success and rolls back on error when db is non-nil", func(t *testing.T) {
		state := &stubTxState{}
		db := sql.OpenDB(&stubConnector{state: state})
		defer db.Close()
		repo := repository.New(db)

		if err := runInTx(ctx, db, repo, func(_ *repository.Queries) error {
			return nil
		}); err != nil {
			t.Fatalf("unexpected commit error: %v", err)
		}
		if state.begun != 1 || state.committed != 1 || state.rolledBack != 0 {
			t.Fatalf("unexpected tx state after commit: %+v", state)
		}

		boom := errors.New("boom")
		if err := runInTx(ctx, db, repo, func(_ *repository.Queries) error {
			return boom
		}); !errors.Is(err, boom) {
			t.Fatalf("expected boom error, got %v", err)
		}
		if state.begun != 2 || state.committed != 1 || state.rolledBack != 1 {
			t.Fatalf("unexpected tx state after rollback: %+v", state)
		}
	})
}

func TestArtistAndVenueMissingEntityReturnsErrNoRowsNotForbidden(t *testing.T) {
	ctx := context.Background()
	regularUser := repository.User{ID: uuid.New(), DisplayName: "alice", Role: "USER", IsBanned: false}
	bannedUser := repository.User{ID: uuid.New(), DisplayName: "mallory", Role: "USER", IsBanned: true}

	db := sql.OpenDB(&stubConnector{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "FROM users") {
				if len(args) > 0 && args[0].Value == bannedUser.ID.String() {
					return userStubRows(bannedUser), nil
				}
				return userStubRows(regularUser), nil
			}
			// Simulate missing artist/venue row
			return &stubRows{}, nil
		},
	})
	defer db.Close()

	repo := repository.New(db)
	artistSvc := NewArtistService(repo, nil, nil)
	venueSvc := NewVenueService(repo, db)

	if _, err := artistSvc.UpdateArtist(ctx, uuid.New(), CreateArtistInput{
		OfficialName: "Missing Artist",
		Gender:       "FEMALE",
		AuthorID:     regularUser.ID,
	}); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("UpdateArtist missing entity: expected sql.ErrNoRows, got %v", err)
	}

	if err := artistSvc.DeleteArtist(ctx, uuid.New(), regularUser.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("DeleteArtist missing entity: expected sql.ErrNoRows, got %v", err)
	}

	if _, err := venueSvc.UpdateVenue(ctx, uuid.New(), CreateVenueInput{
		OfficialName: "Missing Venue",
		Latitude:     35.68,
		Longitude:    139.76,
		AuthorID:     regularUser.ID,
	}); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("UpdateVenue missing entity: expected sql.ErrNoRows, got %v", err)
	}

	if err := venueSvc.DeleteVenue(ctx, uuid.New(), regularUser.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("DeleteVenue missing entity: expected sql.ErrNoRows, got %v", err)
	}

	if _, err := artistSvc.CreateArtist(ctx, CreateArtistInput{
		OfficialName: "Blocked",
		Gender:       "MALE",
		AuthorID:     bannedUser.ID,
	}); !errors.Is(err, ErrUserBanned) {
		t.Fatalf("CreateArtist banned user: expected ErrUserBanned, got %v", err)
	}

	if _, err := venueSvc.CreateVenue(ctx, CreateVenueInput{
		OfficialName: "Blocked",
		Latitude:     35.68,
		Longitude:    139.76,
		AuthorID:     bannedUser.ID,
	}); !errors.Is(err, ErrUserBanned) {
		t.Fatalf("CreateVenue banned user: expected ErrUserBanned, got %v", err)
	}
}

type fakeSocialUserRepo struct {
	*fakeUserRepo
	blocked map[[2]uuid.UUID]bool
	follows map[[2]uuid.UUID]bool
}

func (f *fakeSocialUserRepo) CheckBlockExists(_ context.Context, arg repository.CheckBlockExistsParams) (bool, error) {
	return f.blocked[[2]uuid.UUID{arg.BlockerID, arg.BlockedID}], nil
}

func (f *fakeSocialUserRepo) FollowUser(_ context.Context, arg repository.FollowUserParams) error {
	f.follows[[2]uuid.UUID{arg.FollowerID, arg.FolloweeID}] = true
	return nil
}

func TestUserServiceFollowBlockedAndUpdatePasswordSentinels(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	blockedTarget := uuid.New()
	otherTarget := uuid.New()

	pwHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	repo := &fakeSocialUserRepo{
		fakeUserRepo: newFakeUserRepo(repository.User{
			ID:           userID,
			Email:        sql.NullString{String: "u@example.com", Valid: true},
			PasswordHash: sql.NullString{String: string(pwHash), Valid: true},
		}),
		blocked: map[[2]uuid.UUID]bool{
			{userID, blockedTarget}: true,
		},
		follows: make(map[[2]uuid.UUID]bool),
	}

	svc := NewUserService(repo)

	if err := svc.FollowUser(ctx, userID, blockedTarget); !errors.Is(err, ErrUserBlocked) {
		t.Fatalf("expected ErrUserBlocked, got %v", err)
	}
	if err := svc.FollowUser(ctx, userID, userID); err != nil {
		t.Fatalf("expected nil on self-follow, got %v", err)
	}
	if err := svc.FollowUser(ctx, userID, otherTarget); err != nil {
		t.Fatalf("expected follow to succeed, got %v", err)
	}
	if !repo.follows[[2]uuid.UUID{userID, otherTarget}] {
		t.Fatal("expected follow relationship to be recorded")
	}

	if err := svc.UpdatePassword(ctx, userID, "WrongPass1", "NewPass123"); !errors.Is(err, ErrInvalidCurrentPassword) {
		t.Fatalf("expected ErrInvalidCurrentPassword, got %v", err)
	}
	for _, weak := range []string{"", "short1", "onlyletters", "12345678"} {
		if err := svc.UpdatePassword(ctx, userID, "Secret123", weak); !errors.Is(err, ErrInvalidPassword) {
			t.Fatalf("UpdatePassword(%q) = %v, want ErrInvalidPassword", weak, err)
		}
	}
	if err := svc.UpdatePassword(ctx, userID, "Secret123", "NewPass123"); err != nil {
		t.Fatalf("expected UpdatePassword to succeed with matching password, got %v", err)
	}
}

func TestSignupPasswordValidationWithPrecompiledRegex(t *testing.T) {
	svc := NewAuthServiceWithXOAuth(newFakeAuthRepo(), mailer.NewMockMailer(), nil, nil)
	for _, weak := range []string{"short1", "onlyletters", "12345678"} {
		if err := svc.Signup(context.Background(), "a@example.com", "nick", weak, "ko"); !errors.Is(err, ErrInvalidPassword) {
			t.Fatalf("password %q: expected ErrInvalidPassword, got %v", weak, err)
		}
	}
}
