package service

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"eventer-map-backend/internal/auth"
	"eventer-map-backend/internal/mailer"
	"eventer-map-backend/internal/repository"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

type fakeAuthRepo struct {
	authRepository
	usersByID       map[uuid.UUID]repository.User
	usersByEmail    map[string]repository.User
	usersByGoogleID map[string]repository.User
	usersByXID      map[string]repository.User
	nicknames       map[string]bool
	forceCreateErr  error
	createAttempts  int
	failNextCreate  bool
	deletedTokens   []string
	tokens          map[string]repository.VerificationToken
	refreshTokens   map[uuid.UUID]fakeRefreshToken
	createRTErr     error
}

// fakeTxQuerier routes the refresh-token queries Refresh runs inside InTx to the fake repo.
type fakeTxQuerier struct {
	repository.Querier
	f *fakeAuthRepo
}

func (q fakeTxQuerier) UseRefreshToken(ctx context.Context, arg repository.UseRefreshTokenParams) (bool, error) {
	return q.f.UseRefreshToken(ctx, arg)
}

func (q fakeTxQuerier) CreateRefreshToken(ctx context.Context, arg repository.CreateRefreshTokenParams) error {
	return q.f.CreateRefreshToken(ctx, arg)
}

// InTx restores the refresh tokens on error, like a rolled-back transaction.
func (f *fakeAuthRepo) InTx(_ context.Context, fn func(q repository.Querier) error) error {
	snapshot := make(map[uuid.UUID]fakeRefreshToken, len(f.refreshTokens))
	for k, v := range f.refreshTokens {
		snapshot[k] = v
	}
	if err := fn(fakeTxQuerier{f: f}); err != nil {
		f.refreshTokens = snapshot
		return err
	}
	return nil
}

type fakeRefreshToken struct {
	userID uuid.UUID
	usedAt time.Time
}

func newFakeAuthRepo() *fakeAuthRepo {
	return &fakeAuthRepo{
		usersByID:       make(map[uuid.UUID]repository.User),
		usersByEmail:    make(map[string]repository.User),
		usersByGoogleID: make(map[string]repository.User),
		usersByXID:      make(map[string]repository.User),
		nicknames:       make(map[string]bool),
	}
}

func (f *fakeAuthRepo) seed(u repository.User) {
	f.usersByID[u.ID] = u
	if u.Email.Valid && u.Email.String != "" {
		f.usersByEmail[u.Email.String] = u
	}
	if u.GoogleID.Valid && u.GoogleID.String != "" {
		f.usersByGoogleID[u.GoogleID.String] = u
	}
	if u.XID.Valid && u.XID.String != "" {
		f.usersByXID[u.XID.String] = u
	}
	if u.DisplayName != "" {
		f.nicknames[u.DisplayName] = true
	}
}

func (f *fakeAuthRepo) GetUserByID(_ context.Context, id uuid.UUID) (repository.User, error) {
	u, ok := f.usersByID[id]
	if !ok {
		return repository.User{}, sql.ErrNoRows
	}
	return u, nil
}

func (f *fakeAuthRepo) ClaimPendingUser(_ context.Context, arg repository.ClaimPendingUserParams) (repository.User, error) {
	u, ok := f.usersByID[arg.ID]
	if !ok || u.IsEmailVerified || u.GoogleID.Valid || u.XID.Valid {
		return repository.User{}, sql.ErrNoRows
	}
	if arg.GoogleID.Valid {
		u.GoogleID = arg.GoogleID
	}
	if arg.XID.Valid {
		u.XID, u.XUsername = arg.XID, arg.XUsername
	}
	if f.nicknames[arg.DisplayName] {
		return repository.User{}, &pq.Error{Code: "23505", Constraint: "users_display_name_key"}
	}
	delete(f.nicknames, u.DisplayName)
	u.DisplayName = arg.DisplayName
	u.PasswordHash = sql.NullString{}
	u.IsEmailVerified = true
	u.TokenVersion++
	f.seed(u)
	return u, nil
}

func (f *fakeAuthRepo) DeleteVerificationToken(_ context.Context, email string) error {
	f.deletedTokens = append(f.deletedTokens, email)
	delete(f.tokens, email)
	return nil
}

func (f *fakeAuthRepo) UpdateUserEmailVerifiedByEmail(_ context.Context, arg repository.UpdateUserEmailVerifiedByEmailParams) error {
	u, ok := f.usersByEmail[arg.Email.String]
	if !ok {
		return sql.ErrNoRows
	}
	u.IsEmailVerified = arg.IsEmailVerified
	f.seed(u)
	return nil
}

func (f *fakeAuthRepo) IncrementVerificationAttempts(_ context.Context, email string) (int32, error) {
	tok := f.tokens[email]
	tok.Attempts++
	f.tokens[email] = tok
	return tok.Attempts, nil
}

func (f *fakeAuthRepo) GetVerificationTokenByEmail(_ context.Context, email string) (repository.VerificationToken, error) {
	tok, ok := f.tokens[email]
	if !ok {
		return repository.VerificationToken{}, sql.ErrNoRows
	}
	return tok, nil
}

// CreateVerificationToken mirrors the SQL upsert's hourly send window.
func (f *fakeAuthRepo) CreateVerificationToken(_ context.Context, arg repository.CreateVerificationTokenParams) (repository.VerificationToken, error) {
	if f.tokens == nil {
		f.tokens = make(map[string]repository.VerificationToken)
	}
	tok, ok := f.tokens[arg.Email]
	if !ok || !tok.SendWindowStartedAt.After(time.Now().Add(-time.Hour)) {
		tok.SendCount, tok.SendWindowStartedAt = 1, time.Now()
	} else {
		tok.SendCount++
	}
	tok.Email, tok.Code, tok.ExpiresAt, tok.Attempts = arg.Email, arg.Code, arg.ExpiresAt, 0
	f.tokens[arg.Email] = tok
	return tok, nil
}

// RecordFailedLogin mirrors the SQL lockout update.
func (f *fakeAuthRepo) RecordFailedLogin(_ context.Context, arg repository.RecordFailedLoginParams) (sql.NullTime, error) {
	u := f.usersByID[arg.ID]
	if u.FailedLoginAttempts+1 >= arg.MaxAttempts {
		u.FailedLoginAttempts = 0
		u.LoginLockedUntil = sql.NullTime{Time: arg.LockUntil, Valid: true}
	} else {
		u.FailedLoginAttempts++
	}
	f.seed(u)
	return u.LoginLockedUntil, nil
}

// ResetFailedLogins mirrors the SQL: it refuses while the account is locked.
func (f *fakeAuthRepo) ResetFailedLogins(_ context.Context, id uuid.UUID) (int64, error) {
	u := f.usersByID[id]
	if u.LoginLockedUntil.Valid && u.LoginLockedUntil.Time.After(time.Now()) {
		return 0, nil
	}
	u.FailedLoginAttempts, u.LoginLockedUntil = 0, sql.NullTime{}
	f.seed(u)
	return 1, nil
}

// lockOnRead simulates a concurrent request locking the account right after this one read it.
type lockOnRead struct{ *fakeAuthRepo }

