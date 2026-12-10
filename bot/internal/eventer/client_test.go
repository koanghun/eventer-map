package eventer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// fakeAuthAPI issues a fresh token per login and accepts only the latest one, so expiring it
// reproduces the 15-minute access-token expiry.
type fakeAuthAPI struct {
	mu     sync.Mutex
	logins int
	valid  string
}

func (f *fakeAuthAPI) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/login", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		f.logins++
		f.valid = fmt.Sprintf("token-%d", f.logins)
		tok := f.valid
		f.mu.Unlock()
		writeJSON(w, map[string]string{"accessToken": tok})
	})
	mux.HandleFunc("GET /events/{id}/threads", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		ok := r.Header.Get("Authorization") == "Bearer "+f.valid
		f.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		writeJSON(w, map[string]any{"threads": []any{}})
	})
	return mux
}

func (f *fakeAuthAPI) expire() {
	f.mu.Lock()
	f.valid = ""
	f.mu.Unlock()
}

func TestReloginOnExpiredToken(t *testing.T) {
	fake := &fakeAuthAPI{}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	c, err := New(srv.URL, "bot@example.com", "pw")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := c.Threads(ctx, uuid.New(), 50); err != nil {
		t.Fatalf("first call: %v", err)
	}
	fake.expire()
	if _, err := c.Threads(ctx, uuid.New(), 50); err != nil {
		t.Fatalf("call after expiry: %v", err)
	}
	if fake.logins != 2 {
		t.Fatalf("logins = %d, want 2 (initial + re-login on 401)", fake.logins)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
