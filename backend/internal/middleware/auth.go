package middleware

import (
	"context"
	"log"
	"net/http"
	"strings"

	"eventer-map-backend/internal/service"
	"github.com/google/uuid"
)

// ContextKey is used to store values in the request context
type ContextKey string

const UserIDKey ContextKey = "user_id"

// AuthMiddleware validates the JWT token in the Authorization header
func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			// No token provided, proceed as unauthenticated
			next.ServeHTTP(w, r)
			return
		}

		// Never log the header itself: it may carry a valid credential.
		tokenString, ok := strings.CutPrefix(authHeader, "Bearer ")
		if !ok || tokenString == "" || strings.Contains(tokenString, " ") {
			log.Printf("AuthMiddleware: invalid authorization header format")
			http.Error(w, "invalid authorization header format", http.StatusUnauthorized)
			return
		}

		claims, err := service.ParseJWT(tokenString)
		if err != nil {
			log.Printf("AuthMiddleware: invalid token: %v", err)
			http.Error(w, "invalid token", http.StatusUnauthorized)
			return
		}

		// Reject single-purpose re-authentication or refresh tokens as API Bearer credentials.
		if tokenType, _ := claims["type"].(string); tokenType == "x_reauth" || tokenType == "refresh" {
			log.Printf("AuthMiddleware: rejected non-access token type: %s", tokenType)
			http.Error(w, "invalid token type", http.StatusUnauthorized)
			return
		}

		userIDStr, ok := claims["user_id"].(string)
		if !ok {
			log.Printf("AuthMiddleware: invalid user id in token")
			http.Error(w, "invalid user id in token", http.StatusUnauthorized)
			return
		}

		userID, err := uuid.Parse(userIDStr)
		if err != nil {
			log.Printf("AuthMiddleware: invalid user id format in token: %v", err)
			http.Error(w, "invalid user id format in token", http.StatusUnauthorized)
			return
		}

		// Inject the user ID into the context
		ctx := context.WithValue(r.Context(), UserIDKey, userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
