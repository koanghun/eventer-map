package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math/big"
	"regexp"
	"time"

	"encoding/json"
	"eventer-map-backend/internal/auth"
	"eventer-map-backend/internal/mailer"
	"eventer-map-backend/internal/repository"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/api/idtoken"
)

const (
	// JWTSecret is the default fallback secret for local development
	JWTSecret  = "super-secret-key-for-development"
	TokenExp   = time.Hour * 1      // 1 hour for access token
	RefreshExp = time.Hour * 24 * 7 // 7 days for refresh token
)

// GetJWTSecret returns the JWT signing secret from environment or local fallback.
// TODO(security): fail closed instead of using a default fallback secret when ENV is not local.
func GetJWTSecret() []byte {
	if secret := os.Getenv("JWT_SECRET"); secret != "" {
		return []byte(secret)
	}
	return []byte(JWTSecret)
}

type authRepository interface {
	CreateUser(ctx context.Context, arg repository.CreateUserParams) (repository.User, error)
	GetUserByEmail(ctx context.Context, email sql.NullString) (repository.User, error)
	GetUserByGoogleID(ctx context.Context, googleID sql.NullString) (repository.User, error)
	GetUserByXID(ctx context.Context, xID sql.NullString) (repository.User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (repository.User, error)
	CheckNicknameExists(ctx context.Context, displayName string) (bool, error)
	UpdateUserEmailVerifiedByEmail(ctx context.Context, arg repository.UpdateUserEmailVerifiedByEmailParams) error
	UpdateUserGoogleID(ctx context.Context, arg repository.UpdateUserGoogleIDParams) error
	UpdateUserXAccount(ctx context.Context, arg repository.UpdateUserXAccountParams) error
	UpdateUnverifiedUserSignup(ctx context.Context, arg repository.UpdateUnverifiedUserSignupParams) (int64, error)
	CreateVerificationToken(ctx context.Context, arg repository.CreateVerificationTokenParams) (repository.VerificationToken, error)
	GetVerificationTokenByEmail(ctx context.Context, email string) (repository.VerificationToken, error)
	IncrementVerificationAttempts(ctx context.Context, email string) (int32, error)
	DeleteVerificationToken(ctx context.Context, email string) error
	IncrementUserTokenVersion(ctx context.Context, id uuid.UUID) error
}

type xOAuthProvider interface {
	IsConfigured() bool
	BuildAuthorizeURL(state, codeChallenge string) (string, error)
	ExchangeCode(ctx context.Context, code, codeVerifier string) (string, error)
	FetchUser(ctx context.Context, accessToken string) (*auth.XUser, error)
}

// AuthService handles authentication logic
type AuthService struct {
	repo       authRepository
	mailer     mailer.Mailer
	xClient    xOAuthProvider
	stateStore auth.OAuthStateStore
}

// NewAuthServiceWithXOAuth initializes AuthService with X OAuth provider and PKCE/state store.
func NewAuthServiceWithXOAuth(repo authRepository, mailer mailer.Mailer, xClient xOAuthProvider, stateStore auth.OAuthStateStore) *AuthService {
	return &AuthService{
		repo:       repo,
		mailer:     mailer,
		xClient:    xClient,
		stateStore: stateStore,
	}
}

var (
	passwordLetterRe = regexp.MustCompile(`[a-zA-Z]`)
	passwordNumberRe = regexp.MustCompile(`[0-9]`)
)

// Custom errors
var (
	ErrUserExists          = errors.New("user already exists")
	ErrNicknameExists      = errors.New("nickname already exists")
	ErrInvalidLogin        = errors.New("invalid email or password")
	ErrInvalidRefreshToken = errors.New("invalid or expired refresh token")
	ErrInvalidPassword     = errors.New("password must be at least 8 characters and contain both letters and numbers")

	ErrEmailNotVerified  = errors.New("email not verified")
	ErrAlreadyVerified   = errors.New("email already verified")
	ErrResendTooSoon     = errors.New("please wait before requesting a new code")
	ErrInvalidVerifyCode = errors.New("invalid or expired verification code")
	ErrTooManyAttempts   = errors.New("too many failed attempts, please request a new code")

	ErrInvalidGoogleToken           = errors.New("invalid google token")
	ErrGoogleOAuthNotConfigured     = errors.New("Google OAuth is not configured")
	ErrGoogleAudienceMismatch       = errors.New("google token was not issued for this application")
	ErrGoogleUpstream               = errors.New("failed to reach google")
	ErrGoogleAccountConflict        = errors.New("this google account is already linked to another user")
	ErrGoogleEmailAlreadyRegistered = errors.New("this email is already registered. please login with your password and link your google account in settings")

	ErrXOAuthNotConfigured  = errors.New("X OAuth is not configured")
	ErrOAuthStateInvalid    = errors.New("invalid or expired OAuth state")
	ErrXOAuthExchangeFailed = errors.New("failed to authenticate with X")
	ErrXOAuthRateLimited    = errors.New("X API rate limit exceeded")
	ErrXAccountConflict     = errors.New("this X account is already linked to another user")
	ErrXAlreadyLinked       = errors.New("X account is already linked")
	ErrXAccountMismatch     = errors.New("authenticated X account does not match linked account")
	ErrEmailConflict        = errors.New("an account with this email already exists")
	ErrCannotUnlinkLastAuth = errors.New("cannot unlink the last login method")
	ErrInvalidXReauthToken  = errors.New("invalid or expired X re-authentication token")
)

const (
	verificationCodeTTL      = 5 * time.Minute
	verificationResendWindow = 60 * time.Second
	maxVerificationAttempts  = 5
)

type TokenResponse struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"-"` // Not exposed in JSON, only used for setting cookie
}

func (s *AuthService) generateTokens(user repository.User) (*TokenResponse, error) {
	userID := user.ID.String()
	// Access Token
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": userID,
		"type":    "access",
		"exp":     time.Now().Add(TokenExp).Unix(),
	})
	accessToken, err := token.SignedString(GetJWTSecret())
	if err != nil {
		return nil, err
	}

	// Refresh Token
	rt := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": userID,
		"type":    "refresh",
		"tv":      user.TokenVersion,
		"exp":     time.Now().Add(RefreshExp).Unix(),
	})
	refreshToken, err := rt.SignedString(GetJWTSecret())
	if err != nil {
		return nil, err
	}

	return &TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	}, nil
}

func generateVerificationCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// issueVerificationCode creates a fresh code for the email and sends it.
func (s *AuthService) issueVerificationCode(ctx context.Context, email string, lang string) error {
	code, err := generateVerificationCode()
	if err != nil {
		return err
	}
	_, err = s.repo.CreateVerificationToken(ctx, repository.CreateVerificationTokenParams{
		Email:     email,
		Code:      code,
		ExpiresAt: time.Now().Add(verificationCodeTTL),
	})
	if err != nil {
		return err
	}
	return s.mailer.SendVerificationEmail(ctx, email, code, lang)
}

// ResendVerificationCode re-issues a code for an unverified account.
func (s *AuthService) ResendVerificationCode(ctx context.Context, email string, lang string) error {
	user, err := s.repo.GetUserByEmail(ctx, sql.NullString{String: email, Valid: true})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Do not reveal whether the account exists.
			return nil
		}
		return err
	}
	if user.IsEmailVerified {
		return ErrAlreadyVerified
	}
	if tok, err := s.repo.GetVerificationTokenByEmail(ctx, email); err == nil {
		if time.Until(tok.ExpiresAt) > verificationCodeTTL-verificationResendWindow {
			return ErrResendTooSoon
		}
	}
	return s.issueVerificationCode(ctx, email, lang)
}

// validatePassword requires at least 8 characters with both letters and numbers.
func validatePassword(password string) error {
	if len(password) < 8 || !passwordLetterRe.MatchString(password) || !passwordNumberRe.MatchString(password) {
		return ErrInvalidPassword
	}
	return nil
}

func (s *AuthService) Signup(ctx context.Context, email, displayName, password string, lang string) error {
	// 1. Validate password complexity
	if err := validatePassword(password); err != nil {
		return err
	}

	// 2. Check if user email exists
	existing, err := s.repo.GetUserByEmail(ctx, sql.NullString{String: email, Valid: true})
	var existingUnverified *repository.User
	switch {
	case err == nil:
		// An unverified local account (e.g. the code was never entered) may re-signup.
		if existing.IsEmailVerified || existing.GoogleID.Valid || existing.XID.Valid {
			return ErrUserExists
		}
		existingUnverified = &existing
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}

	// 3. Check if nickname exists (own nickname on a pending account is fine)
	if existingUnverified == nil || existingUnverified.DisplayName != displayName {
		nicknameExists, err := s.repo.CheckNicknameExists(ctx, displayName)
		if err != nil {
			return err
		}
		if nicknameExists {
			return ErrNicknameExists
		}
	}

	// 4. Hash password
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	// 5. Create user, or refresh the pending unverified one
	if existingUnverified != nil {
		_, err = s.repo.UpdateUnverifiedUserSignup(ctx, repository.UpdateUnverifiedUserSignupParams{
			ID:           existingUnverified.ID,
			DisplayName:  displayName,
			PasswordHash: sql.NullString{String: string(hashed), Valid: true},
		})
	} else {
		_, err = s.repo.CreateUser(ctx, repository.CreateUserParams{
			Email:        sql.NullString{String: email, Valid: true},
			DisplayName:  displayName,
			PasswordHash: sql.NullString{String: string(hashed), Valid: true},
		})
	}
	if err != nil {
		return err
	}

	// 6. Generate, save and send verification code
	return s.issueVerificationCode(ctx, email, lang)
}

func (s *AuthService) VerifyEmail(ctx context.Context, email, code string) (*TokenResponse, error) {
	token, err := s.repo.GetVerificationTokenByEmail(ctx, email)
	if err != nil {
		return nil, ErrInvalidVerifyCode
	}
	if time.Now().After(token.ExpiresAt) {
		return nil, ErrInvalidVerifyCode
	}
	if token.Attempts >= maxVerificationAttempts {
		return nil, ErrTooManyAttempts
	}
	if subtle.ConstantTimeCompare([]byte(token.Code), []byte(code)) != 1 {
		if _, err := s.repo.IncrementVerificationAttempts(ctx, email); err != nil {
			log.Printf("failed to increment verification attempts: %v", err)
		}
		return nil, ErrInvalidVerifyCode
	}

	// Update user status
	err = s.repo.UpdateUserEmailVerifiedByEmail(ctx, repository.UpdateUserEmailVerifiedByEmailParams{
		Email:           sql.NullString{String: email, Valid: true},
		IsEmailVerified: true,
	})
	if err != nil {
		return nil, err
	}

	// Delete token
	err = s.repo.DeleteVerificationToken(ctx, email)
	if err != nil {
		log.Printf("failed to delete verification token: %v", err)
	}

	// Get user to generate token
	user, err := s.repo.GetUserByEmail(ctx, sql.NullString{String: email, Valid: true})
	if err != nil {
		return nil, err
	}

	return s.generateTokens(user)
}

func (s *AuthService) Login(ctx context.Context, email, password string) (*TokenResponse, error) {
	user, err := s.repo.GetUserByEmail(ctx, sql.NullString{String: email, Valid: true})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrInvalidLogin
		}
		return nil, err
	}

	if !user.PasswordHash.Valid {
		return nil, ErrInvalidLogin
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash.String), []byte(password))
	if err != nil {
		return nil, ErrInvalidLogin
	}

	if !user.IsEmailVerified {
		return nil, ErrEmailNotVerified
	}

	return s.generateTokens(user)
}

// validateRefreshToken returns the token's user while its token version is still current.
func (s *AuthService) validateRefreshToken(ctx context.Context, refreshToken string) (repository.User, error) {
	token, err := jwt.Parse(refreshToken, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return GetJWTSecret(), nil
	})
	if err != nil || !token.Valid {
		return repository.User{}, ErrInvalidRefreshToken
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return repository.User{}, ErrInvalidRefreshToken
	}
	if tokenType, _ := claims["type"].(string); tokenType != "refresh" {
		return repository.User{}, ErrInvalidRefreshToken
	}
	userIDStr, _ := claims["user_id"].(string)
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return repository.User{}, ErrInvalidRefreshToken
	}

	user, err := s.repo.GetUserByID(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.User{}, ErrInvalidRefreshToken
	}
	if err != nil {
		return repository.User{}, err
	}

	// Tokens issued before token versioning carry no "tv" and count as version 0.
	tokenVersion, _ := claims["tv"].(float64)
	if int32(tokenVersion) != user.TokenVersion {
		return repository.User{}, ErrInvalidRefreshToken
	}
	return user, nil
}

func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (*TokenResponse, error) {
	user, err := s.validateRefreshToken(ctx, refreshToken)
	if err != nil {
		return nil, err
	}
	return s.generateTokens(user)
}

// Logout revokes every refresh token of the user when the given one is still valid.
func (s *AuthService) Logout(ctx context.Context, refreshToken string) error {
	user, err := s.validateRefreshToken(ctx, refreshToken)
	if errors.Is(err, ErrInvalidRefreshToken) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.repo.IncrementUserTokenVersion(ctx, user.ID)
}

// IssueTokens returns fresh tokens for the user's current token version.
func (s *AuthService) IssueTokens(ctx context.Context, userID uuid.UUID) (*TokenResponse, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.generateTokens(user)
}

func (s *AuthService) GetUserByID(ctx context.Context, id uuid.UUID) (*repository.User, error) {
	user, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

const googleBaseNickname = "user"

var (
	googleTokenInfoURL = "https://oauth2.googleapis.com/tokeninfo"
	googleUserInfoURL  = "https://www.googleapis.com/oauth2/v3/userinfo"
	googleHTTPClient   = &http.Client{Timeout: 10 * time.Second}
)

// googleClientID returns the configured Google OAuth client ID. skip is true only
// for local development without a configured ID; non-local environments fail closed.
func googleClientID() (clientID string, skip bool, err error) {
	clientID = strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID"))
	if clientID != "" {
		return clientID, false, nil
	}
	env := strings.TrimSpace(os.Getenv("ENV"))
	if (env == "" || env == "local") && os.Getenv("AWS_LAMBDA_FUNCTION_NAME") == "" {
		return "", true, nil
	}
	return "", false, ErrGoogleOAuthNotConfigured
}

func isGoogleOAuthSentinel(err error) bool {
	return errors.Is(err, ErrGoogleOAuthNotConfigured) ||
		errors.Is(err, ErrGoogleAudienceMismatch) ||
		errors.Is(err, ErrGoogleUpstream)
}

// verifyGoogleAccessTokenAudience prevents confused-deputy attacks by ensuring the
// access token was issued to our own OAuth client before it is used for login.
func verifyGoogleAccessTokenAudience(ctx context.Context, accessToken string) error {
	clientID, skip, err := googleClientID()
	if err != nil || skip {
		return err
	}

	form := url.Values{"access_token": {accessToken}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, googleTokenInfoURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := googleHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrGoogleUpstream, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusInternalServerError {
		return ErrGoogleUpstream
	}
	if resp.StatusCode != http.StatusOK {
		return ErrInvalidGoogleToken
	}

	var info struct {
		Aud string `json:"aud"`
		Azp string `json:"azp"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return err
	}
	if info.Aud != clientID && info.Azp != clientID {
		return ErrGoogleAudienceMismatch
	}
	return nil
}

