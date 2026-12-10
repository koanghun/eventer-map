package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"eventer-map-bot/internal/api"
	"eventer-map-bot/internal/eventer"
	"eventer-map-bot/internal/llm"
	"eventer-map-bot/internal/store"
)

const eventID = "11111111-1111-1111-1111-111111111111"

// fakeWorld is one upcoming event on a fake Eventer Map API plus a fake LLM.
type fakeWorld struct {
	mu         sync.Mutex
	postStatus int // status for POST threads; 0 = 201
	posts      []string
	mine       bool // the server already has a bot post on the event
	llmCalls   int
}

func (f *fakeWorld) api() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/login", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]string{"accessToken": "tok"})
	})
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"events": []map[string]any{
			{"id": eventID, "title": "冬の定期公演", "date": "2026-12-20", "venueName": "渋谷WWW X"},
		}})
	})
	mux.HandleFunc("GET /events/{id}/threads", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		mine := f.mine
		f.mu.Unlock()
		threads := []map[string]any{}
		if mine {
			threads = append(threads, threadJSON("前の投稿", true))
		}
		writeJSON(w, map[string]any{"threads": threads})
	})
	mux.HandleFunc("POST /events/{id}/threads", func(w http.ResponseWriter, r *http.Request) {
		var body api.EventThreadInput
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.postStatus != 0 {
			w.WriteHeader(f.postStatus)
			_, _ = w.Write([]byte(`{"code":"BOT_RATE_LIMITED"}`))
			return
		}
		f.posts = append(f.posts, body.Content)
		f.mine = true
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(threadJSON(body.Content, true))
	})
	return mux
}

func (f *fakeWorld) llm() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		f.llmCalls++
		f.mu.Unlock()
		writeJSON(w, map[string]any{"choices": []map[string]any{{
			"finish_reason": "stop",
			"message":       map[string]string{"role": "assistant", "content": "冬の定期公演とかガチでアガるじゃん！ウチも気になる〜✨"},
		}}})
	})
}

func threadJSON(content string, mine bool) map[string]any {
	return map[string]any{
		"id": "22222222-2222-2222-2222-222222222222", "eventId": eventID, "content": content,
		"recommendCount": 0, "isRecommended": false, "isMine": mine,
		"createdAt": time.Now().Format(time.RFC3339), "updatedAt": time.Now().Format(time.RFC3339),
	}
}

func newAgent(t *testing.T, f *fakeWorld, post bool, maxPerDay int, now *time.Time) (*Agent, *store.Store) {
	t.Helper()
	apiSrv := httptest.NewServer(f.api())
	llmSrv := httptest.NewServer(f.llm())
	t.Cleanup(apiSrv.Close)
	t.Cleanup(llmSrv.Close)

	c, err := eventer.New(apiSrv.URL, "bot@example.com", "pw")
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "bot.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	a := New(Config{
		Post: post, MaxPerDay: maxPerDay, LookAhead: 30 * 24 * time.Hour, MaxAttempts: 3,
		Now:  func() time.Time { return *now },
		Logf: t.Logf,
	}, c, llm.New(llmSrv.URL, "", ""), st)
	return a, st
}

func TestDryRunNeverPosts(t *testing.T) {
	f := &fakeWorld{}
	now := time.Now()
	a, st := newAgent(t, f, false, 3, &now)
	if err := a.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 0 {
		t.Fatalf("dry run posted %d thread(s)", len(f.posts))
	}
	if posted, _ := st.PostedEvent(context.Background(), kindThreadPost, eventID); posted {
		t.Fatal("dry run was recorded as a real post")
	}
}

func TestPostsOncePerEvent(t *testing.T) {
	f := &fakeWorld{}
	now := time.Now()
	a, _ := newAgent(t, f, true, 3, &now)
	ctx := context.Background()
	for range 2 {
		if err := a.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.posts) != 1 {
		t.Fatalf("posts = %d, want 1 (second tick must skip the already-posted event)", len(f.posts))
	}
}

func TestSkipsEventTheServerSaysIsMine(t *testing.T) {
	f := &fakeWorld{mine: true} // e.g. the local log was lost
	now := time.Now()
	a, _ := newAgent(t, f, true, 3, &now)
	if err := a.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 0 || f.llmCalls != 0 {
		t.Fatalf("posted=%d llmCalls=%d, want 0/0", len(f.posts), f.llmCalls)
	}
}

func TestPausesAfterServerRefusal(t *testing.T) {
	f := &fakeWorld{postStatus: http.StatusTooManyRequests}
	now := time.Now()
	a, _ := newAgent(t, f, true, 3, &now)
	ctx := context.Background()
	if err := a.Tick(ctx); err != nil {
		t.Fatalf("a 429 should pause, not fail the cycle: %v", err)
	}
	calls := f.llmCalls

	now = now.Add(30 * time.Minute)
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if f.llmCalls != calls {
		t.Fatal("drafted again while paused")
	}

	now = now.Add(pauseOnRateLimit)
	f.postStatus = 0
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 1 {
		t.Fatalf("posts after pause = %d, want 1", len(f.posts))
	}
}

func TestRateLimitPauseWaitsForTheWindowToClear(t *testing.T) {
	f := &fakeWorld{postStatus: http.StatusTooManyRequests}
	now := time.Now().Truncate(time.Second)
	a, st := newAgent(t, f, true, 3, &now)
	ctx := context.Background()
	oldest := now.Add(-2 * time.Hour)
	if err := st.Record(ctx, store.Action{Kind: kindThreadPost, EventID: "other", ThreadID: "t", Content: "x", At: oldest}); err != nil {
		t.Fatal(err)
	}
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if want := oldest.Add(capWindow); !a.pausedUntil.Equal(want) {
		t.Fatalf("pausedUntil = %v, want %v (oldest post + 24h)", a.pausedUntil, want)
	}
	calls := f.llmCalls

	now = now.Add(pauseOnRateLimit)
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if f.llmCalls != calls {
		t.Fatal("drafted again an hour later while the server window was still full")
	}
}

func TestDailyCapSkipsBeforeDrafting(t *testing.T) {
	f := &fakeWorld{}
	now := time.Now()
	a, st := newAgent(t, f, true, 1, &now)
	ctx := context.Background()
	if err := st.Record(ctx, store.Action{Kind: kindThreadPost, EventID: "other", ThreadID: "t", Content: "x", At: now}); err != nil {
		t.Fatal(err)
	}
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if f.llmCalls != 0 || len(f.posts) != 0 {
		t.Fatalf("llmCalls=%d posts=%d, want 0/0 at the daily cap", f.llmCalls, len(f.posts))
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