func (r lockOnRead) GetUserByEmail(ctx context.Context, email sql.NullString) (repository.User, error) {
	u, err := r.fakeAuthRepo.GetUserByEmail(ctx, email)
	if err == nil {
		locked := u
		locked.LoginLockedUntil = sql.NullTime{Time: time.Now().Add(time.Hour), Valid: true}
		r.seed(locked)
	}
	return u, err
}

func (f *fakeAuthRepo) CreateRefreshToken(_ context.Context, arg repository.CreateRefreshTokenParams) error {
	if f.createRTErr != nil {
		return f.createRTErr
	}
	if f.refreshTokens == nil {
		f.refreshTokens = make(map[uuid.UUID]fakeRefreshToken)
	}
	f.refreshTokens[arg.ID] = fakeRefreshToken{userID: arg.UserID}
	return nil
}

// UseRefreshToken mirrors the SQL: the first use is recorded and kept.
func (f *fakeAuthRepo) UseRefreshToken(_ context.Context, arg repository.UseRefreshTokenParams) (bool, error) {
	rt, ok := f.refreshTokens[arg.ID]
	if !ok || rt.userID != arg.UserID {
		return false, sql.ErrNoRows
	}
	if rt.usedAt.IsZero() {
		rt.usedAt = time.Now()
		f.refreshTokens[arg.ID] = rt
	}
	return !rt.usedAt.Before(time.Now().Add(-time.Duration(arg.GraceSeconds) * time.Second)), nil
}

func (f *fakeAuthRepo) IncrementUserTokenVersion(_ context.Context, id uuid.UUID) error {
	u, ok := f.usersByID[id]
	if !ok {
		return sql.ErrNoRows
	}
	u.TokenVersion++
	f.seed(u)
	return nil
}

func (f *fakeAuthRepo) GetUserByEmail(_ context.Context, email sql.NullString) (repository.User, error) {
	if !email.Valid {
		return repository.User{}, sql.ErrNoRows
	}
	u, ok := f.usersByEmail[email.String]
	if !ok {
		return repository.User{}, sql.ErrNoRows
	}
	return u, nil
}

func (f *fakeAuthRepo) GetUserByGoogleID(_ context.Context, googleID sql.NullString) (repository.User, error) {
	if !googleID.Valid {
		return repository.User{}, sql.ErrNoRows
	}
	u, ok := f.usersByGoogleID[googleID.String]
	if !ok {
		return repository.User{}, sql.ErrNoRows
	}
	return u, nil
}

func (f *fakeAuthRepo) GetUserByXID(_ context.Context, xID sql.NullString) (repository.User, error) {
	if !xID.Valid {
		return repository.User{}, sql.ErrNoRows
	}
	u, ok := f.usersByXID[xID.String]
	if !ok {
		return repository.User{}, sql.ErrNoRows
	}
	return u, nil
}

func (f *fakeAuthRepo) CheckNicknameExists(_ context.Context, displayName string) (bool, error) {
	return f.nicknames[displayName], nil
}

func (f *fakeAuthRepo) CreateUser(_ context.Context, arg repository.CreateUserParams) (repository.User, error) {
	f.createAttempts++
	if f.forceCreateErr != nil {
		return repository.User{}, f.forceCreateErr
	}
	if f.failNextCreate {
		f.failNextCreate = false
		return repository.User{}, &pq.Error{Code: "23505", Constraint: "users_display_name_key"}
	}
	if f.nicknames[arg.DisplayName] {
		return repository.User{}, &pq.Error{Code: "23505", Constraint: "users_display_name_key"}
	}
	if arg.Email.Valid {
		if _, exists := f.usersByEmail[arg.Email.String]; exists {
			return repository.User{}, &pq.Error{Code: "23505", Constraint: "users_email_key"}
		}
	}
	if arg.XID.Valid {
		if _, exists := f.usersByXID[arg.XID.String]; exists {
			return repository.User{}, &pq.Error{Code: "23505", Constraint: "users_x_id_key"}
		}
	}

	u := repository.User{
		ID:              uuid.New(),
		Email:           arg.Email,
		DisplayName:     arg.DisplayName,
		PasswordHash:    arg.PasswordHash,
		GoogleID:        arg.GoogleID,
		XID:             arg.XID,
		XUsername:       arg.XUsername,
		IsEmailVerified: arg.IsEmailVerified,
		Role:            "USER",
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	}
	f.seed(u)
	return u, nil
}

func (f *fakeAuthRepo) UpdateUserGoogleID(_ context.Context, arg repository.UpdateUserGoogleIDParams) error {
	u, ok := f.usersByID[arg.ID]
	if !ok {
		return sql.ErrNoRows
	}
	if u.GoogleID.Valid {
		delete(f.usersByGoogleID, u.GoogleID.String)
	}
	u.GoogleID = arg.GoogleID
	f.seed(u)
	return nil
}

func (f *fakeAuthRepo) UpdateUserXAccount(_ context.Context, arg repository.UpdateUserXAccountParams) error {
	u, ok := f.usersByID[arg.ID]
	if !ok {
		return sql.ErrNoRows
	}
	if arg.XID.Valid {
		if other, exists := f.usersByXID[arg.XID.String]; exists && other.ID != arg.ID {
			return &pq.Error{Code: "23505", Constraint: "users_x_id_key"}
		}
	}
	if u.XID.Valid {
		delete(f.usersByXID, u.XID.String)
	}
	u.XID = arg.XID
	u.XUsername = arg.XUsername
	f.seed(u)
	return nil
}

type fakeUserRepo struct {
	userRepository
	users   map[uuid.UUID]repository.User
	deleted map[uuid.UUID]bool
	dropped []string
}

func newFakeUserRepo(users ...repository.User) *fakeUserRepo {
	r := &fakeUserRepo{
		users:   make(map[uuid.UUID]repository.User),
		deleted: make(map[uuid.UUID]bool),
	}
	for _, u := range users {
		r.users[u.ID] = u
	}
	return r
}

func (f *fakeUserRepo) GetUserByID(_ context.Context, id uuid.UUID) (repository.User, error) {
	u, ok := f.users[id]
	if !ok {
		return repository.User{}, sql.ErrNoRows
	}
	return u, nil
}

func (f *fakeUserRepo) DeleteVerificationToken(_ context.Context, email string) error {
	f.dropped = append(f.dropped, email)
	return nil
}

func (f *fakeUserRepo) DeleteUser(_ context.Context, id uuid.UUID) error {
	if _, ok := f.users[id]; !ok {
		return sql.ErrNoRows
	}
	delete(f.users, id)
	f.deleted[id] = true
	return nil
}

func (f *fakeUserRepo) UpdateUserPassword(_ context.Context, arg repository.UpdateUserPasswordParams) error {
	u, ok := f.users[arg.ID]
	if !ok {
		return sql.ErrNoRows
	}
	u.PasswordHash = arg.PasswordHash
	u.TokenVersion++
	f.users[arg.ID] = u
	return nil
}

type fakeXOAuthProvider struct {
	configured    bool
	exchangeFn    func(code, verifier string) (string, error)
	fetchUserFn   func(token string) (*auth.XUser, error)
	lastChallenge string
}