func (s *AuthService) VerifyGoogleAccessToken(ctx context.Context, accessToken string) (string, string, error) {
	if err := verifyGoogleAccessTokenAudience(ctx, accessToken); err != nil {
		return "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", googleUserInfoURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Add("Authorization", "Bearer "+accessToken)

	resp, err := googleHTTPClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrGoogleUpstream, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", errors.New("failed to fetch user info from google")
	}

	var userInfo struct {
		Sub   string `json:"sub"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&userInfo); err != nil {
		return "", "", err
	}

	if userInfo.Sub == "" {
		return "", "", errors.New("invalid google user info")
	}

	return userInfo.Sub, userInfo.Email, nil
}

func (s *AuthService) VerifyGoogleIDToken(ctx context.Context, token string) (string, string, error) {
	clientID, _, err := googleClientID()
	if err != nil {
		return "", "", err
	}
	// An empty clientID (local only) skips audience validation.
	payload, err := idtoken.Validate(ctx, token, clientID)
	if err != nil {
		return "", "", err
	}

	googleID, ok := payload.Claims["sub"].(string)
	if !ok {
		return "", "", errors.New("invalid google id in token")
	}

	email, ok := payload.Claims["email"].(string)
	if !ok {
		return "", "", errors.New("invalid email in token")
	}

	return googleID, email, nil
}

func (s *AuthService) LinkGoogleAccount(ctx context.Context, userID uuid.UUID, token string, isAccessToken bool) error {
	var googleID string
	var err error
	if isAccessToken {
		googleID, _, err = s.VerifyGoogleAccessToken(ctx, token)
	} else {
		googleID, _, err = s.VerifyGoogleIDToken(ctx, token)
	}

	if err != nil {
		if isGoogleOAuthSentinel(err) {
			return err
		}
		return ErrInvalidGoogleToken
	}

	// Check if this google account is already linked to another user
	existingUser, err := s.repo.GetUserByGoogleID(ctx, sql.NullString{String: googleID, Valid: true})
	if err == nil && existingUser.ID != userID {
		return ErrGoogleAccountConflict
	}

	// Link to current user
	return s.repo.UpdateUserGoogleID(ctx, repository.UpdateUserGoogleIDParams{
		ID:       userID,
		GoogleID: sql.NullString{String: googleID, Valid: true},
	})
}

func hasUsablePasswordLogin(user repository.User) bool {
	return user.PasswordHash.Valid && user.Email.Valid && user.IsEmailVerified
}

func (s *AuthService) UnlinkGoogleAccount(ctx context.Context, userID uuid.UUID) error {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if !hasUsablePasswordLogin(user) && !user.XID.Valid {
		return ErrCannotUnlinkLastAuth
	}

	return s.repo.UpdateUserGoogleID(ctx, repository.UpdateUserGoogleIDParams{
		ID:       userID,
		GoogleID: sql.NullString{Valid: false},
	})
}

func (s *AuthService) GoogleLogin(ctx context.Context, token string, isAccessToken bool) (*TokenResponse, error) {
	var googleID, email string
	var err error
	if isAccessToken {
		googleID, email, err = s.VerifyGoogleAccessToken(ctx, token)
	} else {
		googleID, email, err = s.VerifyGoogleIDToken(ctx, token)
	}

	if err != nil {
		if isGoogleOAuthSentinel(err) {
			return nil, err
		}
		return nil, ErrInvalidGoogleToken
	}

	// Try to find by Google ID
	user, err := s.repo.GetUserByGoogleID(ctx, sql.NullString{String: googleID, Valid: true})
	if err == nil {
		if user.IsBanned {
			return nil, ErrUserBanned
		}
		return s.generateTokens(user)
	}

	// Try to find by Email
	_, err = s.repo.GetUserByEmail(ctx, sql.NullString{String: email, Valid: true})
	if err == nil {
		// Found by email but Google ID is not linked!
		return nil, ErrGoogleEmailAlreadyRegistered
	}

	// Nicknames are public, so never derive them from the email.
	baseNickname, err := withRandomHexSuffix(googleBaseNickname)
	if err != nil {
		return nil, err
	}
	newUser, err := s.createUserWithUniqueNickname(ctx, baseNickname, repository.CreateUserParams{
		Email:           sql.NullString{String: email, Valid: true},
		PasswordHash:    sql.NullString{Valid: false},
		GoogleID:        sql.NullString{String: googleID, Valid: true},
		IsEmailVerified: true,
	})
	if err != nil {
		return nil, err
	}

	return s.generateTokens(newUser)
}
