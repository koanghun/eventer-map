package eventer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

// The heartbeat runs beside the cycle. While one of them logs in again, the other must not slip out
// without a token: public endpoints answer that too, but as if the bot had written nothing.
func TestConcurrentReloginNeverSendsAnonymousRequests(t *testing.T) {
	fake := &fakeAuthAPI{}
	inner := fake.handler()
	var anonymous atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/login" {
			time.Sleep(time.Millisecond) // widen the window in which the token is being replaced
		} else if r.Header.Get("Authorization") == "" {
			anonymous.Add(1)
		}
		inner.ServeHTTP(w, r)
	}))
	defer srv.Close()
	c, err := New(srv.URL, "bot@example.com", "pw")
	if err != nil {
		t.Fatal(err)
	}

	const expiries = 50
	var wg sync.WaitGroup
	done := make(chan struct{})
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
					_, _ = c.Threads(context.Background(), uuid.New(), 50)
				}
			}
		}()
	}
	for range expiries {
		time.Sleep(3 * time.Millisecond)
		fake.expire()
	}
	close(done)
	wg.Wait()
	if n := anonymous.Load(); n != 0 {
		t.Fatalf("%d requests went out without a token", n)
	}
	if fake.logins > expiries+1 {
		t.Fatalf("logins = %d for %d expiries, want one each", fake.logins, expiries)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
