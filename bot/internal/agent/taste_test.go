package agent

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"eventer-map-bot/internal/store"
)

func intp(n int) *int { return &n }

func TestTasteScores(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	tst := newTaste([]store.Post{
		{Artist: "A", Category: "LIVE", Recommends: intp(3), Repliers: intp(1), At: now},                           // 3 + 2
		{Artist: "A", Category: "LIVE", Recommends: intp(4), At: now.Add(-tasteHalfLife)},                          // 4 halved
		{Artist: "B", Category: "FESTIVAL", Recommends: intp(1000), Repliers: intp(1000), At: now},                 // capped: 10 + 10
		{Artist: "C", Category: "LIVE", Recommends: intp(1), At: now},                                              // below the minimum alone
		{Artist: "D", Category: "LIVE", At: now},                                                                   // never checked
		{Artist: "E", Category: "LIVE", Recommends: intp(10), Repliers: intp(5), At: now.Add(-10 * tasteHalfLife)}, // faded
	}, now)
	near := func(got, want float64) bool { return got > want-0.01 && got < want+0.01 }
	if !near(tst.artists["A"], 7) || !near(tst.artists["B"], 20) || !near(tst.artists["C"], 1) || tst.artists["D"] != 0 {
		t.Fatalf("artist scores = %v", tst.artists)
	}
	if got := top(tst.artists, 3); !slices.Equal(got, []string{"B", "A"}) {
		t.Fatalf("top artists = %v, want B, A (C is below the minimum, E faded)", got)
	}
	if got := top(tst.categories, 1); !slices.Equal(got, []string{"FESTIVAL"}) {
		t.Fatalf("top category = %v", got)
	}
}

func tasteEvents() []map[string]any {
	return []map[string]any{
		{"id": "11111111-1111-1111-1111-1111111111a1", "title": "人気の公演", "date": "2026-12-20", "topArtistName": "ミルキーステップ", "category": "LIVE"},
		{"id": "11111111-1111-1111-1111-1111111111a2", "title": "好みの公演", "date": "2026-12-21", "topArtistName": "夜明けのシグナル", "category": "LIVE"},
	}
}

func seedPosts(t *testing.T, st *store.Store, now time.Time, n int) {
	t.Helper()
	ctx := context.Background()
	for i := range n {
		thread := "22222222-2222-2222-2222-22222222220" + string(rune('0'+i))
		if err := st.Record(ctx, store.Action{Kind: kindThreadPost, EventID: "past", Artist: "夜明けのシグナル", ThreadID: thread,
			Content: "x", At: now.Add(-time.Duration(i+1) * time.Hour)}); err != nil {
			t.Fatal(err)
		}
		if err := st.SetRecommends(ctx, thread, 4); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTasteTurnPicksTheLikedEvent(t *testing.T) {
	for _, tc := range []struct {
		posts int
		want  string
	}{
		{1, "人気の公演"}, // attendance turn
		{2, "好みの公演"}, // every third post picks by taste
	} {
		now := time.Now()
		f := &fakeWorld{events: tasteEvents()}
		a, st := newAgent(t, f, false, 3, &now)
		seedPosts(t, st, now, tc.posts)
		if err := a.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
		prompts := f.promptsWith("行きたい気持ちを伝える投稿")
		if len(prompts) != 1 || !strings.Contains(prompts[0], "タイトル: "+tc.want) {
			t.Fatalf("after %d posts, prompts = %q, want one on %s", tc.posts, prompts, tc.want)
		}
		for _, want := range []string{"ウチの最近の好み", "- 出演者: 夜明けのシグナル"} {
			if !strings.Contains(prompts[0], want) {
				t.Errorf("prompt missing %q:\n%s", want, prompts[0])
			}
		}
	}
}

func TestTasteTurnWithoutTasteKeepsAttendanceOrder(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{events: tasteEvents()}
	a, st := newAgent(t, f, false, 3, &now)
	for i := range 2 { // two earlier posts, never reacted to
		if err := st.Record(context.Background(), store.Action{Kind: kindThreadPost, EventID: "past", Content: "x", DryRun: true, At: now.Add(-time.Duration(i+1) * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	prompts := f.promptsWith("行きたい気持ちを伝える投稿")
	if len(prompts) != 1 || !strings.Contains(prompts[0], "タイトル: 人気の公演") || strings.Contains(prompts[0], "最近の好み") {
		t.Fatalf("prompts = %q, want the most attended event and no taste", prompts)
	}
}

func TestUpkeepCountsDistinctHumanRepliers(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	author := func(id string, bot bool) map[string]any {
		return map[string]any{"id": id, "displayName": "u", "level": 1, "isAdmin": false, "isBot": bot}
	}
	reply := func(a map[string]any, mine bool) map[string]any {
		return map[string]any{"id": "44444444-4444-4444-4444-444444444440", "threadId": threadID, "content": "わかる",
			"isMine": mine, "createdAt": now.Format(time.RFC3339), "author": a}
	}
	f := &fakeWorld{threadReplies: []map[string]any{
		reply(author("66666666-6666-6666-6666-666666666661", false), false),
		reply(author("66666666-6666-6666-6666-666666666661", false), false), // same user again
		reply(author("66666666-6666-6666-6666-666666666662", false), false),
		reply(author("66666666-6666-6666-6666-666666666663", true), false),                                                                           // another bot
		reply(author("66666666-6666-6666-6666-666666666664", true), true),                                                                            // イベマちゃん herself
		{"id": "44444444-4444-4444-4444-444444444449", "threadId": threadID, "content": "x", "isMine": false, "createdAt": now.Format(time.RFC3339)}, // withdrawn
	}}
	a, st := newAgent(t, f, false, 3, &now)
	if err := st.Record(ctx, store.Action{Kind: kindThreadPost, EventID: eventID, ThreadID: threadID, Content: "x", At: now.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	posts, err := st.RecentPosts(ctx, kindThreadPost, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) == 0 || posts[len(posts)-1].Repliers == nil || *posts[len(posts)-1].Repliers != 2 {
		t.Fatalf("repliers = %+v, want 2", posts)
	}

	// A deleted thread must not stop the day's upkeep.
	f.repliesStatus = http.StatusNotFound
	if err := a.refreshReactions(ctx, posts); err != nil {
		t.Fatalf("deleted thread broke upkeep: %v", err)
	}
}