func (f *fakeXOAuthProvider) IsConfigured() bool { return f.configured }

func (f *fakeXOAuthProvider) BuildAuthorizeURL(state, codeChallenge string) (string, error) {
	f.lastChallenge = codeChallenge
	u, _ := url.Parse("https://x.com/i/oauth2/authorize")
	q := u.Query()
	q.Set("state", state)
	q.Set("code_challenge", codeChallenge)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (f *fakeXOAuthProvider) ExchangeCode(_ context.Context, code, verifier string) (string, error) {
	if f.exchangeFn != nil {
		return f.exchangeFn(code, verifier)
	}
	return "x-access-" + code + ":" + verifier, nil
}

func (f *fakeXOAuthProvider) FetchUser(_ context.Context, token string) (*auth.XUser, error) {
	if f.fetchUserFn != nil {
		return f.fetchUserFn(token)
	}
	return &auth.XUser{ID: "x-user-1", Name: "Eventer", Username: "eventer_jp"}, nil
}

func extractStateFromAuthorizeURL(t *testing.T, rawURL string) string {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("failed to parse authorize URL: %v", err)
	}
	state := parsed.Query().Get("state")
	if state == "" {
		t.Fatal("missing state query param in authorize URL")
	}
	return state
}

func TestCompleteXLogin_NewUserWithoutEmailAndNicknameCollision(t *testing.T) {
	repo := newFakeAuthRepo()
	repo.seed(repository.User{
		ID:          uuid.New(),
		DisplayName: "eventer_jp",
		Email:       sql.NullString{String: "other@example.com", Valid: true},
	})
	repo.failNextCreate = true // force a race-condition 23505 retry too

	store := auth.NewInMemoryOAuthStateStore()
	xClient := &fakeXOAuthProvider{
		configured: true,
		fetchUserFn: func(_ string) (*auth.XUser, error) {
			return &auth.XUser{
				ID:       "999001",
				Name:     "Eventer JP",
				Username: "eventer_jp",
			}, nil
		},
	}
	svc := NewAuthServiceWithXOAuth(repo, mailer.NewFromEnv(), xClient, store)

	authURL, err := svc.StartXOAuth(context.Background(), auth.ModeLogin, nil)
	if err != nil {
		t.Fatalf("StartXOAuth failed: %v", err)
	}
	state := extractStateFromAuthorizeURL(t, authURL)

	tokens, err := svc.CompleteXLogin(context.Background(), "auth-code-1", state)
	if err != nil {
		t.Fatalf("CompleteXLogin failed: %v", err)
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Fatal("expected JWT access and refresh tokens")
	}
	if repo.createAttempts != 2 {
		t.Fatalf("expected 2 create attempts after 23505 retry, got %d", repo.createAttempts)
	}

	created, err := repo.GetUserByXID(context.Background(), sql.NullString{String: "999001", Valid: true})
	if err != nil {
		t.Fatalf("expected created user in repo: %v", err)
	}
	if created.Email.Valid {
		t.Fatalf("expected email to be NULL when X returns no email, got %q", created.Email.String)
	}
	if created.IsEmailVerified {
		t.Fatal("expected is_email_verified=false when no email was provided")
	}
	if !strings.HasPrefix(created.DisplayName, "eventer_jp_") {
		t.Fatalf("expected collision suffix on display name, got %q", created.DisplayName)
	}
	if n := utf8.RuneCountInString(created.DisplayName); n < 2 || n > 30 {
		t.Fatalf("expected display name rune count in [2,30], got %d (%q)", n, created.DisplayName)
	}
	if !created.XUsername.Valid || created.XUsername.String != "eventer_jp" {
		t.Fatalf("expected x_username=eventer_jp, got %+v", created.XUsername)
	}

	// Replaying the same state/code must fail because state is single-use.
	if _, err := svc.CompleteXLogin(context.Background(), "auth-code-1", state); !errors.Is(err, ErrOAuthStateInvalid) {
		t.Fatalf("expected ErrOAuthStateInvalid on replay, got %v", err)
	}
}

func TestCompleteXLogin_ReturningSyncAndSecurityChecks(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAuthRepo()
	returningID := uuid.New()
	repo.seed(repository.User{
		ID:          returningID,
		DisplayName: "old_nick",
		XID:         sql.NullString{String: "x-ret-1", Valid: true},
		XUsername:   sql.NullString{String: "old_handle", Valid: true},
	})
	bannedID := uuid.New()
	repo.seed(repository.User{
		ID:          bannedID,
		DisplayName: "banned_user",
		XID:         sql.NullString{String: "x-banned", Valid: true},
		IsBanned:    true,
	})
	repo.seed(repository.User{
		ID:              uuid.New(),
		DisplayName:     "existing_email_user",
		Email:           sql.NullString{String: "taken@example.com", Valid: true},
		IsEmailVerified: true,
	})

	store := auth.NewInMemoryOAuthStateStore()
	nextUser := &auth.XUser{ID: "x-ret-1", Username: "new_handle"}
	xClient := &fakeXOAuthProvider{
		configured:  true,
		fetchUserFn: func(_ string) (*auth.XUser, error) { return nextUser, nil },
	}
	svc := NewAuthServiceWithXOAuth(repo, mailer.NewFromEnv(), xClient, store)

	// 1. Returning user syncs updated x_username
	u1, _ := svc.StartXOAuth(ctx, auth.ModeLogin, nil)
	if _, err := svc.CompleteXLogin(ctx, "c1", extractStateFromAuthorizeURL(t, u1)); err != nil {
		t.Fatalf("returning login failed: %v", err)
	}
	updated, _ := repo.GetUserByID(ctx, returningID)
	if !updated.XUsername.Valid || updated.XUsername.String != "new_handle" {
		t.Fatalf("expected x_username synced to new_handle, got %+v", updated.XUsername)
	}

	// 2. Banned users may log in like with email login; writes are rejected per action (403).
	nextUser = &auth.XUser{ID: "x-banned", Username: "banned_handle"}
	u2, _ := svc.StartXOAuth(ctx, auth.ModeLogin, nil)
	if _, err := svc.CompleteXLogin(ctx, "c2", extractStateFromAuthorizeURL(t, u2)); err != nil {
		t.Fatalf("banned user login = %v, want success", err)
	}

	// 3. Confirmed email colliding with existing account returns ErrEmailConflict
	nextUser = &auth.XUser{ID: "x-fresh", Username: "fresh_handle", ConfirmedEmail: "TAKEN@example.com"}
	u3, _ := svc.StartXOAuth(ctx, auth.ModeLogin, nil)
	if _, err := svc.CompleteXLogin(ctx, "c3", extractStateFromAuthorizeURL(t, u3)); !errors.Is(err, ErrEmailConflict) {
		t.Fatalf("expected ErrEmailConflict, got %v", err)
	}
}

