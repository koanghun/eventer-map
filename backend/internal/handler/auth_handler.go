package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"eventer-map-backend/internal/auth"
	"eventer-map-backend/internal/service"
)

func buildRefreshTokenCookie(token string, expires time.Time, maxAge int) *http.Cookie {
	env := os.Getenv("ENV")
	isProd := env != "" && env != "local"

	sameSite := http.SameSiteLaxMode
	if strings.EqualFold(os.Getenv("COOKIE_SAMESITE"), "none") && isProd {
		sameSite = http.SameSiteNoneMode
	}

	cookie := &http.Cookie{
		Name:     "refreshToken",
		Value:    token,
		HttpOnly: true,
		Secure:   isProd,
		SameSite: sameSite,
		Path:     "/",
		Expires:  expires,
	}
	if maxAge != 0 {
		cookie.MaxAge = maxAge
	}
	if domain := os.Getenv("COOKIE_DOMAIN"); domain != "" {
		cookie.Domain = domain
	}
	return cookie
}

func setRefreshTokenCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, buildRefreshTokenCookie(token, time.Now().Add(7*24*time.Hour), 0))
}

// PostAuthSignup implements the local signup endpoint
func (s *Server) PostAuthSignup(w http.ResponseWriter, r *http.Request) {
	var req PostAuthSignupJSONRequestBody
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	lang := r.Header.Get("Accept-Language")
	err := s.services.Auth.Signup(r.Context(), string(req.Email), req.Nickname, req.Password, lang)
	if err != nil {
		log.Printf("Signup error: %v", err)
		switch {
		case errors.Is(err, service.ErrUserExists):
			RespondErrorCode(w, http.StatusConflict, "USER_EXISTS", err.Error())
		case errors.Is(err, service.ErrNicknameExists):
			RespondErrorCode(w, http.StatusConflict, "NICKNAME_EXISTS", err.Error())
		case errors.Is(err, service.ErrInvalidPassword):
			RespondErrorCode(w, http.StatusBadRequest, "INVALID_PASSWORD", err.Error())
		case errors.Is(err, service.ErrTooManyCodeRequests):
			RespondErrorCode(w, http.StatusTooManyRequests, "TOO_MANY_CODE_REQUESTS", err.Error())
		default:
			RespondError(w, http.StatusInternalServerError, "Failed to create user")
		}
		return
	}

	RespondJSON(w, http.StatusOK, map[string]string{
		"message": "인증 코드가 이메일로 발송되었습니다.",
	})
}

// PostAuthSignupVerify implements the email verification endpoint
func (s *Server) PostAuthSignupVerify(w http.ResponseWriter, r *http.Request) {
	var req PostAuthSignupVerifyJSONRequestBody
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	tokenResp, err := s.services.Auth.VerifyEmail(r.Context(), string(req.Email), req.Code)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrTooManyAttempts):
			RespondErrorCode(w, http.StatusTooManyRequests, "TOO_MANY_ATTEMPTS", err.Error())
		case errors.Is(err, service.ErrInvalidVerifyCode):
			RespondErrorCode(w, http.StatusBadRequest, "INVALID_VERIFY_CODE", err.Error())
		default:
			log.Printf("[PostAuthSignupVerify] VerifyEmail error: %v", err)
			RespondError(w, http.StatusInternalServerError, "Failed to verify email")
		}
		return
	}

	setRefreshTokenCookie(w, tokenResp.RefreshToken)
	RespondJSON(w, http.StatusOK, tokenResp)
}

// PostAuthSignupResend implements the verification code resend endpoint
func (s *Server) PostAuthSignupResend(w http.ResponseWriter, r *http.Request) {
	var req PostAuthSignupResendJSONRequestBody
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	lang := r.Header.Get("Accept-Language")
	err := s.services.Auth.ResendVerificationCode(r.Context(), string(req.Email), lang)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrAlreadyVerified):
			RespondErrorCode(w, http.StatusBadRequest, "ALREADY_VERIFIED", err.Error())
		case errors.Is(err, service.ErrResendTooSoon):
			RespondErrorCode(w, http.StatusTooManyRequests, "RESEND_TOO_SOON", err.Error())
		case errors.Is(err, service.ErrTooManyCodeRequests):
			RespondErrorCode(w, http.StatusTooManyRequests, "TOO_MANY_CODE_REQUESTS", err.Error())
		default:
			log.Printf("Resend verification error: %v", err)
			RespondError(w, http.StatusInternalServerError, "Failed to send verification code")
		}
		return
	}

	RespondJSON(w, http.StatusOK, map[string]string{
		"message": "인증 코드가 이메일로 발송되었습니다.",
	})
}

