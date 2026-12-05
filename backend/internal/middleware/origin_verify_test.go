package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOriginVerify(t *testing.T) {
	var forwarded string
	h := OriginVerify("s3cret")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwarded = r.Header.Get(OriginVerifyHeader)
	}))
	cases := []struct {
		name, header string
		want         int
	}{
		{"matching secret passes", "s3cret", http.StatusOK},
		{"missing header is rejected", "", http.StatusForbidden},
		{"wrong secret is rejected", "s3cre", http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/events", nil)
			if tc.header != "" {
				req.Header.Set(OriginVerifyHeader, tc.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
	if forwarded != "" {
		t.Fatalf("secret header leaked to the handler: %q", forwarded)
	}
}