func TestLinkAndUnlinkXAccount(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAuthRepo()

	userA := uuid.New()
	repo.seed(repository.User{
		ID:              userA,
		DisplayName:     "userA",
		Email:           sql.NullString{String: "a@example.com", Valid: true},
		PasswordHash:    sql.NullString{String: "hashed", Valid: true},
		IsEmailVerified: true,
	})
	userB := uuid.New()
	repo.seed(repository.User{
		ID:          userB,
		DisplayName: "userB",
		XID:         sql.NullString{String: "x-other", Valid: true},
		XUsername:   sql.NullString{String: "other_x", Valid: true},
	})
	userXOnly := uuid.New()
	repo.seed(repository.User{
		ID:          userXOnly,
		DisplayName: "xonly",
		XID:         sql.NullString{String: "x-only-id", Valid: true},
		XUsername:   sql.NullString{String: "x_only_handle", Valid: true},
	})

	store := auth.NewInMemoryOAuthStateStore()
	xUserToReturn := &auth.XUser{ID: "x-other", Username: "other_x"}
	xClient := &fakeXOAuthProvider{
		configured:  true,
		fetchUserFn: func(_ string) (*auth.XUser, error) { return xUserToReturn, nil },
	}
	svc := NewAuthServiceWithXOAuth(repo, mailer.NewFromEnv(), xClient, store)

	// CSRF test: state created for userA cannot be consumed by userB
	linkURLForA, err := svc.StartXOAuth(ctx, auth.ModeLink, &userA)
	if err != nil {
		t.Fatalf("StartXOAuth failed: %v", err)
	}
	stateA := extractStateFromAuthorizeURL(t, linkURLForA)
	if err := svc.LinkXAccount(ctx, userXOnly, "c", stateA); !errors.Is(err, ErrOAuthStateInvalid) {
		t.Fatalf("expected ErrOAuthStateInvalid for mismatched user_id, got %v", err)
	}

	// Conflict test: X account already linked to userB returns ErrXAccountConflict
	linkURLForA2, _ := svc.StartXOAuth(ctx, auth.ModeLink, &userA)
	if err := svc.LinkXAccount(ctx, userA, "c", extractStateFromAuthorizeURL(t, linkURLForA2)); !errors.Is(err, ErrXAccountConflict) {
		t.Fatalf("expected ErrXAccountConflict, got %v", err)
	}

	// Successful link for userA
	xUserToReturn = &auth.XUser{ID: "x-new-for-a", Username: "a_handle"}
	linkURLForA3, _ := svc.StartXOAuth(ctx, auth.ModeLink, &userA)
	if err := svc.LinkXAccount(ctx, userA, "c", extractStateFromAuthorizeURL(t, linkURLForA3)); err != nil {
		t.Fatalf("LinkXAccount failed: %v", err)
	}
	gotA, _ := repo.GetUserByID(ctx, userA)
	if !gotA.XID.Valid || gotA.XID.String != "x-new-for-a" || !gotA.XUsername.Valid || gotA.XUsername.String != "a_handle" {
		t.Fatalf("unexpected linked user state: %+v", gotA)
	}

	// X-only user cannot unlink their last login method
	if err := svc.UnlinkXAccount(ctx, userXOnly); !errors.Is(err, ErrCannotUnlinkLastAuth) {
		t.Fatalf("expected ErrCannotUnlinkLastAuth for X-only user, got %v", err)
	}

	// UserA has verified email + password, so unlinking X succeeds and clears both x_id and x_username
	if err := svc.UnlinkXAccount(ctx, userA); err != nil {
		t.Fatalf("UnlinkXAccount failed for userA: %v", err)
	}
	gotA, _ = repo.GetUserByID(ctx, userA)
	if gotA.XID.Valid || gotA.XUsername.Valid {
		t.Fatalf("expected X fields cleared on unlink, got x_id=%+v x_username=%+v", gotA.XID, gotA.XUsername)
	}

	// Unlinking Google when user only has Google must also fail with ErrCannotUnlinkLastAuth
	userGoogleOnly := uuid.New()
	repo.seed(repository.User{
		ID:              userGoogleOnly,
		DisplayName:     "gonly",
		Email:           sql.NullString{String: "g@example.com", Valid: true},
		GoogleID:        sql.NullString{String: "g-1", Valid: true},
		IsEmailVerified: true,
	})
	if err := svc.UnlinkGoogleAccount(ctx, userGoogleOnly); !errors.Is(err, ErrCannotUnlinkLastAuth) {
		t.Fatalf("expected ErrCannotUnlinkLastAuth for Google-only user, got %v", err)
	}
}

func TestCompleteXReauth_AndDeleteAccount_AndPasswordGuard(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAuthRepo()

	userXOnlyID := uuid.New()
	userXOnly := repository.User{
		ID:          userXOnlyID,
		DisplayName: "x_deleter",
		XID:         sql.NullString{String: "x-del-1", Valid: true},
		XUsername:   sql.NullString{String: "x_del", Valid: true},
	}
	repo.seed(userXOnly)

	pwHash, _ := bcrypt.GenerateFromPassword([]byte("Pass1234"), bcrypt.MinCost)
	userWithPwID := uuid.New()
	userWithPw := repository.User{
		ID:              userWithPwID,
		DisplayName:     "pw_user",
		Email:           sql.NullString{String: "pw@example.com", Valid: true},
		PasswordHash:    sql.NullString{String: string(pwHash), Valid: true},
		IsEmailVerified: true,
	}
	repo.seed(userWithPw)

	store := auth.NewInMemoryOAuthStateStore()
	xUser := &auth.XUser{ID: "x-wrong", Username: "wrong"}
	xClient := &fakeXOAuthProvider{
		configured:  true,
		fetchUserFn: func(_ string) (*auth.XUser, error) { return xUser, nil },
	}
	authSvc := NewAuthServiceWithXOAuth(repo, mailer.NewFromEnv(), xClient, store)

	// Reauth with wrong X account returns ErrXAccountMismatch
	reauthURL, err := authSvc.StartXOAuth(ctx, auth.ModeReauth, &userXOnlyID)
	if err != nil {
		t.Fatalf("StartXOAuth reauth failed: %v", err)
	}
	if _, err := authSvc.CompleteXReauth(ctx, userXOnlyID, "c", extractStateFromAuthorizeURL(t, reauthURL)); !errors.Is(err, ErrXAccountMismatch) {
		t.Fatalf("expected ErrXAccountMismatch, got %v", err)
	}

	// Reauth with linked X account succeeds and yields valid x_reauth token
	xUser = &auth.XUser{ID: "x-del-1", Username: "x_del"}
	reauthURL2, _ := authSvc.StartXOAuth(ctx, auth.ModeReauth, &userXOnlyID)
	reauthToken, err := authSvc.CompleteXReauth(ctx, userXOnlyID, "c", extractStateFromAuthorizeURL(t, reauthURL2))
	if err != nil {
		t.Fatalf("CompleteXReauth failed: %v", err)
	}
	verifiedXID, err := authSvc.VerifyXReauthToken(ctx, userXOnlyID, reauthToken)
	if err != nil || verifiedXID != "x-del-1" {
		t.Fatalf("VerifyXReauthToken failed: xid=%q err=%v", verifiedXID, err)
	}
	if _, err := authSvc.VerifyXReauthToken(ctx, userWithPwID, reauthToken); !errors.Is(err, ErrInvalidXReauthToken) {
		t.Fatalf("expected ErrInvalidXReauthToken for different user, got %v", err)
	}

	// Alg=none token must be rejected
	noneToken := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"user_id": userXOnlyID.String(),
		"x_id":    "x-del-1",
		"type":    "x_reauth",
		"exp":     time.Now().Add(time.Minute).Unix(),
	})
	noneStr, _ := noneToken.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := authSvc.VerifyXReauthToken(ctx, userXOnlyID, noneStr); !errors.Is(err, ErrInvalidXReauthToken) {
		t.Fatalf("expected alg=none to be rejected, got %v", err)
	}

	// UserService guards: email-less X user cannot set password or delete without verified X reauth
	userRepo := newFakeUserRepo(userXOnly, userWithPw)
	userSvc := NewUserService(userRepo)

	if err := userSvc.UpdatePassword(ctx, userXOnlyID, "", "Pass1234"); !errors.Is(err, ErrEmailRequiredForPassword) {
		t.Fatalf("expected ErrEmailRequiredForPassword, got %v", err)
	}
	if err := userSvc.DeleteAccount(ctx, userXOnlyID, "", "", ""); !errors.Is(err, ErrReauthRequired) {
		t.Fatalf("expected ErrReauthRequired without reauth, got %v", err)
	}
	if err := userSvc.DeleteAccount(ctx, userXOnlyID, "", "", verifiedXID); err != nil {
		t.Fatalf("DeleteAccount with verified X ID failed: %v", err)
	}
	if !userRepo.deleted[userXOnlyID] {
		t.Fatal("expected userXOnlyID to be deleted")
	}
}