// PostAuthLogin implements the local login endpoint
func (s *Server) PostAuthLogin(w http.ResponseWriter, r *http.Request) {
	var req PostAuthLoginJSONRequestBody
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	tokenResp, err := s.services.Auth.Login(r.Context(), string(req.Email), req.Password)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidLogin):
			RespondErrorCode(w, http.StatusUnauthorized, "INVALID_LOGIN", err.Error())
		case errors.Is(err, service.ErrEmailNotVerified):
			RespondErrorCode(w, http.StatusForbidden, "EMAIL_NOT_VERIFIED", err.Error())
		case errors.Is(err, service.ErrLoginLocked):
			RespondErrorCode(w, http.StatusTooManyRequests, "LOGIN_LOCKED", err.Error())
		default:
			log.Printf("[PostAuthLogin] Login error: %v", err)
			RespondError(w, http.StatusInternalServerError, "Failed to process login")
		}
		return
	}

	setRefreshTokenCookie(w, tokenResp.RefreshToken)
	RespondJSON(w, http.StatusOK, tokenResp)
}

// PostAuthRefresh implements the refresh token endpoint
func (s *Server) PostAuthRefresh(w http.ResponseWriter, r *http.Request, params PostAuthRefreshParams) {
	tokenResp, err := s.services.Auth.Refresh(r.Context(), params.RefreshToken)
	if errors.Is(err, service.ErrInvalidRefreshToken) {
		RespondError(w, http.StatusUnauthorized, "Invalid or expired refresh token")
		return
	}
	if err != nil {
		log.Printf("[PostAuthRefresh] Refresh error: %v", err)
		RespondError(w, http.StatusInternalServerError, "Failed to refresh token")
		return
	}

	setRefreshTokenCookie(w, tokenResp.RefreshToken)
	RespondJSON(w, http.StatusOK, tokenResp)
}

// PostAuthGoogle implements the POST /auth/google endpoint
func (s *Server) PostAuthGoogle(w http.ResponseWriter, r *http.Request) {
	var req PostAuthGoogleJSONRequestBody
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	tokenResp, err := s.services.Auth.GoogleLogin(r.Context(), req.IdToken, true)
	if err != nil {
		if respondGoogleOAuthError(w, err) {
			return
		}
		switch {
		case errors.Is(err, service.ErrGoogleEmailAlreadyRegistered):
			RespondErrorCode(w, http.StatusConflict, "GOOGLE_EMAIL_ALREADY_REGISTERED", err.Error())
		case errors.Is(err, service.ErrGoogleEmailNotVerified):
			RespondErrorCode(w, http.StatusForbidden, "GOOGLE_EMAIL_NOT_VERIFIED", err.Error())
		case errors.Is(err, service.ErrInvalidGoogleToken):
			respondServiceError(w, http.StatusUnauthorized, err)
		default:
			log.Printf("Google login error: %v", err)
			RespondError(w, http.StatusInternalServerError, "Failed to process Google login")
		}
		return
	}

	setRefreshTokenCookie(w, tokenResp.RefreshToken)
	RespondJSON(w, http.StatusOK, tokenResp)
}

func respondGoogleOAuthError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, service.ErrGoogleOAuthNotConfigured):
		RespondErrorCode(w, http.StatusServiceUnavailable, "GOOGLE_OAUTH_NOT_CONFIGURED", "Google authentication is not configured")
	case errors.Is(err, service.ErrGoogleUpstream):
		RespondError(w, http.StatusBadGateway, "Failed to reach Google")
	case errors.Is(err, service.ErrGoogleAudienceMismatch):
		RespondErrorCode(w, http.StatusUnauthorized, "GOOGLE_TOKEN_AUDIENCE_MISMATCH", "Google token was not issued for this application")
	default:
		return false
	}
	return true
}

