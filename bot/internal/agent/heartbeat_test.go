package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eventer-map-bot/internal/eventer"
)

func TestKeepAliveSurvivesFailuresAndStopsWithTheBot(t *testing.T) {
	statuses := []int{http.StatusInternalServerError, http.StatusForbidden, http.StatusNoContent, http.StatusInternalServerError, http.StatusNoContent}
	beats := make(chan string, 100)
	calls, logs := 0, 0
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/login", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]string{"accessToken": "tok"})
	})
	mux.HandleFunc("PUT /mascot/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(statuses[min(calls, len(statuses)-1)])
		calls++
		select {
		case beats <- r.Header.Get("Authorization"):
		default:
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, err := eventer.New(srv.URL, "bot@example.com", "pw")
	if err != nil {
		t.Fatal(err)
	}

	a := New(Config{Logf: func(string, ...any) { logs++ }}, c, nil, nil)
	a.heartbeatEvery = time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		a.KeepAlive(ctx)
		close(done)
	}()
	for i := range len(statuses) + 1 {
		select {
		case auth := <-beats:
			if auth != "Bearer tok" {
				t.Fatalf("heartbeat %d: Authorization = %q", i, auth)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("heartbeat %d never came", i)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("kept running after the bot stopped")
	}
	if logs != 2 {
		t.Fatalf("logged %d failures, want one per outage (2)", logs)
	}
}
