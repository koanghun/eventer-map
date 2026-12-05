package middleware

import (
	"crypto/subtle"
	"net/http"
)

// OriginVerifyHeader carries the shared secret CloudFront adds to every /api/* origin request.
const OriginVerifyHeader = "X-Origin-Verify"

// OriginVerify rejects requests that bypass CloudFront, e.g. calls to the execute-api URL directly.
func OriginVerify(secret string) func(http.Handler) http.Handler {
	want := []byte(secret)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get(OriginVerifyHeader)), want) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			r.Header.Del(OriginVerifyHeader)
			next.ServeHTTP(w, r)
		})
	}
}
