package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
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
	mine       bool             // the server already has a bot post on the event
	listed     []map[string]any // extra threads returned for the event
	listFails  int              // thread-list calls that fail with 500 before succeeding
	llmCalls   int
	prompts    []string // last user message of each LLM call

	// event proposals
	extract      string // LLM reply to JSON-mode (extraction) requests
	extractCalls int
	venues       []map[string]any // /venues/search results
	artists      []map[string]any // /artists results
	atVenue      []map[string]any // events already at the venue that day
	created      []url.Values     // forms posted to /events; the bot must never post any

	// replies
	notifications []map[string]any // /users/me/notifications
	threadReplies []map[string]any // replies already in the thread, oldest first
	replyStatus   int              // status for POST replies; 0 = 201
	replyPosts    []string         // bodies of replies the bot posted
	repliesStatus int              // status for GET replies; 0 = 200
	llmText       string           // LLM reply text; "" = a valid default
	llmStatus     int              // LLM HTTP status; 0 = 200

	events []map[string]any // upcoming events in attendance order; nil = the one default event

	// the map; newAgent puts a posting bot at the default event, as if it had just arrived
	now          *time.Time
	loc          map[string]any // /mascot/location; nil = never departed
	cheerAnswers []cheerAnswer  // answers to POST /events/{id}/ultra-orange in order, the last one repeated
	cheers       []int          // amounts sent
	departStatus map[string]int // status for PUT /mascot/destination by event id; absent = 200
	departures   []string       // event ids the bot left for

	// patrol
	judge        func(post string) string // LLM answer to verdict requests; nil = NONE
	judgeCalls   int
	reportStatus int      // status for POST reports; 0 = 204
	reports      []string // "KIND id REASON note" of each report filed
}

type cheerAnswer struct {
	status int
	body   string
}

func (f *fakeWorld) promptsWith(substr string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, p := range f.prompts {
		if strings.Contains(p, substr) {
			out = append(out, p)
		}
	}
	return out
}

