package agent

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	firstEvent  = "11111111-1111-1111-1111-1111111111a1" // tasteEvents, in attendance order
	secondEvent = "11111111-1111-1111-1111-1111111111a2"
)

// onTheMap is a posting bot that has never departed.
func onTheMap(t *testing.T, f *fakeWorld, now *time.Time) *Agent {
	t.Helper()
	a, _ := newAgent(t, f, true, now)
	f.loc = nil
	return a
}

func TestRoundOfEvents(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	f := &fakeWorld{events: tasteEvents()}
	a := onTheMap(t, f, &now)
	ctx := context.Background()

	tick(t, a) // sets out
	if !slices.Equal(f.departures, []string{firstEvent}) || len(f.posts) != 0 {
		t.Fatalf("departures=%q posts=%d, want the first event and no post yet", f.departures, len(f.posts))
	}
	now = now.Add(30 * time.Minute)
	tick(t, a) // on the road
	if len(f.departures) != 1 || len(f.posts) != 0 {
		t.Fatal("moved on or posted while on the road")
	}
	now = now.Add(30 * time.Minute)
	tick(t, a) // arrived
	if len(f.posts) != 1 || len(f.departures) != 1 {
		t.Fatalf("posts=%d departures=%d, want one thread on arrival and no departure", len(f.posts), len(f.departures))
	}
	if posted, _ := a.store.PostedEvent(ctx, kindThreadPost, firstEvent); !posted {
		t.Fatal("the thread was not logged on the event she is at")
	}
	now = now.Add(30 * time.Minute)
	tick(t, a) // still staying
	if len(f.posts) != 1 || len(f.departures) != 1 {
		t.Fatal("posted twice in one stay or left before the minimum stay")
	}
	f.mine = false // the next event has no thread of hers
	now = now.Add(30 * time.Minute)
	tick(t, a)
	if !slices.Equal(f.departures, []string{firstEvent, secondEvent}) {
		t.Fatalf("departures = %q, want on to the second event", f.departures)
	}
}

func TestAnswersButDoesNotChimeInOnTheRoad(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{
		loc:           trip(eventID, now.Add(-time.Minute), time.Hour),
		listed:        []map[string]any{userThread(freshThreadID, "初参戦です！", time.Hour, now)},
		notifications: []map[string]any{mention(1, "alice", now.Add(-time.Minute))},
	}
	a, _ := newAgent(t, f, true, &now)
	tick(t, a)
	if len(f.replyPosts) != 1 || !strings.HasPrefix(f.replyPosts[0], "@alice ") || len(f.posts) != 0 {
		t.Fatalf("replies=%q posts=%d, want only the answer to alice", f.replyPosts, len(f.posts))
	}
	if p := f.promptsWith("返事する相手の投稿"); len(p) != 1 || !strings.Contains(p[0], "向かって地図の上を移動中") {
		t.Fatalf("reply prompt does not say where she is heading: %q", p)
	}
}

func TestPassesOverAnEventTheServerRefuses(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusNotFound} {
		now := time.Now()
		f := &fakeWorld{events: tasteEvents(), departStatus: map[string]int{firstEvent: status}}
		a := onTheMap(t, f, &now)
		tick(t, a)
		if !slices.Equal(f.departures, []string{secondEvent}) {
			t.Fatalf("%d: departures = %q, want the second event", status, f.departures)
		}
	}
}

func TestRefusedThreadDoesNotStopTheRound(t *testing.T) {
	for _, status := range []int{http.StatusConflict, http.StatusTooManyRequests} {
		now := time.Now()
		f := &fakeWorld{events: tasteEvents(), postStatus: status, loc: trip(firstEvent, now.Add(-3*time.Hour), time.Hour)}
		a, _ := newAgent(t, f, true, &now)
		tick(t, a)
		if !slices.Equal(f.departures, []string{secondEvent}) || a.pausedUntil.After(now) {
			t.Fatalf("%d: departures=%q pausedUntil=%v, want on to the second event", status, f.departures, a.pausedUntil)
		}
	}
}

func TestForbiddenPausesTheRound(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{postStatus: http.StatusForbidden, loc: trip(eventID, now.Add(-3*time.Hour), time.Hour)}
	a, _ := newAgent(t, f, true, &now)
	tick(t, a)
	calls := f.llmCalls
	now = now.Add(time.Hour)
	tick(t, a)
	if len(f.departures) != 0 || f.llmCalls != calls {
		t.Fatalf("departures=%q llm calls %d -> %d, want nothing while paused", f.departures, calls, f.llmCalls)
	}
}