// PostAuthXAuthorize implements the POST /auth/x/authorize endpoint.
func (s *Server) PostAuthXAuthorize(w http.ResponseWriter, r *http.Request) {
	authorizeURL, err := s.services.Auth.StartXOAuth(r.Context(), auth.ModeLogin, nil)
	if err != nil {
		handleXOAuthError(w, "PostAuthXAuthorize", err)
		return
	}

	RespondJSON(w, http.StatusOK, XOAuthAuthorizeResponse{
		AuthorizeUrl: authorizeURL,
	})
}

// PostAuthXLogin implements the POST /auth/x/login endpoint.
func (s *Server) PostAuthXLogin(w http.ResponseWriter, r *http.Request) {
	var req PostAuthXLoginJSONRequestBody
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	tokenResp, err := s.services.Auth.CompleteXLogin(r.Context(), req.Code, req.State)
	if err != nil {
		handleXOAuthError(w, "PostAuthXLogin", err)
		return
	}

	setRefreshTokenCookie(w, tokenResp.RefreshToken)
	RespondJSON(w, http.StatusOK, tokenResp)
}

func handleXOAuthError(w http.ResponseWriter, caller string, err error) {
	switch {
	case errors.Is(err, service.ErrXOAuthNotConfigured):
		RespondErrorCode(w, http.StatusServiceUnavailable, "X_OAUTH_NOT_CONFIGURED", "X authentication is not configured")
	case errors.Is(err, service.ErrOAuthStateInvalid):
		RespondErrorCode(w, http.StatusBadRequest, "X_OAUTH_STATE_INVALID", "Invalid or expired X authentication session")
	case errors.Is(err, service.ErrXOAuthExchangeFailed):
		RespondErrorCode(w, http.StatusBadRequest, "X_OAUTH_EXCHANGE_FAILED", "Failed to authenticate with X")
	case errors.Is(err, service.ErrXOAuthRateLimited):
		RespondErrorCode(w, http.StatusTooManyRequests, "X_OAUTH_RATE_LIMITED", "X API rate limit exceeded")
	case errors.Is(err, service.ErrEmailConflict):
		RespondErrorCode(w, http.StatusConflict, "EMAIL_CONFLICT", "An account with this email already exists")
	case errors.Is(err, service.ErrXAccountConflict):
		RespondErrorCode(w, http.StatusConflict, "X_ACCOUNT_CONFLICT", "This X account is already linked to another user")
	case errors.Is(err, service.ErrXAlreadyLinked):
		RespondErrorCode(w, http.StatusBadRequest, "X_ALREADY_LINKED", "An X account is already linked")
	case errors.Is(err, service.ErrXAccountMismatch):
		RespondErrorCode(w, http.StatusForbidden, "X_ACCOUNT_MISMATCH", "Authenticated X account does not match linked account")
	case errors.Is(err, service.ErrReauthRequired):
		RespondErrorCode(w, http.StatusForbidden, "REAUTH_REQUIRED", "Re-authentication required")
	case errors.Is(err, service.ErrCannotUnlinkLastAuth):
		RespondErrorCode(w, http.StatusBadRequest, "CANNOT_UNLINK_LAST_AUTH", "Cannot unlink the last login method")
	default:
		log.Printf("[%s] X OAuth error: %v", caller, err)
		RespondError(w, http.StatusInternalServerError, "Failed to process X authentication")
	}
}

// PostAuthLogout implements the POST /auth/logout endpoint
func (s *Server) PostAuthLogout(w http.ResponseWriter, r *http.Request, params PostAuthLogoutParams) {
	// Clear the refresh token cookie even if the server-side revocation fails.
	http.SetCookie(w, buildRefreshTokenCookie("", time.Unix(0, 0), -1))

	if err := s.services.Auth.Logout(r.Context(), params.RefreshToken); err != nil {
		log.Printf("[PostAuthLogout] Logout error: %v", err)
		RespondError(w, http.StatusInternalServerError, "Failed to log out")
		return
	}

	RespondJSON(w, http.StatusOK, map[string]string{
		"message": "Logged out successfully",
	})
}