func (f *fakeWorld) api() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/login", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]string{"accessToken": "tok"})
	})
	mux.HandleFunc("GET /users/me", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"displayName": "イベマちゃん"})
	})
	mux.HandleFunc("GET /users/me/notifications", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, map[string]any{
			"notifications": append([]map[string]any{}, f.notifications...),
			"unreadCount":   len(f.notifications), "fetchedAt": time.Now().Format(time.RFC3339),
		})
	})
	mux.HandleFunc("GET /event-threads/{id}/replies", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.repliesStatus != 0 {
			http.Error(w, "nope", f.repliesStatus)
			return
		}
		writeJSON(w, map[string]any{"replies": append([]map[string]any{}, f.threadReplies...)})
	})
	mux.HandleFunc("POST /event-threads/{id}/replies", func(w http.ResponseWriter, r *http.Request) {
		var body api.EventThreadInput
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.replyStatus != 0 {
			w.WriteHeader(f.replyStatus)
			_, _ = w.Write([]byte(`{"code":"BOT_RATE_LIMITED"}`))
			return
		}
		f.replyPosts = append(f.replyPosts, body.Content)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "55555555-5555-5555-5555-555555555555", "threadId": r.PathValue("id"), "content": body.Content,
			"isMine": true, "createdAt": time.Now().Format(time.RFC3339),
		})
	})
	report := func(kind string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var body api.ContentReportInput
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.reportStatus != 0 {
				w.WriteHeader(f.reportStatus)
				_, _ = w.Write([]byte(`{"code":"REFUSED"}`))
				return
			}
			note := ""
			if body.Note != nil {
				note = *body.Note
			}
			f.reports = append(f.reports, kind+" "+r.PathValue("id")+" "+string(body.Reason)+" "+note)
			w.WriteHeader(http.StatusNoContent)
		}
	}
	mux.HandleFunc("POST /event-threads/{id}/reports", report("THREAD"))
	mux.HandleFunc("POST /event-thread-replies/{id}/reports", report("REPLY"))
	mux.HandleFunc("GET /venues/search", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, append([]map[string]any{}, f.venues...))
	})
	mux.HandleFunc("GET /artists", func(w http.ResponseWriter, r *http.Request) {
		var out []map[string]any
		for _, a := range f.artists {
			if strings.Contains(a["officialName"].(string), r.URL.Query().Get("query")) {
				out = append(out, a)
			}
		}
		writeJSON(w, append([]map[string]any{}, out...))
	})
	mux.HandleFunc("POST /events", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.created = append(f.created, r.MultipartForm.Value)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "33333333-3333-3333-3333-333333333333", "title": r.FormValue("title")})
	})
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("venueId") != "" {
			writeJSON(w, map[string]any{"events": append([]map[string]any{}, f.atVenue...)})
			return
		}
		writeJSON(w, map[string]any{"events": f.upcoming()})
	})
	mux.HandleFunc("GET /events/{id}", func(w http.ResponseWriter, r *http.Request) {
		for _, ev := range f.upcoming() {
			if ev["id"] == r.PathValue("id") {
				out := map[string]any{"id": ev["id"], "title": ev["title"], "date": ev["date"], "startTime": ev["startTime"], "category": ev["category"],
					"venue": map[string]any{"officialName": ev["venueName"]}, "artists": []map[string]any{{"officialName": ev["topArtistName"]}}}
				writeJSON(w, out)
				return
			}
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("GET /mascot/location", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.loc == nil {
			writeJSON(w, map[string]any{})
			return
		}
		writeJSON(w, map[string]any{"location": f.loc})
	})
	mux.HandleFunc("PUT /mascot/destination", func(w http.ResponseWriter, r *http.Request) {
		var body api.MascotDestinationInput
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		defer f.mu.Unlock()
		if st := f.departStatus[body.EventId.String()]; st != 0 {
			http.Error(w, "refused", st)
			return
		}
		f.departures = append(f.departures, body.EventId.String())
		f.loc = trip(body.EventId.String(), *f.now, time.Hour)
		writeJSON(w, f.loc)
	})
	mux.HandleFunc("POST /events/{id}/ultra-orange", func(w http.ResponseWriter, r *http.Request) {
		var body api.UltraOrangeInput
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		defer f.mu.Unlock()
		ans := f.cheerAnswers[min(len(f.cheers), len(f.cheerAnswers)-1)]
		f.cheers = append(f.cheers, body.Amount)
		if ans.status != http.StatusOK {
			http.Error(w, ans.body, ans.status)
			return
		}
		writeJSON(w, map[string]any{"eventId": r.PathValue("id"), "ultraOrangeCount": body.Amount,
			"ultraOrangeExpiresAt": time.Now().Format(time.RFC3339), "remainingUltraOranges": 0})
	})
	mux.HandleFunc("GET /events/{id}/threads", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		mine, fail := f.mine, f.listFails > 0
		if fail {
			f.listFails--
		}
		f.mu.Unlock()
		if fail {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		threads := append([]map[string]any{}, f.listed...)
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

func (f *fakeWorld) upcoming() []map[string]any {
	if f.events != nil {
		return f.events
	}
	return []map[string]any{
		{"id": eventID, "title": "冬の定期公演", "date": "2026-12-20", "venueName": "渋谷WWW X", "topArtistName": "ミルキーステップ"},
	}
}

// trip is a trip to event that set out at from and takes d.
func trip(event string, from time.Time, d time.Duration) map[string]any {
	point := map[string]any{"latitude": 35.6, "longitude": 139.7}
	return map[string]any{
		"from": point, "to": point, "departedAt": from.Format(time.RFC3339), "arrivesAt": from.Add(d).Format(time.RFC3339),
		"event": map[string]any{"id": event, "title": "冬の定期公演"},
	}
}

func (f *fakeWorld) llm() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages       []llm.Message `json:"messages"`
			ResponseFormat any           `json:"response_format"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.ResponseFormat != nil {
			f.mu.Lock()
			f.extractCalls++
			out := f.extract
			f.mu.Unlock()
			writeJSON(w, map[string]any{"choices": []map[string]any{{
				"finish_reason": "stop", "message": map[string]string{"role": "assistant", "content": out},
			}}})
			return
		}
		if len(req.Messages) > 1 && strings.Contains(req.Messages[0].Content, "投稿チェック係") {
			f.mu.Lock()
			f.judgeCalls++
			if f.llmStatus != 0 {
				f.mu.Unlock()
				http.Error(w, "llm down", f.llmStatus)
				return
			}
			out := "判定: NONE\n理由: 問題なし"
			if f.judge != nil {
				out = f.judge(req.Messages[len(req.Messages)-1].Content)
			}
			f.mu.Unlock()
			writeJSON(w, map[string]any{"choices": []map[string]any{{
				"finish_reason": "stop", "message": map[string]string{"role": "assistant", "content": out},
			}}})
			return
		}
		f.mu.Lock()
		f.llmCalls++
		if n := len(req.Messages); n > 0 {
			f.prompts = append(f.prompts, req.Messages[n-1].Content)
		}
		text, status := f.llmText, f.llmStatus
		f.mu.Unlock()
		if status != 0 {
			http.Error(w, "llm down", status)
			return
		}
		if text == "" {
			text = "冬の定期公演とかガチでアガるじゃん！ウチも気になる〜✨"
		}
		writeJSON(w, map[string]any{"choices": []map[string]any{{
			"finish_reason": "stop",
			"message":       map[string]string{"role": "assistant", "content": text},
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

func newAgent(t *testing.T, f *fakeWorld, post bool, now *time.Time) (*Agent, *store.Store) {
	t.Helper()
	f.now = now
	if post && f.loc == nil {
		f.loc = trip(eventID, now.Add(-time.Hour), time.Hour)
	}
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
		Post: post, LookAhead: 30 * 24 * time.Hour, MaxAttempts: 3, MaxRepliesPerDay: 20,
		Now:  func() time.Time { return *now },
		Logf: t.Logf,
	}, c, llm.New(llmSrv.URL, "", ""), st)
	return a, st
}

func TestDryRunNeverPosts(t *testing.T) {
	f := &fakeWorld{}
	now := time.Now()
	a, st := newAgent(t, f, false, &now)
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
	a, _ := newAgent(t, f, true, &now)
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
	a, _ := newAgent(t, f, true, &now)
	if err := a.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 0 || f.llmCalls != 0 {
		t.Fatalf("posted=%d llmCalls=%d, want 0/0", len(f.posts), f.llmCalls)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// jstDay returns midnight JST d days from now's day.
func jstDay(now time.Time, d int) time.Time {
	l := now.In(jst)
	return time.Date(l.Year(), l.Month(), l.Day()+d, 0, 0, 0, 0, jst)
}

func TestDiaryIsWrittenOncePerPastDay(t *testing.T) {
	f := &fakeWorld{}
	now := jstDay(time.Now(), 0).Add(10 * time.Hour)
	a, st := newAgent(t, f, false, &now)
	ctx := context.Background()
	yesterday := jstDay(now, -1)
	if err := st.Record(ctx, store.Action{Kind: kindThreadPost, EventID: "e0", EventTitle: "前の公演", ThreadID: "t0", Content: "前の投稿だよ〜", At: yesterday.Add(20 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := a.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	diaryPrompts := f.promptsWith("日記を書いて")
	if len(diaryPrompts) != 1 {
		t.Fatalf("diary prompts = %d, want 1", len(diaryPrompts))
	}
	if !strings.Contains(diaryPrompts[0], "前の投稿だよ〜") {
		t.Fatalf("diary prompt lacks the day's post: %s", diaryPrompts[0])
	}
	if has, _ := st.HasDiary(ctx, yesterday.Format("2006-01-02")); !has {
		t.Fatal("no diary stored for yesterday")
	}
	if has, _ := st.HasDiary(ctx, jstDay(now, -2).Format("2006-01-02")); has {
		t.Fatal("diary written for a day without posts")
	}
}

func TestRecommendsRefreshAndReflectionWaitsForAWeek(t *testing.T) {
	f := &fakeWorld{}
	now := jstDay(time.Now(), 0).Add(10 * time.Hour)
	a, st := newAgent(t, f, false, &now)
	ctx := context.Background()
	for i, id := range []string{"aaaaaaaa-0000-0000-0000-000000000001", "aaaaaaaa-0000-0000-0000-000000000002", "aaaaaaaa-0000-0000-0000-000000000003"} {
		if err := st.Record(ctx, store.Action{Kind: kindThreadPost, EventID: eventID, ThreadID: id, Content: "投稿" + id[len(id)-1:], At: now.Add(-time.Duration(i+1) * time.Hour)}); err != nil {
			t.Fatal(err)
		}
		th := threadJSON("投稿", false)
		th["id"], th["recommendCount"] = id, i+2
		f.listed = append(f.listed, th)
	}
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	posts, err := st.RecentPosts(ctx, kindThreadPost, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range posts {
		if p.Recommends == nil {
			t.Fatalf("recommends not refreshed for %s", p.ThreadID)
		}
	}
	if _, ok, _ := st.LatestReflection(ctx); !ok {
		t.Fatal("no reflection after 3 rated posts")
	}

	now = now.Add(24 * time.Hour)
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(f.promptsWith("おすすめ数")); n != 1 {
		t.Fatalf("reflection prompts = %d, want 1 within a week", n)
	}
}

func TestPostPromptCarriesMemory(t *testing.T) {
	f := &fakeWorld{}
	now := jstDay(time.Now(), 0).Add(10 * time.Hour)
	a, st := newAgent(t, f, false, &now)
	ctx := context.Background()
	if err := st.PutDiary(ctx, store.DiaryEntry{Day: "2026-12-01", Content: "今日はミルキーステップの公演が気になった日！"}, now); err != nil {
		t.Fatal(err)
	}
	if err := st.Record(ctx, store.Action{Kind: kindThreadPost, EventID: "e0", EventTitle: "秋の定期公演", Artist: "ミルキーステップ", ThreadID: "t0", Content: "秋の定期公演も楽しみ！", At: now.Add(-30 * 24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	posts := f.promptsWith("行きたい気持ちを伝える投稿")
	if len(posts) == 0 {
		t.Fatal("no post prompt")
	}
	p := posts[len(posts)-1]
	for _, want := range []string{"# ウチの記憶", "公演が気になった日", "同じ出演者について前に書いた投稿", "秋の定期公演も楽しみ"} {
		if !strings.Contains(p, want) {
			t.Fatalf("post prompt missing %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "## 最近の投稿") {
		t.Fatalf("the related post should not be repeated under recent posts:\n%s", p)
	}
}

func TestFailedUpkeepNeitherBlocksPostingNorIsForgotten(t *testing.T) {
	f := &fakeWorld{listFails: 1} // the first thread-list call is the recommend refresh
	now := jstDay(time.Now(), 0).Add(10 * time.Hour)
	a, st := newAgent(t, f, true, &now)
	ctx := context.Background()
	yesterday := jstDay(now, -1)
	if err := st.Record(ctx, store.Action{Kind: kindThreadPost, EventID: "aaaaaaaa-0000-0000-0000-00000000000e", ThreadID: "t0", Content: "前の投稿だよ〜", At: yesterday.Add(12 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 1 {
		t.Fatalf("posts = %d, want 1 despite failed upkeep", len(f.posts))
	}
	if has, _ := st.HasDiary(ctx, yesterday.Format("2006-01-02")); has {
		t.Fatal("diary written although upkeep failed before it")
	}

	now = now.Add(30 * time.Minute)
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if has, _ := st.HasDiary(ctx, yesterday.Format("2006-01-02")); !has {
		t.Fatal("upkeep was not retried on the next tick")
	}
}

// Days follow JST: 00:30 JST is still the previous day in UTC.
func TestDiaryDayFollowsJST(t *testing.T) {
	f := &fakeWorld{}
	now := jstDay(time.Now(), 0).Add(10 * time.Hour)
	a, st := newAgent(t, f, false, &now)
	ctx := context.Background()
	yesterday := jstDay(now, -1)
	if err := st.Record(ctx, store.Action{Kind: kindThreadPost, EventID: "e0", ThreadID: "t0", Content: "深夜の投稿だよ〜", At: yesterday.Add(30 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if has, _ := st.HasDiary(ctx, yesterday.Format("2006-01-02")); !has {
		t.Fatalf("no diary for JST day %s", yesterday.Format("2006-01-02"))
	}
	if has, _ := st.HasDiary(ctx, jstDay(now, -2).Format("2006-01-02")); has {
		t.Fatal("post was filed under the UTC day")
	}
}

func TestLocalReplyCapIsLoweredToTheServerCap(t *testing.T) {
	a := New(Config{MaxRepliesPerDay: 500}, nil, nil, nil)
	if a.cfg.MaxRepliesPerDay != serverReplyCap {
		t.Fatalf("cap = %d replies, want %d", a.cfg.MaxRepliesPerDay, serverReplyCap)
	}
}