func TestLeavesWithoutAThreadOnceTheShowHasStarted(t *testing.T) {
	now := time.Now()
	events := tasteEvents()
	events[0]["startTime"] = now.Add(-time.Minute).Format(time.RFC3339)
	f := &fakeWorld{events: events, loc: trip(firstEvent, now.Add(-3*time.Hour), time.Hour)}
	a, _ := newAgent(t, f, true, &now)
	tick(t, a)
	if len(f.posts) != 0 || !slices.Equal(f.departures, []string{secondEvent}) {
		t.Fatalf("posts=%d departures=%q, want none and the second event", len(f.posts), f.departures)
	}
}

func TestLLMOutageDoesNotEndTheStay(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{events: tasteEvents(), llmStatus: http.StatusServiceUnavailable, loc: trip(firstEvent, now.Add(-3*time.Hour), time.Hour)}
	a, _ := newAgent(t, f, true, &now)
	if err := a.Tick(context.Background()); err == nil {
		t.Fatal("want the LLM failure reported")
	}
	if len(f.departures) != 0 {
		t.Fatal("left without the thread")
	}
}

func TestDryRunNeverMovesTheMascot(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{}
	a, _ := newAgent(t, f, false, &now)
	tick(t, a)
	if len(f.departures) != 0 || len(f.promptsWith("会場の近くまで来ている")) != 1 {
		t.Fatalf("departures=%q, want a draft and no departure", f.departures)
	}
}

func eventAt(id, title string, start time.Time) map[string]any {
	return map[string]any{"id": id, "title": title, "date": start.Format("2006-01-02"), "startTime": start.Format(time.RFC3339), "topArtistName": "x", "category": "LIVE"}
}

// Running shows stay in the server's list; she must not shuttle between them.
func TestNeverHeadsForShowsAlreadyRunning(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{events: []map[string]any{
		eventAt(firstEvent, "開催中A", now.Add(-time.Hour)),
		eventAt(secondEvent, "開催中B", now.Add(-time.Hour)),
		eventAt(eventID, "これから", now.Add(10*24*time.Hour)),
	}}
	a := onTheMap(t, f, &now)
	for range 2 * 24 * 2 { // two days
		tick(t, a)
		now = now.Add(30 * time.Minute)
	}
	if !slices.Equal(f.departures, []string{eventID}) || len(f.posts) != 1 {
		t.Fatalf("departures=%q posts=%d, want one trip to the upcoming show and one thread", f.departures, len(f.posts))
	}
}

func TestDoesNotReturnWhereNothingCouldBeWritten(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{events: tasteEvents(), llmText: "no Japanese here"}
	a := onTheMap(t, f, &now)
	for range 2 * 24 {
		tick(t, a)
		now = now.Add(30 * time.Minute)
	}
	if !slices.Equal(f.departures, []string{firstEvent, secondEvent}) {
		t.Fatalf("departures = %q, want each event once", f.departures)
	}
}

func TestMovesOnWhenFailuresDoNotStop(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{events: tasteEvents(), llmStatus: http.StatusServiceUnavailable, loc: trip(firstEvent, now.Add(-12*time.Hour), time.Hour)}
	a, _ := newAgent(t, f, true, &now)
	for elapsed := time.Duration(0); elapsed < maxStuck; elapsed += 30 * time.Minute {
		_ = a.Tick(context.Background())
		if len(f.departures) != 0 {
			t.Fatalf("left after %v of failures, want %v", elapsed, maxStuck)
		}
		now = now.Add(30 * time.Minute)
	}
	_ = a.Tick(context.Background())
	if !slices.Equal(f.departures, []string{secondEvent}) {
		t.Fatalf("departures = %q, want the second event", f.departures)
	}
}

func TestDryRunSpeaksFromTheEventItPicked(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{loc: trip(secondEvent, now, time.Hour), listed: []map[string]any{userThread(freshThreadID, "初参戦です！", time.Hour, now)}}
	f.loc["event"] = map[string]any{"id": secondEvent, "title": "よその公演"}
	a, _ := newAgent(t, f, false, &now)
	tick(t, a)
	p := f.promptsWith("返事する相手の投稿")
	if len(p) != 1 || strings.Contains(p[0], "よその公演") || !strings.Contains(p[0], "「冬の定期公演」の会場の近くまで来ている") {
		t.Fatalf("chime prompt = %q, want her near the picked event", p)
	}
}