func stubGoogle(t *testing.T, tokenInfoBody string) *int {
	t.Helper()
	return stubGoogleUser(t, tokenInfoBody, `{"sub":"g-1","email":"a@b.com","email_verified":true}`)
}

func stubGoogleUser(t *testing.T, tokenInfoBody, userInfoBody string) *int {
	t.Helper()
	userInfoCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tokeninfo":
			w.Write([]byte(tokenInfoBody))
		case "/userinfo":
			userInfoCalls++
			w.Write([]byte(userInfoBody))
		}
	}))
	t.Cleanup(srv.Close)
	oldT, oldU := googleTokenInfoURL, googleUserInfoURL
	googleTokenInfoURL, googleUserInfoURL = srv.URL+"/tokeninfo", srv.URL+"/userinfo"
	t.Cleanup(func() { googleTokenInfoURL, googleUserInfoURL = oldT, oldU })
	return &userInfoCalls
}

func TestVerifyGoogleAccessTokenAudience(t *testing.T) {
	cases := []struct {
		name, env, clientID, body string
		wantErr                   error
		wantUserInfo              int
	}{
		{"match aud", "production", "my-id", `{"aud":"my-id"}`, nil, 1},
		{"match azp", "production", "my-id", `{"aud":"x","azp":"my-id"}`, nil, 1},
		{"mismatch", "production", "my-id", `{"aud":"attacker","azp":"attacker"}`, ErrGoogleAudienceMismatch, 0},
		{"unset non-local fails closed", "production", "", `{"aud":"my-id"}`, ErrGoogleOAuthNotConfigured, 0},
		{"unset local skips", "local", "", `{"aud":"attacker"}`, nil, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ENV", tc.env)
			t.Setenv("GOOGLE_CLIENT_ID", tc.clientID)
			t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "")
			calls := stubGoogle(t, tc.body)
			s := &AuthService{}
			_, _, err := s.VerifyGoogleAccessToken(context.Background(), "tok")
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if *calls != tc.wantUserInfo {
				t.Fatalf("userinfo calls = %d, want %d", *calls, tc.wantUserInfo)
			}
		})
	}
}

func TestGoogleTokenVerification_FailureModes(t *testing.T) {
	t.Setenv("ENV", "production")
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "")

	t.Run("id token path fails closed when unset", func(t *testing.T) {
		t.Setenv("GOOGLE_CLIENT_ID", "")
		_, _, err := (&AuthService{}).VerifyGoogleIDToken(context.Background(), "tok")
		if !errors.Is(err, ErrGoogleOAuthNotConfigured) {
			t.Fatalf("err = %v, want ErrGoogleOAuthNotConfigured", err)
		}
	})

	t.Run("login surfaces sentinel errors instead of generic invalid token", func(t *testing.T) {
		t.Setenv("GOOGLE_CLIENT_ID", "my-id")
		stubGoogle(t, `{"aud":"attacker"}`)
		_, err := (&AuthService{}).GoogleLogin(context.Background(), "tok", true)
		if !errors.Is(err, ErrGoogleAudienceMismatch) {
			t.Fatalf("GoogleLogin err = %v, want ErrGoogleAudienceMismatch", err)
		}
		err = (&AuthService{}).LinkGoogleAccount(context.Background(), uuid.New(), "tok", true)
		if !errors.Is(err, ErrGoogleAudienceMismatch) {
			t.Fatalf("LinkGoogleAccount err = %v, want ErrGoogleAudienceMismatch", err)
		}
	})

	t.Run("token is sent in POST form body, not URL", func(t *testing.T) {
		t.Setenv("GOOGLE_CLIENT_ID", "my-id")
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.RawQuery != "" {
				t.Errorf("method=%s query=%q, want POST with empty query", r.Method, r.URL.RawQuery)
			}
			_ = r.ParseForm()
			if r.PostForm.Get("access_token") != "secret-tok" {
				t.Errorf("access_token form value missing")
			}
			w.Write([]byte(`{"aud":"my-id"}`))
		}))
		defer srv.Close()
		old := googleTokenInfoURL
		googleTokenInfoURL = srv.URL
		defer func() { googleTokenInfoURL = old }()
		if err := verifyGoogleAccessTokenAudience(context.Background(), "secret-tok"); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("network failure maps to upstream error", func(t *testing.T) {
		t.Setenv("GOOGLE_CLIENT_ID", "my-id")
		srv := httptest.NewServer(http.NotFoundHandler())
		old := googleTokenInfoURL
		googleTokenInfoURL = srv.URL
		srv.Close()
		defer func() { googleTokenInfoURL = old }()
		err := verifyGoogleAccessTokenAudience(context.Background(), "tok")
		if !errors.Is(err, ErrGoogleUpstream) {
			t.Fatalf("err = %v, want ErrGoogleUpstream", err)
		}
	})
}

func TestGoogleLogin_NewUserNicknameDoesNotExposeEmail(t *testing.T) {
	t.Setenv("ENV", "production")
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "")
	t.Setenv("GOOGLE_CLIENT_ID", "my-id")
	stubGoogle(t, `{"aud":"my-id"}`)

	repo := newFakeAuthRepo()
	repo.seed(repository.User{ID: uuid.New(), DisplayName: "user"})
	repo.failNextCreate = true // a nickname race must retry, not fail the signup
	svc := NewAuthServiceWithXOAuth(repo, mailer.NewFromEnv(), nil, nil)

	if _, err := svc.GoogleLogin(context.Background(), "tok", true); err != nil {
		t.Fatalf("GoogleLogin failed: %v", err)
	}
	created, err := repo.GetUserByGoogleID(context.Background(), sql.NullString{String: "g-1", Valid: true})
	if err != nil {
		t.Fatalf("expected created user: %v", err)
	}
	if strings.Contains(created.DisplayName, "a@b.com") || strings.Contains(created.DisplayName, "@") {
		t.Fatalf("display name exposes email: %q", created.DisplayName)
	}
	if !strings.HasPrefix(created.DisplayName, "user_") {
		t.Fatalf("expected generated user_ nickname, got %q", created.DisplayName)
	}
	if created.Email.String != "a@b.com" {
		t.Fatalf("email = %q, want a@b.com", created.Email.String)
	}
}

