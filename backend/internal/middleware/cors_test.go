package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORSAllowedOrigins(t *testing.T) {
	cases := []struct {
		name, env, lambda, origins, origin, want string
	}{
		{"configured origin in prod", "prod", "fn", "https://eventermap.com", "https://eventermap.com", "https://eventermap.com"},
		{"localhost rejected in prod", "prod", "fn", "https://eventermap.com", "http://localhost:3000", ""},
		{"unknown origin rejected", "prod", "fn", "https://eventermap.com", "https://evil.example", ""},
		{"wildcard is not honored with credentials", "prod", "fn", "*", "https://evil.example", ""},
		{"localhost allowed in local", "local", "", "", "http://localhost:3000", "http://localhost:3000"},
		{"localhost rejected when ENV unset on Lambda", "", "fn", "", "http://localhost:3000", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ENV", tc.env)
			t.Setenv("AWS_LAMBDA_FUNCTION_NAME", tc.lambda)
			t.Setenv("CORS_ORIGINS", tc.origins)
			h := CORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
			req := httptest.NewRequest(http.MethodOptions, "/events", nil)
			req.Header.Set("Origin", tc.origin)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tc.want {
				t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, tc.want)
			}
			if tc.want == "" && rec.Header().Get("Access-Control-Allow-Credentials") != "" {
				t.Fatal("credentials must not be allowed for a rejected origin")
			}
		})
	}
}