func TestRefreshTokenRevocation(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAuthRepo()
	user := repository.User{ID: uuid.New(), DisplayName: "rt_user"}
	repo.seed(user)
	svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), nil, nil)

	tokens, err := svc.IssueTokens(ctx, user.ID)
	if err != nil {
		t.Fatalf("IssueTokens failed: %v", err)
	}
	if _, err := svc.Refresh(ctx, tokens.RefreshToken); err != nil {
		t.Fatalf("Refresh with current token failed: %v", err)
	}

	t.Run("legacy token without version stays valid at version 0", func(t *testing.T) {
		legacy, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"user_id": user.ID.String(),
			"type":    "refresh",
			"exp":     time.Now().Add(time.Hour).Unix(),
		}).SignedString(GetJWTSecret())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Refresh(ctx, legacy); err != nil {
			t.Fatalf("legacy Refresh failed: %v", err)
		}
	})

	t.Run("logout revokes the token and ignores revoked ones", func(t *testing.T) {
		if err := svc.Logout(ctx, tokens.RefreshToken); err != nil {
			t.Fatalf("Logout failed: %v", err)
		}
		if _, err := svc.Refresh(ctx, tokens.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("Refresh after logout = %v, want ErrInvalidRefreshToken", err)
		}
		// A revoked token must not be able to bump the version again.
		if err := svc.Logout(ctx, tokens.RefreshToken); err != nil {
			t.Fatalf("Logout with revoked token = %v, want nil", err)
		}
		if got := repo.usersByID[user.ID].TokenVersion; got != 1 {
			t.Fatalf("token version = %d, want 1", got)
		}
	})

	t.Run("fresh tokens carry the new version", func(t *testing.T) {
		fresh, err := svc.IssueTokens(ctx, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Refresh(ctx, fresh.RefreshToken); err != nil {
			t.Fatalf("Refresh with reissued token failed: %v", err)
		}
	})

	t.Run("deleted user cannot refresh", func(t *testing.T) {
		fresh, err := svc.IssueTokens(ctx, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		delete(repo.usersByID, user.ID)
		if _, err := svc.Refresh(ctx, fresh.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("Refresh for deleted user = %v, want ErrInvalidRefreshToken", err)
		}
	})
}

func TestRefreshTokenRotation(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAuthRepo()
	user := repository.User{ID: uuid.New(), DisplayName: "rotation_user"}
	repo.seed(user)
	svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), nil, nil)

	jtiOf := func(t *testing.T, token string) uuid.UUID {
		t.Helper()
		claims, err := ParseJWT(token)
		if err != nil {
			t.Fatal(err)
		}
		jti, err := uuid.Parse(claims["jti"].(string))
		if err != nil {
			t.Fatal(err)
		}
		return jti
	}

	first, err := svc.IssueTokens(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := svc.Refresh(ctx, first.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}
	if rotated.RefreshToken == first.RefreshToken || jtiOf(t, rotated.RefreshToken) == jtiOf(t, first.RefreshToken) {
		t.Fatal("Refresh must issue a new refresh token")
	}

	t.Run("concurrent reuse within the grace window is accepted", func(t *testing.T) {
		if _, err := svc.Refresh(ctx, first.RefreshToken); err != nil {
			t.Fatalf("second Refresh within grace = %v, want nil", err)
		}
	})

	t.Run("unknown jti is rejected", func(t *testing.T) {
		delete(repo.refreshTokens, jtiOf(t, rotated.RefreshToken))
		if _, err := svc.Refresh(ctx, rotated.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("Refresh with unknown jti = %v, want ErrInvalidRefreshToken", err)
		}
	})

	t.Run("a failed refresh leaves the old token unused", func(t *testing.T) {
		current, err := svc.IssueTokens(ctx, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		repo.createRTErr = errors.New("db down")
		if _, err := svc.Refresh(ctx, current.RefreshToken); err == nil || errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("Refresh with failing insert = %v, want a transient error", err)
		}
		repo.createRTErr = nil
		if used := repo.refreshTokens[jtiOf(t, current.RefreshToken)].usedAt; !used.IsZero() {
			t.Fatalf("old token marked used at %v despite the failed refresh", used)
		}

		// Well past the grace window, the retry must still succeed rather than look replayed.
		before := repo.usersByID[user.ID].TokenVersion
		if _, err := svc.Refresh(ctx, current.RefreshToken); err != nil {
			t.Fatalf("retry after failed refresh = %v, want nil", err)
		}
		if got := repo.usersByID[user.ID].TokenVersion; got != before {
			t.Fatalf("token version = %d, want %d (no revocation)", got, before)
		}
	})

	t.Run("reuse after the grace window revokes every session", func(t *testing.T) {
		current, err := svc.IssueTokens(ctx, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		other, err := svc.IssueTokens(ctx, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Refresh(ctx, current.RefreshToken); err != nil {
			t.Fatal(err)
		}
		jti := jtiOf(t, current.RefreshToken)
		rt := repo.refreshTokens[jti]
		rt.usedAt = time.Now().Add(-time.Minute)
		repo.refreshTokens[jti] = rt

		before := repo.usersByID[user.ID].TokenVersion
		if _, err := svc.Refresh(ctx, current.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("replayed Refresh = %v, want ErrInvalidRefreshToken", err)
		}
		if got := repo.usersByID[user.ID].TokenVersion; got != before+1 {
			t.Fatalf("token version = %d, want %d", got, before+1)
		}
		if _, err := svc.Refresh(ctx, other.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("other session Refresh after reuse = %v, want ErrInvalidRefreshToken", err)
		}
	})
}

func TestParseJWTRejectsUnsafeTokens(t *testing.T) {
	t.Setenv("JWT_SECRET", "parse-jwt-secret")
	sign := func(method jwt.SigningMethod, claims jwt.MapClaims) string {
		s, err := jwt.NewWithClaims(method, claims).SignedString(GetJWTSecret())
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if _, err := ParseJWT(sign(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": "u", "exp": time.Now().Add(time.Minute).Unix()})); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if _, err := ParseJWT(sign(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": "u"})); err == nil {
		t.Fatal("token without exp must be rejected")
	}
	if _, err := ParseJWT(sign(jwt.SigningMethodHS512, jwt.MapClaims{"user_id": "u", "exp": time.Now().Add(time.Minute).Unix()})); err == nil {
		t.Fatal("non-HS256 token must be rejected")
	}
	if _, err := ParseJWT(sign(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": "u", "exp": time.Now().Add(-time.Minute).Unix()})); err == nil {
		t.Fatal("expired token must be rejected")
	}
}

func TestCheckJWTSecret(t *testing.T) {
	cases := []struct {
		name, env, lambda, secret string
		wantErr                   bool
	}{
		{"prod without secret fails closed", "prod", "fn", "", true},
		{"lambda with ENV unset fails closed", "", "fn", "", true},
		{"prod with secret", "prod", "fn", "s3cret", false},
		{"local fallback allowed", "local", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ENV", tc.env)
			t.Setenv("AWS_LAMBDA_FUNCTION_NAME", tc.lambda)
			t.Setenv("JWT_SECRET", tc.secret)
			if err := CheckJWTSecret(); (err != nil) != tc.wantErr {
				t.Fatalf("CheckJWTSecret() = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestGoogleLogin_EmailCollisions(t *testing.T) {
	t.Setenv("ENV", "production")
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "")
	t.Setenv("GOOGLE_CLIENT_ID", "my-id")
	ctx := context.Background()

	t.Run("claims an unverified email signup squatting the address", func(t *testing.T) {
		stubGoogle(t, `{"aud":"my-id"}`)
		repo := newFakeAuthRepo()
		pendingID := uuid.New()
		repo.seed(repository.User{
			ID:           pendingID,
			DisplayName:  "squatter",
			Email:        sql.NullString{String: "a@b.com", Valid: true},
			PasswordHash: sql.NullString{String: "attacker-hash", Valid: true},
		})
		svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), nil, nil)

		if _, err := svc.GoogleLogin(ctx, "tok", true); err != nil {
			t.Fatalf("GoogleLogin = %v, want claim of pending signup", err)
		}
		u := repo.usersByID[pendingID]
		if u.GoogleID.String != "g-1" || !u.IsEmailVerified || u.PasswordHash.Valid {
			t.Fatalf("pending account not claimed safely: %+v", u)
		}
		if !strings.HasPrefix(u.DisplayName, "user_") {
			t.Fatalf("squatter's nickname must be replaced, got %q", u.DisplayName)
		}
		if len(repo.deletedTokens) != 1 || repo.deletedTokens[0] != "a@b.com" {
			t.Fatalf("expected the squatter's verification code to be deleted, got %v", repo.deletedTokens)
		}
	})

	t.Run("verified email account is a conflict, not a takeover", func(t *testing.T) {
		stubGoogle(t, `{"aud":"my-id"}`)
		repo := newFakeAuthRepo()
		repo.seed(repository.User{
			ID:              uuid.New(),
			DisplayName:     "owner",
			Email:           sql.NullString{String: "a@b.com", Valid: true},
			PasswordHash:    sql.NullString{String: "hash", Valid: true},
			IsEmailVerified: true,
		})
		svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), nil, nil)
		if _, err := svc.GoogleLogin(ctx, "tok", true); !errors.Is(err, ErrGoogleEmailAlreadyRegistered) {
			t.Fatalf("GoogleLogin = %v, want ErrGoogleEmailAlreadyRegistered", err)
		}
	})

	t.Run("unverified Google email cannot sign up", func(t *testing.T) {
		stubGoogleUser(t, `{"aud":"my-id"}`, `{"sub":"g-2","email":"c@d.com","email_verified":false}`)
		repo := newFakeAuthRepo()
		svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), nil, nil)
		if _, err := svc.GoogleLogin(ctx, "tok", true); !errors.Is(err, ErrGoogleEmailNotVerified) {
			t.Fatalf("GoogleLogin = %v, want ErrGoogleEmailNotVerified", err)
		}
		if repo.createAttempts != 0 {
			t.Fatal("must not create an account for an unverified Google email")
		}
	})
}

func TestCompleteXLogin_ClaimsPendingEmailSignup(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAuthRepo()
	pendingID := uuid.New()
	repo.seed(repository.User{
		ID:           pendingID,
		DisplayName:  "squatter",
		Email:        sql.NullString{String: "owner@example.com", Valid: true},
		PasswordHash: sql.NullString{String: "attacker-hash", Valid: true},
	})
	xClient := &fakeXOAuthProvider{
		configured: true,
		fetchUserFn: func(_ string) (*auth.XUser, error) {
			return &auth.XUser{ID: "x-owner", Username: "owner_x", ConfirmedEmail: "Owner@example.com"}, nil
		},
	}
	svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), xClient, auth.NewInMemoryOAuthStateStore())

	u, _ := svc.StartXOAuth(ctx, auth.ModeLogin, nil)
	if _, err := svc.CompleteXLogin(ctx, "code", extractStateFromAuthorizeURL(t, u)); err != nil {
		t.Fatalf("CompleteXLogin = %v, want claim of pending signup", err)
	}
	claimed := repo.usersByID[pendingID]
	if claimed.XID.String != "x-owner" || claimed.XUsername.String != "owner_x" || !claimed.IsEmailVerified || claimed.PasswordHash.Valid {
		t.Fatalf("pending account not claimed safely: %+v", claimed)
	}
}

func TestLogin_LocksAfterRepeatedFailures(t *testing.T) {
	ctx := context.Background()
	hash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repo := newFakeAuthRepo()
	user := repository.User{
		ID:              uuid.New(),
		DisplayName:     "locker",
		Email:           sql.NullString{String: "lock@example.com", Valid: true},
		PasswordHash:    sql.NullString{String: string(hash), Valid: true},
		IsEmailVerified: true,
	}
	repo.seed(user)
	svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), nil, nil)

	for i := 1; i < maxFailedLogins; i++ {
		if _, err := svc.Login(ctx, "lock@example.com", "wrong"); !errors.Is(err, ErrInvalidLogin) {
			t.Fatalf("failure %d = %v, want ErrInvalidLogin", i, err)
		}
	}
	if _, err := svc.Login(ctx, "lock@example.com", "wrong"); !errors.Is(err, ErrLoginLocked) {
		t.Fatalf("failure %d = %v, want ErrLoginLocked", maxFailedLogins, err)
	}
	// The correct password is not even checked while locked.
	if _, err := svc.Login(ctx, "lock@example.com", "Secret123"); !errors.Is(err, ErrLoginLocked) {
		t.Fatalf("login while locked = %v, want ErrLoginLocked", err)
	}

	locked := repo.usersByID[user.ID]
	locked.LoginLockedUntil.Time = time.Now().Add(-time.Second)
	repo.seed(locked)
	if _, err := svc.Login(ctx, "lock@example.com", "Secret123"); err != nil {
		t.Fatalf("login after lock expiry = %v, want success", err)
	}
	if u := repo.usersByID[user.ID]; u.FailedLoginAttempts != 0 || u.LoginLockedUntil.Valid {
		t.Fatalf("successful login must reset the counter, got %+v", u)
	}
}

func TestResendVerificationCode_HourlySendLimit(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAuthRepo()
	repo.seed(repository.User{
		ID:          uuid.New(),
		DisplayName: "pending",
		Email:       sql.NullString{String: "p@example.com", Valid: true},
	})
	svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), nil, nil)

	// Expire each code so only the hourly limit, not the 60s resend window, applies.
	resend := func() error {
		if tok, ok := repo.tokens["p@example.com"]; ok {
			tok.ExpiresAt = time.Now()
			repo.tokens["p@example.com"] = tok
		}
		return svc.ResendVerificationCode(ctx, "p@example.com", "ko")
	}
	for i := 1; i <= maxCodeSendsPerHour; i++ {
		if err := resend(); err != nil {
			t.Fatalf("send %d = %v, want success", i, err)
		}
	}
	if err := resend(); !errors.Is(err, ErrTooManyCodeRequests) {
		t.Fatalf("send %d = %v, want ErrTooManyCodeRequests", maxCodeSendsPerHour+1, err)
	}

	tok := repo.tokens["p@example.com"]
	tok.SendWindowStartedAt = time.Now().Add(-2 * time.Hour)
	repo.tokens["p@example.com"] = tok
	if err := resend(); err != nil {
		t.Fatalf("send after the window = %v, want success", err)
	}
}

func TestLogin_ConcurrentLockWins(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repo := newFakeAuthRepo()
	user := repository.User{
		ID:              uuid.New(),
		DisplayName:     "racer",
		Email:           sql.NullString{String: "race@example.com", Valid: true},
		PasswordHash:    sql.NullString{String: string(hash), Valid: true},
		IsEmailVerified: true,
	}
	repo.seed(user)
	svc := NewAuthServiceWithXOAuth(lockOnRead{repo}, mailer.NewMockMailer(), nil, nil)

	// The read saw an unlocked account, but a parallel guess locked it before bcrypt finished:
	// a correct guess must not get tokens or lift the lock.
	if _, err := svc.Login(context.Background(), "race@example.com", "Secret123"); !errors.Is(err, ErrLoginLocked) {
		t.Fatalf("Login = %v, want ErrLoginLocked", err)
	}
	if !repo.usersByID[user.ID].LoginLockedUntil.Valid {
		t.Fatal("the concurrent lock must stay in place")
	}
}

func TestSignup_SendLimitCheckedBeforeChangingThePendingAccount(t *testing.T) {
	repo := newFakeAuthRepo()
	pending := repository.User{
		ID:           uuid.New(),
		DisplayName:  "pending_nick",
		Email:        sql.NullString{String: "p@example.com", Valid: true},
		PasswordHash: sql.NullString{String: "old-hash", Valid: true},
	}
	repo.seed(pending)
	repo.tokens = map[string]repository.VerificationToken{"p@example.com": {
		Email: "p@example.com", SendCount: maxCodeSendsPerHour, SendWindowStartedAt: time.Now(),
	}}
	svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), nil, nil)

	if err := svc.Signup(context.Background(), "p@example.com", "new_nick", "NewPass123", "ko"); !errors.Is(err, ErrTooManyCodeRequests) {
		t.Fatalf("Signup = %v, want ErrTooManyCodeRequests", err)
	}
	if u := repo.usersByID[pending.ID]; u.PasswordHash.String != "old-hash" || u.DisplayName != "pending_nick" {
		t.Fatalf("pending account changed despite the limit: %+v", u)
	}
}

func TestEmailsAreCaseInsensitive(t *testing.T) {
	ctx := context.Background()
	hash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("login matches regardless of case and spaces", func(t *testing.T) {
		repo := newFakeAuthRepo()
		repo.seed(repository.User{
			ID:              uuid.New(),
			DisplayName:     "caser",
			Email:           sql.NullString{String: "user@example.com", Valid: true},
			PasswordHash:    sql.NullString{String: string(hash), Valid: true},
			IsEmailVerified: true,
		})
		svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), nil, nil)
		if _, err := svc.Login(ctx, "  User@Example.COM ", "Secret123"); err != nil {
			t.Fatalf("Login = %v, want success", err)
		}
	})

	t.Run("signup stores the normalized email", func(t *testing.T) {
		repo := newFakeAuthRepo()
		svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), nil, nil)
		if err := svc.Signup(ctx, "New@Example.com", "newbie", "Secret123", "ko"); err != nil {
			t.Fatalf("Signup = %v", err)
		}
		if _, ok := repo.usersByEmail["new@example.com"]; !ok {
			t.Fatal("expected the account under new@example.com")
		}
		if _, ok := repo.tokens["new@example.com"]; !ok {
			t.Fatal("expected the verification code under new@example.com")
		}
	})

	t.Run("verification code is checked against the normalized email", func(t *testing.T) {
		repo := newFakeAuthRepo()
		repo.seed(repository.User{
			ID:          uuid.New(),
			DisplayName: "verifier",
			Email:       sql.NullString{String: "user@example.com", Valid: true},
		})
		repo.tokens = map[string]repository.VerificationToken{"user@example.com": {
			Email: "user@example.com", Code: "123456", ExpiresAt: time.Now().Add(time.Minute),
		}}
		svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), nil, nil)
		if _, err := svc.VerifyEmail(ctx, "User@Example.com", "123456"); err != nil {
			t.Fatalf("VerifyEmail = %v, want success", err)
		}
		if !repo.usersByEmail["user@example.com"].IsEmailVerified {
			t.Fatal("expected user@example.com to be verified")
		}
	})

	t.Run("case variants share one hourly send limit", func(t *testing.T) {
		repo := newFakeAuthRepo()
		repo.seed(repository.User{
			ID:          uuid.New(),
			DisplayName: "pending",
			Email:       sql.NullString{String: "user@example.com", Valid: true},
		})
		svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), nil, nil)
		variants := []string{"user@example.com", "User@example.com", "USER@example.com", "uSer@Example.com", "user@EXAMPLE.com", "User@Example.Com"}
		var err error
		for _, email := range variants {
			if tok, ok := repo.tokens["user@example.com"]; ok {
				tok.ExpiresAt = time.Now() // skip the 60s resend window
				repo.tokens["user@example.com"] = tok
			}
			err = svc.ResendVerificationCode(ctx, email, "ko")
		}
		if !errors.Is(err, ErrTooManyCodeRequests) {
			t.Fatalf("send %d via case variants = %v, want ErrTooManyCodeRequests", len(variants), err)
		}
		if len(repo.tokens) != 1 {
			t.Fatalf("expected a single code row, got %d", len(repo.tokens))
		}
	})

	t.Run("google claims a pending signup that differs only by case", func(t *testing.T) {
		t.Setenv("ENV", "production")
		t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "")
		t.Setenv("GOOGLE_CLIENT_ID", "my-id")
		stubGoogleUser(t, `{"aud":"my-id"}`, `{"sub":"g-9","email":"Owner@Example.com","email_verified":true}`)
		repo := newFakeAuthRepo()
		pendingID := uuid.New()
		repo.seed(repository.User{
			ID:           pendingID,
			DisplayName:  "squatter",
			Email:        sql.NullString{String: "owner@example.com", Valid: true},
			PasswordHash: sql.NullString{String: "attacker-hash", Valid: true},
		})
		svc := NewAuthServiceWithXOAuth(repo, mailer.NewMockMailer(), nil, nil)
		if _, err := svc.GoogleLogin(ctx, "tok", true); err != nil {
			t.Fatalf("GoogleLogin = %v", err)
		}
		if u := repo.usersByID[pendingID]; u.GoogleID.String != "g-9" {
			t.Fatalf("expected the pending signup to be claimed, got %+v", u)
		}
	})
}
